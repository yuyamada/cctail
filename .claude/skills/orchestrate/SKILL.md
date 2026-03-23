---
name: orchestrate
description: Spawn the orchestrator agent to implement GitHub issues in parallel. Pass issue numbers as arguments (e.g. /orchestrate #75 #76), or get proposals based on open issues.
---

# Orchestrate

Spawn the orchestrator agent to implement one or more GitHub issues in parallel.

## Step 1: Detect repository

```bash
git remote get-url origin
```

Extract `owner/repo` from the remote URL.

## Step 2: Determine issues to implement

**If arguments were provided** (e.g. `/orchestrate #75 #76 #80`):
Use those issue numbers directly. Proceed to step 3.

**If no arguments**:
Fetch open, unassigned issues:

```bash
gh issue list --repo <owner/repo> --state open --assignee "" --limit 20 \
  --json number,title,labels \
  --jq '.[] | "#\(.number) \(.title) [\(.labels | map(.name) | join(", "))]"'
```

Present the list and ask the user:
- Which issues to implement
- Any priority or ordering preference

Wait for confirmation before proceeding.

## Step 3: Spawn the orchestrator agent

Use the `orchestrator` agent with the following spawn prompt:

```
Implement the following issues in <owner/repo>: <issue list>

Repository: <owner/repo>
<any priority notes from the user>
```

## Step 4: Monitor and report

The orchestrator will handle everything from here. Stay available for:
- Questions escalated from the orchestrator
- Merge confirmation (if needed)
- Status updates
