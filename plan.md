# Slophaus - Plan

Status: draft for review, 2026-12-20. Nothing is built yet. Open questions 1, 2, 8 and 11 are answered (section 18): it will be published, Mercurial is dropped, git flow comes first among the workflow features, and the three-way conflict editor moves to 1.1. The name is Slophaus, chosen 2026-12-20 after two earlier names (Gitly, then Gitter) turned out to be taken. The project folder in the notebook is still called Gitly.

Name: **Slophaus** (binary and data folder `slophaus`), chosen 2026-12-20. The name is a joke about AI-written code. The app itself is a straight Git client, and nothing in it depends on the joke. Earlier drafts called it Gitly, then Gitter.

A desktop Git client built on the same structure as [Overdrive](https://github.com/on-overdrive/overdrive) (Go + Wails v3 backend, Angular frontend, local-first, themeable). Version 1 matches what [Sourcetree](https://www.sourcetreeapp.com/) does for Git, in one codebase, with a window that can be rearranged and restyled.

## Contents

1. Summary
2. Goals and non-goals
3. Sourcetree: what we have to match
4. What we take from Overdrive
5. Concepts
6. Feature specification
7. UI specification (with mockups)
8. Data model
9. Settings and configuration
10. Backend architecture
11. Frontend architecture
12. Customization
13. Keyboard shortcuts and commands
14. Errors and edge cases
15. Security and privacy
16. Testing
17. Build, packaging and milestones
18. Risks and open questions
19. Sources

---

## 1. Summary

**What it is.** One window. Open repositories as tabs. For each one: a sidebar with branches, tags, remotes, stashes, submodules and worktrees, a toolbar with the everyday actions, and three views (File status, History, Search). Stage by file, hunk or line. Commit, fetch, pull, push. Branch, merge, rebase (plain and interactive), cherry-pick, revert, reset, tag, stash. Resolve conflicts by taking a side, editing the file, or opening an external merge tool (a built-in three-way editor follows in 1.1). Git flow, submodules, subtrees, LFS, patches, blame, file history, custom actions.

**Why build it.** Sourcetree is free and does a lot, but it is two separate apps (Mac and Windows) with uneven features, it is slow on large repositories, and it still has no worktrees, reflog, bisect, command palette or built-in merge editor (section 3). The paid clients that fix this cost $60 to $130. Overdrive already contains a good part of a Git client: a runner for the `git` program, a diff parser, hunk staging, a commit graph, branch and tag actions, worktrees, and a three-way capable editor. Section 4.2 lists what is there.

**How it is built.** Fork the Overdrive skeleton (MIT licensed): the Wails v3 bootstrap, the SQLite and migrations layer, the settings table, the Keychain secret store, the event bus, themes, plugins, the settings page, the command palette, the terminal, the code and merge editors, and the shell layout. Keep and extend its Git features (source control, diffs, worktrees, projects). Drop everything about coding agents. Add the slices a full client needs: history at scale, working copy, synchronization with credential prompts, merging and rebasing, conflicts, stashes, remotes, submodules, LFS, git flow, blame, search, hosting accounts, custom actions.

**Key decisions made in this plan** (each can be changed, they are listed again in section 18):

| Decision | Choice | Why |
|---|---|---|
| Git engine | The installed `git` program, run as a child process. No libgit2, no go-git | Overdrive does this ([gitcommand.go](https://github.com/on-overdrive/overdrive/blob/main/src/shared/gitcommand/gitcommand.go)). Hooks, credential helpers, SSH configuration, LFS and signing then behave exactly as they do in a terminal. A library would have to reimplement each of them |
| Version control systems | Git only | Sourcetree also does Mercurial. Dropped (decided 2026-12-20) |
| Passwords and passphrases | Git asks through `GIT_ASKPASS` and `SSH_ASKPASS`, which point at the Slophaus binary. It shows a prompt in the window. Git's own credential helper stores the answer | No credential code of our own to get wrong. Works with the macOS Keychain helper people already have |
| Interactive rebase | The dialog builds the todo list. Git gets it through `GIT_SEQUENCE_EDITOR`, which also points at the Slophaus binary | The standard way for a GUI to drive `git rebase -i` without a terminal |
| Conflicts | v1: take ours or theirs, edit the file with its markers highlighted, or open an external merge tool. A built-in three-way editor on CodeMirror's merge extension comes in 1.1 (decided 2026-12-20) | Matches Sourcetree in v1 and saves about a week. The editor is still Sourcetree's most quoted gap, so it is first in 1.1 |
| Git flow | Implemented in Go with plain `git` commands, reading and writing the same `gitflow.*` configuration keys as the git-flow extension. Built in M3, ahead of submodules, subtrees and LFS | No extra program to install, and a repository set up in Sourcetree keeps working. It is the workflow feature I use most (decided 2026-12-20) |
| Commit graph | Overdrive's lane layout, fed in two steps: topology first (hash and parents), details for the rows on screen | The layout is written and tested. Two steps keep a 100,000 commit history scrollable. Untested at that size (M0 spike) |
| Repository list | Overdrive's `projects` feature, renamed: groups, pins, order, avatar color and letter | It is the same thing as Sourcetree's bookmarks |
| Beyond Sourcetree in v1 | Worktrees, command palette, command preview, activity log, safety stash | Worktrees and the palette come almost free from Overdrive. The rest are small and remove real fear |
| Later (v1.1) | The three-way conflict editor, reflog and undo, bisect, LFS locking, pull request list, stale branch cleanup, Windows and Linux builds | Sourcetree has none of the first four. Not needed for parity |
| Hosting accounts | Token in the Keychain. GitHub, GitLab, Bitbucket, Azure DevOps, Gitea: list and clone repositories, open "create pull request" in the browser | Sourcetree parity. Overdrive already has API clients for three of the five |
| Look | Overdrive's design tokens with an orange accent. Toolbar icons from the collection in `~/Resources/Icons`, with a line icon set as the alternative | The request. The glossy icons can only ship if their license allows it, which I do not know yet (17.4). Until that is settled the line set is the default in published builds |
| App settings | Overdrive's pattern: `settings` table, `localStorage`, Keychain, files, tables (section 9) | It works and the settings page is already built for it |
| Platform | macOS first. The code stays cross-platform | It is what I use. Windows needs its own credential and terminal work |
| Distribution | Published, with signed and notarized macOS builds (decided 2026-12-20). I assumed open source and free, which is not decided (open question 13) | Section 17.4 lists what publishing adds. The name, the icon license and Slophaus's own license have to be settled first |

---

## 2. Goals and non-goals

### Goals

- Do everything Sourcetree does for Git. Section 3.1 is the checklist, and every row has a milestone.
- Make the daily loop fast: see what changed, stage part of it, commit, push. Each of those is one click or one shortcut.
- Stay responsive on large repositories. Targets, not yet measured: History opens in under 1 second on 100,000 commits, File status in under 1 second on 50,000 files.
- Never lose work silently. Anything that discards changes says what it will discard, and a safety stash is kept (section 6.20).
- Show what it does. Every action can show the `git` commands it will run, and every command that ran is in the activity log with its output.
- Be rearrangeable: toolbar contents and icons, sidebar sections, layout of the views, themes, fonts, density, shortcuts, custom actions, plugins (section 12).
- Look and behave like Overdrive: dark and light, command palette, rebindable shortcuts.
- No account, no telemetry. The only network traffic is `git` talking to your remotes, the hosting API calls you set up, and the update check.
- Be fit to publish: signed and notarized builds, updates, documentation, and a first run that works for someone who has never seen it (section 17.4).

### Non-goals (v1)

- No Mercurial.
- No code review inside the app. A pull request opens in the browser. A read-only list of pull requests is v1.1.
- No AI features (commit message writing, review, conflict solving). Overdrive's agent features are removed, not hidden.
- No issue tracker integration beyond turning issue keys in commit messages into links.
- No hosting of anything, no sync of settings between computers.
- No bundled Git. Slophaus uses the one installed (open question 4).
- No Windows or Linux release in v1. Nothing in the code should prevent one.

---

## 3. Sourcetree: what we have to match

Researched on 2026-12-20 against Atlassian's knowledge base and the cumulative release notes for Mac 4.2.21 and Windows 3.4.33 (links in section 19). Atlassian's written documentation is thin, so several rows rest on release notes. "Not verified" means I found no Atlassian page that states it. It does not mean the feature is missing, and those rows should be checked in the app before they are treated as specification.

Latest versions: Mac 4.2.21 (late November 2026), Windows 3.4.33 (31 October 2026). The two are separate codebases.

### 3.1 Feature parity

Phase: **M1** to **M5** are the milestones of section 17 and together make version 1. **1.1** comes after. **No** means left out on purpose.

| Area | What Sourcetree does | Slophaus | Phase |
|---|---|---|---|
| Repository list | Mac: a browser window with Local and Remote tabs, groups, reorder. Windows: a bookmarks column | Repositories tab with groups, pins, drag to reorder, status per repository (F-REPO) | M1 |
| Tabs | One tab per open repository | The same, plus the option of separate windows | M1 |
| Clone, add, create | From a URL or from an account's repository list. Skip submodules on clone | The same, plus depth, branch, LFS and a preview of the command (F-CLONE) | M1 (add), M2 (clone, create) |
| Hosting accounts | Bitbucket Cloud and Server, GitHub and Enterprise, GitLab, Azure DevOps. Several accounts | GitHub, GitLab, Bitbucket, Azure DevOps, Gitea, each with a custom host (F-ACCT) | M4 |
| Remote repository list | List and search per account, clone, create a remote repository | List, search, clone. Creating a remote repository is 1.1 | M4 |
| File status view | Staged and unstaged lists, checkboxes, filter, sort, flat or tree, three staging modes | The same (F-STATUS) | M1 (read), M2 (stage) |
| History view | Graph, commit details, file list, diff | The same (F-HIST) | M1 |
| Graph options | All or current branch, show remote branches, date or ancestor order | The same, plus first-parent only and hide a branch | M1 |
| Search view | Commit message, author, file changes | Message, author, file name, file content, hash, with branch, date and path filters (F-SEARCH) | M4 |
| Stage by file, hunk, line | Yes | Yes. Overdrive has file and hunk. Line is new (F-STAGE) | M2 |
| Discard file, hunk, line | Yes. Also "reverse" a hunk or line of a past commit | Yes, both | M2, M3 (reverse) |
| Commit options | Amend, sign-off, GPG sign, bypass hooks, push immediately, commit as another author, templates, recent messages. Several are only evidenced on Mac | All of them, plus SSH signing (F-COMMIT) | M2 |
| Stash | Message, keep staged changes, apply, delete after applying, stash selected files, include untracked | The same, plus apply one file and branch from a stash (F-STASH) | M2 |
| Branches | Create, checkout, track a remote branch, delete, force delete | The same, plus rename (local and remote). Rename in Sourcetree is not verified (F-BRANCH) | M2 |
| Merge | Merge dialog, no-fast-forward option. Squash and log options are not verified | Fast-forward, no-fast-forward, squash, no-commit, with a preview (F-MERGE) | M3 |
| Rebase | From the sidebar and the log menu, with Continue and Abort | The same, plus skip and autostash (F-REBASE) | M3 |
| Interactive rebase | Reorder, squash, edit message, delete, amend, autosquash, undo inside the dialog | The same, plus fixup and drop shown as their own actions (F-IREBASE) | M3 |
| Cherry-pick | Yes | Yes, one or several commits, with or without committing | M3 |
| Revert ("reverse commit") | Yes | Yes | M3 |
| Reset | Reset the current branch to a commit, with a mode | Soft, mixed, hard, with a safety stash on hard | M3 |
| Reset a file to a commit | Yes ("Reset to commit" on files) | Yes | M3 |
| Tags | Annotated or lightweight, move, remove, push one tag, offer to delete the remote tag | The same, plus signed tags | M2 |
| Fetch | All remotes, prune, all tags | The same | M2 |
| Pull | Remote and branch, rebase instead of merge (implied in release notes, not verified) | Merge, rebase or fast-forward only, autostash, submodules | M2 |
| Push | Branch table, tracking, all tags, force with lease (enabled in preferences) | The same (F-SYNC) | M2 |
| Conflict resolution | Use mine, use theirs, open in an external merge tool, mark resolved | The same, plus editing the file with its markers highlighted. A built-in three-way editor is 1.1 (F-CONFLICT) | M3, then 1.1 |
| External diff and merge tools | A list of known tools and a custom command | The same (F-TOOLS) | M3 |
| Git flow | Initialize, start and finish feature, release, hotfix | The same, without needing the git-flow extension (F-FLOW) | M3 |
| Submodules | Add, initialize, update on pull and checkout, recursive | The same, plus change URL and remove (F-SUB) | M4 |
| Subtrees | Add or link a subtree, squash option | Add, pull, push (F-SUBTREE) | M4 |
| Git LFS | Initialize, track patterns, pull, fetch, prune | The same (F-LFS) | M4 |
| Git LFS locking | Not supported | Lock, unlock, show locks | 1.1 |
| Blame | Yes (called Annotate until Mac 4.2.20) | Yes, colored by age, with whitespace and moved-line options (F-BLAME) | M4 |
| File history ("Log selected") | Yes | Yes, following renames | M4 |
| Open a file | Open the selected version, show in Finder, open in the terminal | The same, plus open in an editor (Overdrive's editor list) | M2 |
| Custom actions | A script with parameters, shown in menus. Shortcuts on Windows | The same on every target (commit, branch, tag, file, stash), with shortcuts and toolbar buttons (F-ACTION) | M4 |
| Patches | Create from commits or the working copy, apply | The same | M4 |
| Archive | Yes | Yes (zip or tar of a commit) | M4 |
| Background fetch and notifications | Refresh on file changes, refresh remote status in the background, notify on new commits (Mac) | The same (F-WATCH, F-NOTIFY) | M2, M5 |
| SSH keys | Mac: a helper that generates and configures keys. Windows: PuTTY keys | Uses your SSH agent and configuration. A "create a key" helper is 1.1 | M2 |
| Embedded or system Git | A switch, and Windows can update the embedded one | System Git only, with a picker when several are installed | M1 |
| Credentials | Its own helper plus the Keychain | Git's credential helper, with our prompt (F-AUTH) | M2 |
| Terminal button | Opens the system terminal at the repository | Opens a terminal panel inside the window, or the system terminal (F-TERM) | M2 |
| Create pull request | Opens the hosting site | The same | M4 |
| Issue links | Jira and Crucible links in commit text (Mac) | Link patterns per repository, for any tracker | M4 |
| Avatars | Gravatar, with a switch | Initials by default. Gravatar and hosting avatars are opt-in, because they send email hashes out | M5 |
| Themes | Automatic, light, dark | Light, dark, system, JSON themes, accent, icon sets (F-LOOK) | M1, M5 |
| Mercurial, hg-flow | Yes | No | No |
| Bisect | Not supported (request closed, 113 votes) | Start, good, bad, skip, with the graph narrowing | 1.1 |
| Reflog | Not supported (request closed) | A reflog view, and undo built on it | 1.1 |
| Worktrees | Not supported (requests since 2015) | List, add, remove, open in a tab (F-WORKTREE) | M4 |
| Command palette | None found in the release notes | Yes (F-CMD) | M1 |
| Undo of Git operations | None found | 1.1, with the reflog view | 1.1 |

### 3.2 What people complain about

| Complaint | Evidence | What Slophaus does about it |
|---|---|---|
| Slow on large repositories and large change sets | A bug open since 2019 for staging that hangs with LFS binaries ([SRCTREE-6538](https://jira.atlassian.com/browse/SRCTREE-6538)). Hacker News comments from 2015 to 2017 | Virtual lists, lazy commit details, no diff for large or binary files until asked, one long-lived object reader (section 10.4) |
| Hangs and crashes | 4.2.14 hanging on macOS 26.1 ([community thread](https://community.atlassian.com/forums/discussion/3150086/sourcetree-4-2-14-297-under-macos-26-1-tahoe-hangs)) | Git runs in child processes off the interface thread. Every command has a timeout and a Cancel button |
| The Windows app is worse than the Mac app | A July 2026 thread ([community](https://community.atlassian.com/forums/discussion/3260525/why-is-the-windows-version-of-sourcetree-which-is-my-favorite-git-ui-on-mac-so-much-worse)). They are separate codebases | One codebase. A Windows build is later, but it would be the same app |
| Sign-in and registration | "Mandatory Atlassian Signin is Really Annoying", 92 votes, closed ([SRCTREE-3452](https://jira.atlassian.com/browse/SRCTREE-3452)). Whether the current versions still require it is not verified | No account, ever |
| No worktrees | Requests since 2015 ([SRCTREE-3204](https://jira.atlassian.com/browse/SRCTREE-3204)). A 2026 comment ties it to coding agents | In v1 |
| No bisect, no LFS locking | 113 and 129 votes, both closed ([SRCTREE-1125](https://jira.atlassian.com/browse/SRCTREE-1125), [SRCTREE-4663](https://jira.atlassian.com/browse/SRCTREE-4663)) | 1.1 |
| Weak keyboard support | A Reddit comment from 2025 ([r/git](https://www.reddit.com/r/git/comments/1iuntqb/how_is_sourcetree_the_most_known_git_client_while/)) | Every action is a command with a rebindable shortcut, and the palette reaches all of them |
| No built-in merge tool | Teams leaving for GitKraken over it (Hacker News, 2017) | The three-way editor, in 1.1. Version 1 matches Sourcetree here |

Most of the sharp public complaints are from 2015 to 2019. The 2025 and 2026 ones are on Atlassian's own forum.

### 3.3 The other clients

What each has that Sourcetree lacks. Prices as found on 2026-12-20.

| Client | Has that Sourcetree lacks | Price |
|---|---|---|
| [Fork](https://git-fork.com/) (Mac, Windows) | Worktrees, reflog "lost commits", bisect, LFS locks, a quick launch palette, a three-column conflict resolver, image diffs, AI commit messages | $59.99, free evaluation |
| [Tower](https://www.git-tower.com/features/all-features) (Mac, Windows) | Undo with `Cmd+Z`, worktrees, reflog, drag and drop rebase, a conflict wizard, image diffs | $69 to $149 per user per year |
| [GitKraken](https://www.gitkraken.com/pricing) (Mac, Windows, Linux) | A merge tool with an output editor, worktrees, undo and redo, a palette, visual rebase, a built-in terminal, AI | Free for local and public repositories, then $10 per seat per month |
| [Sublime Merge](https://www.sublimemerge.com/) (Mac, Windows, Linux) | A merge tool, search as you type, a palette, shows the Git commands it runs, speed | $99 personal |
| [GitHub Desktop](https://github.com/desktop/desktop) (Mac, Windows) | Worktrees, drag and drop cherry-pick, squash and reorder, undo the last commit. Otherwise smaller than Sourcetree | Free, MIT |
| [GitUp](https://github.com/git-up/GitUp) (Mac) | Undo and redo for almost everything, snapshots, a reflog browser, a commit splitter, editing on the graph | Free, GPL v3 |

### 3.4 Where Slophaus can be different

1. **One app.** Same features and same window on every platform it later ships on.
2. **It shows its work.** A command preview before multi-step actions and an activity log after. Sublime Merge is the only client above that does this.
3. **It is rearrangeable.** None of the clients above lets you edit the toolbar, swap the icon set, move the commit box, reorder the sidebar and load plugins. Overdrive's themes and plugins make this cheap.
4. **Worktrees are first class,** which matters more now that coding agents work in them.
5. **It is light.** Overdrive is a 9 MB download with no bundled browser. A Git client built the same way should be in that range. Not measured.

---

## 4. What we take from Overdrive

Overdrive was reviewed at commit `e33df1e` (release 0.25.0) in `~/Work/misc/overdrive`. It is MIT licensed, so its code can be copied with the license notice kept.

### 4.1 How Overdrive is put together

| Layer | What Overdrive does | Reference |
|---|---|---|
| Stack | Go 1.26, [Wails v3](https://v3.wails.io/) (system webview, no bundled Chromium, about a 9 MB download), Angular 22 (zoneless, standalone components, signals), SQLite through the pure Go `modernc.org/sqlite` driver (no cgo) | [go.mod](https://github.com/on-overdrive/overdrive/blob/main/go.mod), [package.json](https://github.com/on-overdrive/overdrive/blob/main/frontend/package.json) |
| Entry point | `main.go` embeds `frontend/dist` and calls `app.Run`. Subcommands of the same binary (`hook`, `terminal-host`, the command line) run without a window | [main.go](https://github.com/on-overdrive/overdrive/blob/main/main.go) |
| Layout | Vertical feature slices. `src/features/<name>` owns its model, its repository and the service bound to the frontend. `src/domain` holds entities shared by several features. `src/shared` holds helpers without business rules. `src/app` only wires things together | [docs/conventions.md](https://github.com/on-overdrive/overdrive/blob/main/docs/conventions.md) |
| Rule | A feature never imports another feature. It declares the interface it needs in a `ports.go`, and `src/app` supplies an adapter | [src/app/services.go](https://github.com/on-overdrive/overdrive/blob/main/src/app/services.go) |
| Frontend calls | Every exported method of a bound Go service becomes a typed TypeScript function. The generated bindings in `frontend/bindings` are committed and rebuilt with `wails3 task bindings` | [Taskfile.yml](https://github.com/on-overdrive/overdrive/blob/main/Taskfile.yml) |
| Events | Features publish on an in-process event bus. `src/app/event_bridge.go` forwards every event to the frontend under the same name | [eventbus.go](https://github.com/on-overdrive/overdrive/blob/main/src/shared/eventbus/eventbus.go) |
| Errors | `shared/failures` defines a `Failure` with a `kind` and a message for the user. The frontend reads the kind and reacts to it | [failures.go](https://github.com/on-overdrive/overdrive/blob/main/src/shared/failures/failures.go) |
| Database | One SQLite file in the user configuration folder, numbered `.sql` migrations embedded in the binary | [database.go](https://github.com/on-overdrive/overdrive/blob/main/src/shared/database/database.go) |
| Secrets | A `secrets.Store` interface. On macOS it uses the login Keychain | [secrets.go](https://github.com/on-overdrive/overdrive/blob/main/src/shared/secrets/secrets.go) |
| Frontend layout | `core/` (runtime bridge, theme, shortcuts, app-wide stores), `shared/` (presentational components), `features/<name>/` (components plus a signal store) | [docs/conventions.md](https://github.com/on-overdrive/overdrive/blob/main/docs/conventions.md) |
| Shell | A CSS grid: title bar (52 px), sidebar (264 px, resizable), main area, optional side panel, optional bottom panel, status bar (32 px) | [workspace-shell](https://github.com/on-overdrive/overdrive/tree/main/frontend/src/app/features/workspace-shell) |
| Panes | The main area is a tree of panes that can be split, resized and rearranged by dragging, saved per task | [features/layout](https://github.com/on-overdrive/overdrive/tree/main/frontend/src/app/features/layout) |
| Look | Design tokens as CSS custom properties ("graphite"): colors, a 4 px spacing grid, three radii, system sans font, JetBrains Mono, Phosphor icons as a font | [styles.css](https://github.com/on-overdrive/overdrive/blob/main/frontend/src/styles.css) |
| Themes | JSON files that override tokens. Bundled, user and plugin themes. One theme is remembered per appearance | [docs/plugins.md](https://github.com/on-overdrive/overdrive/blob/main/docs/plugins.md) |
| Plugins | A folder with a `plugin.json`. Version 1 is declarative (themes, stylesheets, status bar items, commands). Version 2 runs code in sandboxed frames behind permissions the user approves | [docs/plugins.md](https://github.com/on-overdrive/overdrive/blob/main/docs/plugins.md) |
| Commands | A `CommandRegistry` holds every command with an identifier, a title, a group and a default shortcut. The palette (`Cmd+K`) lists them, the settings rebind them | [command-registry.ts](https://github.com/on-overdrive/overdrive/blob/main/frontend/src/app/core/shortcuts/command-registry.ts) |
| Terminals | Real terminals (a PTY per shell, xterm.js in the window) hosted in a separate process so they survive an update | [features/terminals](https://github.com/on-overdrive/overdrive/tree/main/src/features/terminals) |
| Updates | Checks GitHub releases, downloads in the background, applies on restart | [features/updates](https://github.com/on-overdrive/overdrive/tree/main/src/features/updates) |
| Conventions | Full words, no abbreviations (`repository`, not `repo`). Small components (about 150 lines). Tests next to the code, table-driven for parsers. Conventional Commits | [docs/conventions.md](https://github.com/on-overdrive/overdrive/blob/main/docs/conventions.md) |

### 4.2 The Git code Overdrive already has

This is what makes Slophaus different from the other three plans: a real part of the product exists. Overdrive needs Git to manage the worktree of each agent task, so it has a working, tested core.

| Overdrive part | What it does today | In Slophaus |
|---|---|---|
| [`shared/gitcommand`](https://github.com/on-overdrive/overdrive/blob/main/src/shared/gitcommand/gitcommand.go) | Runs `git` in a folder with `LC_ALL=C` and `GIT_TERMINAL_PROMPT=0`, returns the output, and turns a failure into its most useful line (`Reason`) | Keep. Add streamed output, progress, cancellation, the prompt helpers and a write lock per repository (10.3) |
| `shared/gittest` | Builds throwaway repositories for tests | Keep, add fixtures (merge, conflict, submodule, LFS pointer) |
| [`features/sourcecontrol/service.go`](https://github.com/on-overdrive/overdrive/blob/main/src/features/sourcecontrol/service.go) | Stage and unstage files, stage, unstage and discard a hunk (by building a patch and running `git apply`), discard files, commit, push (never forces, sets the upstream on the first push), branch status with ahead and behind | Becomes the base of `workingcopy`. Add line staging, commit options, full status |
| [`history.go`](https://github.com/on-overdrive/overdrive/blob/main/src/features/sourcecontrol/history.go), [`commit_details.go`](https://github.com/on-overdrive/overdrive/blob/main/src/features/sourcecontrol/commit_details.go) | `git log` with a separator format, references per commit, all branches or one, a limit. Commit details with changed files and line counts | Becomes the base of `history`. Add the two-step load, ordering, search |
| [`commit_actions.go`](https://github.com/on-overdrive/overdrive/blob/main/src/features/sourcecontrol/commit_actions.go) | Checkout a commit or a branch, list branches, create a branch, create and delete a tag, cherry-pick, revert, rename a branch locally and on the remote | Split between `references` and `integration` |
| [`synchronization.go`](https://github.com/on-overdrive/overdrive/blob/main/src/features/sourcecontrol/synchronization.go) | Fetch, pull, pull with rebase, a background fetch interval, a network timeout | Becomes `synchronization`. Add the dialogs' options, progress and prompts |
| [`stale_branches.go`](https://github.com/on-overdrive/overdrive/blob/main/src/features/sourcecontrol/stale_branches.go) | Finds old or merged branches, protects named ones, deletes and restores them | Keep as it is, ships in 1.1 |
| [`features/diffs`](https://github.com/on-overdrive/overdrive/tree/main/src/features/diffs) | Parses unified diffs into files, hunks and numbered lines. Staged, unstaged and "against a base" diffs. Untracked files shown as one added hunk. Binary detection. Both versions of an image. A watcher that polls a fingerprint of `HEAD` and `git status` every 1.5 seconds | Keep. Add commit and stash diffs, context size, whitespace options, word highlights |
| [`domain/diff.go`](https://github.com/on-overdrive/overdrive/blob/main/src/domain/diff.go), [`diff_patch.go`](https://github.com/on-overdrive/overdrive/blob/main/src/domain/diff_patch.go) | The diff types, and `Hunk.Patch`, which writes a one-hunk patch for `git apply` | Keep. Add a patch from a selection of lines |
| [`features/worktrees`](https://github.com/on-overdrive/overdrive/tree/main/src/features/worktrees) | Create, remove, restore and list worktrees. Works out what would be lost before removing one (uncommitted files, commits not on the base) | Keep nearly unchanged. This is the worktree feature Sourcetree never built |
| [`features/projects`](https://github.com/on-overdrive/overdrive/tree/main/src/features/projects) | A list of folders with groups, pins, order, hidden items, avatar color and letter. Add a folder, clone a URL, detect the main branch | Rename to `repositories`. It is the bookmark list |
| [`features/reviews`](https://github.com/on-overdrive/overdrive/tree/main/src/features/reviews) | Parses a remote URL into host, owner and name. API clients for GitHub, GitLab and Gitea. Pull request and check status | Take the remote parser and the clients for `accounts`. The board is 1.1 |
| `features/editors`, `features/files` | Finds installed editors and opens a folder in one. Reads, writes and searches the files of a worktree | Keep |
| [`sshconnections/gatekeeper.go`](https://github.com/on-overdrive/overdrive/blob/main/src/features/sshconnections/gatekeeper.go) | A backend call that publishes a request, waits for the user's decision from the window, and then continues | The model for credential prompts and confirmations |
| [`app/hook_command.go`](https://github.com/on-overdrive/overdrive/blob/main/src/app/hook_command.go) | `overdrive hook <event>`: the same binary, run by another program, reports to the running app over the loopback interface with a token | The model for the askpass and sequence editor helpers (10.5, 10.6) |
| Frontend [`source-control`](https://github.com/on-overdrive/overdrive/tree/main/frontend/src/app/features/source-control) | The commit graph layout ([`commit-graph.ts`](https://github.com/on-overdrive/overdrive/blob/main/frontend/src/app/features/source-control/commit-graph.ts), with tests), commit rows, a history panel, commit details, a commit form, change groups with stage and discard buttons, a branch status bar, a commit menu | The seed of the History and File status views. They are side panel sized today and have to grow into full views |
| Frontend `shared/merge-editor`, `shared/code-editor`, `shared/diff` | CodeMirror 6 with `@codemirror/merge`: a file side by side or unified, syntax colors, picking lines, notes under lines | The diff view, and the base of the three-way editor (1.1) |
| Frontend `projects`, `stale-branches`, `command-palette`, `settings`, `layout`, `terminal` | Clone dialog, groups, avatars, the palette, the settings page, split panes, terminals | Keep, with new content |

What Overdrive does not have, and Slophaus has to build: a full-size history view with a graph that scales, line staging, commit options, credential prompts, merge and rebase with a state machine, the interactive rebase dialog, conflict resolution, stashes, remotes management, submodules, subtrees, LFS, git flow, blame, file history, search, patches, hosting accounts, custom actions, repository tabs, the toolbar.

The mockups in section 7 use this same lane layout: I ported `layOutGraph` into the mockup page, so the graph drawn there is what the real function produces for that history.

### 4.3 The settings pattern

Overdrive has no settings file and no settings struct. Configuration lives in five places, each for one kind of thing:

1. **Preferences: the `settings` table.** A key and value table behind `Get(key)` and `Set(key, value)` ([repository.go](https://github.com/on-overdrive/overdrive/blob/main/src/features/settings/repository.go)). Each feature declares its own `SettingsStore` interface and its own keys named `<feature>.<setting>` (Overdrive's own example: `sourceControl.fetchIntervalMinutes`), with typed getters and setters that fall back to a default.
2. **View preferences: `localStorage`.** Appearance, the theme per appearance, panel widths, shortcut overrides.
3. **Secrets: the Keychain,** through `secrets.Store`.
4. **User content: files and folders.** Themes, plugins, scripts. The user can edit them by hand.
5. **Entities: their own tables,** each with a repository, a service and a frontend store.

The settings screen is a page under the title bar: a 240 px navigation with a search field on the left, one section on the right as cards of rows. Every control applies at once. There is no Save button.

Slophaus adds a sixth place that Overdrive does not need: **Git's own configuration** (`~/.gitconfig` and `.git/config`). Anything Git already has a setting for (name, email, pull behavior, signing key, remotes, git flow prefixes) is read from and written to Git's configuration, never copied into our database. That way the terminal and Slophaus always agree. Section 9 maps every setting.

### 4.4 What we copy, change and drop

| Overdrive part | Action |
|---|---|
| `main.go`, `src/app` (application, services, lifecycle, event bridge, event registry, single instance) | Copy, cut down to our services, add the helper subcommands |
| `src/shared/applicationpaths`, `database`, `eventbus`, `failures`, `secrets`, `executablelookup`, `pathidentity`, `process`, `oneshot` | Copy. Rename the data folder, add our failure kinds |
| `src/shared/gitcommand`, `gittest` | Copy and extend |
| `src/shared/terminalhost`, `terminaltext`, `src/features/terminals` | Copy. One terminal panel per repository tab |
| `src/features/settings`, `themes`, `plugins`, `updates`, `windowchrome`, `notifications`, `editors`, `files` | Copy. Plugins lose the agent contributions and gain repository ones (12.8) |
| `src/features/sourcecontrol`, `diffs`, `worktrees`, `projects` | Copy and reshape (4.2) |
| `src/features/reviews` | Take the remote parser and the API clients |
| `src/features/sshconnections` | Take the gatekeeper pattern only |
| `src/features/layouts` | Copy. Layouts are saved per repository instead of per task |
| Agents, tasks, teams, bots, assistant, conversations, sessions, contexts, usage, schedules, automerge, babysitter, code review, Jira, Linear, dictation, activity, onboarding, ports, project runs, stay awake, the command line | Drop |
| Frontend `core/runtime`, `core/theme`, `core/dialogs`, `core/shortcuts`, `core/plugins`, `core/notifications`, `core/updates` | Copy |
| Frontend `shared/` generic components (icon, icon button, dialog frame, segmented control, select menu, combobox, resize handle, tab strip, empty state, keyboard hint, color swatches, project avatar, time since, i18n) | Copy |
| Frontend `shared/code-editor`, `merge-editor`, `diff` | Copy and extend |
| Frontend workspace shell, title bar, status bar, sidebar frame, command palette, toast stack, context menu, confirmation and prompt dialogs, settings shell, layout panes, terminal | Copy, replace the content |
| Frontend `source-control`, `diff-viewer`, `projects`, `stale-branches` | Copy and grow |
| `build/`, `.github/workflows`, `.golangci.yml`, `.editorconfig`, `Taskfile.yml`, install scripts | Copy and rename |

---

## 5. Concepts

| Term | Meaning |
|---|---|
| Repository | A folder with a `.git`. Listed in Slophaus with a name, a group, an avatar and a position. Sourcetree calls the entry a bookmark |
| Group | A named set of repositories in the list (for example one per client) |
| Tab | An open repository. Each tab keeps its own view, selection and layout |
| Working copy | The files on disk, compared with the index and with `HEAD` |
| Index (staged) | What the next commit will contain |
| Reference | A branch, a remote branch, a tag, a stash or `HEAD` |
| Upstream | The remote branch a local branch tracks. Ahead and behind are counted against it |
| Operation | One user action that runs one or more `git` commands: a commit, a pull, a rebase. It has a title, a command list, output and a result |
| Sequence | An operation Git leaves unfinished until told otherwise: a merge with conflicts, a rebase, a cherry-pick, a revert, a bisect. While one is active the window shows a banner with Continue, Skip and Abort |
| Conflict | A file Git could not merge. It has three versions: base, ours and theirs |
| Hunk | A block of changed lines in a diff |
| Stash | Changes put aside without committing |
| Worktree | A second working copy of the same repository, on another branch, in another folder |
| Account | A hosting service login (a token in the Keychain) used to list repositories and build links |
| Custom action | A script of yours that runs on the selected repository, commit, branch, tag, file or stash |
| Safety stash | A stash Slophaus makes by itself before something destructive, so it can be undone |
| Activity log | The list of every `git` command Slophaus ran in a repository, with its output |
| Command | Anything the palette can run. Has an identifier, a title and a shortcut |

---

## 6. Feature specification

Each feature has an identifier used in the rest of the document and a phase. "v1" means it is in one of M1 to M5.

### 6.1 Repositories (F-REPO, v1)

- A Repositories tab, always first, lists every repository in groups (mockup 10). Columns: avatar, name and path, current branch, ahead and behind, number of changes. Rows show "rebase in progress" or "2 conflicts" when a sequence is active.
- Add an existing folder (button, drop a folder on the window, or `slophaus <path>` from a terminal). Create a new repository (`git init`, with an optional first commit, `.gitignore` template and default branch name).
- Scan a folder: find every repository under it, to a depth of 4, and offer to add them.
- Groups: create, rename, color, pin, collapse, drag repositories between them. From Overdrive's `projects`.
- Per repository: rename (the label, not the folder), change avatar color and letter, hide, remove from the list (never deletes files), show in Finder, open in terminal, open in editor.
- The status of listed repositories is refreshed when the tab is shown and every few minutes, with `git status` under `GIT_OPTIONAL_LOCKS=0` so it never blocks a command the user runs elsewhere.
- A repository whose folder is gone stays listed, grayed, with "Locate" and "Remove".

### 6.2 Clone (F-CLONE, v1)

- From a URL, or from an account's repository list (mockup 11).
- The URL is checked as it is typed with `git ls-remote`: reachable or not, the default branch, the number of branches and tags.
- Options: destination, name, group, branch to check out, depth (full, 1, 50, a number), submodules, LFS files, no checkout, open when ready.
- Progress with the phases Git reports (counting, receiving, resolving), a speed and a Cancel button. A cancelled clone removes the partial folder.
- The dialog shows the exact command it will run.

### 6.3 Tabs and windows (F-TABS, v1)

- One tab per open repository, with its avatar, name, branch and a badge (changes, behind count, or `!` during a sequence). Drag to reorder. Middle click or `Cmd+W` closes. `Cmd+1` to `Cmd+9` are taken by views, so tabs use `Ctrl+Tab` and `Cmd+Shift+[` and `]`.
- Tabs, their order and each tab's view are restored on launch.
- Setting: open repositories in tabs or in separate windows.

### 6.4 Sidebar and references (F-REFS, v1)

- Sections: Workspace (File status, History, Search), Branches, Tags, Remotes, Stashes, Submodules, Worktrees, and optionally Subtrees and Pull requests (1.1). Sections can be reordered, collapsed and hidden.
- Branch names with `/` are shown as folders. The current branch is bold with a check. Each branch shows ahead and behind against its upstream. A branch whose upstream is gone is marked.
- A filter field (shown with `Cmd+F` while the sidebar has focus) narrows every section.
- Single click selects and scrolls the History view to that reference. Double click checks out a branch, applies nothing for a tag (it only shows it), opens a stash, opens a submodule or worktree in a new tab.
- Drag a branch onto another: a menu offers merge, rebase and "create pull request". Drag a commit onto a branch: cherry-pick.

### 6.5 File status (F-STATUS, v1)

- Staged and unstaged lists with status letters (modified, added, deleted, renamed, untracked, conflicted), line counts and a filter (mockup 02).
- Three staging modes, as in Sourcetree: split (two lists), single list with checkboxes, and no staging (commit takes everything selected).
- List or tree. Sort by path, name, status or change time. A menu chooses what is listed: pending, conflicts, untracked, ignored, clean, all.
- Selecting a file shows its diff. Selecting several shows them one after another.
- File menu: stage, unstage, discard, remove, stop tracking, ignore (the file, its extension, its folder, or a custom pattern, in `.gitignore` or `.git/info/exclude`), resolve, blame, history, copy path, show in Finder, open, open in editor, create patch, custom actions.
- A file that is partly staged shows in both lists.

### 6.6 Staging and discarding (F-STAGE, v1)

- By file: checkbox, `+` button, drag between lists, `Space`.
- By hunk: buttons on each hunk header.
- By line: click a line number to select a line, shift click or drag for a range, then "Stage lines" or "Discard lines".
- Unstage works the same way from the staged diff.
- Discard asks first, names what will be lost, and makes a safety stash (6.20). Untracked files go to the Trash instead of being deleted.
- "Reverse" a hunk or lines of a past commit: apply the opposite change to the working copy.

### 6.7 Commit (F-COMMIT, v1)

- A commit box with a subject line and a body, a length counter (50 and 72 are marked, not enforced), spell check, and the author shown.
- Options: amend the last commit (loads its message, warns when it is already pushed), push after committing, sign off, skip hooks, sign (GPG or SSH, on by default when Git is configured for it), commit as another author, set the date.
- Recent messages (the last 20 per repository) and a template (from `commit.template` or one kept by Slophaus).
- `Cmd+Enter` commits. The button says what it will do: "Commit 2 files and push".
- A commit hook that fails shows its output and leaves the message in place.
- Empty commits are allowed only from a menu item.
- Issue keys typed in the message are recognized by the repository's link patterns.

### 6.8 History (F-HIST, v1)

- The commit list with the graph, reference labels, subject, date, author and short hash (mockup 01). Columns can be hidden, reordered and resized.
- An "Uncommitted changes" row on top when the working copy is dirty. Selecting it shows the File status content in place.
- Options: all branches or the current one, remote branches, tags, stashes on the graph, date or ancestor (topological) order, first parent only, hide a branch.
- Selecting a commit shows its message, hash, parents (clickable), author, committer when different, dates, signature state, the references that contain it, its changed files and the diff. Selecting two commits shows the diff between them.
- A merge commit shows the diff against its first parent, with a switch for each other parent and for the combined diff.
- "Jump to" a hash, branch or tag. Back and forward through the selections.
- The list is virtual. Topology loads first, row details as they scroll into view (10.4).
- Commit menu (mockup 06): checkout, branch, tag, merge, rebase, interactive rebase, reset, cherry-pick, revert, create patch, archive, compare with the working copy, copy hash, open on the hosting site, custom actions.

### 6.9 Diffs (F-DIFF, v1)

- Unified or side by side, with syntax colors and changed words highlighted inside changed lines.
- Options: lines of context (0 to 50, or the whole file), ignore whitespace, show whitespace, wrap lines, tab width.
- Images: both versions side by side, with size and dimensions (Overdrive's `ImageVersions`). A swipe or onion-skin comparison is 1.1.
- Binary and large files are not diffed until asked. LFS pointers are shown as "LFS file, 48 MB".
- Renames show both names. Mode changes and submodule pointer changes are shown as one line of text.
- Open the file at a line in an editor. Launch the external diff tool.

### 6.10 Branches (F-BRANCH, v1)

- Create from `HEAD`, a commit, a branch or a tag, with "check out the new branch" and, for a remote branch, "track it".
- Checkout. With local changes that would be overwritten, the dialog offers: stash and reapply, discard, or cancel.
- Rename, including the branch on the remote (Overdrive's `RenameBranch`).
- Delete local, delete remote, or both. A branch that is not merged needs a second confirmation that names the commits that would become unreachable.
- Set or change the upstream. Compare a branch with another (commits on each side, combined diff). Copy the name.
- Protected branches (a pattern list, default `main`, `master`, `develop`, `release/*`): no force push, no delete, and a warning before committing directly.

### 6.11 Tags (F-TAG, v1)

- Create lightweight or annotated (message), signed, on any commit. Move an existing tag (with a warning). Delete locally and on the remote.
- Push one tag or all. Checkout a tag (detached, with a "create a branch here" hint).

### 6.12 Fetch, pull, push (F-SYNC, v1)

- Fetch: one remote or all, prune, tags. `Cmd+Shift+F` fetches all without a dialog.
- Pull (mockup 05): remote, branch, and how: merge, rebase or fast-forward only. Options: autostash, no fast-forward, update submodules, prune. The default comes from Git's configuration (`pull.rebase`, `pull.ff`).
- Push (mockup 05): a table of local branches with their target and state, track, all tags, force with lease (only when allowed in the settings and never on a protected branch), skip the pre-push hook.
- A push that would be rejected is detected before it runs, and the dialog offers "Pull first".
- Toolbar buttons show the ahead and behind counts. Clicking with `Option` held skips the dialog and uses the remembered choices.
- Progress, speed and Cancel on every network command. A timeout (default 60 seconds without output) ends a hung one.
- Background fetch for open repositories on an interval (default 10 minutes). It never touches the working copy.

### 6.13 Authentication (F-AUTH, v1)

- When Git needs a username, password, token or key passphrase, a prompt appears in the window, names the remote, and has "Remember" (which lets Git's credential helper keep it).
- An unknown SSH host shows its key fingerprint and asks to trust it.
- A failed login says so plainly and offers to try again, switch the remote between HTTPS and SSH, or open the account settings.
- Signing prompts from GPG are left to GPG's own pinentry program.
- Section 10.5 has the mechanism.

### 6.14 Stashes (F-STASH, v1)

- Stash everything, only staged, only unstaged, or selected files, with a message, "keep staged changes" and "include untracked".
- A stash shows its files (staged, unstaged, untracked) and diffs (mockup 07), and says in advance whether it will apply cleanly.
- Apply, pop (apply and delete), apply one file, restore the staged state, create a branch from it, rename, delete. Deleted stashes can be recovered for 14 days (the hash is kept).

### 6.15 Merge (F-MERGE, v1)

- From the toolbar, a branch menu, a commit menu or by dragging. The dialog shows what will be merged (commit count, files) and whether it can fast-forward.
- Options: fast-forward when possible, always create a merge commit, squash, do not commit yet, edit the message.
- Conflicts start a sequence (6.19).

### 6.16 Rebase (F-REBASE, v1)

- Rebase the current branch onto a branch or commit. Options: autostash, keep merges (`--rebase-merges`), update dependent branches (`--update-refs`).
- A warning when commits that would be rewritten are already on a remote.
- Conflicts start a sequence, with Continue, Skip and Abort.

### 6.17 Interactive rebase (F-IREBASE, v1)

- The dialog (mockup 04) lists the commits, oldest first. Per commit: pick, reword, edit, squash, fixup, drop. Drag or `Option+Up` and `Option+Down` to reorder. One-letter keys set the action.
- Reword edits the message in place. Squash shows the combined message before starting.
- Autosquash for `fixup!` and `squash!` commits. Undo and redo inside the dialog.
- A summary line says what the result will be, and warns when a force push will be needed.
- "Edit" stops at that commit: the banner says "Stopped at 4e81d07 to edit. Change files, amend, then continue."
- From a commit menu: "Fixup into this commit" and "Squash into this commit" for staged changes (they create the `fixup!` commit and run the rebase).

### 6.18 Cherry-pick, revert, reset (F-PICK, v1)

- Cherry-pick one commit or a selection, in order. Options: do not commit, add "(cherry picked from ...)", choose the parent for a merge commit.
- Revert one or several commits, with or without committing.
- Reset the current branch to a commit: soft, mixed or hard. Hard names the files and commits that will be lost and makes a safety stash.
- Reset a file to its state in any commit.

### 6.19 Sequences and conflicts (F-CONFLICT, v1)

- While a merge, rebase, cherry-pick or revert is unfinished, a banner on top of the main area says what is happening, how far it is ("commit 2 of 5"), and has Continue, Skip (where Git allows it) and Abort. The toolbar disables what cannot run now. The tab shows `!`.
- The File status view lists conflicts first (mockup 03), then what merged cleanly.
- Per conflicted file: take ours, take theirs, edit it, open the external merge tool, mark resolved, reopen as unresolved.
- Editing: the file opens in the code editor as Git left it, with the marker lines highlighted and each side tinted. Previous and next conflict, with a count (mockup 03, version 1).
- Version 1.1 adds the three-way editor: ours and theirs on top, the result below, checkboxes per side and per line, take both, and the base version on request (mockup 03, version 1.1).
- Special cases have their own choices instead of an editor: deleted on one side and changed on the other, both added, binary files, submodule conflicts.
- A file is resolved when no conflict markers are left, and Continue is enabled when all files are.
- Slophaus turns on `rerere` only if the user asks (a setting), and shows when a remembered resolution was reused.
- A sequence that was started outside Slophaus (in a terminal) is picked up the same way.

### 6.20 Safety (F-SAFE, v1)

- Before a hard reset, a discard, a checkout that overwrites, a stash drop or a branch delete, Slophaus records what is needed to undo it: a safety stash for working copy changes (made with `git stash create` and kept under a private reference, so it does not show in the normal stash list), or the hash for a reference.
- The Stashes section has a "Safety" group. Entries are kept 14 days (a setting).
- A toast after each destructive action has an Undo button for 10 seconds.
- Command preview: multi-step and destructive actions show their commands first. This can be turned off per action ("Do not show again").

### 6.21 Remotes (F-REMOTE, v1)

- List, add, edit, rename and remove remotes (mockup 18). Separate fetch and push addresses. Test the address.
- Link a remote to an account. Switch a remote between HTTPS and SSH with one click.
- Prune. Exclude a remote from the background fetch.

### 6.22 Search (F-SEARCH, v1)

- Search commits by message, author, file name, file content (added or removed text), or hash (mockup 08).
- Filters: branch or all, author, date range, path. Match case, regular expression.
- Results are a commit list without the graph, with matches highlighted, and the same details below. "Show in History" jumps to the commit in the graph.
- Saved searches. The last query is kept per repository.

### 6.23 Blame and file history (F-BLAME, v1)

- Blame for a file at any commit (mockup 09): each block of lines shows its commit, subject, author and age, colored by age. Options: ignore whitespace, detect moved and copied lines, honor `.git-blame-ignore-revs`.
- Clicking a block shows the commit. "Blame the previous version" walks back through the line's history.
- File history: every commit that touched the file, following renames, with the diff of that file. Works for a folder and for a selection of lines (`git log -L`).
- View a file as it was at a commit, and save a copy of that version.

### 6.24 Git flow (F-FLOW, v1)

Built in M3, right after merge, because it is the workflow feature I use most.

- Initialize: production and development branch names, prefixes for feature, release, hotfix and support, the version tag prefix. Written to the `gitflow.*` keys.
- Start and finish a feature, release or hotfix (mockup 12). Finish options: rebase first, squash, no fast-forward, delete the local and remote branch, tag and message (release, hotfix), push when done.
- The toolbar button offers the likely next step from the current branch ("Finish feature invoice-export").
- When a repository is initialized for git flow, the Branches section groups features, releases and hotfixes under their own headings, with Start in the heading's menu and Finish in each branch's menu.
- Every dialog shows the commands it will run.

### 6.25 Submodules and subtrees (F-SUB, v1)

- Submodules: add (URL, path, branch), initialize, update (to the recorded commit or to the latest of the branch), sync URLs, change URL, remove (cleanly, including `.git/modules`). Open one in its own tab.
- A submodule shows its recorded commit, whether it differs from it, and whether it has uncommitted changes.
- Options to update submodules on checkout and pull.
- Subtrees: add (URL, prefix, reference, squash), pull, push. The definitions are kept by Slophaus, since Git does not record them.

### 6.26 Git LFS (F-LFS, v1)

- Detect `git-lfs`. Without it, repositories that use LFS show a notice and pointer files are labeled as such.
- Initialize for a repository, track and untrack patterns (editing `.gitattributes`), list tracked files with sizes, pull, fetch, prune.
- Locking is 1.1.

### 6.27 Worktrees (F-WORKTREE, v1)

- List worktrees with their branch, path and state. Add one for a new or existing branch. Remove one, after showing what would be lost (Overdrive's `RemovalRisks`). Lock, unlock, prune.
- Open a worktree in its own tab. A branch checked out in another worktree says so and cannot be checked out twice.
- A default folder for new worktrees (`<repository>.worktrees` beside the repository, as Overdrive does).

### 6.28 Patches and archives (F-PATCH, v1)

- Create a patch from the working copy, the staged changes, a commit or a range (`git format-patch` for commits). Copy it to the clipboard or save it.
- Apply a patch from a file, the clipboard or a drop on the window, with a check first (`git apply --check`) and a choice between working copy, index, or commits (`git am`).
- Archive a commit as zip or tar.

### 6.29 Custom actions (F-ACTION, v1)

- A script with a name, the targets it applies to (repository, commit, branch, tag, file, stash), a shortcut, and where it shows: menus, palette, toolbar (mockup 16).
- Variables: `$REPO`, `$SHA`, `$BRANCH`, `$TAG`, `$FILE`, `$REMOTE`, `$REMOTE_URL`, `$SLOPHAUS_TEMP`. `{ask:Label}` prompts for a value.
- Output goes to the terminal panel, a dialog, or nowhere. Options: ask before running, refresh when it finishes.
- A repository can ship actions in `.slophaus/actions.json`. They are listed but disabled until the user approves that file, and again when it changes.

### 6.30 Accounts (F-ACCT, v1)

- GitHub, GitLab, Bitbucket, Azure DevOps and Gitea, each on its public host or a custom one. Several accounts per service.
- Sign in with a personal access token, kept in the Keychain. Browser sign-in (OAuth device flow) is 1.1.
- Uses: the remote repository list with search and Clone, "create pull request" and "open on the hosting site" links, commit links, and avatars when turned on.
- An account can be set as the HTTPS credential for its host, so Git does not ask.

### 6.31 Terminal and external tools (F-TERM, F-TOOLS, v1)

- A terminal panel under the main area, opened at the repository, one per tab, with tabs for several shells. From Overdrive.
- "Open in" the system terminal, Finder, or an installed editor.
- External diff and merge tools: a list of known ones that are installed (FileMerge, Kaleidoscope, Beyond Compare, Araxis, P4Merge, VS Code, and so on) and a custom command with `$LOCAL`, `$REMOTE`, `$BASE`, `$MERGED`.

### 6.32 Activity log (F-LOG, v1)

- A panel beside the terminal lists every operation: time, title, each command with its arguments, duration, exit code and output. Secrets in URLs are masked.
- Failed operations are marked and can be retried. A command can be copied.
- Kept per repository, the last 500 operations.

### 6.33 Watching for changes (F-WATCH, v1)

- The repository in front is checked for changes continuously (Overdrive's fingerprint poll, every 1.5 seconds), and refreshed at once when the window gets focus. Other open tabs are checked every 30 seconds.
- Changes made outside Slophaus (a terminal, an editor, a coding agent) appear without a refresh button. `Cmd+R` refreshes by hand anyway.

### 6.34 Command palette and shortcuts (F-CMD, v1)

- `Cmd+K` searches branches, tags, commits (by subject and hash), files, repositories and commands in one field (mockup 17), with tabs to narrow.
- `Enter` runs the default action, `Cmd+Enter` the second one (shown on the row).
- Every action is a command. Shortcuts are rebindable in the settings. Section 13 lists the defaults.

### 6.35 Notifications (F-NOTIFY, v1)

- A toast for every finished operation that took more than 2 seconds, and for every failure, with "Show output".
- System notifications when the window is in the background: a long operation finished, a background fetch found new commits on the current branch.
- A bell in the title bar keeps the last 50.

### 6.36 Appearance and customization (F-LOOK, v1)

Section 12.

### 6.37 Updates (F-UPDATE, v1)

- Overdrive's updater: check GitHub releases, download in the background, apply on restart, show the changelog first. Automatic checks can be turned off.

### 6.38 Version 1.1

- The three-way conflict editor (6.19). First in line.
- Reflog view and undo of the last operation.
- Bisect with good, bad, skip and a narrowing graph.
- LFS locking.
- A read-only pull request list per repository with checks (Overdrive's `reviews`).
- Stale branch cleanup (Overdrive's dialog, already written).
- Create a remote repository from the app. OAuth sign-in. An SSH key helper.
- Image comparison modes. Commit splitting.
- Windows and Linux builds.

### 6.39 Left out on purpose

| Feature | Why |
|---|---|
| Mercurial | Dropped on 2026-12-20. It doubles the engine for something I do not use |
| A bundled Git | One more thing to update, and the point of using the system Git is that it matches the terminal |
| AI commit messages and reviews | Out of scope for parity. A plugin could add it |
| An issue tracker panel | Link patterns cover the need |
| Syncing settings through an account | No accounts |

---

## 7. UI specification

The mockups are HTML pages styled with Overdrive's own design tokens and rendered at 1440 x 900. The HTML sources are outside the notebook, in `~/Work/#OLD/scratch/app-mockups/gitly`, beside the sources for the earlier plans. Open a page in a browser to edit it, and run `render.sh` in the parent folder to make the PNGs again. They are mockups, not the Angular code. I had no Figma access in this session, so these are not Figma files.

The repository, people and commits in them are invented. The commit graph is drawn by a port of Overdrive's `layOutGraph`, so its shape is what the real code would draw for that history.

The accent is orange (`#ff8f3f` on dark, `#c2540a` on light), picked to match the toolbar icons. Everything else is the Overdrive token set.

**Icons.** The toolbar uses the glossy icons from `~/Resources/Icons/Default` (and the Blue and Pink sets in `PPFA/` as alternative icon sets). Everything smaller (sidebar, menus, buttons) uses Phosphor line icons, as Overdrive does. The mapping, and where the collection has no good match:

| Toolbar item | Icon file | Fit |
|---|---|---|
| Commit | `accept.png` | Good |
| Pull, Push | `download.png`, `upload.png` | Good |
| Fetch | `refresh.png` | Good |
| Branch | `wired.png` | Good |
| Merge | `page_swap.png` | Weak. Nothing in the collection shows two lines joining |
| Stash | `box.png` | Good |
| Discard | `repeat.png` | Good |
| Tag | `tag.png` | Good |
| Git flow | `process.png` | Fair |
| LFS | `database.png` | Fair |
| Remote | `globe.png` | Good |
| Finder, Terminal | `folder.png`, `windows_terminal.png` | Good |
| Actions | `toolbox.png` | Good |
| Search, Blame, Bisect, Submodule, Patch, Archive, Clone, Bookmark, Settings | `search.png`, `user.png`, `target.png`, `puzzle.png`, `attachment.png`, `archive.png`, `globe_down.png`, `star_full.png`, `tools.png` | Good to fair |
| Reset, Revert, Cherry-pick, Rebase | `rewind.png`, `back.png`, `pin.png`, none | Weak. These need drawing in the same style, or they stay off the default toolbar |

### 7.1 Window shell

![History view](mockups/01-history.png)

Overdrive's grid with two rows added (tabs and toolbar):

| Area | Size | Content |
|---|---|---|
| Title bar | 52 px, draggable | Window buttons, brand, palette entry, four icon buttons |
| Repository tabs | 36 px | The Repositories tab, one tab per open repository, a `+` button |
| Toolbar | 58 px with labels, 40 px icons only, or hidden | The actions of the repository in front |
| Sidebar | 264 px, resizable 200 to 480, can be hidden (`Cmd+\`) | Workspace views and references |
| Main area | Rest | The view. A banner above it during a sequence |
| Bottom panel | 260 px, resizable, only when open (`Cmd+J`) | Terminal and activity log |
| Status bar | 32 px | Branch, ahead and behind, fetch state, path, signing, Git version |

Light theme:

![History view, light](mockups/01-history-light.png)

### 7.2 Title bar (`title-bar`)

| Element | Behavior |
|---|---|
| Brand | Mark and name. No action |
| Palette entry | A button that looks like a search field, with the `Cmd+K` hint. Opens the palette |
| Appearance button | Switches light and dark |
| Sidebar button | Shows or hides the sidebar |
| Bell | Opens the notification list. A dot when something failed |
| Settings button | Opens the settings page |

### 7.3 Repository tabs (`repository-tabs`)

| Element | Behavior |
|---|---|
| Repositories tab | Always first. A grid icon, with its label only when selected |
| Repository tab | Avatar, name, branch in monospace, a badge: number of changes (accent), `↓3` behind (accent), `!` during a sequence (warning). Close button on hover |
| `+` | Menu: Open a repository, Clone, Create, and the ten most recent |
| Context menu | Close, close others, open in a new window, show in Finder, copy path |

### 7.4 Toolbar (`repository-toolbar`)

| Item | Click | Badge |
|---|---|---|
| Commit | Shows File status and puts the cursor in the commit box | Number of changed files |
| Pull | Pull dialog. `Option` click pulls with the remembered choices | Commits behind |
| Push | Push dialog. `Option` click pushes the current branch | Commits ahead |
| Fetch | Fetches all remotes | None. The icon turns while it runs |
| Branch | New branch dialog | |
| Merge | Merge dialog | |
| Stash | Stash dialog | |
| Discard | Discard dialog for the selected files, or all | |
| Tag | Tag dialog | |
| Git flow | The next likely step, or initialize | |
| LFS | Menu. Dimmed when the repository does not use LFS | |
| Remote | Opens the repository on its hosting site | |
| Finder, Terminal | Show the folder. Toggle the terminal panel | |
| Actions | Menu of custom actions for the current selection | |

During a sequence, items that cannot run are dimmed. The toolbar is edited in the settings (7.20) or by right click, Customize.

### 7.5 Sidebar (`repository-sidebar`)

| Element | Behavior |
|---|---|
| Workspace | File status (with the change count), History, Search |
| Section header | Click collapses. The count is on the right. Right click: new item, sort, hide the section |
| Branch row | Icon, name, ahead and behind. The current branch has a check and bold text. Folders for `/` |
| Remote | Host on the right. Its branches underneath |
| Stash row | Message and age |
| Submodule row | Path and recorded commit. A dot when it differs |
| Worktree row | Folder name and branch |
| Context menus | Each row type has the actions of section 6 for that type |

### 7.6 History view (`history-view`)

Mockup 01.

| Element | Behavior |
|---|---|
| Options bar | Branch scope, remote branches, order, "Jump to", a columns and options button |
| Commit list (`commit-list`) | Virtual rows of 26 px. Graph, labels, subject, date, author, hash. Arrow keys move, `Shift` extends, type to jump to a hash |
| Graph (`commit-graph`) | One lane color per line of history, six colors from the theme. A filled dot for a commit, a ring for a merge, a dashed ring for uncommitted changes |
| Labels | Current branch (accent), local branch (green), remote branch (blue), tag (amber). A local branch and its upstream on the same commit merge into one label |
| Details, left | Message, a table (commit, parents, author, date, signature), the changed files as a list or tree |
| Details, right | The diff of the selected file, with unified or side by side, blame, file history and "open" buttons |
| Layout | Details below the list (default) or beside it. Both splits are resizable |

![Commit menu](mockups/06-context-menu.png)

The commit menu names the current branch in its items, so "Reset feature/invoice-export to here" cannot be misread. Reset opens a submenu that says what each mode does to your changes.

### 7.7 File status view (`status-view`)

![File status](mockups/02-file-status.png)

| Element | Behavior |
|---|---|
| List options | What is listed and how it is sorted, list or tree, a filter |
| Staged files | Header checkbox unstages all. Each row: status, name, folder, counts, an unstage button |
| Unstaged files | Header checkbox stages all. Each row has discard and stage buttons |
| Diff toolbar | File name and counts. With lines selected: the count, "Stage lines", "Discard lines" |
| Hunk header | The hunk range and function name, "Stage hunk", "Discard hunk" |
| Selected lines | An accent bar on the left and a stronger background |
| Commit box (`commit-box`) | Avatar, message, author, length counter, recent messages, template. Options on the right. The button states the action |

Light theme:

![File status, light](mockups/02-file-status-light.png)

### 7.8 Conflicts (`conflict-view`)

Version 1:

![Conflicts, version 1](mockups/03-conflicts-v1.png)

| Element | Behavior |
|---|---|
| Banner | What is being merged, progress, Abort, Continue (enabled when nothing is left) |
| Conflicts list | Unresolved files first, resolved ones with a check and how they were resolved |
| Merged without conflict | For review. Selecting one shows its diff |
| File toolbar | File, the number of conflicts with previous and next, take ours, take theirs, open in the external merge tool, mark resolved |
| Editor | The file as Git left it, editable, in Overdrive's code editor. Marker lines in amber, our side tinted blue, their side violet |

Version 1.1 puts the three-way editor in the same place:

![Conflicts, version 1.1](mockups/03-conflicts.png)

| Element | Behavior |
|---|---|
| Editor toolbar | File, "Conflict 1 of 2" with previous and next, take ours, take theirs, take both, mark resolved |
| Ours and theirs | Read only. Conflict lines are tinted per side with a checkbox each |
| Result | Editable. Lines keep the tint of the side they came from. Shows the base commit, and a button to start the file over |

### 7.9 Interactive rebase (`rebase-dialog`)

![Interactive rebase](mockups/04-interactive-rebase.png)

| Element | Behavior |
|---|---|
| Rows | Drag handle, action menu (colored per action), hash, message, author. A squashed row is indented under its target. A dropped row is struck through |
| Reword | The message becomes a text field in the row. `Enter` confirms |
| Options | Stash first, autosquash, keep empty commits |
| Result note | Commit count after the rebase, and the force push warning when it applies |
| Footer | Reset the list, key hints, Cancel, Start |

### 7.10 Pull and push (`pull-dialog`, `push-dialog`)

![Pull and push](mockups/05-pull-push.png)

The two dialogs are shown together here. In the app only one is open at a time. Both remember their choices per repository when asked. The push dialog checks each branch against its remote before it opens and puts the warning in the dialog, instead of failing after the click.

### 7.11 Stash view (`stash-view`)

![Stash](mockups/07-stash.png)

Header with the stash name, where and when it was made, and Apply, Pop, Branch from stash, Delete. Files in three groups. The foot of the file list says whether applying now would conflict.

### 7.12 Search view (`search-view`)

![Search](mockups/08-search.png)

A query field with the result count and time, the kind of search as a segmented control, filters underneath. Results use the commit list without the graph. The lower half is the same details view as History.

### 7.13 Blame and file history (`blame-view`)

![Blame](mockups/09-blame.png)

Opened from any file. A back button returns to where it was opened from. Blame, File and Diff are three views of the same file at the same commit. The right column is the file's history. Selecting a commit there moves the whole view to that version.

### 7.14 Repositories (`repository-browser`)

![Repositories](mockups/10-repositories.png)

Local on the left, remote on the right. On a narrow window they become the two halves of the segmented control. Local rows open on double click. Remote rows show "Cloned" or a Clone button.

### 7.15 Clone (`clone-dialog`)

![Clone](mockups/11-clone.png)

### 7.16 Git flow (`flow-dialog`)

![Git flow](mockups/12-git-flow.png)

One dialog for start and finish of all three kinds. The "What will run" box is the command preview of 6.20, and the same component is used by merge, rebase and the destructive confirmations.

### 7.17 Repository settings (`repository-settings`)

![Repository settings](mockups/18-repository-settings.png)

| Tab | Content |
|---|---|
| Remotes | The table, and the editor for the selected remote |
| Identity | Name, email and signing key for this repository, or "use the global ones" |
| Branches | Protected patterns, default pull behavior, the base branch for comparisons |
| Submodules | The list with add, update, sync, remove |
| LFS | State, tracked patterns |
| Hooks | The hooks present, enabled or not, open in editor |
| Ignore | `.gitignore` and `.git/info/exclude` in an editor |
| Advanced | Issue link patterns, the worktree folder, the commit template, safety stash days, "Edit .git/config" |

### 7.18 Settings (`settings-dialog`)

Overdrive's settings page with new sections.

![Settings, Git](mockups/13-settings-git.png)

| Group | Section | Content |
|---|---|---|
| Slophaus | General | Restore tabs, default clone folder, default group, confirmations, language |
| | Appearance | 7.19 |
| | Toolbar and layout | 7.20 |
| | Keyboard shortcuts | Overdrive's list, searchable, with conflicts flagged |
| | Notifications | Which events notify, sounds |
| Git | Git | Mockup 13: the Git program, identity, fetch, pull, push, safety |
| | Commit | Signing, sign-off, template, message guides (50 and 72), spell check, recent message count |
| | Diff and merge | Context lines, whitespace, tab width, word highlights, large file limit, rerere |
| | Authentication | The credential helper in use, SSH agent and keys found, remembered hosts |
| | Accounts | The accounts, add and remove, test |
| Tools | Custom actions | 7.21 |
| | External tools | Diff tool, merge tool, editor, terminal |
| | Git flow | Default names and prefixes for new repositories |
| Application | Plugins | Overdrive's list, permissions, install from a repository |
| | Updates | Version, check now, automatic checks |

### 7.19 Appearance (`appearance-settings`)

![Settings, appearance](mockups/14-settings-appearance.png)

### 7.20 Toolbar and layout (`toolbar-settings`)

![Settings, toolbar and layout](mockups/15-settings-toolbar.png)

The top row is the toolbar as it is. Items are dragged in from "Available", reordered, or dragged out. Separators and a flexible space are items too. Custom actions that are marked "show on the toolbar" appear in "Available".

### 7.21 Custom actions (`custom-action-settings`)

![Settings, custom actions](mockups/16-settings-custom-actions.png)

### 7.22 Command palette (`command-palette`)

![Command palette](mockups/17-palette.png)

### 7.23 Bottom panel (`bottom-panel`)

No mockup. Two tabs, Terminal and Activity, in Overdrive's bottom panel.

| Tab | Content |
|---|---|
| Terminal | Overdrive's terminal at the repository folder. `+` opens another shell. Custom actions with "show the output in the terminal panel" run here |
| Activity | One row per operation: time, title, duration, result. Opening a row shows each command and its output. Buttons: copy the command, retry, clear |

### 7.24 Status bar (`status-bar`)

| Element | Behavior |
|---|---|
| Branch | Click opens a branch switcher (a small palette limited to branches) |
| Ahead and behind | Against the upstream. "No upstream" with a "Publish" action when there is none |
| Fetch state | "Fetched 2 minutes ago", a spinner while fetching, a warning when the last fetch failed. Click fetches |
| Running operation | Title, progress and a Cancel button, while one runs |
| Path | Click shows in Finder |
| Signing | Which key signs commits, or nothing |
| Git version | Click opens the Git settings |
| Plugin items | Overdrive's plugin status bar items |

### 7.25 Other dialogs

Same frame as the ones above (title, one line of explanation, body, footer with a muted note on the left and the buttons on the right). Each has an "Advanced" section that is closed by default and a command preview.

| Dialog | Fields |
|---|---|
| New branch | Name (with the folder prefixes in use offered), start point, check out, track |
| Checkout with local changes | Stash and reapply, discard, cancel |
| Delete branch | Local, remote, force. Lists unreachable commits |
| Rename branch | New name, also rename on the remote |
| Merge | Source, options, message |
| Rebase | Onto, options |
| Cherry-pick, Revert | The commits, options |
| Reset | Mode, with what each does |
| Tag | Name, commit, message, sign, push |
| Stash | Message, what to include, keep staged |
| Discard | The files, and what happens to untracked ones |
| Fetch | Remotes, prune, tags |
| Add remote, Add submodule, Add subtree, Add worktree | As in section 6 |
| Create patch, Apply patch, Archive | Source or file, target |
| Credentials | Remote, user, password or token, remember |
| Unknown host | Host, key type, fingerprint, trust once or always |
| Create repository | Folder, default branch, first commit, `.gitignore` template |
| Initialize git flow | Branch names and prefixes |

### 7.26 Component inventory

| Area | Components |
|---|---|
| From Overdrive, as they are | `icon`, `icon-button`, `dialog-frame`, `segmented-control`, `select-menu`, `combobox`, `resize-handle`, `tab-strip`, `empty-state`, `keyboard-hint`, `color-swatches`, `project-avatar`, `code-editor`, `merge-editor`, context menu, confirmation, prompt, toast stack, settings shell, terminal, layout panes |
| From Overdrive, grown | `commit-graph`, `commit-row`, `commit-details`, `commit-form` (to `commit-box`), `change-group` (to `file-list`), `diff-panel` (to `diff-view`), `branch-status`, clone dialog, project groups, command palette |
| New, shared | `reference-label`, `status-badge`, `file-list`, `file-tree`, `author-face`, `command-preview`, `operation-banner`, `option-list`, `virtual-list`, `toolbar-button` |
| New, features | `repository-tabs`, `repository-toolbar`, `repository-sidebar`, `history-view`, `commit-list`, `status-view`, `commit-box`, `conflict-view`, `three-way-editor` (1.1), `rebase-dialog`, `stash-view`, `search-view`, `blame-view`, `file-history`, `repository-browser`, `remote-repository-list`, `repository-settings`, `activity-panel`, `credential-prompt`, the dialogs of 7.25, the settings sections of 7.18 |

---

## 8. Data model

Three kinds of data: what Git owns (everything in the repository), what Slophaus owns (the list of repositories, accounts, logs, preferences), and what the window remembers (layout). Slophaus never writes its own files into a repository, except `.slophaus/actions.json` if the user chooses to share actions.

### 8.1 Files on disk

Under `~/Library/Application Support/slophaus` on macOS (Overdrive's `applicationpaths`, renamed):

| Path | Content |
|---|---|
| `slophaus.db` | SQLite: the tables of 8.2 |
| `themes/*.json` | User themes |
| `icons/<set>/` | User icon sets (12.3) |
| `plugins/<identifier>/` | Installed plugins |
| `custom-actions.json` | Custom actions |
| `commit-template.txt` | The global commit template, when not using Git's |
| `logs/` | Application logs, rotated |
| `helper/` | The socket and token the helper subcommands use to reach the running app |

In each repository, only through Git: `.git/config` (remotes, identity, git flow), and references under `refs/slophaus/safety/` for safety stashes.

### 8.2 Database schema

```sql
-- From Overdrive's projects and project_groups.
CREATE TABLE repository_groups (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL,
  color       TEXT NOT NULL DEFAULT '',
  position    INTEGER NOT NULL,
  pinned      INTEGER NOT NULL DEFAULT 0,
  created_at  TEXT NOT NULL
);

CREATE TABLE repositories (
  id             TEXT PRIMARY KEY,
  name           TEXT NOT NULL,
  path           TEXT NOT NULL UNIQUE,
  group_id       TEXT REFERENCES repository_groups(id) ON DELETE SET NULL,
  position       INTEGER NOT NULL,
  pinned         INTEGER NOT NULL DEFAULT 0,
  hidden         INTEGER NOT NULL DEFAULT 0,
  avatar_color   TEXT NOT NULL DEFAULT '',
  avatar_letter  TEXT NOT NULL DEFAULT '',
  trusted        INTEGER NOT NULL DEFAULT 0,   -- section 15
  last_opened_at TEXT,
  created_at     TEXT NOT NULL
);

-- Open tabs, restored on launch. view_state is JSON: view, selection, filters.
CREATE TABLE tabs (
  repository_id TEXT PRIMARY KEY REFERENCES repositories(id) ON DELETE CASCADE,
  position      INTEGER NOT NULL,
  active        INTEGER NOT NULL DEFAULT 0,
  view_state    TEXT NOT NULL DEFAULT '{}'
);

-- Per repository overrides of preferences, same keys as the settings table.
CREATE TABLE repository_settings (
  repository_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  key           TEXT NOT NULL,
  value         TEXT NOT NULL,
  PRIMARY KEY (repository_id, key)
);

CREATE TABLE accounts (
  id          TEXT PRIMARY KEY,
  kind        TEXT NOT NULL,          -- github, gitlab, bitbucket, azure, gitea
  host        TEXT NOT NULL,          -- github.com, or a custom host
  username    TEXT NOT NULL,
  label       TEXT NOT NULL DEFAULT '',
  use_for_git INTEGER NOT NULL DEFAULT 0,
  created_at  TEXT NOT NULL
);                                    -- the token is in the Keychain under account:<id>

CREATE TABLE commit_messages (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  repository_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  message       TEXT NOT NULL,
  used_at       TEXT NOT NULL
);

CREATE TABLE saved_searches (
  id            TEXT PRIMARY KEY,
  repository_id TEXT REFERENCES repositories(id) ON DELETE CASCADE,  -- NULL: every repository
  name          TEXT NOT NULL,
  query         TEXT NOT NULL          -- JSON of SearchQuery
);

CREATE TABLE subtrees (
  repository_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  prefix        TEXT NOT NULL,
  url           TEXT NOT NULL,
  reference     TEXT NOT NULL,
  squash        INTEGER NOT NULL DEFAULT 1,
  PRIMARY KEY (repository_id, prefix)
);

-- The activity log. commands is a JSON array of {arguments, exitCode, milliseconds, output}.
CREATE TABLE operations (
  id            TEXT PRIMARY KEY,
  repository_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  kind          TEXT NOT NULL,
  title         TEXT NOT NULL,
  started_at    TEXT NOT NULL,
  finished_at   TEXT,
  result        TEXT NOT NULL DEFAULT 'running',   -- running, succeeded, failed, cancelled
  commands      TEXT NOT NULL DEFAULT '[]'
);
CREATE INDEX operations_by_repository ON operations(repository_id, started_at DESC);

-- What can be undone: safety stashes and deleted references.
CREATE TABLE safety_entries (
  id            TEXT PRIMARY KEY,
  repository_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  operation_id  TEXT REFERENCES operations(id) ON DELETE SET NULL,
  kind          TEXT NOT NULL,          -- stash, branch, tag, stash_drop
  name          TEXT NOT NULL,          -- what it was called
  object        TEXT NOT NULL,          -- the commit that holds it
  created_at    TEXT NOT NULL,
  expires_at    TEXT NOT NULL
);

-- Decisions about repository-supplied action files, by content hash.
CREATE TABLE action_file_approvals (
  repository_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  content_hash  TEXT NOT NULL,
  approved_at   TEXT NOT NULL,
  PRIMARY KEY (repository_id, content_hash)
);

-- From Overdrive, unchanged.
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
```

Overdrive's plugin tables (grants, storage) and notification history come along unchanged.

### 8.3 Go types

In `src/domain`, shared by several features. Overdrive's `FileChange`, `Hunk` and `DiffLine` are kept as they are.

```go
// Repository is a folder registered in Slophaus.
type Repository struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	GroupID      string    `json:"groupId"`
	Position     int       `json:"position"`
	Pinned       bool      `json:"pinned"`
	Hidden       bool      `json:"hidden"`
	AvatarColor  string    `json:"avatarColor"`
	AvatarLetter string    `json:"avatarLetter"`
	Trusted      bool      `json:"trusted"`
	Missing      bool      `json:"missing"`
	LastOpenedAt time.Time `json:"lastOpenedAt"`
}

// ReferenceKind tells what a reference is.
type ReferenceKind string // head, local, remote, tag, stash

// Reference is a branch, a remote branch, a tag or a stash.
type Reference struct {
	Name         string        `json:"name"`      // feature/invoice-export
	FullName     string        `json:"fullName"`  // refs/heads/feature/invoice-export
	Kind         ReferenceKind `json:"kind"`
	Commit       string        `json:"commit"`
	Remote       string        `json:"remote"`    // for a remote branch
	Upstream     string        `json:"upstream"`  // for a local branch
	UpstreamGone bool          `json:"upstreamGone"`
	Ahead        int           `json:"ahead"`
	Behind       int           `json:"behind"`
	Current      bool          `json:"current"`
	WorktreePath string        `json:"worktreePath"` // checked out in another worktree
	Annotated    bool          `json:"annotated"`    // for a tag
}

// GraphNode is all the graph needs to place a commit.
type GraphNode struct {
	Hash    string   `json:"hash"`
	Parents []string `json:"parents"`
}

// Commit is one row of the commit list.
type Commit struct {
	Hash        string      `json:"hash"`
	Parents     []string    `json:"parents"`
	Author      Person      `json:"author"`
	Committer   Person      `json:"committer"`
	AuthoredAt  int64       `json:"authoredAt"`
	CommittedAt int64       `json:"committedAt"`
	Subject     string      `json:"subject"`
	References  []Reference `json:"references"`
}

// CommitDetails adds what the details pane shows.
type CommitDetails struct {
	Commit
	Body      string       `json:"body"`
	Signature Signature    `json:"signature"`
	Files     []FileChange `json:"files"` // without hunks; the diff is asked per file
	Contained []string     `json:"contained"` // branches and tags that contain it
}

// WorkingCopy is the state of the files against the index and HEAD.
type WorkingCopy struct {
	Branch    string        `json:"branch"`   // empty when detached
	Head      string        `json:"head"`     // empty in a repository without commits
	Upstream  string        `json:"upstream"`
	Ahead     int           `json:"ahead"`
	Behind    int           `json:"behind"`
	Staged    []StatusEntry `json:"staged"`
	Unstaged  []StatusEntry `json:"unstaged"`
	Conflicts []Conflict    `json:"conflicts"`
	Sequence  *Sequence     `json:"sequence"` // nil when nothing is in progress
}

// StatusEntry is one file of a status list.
type StatusEntry struct {
	Path         string           `json:"path"`
	PreviousPath string           `json:"previousPath"`
	Status       FileChangeStatus `json:"status"`
	Additions    int              `json:"additions"`
	Deletions    int              `json:"deletions"`
	Binary       bool             `json:"binary"`
	Submodule    bool             `json:"submodule"`
	LargeFile    bool             `json:"largeFile"` // an LFS pointer
}

// SequenceKind is the unfinished operation Git is in.
type SequenceKind string // merge, rebase, cherryPick, revert, bisect, applyMailbox

// Sequence describes an unfinished operation.
type Sequence struct {
	Kind      SequenceKind `json:"kind"`
	Source    string       `json:"source"`   // what is being merged or rebased
	Onto      string       `json:"onto"`
	Step      int          `json:"step"`     // 2 of 5
	Steps     int          `json:"steps"`
	Stopped   string       `json:"stopped"`  // conflict, edit, emptyCommit, hookFailed
	Current   string       `json:"current"`  // the commit being applied
	CanSkip   bool         `json:"canSkip"`
}

// Conflict is a file Git could not merge.
type Conflict struct {
	Path     string `json:"path"`
	Kind     string `json:"kind"` // bothModified, bothAdded, deletedByUs, deletedByThem, ...
	Binary   bool   `json:"binary"`
	Resolved bool   `json:"resolved"`
	Markers  int    `json:"markers"` // conflict blocks left in the file
}

// RebaseStep is one line of an interactive rebase.
type RebaseStep struct {
	Action  string `json:"action"` // pick, reword, edit, squash, fixup, drop
	Hash    string `json:"hash"`
	Message string `json:"message"` // for reword and squash
}

// Stash is one stash entry.
type Stash struct {
	Index     int    `json:"index"`
	Commit    string `json:"commit"`
	Message   string `json:"message"`
	Branch    string `json:"branch"`
	CreatedAt int64  `json:"createdAt"`
	Safety    bool   `json:"safety"`
}

// Remote is one remote of a repository.
type Remote struct {
	Name      string `json:"name"`
	FetchURL  string `json:"fetchUrl"`
	PushURL   string `json:"pushUrl"`
	Host      string `json:"host"`
	Owner     string `json:"owner"`
	Project   string `json:"project"`
	AccountID string `json:"accountId"`
}

// BlameBlock is a run of lines last changed by one commit.
type BlameBlock struct {
	Commit       string `json:"commit"`
	Author       string `json:"author"`
	AuthoredAt   int64  `json:"authoredAt"`
	Subject      string `json:"subject"`
	StartLine    int    `json:"startLine"`
	LineCount    int    `json:"lineCount"`
	PreviousPath string `json:"previousPath"`
	PreviousLine int    `json:"previousLine"`
}

// PlannedCommand is one git invocation of an operation, shown in the preview and the log.
type PlannedCommand struct {
	Arguments   []string `json:"arguments"`
	Note        string   `json:"note"`
	Destructive bool     `json:"destructive"`
}

// CustomAction is a user script.
type CustomAction struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Targets     []string `json:"targets"`
	Script      string   `json:"script"`
	Interpreter string   `json:"interpreter"`
	Shortcut    string   `json:"shortcut"`
	Output      string   `json:"output"` // terminal, dialog, none
	InMenu      bool     `json:"inMenu"`
	InToolbar   bool     `json:"inToolbar"`
	Confirm     bool     `json:"confirm"`
	Refresh     bool     `json:"refresh"`
}
```

`Person` is a name and an email. `Signature` is a state (none, good, bad, unknown key), a kind (GPG, SSH) and the signer. `Submodule`, `Worktree` (Overdrive's `ListedWorktree`), `Account`, `RemoteRepository`, `SearchQuery` and `Operation` follow the tables and features above.

### 8.4 Events

Published on the event bus and forwarded to the frontend, as in Overdrive.

| Event | Payload | When |
|---|---|---|
| `repository:changed` | repository ID, what changed (`workingCopy`, `references`, `head`, `stashes`, `configuration`) | The watcher saw a change, or an operation finished |
| `repository:list-changed` | | A repository was added, removed, moved or found missing |
| `operation:started` | operation ID, repository ID, title, cancellable | |
| `operation:progress` | operation ID, phase, percent, detail | Git reported progress |
| `operation:output` | operation ID, text | A line of output |
| `operation:finished` | operation ID, result, message | |
| `sequence:changed` | repository ID, the `Sequence` or nothing | A merge or rebase started, stopped or ended |
| `prompt:requested` | prompt ID, kind (`credentials`, `passphrase`, `hostKey`, `confirm`), details | Git or an action needs an answer |
| `prompt:closed` | prompt ID | Answered, cancelled or timed out |
| `fetch:finished` | repository ID, new commits per branch, error | A background fetch ended |
| `history:topology` | repository ID, request ID, a batch of `GraphNode` | The graph is loading |
| `blame:blocks` | request ID, a batch of `BlameBlock` | Blame is streaming |

### 8.5 Secrets

| Secret | Where |
|---|---|
| Account tokens | Keychain, `account:<id>`, through `secrets.Store` |
| Git passwords and tokens for HTTPS remotes | Git's credential helper (on macOS, `osxkeychain`). Slophaus never stores them itself |
| SSH key passphrases | The SSH agent, or asked each time. Slophaus does not store them |
| The helper token | A file only the user can read, replaced at every launch |

---

## 9. Settings and configuration

Overdrive's five places (section 4.3) plus Git's own configuration. The rule for choosing: if Git has a setting for it, use Git's. If it is about the window, `localStorage`. If it is a secret, the Keychain. If the user might edit or copy it by hand, a file. If it is a list of things with a life of their own, a table. Everything else is a key in the `settings` table.

### 9.1 Git's configuration (read and written with `git config`)

| What | Key | Scope |
|---|---|---|
| Name and email | `user.name`, `user.email` | Global, or per repository |
| Default branch name | `init.defaultBranch` | Global |
| Pull behavior | `pull.rebase`, `pull.ff` | Global, or per repository |
| Autostash | `rebase.autoStash`, `merge.autoStash` | Global |
| Prune on fetch | `fetch.prune` | Global |
| Autosquash | `rebase.autoSquash` | Global |
| Signing | `commit.gpgSign`, `tag.gpgSign`, `gpg.format`, `user.signingKey` | Global, or per repository |
| Commit template | `commit.template` | Global, or per repository |
| Remembered resolutions | `rerere.enabled` | Global |
| Diff and merge tools | `diff.tool`, `merge.tool`, `difftool.<name>.cmd`, `mergetool.<name>.cmd` | Global |
| Remotes and upstreams | `remote.*`, `branch.*` | Repository |
| Git flow | `gitflow.branch.*`, `gitflow.prefix.*` | Repository |
| Submodule behavior | `submodule.recurse` | Global, or per repository |

The settings page shows where a value comes from (global or this repository) and writes it back to the same place.

### 9.2 Preferences in the `settings` table

Each feature owns its keys behind typed getters and setters with a default. A repository can override the ones marked R through `repository_settings`.

| Key | Type | Default | Meaning |
|---|---|---|---|
| `general.restoreTabs` | bool | `true` | Reopen the tabs of the last session |
| `general.cloneFolder` | path | empty | Where the clone dialog starts. Asked the first time, then remembered |
| `general.openIn` | text | `tabs` | `tabs` or `windows` |
| `general.language` | text | `en` | Interface language |
| `git.executable` | path | empty | The Git to run. Empty means the first one on the path |
| `sourceControl.fetchIntervalMinutes` | int | `10` | Background fetch. 0 turns it off. R. Overdrive's key |
| `synchronization.networkTimeoutSeconds` | int | `60` | End a network command after this long without output |
| `synchronization.forcePush` | text | `lease` | `never`, `lease` or `allow` |
| `synchronization.pushAfterCommit` | bool | `false` | The commit box starts with "push" checked. R |
| `references.protectedBranches` | text | `main, master, develop, release/*` | Patterns. R |
| `safety.previewCommands` | bool | `true` | Show the commands before multi-step and destructive actions |
| `safety.stashBeforeDestructive` | bool | `true` | Make a safety stash |
| `safety.keepDays` | int | `14` | How long safety entries are kept. R |
| `workingCopy.untrackedToTrash` | bool | `true` | Discarding an untracked file moves it to the Trash |
| `workingCopy.stagingMode` | text | `split` | `split`, `single` or `none`. R |
| `commit.recentMessageCount` | int | `20` | |
| `commit.subjectGuide`, `commit.bodyGuide` | int | `50`, `72` | Where the length counter turns amber |
| `commit.spellCheck` | bool | `true` | |
| `diffs.contextLines` | int | `3` | |
| `diffs.ignoreWhitespace` | bool | `false` | |
| `diffs.tabWidth` | int | `4` | R |
| `diffs.wordHighlights` | bool | `true` | |
| `diffs.largeFileKilobytes` | int | `512` | Above this a diff is not computed until asked. Overdrive's limit for untracked files |
| `history.order` | text | `date` | `date` or `topological`. R |
| `history.topologyLimit` | int | `200000` | The most commits the graph loads before it asks |
| `history.showStashes` | bool | `false` | Stashes on the graph |
| `links.patterns` | JSON | `[]` | Issue link patterns: a regular expression and a URL. R |
| `worktrees.folder` | text | `../{name}.worktrees` | Where new worktrees go. R |
| `watching.intervalMilliseconds` | int | `1500` | The check interval for the repository in front |
| `notifications.<event>` | bool | varies | One key per event of 6.35 |
| `avatars.source` | text | `initials` | `initials`, `gravatar` or `hosting` |
| `updates.automatic` | bool | `true` | Overdrive's key |
| `tools.editor`, `tools.terminal` | text | empty | Preferred editor and system terminal |

### 9.3 View preferences in `localStorage`

Keys are named `slophaus.<name>`.

| Key | Content |
|---|---|
| `slophaus.appearance`, `slophaus.theme.light`, `slophaus.theme.dark`, `slophaus.accent` | Appearance, one theme per appearance, accent color |
| `slophaus.iconSet`, `slophaus.toolbar.style`, `slophaus.toolbar.items` | Icon set, what toolbar buttons show, the toolbar's items in order |
| `slophaus.sidebar.width`, `slophaus.sidebar.sections`, `slophaus.sidebar.collapsed` | Width, order and visibility of sections, collapsed ones per repository |
| `slophaus.history.layout`, `slophaus.history.columns`, `slophaus.history.splits` | Details below or beside, columns and widths, split positions |
| `slophaus.status.splits`, `slophaus.commitBox.position` | Split positions, where the commit box sits |
| `slophaus.diff.mode` | Unified or side by side |
| `slophaus.density`, `slophaus.font.interface`, `slophaus.font.code`, `slophaus.font.codeSize`, `slophaus.motion` | Density, fonts, reduced motion |
| `slophaus.bottomPanel` | Open or not, height, selected tab |
| `slophaus.shortcuts` | Shortcut overrides (Overdrive's format) |
| `slophaus.dialogs.<name>` | Choices remembered by a dialog, per repository |

### 9.4 Secrets in the Keychain

Section 8.5.

### 9.5 User content in files

Themes, icon sets, plugins, `custom-actions.json`, the commit template. Section 8.1.

### 9.6 Entities in tables

Repositories, groups, tabs, accounts, saved searches, subtrees, operations, safety entries. Section 8.2.

---

## 10. Backend architecture

Go, laid out like Overdrive: `src/features/<name>` slices that never import each other, `src/domain` for shared types, `src/shared` for helpers, `src/app` for wiring.

### 10.1 Feature slices

| Slice | Owns | Origin |
|---|---|---|
| `repositories` | The list, groups, add, create, scan, clone, trust, missing folders | Overdrive `projects` |
| `tabs` | Open tabs and their view state | New |
| `references` | Branches, remote branches, tags: list, create, rename, delete, upstream, protection | Overdrive `sourcecontrol/commit_actions.go` |
| `history` | Topology, commit rows, commit details, search, file history | Overdrive `sourcecontrol/history.go`, `commit_details.go` |
| `workingcopy` | Status, stage, unstage, discard (file, hunk, line), ignore, commit and its options, recent messages | Overdrive `sourcecontrol/service.go` |
| `diffs` | Every diff: working copy, index, commit, two commits, stash. Image and text versions. The change watcher | Overdrive `diffs` |
| `synchronization` | Fetch, pull, push, background fetch, pre-flight checks | Overdrive `sourcecontrol/synchronization.go` |
| `integration` | Merge, rebase, interactive rebase, cherry-pick, revert, reset, and the state of an unfinished sequence | New, with Overdrive's cherry-pick and revert |
| `conflicts` | The conflict list, the three versions of a file, resolve and unresolve, the external merge tool | New |
| `stashes` | Stash, apply, pop, drop, branch, the dry run | New |
| `safety` | Safety stashes and deleted references, undo, expiry | New |
| `remotes` | Remotes of a repository, address tests | New |
| `submodules`, `subtrees`, `largefiles` | Submodules, subtrees, LFS | New |
| `worktrees` | Worktrees | Overdrive `worktrees` |
| `gitflow` | Initialize, start, finish | New |
| `blame` | Blame, streamed | New |
| `patches` | Create and apply patches, archive | New |
| `accounts` | Hosting accounts, remote repository lists, links | Overdrive `reviews` clients |
| `prompts` | The broker between Git's questions and the window | Overdrive `sshconnections/gatekeeper.go` pattern |
| `operations` | The queue, the lock per repository, the activity log, cancellation | New |
| `customactions` | The actions file, repository action files and their approval, running them | New, with Overdrive `scripts` as a model |
| `terminals`, `layouts`, `editors`, `files` | Terminal panel, pane layouts, editors, file reading | Overdrive |
| `settings`, `themes`, `plugins`, `updates`, `notifications`, `windowchrome` | As in Overdrive | Overdrive |

In `src/shared`: `gitcommand` (extended), `gittest`, `objectreader` (10.4), `gitconfiguration` (typed reads and writes of Git's configuration), `helperchannel` (the loopback channel the helper subcommands use), and Overdrive's `applicationpaths`, `database`, `eventbus`, `failures`, `secrets`, `executablelookup`, `pathidentity`, `process`, `terminalhost`.

`integration` needs the working copy state, conflicts, safety and operations. It declares an interface for each in its `ports.go`, and `src/app` supplies the adapters, as Overdrive does.

### 10.2 Services bound to the frontend

Every exported method becomes a typed TypeScript function. Methods take the repository ID, not a path, so the frontend never builds paths.

| Service | Methods (not complete) |
|---|---|
| `repositories.Service` | `List`, `Groups`, `Add`, `Create`, `Scan`, `Clone`, `CheckAddress`, `Remove`, `Rename`, `SetGroup`, `SetAvatar`, `Reorder`, `Trust`, `Locate`, `Summaries` |
| `tabs.Service` | `List`, `Open`, `Close`, `Reorder`, `Activate`, `SaveViewState` |
| `references.Service` | `List`, `CreateBranch`, `Checkout`, `RenameBranch`, `DeleteBranch`, `SetUpstream`, `Compare`, `CreateTag`, `MoveTag`, `DeleteTag` |
| `history.Service` | `Topology`, `Commits`, `Details`, `Search`, `FileHistory`, `Resolve` |
| `workingcopy.Service` | `Status`, `StageFiles`, `UnstageFiles`, `StageHunk`, `UnstageHunk`, `StageLines`, `UnstageLines`, `DiscardFiles`, `DiscardHunk`, `DiscardLines`, `Ignore`, `Commit`, `LastCommitMessage`, `RecentMessages` |
| `diffs.Service` | `Unstaged`, `Staged`, `OfCommit`, `Between`, `OfStash`, `File`, `ImageVersions`, `TextVersions`, `Watch`, `Unwatch` |
| `synchronization.Service` | `Fetch`, `PlanPull`, `Pull`, `PlanPush`, `Push`, `FetchInterval`, `SetFetchInterval` |
| `integration.Service` | `PlanMerge`, `Merge`, `PlanRebase`, `Rebase`, `RebaseSteps`, `RebaseInteractively`, `CherryPick`, `Revert`, `Reset`, `ResetFile`, `Sequence`, `Continue`, `Skip`, `Abort` |
| `conflicts.Service` | `List`, `Versions`, `SaveResult`, `TakeOurs`, `TakeTheirs`, `MarkResolved`, `MarkUnresolved`, `OpenMergeTool` |
| `stashes.Service` | `List`, `Save`, `Apply`, `Pop`, `Drop`, `Branch`, `Rename`, `WouldApply` |
| `safety.Service` | `Entries`, `Undo`, `Discard` |
| `remotes.Service` | `List`, `Add`, `Update`, `Rename`, `Remove`, `Test`, `Prune` |
| `submodules.Service`, `subtrees.Service`, `largefiles.Service`, `worktrees.Service`, `gitflow.Service`, `patches.Service` | As in section 6 |
| `blame.Service` | `Start`, `Cancel` |
| `accounts.Service` | `List`, `Add`, `Remove`, `Test`, `Repositories`, `PullRequestLink`, `CommitLink` |
| `prompts.Service` | `Pending`, `Answer`, `Cancel` |
| `operations.Service` | `Running`, `Cancel`, `Log`, `Retry`, `ClearLog` |
| `customactions.Service` | `List`, `Save`, `Delete`, `Run`, `RepositoryActions`, `ApproveRepositoryActions` |

Every method that changes a repository has a `Plan...` counterpart or returns its `[]PlannedCommand` when called with `preview: true`, so the preview and the real run are built by the same code.

### 10.3 Running Git

`gitcommand.Runner` stays the only place that starts `git`. Additions:

| Addition | Detail |
|---|---|
| Fixed options | Overdrive's `LC_ALL=C` and `GIT_TERMINAL_PROMPT=0`, plus `-c core.quotePath=false`, `-c color.ui=false`, `--no-pager`, `--no-ext-diff` and `--no-textconv` for diffs |
| Read commands | Run with `GIT_OPTIONAL_LOCKS=0`, so a background status never takes the index lock away from a command the user started in a terminal |
| Write lock | One writing operation at a time per repository, queued in `operations`. Reads run alongside |
| Streaming | Output is read line by line. Progress lines (`--progress`) become `operation:progress` events |
| Cancellation | Cancelling the context ends the process group. A network command with no output for the timeout is ended the same way |
| Prompt environment | For commands that may reach a remote or sign: `GIT_ASKPASS`, `SSH_ASKPASS`, `SSH_ASKPASS_REQUIRE=force`, and the helper variables of 10.5 |
| Logging | Every write command, and every read command that fails, goes to the activity log with its duration |
| Stale lock | An `index.lock` older than a minute with no `git` process running is reported with a "Remove the lock" button, never removed silently |

Git version: Slophaus checks it at launch. I would set the minimum at 2.38 (for `rebase --update-refs`) and degrade below it, but which features need which version has to be checked in M0.

### 10.4 History at scale

Loading 100,000 commits with all their fields is slow and mostly wasted, since 30 rows are on screen. The plan is three pieces:

1. **Topology.** `git rev-list --parents --date-order` (or `--topo-order`) with the chosen scope prints hash and parents only. It is streamed to the frontend in batches of 5,000 as `GraphNode`s. The lane layout runs over them as they arrive, so the scrollbar is right from the start.
2. **Rows.** When rows scroll into view, the frontend asks `history.Commits(hashes)`. The backend answers from a long-lived `git cat-file --batch` process (`objectreader`) and parses the commit objects itself. Rows are cached in memory per repository.
3. **References.** `git for-each-ref` gives every label in one call and is joined in the frontend.

Details, changed files and diffs are asked for the selected commit only. Search does not use the cache: it runs `git log` with the filter and returns matching hashes, which are then shown as rows.

This is a design, not a measured result. Overdrive's current `History` (one `git log` with a limit) is the fallback, and it is enough for M1.

### 10.5 Credentials and other prompts

Overdrive sets `GIT_TERMINAL_PROMPT=0` and lets a command fail when it needs a password. A Git client cannot. The mechanism:

1. At launch the app opens a listener on the loopback interface (or a Unix socket in `helper/`) and writes a random token to a file only the user can read. This is what Overdrive does for `overdrive hook`.
2. Commands that may need input run with `GIT_ASKPASS` and `SSH_ASKPASS` set to the Slophaus binary itself, `SLOPHAUS_HELPER=askpass`, and the channel address and token in the environment.
3. When Git needs an answer it runs that binary with the question as its argument. `main.go` sees `SLOPHAUS_HELPER`, does not open a window, sends the question to the running app and waits.
4. `prompts` classifies the question (username, password, key passphrase, host key confirmation), publishes `prompt:requested`, and blocks until the window answers, as Overdrive's gatekeeper does.
5. The helper prints the answer and exits. Git carries on. Git's credential helper stores the password if the user ticked "Remember" (Slophaus answers the helper's own "store?" step by leaving `credential.helper` in charge).

If an account is set as the credential for a host, `prompts` answers from the Keychain without showing anything.

Unknowns to settle in M0: whether `SSH_ASKPASS_REQUIRE=force` covers host key confirmation on the macOS system SSH, how GPG's pinentry behaves when launched from an app with no terminal, and how hooks that read from the terminal should be handled.

### 10.6 Interactive rebase

`git rebase -i` wants an editor. Slophaus gives it one that is not interactive:

1. The dialog produces a `[]RebaseStep`.
2. `integration` writes the todo list and the new messages to a temporary folder, then runs `git rebase -i <base>` with `GIT_SEQUENCE_EDITOR` and `GIT_EDITOR` pointing at the Slophaus binary (`SLOPHAUS_HELPER=sequence-editor` and `SLOPHAUS_HELPER=message-editor`).
3. Git calls the sequence editor with the path of its todo file. The helper overwrites it with ours and exits.
4. For each reword and squash, Git calls the message editor with the path of the message file. The helper writes the message the user typed in the dialog for that commit.
5. A conflict, an `edit` step or a failing hook stops Git. `integration` reads the state from `.git/rebase-merge` and publishes `sequence:changed`. The banner takes over.

Autosquash, "fixup into" and "squash into" are the same path with a generated todo list.

### 10.7 Sequences

One state reader for all unfinished operations, from the files Git leaves: `MERGE_HEAD`, `rebase-merge/` and `rebase-apply/`, `CHERRY_PICK_HEAD`, `REVERT_HEAD`, `BISECT_LOG`. Overdrive already reads the rebase ones (`rebaseInProgress`). The reader runs with every status refresh, so a sequence started in a terminal shows up too. Continue, Skip and Abort map to the matching `git` subcommand for the kind.

### 10.8 Staging lines

Overdrive's `Hunk.Patch` writes a whole hunk as a patch. The line version takes the hunk and a set of selected lines and writes a smaller patch: unselected additions are left out, unselected deletions become context, and the header counts are recalculated. Then `git apply --cached` stages it, `git apply --cached --reverse` unstages it, and `git apply --reverse` discards it from the working copy. Edge cases for the tests: a file without a final newline, a selection that leaves no change, CRLF files, new files and deleted files.

### 10.9 Conflicts

- The list comes from `git status --porcelain=v2`, which gives the conflict kind per file.
- The three versions come from index stages 1, 2 and 3 (`git cat-file` through `objectreader`).
- In v1 the file with its markers is edited in the code editor. `SaveResult` writes it and reports how many conflict blocks are left. "Mark resolved" runs `git add`. The three-way editor of 1.1 reads the three versions and saves through the same `SaveResult`.
- "Take ours" and "take theirs" for a whole file are `git checkout --ours` and `--theirs`, then `git add`.
- The external tool runs `git mergetool` for one file in the terminal panel, so tools that need a terminal work.

### 10.10 Watching

Overdrive's `ChangeWatcher` is kept: a fingerprint of `HEAD`, the status and the size and time of changed files, every 1.5 seconds for the repository in front. Added: a fingerprint of `for-each-ref` output so branch and tag changes are noticed, a slower cycle for background tabs, and an immediate check when the window gets focus. File system events on `.git` are an optimization to try in M0 if polling costs too much on a large repository.

### 10.11 Git flow

A small state machine over plain commands: read the `gitflow.*` keys, check the preconditions (clean working copy, branch exists, base is up to date), build the `[]PlannedCommand` for the chosen options, run them as one operation. A failure in the middle (a conflict in the merge) leaves a sequence, and the remaining commands are kept so "Continue" finishes the flow.

### 10.12 Failure kinds

Added to Overdrive's `failures` so the frontend can react:

| Kind | Example | Reaction |
|---|---|---|
| `gitMissing`, `gitTooOld` | No `git` on the path | A page with install instructions |
| `notARepository` | The folder has no `.git` | Offer to create one |
| `repositoryMissing` | The folder is gone | "Locate" or "Remove" |
| `authenticationFailed` | Wrong token | The credentials prompt again, with the reason |
| `hostUnreachable` | No network | Toast with "Retry" |
| `pushRejected` | Remote has new commits | Offer "Pull first" |
| `protectedBranch` | Force push to `main` | Explain, link to the setting |
| `wouldOverwrite` | Checkout over local changes | The stash, discard or cancel dialog |
| `conflicts` | A merge stopped | Show the conflict view |
| `sequenceInProgress` | Pull during a rebase | Point at the banner |
| `hookFailed` | Pre-commit returned 1 | Show the hook output |
| `indexLocked` | Another `git` is running | Wait and retry, or report a stale lock |
| `unbornBranch`, `detachedHead` | Nothing to push | Explain what to do |
| `cancelled`, `timedOut` | | Toast only |

---

## 11. Frontend architecture

Angular 22 as in Overdrive: zoneless, standalone components, signals, CodeMirror 6, Phosphor icons.

```
frontend/src/app/
  core/               runtime bridge, theme, shortcuts, dialogs, plugins, notifications, updates (from Overdrive)
    repositories/     repositories-store, tabs-store
    repository/       one set of stores per open tab: references-store, working-copy-store,
                      history-store, sequence-store, stashes-store
    operations/       operations-store (running, log), prompts-store
    customization/    toolbar-store, icon-set-store, layout-store
  shared/             from Overdrive, plus the new shared components of 7.26
  features/
    workspace-shell, title-bar, status-bar, command-palette, settings, terminal, layout (from Overdrive, new content)
    repository-tabs, repository-toolbar, repository-sidebar, repository-browser
    history-view, status-view, conflict-view, stash-view, search-view, blame-view
    dialogs/          one folder per dialog of 7.25
    activity-panel, repository-settings
```

| Topic | Design |
|---|---|
| Stores | Signal stores. The stores under `core/repository` exist once per open tab and are provided at the tab's component, so two repositories never share state. They call the bound services and listen to the events of 8.4 |
| Refresh | A store reloads only the part named in `repository:changed` (`workingCopy`, `references`, ...). No full reloads |
| Commit list | A virtual list with fixed row height. The graph is drawn per row as an SVG from the lane layout (Overdrive's `GraphRow`). The layout runs in a web worker for long histories |
| Diff view | Overdrive's diff components for the unified view and `merge-editor` for side by side. Long diffs render the hunks on screen only |
| Conflict editing (v1) | Overdrive's `code-editor` with a small extension that finds conflict markers, tints the two sides and moves between conflicts |
| Three-way editor (1.1) | Two read-only CodeMirror views and one editable, with shared scrolling and a conflict model (blocks with base, ours, theirs, chosen lines). Built on `@codemirror/merge`. Whether that extension can do three panes directly or we compose two two-way views is a question for a spike at the start of 1.1 |
| Commands | Every action registers in Overdrive's `CommandRegistry` with a `when` condition (a repository is open, a commit is selected, no sequence is running). The toolbar, menus, palette and shortcuts all run commands, so they cannot disagree |
| Menus | Built from command lists per target type. Custom actions and plugin commands are appended |
| Dialogs | Loaded on first use with `@defer`, as Overdrive does. Each takes a plan from the backend and shows it in `command-preview` |
| Prompts | `prompts-store` shows `prompt:requested` as a dialog over whatever is open, and answers through `prompts.Service` |
| Errors | `readFailure` from Overdrive. The kinds of 10.12 map to the reactions listed there |
| Text | Overdrive's i18n layer. English only in v1 |

---

## 12. Customization

The request asks for a highly customizable app. This section collects everything that can be changed and where it is kept. Most of it is Overdrive's machinery with more things connected to it.

### 12.1 Themes

- Light, dark or system. One theme remembered per appearance.
- A theme is a JSON file of token overrides (Overdrive's format). Slophaus adds tokens for the things a Git client draws: six lane colors (`--lane-0` to `--lane-5`), diff backgrounds (`--diff-add`, `--diff-del` and their strong versions), and label colors per reference kind.
- Bundled themes, user themes in the themes folder, plugin themes.
- An accent color picker that overrides the theme's accent.
- The terminal palette follows the theme (Overdrive's `terminal` block).

### 12.2 Fonts and density

- Interface font, code font and size, tab width.
- Density (compact, regular, roomy) changes row heights in the commit list, file lists and sidebar.
- Reduced motion.

### 12.3 Icon sets

- An icon set is a folder with a `set.json` that maps toolbar item identifiers to image files (PNG or SVG), plus a name and whether the images should be tinted by the theme.
- Bundled: glossy orange (the `Default` folder of the icon collection), glossy blue and glossy pink (`PPFA/Blue`, `PPFA/Pink`), and line (Phosphor, tinted).
- User sets go in `icons/<name>/`. Plugins can contribute sets.
- A missing image falls back to the line icon, so a partial set works.

### 12.4 Toolbar

- Choose the items, their order, separators and a flexible space (mockup 15).
- Buttons show icon and label, icon only, or label only. The toolbar can be hidden.
- Custom actions and plugin commands can be toolbar items.
- Restore the default.

### 12.5 Layout

- History: details below or beside. File status: split, single list or no staging. Commit box at the bottom, top or in the sidebar.
- Sidebar: section order and visibility, width, hidden.
- Commit list: columns, order and widths.
- Diff: unified or side by side, context, whitespace.
- Tabs or separate windows.
- Overdrive's pane tree is available for an "advanced layout": split the main area and put any view in any pane (for example History on the left and File status on the right). Saved per repository. This comes late in M5 and can move to 1.1 without hurting parity.

### 12.6 Shortcuts

Every command can be rebound or turned off (Overdrive's settings section). Conflicts are flagged.

### 12.7 Custom actions

Section 6.29. They are the cheapest way to add something Slophaus does not do.

### 12.8 Plugins

Overdrive's plugin system with the agent parts removed and repository parts added.

| Contribution or call | Permission | What it gives |
|---|---|---|
| `themes`, `themeFiles`, `stylesheets`, `statusBarItems`, `commands`, `panels` | As in Overdrive | As in Overdrive. Panels show in the bottom panel or as a sidebar section |
| `iconSets` | `themes` | Icon sets |
| `slophaus.repositories.list()`, `selected()` | `repositories.read` | The repositories, the one in front |
| `slophaus.repository.status()`, `references()`, `log({limit})`, `selection()` | `repositories.read` | Read state of the repository in front |
| `slophaus.git.run(arguments)` | `git.run`, asked each time by default | Run a `git` command in the repository in front. Shown in the activity log |
| `slophaus.menus.add(target, {title, command})` | `interface.commands` | An item in the commit, branch or file menu |
| Events `repository.changed`, `commit.created`, `operation.finished`, `selection.changed` | `repositories.read` | |
| `process.run`, `network:<origin>`, `storage`, `notifications` | As in Overdrive | As in Overdrive |

Plugins run in Overdrive's sandboxed frames and can only do what the user allowed.

### 12.9 Per repository

Most preferences can be overridden for one repository (the R keys of 9.2), and identity, signing and pull behavior through Git's own per-repository configuration.

---

## 13. Keyboard shortcuts and commands

Defaults. All can be changed. The Git action shortcuts are the ones I remember from Sourcetree for Mac. I did not verify them against the current version, so check them before relying on muscle memory.

| Command | Identifier | Default |
|---|---|---|
| Command palette | `palette.open` | `Cmd+K` |
| File status, History, Search | `view.status`, `view.history`, `view.search` | `Cmd+1`, `Cmd+2`, `Cmd+3` |
| Repositories | `repositories.show` | `Cmd+0` |
| Open a repository, new tab | `repository.open` | `Cmd+O`, `Cmd+T` |
| Clone | `repository.clone` | `Cmd+Shift+O` |
| Close tab | `tab.close` | `Cmd+W` |
| Next and previous tab | `tab.next`, `tab.previous` | `Ctrl+Tab`, `Ctrl+Shift+Tab` |
| Refresh | `repository.refresh` | `Cmd+R` |
| Commit (go to the commit box) | `commit.focus` | `Cmd+Shift+C` |
| Commit now | `commit.run` | `Cmd+Enter` |
| Amend toggle | `commit.amend` | `Cmd+Shift+A` |
| Stage and unstage the selection | `stage.toggle` | `Space` |
| Stage all, unstage all | `stage.all`, `unstage.all` | `Cmd+Shift+Enter`, none |
| Discard | `changes.discard` | `Cmd+Shift+R` |
| Fetch, pull, push | `sync.fetch`, `sync.pull`, `sync.push` | `Cmd+Shift+F`, `Cmd+Shift+L`, `Cmd+Shift+P` |
| Branch, merge, tag, stash | `branch.create`, `merge.open`, `tag.create`, `stash.save` | `Cmd+Shift+B`, `Cmd+Shift+M`, `Cmd+Shift+T`, `Cmd+Shift+S` |
| Rebase | `rebase.open` | `Option+Cmd+R` |
| Switch branch | `branch.switch` | `Cmd+B` then type, or the status bar |
| Continue, abort a sequence | `sequence.continue`, `sequence.abort` | `Cmd+Shift+Enter` in the banner, none |
| Next and previous conflict | `conflict.next`, `conflict.previous` | `F7`, `Shift+F7` |
| Next and previous hunk | `diff.nextHunk`, `diff.previousHunk` | `]`, `[` |
| Next and previous file | `diff.nextFile`, `diff.previousFile` | `J`, `K` |
| Unified or side by side | `diff.toggleMode` | `Cmd+Shift+D` |
| Blame, file history | `file.blame`, `file.history` | `Cmd+Shift+G`, `Cmd+Shift+H` |
| Copy the hash | `commit.copyHash` | `Cmd+C` on a commit |
| Find in the list | `list.filter` | `Cmd+F` |
| Sidebar | `sidebar.toggle` | `Cmd+\` |
| Bottom panel, terminal | `panel.toggle`, `terminal.toggle` | `Cmd+J`, `` Ctrl+` `` |
| Settings | `settings.open` | `Cmd+,` |
| Light or dark | `appearance.toggle` | none |

`Cmd+B` is "switch branch" here. In Overdrive it toggles the sidebar, which moves to `Cmd+\` (open question 9).

---

## 14. Errors and edge cases

| Case | Behavior |
|---|---|
| Git is not installed, or too old | A page instead of the window content, with the install command for Homebrew and Xcode's tools |
| An empty repository (no commits) | File status works. History shows "No commits yet". Branch actions that need a commit are disabled with the reason |
| Detached `HEAD` | The status bar and sidebar say so. Commit works, with a hint to create a branch. Push is disabled |
| A bare repository | Opens read only: History, Search, references |
| A shallow clone | History marks the boundary. "Fetch more history" and "Fetch everything" |
| A sequence in progress when the repository opens | The banner shows at once |
| The index is locked | Wait up to 5 seconds, then report who holds it if known |
| A repository in Dropbox or iCloud | A notice the first time: syncing a `.git` folder can corrupt it. No blocking |
| Tens of thousands of untracked files | The status call uses `--untracked-files=normal` (folders, not every file) and the list says "node_modules/ (untracked folder)" with an "Ignore" button |
| Very large or binary files | No diff until asked. Size shown |
| LFS files without `git-lfs` | Pointer shown as text with a notice |
| File names that are not UTF-8, or contain newlines | `-z` output everywhere, so parsing is safe. Shown with the bad bytes escaped |
| Case-only renames on macOS | Shown as a rename. Checkout problems caused by them are explained instead of shown raw |
| CRLF and whitespace-only changes | "Only whitespace or line endings changed" instead of an empty-looking diff |
| File mode changes | Shown as a line in the diff header. A setting to ignore them (`core.fileMode`) |
| A push is rejected | Detected before it runs when possible. Otherwise the reason and "Pull first" |
| A hook fails or asks a question | The output is shown. A hook that waits for terminal input is ended at the timeout with an explanation |
| Authentication fails | The prompt again with the reason, up to three times, then stop |
| The network drops during a clone or fetch | The partial clone is removed. A fetch can simply be retried |
| A rebase rewrites pushed commits | A warning before, and the push dialog offers force with lease after |
| A commit is made during a sequence | Allowed only where Git expects it (finishing a merge) |
| The folder is moved or deleted while open | The tab shows "Folder not found" with Locate and Close |
| A submodule is not initialized | Shown with an "Initialize" button |
| A worktree's folder is gone | Marked as prunable with a "Prune" button |
| Two windows on the same repository | They share one write queue. Both refresh on `repository:changed` |
| The app quits during an operation | Git's own state is the truth. On the next launch the sequence reader shows where things stand |
| A safety stash cannot be created | The destructive action stops and says why. It can be forced after a second confirmation |

---

## 15. Security and privacy

| Topic | Design |
|---|---|
| Telemetry | None |
| Network | Only `git` to your remotes, the hosting APIs of accounts you added, avatars if turned on, and the update check |
| Tokens | Account tokens in the Keychain. Git passwords in Git's credential helper. Nothing secret in the database, `localStorage` or logs |
| The helper channel | Loopback or a Unix socket, with a token that changes at every launch, readable only by the user. The helper refuses to run without it |
| Logs | URLs are stripped of embedded credentials before they are stored or shown |
| Opening a repository you did not create | A repository's own configuration can make Git run programs (`core.fsmonitor`, `core.sshCommand`, diff and merge drivers, hooks). For a repository that Slophaus did not clone or create and the user has not marked as trusted, read commands run with those settings neutralized (`-c core.fsmonitor=false`, no external diff, no text conversion) and a bar offers "Trust this repository". Hooks only run on write commands, which the user starts. The exact list of settings to neutralize needs a review in M0 |
| Repository action files | `.slophaus/actions.json` is never run until approved, and approval is tied to the file's content |
| Custom actions and plugins | Run with the user's rights. Plugins are sandboxed and permissioned as in Overdrive |
| Destructive commands | Preview, confirmation, safety stash, protected branches (6.20) |
| Force push | Off by default except with lease, never on protected branches |
| Avatars | Gravatar sends a hash of every author's email to a third party, so it is off by default |
| Updates | Overdrive's updater. Signing and notarization as in section 17 |

---

## 16. Testing

| Layer | How |
|---|---|
| Parsers | Table-driven tests, as Overdrive requires: status (porcelain v2), `for-each-ref`, `rev-list --parents`, commit objects, blame porcelain, stash list, worktree list, progress lines, configuration. Odd inputs included (unusual file names, no newline at end of file, empty repositories) |
| Git behavior | Scenario tests that drive the real `git` against repositories built by `gittest`: every operation of section 6, including each sequence stopping and continuing |
| Line staging | Property-style tests: stage any subset of lines, then the staged plus unstaged diffs must equal the original change |
| Prompts and helpers | Tests that run the built binary as askpass and as sequence editor against a fake channel |
| Graph | Overdrive's `commit-graph.spec.ts`, plus golden layouts for a few real histories |
| Frontend | Vitest for stores and pure functions, as in Overdrive. Component tests for the commit list, file list, diff view and rebase dialog |
| Performance | A script that times opening, status, scrolling History and blame on three public repositories of different sizes. The numbers go in the repository so regressions show |
| Parity | The table in 3.1 as a manual checklist, run against Sourcetree side by side before 1.0 |
| Safety | For every destructive action: do it, undo it, compare the working copy byte for byte |

---

## 17. Build, packaging and milestones

### 17.1 Build

Overdrive's setup, renamed: `wails3 task dev` for development, `wails3 task bindings` to regenerate the TypeScript bindings, `wails3 task test` and `lint`, Taskfiles for the macOS app bundle, signing and notarization, GitHub Actions for lint, tests and releases, Conventional Commits and the release script. Bundle identifier `app.slophaus.desktop` (a placeholder). The binary also answers `slophaus <path>` to open a repository from a terminal, through Overdrive's single instance mechanism.

The code lives outside the notebook. I would put it at `~/Work/slophaus` (open question 10).

### 17.2 Milestones

Sizes are rough guesses for one person working with a coding agent. Nothing here has been estimated from real work. The total is still about 16 weeks: moving the three-way editor to 1.1 takes about a week out of M3, git flow moves a week from M4 to M3, and publishing adds about a week to M5.

| Milestone | Content | Done when | Guess |
|---|---|---|---|
| M0 Spikes | Strip Overdrive down to a shell that starts. Askpass round trip for HTTPS and SSH, including host keys. Sequence editor round trip. Topology and row loading on a 100,000 commit repository. Poll cost on a large working copy. Minimum Git version. Settings to neutralize for untrusted repositories. The three publishing blockers of 17.4: name, icon license, our license | Each unknown in sections 10 and 15 has an answer and the plan is corrected | 1 week |
| M1 Browse | Fork and strip. Repositories tab, groups, add. Tabs. Sidebar with references. History with the graph, options, details and diffs. File status, read only. Command palette. Themes | Any repository can be opened and explored, and it stays in step with changes made in a terminal | 3 weeks |
| M2 Daily loop | Stage, unstage, discard by file, hunk and line. Commit with all options. Clone and create. Fetch, pull, push with prompts and progress. Branches and tags. Stashes. Safety stash and undo. Terminal panel and activity log | A normal working day needs no terminal: branch, change, commit, push | 4 weeks |
| M3 Integrate | Merge, rebase, interactive rebase, cherry-pick, revert, reset. Sequences and the banner. Conflicts: take a side, edit with the markers highlighted, external tools. Command preview. Git flow: initialize, start and finish feature, release and hotfix | A rebase with conflicts and a squash can be done start to finish in the window, and a feature and a release can be started and finished with git flow | 3 weeks |
| M4 Parity | Search. Blame and file history. Worktrees. Remotes and repository settings. Patches and archive. Custom actions. Accounts and the remote list. Issue links. Then submodules, subtrees and LFS, last | Every v1 row of the table in 3.1 is checked | 2 weeks |
| M5 Customize and publish | Toolbar editor and icon sets. Layout options. All settings sections. Plugins with the repository API. Notifications. Updates. Performance pass. Everything in 17.4: first-run screens, Developer ID signing and notarization, license notices, README and documentation, the release pipeline | A signed 1.0 that someone else can download, install and use without my help | 3 weeks |
| M6 Version 1.1 | The three-way conflict editor first. Then reflog and undo, bisect, LFS locking, pull request list, stale branches, OAuth, key helper, image comparison, advanced pane layout, Windows and Linux | Each ships when ready | Open |

M1 is already useful as a fast history browser. M2 is the point where it can replace Sourcetree for most days. If time runs short, submodules, subtrees, LFS and accounts are the parts of M4 that can move to 1.1 with the least pain. Git flow does not move.

### 17.3 Order inside the milestones

A few things have to come early because much else stands on them:

1. `operations` (queue, lock, log) before any write feature. Retrofitting it is expensive.
2. `PlannedCommand` in every write method from the first one, so the preview is never a separate code path.
3. The `prompts` broker before pull and push.
4. The sequence reader before merge, so every later feature can check "is something in progress".
5. The command registry entries with `when` conditions before the toolbar and menus.

### 17.4 Publishing

Decided on 2026-12-20: Slophaus will be published. Three things have to be settled before any public release (the name needs only its checks now), and it adds work a personal tool could skip.

Blockers:

| Item | State on 2026-12-20 | What to do |
|---|---|---|
| The name | Slophaus, chosen 2026-12-20. One web search found no app, tool or GitHub project using it. I did not do a trademark search, and I did not check whether the domain or the GitHub name is free. Two earlier names were dropped: Gitly clashed with a Git hosting project ([StackShare listing](https://stackshare.io/gitly)), and Gitter is a chat service for developers that is still running ([gitter.im](https://gitter.im/)) | A trademark search for "Slophaus" in software, and a check of the domain and the GitHub organization name, before anything is published. The binary, data folder, bundle identifier, storage keys and plugin API all carry the name, so do it before M1 |
| The icon license | `~/Resources/Icons` has no license file, the PNG files carry no origin information, and a web search for the file names did not identify the set | Find where the collection came from. If it cannot be redistributed, the line set is the only bundled set, and the glossy sets stay something a user drops into the icon folder themselves |
| Slophaus's own license | Not chosen. Open source or not is not decided either | Overdrive is MIT. If Slophaus is open source, the simple choice is MIT too: keep Overdrive's copyright notice and add ours (open question 13) |

Work:

| Area | What |
|---|---|
| Signing | A Developer ID certificate, the hardened runtime, notarization and a stapled disk image. Overdrive's macOS Taskfile already has `sign` and `sign:notarize` tasks, which need our identity. This needs an Apple Developer Program membership (open question 14) |
| Releases and updates | Overdrive's release script, GitHub Actions and updater, which reads GitHub releases. The repository has to be public for that to work as it is |
| License notices | Overdrive's MIT notice, and a notices file for what is bundled (Wails, Angular, CodeMirror, xterm.js, Phosphor, JetBrains Mono, the SQLite driver). I have not read each of those licenses |
| Sourcetree's name | "Sourcetree" belongs to Atlassian. Slophaus is described as a Git client. No Atlassian names, icons or screenshots in the app or on its pages, and a line saying it is not affiliated with Atlassian wherever a comparison is made |
| First run | A welcome screen for someone with no repositories yet, the "Git is not installed" page, a check that name and email are set in Git's configuration, and defaults that do not assume my folders (the clone folder is asked the first time instead of defaulting to `~/Code`) |
| Untrusted repositories | The handling in section 15 matters more once other people open repositories I have never seen. Add a security policy file and a contact |
| Documentation | README with screenshots, install instructions, a page per feature area, the formats (themes, icon sets, custom actions, plugins), a changelog |
| Support | Issue templates, and a "copy diagnostics" command (versions, settings that differ from the defaults, the last operations with secrets masked) |
| Accessibility | Every action reachable by keyboard, visible focus, labels on icon buttons, contrast checked in both themes. Overdrive's level is the starting point. I have not audited it |
| Privacy | A short statement: no telemetry, what the update check sends, what avatars send when they are turned on |
| Bundle identifier | A real reverse-domain name instead of the placeholder |
| Platforms | Publishing makes Windows and Linux a likelier request. They stay in 1.1 (open question 3) |

---

## 18. Risks and open questions

### Risks

| Risk | Why it matters | What reduces it |
|---|---|---|
| Scope | "Everything Sourcetree does" is about 45 rows, and each has edge cases | The table in 3.1 is the contract. Anything not in it waits. M2 is a usable stopping point |
| Prompts without a terminal | Credentials, host keys, GPG and hooks all assume a terminal in places | M0 spike. The terminal panel is the fallback: run the failing command there |
| Conflicts without the three-way editor | Version 1 resolves conflicts the way Sourcetree does, and that is Sourcetree's most quoted gap | The marker editor and external tools are in v1, so a conflict is never a dead end. The three-way editor is first in 1.1 |
| Performance on large repositories | It is Sourcetree's main complaint, and a webview is not a native list | Two-step history, virtual lists, measured budgets in the repository from M1 |
| The webview | The system webview differs between macOS versions and is not under our control. The glossy PNG icons and CodeMirror at scale have to be checked on the oldest macOS we support | Overdrive runs on the same stack with CodeMirror and xterm.js, which is reassuring but not a proof |
| Data loss | A Git client that loses work once is not trusted again | Safety stash, preview, byte-for-byte undo tests, no silent destructive defaults |
| Git version differences | Output formats and flags change between versions | Porcelain formats only, a minimum version, tests run against the oldest and newest in CI |
| Overdrive moves on | It is at 0.25.0 and ships often. Our fork will drift | Fork once, do not plan to merge later. Keep its conventions so individual fixes can be ported by hand |
| Wails v3 | Fairly new. Overdrive depends on v3.1.0 | Stay on the version Overdrive uses |
| The icon collection | No license file, no origin information in the files, and a search for the file names found nothing. Bundling it in a published app may not be allowed | Blocker in 17.4. The line set is the default until it is settled |
| The name | Slophaus came back clear from one web search, but there has been no trademark, domain or GitHub name check. "Slop" in the name is a joke, and some people will read it as a description of the app | The checks in 17.4, before M1. The README says in its first lines what the app is |
| Publishing | Other people's repositories, machines and expectations. Support takes time away from building | 17.4. A small first audience before any wide announcement |

### Open questions

1. **Personal tool or something to publish?** Answered 2026-12-20: publish. Section 17.4 has what that adds, and M5 grew by about a week.
2. **Mercurial: really out?** Answered 2026-12-20: yes, dropped.
3. **macOS only for now?** The plan says yes, with Windows and Linux in 1.1.
4. **System Git only?** Sourcetree can use an embedded Git. I left that out. It matters only if this goes to people without Git installed. Publishing makes this more likely to come up.
5. **Which hosting services do you use?** I listed five. If it is only GitHub (and Bitbucket at work, for example), the others can wait.
6. **Where do the icons in `~/Resources/Icons` come from, and what is their license?** This now blocks publishing the glossy sets (17.4): the folder has no license file and I could not identify the set by searching for its file names. Also: should the missing ones (merge, rebase, cherry-pick, reset) be drawn in the same style, or is it fine to keep those off the default toolbar?
7. **Glossy icons as the default, or line icons?** The mockups use glossy on the toolbar and line everywhere else. Say if you would rather have one style throughout.
8. **How much of the "beyond Sourcetree" list belongs in v1?** Partly answered 2026-12-20: the three-way editor moves to 1.1. Worktrees, the palette, command preview, the activity log and the safety stash stay in v1, and reflog, undo, bisect and LFS locking stay in 1.1, unless you say otherwise.
9. **Shortcuts:** follow Sourcetree's defaults where they exist (my assumption), or Overdrive's?
10. **Where should the code live?** I assumed `~/Work/slophaus`, a fork of the Overdrive repository with its history, under your GitHub account.
11. **Do you use git flow, submodules, subtrees or LFS day to day?** Answered 2026-12-20: git flow is the most important, so it moved from M4 to M3. I read that as submodules, subtrees and LFS mattering less, so they are last in M4 and the first to slip to 1.1. Say if that reading is wrong.
12. **Accent color and name.** The name was answered on 2026-12-20: Slophaus. It still needs the trademark, domain and GitHub name checks of 17.4. Orange is still a placeholder that comes from the icon set.
13. **Open source or not, free or paid, and which license?** I assumed open source, free and MIT, the same as Overdrive. Overdrive's MIT license also allows a closed or paid app, as long as its notice is kept. A closed repository would need a different update feed than GitHub releases of a public repository.
14. **Do you have an Apple Developer Program membership to sign with?** Notarized builds need one. Without it, people get a Gatekeeper warning on first launch.

---

## 19. Sources

Overdrive, reviewed locally at commit `e33df1e` (release 0.25.0):

- [Repository](https://github.com/on-overdrive/overdrive), [conventions](https://github.com/on-overdrive/overdrive/blob/main/docs/conventions.md), [configuration](https://github.com/on-overdrive/overdrive/blob/main/docs/configuration.md), [plugins](https://github.com/on-overdrive/overdrive/blob/main/docs/plugins.md)
- [Wails v3](https://v3.wails.io/)

Sourcetree:

- [Product page](https://www.sourcetreeapp.com/), [download archive](https://www.sourcetreeapp.com/download-archives)
- Release notes: [Mac 4.2.21](https://product-downloads.atlassian.com/software/sourcetree/ReleaseNotes/Sourcetree_4.2.21.html) (cumulative), [Windows 3.4.33](https://product-downloads.atlassian.com/software/sourcetree/windows/ga/ReleaseNotes_3.4.33.html), [Windows 3.0.17](https://product-downloads.atlassian.com/software/sourcetree/windows/ga/ReleaseNotes_3.0.17.html), [3.1.2](https://product-downloads.atlassian.com/software/sourcetree/windows/ga/ReleaseNotes_3.1.2.html), [3.2.6](https://product-downloads.atlassian.com/software/sourcetree/windows/ga/ReleaseNotes_3.2.6.html)
- Knowledge base: [repository browser](https://support.atlassian.com/sourcetree/kb/bookmarks-column-repository-browser-overview/), [tabs](https://support.atlassian.com/sourcetree/kb/viewing-and-maneuvering-around-repository-tabs-windows/), [clone](https://support.atlassian.com/sourcetree/kb/clone-a-repository-into-sourcetree/), [remote repositories](https://support.atlassian.com/sourcetree/kb/viewing-remote-hosted-repositories/), [file status](https://support.atlassian.com/sourcetree/kb/viewing-file-status-of-a-repository/), [history](https://support.atlassian.com/sourcetree/kb/viewing-log-history-of-a-repository/), [branches](https://support.atlassian.com/sourcetree/kb/branch-management/), [stash](https://support.atlassian.com/sourcetree/kb/stash-a-file-with-sourcetree/), [tags](https://support.atlassian.com/sourcetree/kb/adding-moving-and-removing-tags-in-sourcetree/), [reset](https://support.atlassian.com/sourcetree/kb/reset-branch-to-a-commit/), [submodules and subtrees](https://support.atlassian.com/sourcetree/kb/adding-a-submodule-subtree-with-sourcetree/), [custom actions](https://support.atlassian.com/sourcetree/kb/using-git-in-custom-actions/), [GPG](https://support.atlassian.com/sourcetree/kb/setup-gpg-to-sign-commits-within-sourcetree/), [embedded or system Git](https://support.atlassian.com/sourcetree/kb/using-embedded-git-or-system-git-in-sourcetree/), [terminal](https://support.atlassian.com/sourcetree/kb/using-terminal-in-sourcetree/), [refresh](https://support.atlassian.com/sourcetree/kb/refreshing-repository-according-to-file-changes-and-remote-changes-on-sourcetree/)
- [Interactive rebase in Sourcetree](https://www.atlassian.com/blog/sourcetree/interactive-rebase-sourcetree), [install guide](https://confluence.atlassian.com/get-started-with-sourcetree/install-sourcetree-847359094.html)
- Requests and bugs cited in the text: [SRCTREE-1125](https://jira.atlassian.com/browse/SRCTREE-1125) (bisect), [SRCTREE-1364](https://jira.atlassian.com/browse/SRCTREE-1364) (reflog), [SRCTREE-3204](https://jira.atlassian.com/browse/SRCTREE-3204) and [SRCTREEWIN-8594](https://jira.atlassian.com/browse/SRCTREEWIN-8594) (worktrees), [SRCTREE-4663](https://jira.atlassian.com/browse/SRCTREE-4663) and [SRCTREEWIN-6963](https://jira.atlassian.com/browse/SRCTREEWIN-6963) (LFS locking), [SRCTREE-3452](https://jira.atlassian.com/browse/SRCTREE-3452) (sign-in), [SRCTREE-6538](https://jira.atlassian.com/browse/SRCTREE-6538) (slow staging), [SRCTREEWIN-3045](https://jira.atlassian.com/browse/SRCTREEWIN-3045) (safe force push)
- Community threads: [worktrees](https://community.atlassian.com/forums/discussion/3233538/worktree-branch-in-the-sourcetree), [hang on macOS 26.1](https://community.atlassian.com/forums/discussion/3150086/sourcetree-4-2-14-297-under-macos-26-1-tahoe-hangs), [Windows and Mac differences](https://community.atlassian.com/forums/discussion/3260525/why-is-the-windows-version-of-sourcetree-which-is-my-favorite-git-ui-on-mac-so-much-worse)
- Reddit: [r/git on Sourcetree](https://www.reddit.com/r/git/comments/1iuntqb/how_is_sourcetree_the_most_known_git_client_while/), [r/webdev alternatives](https://www.reddit.com/r/webdev/comments/84ho63/does_anyone_have_any_good_alternatives_for/)

Other clients:

- [Fork](https://git-fork.com/) and its [release notes](https://git-fork.com/releasenotes), [Tower features](https://www.git-tower.com/features/all-features) and [pricing](https://www.git-tower.com/pricing), [GitKraken pricing](https://www.gitkraken.com/pricing), [undo](https://help.gitkraken.com/gitkraken-client/undo-and-redo) and [palette](https://help.gitkraken.com/start-here/command-palette), [Sublime Merge](https://www.sublimemerge.com/) and its [store](https://www.sublimehq.com/store/merge), [GitHub Desktop](https://github.com/desktop/desktop), [GitUp](https://github.com/git-up/GitUp)

Name checks, one search each on 2026-12-20:

- Slophaus, the current name: the search found only unrelated projects ([sloplabs](https://github.com/sloplabs), [Slopsmith](https://github.com/slopsmith), [Slop Crew](https://redirect.github.com/SlopCrew))
- Gitter, the second name: [gitter.im](https://gitter.im/), [Gitter is joining Element](https://element.io/blog/gitter-is-joining-element/), [GitLab's announcement](https://about.gitlab.com/blog/gitter-moves-to-element/), [Gitter has fully migrated to Matrix](https://blog.gitter.im/2023/02/13/gitter-has-fully-migrated-to-matrix/), [Welcoming Gitter to Matrix](https://matrix.org/blog/2020/09/30/welcoming-gitter-to-matrix/)
- Gitly, the first draft's name: [StackShare](https://stackshare.io/gitly) and its [alternatives page](https://stackshare.io/gitly/alternatives), [Gitlly](https://awesome.ecosyste.ms/projects/github.com%2Fprajapati-parth%2Fgitlly), [another listing](https://sugggest.com/software/gitly)

Not verified, and marked so where used: Sourcetree's merge dialog options (squash, log), "rebase instead of merge" on pull, branch rename, the reset mode labels, the Windows equivalents of sign-off, GPG signing, push after commit and recent messages, whether current Sourcetree versions still require registration, the Sourcetree keyboard shortcuts in section 13, competitor prices beyond the pages listed, every performance target, the minimum Git version, the behavior of `SSH_ASKPASS` and GPG pinentry from an app, whether CodeMirror's merge extension can show three panes (now a 1.1 question), the licenses of the bundled libraries, the list of Git settings to neutralize for untrusted repositories, the license of the icon collection, whether the name Slophaus is free to use (one web search found nothing, and there was no trademark, domain or GitHub name check), and all milestone sizes.
