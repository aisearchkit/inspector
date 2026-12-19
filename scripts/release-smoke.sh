#!/usr/bin/env bash
set -euo pipefail

binary=${1:-./inspect}
expected_version=${2:-1.3.0}
binary=$(cd "$(dirname "$binary")" && pwd)/$(basename "$binary")
work=$(mktemp -d)
pid=''
cleanup() {
  if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  rm -rf "$work"
}
trap cleanup EXIT

port=$(python3 - <<'PY'
import socket
s=socket.socket(); s.bind(('127.0.0.1', 0)); print(s.getsockname()[1]); s.close()
PY
)
INSPECTOR_DB="$work/data.db" INSPECTOR_METRICS_DIR="$work/metrics" "$binary" \
  -listen "127.0.0.1:${port}" -db "$work/data.db" -metrics-dir "$work/metrics" \
  >"$work/server.log" 2>&1 &
pid=$!
base="http://127.0.0.1:${port}"
for _ in $(seq 1 80); do
  if curl --fail --silent "$base/api/health" >"$work/health.json"; then break; fi
  if ! kill -0 "$pid" 2>/dev/null; then cat "$work/server.log"; exit 1; fi
  sleep 0.25
done
python3 - "$work/health.json" "$expected_version" <<'PY'
import json,sys
body=json.load(open(sys.argv[1]))
assert body.get('status') == 'ok', body
assert body.get('version') == sys.argv[2], body
PY
curl --fail --silent "$base/api/clusters" >"$work/clusters.json"
curl --fail --silent "$base/api/diagnostics/knowledge-base" >"$work/diagnostics.json"
curl --fail --silent "$base/" >"$work/index.html"
grep -qi '<html' "$work/index.html"
python3 - "$work/data.db" <<'PY'
import os,sqlite3,stat,sys
p=sys.argv[1]
assert os.path.isfile(p), 'database was not created'
mode=stat.S_IMODE(os.stat(p).st_mode)
assert mode == 0o600, oct(mode)
db=sqlite3.connect(p)
assert db.execute('PRAGMA integrity_check').fetchone()[0] == 'ok'
for table in ('clusters','inspections','diagnostic_runs','operation_audit'):
    assert db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name=?",(table,)).fetchone(), table
PY
kill "$pid"
wait "$pid" || true
pid=''
printf 'release smoke passed: %s (%s)\n' "$binary" "$expected_version"
