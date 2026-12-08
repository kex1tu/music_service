#!/usr/bin/env bash
# Print only an immutable ancestor SHA for verify.sh. Never silently scan an empty range.
set -euo pipefail
if (( $# != 3 )); then
  echo 'Usage: resolve-ci-base.sh EVENT REF_NAME EVENT_OR_MANUAL_BASE_SHA' >&2
  exit 2
fi
event=$1
ref_name=$2
candidate=$3
fail() { printf 'CI base: %s\n' "$1" >&2; exit 2; }
head=$(git rev-parse --verify HEAD) || fail 'HEAD is missing'
case "$event" in
  pull_request|push)
    [[ -n "$candidate" ]] || fail 'event did not supply a base SHA'
    ;;
  workflow_dispatch)
    if [[ -z "$candidate" ]]; then
      case "$ref_name" in
        develop|main) candidate=$(git rev-parse --verify HEAD^) || fail 'specify base_sha for a root commit' ;;
        *) candidate=$(git merge-base HEAD refs/remotes/origin/develop) || fail 'cannot resolve origin/develop; specify base_sha' ;;
      esac
    fi
    ;;
  *) fail 'unsupported event' ;;
esac
[[ "$candidate" =~ ^[0-9a-fA-F]{40}$ ]] || fail 'expected a full SHA-1 commit ID'
base=$(git rev-parse --verify --end-of-options "$candidate^{commit}") || fail 'base commit is missing; use a full checkout'
[[ "$base" != "$head" ]] || fail 'empty comparison range; specify an earlier base_sha'
git merge-base --is-ancestor "$base" "$head" || fail 'base is not an ancestor (e.g. force push); resolve the history and run CI explicitly'
printf '%s\n' "$base"
