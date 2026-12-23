#!/usr/bin/env bash
# govulncheck over every module, in each OS view it ships in. Run by GitHub
# (deps-audit) and GitLab (vulnerabilities); needs govulncheck on the PATH and
# the live vulnerability database, so it is a statement about today.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
export GOWORK=off CGO_ENABLED=0

# GitHub turns ::error:: into an annotation; elsewhere it is a plain line.
annotate() { if [ -n "${GITHUB_ACTIONS:-}" ]; then echo "::error::$1"; else echo "ERROR: $1"; fi; }

# Discovered rather than listed: a list left out directorybackup,
# machinebackup and nbd, whose binaries ship in every release.
mapfile -t modules < <(find . -name go.mod -not -path './console/frontend/node_modules/*' -printf '%P\n' | xargs -n1 dirname | sort)
if [ ${#modules[@]} -eq 0 ]; then
    annotate "no Go modules found: the discovery is wrong, not the repository"
    exit 1
fi

fail=0
out="$(mktemp)"
trap 'rm -f "$out"' EXIT
for m in "${modules[@]}"; do
    # Both views, because the Windows one is what ships: a Linux scan of the
    # service never sees its _windows.go files. Two exceptions, each a program
    # that exists for one OS only: the console (whose Windows view links
    # Wails' desktop code and the tray) and nbd (Linux ioctl).
    views="linux windows"
    tags=()
    case "$m" in
        console) views=windows; tags=(-tags=desktop,wv2runtime.error,production) ;;
        nbd)     views=linux ;;
    esac
    for goos in $views; do
        if ( cd "$m" && go mod download >/dev/null 2>&1; GOOS="$goos" govulncheck "${tags[@]}" ./... ) > "$out" 2>&1; then
            echo "OK   $m ($goos)"
            continue
        fi
        cat "$out"
        # The ID and the fix, not just "something is wrong": log blobs are not
        # always reachable.
        while read -r l; do annotate "$m ($goos): $l"; done \
            < <(grep -E '^Vulnerability #|Found in:|Fixed in:|^  Module:' "$out" | sed 's/^ *//')
        annotate "govulncheck failed in $m ($goos)"
        fail=1
    done
done
exit $fail
