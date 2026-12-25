package photon

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseIndexForms(t *testing.T) {
	wrapped := []byte(`{"updated_at":"2026-01-01T00:00:00Z","packages":[{"name":"jsonx","repo":"github:a/jsonx","ref":"v1.0.0","version":"1.0.0","description":"json helpers","tags":["json"]}]}`)
	idx, err := ParseIndex(wrapped)
	if err != nil {
		t.Fatalf("wrapped: %v", err)
	}
	if len(idx.Packages) != 1 || idx.Packages[0].Name != "jsonx" {
		t.Fatalf("unexpected packages: %+v", idx.Packages)
	}
	array := []byte(`[{"name":"a","repo":"github:u/a"},{"name":"b","repo":"github:u/b","version":"0.2.0"}]`)
	idx, err = ParseIndex(array)
	if err != nil {
		t.Fatalf("array: %v", err)
	}
	if len(idx.Packages) != 2 {
		t.Fatalf("expected 2 packages, got %d", len(idx.Packages))
	}
	if _, err := ParseIndex([]byte("not json")); err == nil {
		t.Errorf("invalid index should fail")
	}
	if _, err := ParseIndex(nil); err == nil {
		t.Errorf("empty index should fail")
	}
}

func TestSearchIndex(t *testing.T) {
	idx := &RegistryIndex{Packages: []RegistryEntry{
		{Name: "jsonkit", Description: "parse and emit JSON", Tags: []string{"json", "encoding"}},
		{Name: "json", Description: "tiny json", Tags: []string{"core"}},
		{Name: "csvtool", Description: "CSV to JSON converter", Tags: []string{"json"}},
		{Name: "httpz", Description: "HTTP client", Tags: []string{"network"}},
	}}
	names := func(hits []RegistryEntry) string {
		out := make([]string, len(hits))
		for i, h := range hits {
			out[i] = h.Name
		}
		return strings.Join(out, ",")
	}
	if got := names(SearchIndex(idx, "json")); got != "json,jsonkit,csvtool" {
		t.Errorf("search json = %s", got)
	}
	if got := names(SearchIndex(idx, "enc")); got != "jsonkit" {
		t.Errorf("search enc = %s", got)
	}
	if got := names(SearchIndex(idx, "csv")); got != "csvtool" {
		t.Errorf("search csv = %s", got)
	}
	if got := names(SearchIndex(idx, "")); got != "csvtool,httpz,json,jsonkit" {
		t.Errorf("search empty = %s", got)
	}
	if got := names(SearchIndex(idx, "zzz")); got != "" {
		t.Errorf("search miss = %s", got)
	}
}

func TestResolveAndSpec(t *testing.T) {
	idx := &RegistryIndex{Packages: []RegistryEntry{
		{Name: "jsonkit", Repo: "github:Lumina-hc/lumina-json", Ref: "v1.2.0", Version: "1.2.0"},
		{Name: "plain", Repo: "github:u/plain", Version: "0.3.0"},
		{Name: "bare", Repo: "github:u/bare"},
	}}
	e, err := ResolveIndexPackage(idx, "JSONKIT")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if e.Spec() != "github:Lumina-hc/lumina-json@v1.2.0" {
		t.Errorf("Spec = %q", e.Spec())
	}
	e, _ = ResolveIndexPackage(idx, "plain")
	if e.Spec() != "github:u/plain@0.3.0" {
		t.Errorf("Spec fallback = %q", e.Spec())
	}
	e, _ = ResolveIndexPackage(idx, "bare")
	if e.Spec() != "github:u/bare" {
		t.Errorf("Spec bare = %q", e.Spec())
	}
	if _, err := ResolveIndexPackage(idx, "missing"); err == nil {
		t.Errorf("missing package should fail")
	}
}

func TestFetchIndexFallback(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"packages":[{"name":"netpkg","repo":"github:u/netpkg","version":"1.0.0"}]}`))
	}))
	defer good.Close()

	idx, src, err := FetchIndex([]string{bad.URL, good.URL})
	if err != nil {
		t.Fatalf("FetchIndex: %v", err)
	}
	if src != good.URL || len(idx.Packages) != 1 || idx.Packages[0].Name != "netpkg" {
		t.Fatalf("unexpected result: src=%s idx=%+v", src, idx)
	}
	if _, _, err := FetchIndex([]string{bad.URL}); err == nil {
		t.Errorf("all mirrors failing should error")
	}

	dir := t.TempDir()
	file := filepath.Join(dir, "index.json")
	if err := os.WriteFile(file, []byte(`[{"name":"localpkg","repo":"github:u/localpkg"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	idx, src, err = FetchIndex([]string{file})
	if err != nil || src != file || idx.Packages[0].Name != "localpkg" {
		t.Fatalf("local fetch: %v src=%s", err, src)
	}
}

func TestLoadIndexCache(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte(`{"packages":[{"name":"cached","repo":"github:u/cached"}]}`))
	}))
	defer srv.Close()
	cache := filepath.Join(t.TempDir(), "index.json")

	idx, src, err := LoadIndex([]string{srv.URL}, cache, false)
	if err != nil || src != srv.URL || len(idx.Packages) != 1 {
		t.Fatalf("first load: %v src=%s", err, src)
	}
	idx, src, err = LoadIndex([]string{srv.URL}, cache, false)
	if err != nil || !strings.HasPrefix(src, "cache ") || idx.Packages[0].Name != "cached" {
		t.Fatalf("cached load: %v src=%s", err, src)
	}
	if hits != 1 {
		t.Errorf("expected 1 network hit, got %d", hits)
	}
	idx, src, err = LoadIndex([]string{"http://127.0.0.1:1/index.json"}, cache, false)
	if err != nil || !strings.HasPrefix(src, "cache ") || len(idx.Packages) != 1 {
		t.Fatalf("offline fallback: %v src=%s", err, src)
	}
	if _, _, err := LoadIndex([]string{"http://127.0.0.1:1/index.json"}, filepath.Join(t.TempDir(), "none.json"), true); err == nil {
		t.Errorf("expected error without cache")
	}
}

func TestIndexURLsEnv(t *testing.T) {
	t.Setenv("PHOTON_INDEX", "http://a/index.json, /tmp/index.json;http://b/index.json")
	urls := IndexURLs()
	if len(urls) != 3 || urls[0] != "http://a/index.json" || urls[1] != "/tmp/index.json" || urls[2] != "http://b/index.json" {
		t.Fatalf("urls = %v", urls)
	}
	t.Setenv("PHOTON_INDEX", "")
	if got := IndexURLs(); len(got) != len(DefaultIndexURLs) {
		t.Fatalf("default urls = %v", got)
	}
}

func TestMergeEntry(t *testing.T) {
	old := RegistryEntry{Name: "foo", Repo: "github:o/foo", Ref: "v0.1.0", Version: "0.1.0", Description: "old desc", Tags: []string{"a", "b"}, License: "MIT", Authors: []string{"me"}}
	cur := RegistryEntry{Name: "foo", Repo: "github:o/foo", Ref: "v0.2.0", Version: "0.2.0"}
	got := MergeEntry(old, cur)
	if got.Description != "old desc" || len(got.Tags) != 2 || got.License != "MIT" || len(got.Authors) != 1 {
		t.Fatalf("merge lost fields: %+v", got)
	}
	if got.Ref != "v0.2.0" || got.Version != "0.2.0" {
		t.Fatalf("merge should keep new version: %+v", got)
	}
	cur2 := cur
	cur2.Description = "new desc"
	cur2.Tags = []string{"c"}
	got2 := MergeEntry(old, cur2)
	if got2.Description != "new desc" || len(got2.Tags) != 1 || got2.Tags[0] != "c" {
		t.Fatalf("merge should keep new metadata: %+v", got2)
	}
}

func TestOpenPublishPRMergesExisting(t *testing.T) {
	oldEntry := RegistryEntry{Name: "foo", Repo: "github:o/foo", Ref: "v0.1.0", Version: "0.1.0", Description: "old desc", Tags: []string{"keep", "me"}, License: "MIT"}
	oldJSON, _ := json.Marshal(oldEntry)
	var putBody map[string]any
	var gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		switch {
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/git/ref/heads/main"):
			_, _ = w.Write([]byte(`{"object":{"sha":"abc123"}}`))
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/contents/packages/foo.json") && strings.Contains(r.URL.RawQuery, "ref=main"):
			_ = json.NewEncoder(w).Encode(map[string]string{"content": base64.StdEncoding.EncodeToString(oldJSON), "encoding": "base64"})
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/contents/packages/foo.json"):
			http.NotFound(w, r)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/git/refs"):
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == "PUT" && strings.HasSuffix(r.URL.Path, "/contents/packages/foo.json"):
			_ = json.NewDecoder(r.Body).Decode(&putBody)
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/pulls"):
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"html_url":"https://github.com/o/r/pull/7"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("PHOTON_GITHUB_API", srv.URL)
	cur := RegistryEntry{Name: "foo", Repo: "github:o/foo", Ref: "v0.2.0", Version: "0.2.0"}
	url, err := OpenPublishPR(cur, "o", "r", "tok")
	if err != nil || url != "https://github.com/o/r/pull/7" {
		t.Fatalf("OpenPublishPR: %q %v", url, err)
	}
	if putBody == nil {
		t.Fatalf("PUT was not called (last %s?%s)", gotPath, gotQuery)
	}
	content, _ := putBody["content"].(string)
	raw, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		t.Fatalf("content not base64: %v", err)
	}
	var merged RegistryEntry
	if err := json.Unmarshal(raw, &merged); err != nil {
		t.Fatalf("content not json: %v", err)
	}
	if merged.Ref != "v0.2.0" || merged.Description != "old desc" || len(merged.Tags) != 2 || merged.License != "MIT" {
		t.Fatalf("merged entry = %+v", merged)
	}
}

func TestParseGithubRemote(t *testing.T) {
	cases := map[string][2]string{
		"https://github.com/Lumina-hc/lumina-json.git": {"Lumina-hc", "lumina-json"},
		"https://github.com/Lumina-hc/lumina-json":     {"Lumina-hc", "lumina-json"},
		"git@github.com:Lumina-hc/lumina-json.git":     {"Lumina-hc", "lumina-json"},
	}
	for remote, want := range cases {
		o, r, err := parseGithubRemote(remote)
		if err != nil || o != want[0] || r != want[1] {
			t.Errorf("parseGithubRemote(%q) = %q %q %v", remote, o, r, err)
		}
	}
	if _, _, err := parseGithubRemote("https://example.com/onlyone"); err == nil {
		t.Errorf("bad remote should fail")
	}
}

func TestEntryFromManifest(t *testing.T) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		c := exec.Command(gitBin, args...)
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.name", "tester")
	run("config", "user.email", "tester@example.com")
	run("remote", "add", "origin", "git@github.com:someone/mylib.git")
	toml := "[package]\nname = \"mylib\"\nversion = \"1.2.3\"\ndescription = \"my helpers\"\nlicense = \"Apache-2.0\"\nauthors = [\"someone\"]\ntags = [\"util\", \"strings\"]\n\n[lib]\nmodules = [\"mylib\"]\n"
	if err := os.WriteFile(filepath.Join(dir, "lumina.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "lumina.toml")
	run("commit", "-q", "-m", "init")
	if _, err := EntryFromManifest(dir); err == nil {
		t.Fatalf("expected error before tagging")
	}
	run("tag", "v1.2.3")
	entry, err := EntryFromManifest(dir)
	if err != nil {
		t.Fatalf("EntryFromManifest: %v", err)
	}
	if entry.Name != "mylib" || entry.Repo != "github:someone/mylib" || entry.Ref != "v1.2.3" || entry.Version != "1.2.3" || entry.License != "Apache-2.0" || entry.Description != "my helpers" {
		t.Fatalf("unexpected entry: %+v", entry)
	}
	if len(entry.Tags) != 2 || entry.Tags[0] != "util" || len(entry.Authors) != 1 || entry.Commit == "" {
		t.Fatalf("unexpected entry fields: %+v", entry)
	}
	if entry.Spec() != "github:someone/mylib@v1.2.3" {
		t.Fatalf("spec = %q", entry.Spec())
	}
}

func TestManifestTagsRoundTrip(t *testing.T) {
	src := "[package]\nname = \"pkg\"\nversion = \"0.1.0\"\ntags = [\"a\", \"b\"]\n"
	m, err := ParseManifest(src)
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	if len(m.Tags) != 2 || m.Tags[0] != "a" || m.Tags[1] != "b" {
		t.Fatalf("tags = %v", m.Tags)
	}
	out := m.Encode()
	m2, err := ParseManifest(out)
	if err != nil || len(m2.Tags) != 2 || m2.Tags[1] != "b" {
		t.Fatalf("round trip failed: %v\n%s", err, out)
	}
}
