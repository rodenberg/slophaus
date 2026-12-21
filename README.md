# Slophaus

A desktop Git client for macOS: one window, repositories as tabs, a commit graph, staging by file, hunk or line, and every Git operation shown before and logged after it runs. Built on the structure of [Overdrive](https://github.com/on-overdrive/overdrive) (Go + Wails v3, Angular 22). The name is a joke; the app is a straight Git client.

`plan.md` is the full plan. This file says what is built so far.

## Build and run

You need Go 1.26+, Node 22+ and the Wails v3 CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`).

```bash
cd frontend && npm ci && cd ..
wails3 task dev        # run with hot reload
wails3 task test       # Go and frontend tests
wails3 task bindings   # after changing a bound Go method
```

To try a build against a throwaway data folder (it never touches the real one):

```bash
SLOPHAUS_DATA_DIRECTORY=/tmp/slophaus-data ./bin/slophaus ~/Code/some-repository
```

## Layout

Same rules as Overdrive (`docs/conventions.md` there): vertical feature slices in `src/features/<name>` that never import each other, shared types in `src/domain`, helpers in `src/shared`, wiring only in `src/app`. Every git command goes through `src/shared/gitcommand`; every write goes through the operations queue in `src/features/operations` (one write at a time per repository, logged, cancellable, with typed failures).

## Status against the plan

Built and tested (Go tests drive the real `git` against throwaway repositories; the UI was checked by hand in the running app):

| Area | State |
|---|---|
| M0 spikes | Askpass round trip through the helper channel works with real `git` (HTTPS credentials). Sequence and message editor round trip for interactive rebase works (reword, squash, drop, edit + continue). Minimum Git set at 2.38 and checked at launch. Untrusted repositories run reads with `core.fsmonitor`, `diff.external` and `protocol.ext` neutralized |
| M1 Browse | Repositories tab with groups, pins, hide, scan, missing folders. Tabs restored on launch. Sidebar with branches as folders, tags, remotes, stashes, worktrees, filter. History with Overdrive's lane layout, two-step loading (topology, then rows from a long-lived `cat-file --batch`), virtual list, labels, details, per-parent diffs, two-commit compare. Command palette. Themes, light and dark, orange accent |
| M2 Daily loop | Stage, unstage and discard by file, hunk and line (untracked files included). Commit with amend, sign-off, skip hooks, push after, recent messages, template, protected branch warning. Clone with progress and cancel, create, add. Fetch, pull, push with options, a push plan that spots a rejected push before it runs, background fetch. Branches and tags (create, checkout with stash or discard, rename on remote, delete with unmerged commits listed, upstream). Stashes (save, apply, pop, rename, branch, per-file apply, three-group view). Safety stash before destructive actions, with Undo. Activity log. File watcher (1.5 s poll for the repository in front, 30 s for the others) |
| M3 Integrate | Merge, rebase, interactive rebase dialog, cherry-pick, revert, reset (soft, mixed, hard with safety stash), fixup and squash into a commit. Sequence banner with Continue, Skip and Abort, also for sequences started in a terminal. Conflicts: take a side, per-block choices with tinted sides, edit, external merge tool, mark resolved. Command preview in every dialog. Git flow: initialize, start and finish feature, release and hotfix, resumable after a conflict |
| M4 Parity, part | Search (message, author, file name, content, hash, with filters). Blame with age colors and file history following renames. Worktrees. Remotes and repository settings. Patches and archive. Custom actions with `{ask:...}` questions and approved repository action files. Issue link patterns |

Not built yet:

- Submodules, subtrees and Git LFS management (LFS pointers are detected in diffs; `git-lfs` presence is checked).
- Hosting accounts and the remote repository list (F-ACCT).
- The terminal panel. "Terminal" opens the system terminal instead; the bottom panel holds the activity log only.
- Plugins, the update feed, notifications outside the window, separate windows per repository, the advanced pane layout, icon sets (the toolbar uses the Phosphor line icons, the default the plan picks until the glossy set's license is known).
- Topology streaming in batches: the graph loads in one call (fine for tens of thousands of commits; the 100,000 commit target is not measured).
- SSH host key prompts and GPG pinentry from the app are wired through the same askpass channel but not tested.
- Publishing work in section 17.4: name and license checks, signing, notarization, release pipeline.

## License

MIT. Contains code from Overdrive, MIT licensed; see `LICENSE`.
