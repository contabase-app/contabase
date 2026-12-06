#!/usr/bin/env bash
# Fixture suite for the public workflow platform guard.
#
# TEST-ONLY. Creates synthetic workflow files under a temporary directory and
# runs .github/scripts/check-workflow-platform-guards.sh against them. It never
# calls GitHub, Gitea, GHCR or any network endpoint.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
CHECKER="$ROOT/.github/scripts/check-workflow-platform-guards.sh"

if [[ ! -x "$CHECKER" ]]; then
  echo "FAIL: guard checker is missing or not executable: $CHECKER" >&2
  exit 1
fi

WORK="$(mktemp -d "${TMPDIR:-/tmp}/contabase-workflow-guards.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

PASS=0
FAIL=0

pass() { printf 'PASS: %s\n' "$1"; PASS=$((PASS + 1)); }
fail() { printf 'FAIL: %s\n' "$1"; FAIL=$((FAIL + 1)); }

new_workflow_dir() {
  local name="$1"
  local dir="$WORK/$name/.github/workflows"
  mkdir -p "$dir"
  printf '%s\n' "$dir"
}

expect_status() {
  local id="$1" desc="$2" expected="$3" root="$4"
  local status=0 output
  output="$("$CHECKER" "$root" 2>&1)" || status=$?
  if [[ "$status" == "$expected" ]]; then
    pass "$id $desc"
  else
    fail "$id $desc"
    printf '      expected status=%s got=%s\n' "$expected" "$status"
    [[ -n "$output" ]] && printf '      %s\n' "${output//$'\n'/$'\n'      }"
  fi
}

# G01: the real repository must pass.
expect_status G01 'repository workflows satisfy the guard contract' 0 "$ROOT"

# G02: canonical conjunction, including a publication action, passes.
g02_dir="$(new_workflow_dir canonical)"
cat > "$g02_dir/release.yml" <<'YAML'
name: Canonical guard
on:
  push:
jobs:
  publish:
    if: github.server_url == 'https://github.com' && github.repository == 'contabase-app/contabase'
    runs-on: ubuntu-latest
    steps:
      - uses: softprops/action-gh-release@3bb12739c298aeb8a4eeaf626c5b8d85266b0e65
YAML
expect_status G02 'canonical guard with publication action passes' 0 "$WORK/canonical"

# G03: missing condition fails.
g03_dir="$(new_workflow_dir missing)"
cat > "$g03_dir/release.yml" <<'YAML'
name: Missing guard
on:
  push:
jobs:
  publish:
    runs-on: ubuntu-latest
    steps:
      - run: echo publish
YAML
expect_status G03 'missing job guard fails' 1 "$WORK/missing"

# G04: server-url-only guard fails.
g04_dir="$(new_workflow_dir server-only)"
cat > "$g04_dir/release.yml" <<'YAML'
name: Server only
on:
  push:
jobs:
  publish:
    if: github.server_url == 'https://github.com'
    runs-on: ubuntu-latest
    steps:
      - run: echo publish
YAML
expect_status G04 'server-url-only guard fails' 1 "$WORK/server-only"

# G05: repository-only guard fails.
g05_dir="$(new_workflow_dir repo-only)"
cat > "$g05_dir/release.yml" <<'YAML'
name: Repository only
on:
  push:
jobs:
  publish:
    if: github.repository == 'contabase-app/contabase'
    runs-on: ubuntu-latest
    steps:
      - run: echo publish
YAML
expect_status G05 'repository-only guard fails' 1 "$WORK/repo-only"

# G06: disjunction is rejected even with both predicates.
g06_dir="$(new_workflow_dir disjunction)"
cat > "$g06_dir/release.yml" <<'YAML'
name: Disjunction
on:
  push:
jobs:
  publish:
    if: github.server_url == 'https://github.com' || github.repository == 'contabase-app/contabase'
    runs-on: ubuntu-latest
    steps:
      - run: echo publish
YAML
expect_status G06 'disjunctive guard fails' 1 "$WORK/disjunction"

# G07: additional conjunction before the canonical guard passes.
g07_dir="$(new_workflow_dir extra-and)"
cat > "$g07_dir/release.yml" <<'YAML'
name: Extra conjunction
on:
  workflow_dispatch:
jobs:
  publish:
    if: needs.prepare.outputs.publish_image == 'true' && github.server_url == 'https://github.com' && github.repository == 'contabase-app/contabase'
    runs-on: ubuntu-latest
    steps:
      - run: echo publish
YAML
expect_status G07 'additional conjunction guard passes' 0 "$WORK/extra-and"

# G08: malformed YAML fails closed.
g08_dir="$(new_workflow_dir malformed)"
printf 'name: Malformed\njobs: [unterminated\n' > "$g08_dir/release.yml"
expect_status G08 'malformed YAML fails closed' 1 "$WORK/malformed"

# G09: workflow without jobs fails closed.
g09_dir="$(new_workflow_dir no-jobs)"
printf 'name: No jobs\njobs: {}\n' > "$g09_dir/release.yml"
expect_status G09 'workflow without jobs fails closed' 1 "$WORK/no-jobs"

# G10: one unguarded job in an otherwise guarded workflow fails.
g10_dir="$(new_workflow_dir mixed)"
cat > "$g10_dir/release.yml" <<'YAML'
name: Mixed
on:
  push:
jobs:
  publish:
    if: github.server_url == 'https://github.com' && github.repository == 'contabase-app/contabase'
    runs-on: ubuntu-latest
    steps:
      - run: echo publish
  helper:
    runs-on: ubuntu-latest
    steps:
      - run: echo helper
YAML
expect_status G10 'unguarded helper job fails' 1 "$WORK/mixed"

# G11: .yaml extension is scanned.
g11_dir="$(new_workflow_dir yaml-extension)"
cat > "$g11_dir/release.yaml" <<'YAML'
name: YAML extension
on:
  push:
jobs:
  publish:
    runs-on: ubuntu-latest
    steps:
      - run: echo publish
YAML
expect_status G11 '.yaml workflow is scanned' 1 "$WORK/yaml-extension"

# G12: negation is rejected even when both predicates are present.
g12_dir="$(new_workflow_dir negation)"
cat > "$g12_dir/release.yml" <<'YAML'
name: Negation
on:
  push:
jobs:
  publish:
    if: "github.server_url == 'https://github.com' && github.repository == 'contabase-app/contabase' && !cancelled()"
    runs-on: ubuntu-latest
    steps:
      - run: echo publish
YAML
expect_status G12 'negated guard fails' 1 "$WORK/negation"

printf '\n=== Result: %d passed, %d failed ===\n' "$PASS" "$FAIL"

if (( FAIL > 0 )); then
  exit 1
fi
printf '%s\n' 'workflow platform guard fixtures: PASS'
