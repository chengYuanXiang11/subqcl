#!/usr/bin/env bash
set -euo pipefail
version="${GITHUB_REF_NAME#v}"
assets=(npm/dist/"$version"/* release/subqcl-site.zip)
test "${#assets[@]}" = 4
test "$(gh api "repos/$GITHUB_REPOSITORY/commits/$GITHUB_REF_NAME" --jq .sha)" = "$GITHUB_SHA"
if ! gh release view "$GITHUB_REF_NAME" --repo "$GITHUB_REPOSITORY" --json tagName >/dev/null; then
  gh release create "$GITHUB_REF_NAME" "${assets[@]}" --repo "$GITHUB_REPOSITORY" \
    --verify-tag --latest --title "subqcl $version" \
    --notes "TOK 助手。npx -y --ignore-scripts subqcl@$version setup --client CLIENT"
fi
test "$(gh release view "$GITHUB_REF_NAME" --repo "$GITHUB_REPOSITORY" --json isPrerelease,isDraft,assets --jq '(.isPrerelease | not) and (.isDraft | not) and (.assets | length == 4)')" = true
gh release download "$GITHUB_REF_NAME" --repo "$GITHUB_REPOSITORY" --dir downloaded
for file in "${assets[@]}"; do cmp "$file" "downloaded/${file##*/}"; done
