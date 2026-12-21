# Shuttle

## Executive overview

Shuttle is a desktop file transfer client for **SFTP, FTP, FTPS, and S3-compatible storage**. It puts local files, remote folders, and a transfer queue in one window. You can publish a website, collect a partner's data export, or move files between servers without switching clients.

For recurring work, save a connection with both starting folders, compare the two sides, and review the proposed changes before copying anything. For large jobs, limit bandwidth, pause transfers, and recover unfinished work after a restart. Each failed transfer stays visible so you can retry it individually.

![Shuttle showing a local website build beside its SFTP destination, with an upload in progress](docs/screenshots/workspace.png)

*Screenshots show the built Angular interface running with Shuttle's [sample data](frontend/src/app/core/runtime/fixtures.ts). The desktop app uses the Go backend for live connections and transfers.*

[Connect to a server](#connect-to-a-server) · [Transfer files](#transfer-files) · [Compare folders](#compare-folders-and-sync-in-one-direction) · [Build from source](#build-from-source) · [Build for Windows](#3-build-for-windows)

## Connect to a server

1. Select **+** in the Connections sidebar and choose **New connection**. For a one-time session, use **Quick connect** at the bottom of the sidebar.
2. Choose **SFTP**, **FTP**, **S3**, or **R2**. Enter the destination and choose how to sign in.
3. Set the local and remote start folders if you want each session to open at the same pair of paths. A label color helps distinguish production from staging.
4. Choose **Test** to check the connection, then **Save and connect** to open a tab.

![New SFTP connection with SSH agent sign-in, starting folders, label colors, and connection controls](docs/screenshots/connection.png)

### Protocols and authentication

| Destination | Connection options |
| --- | --- |
| SFTP | Enter a hostname or an alias from `~/.ssh/config`. Use an SSH agent, key file, or password. Shuttle also handles keyboard-interactive prompts. Advanced settings include a jump host and keep-alive interval. |
| FTP and FTPS | Choose FTP and set encryption. Explicit TLS is the default. Implicit TLS and plain FTP are available for servers that require them. Plain FTP sends credentials and file contents without encryption. |
| Amazon S3 | Choose a region and bucket. Sign in with access keys, a shared AWS profile including SSO, or environment credentials. |
| Cloudflare R2 | Choose **R2** and enter the account ID from the Cloudflare dashboard, or paste a bucket's **S3 API** URL (`https://ACCOUNT_ID.r2.cloudflarestorage.com/bucket`) into that field to fill in the account and bucket. An EU URL (`ACCOUNT_ID.eu.r2...`) sets the EU endpoint. Sign in with the access key ID and secret of an R2 API token. The region is always `auto`. |
| Other S3-compatible storage | Under **S3**, choose Backblaze B2, Wasabi, DigitalOcean Spaces, MinIO, or **Other** for a custom endpoint. The preset determines which addressing, region, storage class, and encryption options appear. |

To open an R2 bucket without saving it, choose **R2** in **Quick connect** and type `ACCOUNT_ID/bucket`, or paste the bucket's S3 API URL with any protocol chosen. Then enter the R2 token's access key ID and secret. In the address field, `r2://ACCOUNT_ID/bucket/prefix` works too.

For SFTP, Shuttle checks the server key against `known_hosts`. Verify an unfamiliar fingerprint with the server administrator before accepting it. If an AWS SSO session expires, run `aws sso login --profile PROFILE_NAME` with the AWS CLI and reconnect. Environment sign-in reads `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, and, for temporary credentials, `AWS_SESSION_TOKEN` from the app's environment.

### Organize connections and folders

Use **+ → Import…** to review entries from SSH configuration, AWS profiles, FileZilla, or Cyberduck. Entries whose host or endpoint is on `r2.cloudflarestorage.com` come in as R2 connections. Group saved connections in folders, star frequent destinations, and bookmark remote folders. **History** helps you return to previous sessions. On macOS, press **⌘K** to search connections, bookmarks, and commands.

## Transfer files

Open the source and destination folders in the two panes. Select files or folders on the left and choose **→** to upload. Select items on the right and choose **←** to download. You can also drag items between panes. Copies between different remote sessions pass through your computer, so allow for local disk space and bandwidth.

The bottom panel separates **Active**, **Queued**, **Finished**, and **Failed** transfers. Use **Log** to investigate a session. Pause a single transfer or the entire queue. If automatic retries run out, open **Failed**, address the reported problem, and retry the item.

### Control speed, conflicts, and recovery

Open **Settings → Transfers** to set defaults across connections.

- **Throughput.** Set the number of simultaneous transfers and separate shared limits for uploads and downloads. A connection can also have its own concurrency limit.
- **Existing files.** Choose separate upload and download policies. Ask each time, skip, keep both, resume, overwrite, or overwrite only when the source is newer or the sizes differ.
- **Recovery.** Choose zero, two, or five retries. With **Keep the queue between launches** enabled, unfinished work returns **paused**. Resume it when ready. Whether a transfer continues from a partial file depends on the protocol and server.
- **Incomplete uploads.** On supported destinations, upload under a temporary name and rename the file after completion. This keeps a partially written file out of the final path.
- **Verification.** Enable post-transfer checks to compare sizes and use checksums when available. The current SFTP adapter verifies size only.

![Transfer settings showing concurrency, speed limits, retry choices, queue persistence, and conflict policies](docs/screenshots/settings.png)

## Compare folders and sync in one direction

For example, to publish a site while preserving server-only files, open the local build folder and the remote site root, then select **Compare the two folders**.

1. Choose **Upload** to update the server or **Download** to update this computer.
2. Choose **Size or date**, **Size**, or **Checksum**. Size differences always count. For equal sizes, the date check looks for a newer source. Checksum mode compares available ETags and falls back to the date check if either side lacks one.
3. Review **Differences** or show **Everything**. Clear any rows you want to exclude.
4. Check the file count, byte total, and proposed deletions before applying the selection.

**Destination-only files are kept by default.** Enabling deletion during an upload can remove remote files. During a download it can remove local files. Review the selected rows carefully because these deletions cannot be undone.

## Edit remote files and inspect S3 objects

**Remote editing.** Choose **Edit** on a remote file to work on a local copy in an editor. Under **Settings → Editing**, choose whether Shuttle should ask before uploading a save, upload automatically, or leave uploads manual. Saving locally and publishing remotely are separate steps in manual mode.

**S3 objects.** Select an object and open **Inspector** to review its properties and metadata or create a time-limited share link. Treat the link as access to the object until it expires. Shuttle supports resumable multipart uploads for large objects. Available storage classes and server-side encryption options depend on the provider.

## Local data and credentials

Shuttle stores its data in the operating system's user configuration directory under `shuttle`. On macOS the default is `~/Library/Application Support/shuttle/`, and on Windows it is `%AppData%\shuttle\`.

| Location | Contents |
| --- | --- |
| `shuttle.db` | SQLite database with saved connections, preferences, bookmarks, and transfer records |
| `runtime/edits/` and `runtime/staging/` | Local editing copies and temporary files used for opening or copying remote content |
| `themes/` and `keybindings.json` | Custom themes and keyboard shortcut overrides |
| `logs/` | Protocol logs when file logging is enabled |

**Saved secrets are separate from SQLite.** macOS uses the login Keychain under the service `shuttle`. Windows uses Credential Manager: each secret is a generic credential named `shuttle:` followed by the secret's name, kept on this computer for the current user and encrypted by Windows for that user. A secret longer than Credential Manager allows for one credential, such as a long AWS session token, is split over credentials ending in `#2`, `#3` and so on. Secrets an older version of Shuttle left as files in `%AppData%\shuttle\secrets\` move into Credential Manager the first time Shuttle reads them, and the files are removed. Linux writes individual secret files under `secrets/` without application-level encryption. Protect that directory and any backups that include it.

## Source layout

[main.go](main.go) embeds the compiled frontend. [src/app](src/app) connects the Go services, [src/features](src/features) contains the transfer engine and protocol adapters, and [frontend/src/app](frontend/src/app) contains Angular components and state stores. See the [contribution conventions](docs/conventions.md) for package boundaries and testing practices.

Shuttle is based on the [Overdrive](https://github.com/on-overdrive/overdrive) project skeleton and uses the [MIT license](LICENSE).

## Build from source

Run the commands below from the **Shuttle** directory containing [go.mod](go.mod) and [Taskfile.yml](Taskfile.yml). The walkthrough targets a native macOS build. Linux uses the same top-level tasks with different native dependencies. Windows has its own steps in [Build for Windows](#3-build-for-windows).

### Required tools

| Tool | Version and purpose |
| --- | --- |
| Go | **1.26.0 or newer** to compile the backend and install the Wails CLI |
| Node.js and npm | Use **Node 24.15+ within 24.x** or **Node 26.x** with bundled npm. The pinned Angular CLI also accepts Node 22.22.3+ within 22.x. |
| Wails CLI | **v3.1.0**, matching the Go module. The `wails3` executable includes the task runner and generates the TypeScript bindings. |
| Native tools | Install the tools for your operating system below. The first build also needs access to Go modules and the npm registry unless dependencies are cached. |

- **macOS** — Install Apple's Xcode Command Line Tools with `xcode-select --install` if missing. The default build uses CGO, Clang, the macOS SDK, and system WebKit. Packaging uses `xattr` and `codesign`. The deployment target is macOS 12.0.
- **Windows** — Use PowerShell and the Microsoft Edge WebView2 runtime, which Windows 10 and 11 include. The Go build disables CGO, so no C compiler is needed. Install NSIS and put `makensis` on PATH for the installer. See [Build for Windows](#3-build-for-windows).
- **Linux** — Install a C compiler, `pkg-config`, and development packages for GTK 4, WebKitGTK 6.0, libsoup 3, GLib/GIO, and X11. On Debian-based systems with these packages available, use `build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev libsoup-3.0-dev libglib2.0-dev libx11-dev`.

Go resolves the Wails runtime, AWS SDK, SSH/SFTP and FTP libraries, file watcher, and pure-Go SQLite driver through [go.mod](go.mod) and [go.sum](go.sum). npm installs Angular 22, TypeScript, the Wails browser runtime, icons, RxJS, and development tools from [package.json](frontend/package.json) and [package-lock.json](frontend/package-lock.json). No separate database server, global Angular CLI, or standalone Task installation is required.

### 1. Install the CLI and project dependencies

On macOS or Linux, run the following in a shell. If you use a custom Go binary directory, keep that directory on PATH in future sessions.

```sh
go version
node --version
npm --version
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
go_bin="$(go env GOBIN)"
export PATH="${go_bin:-$(go env GOPATH)/bin}:$PATH"
wails3 version
go mod download
npm ci --prefix frontend
```

In Windows PowerShell, replace the `go_bin` and `export` lines with the following.

```powershell
$goBin = go env GOBIN
if (!$goBin) { $goBin = Join-Path (go env GOPATH) 'bin' }
$env:Path = "$goBin;$env:Path"
```

### 2. Build and launch

For a local macOS app bundle, run these commands. The package task includes the production build, creates the bundle, applies an ad hoc signature, and verifies it.

```sh
wails3 task package
open bin/Shuttle.app
```

For the executable alone, run `wails3 task build`. The output is `bin/Shuttle` on macOS and Linux or `bin/Shuttle.exe` on Windows. The build runs Go module maintenance, installs frontend dependencies as needed, generates bindings and icons, compiles Angular into `frontend/dist`, then embeds those assets in the Go executable.

**Optional macOS installation.** Run `./build.sh` only if you want to **replace /Applications/Shuttle.app**. The Bash script requires write access to `/Applications`. It packages and verifies the app, asks a running installed copy to quit, installs the new bundle, removes `bin/Shuttle.app`, and reopens Shuttle if it was running.

### 3. Build for Windows

You can build Shuttle for Windows on a Windows PC or cross-compile it from macOS or Linux. The Windows build uses no CGO, so the same Go toolchain makes a Windows executable on any of them.

**On a Windows PC.** Install Go, Node.js, and the Wails CLI as in step 1, using the PowerShell lines for PATH. Install NSIS for the installer, then open a new PowerShell window so `makensis` is on PATH.

```powershell
winget install NSIS.NSIS
wails3 task build
.\bin\Shuttle.exe
```

To make an installer, run `wails3 task package`. It builds the executable, adds the Microsoft WebView2 bootstrapper (which installs WebView2 on a PC that lacks it), and writes `bin\shuttle-amd64-installer.exe` (or `shuttle-arm64-installer.exe` on an ARM PC). By default the installer asks for administrator rights and installs under `C:\Program Files\Shuttle\shuttle`. For an install that needs no administrator rights, under `%LocalAppData%\Programs\shuttle`, run the following instead.

```powershell
wails3 task package INSTALL_SCOPE=user
```

**From macOS or Linux.** Name the target operating system and the architecture. Without `ARCH`, the build targets the architecture of the machine you build on, which is ARM64 on an Apple silicon Mac and does not run on most Windows PCs.

```sh
wails3 task build GOOS=windows ARCH=amd64
```

The output is `bin/Shuttle.exe`, a 64-bit Intel and AMD Windows executable. Use `ARCH=arm64` for Windows on ARM. To make the installer on a Mac, install NSIS with `brew install makensis`, then run `wails3 task package GOOS=windows ARCH=amd64`. Building the installer this way has not been tested yet.

**Signing.** These builds are unsigned, so Windows SmartScreen warns on first launch: select **More info**, then **Run anyway**. To sign with an Authenticode certificate, set `SIGN_CERTIFICATE` or `SIGN_THUMBPRINT` and run `wails3 task windows:sign` for the executable or `wails3 task windows:sign:installer` for the installer. Run `wails3 setup signing` first to store the certificate password.

**What differs on Windows.**

- Saved secrets are kept in Windows Credential Manager, where macOS uses the Keychain. See [Local data and credentials](#local-data-and-credentials). The test that writes to the real Credential Manager is skipped unless you run it on Windows with `SHUTTLE_CREDENTIAL_MANAGER_TEST=1`.
- Dragging files from Shuttle to File Explorer is not supported; on macOS this uses an AppKit drag that has no Windows version yet. Dropping files from File Explorer into Shuttle uses the Wails file drop and has not been tested on Windows.
- `build.sh` is for macOS only. On Windows, run the installer again to update Shuttle; it asks you to close a running copy first.

### 4. Develop and test

| Command | Purpose |
| --- | --- |
| `wails3 task dev` | Launch the desktop app with frontend hot reload. The default frontend port is 9245. |
| `wails3 task test` | Run `go test ./src/...` followed by the Angular/Vitest suite in single-run mode. |
| `wails3 task bindings` | Regenerate TypeScript bindings after changing a Go service exposed to the frontend. |
| `wails3 task lint` | Run Go lint checks and Prettier. Install `golangci-lint` v2 separately for this task. |
| `npm --prefix frontend start` | Preview the interface with sample data in a browser. Live transfers require the desktop app. |

For a development session with a fresh data directory and in-memory secrets, run the following on macOS or Linux. The temporary directory remains on disk after exit. These settings isolate Shuttle's saved state but still allow real file and network operations.

```sh
SHUTTLE_DATA_DIRECTORY="$(mktemp -d)" SHUTTLE_MEMORY_SECRETS=1 wails3 task dev
```
