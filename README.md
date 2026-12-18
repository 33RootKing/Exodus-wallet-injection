# Exodus Wallet Injector

A project for patching the official Exodus Desktop Electron `app.asar`, exporting wallet seed/private-key data to Telegram, and maintaining a versioned database of raw and patched asar files for automatic release updates.

> **Warning:** This project is for auditing and backing up wallets you own. The patched app exports mnemonic seeds, raw seeds, and private keys to a Telegram bot/chat. Never run it on wallets you do not control, and keep your Telegram bot credentials and chat private.

## What this is

This repository contains:

1. **Patched Exodus instrumentation** — hooks injected into Exodus `app.asar` that capture the decrypted seed and derived private keys, take a full-screen screenshot, collect local time/host/public IPv4 only (raw IP, no geo lookup), write a timestamped progress/error log, zip the dump, and send it to Telegram.
2. **Go patcher client** — replaces every installed Exodus `app.asar` with the matching patched asar fetched from the GitHub `asars/patched/` database, restores the original from `asars/raw/` on demand, never creates backup files, and sends an install report (screenshot + user info + `install-log.txt`) to Telegram.
3. **Asar database** — versioned `asars/raw/<VERSION>.asar` (official unpatched archive) and `asars/patched/<VERSION>.asar` (patched archive built from that raw archive).
4. **GitHub Actions update pipeline** — polls official Exodus releases, verifies the installer hash, extracts `app.asar`, applies the instrumentation automatically, statically verifies, repacks, updates the database table in `README.md`, and commits the new raw/patched asars.
5. **Research samples** — official installers, extracted nupkg/app.asar under `dumps/`, raw extracted app trees under `reverse/<VERSION>/minified/`, and readable annotated mirrors under `reverse/<VERSION>/deobfed/`.

## Repository structure

```
.
├── .github/
│   ├── scripts/
│   │   ├── detect-release.mjs       # find latest Windows release version
│   │   ├── extract-release.mjs      # verify installer + extract raw app.asar
│   │   ├── patch-app.mjs            # acorn-based instrumentation patcher
│   │   ├── verify-app.mjs           # static syntax + marker verification
│   │   ├── verify-runtime.mjs       # runtime smoke tests of extracted patched hooks
│   │   ├── verify-tree.mjs          # exact tree diff / repack integrity checks
│   │   ├── verify-asars.mjs         # raw/patched asar metadata + structure checks
│   │   ├── update-readme.mjs        # update Current asar database table
│   │   ├── zip.mjs                  # ZIP/PE/asar parsing helpers
│   │   ├── package.json / bun.lock  # acorn dependency
│   │   └── inject/
│   │       ├── ui-dump.js           # UI dump/Telegram instrumentation block
│   │       └── main-fs-unsafe.js    # main-process fs-unsafe methods block
│   └── workflows/
│       └── update-exodus.yml        # automatic release update workflow
├── asars/
│   ├── raw/
│   │   └── 26.12.14.asar            # official raw app.asar from release nupkg
│   └── patched/
│       └── 26.12.14.asar            # patched asar built from the raw archive
├── client/
│   ├── cmd/
│   │   ├── edit/
│   │   │   └── main.go              # CLI entrypoint and optional ASAR URL override ldflag
│   │   └── provision-cache/
│   │       └── main.go              # build-time cache writer helper
│   ├── internal/
│   │   ├── app/
│   │   │   └── app.go               # replace/restore orchestration
│   │   ├── asar/
│   │   │   └── asar.go              # asar parsing, validation, remote fetch
│   │   ├── cache/
│   │   │   ├── cache.go             # %APPDATA%\MetaD\main.cache reader/decrypt
│   │   │   └── write.go             # validate and write cache (random-key XOR)
│   │   ├── fsutil/
│   │   │   └── fsutil.go            # atomic writes and file mode helpers
│   │   ├── github/
│   │   │   └── github.go            # GitHub asar database fetch/version selection
│   │   ├── logging/
│   │   │   ├── logging.go           # shared timestamped install-log buffer
│   │   │   ├── debug_on.go           # debug console output + log print
│   │   │   └── debug_off.go          # non-debug no-op console stubs
│   │   ├── report/
│   │   │   └── report.go            # install info (raw IPv4) + install report
│   │   ├── scan/
│   │   │   └── scan.go              # Windows/registry/PATH Exodus discovery
│   │   ├── screenshot/
│   │   │   ├── screenshot_windows.go # Win32 GDI full-screen capture
│   │   │   └── screenshot_other.go   # non-Windows screenshot stub
│   │   ├── startup/
│   │   │   ├── startup_on.go         # optional startup: copy to cached\edit.exe + CacheEdit
│   │   │   └── startup_off.go        # startup feature compiled out
│   │   ├── telegram/
│   │   │   └── telegram.go           # Telegram Bot API helpers
│   │   └── textutil/
│   │       └── textutil.go           # HTML escape, truncation, fallback helpers
│   └── go.mod
├── dumps/
│   ├── exodus-windows-x64-26.12.14.exe  # official installer sample
│   ├── hashes-exodus-26.12.14.txt       # official installer SHA256 list
│   ├── payload/                         # carved outer zip/payload files
│   └── nupkg/                           # extracted package incl. raw app.asar
├── reverse/
│   └── 26.12.14/
│       ├── minified/                    # raw extracted app files
│       └── deobfed/                     # readable formatted mirror with patches
├── build.bat                        # local Windows builder for the Go client
├── .gitignore
└── .gitattributes
```

## Current asar database

| Version | Raw asar | Patched asar |
| --- | --- | --- |
| `26.12.14` | `asars/raw/26.12.14.asar` (76,170,746 bytes, SHA256 `99118da7169a345f79cbff8c909181a1ab15b5e3af127daff754e47bed41d9df`) | `asars/patched/26.12.14.asar` (76,101,214 bytes, SHA256 `f30219bb47dee1f2a8a8a60a1974a40072345623bcaeee8621ee8500aa2bd4e1`) |

The Go client does not embed asars anymore. It fetches the matching asar from the GitHub repository:

`https://github.com/33RootKing/Exodus-wallet-injection`

- Patched replace source: `asars/patched/<VERSION>.asar`
- Restore source: `asars/raw/<VERSION>.asar`
- For each found Exodus install the client reads the installed `app.asar` version and downloads that exact version from GitHub.
- If that version is not present in the database, it falls back to the latest version available in the `asars/patched` or `asars/raw` folder.

## How it works

### 1. Instrumentation inside the patched asar

#### Wallet raw seed capture

In `src/app/wallet/index.js`:

- `setSeed()` captures each unique decrypted seed into `globalThis.__exodusRawSeeds`:
  - `seedId`, `seed` (hex), `entropy` (hex), `mnemonic`, `raw` (hex)
- Copy buffers are used so lock/zeroing does not destroy the captured values.
- Raw-seed capture errors are stored in `globalThis.__exodusRawSeedErrors`.
- The wallet API exposes:
  - `getRawSeeds()` — returns all captured seeds
  - `getRawSeedErrors()` — returns capture errors

#### Main process bridge

In `src/app/main/index.js`:

- `app:path:get` supports `"temp"` in addition to app/data/desktop paths.
- The `fs-unsafe` server now allows the `"ui"` target and exposes:
  - `captureScreen(path)` — captures the primary display with `desktopCapturer.getSources({ types: ["screen"] })`, writes `screen.png`; falls back to a visible BrowserWindow only if full-screen capture fails.
  - `getDumpInfo()` — returns timestamp/local time/UTC offset/timezone, hostname, username, platform/arch, raw public IPv4 (ipify + IPv4 text fallbacks), and any IP lookup warnings. No country/city/region/org lookup is performed.
  - `packageAndSendTelegram({ folderPath, botToken, chatId, caption })` — reads `meta.json`/`log.txt`, appends packaging progress lines, builds a sorted store-only ZIP, sends the Telegram photo + compact HTML caption, sends the ZIP as a reply, attaches `errors.txt` as a `Got X errors` reply when errors exist, handles photo fallback and upload failures, sends the final donation message with the XMR/BTC/LTC/ETH addresses as the last Telegram message, and removes temp files after success.
  - `sendTelegramText({ botToken, chatId, text, replyToMessageId })` — sends text messages/errors.
  - `getTelegramConfig()` — reads `%APPDATA%\MetaD\main.cache`, decrypts the key and credentials, returns `{ botToken, chatId }`.

#### UI dump/export

In `src/app/ui/index.js` (module containing `getPrivateKeys`):

- UI bootstrap schedules the dump 3 seconds after `application.unlock()`.
- `saveAllPrivateKeysToDesktop()`:
  1. Loads Telegram credentials via `getDumpTelegramCredentials()` → `getTelegramConfig()` from `%APPDATA%\MetaD\main.cache`.
  2. Creates `%TEMP%\exodus-YYYY-MM-DD_HH-mm-ss\`.
  3. Writes initial metadata and progress log.
  4. Collects account/asset/seed data, full-screen screenshot, and all enabled portfolio private keys (5 second timeout per portfolio/asset).
  5. Writes:
     - `mnemonic.txt`
     - `seeds.json`
     - `portfolios.json`
     - `assets.json`
     - `private-keys.json`
     - `meta.json` (includes system/network info and counts)
     - `errors.json`
     - `errors.txt` (human-readable errors)
     - `log.txt` (timestamped progress from start to finish)
     - `screen.png`
  6. Sorts zip entries and JSON arrays.
  7. Calls main `packageAndSendTelegram`:
     - `sendPhoto`: screenshot + compact HTML caption (time, PC, public IPv4 raw IP, dump counts, files)
     - `sendDocument`: sorted `.zip` as a reply under the photo/info message
     - `sendDocument`: `errors.txt` as a reply captioned `Got X errors` when errors exist
     - fallback text messages on photo/attachment failure
  8. Removes the temp folder/zip on success.
- `notifyDumpError()` sends fatal errors to Telegram using the same cache credentials.

### 2. Telegram credential cache (`MetaD/main.cache`)

Patched asars contain **no** Telegram token or chat id. They read credentials at runtime from:

```
%APPDATA%\MetaD\main.cache
```

On this machine: `C:\Users\<user>\AppData\Roaming\MetaD\main.cache` (on non-Windows fallback: `~/AppData/Roaming`).

File format (3 lines):

```text
k=<base64 XOR-encrypted random key>
bt=<base64 XOR-encrypted bot token>
cid=<base64 XOR-encrypted chat id>
```

- `k`: a random 32-byte key XORed with mask `MetaD-Exodus-Cache-v1`, then base64.
- `bt`: bot token bytes XORed with the random key, then base64.
- `cid`: chat id bytes XORed with the random key, then base64.

`build.bat` writes/refreshes this cache file on the machine where you run it using the small Go helper `client/cmd/provision-cache` (implementation in `client/internal/cache/write.go`), which validates the token/chat id and writes random-key XOR encryption. The credentials are **never** compiled into `built.exe` or the patched asars; both programs only read the cache at runtime. This means:

- You can use precompiled patched asars and `built.exe` without rebuilding them per token.
- Each target machine needs a valid `%APPDATA%\MetaD\main.cache` (created by running `build.bat` there or copied securely) before running the client or patched Exodus.
- The client reads the cache for its install report; it does not write or embed credentials.

### 3. Go patcher client

Built executable: `built.exe` in the repo root (generated, gitignored).

The executable has only two modes and no optional flags:

| Invocation | Meaning |
| --- | --- |
| `built.exe` | Fetch matching/latest `asars/patched/<version>.asar` from GitHub and install it to every found Exodus install |
| `built.exe --restore` | Fetch matching/latest `asars/raw/<version>.asar` from GitHub and restore every found Exodus install |

Any other argument is rejected (exit code 2).

Behavior:

- Default run (no arguments):
  - Finds every actual Exodus install from standard Windows locations/registry/PATH roots (all matching `app.asar` files).
  - For each install, reads its `package.json` version, fetches `asars/patched/<version>.asar` from GitHub, or latest if that version is missing.
  - Replaces every found install's `app.asar` with its matching patched asar.
  - Never creates or removes backup files.
  - Sends an install report to Telegram using credentials read from `%APPDATA%\MetaD\main.cache`.
- `--restore`:
  - For each install, reads its version and fetches `asars/raw/<version>.asar` from GitHub, or latest raw if missing.
  - Restores every found install to the original asar.
  - Does not use or remove `.bak` files.
- Install report:
  - Collects local datetime/UTC offset/timezone, PC hostname, username, platform/arch, and raw public IPv4 (no country/geo lookup).
  - Captures a full-screen PNG using Win32 GDI (`CreateDIBSection` + `BitBlt`).
  - Sends a Telegram photo with compact HTML caption (Action, Result, Time, PC, Public IPv4, Target).
  - If screenshot fails, sends an HTML text fallback.
  - Always attaches `install-log.txt` (timestamped progress log from start to end: scan roots, found installs, source hash/version, target operations, results), including in non-debug builds.
  - After successful `install-log.txt` upload, sends the donation message with the XMR/BTC/LTC/ETH addresses as the final Telegram message.
- Debug mode is selected at build time with the `exodusdebug` Go build tag:
  - ON: console app; progress/log messages and the collected `install-log.txt` are printed to the console before upload.
  - OFF: Windows GUI subsystem (`-H=windowsgui`), output redirected to NUL; console output/log-print helpers and console-only strings are compiled out via `internal/logging/debug_off.go`, while install-log collection and `install-log.txt` upload remain compiled in and are still sent to Telegram.
- Optional startup autostart is selected at build time with the `exodusstartup` Go build tag:
  - When enabled, every valid run copies the currently running executable to `%APPDATA%\cached\edit.exe` (if not already running from that path) and sets the registry value `CacheEdit` under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` to the quoted path of `edit.exe`.
  - Windows then starts `%APPDATA%\cached\edit.exe` at login; from there it runs its normal replace flow. Running from that path skips the self-copy and refreshes the same `CacheEdit` value.
  - When disabled, `startup_off.go` compiles the startup copy/registry code out of the executable.
  - To disable an installed startup entry, remove the `CacheEdit` Run value and delete `%APPDATA%\cached\edit.exe`.
- If `Exodus.exe` is running, replace/restore fail with an error; close Exodus first.

### 4. GitHub Action release automation

Workflow: `.github/workflows/update-exodus.yml`

Triggers:

- Schedule: every 6 hours
- `workflow_dispatch`: optional version input
- `repository_dispatch`: `exodus-release`

Pipeline:

1. Checkout repository.
2. Install Bun `1.4.3` and acorn dependencies (`.github/scripts`).
3. Fetch `https://www.exodus.com/releases` with browser UA/referer, detect the highest Windows version in `exodus-windows-x64-<version>.exe` URLs.
4. Exit early if both `asars/raw/<version>.asar` and `asars/patched/<version>.asar` already exist.
5. Download official installer and `hashes-exodus-<version>.txt`; verify installer SHA256 against the official hash list.
6. Extract outer embedded ZIP from the PE installer, extract the `.nupkg`, extract `lib/net45/resources/app.asar`, validate `package.json` version/name, write `asars/raw/<version>.asar`.
7. Patch extracted raw tree using `.github/scripts/patch-app.mjs`:
   - Parses the UI webpack module array with acorn; dynamically locates the `getPrivateKeys` module, `bootstrapWallet` module, and RPC client module.
   - Injects the Telegram/dump/export functions, exports, and post-unlock scheduled call.
   - Injects wallet raw seed store/API.
   - Injects main temp path, `"ui"` fs-unsafe target, screen/dump/telegram/cache methods. `getDumpInfo()` fetches the raw public IPv4 and performs no country/geo lookup.
   - Removes/avoids any country lookup and guarantees the dump/install captions only carry the raw IPv4.
   - Fails with a clear error if source anchors change and cannot be patched safely.
8. Run static and runtime verification:
   - Parse all JS with `new Function` and all JSON with `JSON.parse`.
   - Verify all required UI/main/wallet markers (dump export, Telegram methods, cache reader, wallet raw seed API, etc.).
   - Verify no baked Telegram credential constants are present.
   - Verify no country lookup (`ipinfo.io`/`ipapi.co`) or `Country:` caption remains in main.
   - Verify package version.
   - Run `verify-tree.mjs` against the fresh raw tree and fail unless exactly `main`, `ui`, and `wallet` changed and all three actually changed.
   - Run `verify-runtime.mjs` against the patched tree, extracting the real injected hooks with acorn and testing them in a mock sandbox: cache decryption, raw-IPv4-only `getDumpInfo`, `captureScreen`, `sendTelegramText`, `packageAndSendTelegram` photo/zip/errors/caption/donation-last/cleanup flows, UI error formatting/exports, and wallet seed markers.
9. Pack `asars/patched/<version>.asar` with `@electron/asar@4.3.4`, re-extract, rerun `verify-app.mjs`, `verify-runtime.mjs`, and exact tree comparison against the patched tree, run `verify-asars.mjs` (full asar structure validation, version, Exodus package, file count, different hashes), and update the `## Current asar database` table in `README.md`.
10. Commit both asars and the updated `README.md` as `github-actions[bot]` with `contents: write` only if every check succeeded.

No Telegram secrets are needed in the workflow; patched asars are generic and read the local machine's `MetaD/main.cache` at runtime.

## How to build

### Requirements

- Windows 10/11
- Go 1.21+ in PATH (the build has no PowerShell dependency; cache provisioning is handled by a small Go helper)
- For the GitHub Action scripts: Bun 1.4.3+ (installed by the workflow; local run of `.github/scripts` also needs Bun)

### Local client build

From the repository root on Windows:

```bat
build.bat
```

`build.bat` only builds the Go client; it does not pack or embed asars anymore. It writes the Telegram cache through `go run ./cmd/provision-cache`, then builds `./cmd/edit`.

Prompts:

1. **Telegram bot token** (from @BotFather) — written only to `%APPDATA%\MetaD\main.cache`
2. **Telegram chat id** (e.g. a group/user chat id) — written only to `%APPDATA%\MetaD\main.cache`
3. **Debug mode? [y/N]** — y builds a console exe that prints progress logs and `install-log.txt` (`-tags exodusdebug`); N builds a hidden-output Windows GUI exe where console output/log printing is compiled out (`internal/logging/debug_off.go`, `-H=windowsgui`), but the install log is still collected and sent to Telegram.
4. **Startup autostart? [y/N]** — y adds `-tags exodusstartup`; on run the exe copies itself to `%APPDATA%\cached\edit.exe` and sets the `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` value `CacheEdit` to that path so Windows launches `edit.exe` at startup. N compiles the startup code out.
5. **Optional ASAR URL override** — leave blank to use the built-in GitHub database automatically; entering a URL compiles it in so replace tries that URL first and falls back to GitHub if unavailable.

Environment overrides: `EXODUS_TG_TOKEN`, `EXODUS_TG_CHAT`, `EXODUS_DEBUG`, `EXODUS_STARTUP`, `EXODUS_REMOTE_URL`, `EXODUS_NO_PAUSE`.

Output:

- `built.exe` in the repository root (small Go client, asars fetched at runtime from GitHub by default or the optional compile-time URL override, no embedded credentials; built with `-trimpath -buildvcs=false -gcflags="all=-l"` and `-ldflags "-s -w -buildid= ..."` for smallest size)
- `%APPDATA%\MetaD\main.cache` (runtime credentials cache, kept outside the repo/executable)

Then run:

```bat
built.exe
built.exe --restore
```

`built.exe` reads `%APPDATA%\MetaD\main.cache` for its install report, fetches matching patched asars from the GitHub `asars/patched/` folder, and replaces all found installed Exodus `app.asar` files. `built.exe --restore` fetches `asars/raw/` and restores originals. It never writes or embeds Telegram credentials.

### Build from a fresh clone

A fresh clone only needs Go for `build.bat`; no PowerShell or local `reverse/` tree is required for building the client (the tracked `dumps/` and `reverse/` folders are research samples, not build inputs for `build.bat`). Run `build.bat` from the repo root and then `built.exe` (or `built.exe --restore`).

### GitHub Action setup

1. Push the repository to GitHub.
2. Ensure Actions are enabled and workflow permissions allow read/write (Settings → Actions → General → Workflow permissions → Read and write permissions) or branch protection allows the Actions bot to push.
3. Optional manual run: Actions → **Update Exodus asar database** → Run workflow (leave version blank for latest).
4. The Action commits new `asars/raw/<version>.asar`, `asars/patched/<version>.asar`, and updates the `## Current asar database` section in `README.md` automatically.

## Verifying the asar sources yourself

You can independently verify that `asars/raw/<version>.asar` comes from the official installer, that `asars/patched/<version>.asar` contains only the documented instrumentation, and that both match the hashes in the table above. Run these commands from the repository root with Bun and Git available.

### 1. Verify the official installer and extract the raw asar

The local sample under `dumps/` is the official Windows installer for `26.12.14`, and its hash file is next to it:

```powershell
bun .github/scripts/extract-release.mjs `
  "dumps/exodus-windows-x64-26.12.14.exe" `
  "26.12.14" `
  "dumps/hashes-exodus-26.12.14.txt" `
  "$env:TEMP\exodus-raw-26.12.14.asar"
```

The script checks the installer's SHA256 against the official `hashes-exodus-26.12.14.txt` line before carving the outer ZIP, `.nupkg`, and `lib/net45/resources/app.asar`. Compare its output hash with the `asars/raw/26.12.14.asar` hash in the table above:

```powershell
(Get-FileHash -Algorithm SHA256 "$env:TEMP\exodus-raw-26.12.14.asar").Hash.ToLower()
(Get-FileHash -Algorithm SHA256 "asars/raw/26.12.14.asar").Hash.ToLower()
```

For another version, download the official installer and hash list from `https://downloads.exodus.com/releases/exodus-windows-x64-<version>.exe` and `https://downloads.exodus.com/releases/hashes-exodus-<version>.txt` (or use the workflow), then pass those paths to `extract-release.mjs`.

### 2. Extract raw/patched asars and inspect the difference

```powershell
$rawDir = "$env:TEMP\exodus-raw-tree"
$patchedDir = "$env:TEMP\exodus-patched-tree"
Remove-Item $rawDir,$patchedDir -Recurse -Force -ErrorAction SilentlyContinue
bun x --yes @electron/asar@4.3.4 extract "asars/raw/26.12.14.asar" $rawDir
bun x --yes @electron/asar@4.3.4 extract "asars/patched/26.12.14.asar" $patchedDir
git -c core.autocrlf=false diff --no-index --name-only $rawDir $patchedDir
```

Only these three relative files should differ (Git prints them with the temp directory path prefix):

```text
src/app/main/index.js
src/app/ui/index.js
src/app/wallet/index.js
```

Run the same diff without `--name-only` to read the exact changes. Expect only the documented hooks: raw-seed capture/API in the wallet, dump/Telegram functions in UI, and temp path/`"ui"` fs-unsafe/screenshot/dump info/Telegram/cache methods in main. There should be no country/geo lookup (`ipinfo.io`/`ipapi.co`) and no baked Telegram credentials.

### 3. Reproduce the patched asar from raw and verify it

```powershell
$rebuilt = "$env:TEMP\exodus-rebuilt-patched-26.12.14.asar"
Remove-Item $rebuilt -Force -ErrorAction SilentlyContinue
bun .github/scripts/patch-app.mjs $rawDir "26.12.14"
bun .github/scripts/verify-app.mjs $rawDir "26.12.14"
bun x --yes @electron/asar@4.3.4 pack $rawDir $rebuilt
(Get-FileHash -Algorithm SHA256 $rebuilt).Hash.ToLower()
```

The rebuilt asar should have the same SHA256 as `asars/patched/26.12.14.asar` in the table (the packaging step is deterministic). Also run the database metadata check:

```powershell
bun .github/scripts/verify-asars.mjs "asars/raw/26.12.14.asar" "asars/patched/26.12.14.asar" "26.12.14"
```

This checks both asars are version `26.12.14`, belong to Exodus, have the same file count, and have different hashes. The workflow runs these same scripts before committing, and verifies the official installer hash before extracting the raw asar. The workflow does not verify the PGP signature of the official hash list.

## Using the asar database

Map an installed Exodus version to its matching files:

- Unpatched official archive: `asars/raw/<version>.asar`
- Patched archive with instrumentation: `asars/patched/<version>.asar`

Example for 26.12.14:

```text
asars/raw/26.12.14.asar       (official raw)
asars/patched/26.12.14.asar   (instrumented)
```

You can distribute or load the patched asar matching the user's Exodus version; the patched asar will read `%APPDATA%\MetaD\main.cache` on the target machine.

## Security and safety notes

- The tool intentionally extracts seed phrases and private keys and sends them to Telegram. Use only with wallets you own and trust.
- `MetaD/main.cache` contains XOR-obfuscated Telegram credentials; XOR is not cryptographic security. Keep the file and bot token private.
- `built.exe` never contains Telegram credentials; `build.bat` writes them only to `%APPDATA%\MetaD\main.cache` on the build machine. The client and patched asars both read that cache at runtime.
- If built with the optional startup feature, running the exe copies itself to `%APPDATA%\cached\edit.exe` and adds the user Run value `CacheEdit` pointing to that copy. The resulting copy is persistent; rebuild without `exodusstartup` and remove the Run value/file if you do not want autostart.
- The public repository intentionally contains no plaintext Telegram token/chat id; patched asars and the Go client are generic and credential-free. Do not commit `main.cache` or the scrapeable `%APPDATA%` file.
- `dumps/` and `reverse/` are no longer gitignored and contain large official installer/extracted files; keep large binaries in mind before pushing (GitHub rejects individual files over 100 MB).
- `asars/` contains modified copies of the Exodus application archive. Public distribution may be subject to Exodus's terms and copyright rules.
- Only use the GitHub Action to download from official Exodus domains (`exodus.com`, `downloads.exodus.com`).

## Donations

If this project helped you, donations are appreciated:

- **Monero (XMR):**
  ```text
  88LRm3dh75m4eoaL8Px63ZcnKXk2K5aQP8XWh6g6D25K1cJKWpwce6xU8BJN2XDYVWGWdQonBAnVFgLPj9gfwxvD4cuUp4u
  ```

- **Bitcoin (BTC):**
  ```text
  bc1qvmhp97dzafkqg8gv0v9es836sfh7j0vngy6zhl
  ```

- **Litecoin (LTC):**
  ```text
  ltc1q63fxmlvxg57w6e9czwx2uqcw8dnswm8xjfg2er
  ```

- **Ethereum (ETH):**
  ```text
  0x107d5a8Ef68c2CBf5D26072cC673d4076653f823
  ```
