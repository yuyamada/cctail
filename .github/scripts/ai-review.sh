#!/usr/bin/env bash
#
# AI Code Review using Gemini API (Google AI Studio free tier).
# Called by .github/workflows/review.yml
#
# Required env vars:
#   GEMINI_API_KEY  — Google AI Studio API key
#   PR_NUMBER       — Pull request number
#   GH_TOKEN        — GitHub token with pull-requests:write scope
#
set -euo pipefail

GEMINI_MODEL="${GEMINI_MODEL:-gemini-2.0-flash}"
GEMINI_URL="https://generativelanguage.googleapis.com/v1beta/models/${GEMINI_MODEL}:generateContent?key=${GEMINI_API_KEY}"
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
# Escape strings for JSON embedding.
json_escape() {
  python3 -c "import json,sys; print(json.dumps(sys.stdin.read()))" <<< "$1"
}

system_text=$(json_escape "$review_prompt")
user_text=$(json_escape "## Pull Request

**Title:** ${pr_title}

**Description:**
${pr_body}

## Diff

\`\`\`diff
${diff}
\`\`\`

Review this PR according to the guidelines. Respond with ONLY the JSON object, no markdown fences.")

request_body=$(cat <<REQEOF
{
  "systemInstruction": {
    "parts": [{"text": ${system_text}}]
  },
  "contents": [{
    "role": "user",
    "parts": [{"text": ${user_text}}]
  }],
  "generationConfig": {
    "temperature": 0.2,
    "responseMimeType": "application/json"
  }
}
REQEOF
)

# --- Call Gemini API ---
echo "Calling Gemini API (model: ${GEMINI_MODEL})..."
response=$(curl -s -w "\n%{http_code}" -X POST "$GEMINI_URL" \
  -H "Content-Type: application/json" \
  -d "$request_body")

http_code=$(echo "$response" | tail -1)
response_body=$(echo "$response" | sed '$d')

if [ "$http_code" != "200" ]; then
  echo "::error::Gemini API returned HTTP ${http_code}"
  echo "$response_body" | jq . 2>/dev/null || echo "$response_body"
  exit 1
fi

# Extract the model's text response.
review_text=$(echo "$response_body" | jq -r '.candidates[0].content.parts[0].text')
if [ -z "$review_text" ] || [ "$review_text" = "null" ]; then
  echo "::error::Empty response from Gemini API"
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
*Reviewed by Gemini ${GEMINI_MODEL}*"

if [ "$verdict" = "APPROVE" ]; then
  gh_event="APPROVE"
elif [ "$verdict" = "REQUEST_CHANGES" ]; then
  gh_event="REQUEST_CHANGES"
else
  echo "::warning::Unknown verdict '${verdict}', defaulting to COMMENT"
  gh_event="COMMENT"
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
  --event "$gh_event" \
  --body "$review_body"

echo "Review submitted: ${gh_event}"
