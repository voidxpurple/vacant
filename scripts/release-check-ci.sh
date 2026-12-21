#!/usr/bin/env bash
# Gate of the release (R-034): succeed only when the ci workflow has a
# successful run on a push to main for the commit of the tag. It needs the gh
# CLI and GH_TOKEN with the actions read permission.
# Usage: scripts/release-check-ci.sh <owner/repo> <commit-sha>
set -u -o pipefail
LC_ALL=C
export LC_ALL

repo=${1:-}
sha=${2:-}
if [[ -z $repo || -z $sha ]]; then
  printf 'release-check-ci: usage: release-check-ci.sh <owner/repo> <sha>\n' >&2
  exit 1
fi

passed=$(gh run list --repo "$repo" --workflow ci.yml --commit "$sha" \
  --event push --status success --json databaseId --jq length) || {
  printf '::error::cannot read the ci runs of %s\n' "$sha" >&2
  exit 1
}
if [[ ! $passed =~ ^[0-9]+$ ]] || ((passed < 1)); then
  printf '::error::ci has not succeeded on main for %s\n' "$sha" >&2
  exit 1
fi
