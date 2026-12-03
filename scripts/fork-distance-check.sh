#!/usr/bin/env bash
# Our own identity, held (docs/UPSTREAM-DISTANCE.md section 6, tier 1;
# docs/INDEPENDENCE-GOALS.md G1; docs/V4-GUI-AUDIT.md S3b). Fails when:
#   * any Go file or go.mod imports the old module path
#     (github.com/tizbac/proxmoxbackupclient_go);
#   * a compiled binary is tracked in git: by name (.exe, .dll), or by
#     content (an ELF, PE or Mach-O header; a Linux `go build` leaves
#     console/console and gui/gui with no extension);
#   * "rdem" or "tizbac" appears in tracked code, build or installer files
#     outside a copyright or credit line. The GPL notice names the upstream
#     copyright holders while their code remains (UPSTREAM-DISTANCE section 6),
#     which is attribution, not branding. Documents (*.md) are history and are
#     not checked here.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
fail=0

if git grep -n 'github.com/tizbac/proxmoxbackupclient_go' -- '*.go' '*.mod' '*.work'; then
    echo "fork-distance: the old module path is imported (above)"; fail=1
fi
bins=$(git ls-files | grep -iE '\.(exe|dll)$')
# By content: the first four bytes of every tracked file that is not text.
while IFS= read -r f; do
    [ -f "$f" ] || continue
    magic=$(head -c 4 "$f" | od -An -tx1 | tr -d ' \n')
    case "$magic" in
        7f454c46|4d5a*|cffaedfe|cefaedfe|feedface|feedfacf) bins="$bins"$'\n'"$f" ;;
    esac
done < <(git ls-files -z | xargs -0 grep -IL . 2>/dev/null)
bins=$(printf '%s\n' "$bins" | sed '/^$/d' | sort -u)
if [ -n "$bins" ]; then
    echo "fork-distance: compiled binaries are tracked:"; echo "$bins"; fail=1
fi
hits=$(git grep -niE 'rdem|tizbac' -- . ':!*.md' ':!LICENSE' ':!console/frontend/dist' \
        ':!console/frontend/test/render.snapshots.json' ':!scripts/fork-distance-check.sh' \
        ':!console/frontend/scripts/vendor-audit.mjs' ':!console/frontend/test/vendor.test.mjs' \
        | grep -viE 'copyright|basedOn:|credit' || true)
if [ -n "$hits" ]; then
    echo "fork-distance: the upstream names appear outside a credit or copyright line:"; echo "$hits"; fail=1
fi
[ $fail -eq 0 ] && echo "fork-distance: OK"
exit $fail
