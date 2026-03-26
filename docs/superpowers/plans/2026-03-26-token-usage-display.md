# Display Per-Turn Token Usage Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show input/output token usage for each assistant turn in the message viewport, so the user can see per-turn consumption at a glance.

**Architecture:** Add a `TokenUsageLine` render function that formats `Usage` as a dim line (e.g. `  in:1.2k out:350`), and append it after the last block of each assistant message in `renderMessageBlocks`. No changes to data model needed — `Message.Usage` already has the data.

**Tech Stack:** Go, Bubble Tea, lipgloss, existing render package

---

### Task 1: Add TokenUsageLine renderer

**Files:**
- Modify: `render/message.go`
- Test: `render/message_test.go`

- [ ] **Step 1: Write failing test for TokenUsageLine**

Add to `render/message_test.go`:

```go
func TestTokenUsageLine(t *testing.T) {
	usage := session.Usage{InputTokens: 1234, OutputTokens: 567}
	out := render.TokenUsageLine(usage)
	if !strings.Contains(out, "in:1.2k") {
		t.Errorf("expected in:1.2k, got %q", out)
	}
	if !strings.Contains(out, "out:567") {
		t.Errorf("expected out:567, got %q", out)
	}
}

func TestTokenUsageLineZero(t *testing.T) {
	usage := session.Usage{}
	out := render.TokenUsageLine(usage)
	if out != "" {
		t.Errorf("expected empty string for zero usage, got %q", out)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./render/ -run TestTokenUsageLine -v`
Expected: FAIL — `render.TokenUsageLine` undefined

- [ ] **Step 3: Implement TokenUsageLine in render/message.go**

```go
// TokenUsageLine renders a dim token usage summary for an assistant turn.
// Returns "" when both counts are zero.
func TokenUsageLine(u session.Usage) string {
	if u.InputTokens == 0 && u.OutputTokens == 0 {
		return ""
	}
	text := fmt.Sprintf("  in:%s out:%s", fmtK(u.InputTokens), fmtK(u.OutputTokens))
	return styleDim.Render(text)
}

// fmtK formats a number compactly: 1234 → "1.2k", 500 → "500".
func fmtK(n int) string {
	if n >= 1000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprintf("%d", n)
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./render/ -run TestTokenUsageLine -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add render/message.go render/message_test.go
git commit -m "feat(render): add TokenUsageLine for per-turn token display"
```

---

### Task 2: Append token usage line after each assistant message

**Files:**
- Modify: `ui/model.go` (~line 1084, end of `renderMessageBlocks`)

- [ ] **Step 1: Add token usage line at the end of renderMessageBlocks**

In `ui/model.go`, after the block loop ends (after line 1083 `}`) and before the return (line 1085), add:

```go
	// Append per-turn token usage for assistant messages.
	if msg.Role == session.RoleAssistant {
		if line := render.TokenUsageLine(msg.Usage); line != "" {
			usageID := fmt.Sprintf("%s-usage", msg.UUID)
			add(padLines(line+"\n", m.width), usageID)
		}
	}
```

- [ ] **Step 2: Run all tests**

Run: `go test ./... -v`
Expected: All PASS

- [ ] **Step 3: Commit**

```bash
git add ui/model.go
git commit -m "feat(ui): display per-turn token usage after assistant messages"
```

---

### Task 3: Build and verify

- [ ] **Step 1: Build the binary**

Run: `go build -o cctail .`
Expected: Build succeeds

- [ ] **Step 2: Run linter**

Run: `golangci-lint run`
Expected: No issues

- [ ] **Step 3: Manual verification**

Run `./cctail` and verify:
- Each assistant message has a dim `in:Xk out:Yk` line after its last block
- Messages with zero usage (e.g. older sessions without usage data) show no extra line
- Scrolling, focus navigation, and expand/collapse still work correctly
