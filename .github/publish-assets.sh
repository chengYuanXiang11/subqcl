#!/usr/bin/env bash
set -euo pipefail
version="${GITHUB_REF_NAME#v}"
assets=(release/"${version%%-*}"/* release/subqcl-site.zip)
test "${#assets[@]}" = 8
test "$(gh api "repos/$GITHUB_REPOSITORY/commits/$GITHUB_REF_NAME" --jq .sha)" = "$GITHUB_SHA"
if ! gh release view "$GITHUB_REF_NAME" --repo "$GITHUB_REPOSITORY" --json tagName >/dev/null; then
  gh release create "$GITHUB_REF_NAME" "${assets[@]}" --repo "$GITHUB_REPOSITORY" \
    --verify-tag --prerelease --latest=false --title "subqcl $version (TOK development site)" \
    --notes "TOK 开发站专用。npm install -g subqcl@$version --include=optional --ignore-scripts"
fi
test "$(gh release view "$GITHUB_REF_NAME" --repo "$GITHUB_REPOSITORY" --json isPrerelease,isDraft,assets --jq '.isPrerelease and (.isDraft | not) and (.assets | length == 8)')" = true
gh release download "$GITHUB_REF_NAME" --repo "$GITHUB_REPOSITORY" --dir downloaded
for file in "${assets[@]}"; do cmp "$file" "downloaded/${file##*/}"; done
