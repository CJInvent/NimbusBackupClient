#!/usr/bin/env bash
# The gates CI runs, run here, before you push.
#
# WHY THIS EXISTS. `go vet` and `go test` are not the gate set. CI also runs
# golangci-lint over both programs -- the service (gui/) and the console
# (console/, its own module since V4-CONSOLE C3) -- and staticcheck lives
# inside it, which means a green
# `go test ./...` says nothing about whether the push will be green. That is
# not hypothetical: a test asserting `agentKeyID(a) != agentKeyID(a)` passed
# vet, passed the suite, and was refused by staticcheck (SA4000) after it had
# already been merged. The lint was right, and nothing local had asked it.
#
# The server repository has tests/local-gates.sh for exactly this reason. This
# is the client's.
#
#   scripts/local-gates.sh          everything below
#   scripts/local-gates.sh lint     just the golangci-lint passes
#
# NOT COVERED, because they need something this cannot have: the Windows smoke
# job (real VSS, DPAPI and icacls -- they compile on Linux and demonstrate
# nothing there), the signed MSI builds, the frontend gate (npm), and
# govulncheck (its vulnerability database is deliberately live, so it is a
# statement about today rather than about this commit). Run those in CI.

set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
ROOT="$PWD"

# Pinned to match .github/workflows/build-and-release.yml exactly. A local
# gate that runs a different version of the tool answers a different question
# than the one that will decide your push.
GOLANGCI_VERSION="v2.15.0"
GO_VERSION="1.27.4"

export GOWORK=off
fail=0
step() { printf '\n=== %s ===\n' "$1"; }
bad()  { printf '\nFAILED: %s\n' "$1"; fail=1; }

command -v go >/dev/null 2>&1 || { echo "go is not installed; this script needs the toolchain"; exit 1; }
have="$(go env GOVERSION)"
[ "$have" = "go${GO_VERSION}" ] || { echo "FAIL: go is $have; CI requires go${GO_VERSION}"; exit 1; }

# golangci-lint goes in .tools/ rather than onto the PATH, at the pinned
# version, for the same reason CI pins it: a tool release can change output or
# exit codes independently of any finding, and then red means "something
# changed" instead of "something is wrong".
TOOLS="$ROOT/.tools"
# gosec installed with `GOBIN=.tools go install github.com/securego/gosec/v2/cmd/gosec@latest`
# (CI installs @latest too) is found here as well as on the PATH.
export PATH="$TOOLS:$PATH"
LINT="$TOOLS/golangci-lint"
lint_version_ok() { [ -x "$LINT" ] && "$LINT" --version 2>/dev/null | grep -q "${GOLANGCI_VERSION#v}"; }
if ! lint_version_ok; then
    step "installing golangci-lint $GOLANGCI_VERSION into .tools"
    mkdir -p "$TOOLS"
    if ! curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/HEAD/install.sh \
        | sh -s -- -b "$TOOLS" "$GOLANGCI_VERSION" >/dev/null 2>&1; then
        bad "could not install golangci-lint (network?); the lint passes were NOT run"
        LINT=""
    fi
fi

if [ "${1:-all}" != "lint" ]; then
    step "gofmt"
    unformatted="$(gofmt -l . | grep -v '^vendor/' || true)"
    if [ -n "$unformatted" ]; then echo "$unformatted"; bad "gofmt"; fi

    # CI's Module pin gate: every module, discovered rather than listed.
    step "go mod tidy -diff (every module)"
    while IFS= read -r m; do
        ( cd "$m" && go mod tidy -diff >/dev/null 2>&1 ) || bad "not tidy: $m (run 'go mod tidy' there)"
    done < <(find . -name go.mod -not -path './console/frontend/node_modules/*' -not -path './.tools/*' -printf '%h\n' | sort)

    # The three compile views CI checks (Compile Views, S2): the service as
    # lint and tests see it, the service as shipped, the console as shipped.
    step "go vet (service linux, service windows, console windows)"
    ( cd gui     && CGO_ENABLED=0 GOOS=linux   go vet ./... ) || bad "vet service linux"
    ( cd gui     && CGO_ENABLED=0 GOOS=windows go vet ./... ) || bad "vet service windows"
    ( cd console && CGO_ENABLED=0 GOOS=windows go vet -tags desktop,wv2runtime.error,production ./... ) \
        || bad "vet console windows"
fi

if [ -n "$LINT" ]; then
    # One pass over the service, WITH `unused`: since the service tag went
    # (V4-CONSOLE C3) every caller is visible in one view.
    step "golangci-lint (service)"
    ( cd gui && "$LINT" run --path-prefix=gui --timeout=5m ) || bad "golangci-lint (service)"

    # The console in the view it ships in.
    step "golangci-lint (console, windows)"
    ( cd console && GOOS=windows CGO_ENABLED=0 "$LINT" run --path-prefix=console --timeout=5m ) \
        || bad "golangci-lint (console)"

    # The local API module, in its windows view (the pipe lives there).
    step "golangci-lint (local API, windows)"
    ( cd gui/api && GOOS=windows CGO_ENABLED=0 "$LINT" run --path-prefix=gui/api --timeout=5m ) \
        || bad "golangci-lint (local API)"
fi

if [ "${1:-all}" != "lint" ]; then
    step "gosec (controlplane, service, console)"
    if command -v gosec >/dev/null 2>&1; then
        ( cd controlplane && gosec -severity high -confidence high ./... ) || bad "gosec controlplane"
        ( cd gui && gosec -severity high -confidence high ./... ) || bad "gosec gui"
        ( cd console && GOOS=windows CGO_ENABLED=0 gosec -severity high -confidence high ./... ) || bad "gosec console"
    else
        bad "gosec not installed; security gate did not run"
    fi

    step "our own identity: module path, binaries, upstream names (S3b)"
    bash scripts/fork-distance-check.sh || bad "fork-distance check"

    step "tests: controlplane, the service and the console"
    ( cd controlplane && go test -race -count=1 ./... ) || bad "controlplane tests"
    ( cd gui          && go test -race -count=1 ./... ) || bad "service tests"
    ( cd console      && go test -race -count=1 ./... ) || bad "console tests"

    # Keep this list in sync with go.work + pkg/*, as the CI job says.
    step "tests: every other workspace module"
    for m in clientcommon pbscommon snapshot imagebrowse directorybackup machinebackup nbd pkg/retry pkg/security gui/api; do
        printf -- '--- %s\n' "$m"
        ( cd "$m" && go test -race -count=1 ./... ) || bad "module tests: $m"
    done
fi

echo
if [ "$fail" -ne 0 ]; then echo "LOCAL GATES FAILED"
elif [ "${1:-all}" = "lint" ]; then echo "LINT GATES PASSED (lint-only run)"
else echo "ALL LOCAL GATES PASSED"; fi
exit $fail
