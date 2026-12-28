#!/usr/bin/env bash
set -euo pipefail
script="$(cd "$(dirname "$0")" && pwd)/upstream-pr.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
export GIT_CONFIG_GLOBAL="$tmp/gitconfig" GIT_CONFIG_NOSYSTEM=1
git config --global user.name Fixture
git config --global user.email fixture@example.invalid
git init -q --bare fork.git
git init -q -b main upstream
git -C upstream commit -qm base --allow-empty
git -C upstream tag v1.0.0
git clone -q upstream checkout
git -C checkout remote set-url origin "$tmp/fork.git"
git config --global url."$tmp/upstream".insteadOf https://github.com/Ponphil/LitePan.git

mkdir bin
cat > bin/gh <<'MOCK'
#!/usr/bin/env bash
set -eu
case "$1 $2" in
  'pr list') cat "$PR_STATE" ;;
  'pr create') echo '7 OPEN' > "$PR_STATE"; echo 'https://example.invalid/pull/7' ;;
  *) exit 1 ;;
esac
MOCK
chmod +x bin/gh
export PATH="$tmp/bin:$PATH" PR_STATE="$tmp/pr" BASE_BRANCH=main
export GITHUB_OUTPUT="$tmp/output" GITHUB_STEP_SUMMARY="$tmp/summary"
export GITHUB_EVENT_NAME=schedule GITHUB_REPOSITORY=fixture/fork
export GITHUB_SERVER_URL=https://example.invalid GITHUB_RUN_ID=1
touch "$PR_STATE" "$GITHUB_OUTPUT"
cd checkout
bash "$script"
[[ ! -s "$GITHUB_OUTPUT" && ! -s "$PR_STATE" ]]
git -C ../upstream commit -qm release --allow-empty
git -C ../upstream tag -a v1.1.0-beta -m beta
git -C ../upstream tag -a v1.1.0 -m stable
bash "$script"
grep -Fxq 'candidate_ref=refs/pull/7/merge' "$GITHUB_OUTPUT"
[[ $(git --git-dir="$tmp/fork.git" rev-parse refs/heads/upstream/v1.1.0) == "$(git -C ../upstream rev-parse HEAD)" ]]
: > "$GITHUB_OUTPUT"
bash "$script"
[[ ! -s "$GITHUB_OUTPUT" ]]
GITHUB_EVENT_NAME=workflow_dispatch bash "$script"
grep -Fxq 'candidate_ref=refs/pull/7/merge' "$GITHUB_OUTPUT"
printf '7 CLOSED\n' > "$PR_STATE"
: > "$GITHUB_OUTPUT"
bash "$script"
[[ ! -s "$GITHUB_OUTPUT" ]]
echo 'Upstream release, duplicate and closed PR checks passed.'
