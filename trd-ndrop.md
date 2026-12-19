# Technical Requirements Document: ndrop

**Version:** 1.3.0  
**Status:** Draft  
**Date:** 2026-12-19

---

## 1. Overview

`ndrop` is a cross-platform CLI utility for transferring text, files, and folders between devices via a self-hosted HTTP server. It is designed to provide a network-transparent solution that works across firewalls, networks, and operating systems, whether the server runs locally or on a remote VPS.

---

## 2. Goals

- Transfer text, files, folders, and multi-item bundles between arbitrary devices over HTTPS
- No dependency on cloud providers (Dropbox, Google Drive, etc.)
- Self-hosted server deployable via Docker on local machines, home labs, or VPS instances
- Simple API-key-based isolation: one API key = one shared buffer
- End-to-end encryption: server never sees plaintext
- Minimal dependencies, pure Go where possible

## 3. Non-Goals

- Real-time sync / watch mode
- Clipboard history
- Multi-user ACL or per-device API keys
- Standalone GUI applications (the embedded web UI and the Windows Explorer menu entries are in scope)
- OS clipboard integration for files (text only for `--clipboard`)

---

## 4. Architecture

```
[Device A]                [ndropd]              [Device B]
  CLI client  -- HTTPS -->  in-memory store  -- HTTPS -->  CLI client
  push text                 bucket per API key             pull text
  push file                 TTL-based expiry               pull file → save
  push folder               encrypted zip blob             pull folder → extract
  push several items        (type "bundle")                pull bundle → files + folders
```

### 4.1 Server

- Single stateless HTTP server written in Go
- In-memory key-value store: `map[bucket_id] → Entry`
- One entry per bucket (last-write-wins)
- Background goroutine purges expired entries
- Embedded static web UI served from `/`
- No database, no external dependencies

### 4.2 Client

- Single binary CLI (`ndrop`)
- Reads config from `~/.config/ndrop/ndrop.toml`
- Config values overridable via CLI flags and environment variables
- Includes `init`, `push`, and `pull` commands
- On Windows also `shell install` / `shell uninstall` (Explorer integration, see 8.7)

### 4.3 Web UI

- Embedded static HTML/CSS/JavaScript served by `ndropd`
- Uses the same `POST /push` and `GET /pull` HTTP API as the CLI
- Uses the browser WebCrypto API to encrypt and decrypt payloads locally
- Authenticates API calls with `Authorization: Bearer <api-key>`
- Supports pulling text, files, and folders; folders are downloaded as zip files
- Supports pushing text and files
- Does not support folder upload in the initial web UI
- Requires a secure browser context for WebCrypto: HTTPS for remote deployments or localhost for local testing

### 4.4 Isolation Model

Each API key maps to an isolated buffer on the server:

```
bucket_id = HKDF(api_key, "ndrop-bucket")   → used as map key
enc_key   = HKDF(api_key, "ndrop-encrypt")  → used for AES-256-GCM
```

The server stores only `bucket_id` (a derived value) and the encrypted ciphertext. The raw API key is received in the `Authorization` header for routing and optional allowlist checks, but is not stored.

---

## 5. API Specification

### 5.1 Authentication

All endpoints require:

```
Authorization: Bearer <api-key>
```

Returns `401 Unauthorized` if the header is missing or malformed.

Server deployments may also restrict access to a configured allowlist. If `allow_any_api_key` is `false`, the bearer API key must be present in `allowed_api_keys`, otherwise the server returns `401 Unauthorized`.

---

### 5.2 `POST /push`

Upload content to the shared buffer.

**Request**

```
Content-Type: application/json
```

```json
{
  "device": "synology",
  "type":   "text",
  "name":   "",
  "mime":   "text/plain",
  "data":   "<base64(AES-256-GCM(payload))>",
  "nonce":  "<base64(12-byte random nonce)>"
}
```

| Field    | Required | Description                                      |
|----------|----------|--------------------------------------------------|
| `device` | yes      | Human-readable source device name                |
| `type`   | yes      | `text`, `file`, `folder`, or `bundle`            |
| `name`   | conditional | Original filename/folder name; required for every type except `text` (for `bundle` it is only a label, e.g. `bundle`) |
| `mime`   | yes      | MIME type of the original payload                |
| `data`   | yes      | Base64-encoded AES-256-GCM ciphertext            |
| `nonce`  | yes      | Base64-encoded 12-byte GCM nonce                 |

**Responses**

| Code | Meaning                                          |
|------|--------------------------------------------------|
| 200  | OK — entry stored                                |
| 400  | Bad Request — malformed JSON or missing fields   |
| 401  | Unauthorized                                     |
| 413  | Payload Too Large — exceeds `max_size_mb`        |

---

### 5.3 `GET /pull`

Retrieve the current buffer contents.

**Request**

No body. Authorization header required.

**Responses**

| Code | Meaning                                          |
|------|--------------------------------------------------|
| 200  | OK — returns entry JSON (same schema as push)    |
| 204  | No Content — buffer is empty or TTL expired      |
| 401  | Unauthorized                                     |

---

## 6. Encryption

### 6.1 Key Derivation

Both the bucket identifier and encryption key are derived from the API key using HKDF-SHA256 (RFC 5869):

```
bucket_id = HKDF-SHA256(ikm=api_key, salt=nil, info="ndrop-bucket",  len=32)
enc_key   = HKDF-SHA256(ikm=api_key, salt=nil, info="ndrop-encrypt", len=32)
```

### 6.2 Encryption Scheme

- Algorithm: **AES-256-GCM**
- Nonce: 12 bytes, randomly generated per push operation
- Tag size: 16 bytes (GCM default)

```
ciphertext = AES-256-GCM.Seal(key=enc_key, nonce=nonce, plaintext=payload)
data_field = base64(ciphertext)
nonce_field = base64(nonce)
```

### 6.3 Security Properties

- The server stores only encrypted payload data
- The server stores only `bucket_id` as a map key, not the raw API key
- A trusted server process receives the API key per request and can enforce an allowlist
- Replay protection is not currently in scope (TTL provides partial mitigation)
- Folder and bundle extraction reject archive entries that would write outside the destination directory (a bundle is validated completely before anything is written)
- Symlinks are not included in folder or bundle transfers

---

## 7. Data Model

### 7.1 Server Entry

```go
type Entry struct {
    Device    string
    Type      string    // "text" | "file" | "folder" | "bundle"
    Name      string    // original filename/folder name, empty for text
    Mime      string
    Data      string    // base64 ciphertext
    Nonce     string    // base64 nonce
    ExpiresAt time.Time
}
```

### 7.2 Storage

```go
type Store interface {
    Set(bucketID string, entry Entry)
    Get(bucketID string) (Entry, bool)
    Delete(bucketID string)
    Purge()  // remove all expired entries
}
```

Initial implementation: `MemoryStore` backed by `sync.RWMutex` + `map[string]Entry`.

---

## 8. CLI Reference

### 8.1 Push

```bash
# Text from stdin
echo "hello world" | ndrop push

# Text from argument
ndrop push "some text"

# Text from system clipboard
ndrop push --clipboard

# Text from command output
ndrop push -c "docker ps"

# File
ndrop push ./archive.tar.gz

# Folder
ndrop push ./project-notes

# Several files and folders at once (type "bundle")
ndrop push report.pdf ./photos notes.txt
```

With two or more arguments every argument must be an existing path. The items
are packed into one zip whose top-level entries are the base names of the
selected items (files as files, folders with their tree). Equal base names
among the selected items are disambiguated with `-N` (case-insensitively).

### 8.2 Pull

```bash
# Print text to stdout (default)
ndrop pull

# Write text to system clipboard
ndrop pull --clipboard

# Save file, extract folder, or unpack bundle into a directory
# (a text entry is copied to the clipboard instead)
ndrop pull --save ./downloads/

# Overwrite an existing file instead of adding a -N suffix
ndrop pull --save ./downloads/ --force

# Write raw bytes to stdout (pipe-friendly)
ndrop pull --stdout
```

Name conflicts: an existing file or folder is never replaced. The pulled item
gets `-N` inserted before the extension (`report.pdf` → `report-1.pdf`,
`archive.tar.gz` → `archive-1.tar.gz`) or appended to a folder name (`docs-1`).
The name is reserved atomically (`O_EXCL` / `mkdir`). `--force` overwrites files;
folders are never merged. A bundle is unpacked item by item with the same rule,
without a wrapper folder. On Windows, path components that Windows rejects are
adjusted (forbidden characters → `_`, reserved device names prefixed with `_`,
trailing dots/spaces removed).

### 8.3 Client Init

```bash
ndrop init
```

Creates `~/.config/ndrop/ndrop.toml` with default local server settings:

```toml
[server]
url = "http://localhost:8080"
api_key = "your-api-key"

[pull]
default_save_dir = "~/Downloads"
```

### 8.4 Server CLI

```bash
ndropd init    # create ~/.config/ndrop/ndropd.toml
ndropd start   # run server in foreground
ndropd stop    # stop running server
ndropd help    # show usage
```

If `ndropd` is run with no arguments, it prints help.

### 8.5 Global Client Flags

```bash
--config   path to config file (default: ~/.config/ndrop/ndrop.toml)
--server   server URL (overrides config and NDROP_URL)
--api-key  API key (overrides config and NDROP_API_KEY)
--timeout  client timeout in seconds
--pause-on-error  on error, wait for Enter before exiting (context-menu launches)
```

### 8.6 Web UI

```bash
ndropd start
```

Open the server URL in a browser. The web UI uses the API key as its password and performs encryption/decryption in the browser with WebCrypto. Pulling a `folder` or `bundle` entry downloads the zip payload as a zip file after local decryption. Pushing several items from the web UI is not supported.

### 8.7 Windows Explorer Integration

```powershell
ndrop shell install
ndrop shell uninstall
```

- `Send to → Ndrop`: a shortcut `Ndrop.lnk` in `%APPDATA%\Microsoft\Windows\SendTo` running `ndrop.exe push --pause-on-error`. Explorer appends all selected paths to one invocation, which is what makes multi-select push a single bundle. The shortcut is created through PowerShell (`WScript.Shell`) at install time.
- `Pull from Ndrop`: `HKCU\Software\Classes\Directory\Background\shell\Ndrop`, running `ndrop.exe pull --save "%V\." --pause-on-error` for the folder whose empty area was right-clicked.
- Both entries use the web UI favicon as icon; `shell install` writes it to `ndrop.ico` next to the client config and `shell uninstall` removes it.
- cobra's "started from Explorer" check (mousetrap) is disabled when the process has arguments, because Explorer is the parent process of both entries; a double click without arguments still prints the hint.
- Per-user, no administrator rights. On Windows 11 both entries are under "Show more options".
- The commands exist only in Windows builds; other platforms are not supported yet.

---

## 9. Configuration

### 9.1 Client — `~/.config/ndrop/ndrop.toml`

```toml
[server]
url   = "http://localhost:8080"
api_key = "my-secret-api-key"

[pull]
default_save_dir = "~/Downloads"
```

### 9.2 Server — `~/.config/ndrop/ndropd.toml`

```toml
port = "8080"
max_size_mb = 10
ttl_hours = 1
allow_any_api_key = true
allowed_api_keys = []
```

Set `allow_any_api_key = false` to reject unknown API keys:

```toml
allow_any_api_key = false
allowed_api_keys = ["laptop-key", "phone-key"]
```

### 9.3 Server Environment Overrides

Environment variables take priority over `ndropd.toml`:

- `PORT`
- `MAX_SIZE_MB`
- `TTL_HOURS`
- `ALLOW_ANY_API_KEY`
- `ALLOWED_API_KEYS`
