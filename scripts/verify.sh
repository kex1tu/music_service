#!/usr/bin/env bash
# Music Service verification runner. Run with bash scripts/verify.sh.
# Full logs are private temporary files. No deployment or production services.
set -euo pipefail
usage() {
  cat <<'HELP'
Usage: bash scripts/verify.sh MODE [--base REF]
  quick     Frontend typecheck, lint, Vitest, API types (dependencies installed)
  docs      Documentation / OpenAPI and diff whitespace checks
  baseline  Existing full build, Go tests, browser tests, API types, secret scan
  full      baseline + required audit, radar and axe accessibility tests
For baseline/full, --base is mandatory (e.g. origin/develop before integration).
Use a fresh isolated checkout with no real media, database or credentials.
Install the pinned frontend toolchain, Go, FFmpeg, Playwright browser and
Gitleaks >= 8.19 separately. The production build installs frontend packages.
New untracked files must be staged before baseline/full secret scanning.
Baseline/full reject skipped or empty Playwright runs; full also checks discovery.
Acceptance still requires review of coverage.
HELP
}
mode=${1:-}; if [[ "$mode" == -h || "$mode" == --help ]]; then usage; exit 0; fi
case "$mode" in quick|docs|baseline|full) ;; *) usage >&2; exit 2;; esac
shift
base_ref=''
if (( $# )); then
  if [[ $# != 2 || $1 != --base || -z $2 ]]; then usage >&2; exit 2; fi
  base_ref=$2
fi
if [[ "$mode" == baseline || "$mode" == full ]] && [[ -z "$base_ref" ]]; then
  echo 'ERROR: baseline/full requires --base REF' >&2; exit 2
fi
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
if ! git rev-parse --is-inside-work-tree >/dev/null 2>&1 || [[ ! -f frontend/package.json || ! -f scripts/build-production.sh ]]; then
  echo 'ERROR: place this script in scripts/ in the Music Service checkout' >&2; exit 2
fi
base=''
if [[ -n "$base_ref" ]]; then
  base_commit=$(git rev-parse --verify --end-of-options "${base_ref}^{commit}") || exit 2
  base=$(git merge-base "$base_commit" HEAD) || exit 2
fi
logs=$(umask 077; mktemp -d "${TMPDIR:-/tmp}/music-verify.XXXXXXXX")
printf 'Logs: %s\n' "$logs"
passed=0; failed=0
summary() {
  if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then printf '%s\n' "$1" >> "$GITHUB_STEP_SUMMARY"; fi
}
summary "## Verification: $mode"
summary '| Check | Result |'
summary '| --- | --- |'
run() {
  local name=$1; shift
  local file="$logs/$name.log" rc
  # Keep logs private without changing the umask inherited by tests/builds.
  (umask 077; : >"$file")
  if "$@" >"$file" 2>&1; then
    printf 'PASS  %s\n' "$name"; passed=$((passed + 1))
    summary "| $name | PASS |"
  else
    rc=$?; printf 'FAIL  %s (exit %s; %s)\n' "$name" "$rc" "$file"; failed=$((failed + 1))
    summary "| $name | FAIL ($rc) |"
    # Scanner logs are redacted; never echo their content automatically.
    case "$name" in
      secrets) ;;
      go-tests|go-race|sandbox-tests|doccheck)
        # Go's verbose output may end with unrelated passing packages.
        # Keep failure markers and nearby diagnostics, with bounded output.
        if ! grep -E -B 12 -A 8 '(^[[:space:]]*--- FAIL:|^FAIL[[:space:]]|^panic:|^fatal error:|^WARNING: DATA RACE)' "$file" |
          awk 'NR <= 200 {print} NR == 201 {print "[additional failure context omitted]"}'; then
          tail -n 25 "$file"
        fi
        ;;
      playwright)
        # The line reporter prints failures before later successful tests.
        # Retain bounded diagnostic context without publishing the JSON report.
        if ! grep -E -B 3 -A 35 '(^[[:space:]]*[0-9]+\) |Error:|TimeoutError:|Test timeout|AssertionError:)' "$file" |
          awk 'NR <= 240 {print} NR == 241 {print "[additional failure context omitted]"}'; then
          :
        fi
        tail -n 25 "$file"
        ;;
      *) tail -n 25 "$file" ;;
    esac
  fi
}
blocked() { printf 'BLOCK %s: %s\n' "$1" "$2"; failed=$((failed + 1)); summary "| $1 | BLOCK |"; }
need() { command -v "$1" >/dev/null 2>&1; }
diff_check() {
  git diff --check && git diff --cached --check || return
  if [[ -n "$base" ]]; then git diff --check "$base" HEAD; fi
}
doccheck() {
  local changed
  if [[ -n "$base" ]]; then
    changed=$( { git diff --name-only "$base" HEAD && git diff --cached --name-only && git diff --name-only; } | sort -u ) || return
    DOCS_CHANGED_PATHS="$changed" go test -v ./internal/doccheck ./internal/api -run 'TestDocumentation|TestOpenAPI'
  else
    go test -v ./internal/doccheck ./internal/api -run 'TestDocumentation|TestOpenAPI'
  fi
}
api_types() {
  local output="$logs/openapi.generated.ts" tracked=frontend/src/shared/api/generated/openapi.ts
  # Output goes outside the checkout: never overwrite the existing generated file.
  pnpm --dir frontend exec openapi-typescript ../docs/api/openapi/openapi.yaml -o "$output" || return
  if ! cmp -s "$tracked" "$output"; then
    printf 'Generated types differ; run pnpm --dir frontend generate:api and review the diff.\n'
    # Bound diagnostics, retaining the nonzero gate even when diff/head exits nonzero.
    diff -u --label "$tracked" --label generated "$tracked" "$output" | head -n 160 || true
    return 1
  fi
}
secret_scan() {
  local untracked
  untracked=$(git ls-files --others --exclude-standard) || return
  if [[ -n "$untracked" ]]; then
    echo 'Untracked files exist; stage intended files before scanning.'; return 2
  fi
  # Scan committed changes, index and unstaged changes independently; pipefail
  # ensures a Git failure cannot be reported as a successful scan.
  local result=0
  git diff --no-ext-diff --no-textconv --unified=0 "$base" HEAD | gitleaks stdin --redact=100 --no-banner --no-color || result=1
  git diff --cached --no-ext-diff --no-textconv --unified=0 HEAD | gitleaks stdin --redact=100 --no-banner --no-color || result=1
  git diff --no-ext-diff --no-textconv --unified=0 | gitleaks stdin --redact=100 --no-banner --no-color || result=1
  return "$result"
}
require_spec() { [[ -f "$1" ]] || { printf 'Missing required test: %s\n' "$1"; return 1; }; }
require_full_specs() {
  local result=0 listed spec
  require_spec frontend/tests/audit.spec.ts || result=1
  require_spec frontend/tests/radar.spec.ts || result=1
  require_spec frontend/tests/accessibility.spec.ts || result=1
  if ! node -e 'const p=require("./frontend/package.json"); if(!p.devDependencies?.["@axe-core/playwright"]) process.exit(1)'; then
    echo "Missing required dependency: @axe-core/playwright"; result=1
  fi
  if (( result != 0 )); then return "$result"; fi
  if ! listed=$(pnpm --dir frontend exec playwright test --list); then
    echo 'Could not list Playwright tests'; return 1
  fi
  for spec in audit radar accessibility; do
    if ! grep -Eq "(^|[[:space:]])${spec}\\.spec\\.ts:[0-9]+" <<<"$listed"; then
      printf 'Required test is not discovered by Playwright: %s.spec.ts\n' "$spec"
      result=1
    fi
  done
  return "$result"
}
# Validate the actual execution report, not just discovery or the runner's exit
# code: Playwright can exit zero even when tests were skipped or marked fixme.
playwright_check() {
  local report="$logs/playwright.json" stats="$logs/playwright.stats" rc=0 stats_rc=0
  # Only the numeric counters are published; the JSON report remains private.
  (umask 077; : >"$report"; : >"$stats") || return
  PLAYWRIGHT_JSON_OUTPUT_FILE="$report" pnpm --dir frontend test:e2e --forbid-only --reporter=line,json || rc=$?
  node - "$report" >"$stats" <<'JS' || stats_rc=$?
const fs = require('node:fs');
try {
  const { stats } = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
  const keys = ['expected', 'unexpected', 'skipped', 'flaky'];
  if (!stats || !keys.every(key => Number.isSafeInteger(stats[key]) && stats[key] >= 0)) {
    throw new Error('invalid counters');
  }
  const { expected, unexpected, skipped, flaky } = stats;
  console.log(`Playwright: passed=${expected}, failed=${unexpected}, skipped=${skipped}, flaky=${flaky}`);
  if (expected + unexpected + flaky === 0 || skipped !== 0 || unexpected !== 0) {
    process.exitCode = 1;
  }
} catch {
  console.log('Playwright: missing or invalid execution report');
  process.exitCode = 1;
}
JS
  cat "$stats"
  if (( rc != 0 )); then return "$rc"; fi
  return "$stats_rc"
}
run diff-check diff_check
case "$mode" in
  quick)
    if need pnpm; then
      run typecheck pnpm --dir frontend typecheck
      run lint pnpm --dir frontend lint
      run vitest pnpm --dir frontend test
      run api-types api_types
    else blocked frontend 'pnpm is not installed'; fi
    ;;
  docs)
    if need go; then run doccheck doccheck; else blocked doccheck 'Go is not installed'; fi
    ;;
  baseline|full)
    if need gitleaks; then run secrets secret_scan; else blocked secrets 'Gitleaks >= 8.19 is not installed'; fi
    if need go; then
      run go-tests go test -v ./...
      run go-vet go vet ./...
      run sandbox-tests go test -race -v ./internal/core/sandbox ./internal/core/safefs
      run go-race go test -race -count=1 ./...
      run doccheck doccheck
    else blocked go 'Go is not installed'; fi
    if need go && need pnpm; then
      # This existing script handles typecheck, ESLint, Vitest, Vite, asset
      # verification, production route tests and the tagged static Go build.
      run production-build bash scripts/build-production.sh
      run api-types api_types
      if [[ "$mode" == full ]]; then run full-test-prerequisites require_full_specs; fi
      run existing-browser-prerequisites bash -c 'test -f frontend/tests/navigation.spec.ts && test -f frontend/tests/library.spec.ts && test -f frontend/tests/components.spec.ts'
      # Entire existing suite includes the 11-width tests. No test filter that
      # could silently omit audit/radar once those suites have been added.
      run playwright playwright_check
      if [[ -s "$logs/playwright.stats" ]]; then
        cat "$logs/playwright.stats"
        summary "| Playwright counts | $(cat "$logs/playwright.stats") |"
      fi
      run legacy-duplicates bash scripts/test-legacy-duplicates.sh
    else blocked frontend 'Go and pnpm are required'; fi
    ;;
esac
printf 'RESULT %s: %d passed, %d failed/blocked\n' "$mode" "$passed" "$failed"
summary ""
summary "Result: $passed passed, $failed failed/blocked."
if [[ "$mode" == baseline ]]; then
  echo 'Baseline is not full coverage: audit/radar/axe prerequisites are enforced only in full mode.'
  summary 'Baseline is not full coverage: audit/radar/axe prerequisites are enforced only in full mode.'
fi
if [[ "$mode" == full || "$mode" == baseline ]]; then echo 'go vet is general static analysis, not a proof of PathSandbox coverage; review remains mandatory.'; fi
(( failed == 0 ))
