#!/usr/bin/env bash
set -euo pipefail

# Single-command deploy helper for Render.com (GitHub auto-deploy + optional deploy hook).
# Usage:
#   ./deploy.sh                     # verify tests/build, push current branch to origin (triggers Render auto-deploy)
#   ./deploy.sh -m "Update copy"    # stage all changes, commit, verify, and push to Render
#   ./deploy.sh --skip-tests        # skip local test suite before pushing
#   ./deploy.sh --open              # open Render one-click Blueprint setup page in browser
#
# Optional: set RENDER_DEPLOY_HOOK_URL in your shell or a gitignored .env.deploy file
# to also trigger Render's Deploy Hook immediately after pushing.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT_DIR"

if [[ -f ".env.deploy" ]]; then
  set -a
  # shellcheck disable=SC1091
  source ".env.deploy"
  set +a
fi

SKIP_TESTS=0
OPEN_BLUEPRINT=0
COMMIT_MSG=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --skip-tests)
      SKIP_TESTS=1
      shift
      ;;
    --open)
      OPEN_BLUEPRINT=1
      shift
      ;;
    -m|--message)
      if [[ $# -lt 2 ]]; then
        echo "Error: $1 requires a commit message." >&2
        exit 1
      fi
      COMMIT_MSG="$2"
      shift 2
      ;;
    -h|--help)
      sed -n '3,12p' "$0" | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    *)
      echo "Unknown option: $1 (use --help for usage)" >&2
      exit 1
      ;;
  esac
done

BRANCH="$(git rev-parse --abbrev-ref HEAD)"
REMOTE_URL="$(git remote get-url origin 2>/dev/null || true)"
REPO_HTTPS="${REMOTE_URL%.git}"
if [[ "$REPO_HTTPS" == git@github.com:* ]]; then
  REPO_HTTPS="https://github.com/${REPO_HTTPS#git@github.com:}"
fi
BLUEPRINT_URL="https://render.com/deploy?repo=${REPO_HTTPS:-https://github.com/adasari/tourify}"

if [[ "$OPEN_BLUEPRINT" -eq 1 ]]; then
  echo "Opening Render Blueprint URL: $BLUEPRINT_URL"
  if command -v open >/dev/null 2>&1; then
    open "$BLUEPRINT_URL"
  elif command -v xdg-open >/dev/null 2>&1; then
    xdg-open "$BLUEPRINT_URL"
  fi
  exit 0
fi

if [[ "$SKIP_TESTS" -eq 0 ]]; then
  echo "==> Running Go and JS tests..."
  go test -race -count=1 ./...
  npm test
fi

echo "==> Verifying production Go build..."
go build -trimpath -o /tmp/tourify-deploy-check ./cmd/server
rm -f /tmp/tourify-deploy-check

if [[ -n "$COMMIT_MSG" ]]; then
  if [[ -n "$(git status --porcelain)" ]]; then
    echo "==> Staging and committing changes..."
    git add -A
    git commit -m "$COMMIT_MSG"
  else
    echo "==> Working tree clean; nothing new to commit."
  fi
elif [[ -n "$(git status --porcelain)" ]]; then
  echo "Error: You have uncommitted changes. Commit them first or run: ./deploy.sh -m \"Your message\"" >&2
  git status -s >&2
  exit 1
fi

echo "==> Pushing $BRANCH to origin (triggers Render auto-deploy)..."
git push -u origin "$BRANCH"

if [[ -n "${RENDER_DEPLOY_HOOK_URL:-}" ]]; then
  echo "==> Triggering Render Deploy Hook..."
  curl -fsS -X POST "$RENDER_DEPLOY_HOOK_URL" >/dev/null
  echo "Render Deploy Hook triggered."
fi

echo ""
echo "Deploy pushed cleanly!"
echo "  First-time Render setup (one-click Blueprint): $BLUEPRINT_URL"
echo "  Subsequent deploys: Render auto-deploys automatically on push to $BRANCH."
