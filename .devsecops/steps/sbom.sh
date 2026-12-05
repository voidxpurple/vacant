#!/usr/bin/env bash
# Pipeline step: write the CycloneDX SBOM of the application (R-029). It runs
# in app mode on the main package cmd/vacant, so it lists only the modules
# compiled into the bot, without licenses. The file goes to the build output,
# bin/sbom.cdx.json; SBOM_OUT overrides the path.
# A missing tool, a failed run or an empty file is a failure.
set -u -o pipefail
# shellcheck source=../lib/go.sh
source "$(dirname "${BASH_SOURCE[0]}")/../lib/go.sh"
go_setup sbom

fail() {
  printf 'sbom: %s\n' "$1" >&2
  exit 1
}

tool=${CYCLONEDX_GOMOD:-cyclonedx-gomod}
command -v "$tool" >/dev/null 2>&1 || fail 'cyclonedx-gomod is not installed'

out=${SBOM_OUT:-${GO_ROOT:-${PROJECT_ROOT:-}}/bin/sbom.cdx.json}
mkdir -p "$(dirname "$out")" || fail 'cannot create the output directory'
rm -f "$out"
"$tool" app -json -licenses=false -main cmd/vacant -output "$out" . ||
  fail 'cyclonedx-gomod failed'
[[ -s $out ]] || fail "no SBOM was written to $out"
printf 'sbom: wrote %s\n' "$out"
