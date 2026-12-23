#!/usr/bin/env bash
# The GitHub workflow, the GitLab pipeline and the local gates name the same
# tool versions. GitHub's file is the reference.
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
[ $fail -eq 0 ] && echo "CI pins agree"
exit $fail
