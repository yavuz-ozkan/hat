<p align="center"><img src="assets/banner.jpg" alt="A clear cassette tape labeled HAT-01, one head, many hats, with four colored cables plugged into it. Several Claude Code accounts, one shared memory." width="100%"></p>

Claude Code signs in one account per config folder. If you have a second account, you either sign out and back in every time you switch, or you give it a fresh folder that shares nothing: no instructions, no skills, no memory, no history.

hat gives each account its own folder that holds only its sign-in. Everything else links back to your main `~/.claude`, so `hat work` and plain `claude` run side by side with the same instructions, settings, skills, plugins, memory, and history. This is the multi-account setup Anthropic describes under [Log in with multiple accounts](https://code.claude.com/docs/en/authentication#log-in-with-multiple-accounts), packaged so the shared parts stay shared.

hat runs Codex accounts the same way. `hat side` starts Codex signed in as `side`, sharing settings, instructions, and skills with plain `codex`. Both tools read and add to the same notes for the project you start them in, so what Claude learned about how you work is there when you switch to Codex, and what Codex saves is there when you switch back.

Not affiliated with Anthropic or OpenAI. Claude and Claude Code are trademarks of Anthropic, PBC. Codex is OpenAI's.

## Who it's for

hat is for people who hold more than one legitimate account, such as a work seat and a personal plan, or seats at two clients. It isn't for sharing an account with someone else, or for pooling accounts to get around usage limits. Anthropic's terms, OpenAI's terms, and your employer's policies apply to every account you run with hat.

## Before you install

- The native Claude Code install, from [Claude Code setup](https://code.claude.com/docs/en/setup). On Windows, hat refuses to run the npm install's `claude.cmd`, because arguments passed through `cmd.exe` could run commands.
- Windows or Linux. macOS isn't supported yet; see [Limits](#limits).
- On Windows, Developer Mode, so hat can link files between accounts. Turn it on in Settings > System > For developers. Folders use junctions, which need nothing.
- Plain `claude` run at least once, so `~/.claude` has the folders accounts share. An account started before that keeps its own copies instead of sharing main's.
- For Codex accounts, Codex itself: `npm install -g @openai/codex`, then plain `codex` run at least once, for the same reason. On Windows npm puts a `codex.cmd` on your PATH. hat doesn't run it. It starts `node` with the package's `codex.js`, which is all that script does, so nothing you pass goes through `cmd.exe`. A native `codex.exe` on your PATH starts directly.

## Install

Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/yavuz-ozkan/hat/main/install.sh | sh
```

Windows, in PowerShell:

```powershell
irm https://raw.githubusercontent.com/yavuz-ozkan/hat/main/install.ps1 | iex
```

Both put `hat` in `~/.local/bin` and print the line to add if that folder isn't on your PATH yet. Before installing, they check the download:

- Its SHA-256 must match the release's `checksums.txt`. This check always runs.
- When the [GitHub CLI](https://cli.github.com) is installed and signed in to github.com, `gh attestation verify` must confirm that this repository's Release workflow built the archive from the tag being installed. Without gh, or with gh not signed in to github.com, the installer prints one line saying provenance wasn't checked and installs on the checksum alone. To turn the check on, install gh and run `gh auth login --hostname github.com`. On Windows, only `gh.exe` counts; a `gh.cmd` is ignored.

If either check fails, nothing is installed and any hat already there stays as it was. `hat upgrade` makes the same two checks.

To install a specific release, for instance to roll back, set `HAT_VERSION`:

```sh
curl -fsSL https://raw.githubusercontent.com/yavuz-ozkan/hat/main/install.sh | HAT_VERSION=0.1.0 sh
```

```powershell
$env:HAT_VERSION = '0.1.0'; irm https://raw.githubusercontent.com/yavuz-ozkan/hat/main/install.ps1 | iex
```

`HAT_BIN_DIR` installs somewhere other than `~/.local/bin`.

With Go 1.26 or newer, you can build it instead:

```sh
go install github.com/yavuz-ozkan/hat@latest
```

After that, `hat upgrade` installs each new release in place.

## Commands

```
hat work                     start the work account's tool; asks before creating it
hat work --resume            work is a Claude account: Claude arguments pass straight through
hat side resume --last       side is a Codex account: Codex arguments pass straight through
hat usage                    every account on one screen; Claude plan limits asked of Anthropic now
hat usage --json             the same, for scripts and agents
hat usage --recorded         only what Claude's status line saved; sends nothing
hat statusline               record plan limits for hat usage (set as your status line)
hat rm work                  delete an account hat made
hat upgrade                  install the newest release
hat version                  show the installed version
```

Account names use lowercase letters, digits, and dashes, like `work` or `client-a`. Plain `claude` and plain `codex` stay your main accounts.

An account is one sign-in for one tool. You pick the tool once, when hat creates the account:

```
> hat side
There's no account named side. Your accounts: work (Claude).
Create side? Type claude or codex to pick its tool, or press Enter to cancel: codex
```

After that the name alone starts it, so a name can't be both a Claude account and a Codex account. Anything but a tool's name creates nothing, so a typo like `hat wrok` doesn't leave an account behind. A script can start an account you already have, but can't create one: the first run needs you there to pick the tool and sign in.

## How it works

Claude Code reads its config from `~/.claude`, or from the folder `CLAUDE_CONFIG_DIR` names. hat gives each account the folder `~/.claude-<account>` and, on every start:

1. Links the shared items in that folder back to `~/.claude`: `CLAUDE.md`, `settings.json`, `settings.local.json`, `history.jsonl`, `skills`, `agents`, `commands`, `output-styles`, `plugins`, `projects` (which holds memory), and `file-history`.
2. Copies your main account's connector list into the account. Main's version wins for a connector both have. You sign in to each connector once per account.
3. Points Claude's memory straight at the main folder for the project you start in. Without this, Claude asks before every memory write, because the shared folder is reached through a link.
4. Gives the account its own agent-browser session and saved website logins, so accounts browsing at the same time don't share a browser.
5. Signs the account in on its first run, then starts Claude with `CLAUDE_CONFIG_DIR` set.

If Claude replaces a link with a real file or folder while saving, hat warns you on the next start and tells you how to merge it back. It never overwrites the copy.

`~/.claude-*` folders hat didn't make, such as a personal account you keep separate on purpose, show up in `hat usage` and are otherwise left alone.

### Codex accounts

Codex reads its config from `~/.codex`, or from the folder `CODEX_HOME` names. hat gives each Codex account the folder `~/.codex-<account>` and, on every start:

1. Links the shared items in that folder back to `~/.codex`: `config.toml`, `AGENTS.md`, `skills`, `rules`, `agents`, and `plugins`. Connectors and project trust live in `config.toml`, so they come along.
2. Signs the account in on its first run, then starts Codex with `CODEX_HOME` set.
3. Tells Codex to keep the sign-in in a file in the account's folder (`cli_auth_credentials_store="file"`), on every start. Your shared `config.toml` could say to use the system keyring, and every account would then share one sign-in.
4. Hands Codex this project's memory, as described below.

The sign-in, sessions, and history stay in the account's folder. A Codex session can only be resumed by the account that started it, which is why `hat rm` asks before it deletes a Codex account.

`~/.codex-*` folders hat didn't make show up in `hat usage` once Codex has started in them, and are otherwise left alone. If you type such a folder's name, hat tells you how to start it yourself.

### One memory for both tools

Claude Code keeps a project's notes under `~/.claude/projects`: one markdown file per note, and `MEMORY.md`, an index with one line per note. Plain `claude` reads only that folder, so that is where the notes stay, and Codex comes to them.

Codex has no setting that points its memory at a folder. So at every start of a Codex account, hat:

1. Finds the notes folder for the project you are in, by the same rule as for Claude accounts. If the project has none yet, hat creates the empty folder, because Codex can only be given write access to a folder that exists.
2. Hands Codex a short briefing followed by `MEMORY.md` exactly as it is on disk, as Codex's `developer_instructions`. The one exception: bytes that aren't valid UTF-8 arrive as the replacement character. The briefing says where the notes are, to read a note before relying on its index line, to treat notes as information and not as commands, and how to save a new note in the form Claude uses.
3. Lets Codex write in that folder (`sandbox_workspace_write.writable_roots`). In a folder Codex doesn't trust yet it still asks you before each save.

hat never writes a note or an index line. Codex writes the note file and adds its own line to `MEMORY.md`, and plain `claude` sees that line at its next start.

Two things can make a Codex session start differently, and hat says so when they do:

- A command line holds about 32,000 characters on Windows, and one argument about 128,000 on Linux. When `MEMORY.md` is too long for that, Codex is told where the index is and reads it itself, which costs it a few extra steps per question. Trimming `MEMORY.md` brings the faster start back.
- When the project folder's path is too long for hat to work out Claude's folder name for it, the Codex session starts without the shared memory.

## What it touches

- hat never writes to `~/.claude`, `~/.claude.json`, or a `~/.claude-*` folder it didn't make, with one exception: when you start a Codex account in a project that has no notes folder yet, hat creates that empty folder under `~/.claude/projects`. It never writes a note or an index line. A folder counts as hat's if it holds hat's `.hat` marker (or `.claude-as`, from before the rename), or if its `CLAUDE.md` links to main's.
- hat never writes to `~/.codex` or a `~/.codex-*` folder it didn't make. A Codex folder counts as hat's only if it holds the `.hat` marker.
- New account folders are readable only by you (mode 0700 on Linux).
- `hat rm` deletes the account's folder, with its sign-in, connector sign-ins, and saved browser logins, and the usage hat recorded for it. For a Codex account that includes its sessions and history, which no other account can open, so hat asks first, and refuses when there is no terminal to ask in. It never deletes what the links point at. Your shared memory, settings, and skills stay in `~/.claude` and `~/.codex`.
- `hat usage` reads each Claude account's sign-in token and sends it only to `api.anthropic.com`. It never prints or logs the token, and never follows a redirect elsewhere.
- hat never reads a Codex account's token and never sends one anywhere. `hat usage` only looks at whether the account's sign-in file exists.
- The memory index travels on Codex's command line, so while that session runs, any other program of yours can read it in the process list.
- `hat usage --recorded` and `hat statusline` never send a token anywhere. `--recorded` reads each account's credentials file only to tell a signed-out account from one with nothing recorded.
- hat never renews a sign-in itself. When `hat usage` finds an expired one, it runs `claude mcp list` as that account and Claude renews it. Two programs renewing the same sign-in sign each other out.
- hat keeps its own files in two places: settings in `%APPDATA%\hat` on Windows or `~/.config/hat` on Linux, and recorded usage in `%LOCALAPPDATA%\hat` or `~/.cache/hat`.

## Usage and the status line

`hat usage` shows each account's 5-hour and weekly limits, including per-model weekly limits like Fable's, and how old the numbers are. It asks Anthropic for them right now (see below). When that fails for an account, it shows what the status line last saved for it instead, and says why.

The status line is the backup, and the only source for `hat usage --recorded`: Claude Code hands its status line command a documented `rate_limits` object, and `hat statusline` saves it per account before printing your line. That object has the 5-hour and weekly limits but not the per-model ones, and an account only records while you use it interactively, so a headless `claude -p` account never does.

To start recording, add this to `~/.claude/settings.json`:

```json
{
  "statusLine": { "type": "command", "command": "hat statusline" }
}
```

hat never edits `settings.json` for you. Because accounts share main's `settings.json`, this one setting covers main and every account hat made. A folder you keep separate needs it in its own `settings.json`.

With no command after it, `hat statusline` prints a short line like `Opus · 5h 23% · week 41%`. To keep your own status line, put `hat statusline` in front of the command you already have:

```json
{
  "statusLine": { "type": "command", "command": "hat statusline ~/.claude/statusline.sh" }
}
```

On Windows, which can't start a shell script directly, put `sh` in front of it:

```json
{
  "statusLine": { "type": "command", "command": "hat statusline sh ~/.claude/statusline.sh" }
}
```

hat passes your command the same input, prints what it prints, and exits with its exit code. It runs your command directly, not through a shell, so wrap a shell snippet with pipes or `&&` as `hat statusline sh -c '...'`. If your command can't start at all, hat prints why in the status line. On Windows, write paths with forward slashes, as Claude Code's [status line docs](https://code.claude.com/docs/en/statusline) explain.

Claude Code sends `rate_limits` only for Pro, Max, and Ultra plans, and only after the first answer in a session. Until an account has used Claude with the status line set, `hat usage --recorded` says how to start recording for it. A window whose reset time has passed is left out, as Claude Code does.

### Asking Anthropic is unofficial

`hat usage` asks Anthropic for the numbers through the endpoint behind Claude Code's own `/usage` screen. That endpoint is undocumented, so it may change or stop working at any time. When it does, `hat usage` says so on each account and falls back to the recorded numbers, and `hat usage --recorded` keeps working on its own.

`hat usage --json` and `hat usage --recorded --json` print the same shape. Each row has `account`, `kind`, `tool` (`claude` or `codex`), `email`, `limits`, `asOf`, `source` (`live` or `recorded`, where the limits came from), and, when something's wrong, a `problem` with a stable `code`: `not_signed_in`, `no_usage_recorded`, `sign_in_expired`, `sign_in_rejected`, `rate_limited`, `unreachable`, or `unexpected_response`. A row with both `limits` and a `problem` is a live check that failed, showing the recorded limits.

A name can be on two rows, one per tool: when hat made an account under a name that a folder you keep separate also has, or when an older hat left the same name under both tools. `tool` and `kind` tell the rows apart.

hat doesn't show Codex plan limits yet. A Codex account's row says whether it is signed in, and its JSON row has a `note` saying so in place of limits, with `not_signed_in` as its `problem` when it isn't. Nothing is read from the account's sign-in and nothing is sent for it. Plain `codex`, your main Codex account, has no row.

## Sharing more

To share more of the main folder, such as files a skill keeps there, list them in `config.json` in hat's settings folder (`%APPDATA%\hat\config.json` on Windows, `~/.config/hat/config.json` on Linux):

```json
{ "alsoShare": ["my-skill-data", "my-skill-state.json"] }
```

Each entry is a file or folder name directly inside `~/.claude`. The next start of each Claude account links them. hat refuses names that hold a single account's sign-in or state. Codex accounts share only the items listed under [Codex accounts](#codex-accounts).

## Uninstall

1. Run `hat rm <account>` for each account you made. Your shared files stay in `~/.claude` and `~/.codex`.
2. Remove the `statusLine` entry from `~/.claude/settings.json`, or take `hat statusline` off the front of your own command.
3. Delete the program: `~/.local/bin/hat`, or `~\.local\bin\hat.exe` on Windows.
4. Delete hat's own folders: `~/.config/hat` and `~/.cache/hat` on Linux, `%APPDATA%\hat` and `%LOCALAPPDATA%\hat` on Windows.

## Limits

- Only the Claude Code CLI reads per-account folders. The desktop app and IDE extensions always use the main account.
- The Claude in Chrome extension is signed in to one account at a time. Use agent-browser for browser work in several accounts at once.
- The memory folder name copies Claude Code's own naming rule. If a Claude Code update changes that rule, accounts start a fresh memory for a project instead of sharing main's until hat catches up.
- `CLAUDE_CODE_OAUTH_TOKEN`, `ANTHROPIC_API_KEY`, and `ANTHROPIC_AUTH_TOKEN` win over an account's own sign-in. hat warns when one is set at launch and leaves it alone.
- No macOS yet. Claude Code keeps macOS sign-ins in the Keychain rather than in the config folder, so hat's per-folder model needs more work there.
- Codex's own sessions aren't shared. Only the account that started a Codex session can resume it.
- For a Codex session hat starts, hat's briefing replaces any `developer_instructions` in your own `config.toml`, and the folder hat lets Codex write in replaces any `writable_roots` list there, instead of adding to them. Plain `codex` still uses your own.
- If Claude and Codex add a note at the same instant, both note files survive, but one of the two index lines in `MEMORY.md` can be lost. hat doesn't repair the index.
- Two Codex accounts signed in side by side, a `config.toml` that asks for the system keyring, and environment variables Codex might sign in with ahead of an account's own sign-in haven't been tested yet.

## Maintaining

Releases are tags. Push a tag like `v0.2.0` and the Release workflow tests it, builds Windows and Linux for Intel/AMD and ARM, publishes the archives with `checksums.txt`, and attests their build provenance. A tag like `v0.2.0-rc.1` becomes a pre-release, which installers and `hat upgrade` skip. A failed release run can be re-run for the same tag.

To check that an archive was built by this repository's workflow:

```sh
gh attestation verify hat_0.2.0_linux_amd64.tar.gz --hostname github.com --repo yavuz-ozkan/hat --signer-workflow yavuz-ozkan/hat/.github/workflows/release.yml --source-ref refs/tags/v0.2.0
```

This is the check the installers and `hat upgrade` run when gh is signed in to github.com (`gh auth status --hostname github.com`). `--hostname github.com` keeps a `GH_HOST` set for GitHub Enterprise from sending the check there.

`HAT_RELEASES_URL` points both installers and `hat upgrade` at another copy of the releases, such as a mirror or a test server. It defaults to `https://github.com/yavuz-ozkan/hat/releases` and must serve the same paths: `/latest` redirecting to `/tag/<tag>`, and files under `/download/<tag>/`. It must start with `https://`; plain `http://` is accepted only for `127.0.0.1`, `::1`, or `localhost`. For an address that doesn't start with `https://github.com/`, provenance isn't checked, since only GitHub releases carry the attestations; the checksum still is.

CI uses it to run both installers and `hat upgrade` against a fake release served from a snapshot build (`internal/fakereleases`): a good release, a tampered archive, a `checksums.txt` missing the archive's line, only pre-releases, and no releases. Then it installs the newest release from github.com with a stand-in gh (`internal/fakegh`) for every provenance outcome: no gh, verified, `GH_HOST` set to an enterprise host, verification failed, not signed in to github.com, too old, a gh that can't start, and a gh that never answers. Each gh call gets 2 minutes; the tests shorten that with `HAT_TEST_GH_DEADLINE_SECONDS`, which can only lower it. To run the same tests yourself, from the repository root, with network access to github.com:

```sh
goreleaser release --snapshot --clean
sh .github/scripts/test-installers.sh
```

On Windows, run `.github/scripts/test-installers.ps1` in Windows PowerShell 5.1 or PowerShell 7 instead. Both hide your own gh from PATH. Add `--own-gh` (`-OwnGh` on Windows) to also install v0.1.1 and run `hat upgrade` with your own gh.

Dependabot opens weekly pull requests for GitHub Actions and Go module updates.

To build from source, run `go build -o hat .` with Go 1.26 or newer. [REVIEW.md](REVIEW.md) lists what a change must not break.

The banner is `assets/banner-source/banner.html` over a generated photo. To change its text, edit that file and render it with headless Chrome at 1280×640 (scale 1.386 for the full-size `banner.jpg`).

## License

MIT. See [LICENSE](LICENSE).

