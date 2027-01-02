# Slophaus

![History view](docs/screenshots/history.png)

## Overview

Slophaus is a desktop Git client for macOS, with a Windows build. It covers what Sourcetree does for Git (history, staging, commits, branches, merges, rebases, stashes, git flow) in one window that opens each repository as a tab.

Three things set it apart:

- **It shows its work.** Every dialog shows the exact `git` commands it will run before you click, and every command that ran is kept in an activity log with its output.
- **It is hard to lose work with it.** Discards, hard resets and branch deletes keep a safety copy first, with an Undo button afterwards.
- **It uses the Git you already have.** It runs the installed `git` program, so hooks, credential helpers, SSH config, signing and LFS behave exactly as they do in a terminal. Anything you do in a terminal (or an editor, or a coding agent) shows up in the window within a couple of seconds.

It is built with Go and [Wails v3](https://v3.wails.io/) on the backend and Angular on the frontend, using the structure of [Overdrive](https://github.com/on-overdrive/overdrive). There is no account and no telemetry, and no network traffic other than `git` talking to your remotes, unless you configure a model to [write commit messages](#generated-commit-messages).

The name is a joke about AI-written code. The app itself is a straight Git client.

## Core functionality

### History

The History view draws the commit graph for all branches or just the current one, with branch, remote and tag labels on each commit. It loads the graph shape first and the commit details only for the rows on screen, so long histories stay quick to scroll.

Selecting a commit shows its message, author, dates, signature, parents and changed files, with a unified or side-by-side diff. Selecting two commits shows the diff between them, and a merge commit can be compared against each of its parents. The right-click menu has checkout, branch, tag, merge, rebase, interactive rebase, reset, cherry-pick, revert, patch, archive and copy hash.

Light and dark themes are both built in:

![History view, light theme](docs/screenshots/history-light.png)

### File status, staging and committing

![File status with a line selected for staging](docs/screenshots/file-status.png)

Staged and unstaged files are listed separately, with line counts. You can stage, unstage or discard a whole file, a hunk, or single lines: click a line number to select it, then "Stage lines". This works for new, untracked files too.

The commit box has a subject length counter, recent messages, the commit template, and options to amend, sign off, skip hooks, or push right after committing. The button says what it will do ("Commit 2 files and push"). Committing straight to a protected branch such as `main` asks first.

Whether "Push" starts checked is a setting: Settings, Commit, "Check Push in the commit box by default". A repository can override it under Repository settings, Branches (checked, not checked, or follow the global setting).

#### Generated commit messages

Slophaus can draft the commit message with a [Delphi](../delphi) persona or another model. In Settings, AI model, choose the provider (Delphi persona, or any OpenAI-compatible server), the persona or model, the server address if it is not the usual one, and an API key if the server needs one (kept in the macOS Keychain). **Test** checks the setup.

A Delphi persona that uses tools is given the repository folder, as in Dossier, and reads it with the access Delphi gives it. It can then read files that are not staged, `.env` files included, and with edit access it can change files. This works only when Delphi is on this computer. A persona on another computer (such as `http://studio.local:8100/p/sauron/v1`) cannot read this computer's folders, so it is sent the diff alone, like a model without tools. A persona without tools sees only what is listed below.

Requests to Delphi carry `X-Delphi-Direct: true`, so Delphi skips its prompt actions and passes them straight to the persona.

The **Generate** button above the commit options then writes a message for the staged changes (with Amend checked, for the last commit and what is staged). It asks before replacing text you wrote. Until a model is configured, the button is disabled.

"Generate a commit message automatically" (Settings, Commit; off by default) does the same whenever the staged changes change, as long as the box is empty or still holds a generated message.

What is sent: the diff (long ones are cut), the file names and the last ten commit subjects. Files that hold secrets by nature (`.env`, keys and so on) are sent by name only, and values the secret check recognizes are replaced with `[redacted]`. This covers what Slophaus sends, not what a persona with tools reads itself. The check does not catch everything, so think about which server you point this at.

#### Secret check

While you stage, Slophaus scans the staged changes for things that look like secrets, and shows a warning under the commit message listing each one with its file and line. Committing with a warning showing asks first ("Commit anyway").

It looks at added lines only, so removing an old secret does not trigger it. The values are masked in the warning. It recognizes:

- Private keys (`-----BEGIN ... PRIVATE KEY-----`).
- AWS access and secret keys.
- GitHub, GitLab, Slack, Stripe, Google, OpenAI, Anthropic and npm tokens.
- JSON web tokens and Slack webhooks.
- Passwords in addresses (`postgres://user:password@host`).
- Assignments such as `password = "..."`, `api_key: ...` or `client_secret = ...`, when the value looks random. Placeholders like `changeme`, `${API_KEY}` or `os.Getenv(...)` are left alone.
- Files that hold secrets by nature: `.env` files (but not `.env.example`), SSH private keys (`id_rsa`, `id_ed25519`), `.pem`, `.key`, `.p12` and `.pfx` files, keystores, `credentials.json`, `.netrc` and `.git-credentials`.

To commit a value on purpose (a test key, an example), add `slophaus:allow-secret` in a comment on that line. `gitleaks:allow` and `pragma: allowlist secret` work too. The check can be turned off in Settings, Commit. It is a safety net, not a full secret scanner: it catches common formats, not every possible secret.

### Branches, tags and remotes

The sidebar lists branches (grouped into folders by `/`), tags, remotes and their branches, stashes and worktrees, with ahead/behind counts and a filter. Double-click checks out a branch. If local changes are in the way, it offers to stash and reapply them or discard them.

Branches can be created, renamed (also on the remote), deleted (it lists the commits that would be lost first), and set to track a remote branch. Tags can be lightweight, annotated or signed, and pushed. Remotes can be added, edited, tested, and switched between HTTPS and SSH.

### Fetch, pull and push

![Push dialog with the command preview](docs/screenshots/push.png)

Pull lets you choose merge, rebase or fast-forward only, defaulting to what your Git config says. Push shows every local branch against its remote before anything runs, and warns about a push that would be rejected instead of failing after the click. Force push is only ever "with lease", can be turned off, and is refused on protected branches.

Network commands show progress, can be cancelled, and stop on their own if the remote goes quiet. When Git needs a password, token or SSH passphrase, Slophaus asks in a dialog and lets Git's own credential helper (the macOS Keychain, or Git Credential Manager on Windows) store it. A background fetch keeps open repositories current every 10 minutes.

### Merge, rebase and conflicts

![Resolving a merge conflict](docs/screenshots/conflicts.png)

Merge, rebase, cherry-pick and revert each have a dialog that previews the result, such as "4 commits are rewritten, 3 of them are already on a remote". While one is unfinished, a banner shows what is going on with Continue, Skip and Abort. This also works for a merge or rebase you started in a terminal.

For each conflicted file you can take your side or theirs, pick per conflict block (ours, theirs, both), edit the file directly, or open your external merge tool. Continue unlocks once nothing is left unresolved.

### Interactive rebase

![Interactive rebase dialog](docs/screenshots/interactive-rebase.png)

Reorder commits by dragging, and set each one to pick, reword, edit, squash, fixup or drop. The dialog has undo and redo, autosquash for `fixup!` and `squash!` commits, and a warning when a force push will be needed. The commit menu also has "Fixup into this commit" and "Squash into this commit" for staged changes.

### Git flow

Built in, with no extra program to install. Slophaus reads and writes the same `gitflow.*` settings as the git-flow extension, so a repository set up in another client keeps working. It can initialize a repository and start and finish features, releases and hotfixes, including tags, merge options and cleanup. The toolbar button suggests the likely next step, such as "Finish feature invoice-export". If a finish stops on a conflict, it picks up where it left off once the conflict is resolved.

### Stashes, worktrees and safety

Stash everything, only staged changes, or chosen files, with or without untracked files. A stash shows its files in staged, unstaged and untracked groups, says whether it will apply cleanly, and can be applied, popped, renamed, turned into a branch, or applied one file at a time.

Worktrees can be listed, added, locked and removed. Before removing one, Slophaus shows what would be lost.

Before anything destructive (discard, hard reset, branch or tag delete, stash drop), Slophaus keeps a safety copy for 14 days. A toast after the action offers Undo.

### Search, blame and file history

![Blame with file history](docs/screenshots/blame.png)

Search commits by message, author, file name, file content or hash, with branch, date and path filters. Blame colors each block by age, can ignore whitespace and moved lines, and honors `.git-blame-ignore-revs`. The file history on the right follows renames, and clicking a commit moves the whole view to that version.

### Command palette, shortcuts and customization

![Command palette](docs/screenshots/palette.png)

`Cmd+K` searches branches, tags, commits, changed files, repositories and commands in one field. Every action is a command with a shortcut you can rebind in Settings.

The toolbar items, their order and their style (icon and label, icon only, label only, hidden) can be changed. So can the sidebar sections, the History layout, density and code font size. Themes are JSON files of design tokens, and several come bundled. Custom actions run your own scripts on the selected repository, commit, branch, tag or file, with variables like `$SHA` and `$FILE` and prompts for input.

### Repository list

Repositories are kept in a list with groups, pins and per-repository status (branch, ahead/behind, changes, an operation in progress). You can add a folder, drop one on the window, scan a folder for repositories, clone with depth, branch and submodule options, or create a new repository with a `.gitignore` template.

## Not built yet

Planned but not in this version: submodule, subtree and LFS management screens, hosting accounts (GitHub, GitLab and others), a terminal panel inside the window, plugins, automatic updates, and signed or notarized releases. See `plan.md` for the full plan.

## Building from source

The macOS app is built on a Mac. The Windows app can be built either on a Mac (cross-compiled) or on Windows itself; see [Building for Windows](#building-for-windows).

### Requirements

| Tool | Version | What it is for |
|---|---|---|
| macOS | 13 (Ventura) or later | Building and running the macOS app |
| Xcode Command Line Tools | current | The C compiler Wails needs (cgo) and `codesign`. Install with `xcode-select --install` |
| [Go](https://go.dev/dl/) | 1.26 or later | Builds the backend |
| [Node.js](https://nodejs.org/) | 22.22+, 24.15+ or 26+ | Builds the Angular frontend |
| npm | comes with Node | Installs the frontend packages |
| [Wails v3 CLI](https://v3.wails.io/) | v3.1.0 | Generates TypeScript bindings and runs the dev server and tasks |
| Git | 2.38 or later | Needed at runtime, since Slophaus runs your installed `git`. Older versions mostly work, but some features need 2.38 |
| Git LFS | optional | Only for repositories that use LFS |

With Homebrew, everything except the Command Line Tools can be installed like this:

```bash
brew install go node git
```

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

Make sure `~/go/bin` is on your `PATH` so the `wails3` command is found.

Go modules (Wails, the pure Go SQLite driver and others) and npm packages (Angular, CodeMirror and others) are downloaded automatically on the first build.

### Build and install

The `build.sh` script builds the frontend and the backend, makes `Slophaus.app`, signs it for local use, and moves it into `/Applications`, replacing any older copy:

```bash
./build.sh
```

If Slophaus is open while you build, quit and reopen it to use the new version.

### Building for Windows

The Windows app is a single `slophaus.exe` with the icon, manifest and version information built in. It runs on Windows 10 (version 1803 or later) and Windows 11, x64 or ARM64. It uses Microsoft Edge WebView2, which Windows 11 and up-to-date Windows 10 already have; the installer adds it when it is missing. It also needs [Git for Windows](https://git-scm.com/download/win) on the machine it runs on.

Go cross-compiles the Windows build directly: Wails talks to WebView2 without C code, so no C compiler, Docker or Windows SDK is needed on either side.

#### From a Mac (or Linux)

Use the same Go, Node.js, npm and Wails CLI as above (the Xcode Command Line Tools are not needed for this build):

```bash
./build-windows.sh
```

That writes `bin/windows/slophaus.exe` for x64. Copy it to a Windows PC and run it. Other options:

```bash
./build-windows.sh arm64
```

```bash
./build-windows.sh --installer
```

`arm64` builds for Windows on ARM. `--installer` also makes `bin/slophaus-amd64-installer.exe`, a setup program with Start menu and desktop shortcuts, an uninstaller, and the WebView2 bootstrapper. It needs NSIS:

```bash
brew install makensis
```

#### On Windows

| Tool | Version | Install with |
|---|---|---|
| Windows | 10 (1803+) or 11 | |
| [Go](https://go.dev/dl/) | 1.26 or later | `winget install GoLang.Go` |
| [Node.js](https://nodejs.org/) | 22.22+, 24.15+ or 26+ | `winget install OpenJS.NodeJS.LTS` |
| [Wails v3 CLI](https://v3.wails.io/) | v3.1.0 | `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0` |
| [Git for Windows](https://git-scm.com/download/win) | 2.38 or later | `winget install Git.Git` |
| [NSIS](https://nsis.sourceforge.io/) | 3.x, optional | `winget install NSIS.NSIS` (only for `-Installer`) |

Open a new PowerShell window after installing, so the new tools are on the `PATH`, and make sure `%USERPROFILE%\go\bin` is on it for `wails3`. Then, from the project folder:

```powershell
.\build.ps1
```

That builds `bin\windows\slophaus.exe`, copies it to `%LOCALAPPDATA%\Programs\Slophaus`, replacing any older copy, and adds Slophaus to the Start menu. Options:

```powershell
.\build.ps1 -NoInstall
```

```powershell
.\build.ps1 -Installer
```

```powershell
.\build.ps1 -Arch arm64
```

`-NoInstall` only builds the `.exe`. `-Installer` also makes the NSIS setup program. `-Arch arm64` builds for Windows on ARM (the default is the PC's own architecture). If PowerShell refuses to run scripts, start it with `powershell -ExecutionPolicy Bypass -File .\build.ps1`.

#### Differences on Windows

- Slophaus keeps its data in `%APPDATA%\slophaus`.
- "Show in Explorer" replaces "Show in Finder", and discarded untracked files go to the Recycle Bin.
- "Terminal" opens Windows Terminal, or PowerShell when Windows Terminal is not installed. A different program can be set in Settings, External tools.
- Custom actions run in PowerShell unless another interpreter (such as `cmd` or Git Bash's `bash.exe`) is set on the action.
- The window keeps the standard Windows title bar.

The Windows build compiles and passes `go vet` for Windows, but has not been run on a Windows PC yet. Credential prompts and the interactive rebase editor go through the same code as on macOS and should work, but they are untested on Windows.

### Develop

```bash
cd frontend && npm ci && cd ..
```

```bash
wails3 task dev
```

That runs the app with hot reload for the frontend. Other tasks:

```bash
wails3 task test
```

```bash
wails3 task bindings
```

`test` runs the Go and frontend tests (most Go tests run real `git` against throwaway repositories). `bindings` regenerates the TypeScript bindings and is needed after changing an exported method of a Go service.

To try a build without touching your real data, point it at another data folder:

```bash
SLOPHAUS_DATA_DIRECTORY=/tmp/slophaus-test ./bin/slophaus ~/Code/some-repository
```

### Project layout

| Folder | Contents |
|---|---|
| `main.go` | Entry point. The same binary also acts as Git's password prompt and as the editor for interactive rebases |
| `src/app` | Wiring only: creates the window and connects the features |
| `src/features/<name>` | One folder per feature (history, working copy, synchronization, integration, git flow, and so on). Features never import each other |
| `src/domain` | Types shared by several features |
| `src/shared` | Helpers without business rules, including `gitcommand`, the only place that starts `git` |
| `frontend/src/app` | The Angular app: `core` (stores and services), `shared` (presentational components), `features` (views and dialogs) |
| `build/` | Icons and packaging files: the macOS app bundle, and the Windows manifest, version information and NSIS installer |
| `build.sh`, `build-windows.sh`, `build.ps1` | Build scripts: macOS app, Windows app from a Mac, Windows app on Windows |

## License

MIT. Slophaus includes code from Overdrive, also MIT licensed. Both notices are in `LICENSE`.
