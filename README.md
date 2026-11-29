# clutter-away

Find and clear build artifacts and caches across all your projects, grouped by
git repository and worktree, without ever touching work you haven't committed.

## Install

```sh
curl -fsSL https://github.com/samishal1998/clutter-away/releases/latest/download/install.sh | sh
```

Linux and macOS, amd64 and arm64. Set `CLUTTER_AWAY_VERSION=v0.1.0` to pin a
release, or `CLUTTER_AWAY_BIN_DIR` to choose where it goes (default
`~/.local/bin`). The archive is checked against the release's `SHA256SUMS`.
From source: `go install github.com/samishal1998/clutter-away@latest`.

## Usage

```sh
clutter-away ~/projects            # interactive TUI
clutter-away scan ~/projects       # report only (add --json, --all)
clutter-away clean ~/projects -n   # dry run
clutter-away clean ~/projects      # delete safe items (asks first; -y to skip)
clutter-away status ~/projects --dirty   # repos/worktrees with uncommitted or unpushed work
```

Common flags: `--eco node,rust`, `--depth 6`, `--no-worktrees`,
`clean --kind node_modules,target --min-size 100MB --include-caution`.

## Safety model

Each artifact is judged **individually by git**, not by whether the repo is
dirty:

| | meaning | default |
|---|---|---|
| ✓ **safe** | gitignored, or an unambiguous artifact (`node_modules`, stamped cargo `target/`) outside any repo | selected |
| ! **caution** | untracked but *not* gitignored (shows in `git status`, so it might be work you meant to commit), an ambiguous name like `dist/` outside git, a nested `.git` inside, or git could not be queried | opt-in |
| ✗ **blocked** | git tracks files inside it, so it's part of the project and not clutter | never deleted |

Also:
- Symlinks are never followed or offered.
- Right before deletion, every item is **re-checked with git**. If something was
  committed or un-ignored since the scan, it is skipped.
- Linked worktrees (`git worktree add`) are grouped under their repo, even if
  they live outside the scanned directory.

## What it cleans

**Node** (npm / pnpm / yarn / bun, detected from `packageManager` or lockfiles,
including workspace roots): `node_modules`, `.pnpm-store`, `.yarn/cache`,
`.yarn/unplugged`, `.next`, `.nuxt`, `.svelte-kit`, `.turbo`, `.parcel-cache`,
`.vite`, `.angular`, `.docusaurus`, `.expo`, `.nx/cache`, `.output`,
`.vercel/output`, `.cache`, `.eslintcache`, `*.tsbuildinfo`, `.nyc_output`,
`coverage`, `storybook-static`, `dist`, `build`, `out`.

**Rust**: `target/` (marked unambiguous when Cargo's `CACHEDIR.TAG` is present).

## TUI keys

`space` select · `enter` expand/collapse · `a` select all safe · `n` select none ·
`d` clean selected · `e` show empty · `E`/`C` expand/collapse all · `r` rescan ·
`?` help · `q` quit

## Layout

```
internal/detect   ecosystem detectors (add a language = add a Detector)
internal/gitinfo  worktree roots, status, worktree list, tracked/ignored checks
internal/scan     discovery, grouping, sizing, safety classification
internal/clean    deletion with pre-flight + git re-check
internal/cli      cobra commands
internal/tui      bubbletea UI
```

## Releasing

Push a tag: `git tag v0.1.0 && git push origin v0.1.0`. The `release` workflow
tests, builds static binaries for linux/darwin × amd64/arm64, publishes them
with `SHA256SUMS` and `install.sh`, then installs the release with `curl | sh`
on Linux x64, Linux arm64 and macOS to prove it works.
