# Installation and Upgrade

## Download a release

Download the archive for the target operating system and CPU architecture from the [GitHub Releases page](https://github.com/aisearchkit/inspector/releases). Supported release archives are currently:

| Platform | Architecture | Archive |
|---|---|---|
| Linux | amd64 | `inspect_<version>_linux_amd64.tar.gz` |
| Linux | arm64 | `inspect_<version>_linux_arm64.tar.gz` |
| macOS | amd64 | `inspect_<version>_darwin_amd64.tar.gz` |
| macOS | arm64 | `inspect_<version>_darwin_arm64.tar.gz` |
| Windows | amd64 | `inspect_<version>_windows_amd64.zip` |

Download `SHA256SUMS` alongside the archive and verify the selected file before extracting it. For example, on Linux and macOS:

```bash
VERSION=0.1.0
grep "inspect_${VERSION}_linux_amd64.tar.gz" SHA256SUMS | sha256sum -c -
```

Replace the example version and platform with the archive you downloaded. If you download every archive, `sha256sum -c SHA256SUMS` verifies the complete set.

Extract the archive and run `inspect` (or `inspect.exe` on Windows). The default listener is `127.0.0.1:8080`.

## Build from source

Requirements: Go 1.27.5, Node.js 22, Corepack and pnpm 10.32.1.

```bash
git clone https://github.com/aisearchkit/inspector.git
 cd esinspector
 make build
 ./inspect
```

## Upgrade

1. Read the release notes and known limitations for the target version.
2. Stop the currently running Inspect process.
3. Back up the SQLite database and its associated `-wal` / `-shm` files while the application is stopped.
4. Replace the executable with the new release and start it.
5. Verify `/api/health` and confirm that saved clusters and inspection history are present.

Inspect applies compatible SQLite schema migrations at startup. Keep a restorable backup before upgrading; do not assume downgrading the executable reverses a database migration.

## Data and security

The default data root is the operating-system user data directory under `inspect` (for example, `~/.local/share/inspect` on Linux, `~/Library/Application Support/inspect` on macOS, and `%LOCALAPPDATA%\inspect` on Windows; Linux honors an absolute `XDG_DATA_HOME`). It contains `data.db` and `performance-metrics/`. Set `INSPECTOR_DATA_DIR` or pass `-data-dir` to choose another root; use `INSPECTOR_DB` / `-db` and `INSPECTOR_METRICS_DIR` / `-metrics-dir` to override either store independently. Cluster credentials are not encrypted at rest by the application. Protect the database, sidecar files and backups with operating-system permissions and storage encryption as appropriate. The web UI does not provide application-level login or authorization; keep the listener on localhost or put remote access behind a trusted authentication and TLS boundary.
