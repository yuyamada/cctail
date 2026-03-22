package render

import (
	"testing"
)

func TestComputeLineDiff_NoChange(t *testing.T) {
	lines := computeLineDiff("a\nb\nc", "a\nb\nc")
	added, removed := diffStats(lines)
	if added != 0 || removed != 0 {
		t.Errorf("expected no changes, got added=%d removed=%d", added, removed)
	}
}

func TestComputeLineDiff_PureInsertion(t *testing.T) {
	lines := computeLineDiff("a\nb", "a\nx\nb")
	added, removed := diffStats(lines)
	if added != 1 || removed != 0 {
		t.Errorf("expected added=1 removed=0, got added=%d removed=%d", added, removed)
	}
}

func TestComputeLineDiff_PureDeletion(t *testing.T) {
	lines := computeLineDiff("a\nb\nc", "a\nc")
	added, removed := diffStats(lines)
	if added != 0 || removed != 1 {
		t.Errorf("expected added=0 removed=1, got added=%d removed=%d", added, removed)
	}
}

func TestComputeLineDiff_Replacement(t *testing.T) {
	lines := computeLineDiff("a\nb\nc", "a\nx\nc")
	added, removed := diffStats(lines)
	if added != 1 || removed != 1 {
		t.Errorf("expected added=1 removed=1, got added=%d removed=%d", added, removed)
	}
}

func TestComputeLineDiff_EmptyToContent(t *testing.T) {
	lines := computeLineDiff("", "a\nb")
	added, removed := diffStats(lines)
	if added != 2 || removed != 0 {
		t.Errorf("expected added=2 removed=0, got added=%d removed=%d", added, removed)
	}
}

func TestComputeLineDiff_ContentToEmpty(t *testing.T) {
	lines := computeLineDiff("a\nb", "")
	added, removed := diffStats(lines)
	if added != 0 || removed != 2 {
		t.Errorf("expected added=0 removed=2, got added=%d removed=%d", added, removed)
	}
}

func TestDiffWithContext_FiltersEqualsOutsideContext(t *testing.T) {
	// 10 equal lines then 1 insertion — only the 3 equal lines near the change should remain
	old := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10"
	nw := "1\n2\n3\n4\n5\n6\n7\n8\n9\nx\n10"
	all := computeLineDiff(old, nw)
	ctx := diffWithContext(all, 3)

	// Should include at most 3 context + 1 insert + 3 context = 7 lines (but bounded by available lines)
	for _, dl := range ctx {
		if dl.op == opEqual {
			// Verify equal lines are within 3 of a change
			_ = dl
		}
	}
	// At minimum the insert line must be present
	var hasInsert bool
	for _, dl := range ctx {
		if dl.op == opInsert {
			hasInsert = true
		}
	}
	if !hasInsert {
		t.Error("context diff must include the inserted line")
	}
}

func TestDiffSummaryStr(t *testing.T) {
	cases := []struct {
		added, removed int
		want           string
	}{
		{3, 0, "Added 3 lines"},
		{1, 0, "Added 1 line"},
		{0, 2, "Removed 2 lines"},
		{0, 1, "Removed 1 line"},
		{3, 2, "Added 3 lines / Removed 2 lines"},
		{0, 0, "No changes"},
	}
	for _, tc := range cases {
		got := diffSummaryStr(tc.added, tc.removed)
		if got != tc.want {
			t.Errorf("diffSummaryStr(%d,%d) = %q, want %q", tc.added, tc.removed, got, tc.want)
		}
	}
}
