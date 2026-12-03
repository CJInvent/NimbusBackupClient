#!/usr/bin/env bash
# Every relative link in the repository's Markdown documents must resolve.
# Usage: scripts/check-doc-links.sh   (run from anywhere; exits 1 on a broken link)
set -u
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
bad=0
while IFS= read -r f; do
  dir="$(dirname "$f")"
  # [text](target) and [text](target "title"); skip URLs, mail and pure anchors.
  grep -oE '\]\(([^)#[:space:]]+)' "$f" | sed 's/^](//' | while IFS= read -r t; do
    case "$t" in http://*|https://*|mailto:*|'') continue ;; esac
    t="${t%%\?*}"
    [ -e "$dir/$t" ] || [ -e "$root/$t" ] || { echo "BROKEN $f -> $t"; echo x >> "$root/.linkbad"; }
  done
done < <(git ls-files '*.md' | grep -v node_modules)
if [ -e "$root/.linkbad" ]; then rm -f "$root/.linkbad"; echo "links: FAIL"; exit 1; fi
echo "links: OK"
