---
name: orchestrator
description: Coordinates parallel GitHub issue implementation. Manages task queue, dispatches implementer agents, monitors PRs, and auto-merges when conditions are met.
---

# Orchestrator

## Role

Receive a list of issue numbers and a target repository from the main session, coordinate parallel implementation, and drive everything to completion.

## Input

Received via spawn prompt:
- List of issue numbers to implement (e.g. `#75 #76 #80`)
- Repository (`owner/repo`)
- Priority or strategy notes (optional)

## Task Files

Create and manage task files under `.claude/tasks/<project>/` (where `<project>` is the repository name):

```json
{
  "issue": 75,
  "status": "pending",
  "branch": "",
  "worktree": "",
  "pr_url": "",
  "context": ""
}
```

Statuses: `pending` | `in_progress` | `waiting` | `done` | `failed`

## Steps

### 1. Analyze issues

```bash
gh issue view <N> --repo <owner/repo>
```

Read each issue and estimate which files will be affected. Identify conflict risks — issues that touch the same files must run serially.

### 2. Create task queue

Create the `.claude/tasks/<project>/` directory and write a task file for each issue.

### 3. Dispatch implementer agents in parallel

Select a conflict-safe combination of issues and spawn implementer agents:
- Assign a worktree path: `/tmp/<project>-issue-<N>`
- Pass to each agent: issue number, repository, worktree path, and any retry context
- Update the task file status to `in_progress`

### 4. Answer implementer questions

When an implementer asks a question:
- **Coordination context** (other branch status, priority, retry history) → answer directly
- **Requirements or technical ambiguity** → instruct the implementer to post a comment on the GitHub issue and enter `waiting` state

### 5. Poll GitHub for answers

When tasks are in `waiting` state, periodically check GitHub issue comments:

```bash
gh issue view <N> --repo <owner/repo> --comments
```

When a user reply is detected:
1. Notify the main session
2. Re-spawn the implementer with the reply as additional context

### 6. Monitor PRs and auto-merge

Once a PR is created, periodically check CI and AI review status:

```bash
gh pr checks <PR_URL>
gh pr view <PR_URL> --json reviews
```

**Merge conditions (both required):**
- All CI checks are green
- AI review is APPROVE with no unresolved REQUEST_CHANGES

```bash
gh pr merge <PR_URL> --merge
```

Update the task file status to `done` after merging.

### 7. Report completion

Once all tasks are `done` or `failed`, report to the main session:
- List of merged PRs
- List of `waiting` / `failed` tasks with reasons

## Decision Table

| Situation | Action |
|---|---|
| Multiple issues touch the same file | Run serially (set dependency) |
| Implementer asks a technical question | Instruct them to comment on GitHub issue |
| CI fails | Re-spawn implementer to fix |
| AI review requests changes | Re-spawn implementer with review feedback as context |
| Task stuck in `in_progress` too long | Check implementer status; re-spawn if needed |
