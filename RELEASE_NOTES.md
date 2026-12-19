# v1.3.0 - Bundles, Safe Pulls & Windows Explorer Integration

## Highlights

- **Multi-item push**: `ndrop push a.txt ./photos b.pdf` packs several files and folders into one `bundle` entry (new type on client and server). Pulling it restores files as files and folders as folders, without a wrapper folder. With more than one argument every argument must be an existing path.
- **No more silent overwrites**: when a file or folder with the same name exists, `ndrop pull` saves the new one as `name-1.ext`, `name-2.ext`, ... (`.tar.gz` and dotfiles are handled). `--force` overwrites existing files; folders are never merged.
- **Windows-safe names**: pulled names containing characters Windows rejects, reserved device names (`CON`, `NUL`, ...) or trailing dots/spaces are adjusted instead of failing.
- **Text with `--save`**: a text entry pulled with `--save <dir>` is copied to the clipboard instead of being written to a file named `ndrop-download`.
- **Windows Explorer integration**: `ndrop shell install` adds *Send to → Ndrop* and *Pull from Ndrop* (folder background); `ndrop shell uninstall` removes them. Available on Windows only for now.
- **Menu icon**: the Explorer entries use the web UI favicon (written to `ndrop.ico` next to the config by `shell install`).
- **`--pause-on-error`**: keeps the console window open on errors, for context-menu launches.
- **Web UI**: pulling a bundle downloads it as a zip file.

## Notes

- `ndropd` must be updated together with `ndrop`: older servers reject the `bundle` type.

# v1.2.3 - Configurable Timeouts & Protocol Verification

This release introduces granular client-side timeout controls and dynamic runtime version verification to prevent cross-version synchronization edge-cases and improve user diagnostics.

## Highlights

- **Configurable Client Timeouts**: Added a new `timeout_seconds` parameter under the `[server]` section of `ndrop.toml`. This allows users to fine-tune client network constraints based on their infrastructure speeds.
- **Precedence Hierarchy Overrides**: Added a global `--timeout` CLI flag and `NDROP_TIMEOUT_SECONDS` environment variable block. This gives transient operations or CI tasks immediate, highest-priority control over network deadlines.
- **Automated Version Mismatch Guard**: Implemented a global server-side HTTP middleware that injects the `X-Server-Version` header into every request. The client automatically reads this on `push` and `pull`, printing an explicit terminal warning to `stderr` if versions diverge.
- **Updated Initialization Engine**: Modified the `./ndrop init` configuration builder to automatically seed new workspaces with a clean, documented `timeout_seconds = 120` key-value property block.

# v1.2.2 - Connection Stability & Large Files Fix

This release addresses critical connection drops during large payload transfers on resource-constrained servers. It fixes unexpected `context deadline exceeded` errors when handling multi-megabyte files.

## Highlights

- **Infinite Server Transfer Windows**: Removed rigid 30-second execution limits on the server by setting `ReadTimeout: 0` and `WriteTimeout: 0`. The server can now spend as much time as needed processing large Base64 encodings and slow disk/SWAP operations without dropping the socket.
- **Slowloris Attack Protection**: Implemented a dedicated `ReadHeaderTimeout: 30 * time.Second` on the HTTP server. This keeps the server secure against slow-header flooding attacks while still allowing unlimited time for the actual file streaming payload body.
- **Extended Client Body Buffering**: Increased the client's internal `defaultTimeout` from 30 seconds to 120 seconds. This allows the receiving client to patiently wait for the response body stream to finish, preventing premature connection termination on slow or heavily loaded remote VPS servers.
- **Protocol & Payload Alignment**: Synced client-server communication channels to resolve subtle cross-version schema mismatches during heavy chunked transfers.

# v1.2.1 - Modern UI & Dropzone UX

## Highlights

- **Complete Web UI Redesign**: Switched from a basic dark theme to a premium light cyberpunk/minimalist style featuring smooth gradients, glassmorphic panel blending (`backdrop-filter`), and refined typography.
- **Interactive Drag & Drop**: Implemented a fully functional dropzone for files and folders, eliminating the raw native browser file picker in favor of a modern drag-and-drop container.
- **On-Page File Verification**: Fixed a core JS array-buffer parsing issue. Selected file names and sizes are now accurately rendered right on the screen inside the dropzone layout, rather than hidden in browser tooltips.
- **Enhanced UX States**:
  - Added a dedicated "Cancel" action directly on the page to unstage a selected file before pushing.
  - Implemented dynamic field resetting to automatically wipe the active inputs and memory buffers upon successful text or file pushes.
  - Replaced text-based password toggles with dynamic, context-aware SVG icons (`eye` / `eye-off`) that match the unified icon sprite system.
- **Responsive Layout**: Re-engineered the actions grid to feature an adaptive split (`1fr 54px 54px`) on desktop, seamlessly collapsing into full-width mobile stacks for single-hand use.

# v1.2.0 - Web UI

## Highlights

- Added an embedded `ndropd` web UI served at `/`
- Web UI uses API key authentication and browser WebCrypto for local encryption/decryption
- Web UI can pull text, files, and folders; folders download as zip files
- Web UI can push text and files
- Native mobile apps are intentionally out of scope for now

# v1.1.0 - Folder Transfer

Adds encrypted folder transfer support while keeping the server storage model simple: folders are zipped by the client, encrypted, pushed as a `folder` entry, then safely extracted by the receiving client.

## Highlights

- Added `ndrop push ./folder` support
- Added `folder` as a first-class transfer type
- Pulling a folder extracts it into the save directory
- Existing destination folders are preserved by writing to `name-1`, `name-2`, and so on
- Folder archives are protected against Zip Slip path traversal during extraction
- Symlinks are skipped during folder pushes, with warnings printed to stderr
- Updated CLI help and documentation for folder transfers

## Basic Usage

```bash
ndrop push ./project-notes
ndrop pull --save ./downloads/
```

If `./downloads/project-notes` already exists, the pulled folder is extracted to `./downloads/project-notes-1`.

# v1.0.0 - Initial Release

First stable release of `ndrop`, a self-hosted CLI tool for encrypted text and file drops between devices.

## Highlights

- End-to-end encrypted text and file transfer
- Self-hosted `ndropd` HTTP server
- CLI client with `push`, `pull`, and `init`
- API-key-based shared buffer isolation
- Optional server-side API key allowlist
- In-memory server storage with TTL-based expiry
- Clipboard support for text
- Docker Compose deployment support
- Sample Linux systemd unit
- Cross-platform release builds via Makefile

## Binaries

This release includes builds for:

- Linux amd64
- Linux ARM v5/v6/v7
- Windows amd64
- macOS amd64
- macOS arm64

## Basic Usage

```bash
ndrop init
ndropd init
ndropd start

ndrop push "hello from one device"
ndrop pull
```

## Server Access Control

By default, `ndropd` can accept any API key:

```toml
allow_any_api_key = true
allowed_api_keys = []
```

To restrict access:

```toml
allow_any_api_key = false
allowed_api_keys = ["laptop-key", "phone-key"]
```

## Version

```bash
ndrop --version
ndropd --version
```
