package photon

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	RegistryOwner = "Lumina-hc"
	RegistryRepo  = "photon-index"
	RegistryRef   = "main"
)

var DefaultIndexURLs = []string{
	"https://" + strings.ToLower(RegistryOwner) + ".github.io/" + RegistryRepo + "/index.json",
	"https://cdn.jsdelivr.net/gh/" + RegistryOwner + "/" + RegistryRepo + "@" + RegistryRef + "/index.json",
	"https://raw.githubusercontent.com/" + RegistryOwner + "/" + RegistryRepo + "/" + RegistryRef + "/index.json",
}

type RegistryEntry struct {
	Name        string   `json:"name"`
	Repo        string   `json:"repo"`
	Ref         string   `json:"ref,omitempty"`
	Version     string   `json:"version,omitempty"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	License     string   `json:"license,omitempty"`
	Authors     []string `json:"authors,omitempty"`
	Commit      string   `json:"commit,omitempty"`
}

type RegistryIndex struct {
	UpdatedAt string          `json:"updated_at,omitempty"`
	Packages  []RegistryEntry `json:"packages"`
}

func IndexURLs() []string {
	if v := strings.TrimSpace(os.Getenv("PHOTON_INDEX")); v != "" {
		var out []string
		for _, part := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ';' }) {
			if p := strings.TrimSpace(part); p != "" {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return append([]string(nil), DefaultIndexURLs...)
}

func DefaultIndexCache() (string, error) {
	if v := os.Getenv("PHOTON_HOME"); v != "" {
		return filepath.Join(v, "index.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".photon", "index.json"), nil
}

func ParseIndex(data []byte) (*RegistryIndex, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty index")
	}
	if trimmed[0] == '[' {
		var pkgs []RegistryEntry
		if err := json.Unmarshal(trimmed, &pkgs); err != nil {
			return nil, fmt.Errorf("invalid index: %v", err)
		}
		return &RegistryIndex{Packages: pkgs}, nil
	}
	var idx RegistryIndex
	if err := json.Unmarshal(trimmed, &idx); err != nil {
		return nil, fmt.Errorf("invalid index: %v", err)
	}
	return &idx, nil
}

func fetchIndexBytes(url string) ([]byte, error) {
	if !strings.Contains(url, "://") {
		return os.ReadFile(url)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "photon/0.2 (+https://github.com/Lumina-hc/LuminaLang)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}

func FetchIndex(urls []string) (*RegistryIndex, string, error) {
	var errs []string
	for _, u := range urls {
		data, err := fetchIndexBytes(u)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", u, err))
			continue
		}
		idx, err := ParseIndex(data)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", u, err))
			continue
		}
		return idx, u, nil
	}
	if len(errs) == 0 {
		errs = append(errs, "no index URLs configured")
	}
	return nil, "", fmt.Errorf("cannot load package index: %s", strings.Join(errs, "; "))
}

func readIndexFile(path string) (*RegistryIndex, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseIndex(data)
}

func WriteIndexFile(path string, idx *RegistryIndex) error {
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func LoadIndex(urls []string, cachePath string, refresh bool) (*RegistryIndex, string, error) {
	useCache := cachePath != "" && len(urls) > 0 && strings.Contains(urls[0], "://")
	if useCache && !refresh && FileExists(cachePath) {
		if idx, err := readIndexFile(cachePath); err == nil {
			return idx, "cache " + cachePath, nil
		}
	}
	idx, src, err := FetchIndex(urls)
	if err != nil {
		if useCache && FileExists(cachePath) {
			if cidx, cerr := readIndexFile(cachePath); cerr == nil {
				return cidx, "cache " + cachePath, nil
			}
		}
		return nil, "", err
	}
	if useCache {
		_ = WriteIndexFile(cachePath, idx)
	}
	return idx, src, nil
}

func SearchIndex(idx *RegistryIndex, query string) []RegistryEntry {
	q := strings.ToLower(strings.TrimSpace(query))
	type scored struct {
		entry RegistryEntry
		score int
	}
	var hits []scored
	for _, e := range idx.Packages {
		name := strings.ToLower(e.Name)
		score := 0
		if q == "" {
			score = 1
		} else if name == q {
			score = 100
		} else if strings.HasPrefix(name, q) {
			score = 80
		} else if strings.Contains(name, q) {
			score = 60
		} else {
			for _, t := range e.Tags {
				tt := strings.ToLower(t)
				if tt == q {
					score = 50
					break
				}
				if strings.Contains(tt, q) {
					score = 40
				}
			}
			if score == 0 && strings.Contains(strings.ToLower(e.Description), q) {
				score = 20
			}
		}
		if score > 0 {
			hits = append(hits, scored{entry: e, score: score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].entry.Name < hits[j].entry.Name
	})
	out := make([]RegistryEntry, len(hits))
	for i, h := range hits {
		out[i] = h.entry
	}
	return out
}

func ResolveIndexPackage(idx *RegistryIndex, name string) (RegistryEntry, error) {
	for _, e := range idx.Packages {
		if strings.EqualFold(e.Name, name) {
			return e, nil
		}
	}
	return RegistryEntry{}, fmt.Errorf("package %q not found in the index (try 'pho search %s', or pass a full spec like github:owner/repo@v1.0.0)", name, name)
}

func (e RegistryEntry) Spec() string {
	ref := e.Ref
	if ref == "" {
		ref = e.Version
	}
	if ref != "" {
		return e.Repo + "@" + ref
	}
	return e.Repo
}

func parseGithubRemote(remote string) (owner, repo string, err error) {
	r := strings.TrimSpace(remote)
	r = strings.TrimSuffix(r, "/")
	r = strings.TrimSuffix(r, ".git")
	switch {
	case strings.HasPrefix(r, "git@"):
		colon := strings.IndexByte(r, ':')
		if colon < 0 {
			return "", "", fmt.Errorf("cannot parse remote %q", remote)
		}
		r = r[colon+1:]
	case strings.Contains(r, "://"):
		i := strings.Index(r, "://")
		rest := r[i+3:]
		slash := strings.IndexByte(rest, '/')
		if slash < 0 {
			return "", "", fmt.Errorf("cannot parse remote %q", remote)
		}
		r = rest[slash+1:]
	}
	parts := strings.Split(strings.Trim(r, "/"), "/")
	if len(parts) < 2 {
		return "", "", fmt.Errorf("expected a GitHub remote like https://github.com/owner/repo, got %q", remote)
	}
	return parts[len(parts)-2], parts[len(parts)-1], nil
}

func EntryFromManifest(dir string) (RegistryEntry, error) {
	m, err := readManifestFile(filepath.Join(dir, "lumina.toml"))
	if err != nil {
		return RegistryEntry{}, err
	}
	if m == nil {
		return RegistryEntry{}, fmt.Errorf("no lumina.toml in %s", dir)
	}
	if strings.TrimSpace(m.Name) == "" {
		return RegistryEntry{}, fmt.Errorf("lumina.toml: missing [package] name")
	}
	if strings.TrimSpace(m.Version) == "" {
		return RegistryEntry{}, fmt.Errorf("lumina.toml: missing [package] version")
	}
	remote, err := runGit("-C", dir, "remote", "get-url", "origin")
	if err != nil {
		return RegistryEntry{}, fmt.Errorf("cannot read git remote 'origin': %v", err)
	}
	owner, repo, err := parseGithubRemote(strings.TrimSpace(remote))
	if err != nil {
		return RegistryEntry{}, err
	}
	ref := m.Version
	if !strings.HasPrefix(ref, "v") {
		ref = "v" + ref
	}
	if _, err := runGit("-C", dir, "rev-parse", "--verify", "refs/tags/"+ref); err != nil {
		return RegistryEntry{}, fmt.Errorf("tag %s not found; create and push it first (git tag %s && git push origin %s)", ref, ref, ref)
	}
	commit, _ := runGit("-C", dir, "rev-parse", ref)
	var tags []string
	seen := map[string]bool{}
	for _, t := range m.Tags {
		t = strings.TrimSpace(t)
		if t != "" && !seen[strings.ToLower(t)] {
			seen[strings.ToLower(t)] = true
			tags = append(tags, t)
		}
	}
	return RegistryEntry{
		Name:        m.Name,
		Repo:        "github:" + owner + "/" + repo,
		Ref:         ref,
		Version:     m.Version,
		Description: m.Description,
		Tags:        tags,
		License:     m.License,
		Authors:     m.Authors,
		Commit:      strings.TrimSpace(commit),
	}, nil
}

func githubAPIBase() string {
	if v := os.Getenv("PHOTON_GITHUB_API"); v != "" {
		return strings.TrimSuffix(v, "/")
	}
	return "https://api.github.com"
}

func ghRequest(method, url, token string, body any) (int, []byte, error) {
	var rdr io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rdr = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "photon/0.2")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, data, nil
}

func MergeEntry(old, cur RegistryEntry) RegistryEntry {
	out := cur
	if out.Description == "" {
		out.Description = old.Description
	}
	if len(out.Tags) == 0 {
		out.Tags = old.Tags
	}
	if out.License == "" {
		out.License = old.License
	}
	if len(out.Authors) == 0 {
		out.Authors = old.Authors
	}
	return out
}

func fetchRegistryEntry(api, path, ref, token string) (RegistryEntry, bool) {
	status, data, err := ghRequest("GET", api+"/contents/"+path+"?ref="+ref, token, nil)
	if err != nil || status != 200 {
		return RegistryEntry{}, false
	}
	var file struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if json.Unmarshal(data, &file) != nil || file.Content == "" {
		return RegistryEntry{}, false
	}
	raw := []byte(file.Content)
	if file.Encoding == "base64" {
		clean := strings.NewReplacer("\n", "", "\r", "", " ", "").Replace(file.Content)
		dec, err := base64.StdEncoding.DecodeString(clean)
		if err != nil {
			return RegistryEntry{}, false
		}
		raw = dec
	}
	var e RegistryEntry
	if json.Unmarshal(raw, &e) != nil || e.Name == "" {
		return RegistryEntry{}, false
	}
	return e, true
}

func OpenPublishPR(entry RegistryEntry, owner, repo, token string) (string, error) {
	if strings.TrimSpace(token) == "" {
		return "", fmt.Errorf("GITHUB_TOKEN is required to open a pull request")
	}
	base := githubAPIBase()
	api := base + "/repos/" + owner + "/" + repo
	slug := entry.Name
	if entry.Version != "" {
		slug += "-" + strings.TrimPrefix(entry.Version, "v")
	}
	branch := "pkg/" + slug
	path := "packages/" + entry.Name + ".json"
	if old, ok := fetchRegistryEntry(api, path, RegistryRef, token); ok {
		entry = MergeEntry(old, entry)
	}

	status, data, err := ghRequest("GET", api+"/git/ref/heads/"+RegistryRef, token, nil)
	if err != nil {
		return "", err
	}
	if status != 200 {
		return "", fmt.Errorf("cannot read %s/%s@%s (HTTP %d): %s", owner, repo, RegistryRef, status, strings.TrimSpace(string(data)))
	}
	var refResp struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := json.Unmarshal(data, &refResp); err != nil || refResp.Object.SHA == "" {
		return "", fmt.Errorf("unexpected GitHub ref response")
	}
	status, data, err = ghRequest("POST", api+"/git/refs", token, map[string]string{
		"ref": "refs/heads/" + branch,
		"sha": refResp.Object.SHA,
	})
	if err != nil {
		return "", err
	}
	if status != 201 && status != 422 {
		return "", fmt.Errorf("cannot create branch %s (HTTP %d): %s", branch, status, strings.TrimSpace(string(data)))
	}

	payload, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return "", err
	}
	payload = append(payload, '\n')
	put := map[string]any{
		"message": "publish " + entry.Name + " " + entry.Version,
		"content": base64.StdEncoding.EncodeToString(payload),
		"branch":  branch,
	}
	status, data, err = ghRequest("GET", api+"/contents/"+path+"?ref="+branch, token, nil)
	if err != nil {
		return "", err
	}
	if status == 200 {
		var existing struct {
			SHA string `json:"sha"`
		}
		if json.Unmarshal(data, &existing) == nil && existing.SHA != "" {
			put["sha"] = existing.SHA
		}
	}
	status, data, err = ghRequest("PUT", api+"/contents/"+path, token, put)
	if err != nil {
		return "", err
	}
	if status != 200 && status != 201 {
		return "", fmt.Errorf("cannot write %s (HTTP %d): %s", path, status, strings.TrimSpace(string(data)))
	}

	status, data, err = ghRequest("POST", api+"/pulls", token, map[string]string{
		"title": "publish " + entry.Name + " " + entry.Version,
		"head":  branch,
		"base":  RegistryRef,
		"body":  "Automated registry entry generated by `pho publish`.\n\n- repo: `" + entry.Repo + "`\n- version: `" + entry.Version + "`\n- ref: `" + entry.Ref + "`",
	})
	if err != nil {
		return "", err
	}
	if status != 201 {
		return "", fmt.Errorf("cannot open pull request (HTTP %d): %s", status, strings.TrimSpace(string(data)))
	}
	var pr struct {
		HTMLURL string `json:"html_url"`
	}
	if err := json.Unmarshal(data, &pr); err != nil || pr.HTMLURL == "" {
		return "", fmt.Errorf("pull request created but response had no html_url")
	}
	return pr.HTMLURL, nil
}
