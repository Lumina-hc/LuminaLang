# registry/ (staging copy of photon-index)

The live registry is [Lumina-hc/photon-index](https://github.com/Lumina-hc/photon-index),
browsable at <https://lumina-hc.github.io/photon-index/> and read by `pho` from
`index.json`. This folder keeps a copy of its contents next to the compiler so
the entry format, scripts and workflows can be reviewed in one place; the GitHub
repository is the source of truth once the two differ.

Sync is manual: edit here and copy over, or edit there and copy back. Never
hand-edit `index.json` in either place — run `python scripts/build_index.py`
after touching `packages/`. The full documentation for authors lives in the live
repository's README.

## Layout

| Path | Purpose |
| --- | --- |
| `index.html` | Browsable package list (the Pages landing page) |
| `index.json` | Generated aggregate index consumed by `pho search` / `pho add <name>` / `pho update` |
| `packages/<name>.json` | One entry per package (the source of truth) |
| `schema.json` | JSON Schema for entries and the index |
| `scripts/scan.py` | Auto-discovers GitHub repos tagged with the `luminalang-package` topic |
| `scripts/build_index.py` | Validates `packages/*.json` and rebuilds `index.json` |
| `.github/workflows/update.yml` | Daily + manual scan and rebuild, commits the result |
| `.github/workflows/validate.yml` | Validates every pull request |

## How `pho` reaches it

`pho` tries three mirrors in order and falls back to the next one on failure:

1. `https://lumina-hc.github.io/photon-index/index.json` — GitHub Pages, rebuilt on every push
2. `https://cdn.jsdelivr.net/gh/Lumina-hc/photon-index@main/index.json` — jsDelivr CDN (caches `@main` for up to 12 h)
3. `https://raw.githubusercontent.com/Lumina-hc/photon-index/main/index.json` — authoritative, no CDN

Results are cached in `~/.photon/index.json` (or `$PHOTON_HOME/index.json`), so
`search` and `add <name>` work offline with the last good index. `pho update`
forces a refresh. Override the mirror list with `PHOTON_INDEX=url1,url2` or point
it at a local file for testing.

## Publishing a package

1. Put `lumina.toml` at the root of a public GitHub repository, with `name`, `version`, `description`, `license`, `authors` and optional `tags` under `[package]`.
2. Tag a release that matches the version: `git tag v1.2.0` then `git push origin v1.2.0`.
3. From the package project run `pho publish` to generate `.photon-publish/packages/<name>.json`, then copy that file into `packages/` and open a pull request. Or set `GITHUB_TOKEN` and run `pho publish --pr` to open the pull request automatically.
4. CI validates the entry and a maintainer merges it. `pho search <name>` finds it after the next index build.

You can also add the `luminalang-package` topic to your repository and let the
daily workflow discover it. Entries with `"pinned": true` are never overwritten
by the scanner.
