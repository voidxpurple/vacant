#!/usr/bin/env bash
# Pipeline step: repository text is English, and accented letters live only
# in the locale bundles (ER-002, R-018). A tracked file with an accented
# Latin letter (U+00C0 to U+00D6, U+00D8 to U+00F6, U+00F8 to U+024F) fails
# the step; the multiplication sign, the division sign, the middle dot and
# the em dash are not accented letters. Two places are excluded: the folder
# specs/004-publish-jobs/contracts/messages/ and the embedded pt-BR bundle.
# A file that is not valid UTF-8 text is ignored. pre-commit judges the
# staged content; any other mode judges the tracked files of the working
# tree. The scan matches the UTF-8 bytes in the C locale, so it needs no
# UTF-8 locale on the machine; iconv tells valid UTF-8 from other bytes.
set -u -o pipefail

root=${PROJECT_ROOT:-}
if [[ -z $root ]]; then
  printf 'language: PROJECT_ROOT is not set\n' >&2
  exit 1
fi
cd "$root" || exit 1

command -v iconv >/dev/null 2>&1 || {
  printf 'language: iconv is not installed\n' >&2
  exit 1
}

accented='\xC3[\x80-\x96\x98-\xB6\xB8-\xBF]|[\xC4-\xC7][\x80-\xBF]|\xC8[\x80-\xBF]|\xC9[\x80-\x8F]'
excluded=(
  ':(exclude)specs/004-publish-jobs/contracts/messages/'
  ':(exclude)internal/adapters/locale/messages/pt-BR.yaml'
)
cached=()
[[ ${RUNNER_MODE:-} == pre-commit ]] && cached=(--cached)

candidates=$(mktemp "${TMPDIR:-/tmp}/vacant-language.XXXXXX") || exit 1
trap 'rm -f "$candidates"' EXIT HUP INT TERM
LC_ALL=C git -c core.quotePath=false grep -I -l -z -P \
  ${cached[@]+"${cached[@]}"} -e "$accented" -- . "${excluded[@]}" \
  >"$candidates"
status=$?
if ((status > 1)); then
  printf 'language: git grep failed\n' >&2
  exit 1
fi

found=0
while IFS= read -r -d '' path; do
  if [[ ${RUNNER_MODE:-} == pre-commit ]]; then
    git show ":$path" | iconv -f UTF-8 -t UTF-8 >/dev/null 2>&1 || continue
  else
    iconv -f UTF-8 -t UTF-8 <"$path" >/dev/null 2>&1 || continue
  fi
  printf 'language: accented letter outside the bundles: %s\n' "$path" >&2
  found=1
done <"$candidates"

((found == 0)) || exit 1
