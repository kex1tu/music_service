#!/usr/bin/env bash
# Music Service verification runner. Run with bash scripts/verify.sh.
# Full logs are private temporary files. No deployment or production services.
set -euo pipefail
usage() {
  cat <<'HELP'
Usage: bash scripts/verify.sh MODE [--base REF] [--group GROUP]
  quick     Frontend typecheck, lint, Vitest, API types (dependencies installed)
  docs      Documentation / OpenAPI and diff whitespace checks
  baseline  Existing full build, Go tests, browser tests, API types, secret scan
  full      baseline + required audit, radar and axe accessibility test files
For baseline/full, --base is mandatory (e.g. origin/develop before integration).
Optional --group after --base: static, backend, race (Sandbox/SafeFS), race_shards (Go Race), build, api, browser, legacy.
A group is partial verification, never baseline/full acceptance.
Browser/API groups require installed frontend dependencies; legacy also requires
a production binary built from the same checkout.
Use a fresh isolated checkout with no real media, database or credentials.
Install the pinned frontend toolchain, Go, FFmpeg, Playwright browser and
Gitleaks >= 8.19 separately. The production build installs frontend packages.
New untracked files must be staged before baseline/full secret scanning.
Baseline/full reject failed, skipped, flaky or empty Playwright runs; full also checks discovery.
Acceptance still requires review of coverage.
HELP
}
mode=${1:-}; if [[ "$mode" == -h || "$mode" == --help ]]; then usage; exit 0; fi
case "$mode" in quick|docs|baseline|full) ;; *) usage >&2; exit 2;; esac
shift
base_ref=''
group=all
if (( $# )); then
  if [[ $# -lt 2 || $1 != --base || -z $2 ]]; then usage >&2; exit 2; fi
  base_ref=$2
  shift 2
fi
if (( $# )); then
  if [[ $# != 2 || $1 != --group || ( "$mode" != baseline && "$mode" != full ) ]]; then usage >&2; exit 2; fi
  case "$2" in static|backend|race|race_shards|build|api|browser|legacy) group=$2;; *) usage >&2; exit 2;; esac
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
metrics_file=${VERIFY_METRICS_FILE:-}
if [[ -n "$metrics_file" ]]; then
  command -v python3 >/dev/null || { echo 'Metrics require python3' >&2; exit 2; }
  [[ ! -e "$metrics_file" ]] || { echo 'Metrics output already exists; choose a fresh path' >&2; exit 2; }
  (umask 077; : >"$logs/stages.tsv")
fi
# GNU date is available on GitHub's Ubuntu runners; avoid spawning Python for every stage.
metric_now() { date +%s%N; }
metric_record() {
  [[ -n "$metrics_file" ]] || return 0
  local name=$1 status=$2 start=$3 end
  end=$(metric_now) || return
  printf '%s\t%s\t%s\n' "$name" "$status" "$((end - start))" >>"$logs/stages.tsv"
}
# JSON mode is opt-in. Preserve flags, exit status, and old text diagnostics.
measured_go() {
  local name=$1; shift
  if [[ -z "$metrics_file" ]]; then go test "$@"; return; fi
  local event_file="$logs/$name.jsonl" rc=0 decode_rc=0
  local -a list_flags=()
  if [[ "$name" == go-race ]]; then list_flags=(-race); fi
  (umask 077; : >"$event_file") || return
  go test -json "$@" >"$event_file" || rc=$?
  python3 scripts/ci_metrics.py decode "$event_file" || decode_rc=$?
  # List the same package scope after the run, without executing tests again.
  (umask 077; go list "${list_flags[@]}" ./... >"$logs/$name.packages") || decode_rc=1
  if (( rc != 0 )); then return "$rc"; fi
  return "$decode_rc"
}
playwright_check() {
  local report="$logs/playwright.json" integration_report="$logs/playwright-integration.json" stats="$logs/playwright.stats" rc=0 stats_rc=0
  # The real-backend specs run the production router and embedded React build.
  # Build from this checkout so a stale local binary cannot satisfy the gate.
  need go || { echo 'Go is required for real-backend Playwright tests'; return 1; }
  pnpm --dir frontend build || return
  PLAYWRIGHT_INTEGRATION_BINARY="$logs/music-manager-integration"
  CGO_ENABLED=0 go build -tags production -o "$PLAYWRIGHT_INTEGRATION_BINARY" ./cmd/server || return
  PLAYWRIGHT_STAGING_SEED_BINARY="$logs/kex36-fixture"
  CGO_ENABLED=0 go build -tags kex36fixture -o "$PLAYWRIGHT_STAGING_SEED_BINARY" ./scripts/kex36-fixture || return
  export PLAYWRIGHT_INTEGRATION_BINARY
  export PLAYWRIGHT_STAGING_SEED_BINARY
  # Only the numeric counters are published; the JSON report remains private.
  (umask 077; : >"$report"; : >"$integration_report"; : >"$stats") || return
  PLAYWRIGHT_JSON_OUTPUT_FILE="$report" pnpm --dir frontend test:e2e --forbid-only --reporter=line,json || rc=$?
  PLAYWRIGHT_JSON_OUTPUT_FILE="$integration_report" pnpm --dir frontend exec playwright test -c real-backend.playwright.config.ts --forbid-only --reporter=line,json || rc=$?
  node - "$report" "$integration_report" >"$stats" <<'JS' || stats_rc=$?
const fs = require('node:fs');
try {
  const keys = ['expected', 'unexpected', 'skipped', 'flaky'];
  const total = Object.fromEntries(keys.map(key => [key, 0]));
  for (const file of process.argv.slice(2)) {
    const { stats } = JSON.parse(fs.readFileSync(file, 'utf8'));
    if (!stats || !keys.every(key => Number.isSafeInteger(stats[key]) && stats[key] >= 0)) {
      throw new Error('invalid counters in ' + file);
    }
    if (stats.expected === 0) throw new Error('no Playwright tests executed in ' + file);
    for (const key of keys) total[key] += stats[key];
  }
  const { expected, unexpected, skipped, flaky } = total;
  console.log(`Playwright: passed=${expected}, failed=${unexpected}, skipped=${skipped}, flaky=${flaky}`);
  if (expected === 0 || skipped !== 0 || unexpected !== 0 || flaky !== 0) {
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

summary() {
  if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then printf '%s\n' "$1" >> "$GITHUB_STEP_SUMMARY"; fi
}
verification_label=$mode
if [[ "$group" != all ]]; then verification_label="$mode group=$group (partial)"; fi
summary "## Verification: $verification_label"
summary '| Check | Result |'
summary '| --- | --- |'
run() {
  local name=$1; shift
  local file="$logs/$name.log" rc start=0 status
  if [[ -n "$metrics_file" ]]; then start=$(metric_now); fi
  # Keep logs private without changing the umask inherited by tests/builds.
  (umask 077; : >"$file")
  if "$@" >"$file" 2>&1; then
    status=PASS
    printf 'PASS  %s\n' "$name"; passed=$((passed + 1))
    summary "| $name | PASS |"
  else
    rc=$?; status=FAIL; printf 'FAIL  %s (exit %s; %s)\n' "$name" "$rc" "$file"; failed=$((failed + 1))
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
  metric_record "$name" "$status" "$start"
}
blocked() { if [[ -n "$metrics_file" ]]; then printf '%s\tBLOCK\t0\n' "$1" >>"$logs/stages.tsv"; fi; printf 'BLOCK %s: %s\n' "$1" "$2"; failed=$((failed + 1)); summary "| $1 | BLOCK |"; }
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
  require_spec frontend/tests/real-backend.spec.ts || result=1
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
# Single canonical inventory, shared by local full verification and CI groups.
# Keep the original sequential order for local baseline/full.
stage_group() {
  case "$1" in
    diff-check|secrets|go-vet|doccheck) echo static;;
    go-tests) echo backend;;
    sandbox-tests) echo race;;
    go-race) echo race_shards;;
    production-build) echo build;;
    api-types) echo api;;
    full-test-prerequisites|existing-browser-prerequisites|playwright) echo browser;;
    legacy-duplicates) echo legacy;;
    *) return 2;;
  esac
}
run_full_stage() {
  local name=$1
  case "$name" in
    diff-check) run "$name" diff_check;;
    secrets) if need gitleaks; then run "$name" secret_scan; else blocked "$name" 'Gitleaks >= 8.19 is not installed'; fi;;
    go-tests|go-vet|sandbox-tests|go-race|doccheck)
      if ! need go; then blocked "$name" 'Go is not installed'; return; fi
      case "$name" in
        go-tests) run "$name" measured_go go-tests -v ./...;;
        go-vet) run "$name" go vet ./...;;
        sandbox-tests) run "$name" go test -race -v ./internal/core/sandbox ./internal/core/safefs;;
        go-race) run "$name" measured_go go-race -race -count=1 ./...;;
        doccheck) run "$name" doccheck;;
      esac;;
    production-build|legacy-duplicates)
      if ! need go || ! need pnpm; then blocked "$name" 'Go and pnpm are required'; return; fi
      if [[ "$name" == production-build ]]; then
        # Includes typecheck, lint, Vitest, Vite, asset/route checks and Go build.
        run "$name" bash scripts/build-production.sh
      else
        run "$name" bash scripts/test-legacy-duplicates.sh
      fi;;
    api-types|full-test-prerequisites|existing-browser-prerequisites|playwright)
      if ! need pnpm; then blocked "$name" 'pnpm is not installed'; return; fi
      case "$name" in
        api-types) run "$name" api_types;;
        full-test-prerequisites) run "$name" require_full_specs;;
        existing-browser-prerequisites) run "$name" bash -c 'test -f frontend/tests/navigation.spec.ts && test -f frontend/tests/library.spec.ts && test -f frontend/tests/components.spec.ts';;
        playwright)
          run "$name" playwright_check
          if [[ -s "$logs/playwright.stats" ]]; then
            cat "$logs/playwright.stats"
            summary "| Playwright counts | $(cat "$logs/playwright.stats") |"
          fi;;
      esac;;
    *) echo "Unknown verification stage: $name" >&2; exit 2;;
  esac
}
case "$mode" in
  quick)
    run diff-check diff_check
    if need pnpm; then
      run typecheck pnpm --dir frontend typecheck
      run lint pnpm --dir frontend lint
      run vitest pnpm --dir frontend test
      run api-types api_types
    else blocked frontend 'pnpm is not installed'; fi
    ;;
  docs)
    run diff-check diff_check
    if need go; then run doccheck doccheck; else blocked doccheck 'Go is not installed'; fi
    ;;
  baseline|full)
    stages=(diff-check secrets go-tests go-vet sandbox-tests go-race doccheck production-build api-types)
    if [[ "$mode" == full ]]; then stages+=(full-test-prerequisites); fi
    stages+=(existing-browser-prerequisites playwright legacy-duplicates)
    selected=0
    for stage in "${stages[@]}"; do
      owner=$(stage_group "$stage") || exit 2
      if [[ "$group" == all || "$group" == "$owner" ]]; then
        selected=$((selected + 1))
        run_full_stage "$stage"
      fi
    done
    if (( selected == 0 || passed + failed != selected )); then
      echo 'ERROR: verification stage inventory mismatch' >&2; exit 2
    fi
    ;;
esac
printf 'RESULT %s: %d passed, %d failed/blocked\n' "$verification_label" "$passed" "$failed"
summary ""
summary "Result: $passed passed, $failed failed/blocked."
if [[ "$mode" == baseline ]]; then
  echo 'Baseline is not full coverage: audit/radar/axe prerequisites are enforced only in full mode.'
  summary 'Baseline is not full coverage: audit/radar/axe prerequisites are enforced only in full mode.'
fi
if [[ "$mode" == full || "$mode" == baseline ]]; then echo 'go vet is general static analysis, not a proof of PathSandbox coverage; review remains mandatory.'; fi
if [[ -n "$metrics_file" ]]; then
  metrics_rc=0
  python3 scripts/ci_metrics.py report --stages "$logs/stages.tsv" --logs "$logs" \
    --out "$metrics_file" --commit "$(git rev-parse HEAD)" --mode "$mode" --group "$group" \
    --go-cache "${VERIFY_GO_CACHE_HIT:-unknown}" --pnpm-cache "${VERIFY_PNPM_CACHE_HIT:-unknown}" \
    >"$logs/metrics-summary.md" || metrics_rc=$?
  if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then cat "$logs/metrics-summary.md" >>"$GITHUB_STEP_SUMMARY"; fi
  if (( metrics_rc != 0 )); then
    echo 'FAIL  metrics (diagnostics incomplete)' >&2
    exit 1
  fi
fi
(( failed == 0 ))
