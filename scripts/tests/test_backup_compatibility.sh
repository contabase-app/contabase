#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"

# Keep the subprocess status independent of the JSON evidence. Even a
# complete event stream cannot compensate for a failed go test process.
test_log="$(mktemp "${TMPDIR:-/tmp}/contabase-backup-compat-tests.XXXXXX")"
trap 'rm -f "$test_log"' EXIT
if ! TZ=UTC go test ./cmd/server -run '^TestBackupCompatibility' -count=1 -json \
    -timeout="${BACKUP_COMPAT_TEST_TIMEOUT:-15m}" > "$test_log"; then
  echo "backup compatibility gate: historical compatibility tests failed" >&2
  node scripts/tests/verify_backup_compatibility.mjs < "$test_log" || true
  exit 1
fi
node scripts/tests/verify_backup_compatibility.mjs < "$test_log"
