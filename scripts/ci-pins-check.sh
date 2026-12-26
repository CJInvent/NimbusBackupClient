#!/usr/bin/env bash
# The GitHub workflow, the GitLab pipeline and the local gates name the same
# tool versions. GitHub's file is the reference. And every test that exists
# only on Windows is one the Windows jobs run: they choose tests by name.
set -euo pipefail
cd "$(dirname "$0")/.."
gh=.github/workflows/build-and-release.yml
fail=0
for v in GO_VERSION NODE_VERSION GOVULNCHECK_VERSION GOSEC_VERSION; do
    want="$(sed -n "s/^  $v: *['\"]\([^'\"]*\)['\"].*/\1/p" "$gh" | head -1)"
    have="$(sed -n "s/^  $v: *['\"]\([^'\"]*\)['\"].*/\1/p" .gitlab-ci.yml | head -1)"
    if [ -z "$want" ] || [ "$want" != "$have" ]; then
        echo "FAIL: $v is '$want' in $gh and '$have' in .gitlab-ci.yml"; fail=1
    fi
done
want="$(sed -n "s/^  GO_VERSION: *'\([^']*\)'.*/\1/p" "$gh" | head -1)"
grep -q "^GO_VERSION=\"$want\"" scripts/local-gates.sh || { echo "FAIL: scripts/local-gates.sh does not name Go $want"; fail=1; }

# gui/api and snapshot run whole. The others run what a -run pattern names.
patterns="$(grep -oE "go test [^|&;]*-run '[^']+'" "$gh" | sed -E "s/.*-run '([^']+)'/\1/" | paste -sd'|' -)"
while read -r f; do
    while read -r t; do
        grep -qE "$patterns" <<<"$t" || { echo "FAIL: $t ($f) is run by no Windows job"; fail=1; }
    done < <(sed -nE 's/^func (Test[A-Za-z0-9_]+).*/\1/p' "$f")
done < <(git ls-files '*_windows_test.go' | grep -vE '^(gui/api|snapshot)/')
[ $fail -eq 0 ] && echo "CI pins agree"
exit $fail
