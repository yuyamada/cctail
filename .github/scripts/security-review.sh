#!/usr/bin/env bash
#
# Gemini-powered security review for pull requests.
# Called by the `security` job in .github/workflows/review.yml
#
# Required env vars:
#   GEMINI_API_KEY  — Google AI Studio API key (same as ai-review.sh)
#   PR_NUMBER       — Pull request number
#   GH_TOKEN        — GitHub token with pull-requests:write scope
#
set -euo pipefail

# Model preference order: first available wins on quota.
GEMINI_MODELS="${GEMINI_MODEL:-gemini-2.5-flash gemini-2.0-flash gemini-2.0-flash-lite}"
MAX_DIFF_LINES=3000

REPO="${GITHUB_REPOSITORY}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
SECURITY_PROMPT_FILE="${SCRIPT_DIR}/../security-review-prompt.md"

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

# --- Read security review prompt ---
security_prompt=$(cat "$SECURITY_PROMPT_FILE")

# --- Build Gemini API request ---
user_prompt="## Pull Request

**Title:** ${pr_title}

**Description:**
${pr_body}

## Diff

\`\`\`diff
${diff}
\`\`\`

Perform a security review of this PR according to the guidelines. Respond with ONLY the JSON object, no markdown fences."

request_file="${TMPDIR:-/tmp}/security-review-request.json"
jq -n \
  --arg system "$security_prompt" \
  --arg user "$user_prompt" \
  '{
    systemInstruction: { parts: [{ text: $system }] },
    contents: [{ role: "user", parts: [{ text: $user }] }],
    generationConfig: { temperature: 0.1, responseMimeType: "application/json" }
  }' > "$request_file"

# --- Call Gemini API (with retry + model fallback on quota errors) ---
http_code=""
response_body=""
GEMINI_MODEL=""
for model in $GEMINI_MODELS; do
  GEMINI_URL="https://generativelanguage.googleapis.com/v1beta/models/${model}:generateContent?key=${GEMINI_API_KEY}"
  for attempt in 1 2; do
    echo "Security review: calling Gemini API (model: ${model}, attempt: ${attempt})..."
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
  echo "::error::All Gemini models exhausted. Last HTTP status: ${http_code}"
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

echo "--- Raw security review response ---"
echo "$review_text"
echo "---"

# --- Parse review JSON ---
verdict=$(echo "$review_text" | jq -r '.verdict')
summary=$(echo "$review_text" | jq -r '.summary')
findings_count=$(echo "$review_text" | jq '.findings | length')

echo "Verdict: ${verdict}"
echo "Summary: ${summary}"
echo "Findings: ${findings_count}"

# --- Post review to GitHub ---
review_body="## Security Review

**Verdict:** ${verdict}

${summary}"

if [ "$findings_count" -gt 0 ]; then
  findings_list=""
  for i in $(seq 0 $((findings_count - 1))); do
    file=$(echo "$review_text" | jq -r ".findings[$i].file")
    line=$(echo "$review_text" | jq -r ".findings[$i].line")
    severity=$(echo "$review_text" | jq -r ".findings[$i].severity")
    confidence=$(echo "$review_text" | jq -r ".findings[$i].confidence")
    category=$(echo "$review_text" | jq -r ".findings[$i].category")
    description=$(echo "$review_text" | jq -r ".findings[$i].description")
    recommendation=$(echo "$review_text" | jq -r ".findings[$i].recommendation")
    findings_list="${findings_list}
- **${file}:${line}** [${severity}/${category}, confidence: ${confidence}]
  ${description}
  _Fix_: ${recommendation}"
  done

  review_body="${review_body}

### Security Findings
${findings_list}"
fi

review_body="${review_body}

---
*Security review by Gemini ${GEMINI_MODEL}*"

if [ "$verdict" = "REQUEST_CHANGES" ]; then
  gh_flag="--request-changes"
elif [ "$verdict" = "APPROVE" ]; then
  gh_flag="--approve"
else
  gh_flag="--comment"
fi

gh pr review "$PR_NUMBER" --repo "$REPO" \
  $gh_flag \
  --body "$review_body"

echo "Security review submitted: ${gh_flag}"
