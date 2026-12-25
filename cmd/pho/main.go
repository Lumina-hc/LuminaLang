// Command pho is the LuminaLang package manager (photon).
//
// Installation is decentralised (a dependency is just a git repository,
// addressed as github:owner/repo@ref); discovery goes through the static
// photon-index registry served from GitHub Pages, jsDelivr and raw GitHub.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"luminalang/photon"
)

const version = "0.2.0"

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		usage()
		os.Exit(1)
	}
	cmd := args[0]
	rest := args[1:]
	var err error
	switch cmd {
	case "-h", "--help", "help":
		usage()
		return
	case "-v", "--version", "version":
		fmt.Printf("photon v%s\n", version)
		return
	case "init":
		err = cmdInit(rest)
	case "add":
		err = cmdAdd(rest)
	case "remove", "rm":
		err = cmdRemove(rest)
	case "install", "i":
		err = cmdInstall(rest)
	case "list", "ls":
		err = cmdList(rest)
	case "search":
		err = cmdSearch(rest)
	case "update":
		err = cmdUpdate(rest)
	case "upgrade":
		err = cmdUpgrade(rest)
	case "publish":
		err = cmdPublish(rest)
	case "build":
		err = cmdBuild(rest)
	default:
		fmt.Fprintf(os.Stderr, "pho: unknown command %q\n", cmd)
		usage()
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "pho: "+err.Error())
		os.Exit(1)
	}
}

func usage() {
	fmt.Printf(`photon v%s - the LuminaLang package manager

Usage: pho <command> [options]

Commands:
  init [name]        create lumina.toml and src/main.lum
  add <spec|name>    add a dependency (github:owner/repo@ref, or a package name from the index) and install
  remove <name>      remove a dependency
  install            resolve and install all dependencies
  list               list declared dependencies
  search [query]     search the photon-index registry
  update             refresh the cached package index
  upgrade [name..]   move dependencies to the newest version in the index
  publish [--pr]     generate packages/<name>.json for the index (optionally open a PR)
  build [-- args]    compile src/main.lum with luminalang

A package is a git repository (one package per repository). Dependencies can be
written as github:owner/repo@ref or as a bare name looked up in the photon-index
registry. Set PHOTON_INDEX to override the index URL list (comma separated,
local file paths allowed) and PHOTON_HOME to move the cache.
`, version)
}

func die(format string, args ...any) error {
	return fmt.Errorf(format, args...)
}

// findProject walks up from the current directory looking for lumina.toml.
func findProject() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	dir := wd
	for {
		if photon.FileExists(filepath.Join(dir, "lumina.toml")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", die("no lumina.toml found (run 'pho init')")
		}
		dir = parent
	}
}

func loadManifest(projDir string) (*photon.Manifest, error) {
	data, err := os.ReadFile(filepath.Join(projDir, "lumina.toml"))
	if err != nil {
		return nil, err
	}
	return photon.ParseManifest(string(data))
}

func saveManifest(projDir string, m *photon.Manifest) error {
	return os.WriteFile(filepath.Join(projDir, "lumina.toml"), []byte(m.Encode()), 0o644)
}

func newInstaller(projDir string) (*photon.Installer, error) {
	cache, err := photon.DefaultCacheDir()
	if err != nil {
		return nil, err
	}
	return &photon.Installer{ProjectDir: projDir, CacheDir: cache, Out: os.Stdout}, nil
}

func cmdInit(args []string) error {
	dir, _ := os.Getwd()
	name := filepath.Base(dir)
	if len(args) > 0 {
		name = args[0]
	}
	mfPath := filepath.Join(dir, "lumina.toml")
	if photon.FileExists(mfPath) {
		return die("lumina.toml already exists")
	}
	m := &photon.Manifest{
		Name:    name,
		Version: "0.1.0",
		Modules: []string{name},
	}
	if err := saveManifest(dir, m); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		return err
	}
	mainPath := filepath.Join(dir, "src", "main.lum")
	if !photon.FileExists(mainPath) {
		main := "fn main() i32 {\n\tout \"hello from " + name + "\"\n\tback 0\n}\n"
		if err := os.WriteFile(mainPath, []byte(main), 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("created lumina.toml and src/main.lum for %q\n", name)
	return nil
}

func cmdAdd(args []string) error {
	if len(args) == 0 {
		return die("usage: pho add <spec> [--name <name>]")
	}
	spec := ""
	name := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--name":
			if i+1 >= len(args) {
				return die("--name requires a value")
			}
			name = args[i+1]
			i++
		default:
			if spec == "" {
				spec = args[i]
			}
		}
	}
	if spec == "" {
		return die("usage: pho add <spec|name> [--name <name>]")
	}
	if !isDirectSpec(spec) && !photon.DirExists(spec) {
		idx, _, err := loadRegistry(false)
		if err != nil {
			return fmt.Errorf("%v (or pass a full spec like github:owner/repo@v1.0.0)", err)
		}
		entry, err := photon.ResolveIndexPackage(idx, spec)
		if err != nil {
			return err
		}
		if name == "" {
			name = entry.Name
		}
		spec = entry.Spec()
	}
	src, err := photon.ParseSpec(spec)
	if err != nil {
		return err
	}
	if name == "" {
		name = src.Repo
	}
	projDir, err := findProject()
	if err != nil {
		return err
	}
	m, err := loadManifest(projDir)
	if err != nil {
		return err
	}
	if err := m.Add(name, spec); err != nil {
		return err
	}
	if err := saveManifest(projDir, m); err != nil {
		return err
	}
	fmt.Printf("added %s = %q\n", name, spec)
	return runInstall(projDir, m)
}

func cmdRemove(args []string) error {
	if len(args) == 0 {
		return die("usage: pho remove <name>")
	}
	projDir, err := findProject()
	if err != nil {
		return err
	}
	m, err := loadManifest(projDir)
	if err != nil {
		return err
	}
	if !m.Remove(args[0]) {
		return die("dependency %q not found", args[0])
	}
	if err := saveManifest(projDir, m); err != nil {
		return err
	}
	fmt.Printf("removed %s\n", args[0])
	return nil
}

func cmdInstall(_ []string) error {
	projDir, err := findProject()
	if err != nil {
		return err
	}
	m, err := loadManifest(projDir)
	if err != nil {
		return err
	}
	return runInstall(projDir, m)
}

func runInstall(projDir string, m *photon.Manifest) error {
	in, err := newInstaller(projDir)
	if err != nil {
		return err
	}
	lock, err := in.Install(m)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(projDir, "photon.lock"), []byte(lock.Encode()), 0o644); err != nil {
		return err
	}
	if len(lock.Entries) == 0 {
		fmt.Println("no dependencies")
	} else {
		fmt.Printf("installed %d package(s)\n", len(lock.Entries))
	}
	return nil
}

func cmdList(_ []string) error {
	projDir, err := findProject()
	if err != nil {
		return err
	}
	m, err := loadManifest(projDir)
	if err != nil {
		return err
	}
	if len(m.Deps) == 0 {
		fmt.Println("no dependencies")
		return nil
	}
	deps := append([]photon.Dep(nil), m.Deps...)
	sort.SliceStable(deps, func(i, j int) bool { return deps[i].Name < deps[j].Name })
	for _, d := range deps {
		fmt.Printf("%-20s %s\n", d.Name, d.Spec)
	}
	return nil
}

func cmdBuild(args []string) error {
	projDir, err := findProject()
	if err != nil {
		return err
	}
	// Collect module search directories from installed packages.
	paths := moduleDirs(filepath.Join(projDir, "packages"))
	entry := filepath.Join(projDir, "src", "main.lum")

	bin, err := findLuminalang()
	if err != nil {
		return err
	}
	cmdArgs := []string{entry}
	cmdArgs = append(cmdArgs, args...)
	cmd := exec.Command(bin, cmdArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	env := os.Environ()
	if len(paths) > 0 {
		sep := string(os.PathListSeparator)
		env = append(env, "LUMINA_PATH="+strings.Join(paths, sep))
	}
	cmd.Env = env
	return cmd.Run()
}

// moduleDirs returns the directories inside packages/ that may hold modules:
// each package's src/ and include/, plus the package root.
func moduleDirs(pkgsDir string) []string {
	entries, err := os.ReadDir(pkgsDir)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		base := filepath.Join(pkgsDir, e.Name())
		dirs = append(dirs, base)
		for _, sub := range []string{"src", "include"} {
			if photon.DirExists(filepath.Join(base, sub)) {
				dirs = append(dirs, filepath.Join(base, sub))
			}
		}
	}
	return dirs
}

func findLuminalang() (string, error) {
	if v := os.Getenv("LUMINA_BIN"); v != "" {
		return v, nil
	}
	name := "luminalang"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), name)
		if photon.FileExists(cand) {
			return cand, nil
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	return "", die("cannot find %q (set LUMINA_BIN or put it on PATH)", name)
}

func isDirectSpec(s string) bool {
	return strings.ContainsAny(s, ":/\\@")
}

func loadRegistry(refresh bool) (*photon.RegistryIndex, string, error) {
	cache, err := photon.DefaultIndexCache()
	if err != nil {
		return nil, "", err
	}
	return photon.LoadIndex(photon.IndexURLs(), cache, refresh)
}

func cmdSearch(args []string) error {
	idx, src, err := loadRegistry(false)
	if err != nil {
		return err
	}
	hits := photon.SearchIndex(idx, strings.Join(args, " "))
	if len(hits) == 0 {
		fmt.Println("no packages found")
		return nil
	}
	w := 0
	for _, e := range hits {
		if len(e.Name) > w {
			w = len(e.Name)
		}
	}
	for _, e := range hits {
		ver := e.Version
		if ver == "" {
			ver = "-"
		}
		fmt.Printf("%-*s  %-10s  %s\n", w, e.Name, ver, e.Description)
	}
	fmt.Printf("\n%d package(s) from %s\n", len(hits), src)
	return nil
}

func cmdUpdate(_ []string) error {
	idx, src, err := loadRegistry(true)
	if err != nil {
		return err
	}
	fmt.Printf("index updated: %d package(s) from %s\n", len(idx.Packages), src)
	return nil
}

func matchIndexEntry(idx *photon.RegistryIndex, dep photon.Dep) (photon.RegistryEntry, bool) {
	if e, err := photon.ResolveIndexPackage(idx, dep.Name); err == nil {
		return e, true
	}
	src, err := photon.ParseSpec(dep.Spec)
	if err != nil || src.IsLocal() || src.Owner == "" || src.Repo == "" {
		return photon.RegistryEntry{}, false
	}
	want := strings.ToLower(src.Owner + "/" + src.Repo)
	for _, e := range idx.Packages {
		r := strings.TrimPrefix(strings.ToLower(e.Repo), "github:")
		if r == want {
			return e, true
		}
	}
	return photon.RegistryEntry{}, false
}

func cmdUpgrade(args []string) error {
	projDir, err := findProject()
	if err != nil {
		return err
	}
	m, err := loadManifest(projDir)
	if err != nil {
		return err
	}
	if len(m.Deps) == 0 {
		fmt.Println("no dependencies")
		return nil
	}
	idx, _, err := loadRegistry(true)
	if err != nil {
		return err
	}
	want := map[string]bool{}
	for _, a := range args {
		want[strings.ToLower(a)] = true
	}
	changed := 0
	matched := map[string]bool{}
	for i := range m.Deps {
		d := m.Deps[i]
		if len(want) > 0 && !want[strings.ToLower(d.Name)] {
			continue
		}
		entry, ok := matchIndexEntry(idx, d)
		if !ok {
			if len(want) > 0 {
				return die("package %q is not in the index", d.Name)
			}
			continue
		}
		matched[strings.ToLower(d.Name)] = true
		newSpec := entry.Spec()
		if newSpec == d.Spec {
			continue
		}
		fmt.Printf("upgrade %s: %s -> %s\n", d.Name, d.Spec, newSpec)
		m.Deps[i].Spec = newSpec
		changed++
	}
	for name := range want {
		if !matched[name] {
			return die("dependency %q not found in lumina.toml", name)
		}
	}
	if changed == 0 {
		fmt.Println("already up to date")
		return nil
	}
	if err := saveManifest(projDir, m); err != nil {
		return err
	}
	return runInstall(projDir, m)
}

func cmdPublish(args []string) error {
	openPR := false
	outDir := ".photon-publish"
	idxOwner, idxRepo := photon.RegistryOwner, photon.RegistryRepo
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--pr":
			openPR = true
		case "--out":
			if i+1 >= len(args) {
				return die("--out requires a directory")
			}
			outDir = args[i+1]
			i++
		case "--index":
			if i+1 >= len(args) {
				return die("--index requires owner/repo")
			}
			parts := strings.SplitN(args[i+1], "/", 2)
			if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
				return die("--index expects owner/repo")
			}
			idxOwner, idxRepo = parts[0], parts[1]
			i++
		}
	}
	projDir, err := findProject()
	if err != nil {
		return err
	}
	entry, err := photon.EntryFromManifest(projDir)
	if err != nil {
		return err
	}
	rel := filepath.Join("packages", entry.Name+".json")
	dst := filepath.Join(projDir, outDir, rel)
	data, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(dst, append(data, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s\n", dst)
	if openPR {
		token := os.Getenv("GITHUB_TOKEN")
		if token == "" {
			return die("--pr requires GITHUB_TOKEN in the environment")
		}
		url, err := photon.OpenPublishPR(entry, idxOwner, idxRepo, token)
		if err != nil {
			return err
		}
		fmt.Printf("pull request: %s\n", url)
		return nil
	}
	fmt.Printf("to publish: copy it into the %s/%s repository at %s and open a pull request, or run 'pho publish --pr' with GITHUB_TOKEN\n", idxOwner, idxRepo, filepath.ToSlash(rel))
	return nil
}
