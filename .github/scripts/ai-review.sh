#!/usr/bin/env bash
#
# AI Code Review using Gemini API with Claude fallback.
# Called by .github/workflows/review.yml
#
# Required env vars:
#   GEMINI_API_KEY    — Google AI Studio API key
#   ANTHROPIC_API_KEY — Anthropic API key (used as fallback when Gemini is rate-limited)
#   PR_NUMBER         — Pull request number
#   GH_TOKEN          — GitHub token with pull-requests:write scope
#
set -euo pipefail

# Model preference order: first available wins on quota.
GEMINI_MODELS="${GEMINI_MODEL:-gemini-2.5-flash gemini-2.0-flash gemini-2.0-flash-lite}"
MAX_DIFF_LINES=3000

REPO="${GITHUB_REPOSITORY}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REVIEW_PROMPT_FILE="${SCRIPT_DIR}/../review-prompt.md"

# --- Fetch PR metadata and diff ---
pr_json=$(gh pr view "$PR_NUMBER" --repo "$REPO" --json title,body)
pr_title=$(echo "$pr_json" | jq -r '.title')
pr_body=$(echo "$pr_json" | jq -r '.body')
diff=$(gh pr diff "$PR_NUMBER" --repo "$REPO")

# Truncate very large diffs to stay within token limits.
diff_lines=$(echo "$diff" | wc -l)
if [ "$diff_lines" -gt "$MAX_DIFF_LINES" ]; then
  diff=$(echo "$diff" | head -n "$MAX_DIFF_LINES")
  diff="${diff}
... (truncated: ${diff_lines} total lines, showing first ${MAX_DIFF_LINES})"
fi

# --- Read review prompt ---
review_prompt=$(cat "$REVIEW_PROMPT_FILE")

# --- Build Gemini API request ---
user_prompt="## Pull Request

**Title:** ${pr_title}

**Description:**
${pr_body}

## Diff

\`\`\`diff
${diff}
\`\`\`

Review this PR according to the guidelines. Respond with ONLY the JSON object, no markdown fences."

request_file="${TMPDIR:-/tmp}/ai-review-request.json"
jq -n \
  --arg system "$review_prompt" \
  --arg user "$user_prompt" \
  '{
    systemInstruction: { parts: [{ text: $system }] },
    contents: [{ role: "user", parts: [{ text: $user }] }],
    generationConfig: { temperature: 0.2, responseMimeType: "application/json" }
  }' > "$request_file"

# --- Call Gemini API (with retry + model fallback on quota errors) ---
# On 429, retry once after 30s before falling back to next model.
http_code=""
response_body=""
GEMINI_MODEL=""
for model in $GEMINI_MODELS; do
  GEMINI_URL="https://generativelanguage.googleapis.com/v1beta/models/${model}:generateContent?key=${GEMINI_API_KEY}"
  for attempt in 1 2; do
    echo "Calling Gemini API (model: ${model}, attempt: ${attempt})..."
    response=$(curl -s -w "\n%{http_code}" -X POST "$GEMINI_URL" \
      -H "Content-Type: application/json" \
      -d @"$request_file")
    http_code=$(echo "$response" | tail -1)
    response_body=$(echo "$response" | sed '$d')
    if [ "$http_code" = "200" ]; then
      GEMINI_MODEL="$model"
      break 2
    fi
    if [ "$http_code" = "429" ] && [ "$attempt" = "1" ]; then
      echo "::warning::Model ${model} returned 429 (rate limit), retrying in 35s..."
      sleep 35
    else
      break
    fi
  done
  echo "::warning::Model ${model} returned HTTP ${http_code}, trying next model..."
done

if [ "$http_code" != "200" ]; then
  echo "::warning::All Gemini models exhausted. Last HTTP status: ${http_code}"
  echo "Falling back to Claude API..."

  if [ -z "${ANTHROPIC_API_KEY:-}" ]; then
    echo "::error::ANTHROPIC_API_KEY is not set. Cannot fall back to Claude."
    exit 1
  fi

  claude_request_file="${TMPDIR:-/tmp}/ai-review-claude-request.json"
  jq -n \
    --arg system "$review_prompt" \
    --arg user "$user_prompt" \
    '{
      model: "claude-sonnet-4-6",
      max_tokens: 4096,
      system: $system,
      messages: [{ role: "user", content: $user }]
    }' > "$claude_request_file"

  echo "Calling Claude API (claude-sonnet-4-6)..."
  claude_response=$(curl -s -w "\n%{http_code}" \
    -X POST "https://api.anthropic.com/v1/messages" \
    -H "x-api-key: ${ANTHROPIC_API_KEY}" \
    -H "anthropic-version: 2023-06-01" \
    -H "content-type: application/json" \
    -d @"$claude_request_file")
  http_code=$(echo "$claude_response" | tail -1)
  response_body=$(echo "$claude_response" | sed '$d')

  if [ "$http_code" != "200" ]; then
    echo "::error::Claude API also failed. HTTP status: ${http_code}"
    echo "$response_body" | jq . 2>/dev/null || echo "$response_body"
    exit 1
  fi

  GEMINI_MODEL="Claude claude-sonnet-4-6"
  review_text=$(echo "$response_body" | jq -r '.content[0].text')
else
  # Extract the model's text response from Gemini.
  review_text=$(echo "$response_body" | jq -r '.candidates[0].content.parts[0].text')
fi

if [ -z "$review_text" ] || [ "$review_text" = "null" ]; then
  echo "::error::Empty response from AI API"
  echo "$response_body" | jq .
  exit 1
fi

echo "--- Raw review response ---"
echo "$review_text"
echo "---"

# --- Parse review JSON ---
verdict=$(echo "$review_text" | jq -r '.verdict')
summary=$(echo "$review_text" | jq -r '.summary')
comments_count=$(echo "$review_text" | jq '.comments | length')

echo "Verdict: ${verdict}"
echo "Summary: ${summary}"
echo "Comments: ${comments_count}"

# --- Post review to GitHub ---
# Build the review body.
review_body="## AI Code Review

**Verdict:** ${verdict}

${summary}

---
*Reviewed by ${GEMINI_MODEL}*"

if [ "$verdict" = "APPROVE" ]; then
  gh_flag="--approve"
elif [ "$verdict" = "REQUEST_CHANGES" ]; then
  gh_flag="--request-changes"
else
  echo "::warning::Unknown verdict '${verdict}', defaulting to COMMENT"
  gh_flag="--comment"
fi

# Post inline comments if any, then submit the review.
if [ "$comments_count" -gt 0 ]; then
  # Create a pending review with inline comments via the API.
  # First, get the latest commit SHA for the PR.
  commit_sha=$(gh pr view "$PR_NUMBER" --repo "$REPO" --json headRefOid --jq '.headRefOid')

  # Get the diff to map file+line to diff position.
  # GitHub review comments require a position relative to the diff hunk.
  # For simplicity, post comments as regular PR comments with file/line references.
  comment_bodies=""
  for i in $(seq 0 $((comments_count - 1))); do
    file=$(echo "$review_text" | jq -r ".comments[$i].file")
    line=$(echo "$review_text" | jq -r ".comments[$i].line")
    body=$(echo "$review_text" | jq -r ".comments[$i].body")
    comment_bodies="${comment_bodies}
- **${file}:${line}** — ${body}"
  done

  review_body="${review_body}

### Inline Comments
${comment_bodies}"
fi

# Submit the review.
gh pr review "$PR_NUMBER" --repo "$REPO" \
  $gh_flag \
  --body "$review_body"

echo "Review submitted: ${gh_flag}"
