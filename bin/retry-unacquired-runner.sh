#!/usr/bin/env bash
# Retry a Cross-Platform CI run whose hosted job never acquired a runner.
#
# GitHub occasionally cancels a queued macOS arm64 job after ~15 minutes when
# capacity is constrained ("The job was not acquired by Runner of type hosted
# even after multiple attempts"). No step runs, yet the run is marked failed and
# the required check blocks merges and auto-merge.
#
# This script re-runs only those never-started jobs, and only when:
#   - the run failed (a full manual cancellation is left alone),
#   - no job actually failed (real test or build failures are never retried),
#   - no cancelled job had a runner or executed steps (timeouts stay red),
#   - the run is not superseded by a newer commit on its PR or branch,
#   - the attempt budget has not been exhausted.
#
# Usage: bin/retry-unacquired-runner.sh <run-id>
# Environment: GH_TOKEN, REPO (owner/name); optional MAX_ATTEMPTS (default 4),
# POLL_INTERVAL seconds (default 15), ATTEMPT_TIMEOUT seconds (default 1200).
set -euo pipefail

run_id="${1:-}"
if [ -z "$run_id" ]; then
  echo "usage: $0 <run-id>" >&2
  exit 2
fi
: "${REPO:?REPO is required}"
: "${GH_TOKEN:?GH_TOKEN is required}"

max_attempts="${MAX_ATTEMPTS:-4}"
poll_interval="${POLL_INTERVAL:-15}"
attempt_timeout="${ATTEMPT_TIMEOUT:-1200}"
base="repos/$REPO/actions/runs/$run_id"

run_field() {
  gh api "$base" --jq "$1"
}

jobs_filter() {
  gh api "$base/jobs?per_page=100" --jq "$1"
}

while :; do
  status=$(run_field .status)
  conclusion=$(run_field '.conclusion // ""')
  attempt=$(run_field .run_attempt)
  echo "run $run_id: status=$status conclusion=$conclusion attempt=$attempt"

  if [ "$status" != "completed" ]; then
    sleep "$poll_interval"
    continue
  fi

  if [ "$conclusion" = "success" ]; then
    echo "run succeeded; nothing to do"
    exit 0
  fi
  if [ "$conclusion" != "failure" ]; then
    echo "run conclusion is '$conclusion', not an acquisition failure; leaving it alone"
    exit 0
  fi

  # A newer commit on the same PR or branch already superseded this run.
  event=$(run_field .event)
  head_sha=$(run_field .head_sha)
  case "$event" in
    pull_request)
      pr_number=$(run_field '.pull_requests[0].number // empty')
      if [ -n "$pr_number" ]; then
        current=$(gh api "repos/$REPO/pulls/$pr_number" --jq .head.sha 2>/dev/null || true)
        if [ -n "$current" ] && [ "$current" != "$head_sha" ]; then
          echo "PR #$pr_number moved ($head_sha -> $current); superseded run is not retried"
          exit 0
        fi
      fi
      ;;
    push)
      branch=$(run_field '.head_branch // empty')
      if [ -n "$branch" ] && [ "$branch" != "null" ]; then
        current=$(gh api "repos/$REPO/git/ref/heads/$branch" --jq .object.sha 2>/dev/null || true)
        if [ -n "$current" ] && [ "$current" != "$head_sha" ]; then
          echo "branch $branch moved ($head_sha -> $current); superseded run is not retried"
          exit 0
        fi
      fi
      ;;
  esac

  if [ "$(jobs_filter '[.jobs[] | select(.conclusion == "failure")] | length')" -gt 0 ]; then
    echo "run has genuinely failed jobs; not retrying"
    exit 0
  fi
  if [ "$(jobs_filter '[.jobs[] | select(.conclusion == "cancelled" and (((.runner_name // "") != "") or (((.steps // []) | length) > 0)))] | length')" -gt 0 ]; then
    echo "a cancelled job had a runner or executed steps; not an acquisition failure"
    exit 0
  fi

  unacquired=$(jobs_filter '[.jobs[] | select(.conclusion == "cancelled" and ((.runner_name // "") == "") and (((.steps // []) | length) == 0)) | .name] | join(", ")')
  if [ -z "$unacquired" ]; then
    echo "no hosted job was cancelled before starting; nothing to retry"
    exit 0
  fi

  if [ "$attempt" -ge "$max_attempts" ]; then
    echo "attempt limit $max_attempts reached for unacquired job(s): $unacquired"
    exit 0
  fi

  echo "job(s) cancelled before a runner was assigned: $unacquired"
  echo "re-running failed jobs (attempt $attempt of $max_attempts)"
  gh run rerun "$run_id" --failed

  waited=0
  while [ "$waited" -lt "$attempt_timeout" ]; do
    sleep "$poll_interval"
    waited=$((waited + poll_interval))
    if [ "$(run_field .status)" = "completed" ]; then
      break
    fi
  done
done
