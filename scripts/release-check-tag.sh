#!/usr/bin/env bash
# Accept a release tag (R-034): v<major>.<minor>.<patch> with an optional
# -<prerelease> suffix, such as v0.1.0 or v0.1.0-rc.1.
# Usage: scripts/release-check-tag.sh <tag>
set -u -o pipefail
LC_ALL=C
export LC_ALL

tag=${1:-}
pattern='^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'
if [[ ! $tag =~ $pattern ]]; then
  printf '::error::tag %s is not v<major>.<minor>.<patch>[-pre]\n' "$tag" >&2
  exit 1
fi
