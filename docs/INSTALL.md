# Installing hloop

## Requirements

- **Operating system**: Linux (`amd64`, `arm64`), macOS (`amd64`, `arm64`), or Windows (`amd64`, `arm64`). Runtime execution is verified end-to-end on Linux; macOS and Windows binaries are cross-compiled and vetted.
- **Git**: Required for project tracking, verification gates (`--where export`), and guardrail detectors.
- **Coding harness**: At least one supported CLI harness installed and signed in (for example `agy` or `claude`). See [ADAPTERS.md](ADAPTERS.md).
- **Go 1.24+** (only if building from source; prebuilt binaries have no runtime dependencies).

## 1. One-line installer (recommended)

The install scripts download the release archive for your platform from GitHub Releases, verify its SHA-256 checksum against `checksums.txt`, and install the binary.

**Linux / macOS:**

```sh
curl -fsSL https://raw.githubusercontent.com/eternitycircle/hloop/main/scripts/install.sh | sh
```

Installs to `~/.local/bin/hloop` (override with `HLOOP_BIN_DIR=/path`).

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/eternitycircle/hloop/main/scripts/install.ps1 | iex
```

Installs to `%LOCALAPPDATA%\Programs\hloop\hloop.exe` and adds it to your user `PATH` (open a new terminal afterwards).

**Pin a specific version:**

```sh
curl -fsSL https://raw.githubusercontent.com/eternitycircle/hloop/main/scripts/install.sh | HLOOP_VERSION=v0.7.0 sh
```

```powershell
$env:HLOOP_VERSION="v0.7.0"; irm https://raw.githubusercontent.com/eternitycircle/hloop/main/scripts/install.ps1 | iex
```

## 2. From a release archive (offline / manual)

Download the archive for your platform (`hloop_<version>_<os>_<arch>.tar.gz` or `.zip`) and `checksums.txt`, verify the checksum and GitHub build provenance attestation, and place the binary on your `PATH`.

> **Note:** `checksums.txt` verifies download integrity only (that the file was not corrupted in transit); it does not by itself prove who built the archive. Use `gh attestation verify` to verify that the archive was built by the official GitHub Actions release workflow.

**Verify provenance & checksum (Linux / macOS):**

```sh
gh attestation verify hloop_<version>_linux_amd64.tar.gz --repo eternitycircle/hloop
sha256sum -c --ignore-missing checksums.txt
tar -xzf hloop_<version>_linux_amd64.tar.gz        # darwin_arm64 (Apple Silicon), darwin_amd64, linux_arm64
mkdir -p ~/.local/bin
install -m 0755 hloop_<version>_linux_amd64/hloop ~/.local/bin/hloop
export PATH="$HOME/.local/bin:$PATH"           # add to ~/.profile or ~/.zshrc to keep it
```

On macOS, a binary from a browser-downloaded archive may be quarantined as unsigned. If macOS refuses to run it, remove the quarantine attribute:

```sh
xattr -d com.apple.quarantine ~/.local/bin/hloop
```

**Windows (PowerShell):**

```powershell
Expand-Archive hloop_0.7.0_windows_amd64.zip .      # windows_arm64 on ARM
New-Item -ItemType Directory -Force "$env:LOCALAPPDATA\Programs\hloop" | Out-Null
Copy-Item hloop_0.7.0_windows_amd64\hloop.exe "$env:LOCALAPPDATA\Programs\hloop\"
[Environment]::SetEnvironmentVariable("Path", "$([Environment]::GetEnvironmentVariable('Path','User'));$env:LOCALAPPDATA\Programs\hloop", "User")
```

Windows SmartScreen may warn that the binary is unrecognized; choose **More info**, then **Run anyway**.

## 3. Build from source

Requires Go 1.24 or newer (zero third-party dependencies):

```sh
git clone https://github.com/eternitycircle/hloop.git
cd hloop
go build -o ~/.local/bin/hloop ./cmd/hloop        # Windows: go build -o hloop.exe ./cmd/hloop
```

To build all six platform archives and `checksums.txt` into `dist/`:

```sh
scripts/build-all.sh 0.7.0
```

## Verify the install

```sh
hloop version
hloop adapter list
```

`hloop version` prints the installed version, and `hloop adapter list` shows which harnesses are detected on your machine. Next, see [GETTING_STARTED.md](GETTING_STARTED.md).

## Upgrading

Rerun the one-line installer (or replace the binary with the newer release archive). Then, inside each existing project:

```sh
hloop init --upgrade                    # adds any missing .loop/ files; never overwrites
hloop init --upgrade --refresh-prompts  # also updates built-in role prompts (.bak kept)
hloop doctor
```

## Uninstalling

1. In each project where you installed a schedule, remove it:
   ```sh
   hloop schedule remove
   ```
2. If you installed the background chat listener service, remove it:
   ```sh
   hloop notify service remove
   ```
3. Delete the `hloop` binary (`~/.local/bin/hloop` or `%LOCALAPPDATA%\Programs\hloop\hloop.exe`).
4. Optionally remove user-level settings (`~/.config/harness-loop` on Linux/macOS or `%AppData%\harness-loop` on Windows, or `$HLOOP_HOME`) and `.loop/` folders from individual repositories.
