# photon-index

Static package registry for [LuminaLang](https://github.com/Lumina-hc/LuminaLang)'s `photon` package manager. No server, no database, no cost: the whole registry is this git repository.

This folder is the staging copy of the `Lumina-hc/photon-index` repository. To go live, create a repository literally named `photon-index` under the `Lumina-hc` account, copy everything inside this folder to its root (so `index.json`, `packages/`, `scripts/`, `.github/` and `.nojekyll` sit at the top level), push to `main`, then enable Pages (Settings -> Pages -> Deploy from a branch -> `main` / `/ (root)`). The `pho` client already points at `Lumina-hc/photon-index`; nothing else needs configuring.

## Layout

| Path | Purpose |
| --- | --- |
| `index.json` | Generated aggregate index consumed by `pho search` / `pho add <name>` / `pho update` |
| `packages/<name>.json` | One entry per package (the source of truth) |
| `schema.json` | JSON Schema for entries and the index |
| `scripts/scan.py` | Auto-discovers GitHub repos tagged with the `luminalang-package` topic |
| `scripts/build_index.py` | Validates `packages/*.json` and rebuilds `index.json` |
| `.github/workflows/update.yml` | Daily + manual scan and rebuild, commits the result |
| `.github/workflows/validate.yml` | Validates every pull request |

## How `pho` reaches it

`pho` tries three mirrors in order and falls back to the others on failure:

1. `https://cdn.jsdelivr.net/gh/Lumina-hc/photon-index@main/index.json`
2. `https://raw.githubusercontent.com/Lumina-hc/photon-index/main/index.json`
3. `https://lumina-hc.github.io/photon-index/index.json` (GitHub Pages, also serves `schema.json`)

Results are cached in `~/.photon/index.json` (or `$PHOTON_HOME/index.json`), so `search` and `add <name>` work offline with the last good index. `pho update` forces a refresh. Override the mirror list with `PHOTON_INDEX=url1,url2` or point it at a local file for testing.

## Publishing a package

1. Put `lumina.toml` at the root of a public GitHub repository, with `name`, `version`, `description`, `license`, `authors` and optional `tags` under `[package]`.
2. Tag a release that matches the version: `git tag v1.2.0 && git push --tags`.
3. From the package project run `pho publish` to generate `.photon-publish/packages/<name>.json`, then copy that file into `packages/` here and open a pull request. Or set `GITHUB_TOKEN` and run `pho publish --pr` to open the pull request automatically.
4. CI validates the entry and a maintainer merges it. `pho search <name>` finds it after the next index build.

You can also add the `luminalang-package` topic to your repository and let the daily workflow discover it automatically. Entries with `"pinned": true` are never overwritten by the scanner.

## Serving

- **GitHub Pages**: Settings -> Pages -> Deploy from a branch -> `main` / `/ (root)`. `.nojekyll` keeps the JSON files untouched.
- **jsDelivr**: works automatically for any public GitHub repo and file on `main`; it also gives global CDN caching for free.
- **raw.githubusercontent.com**: always available, used as a fallback mirror.

No domain, VPS or paid plan is required.