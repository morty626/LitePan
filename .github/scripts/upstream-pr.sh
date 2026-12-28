#!/usr/bin/env bash
# Run from a clean checkout of the fork's default branch.
set -euo pipefail

upstream=https://github.com/Ponphil/LitePan.git
tags=$(git -c versionsort.suffix=-alpha -c versionsort.suffix=-beta -c versionsort.suffix=-rc \
  ls-remote --tags --refs --sort=-version:refname "$upstream" 'refs/tags/v[0-9]*')
tag=$(awk '$2 ~ /^refs\/tags\/v[0-9]+\.[0-9]+\.[0-9]+(-(alpha|beta|rc)([.-]?[0-9]+)?)?$/ {sub(/^refs\/tags\//, "", $2); print $2; exit}' <<< "$tags")
if [[ -z "$tag" ]]; then
  echo "::error::No supported LitePan release tags found"
  exit 1
fi
git fetch --quiet --no-tags "$upstream" "refs/tags/$tag"
release=$(git rev-parse 'FETCH_HEAD^{commit}')
if git merge-base --is-ancestor "$release" HEAD; then
  echo "$tag is already included in $BASE_BRANCH" >> "$GITHUB_STEP_SUMMARY"
  if [[ "$GITHUB_EVENT_NAME" == workflow_dispatch ]]; then
    echo "candidate_ref=$(git rev-parse HEAD)" >> "$GITHUB_OUTPUT"
  fi
  exit 0
fi

branch="upstream/$tag"
pr=$(gh pr list --repo "$GITHUB_REPOSITORY" --head "$branch" --base "$BASE_BRANCH" \
  --state all --json number,state --jq 'sort_by(.number) | last | select(. != null) | [.number,.state] | @tsv')
if [[ -n "$pr" ]]; then
  read -r number state <<< "$pr"
  echo "Existing PR #$number for $tag ($state)" >> "$GITHUB_STEP_SUMMARY"
  if [[ "$state" == OPEN && "$GITHUB_EVENT_NAME" == workflow_dispatch ]]; then
    echo "candidate_ref=refs/pull/$number/merge" >> "$GITHUB_OUTPUT"
  fi
  exit 0
fi

# A retry can reuse a branch left behind by a failed PR creation. Never force-push it.
git push origin "$release:refs/heads/$branch"
url=$(gh pr create --repo "$GITHUB_REPOSITORY" --base "$BASE_BRANCH" --head "$branch" \
  --title "升级 LitePan 至 $tag" \
  --body "官方版本 [$tag](https://github.com/Ponphil/LitePan/releases/tag/$tag)，提交 \`$release\`。候选镜像基于此 PR 和定制主线的合并结果。请审阅冲突和回归测试，使用 merge commit 合并。构建结果见[本次检查]($GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$GITHUB_RUN_ID)。")
number=${url##*/}
[[ "$number" =~ ^[0-9]+$ ]]
echo "candidate_ref=refs/pull/$number/merge" >> "$GITHUB_OUTPUT"
echo "Opened $url for $tag" >> "$GITHUB_STEP_SUMMARY"
