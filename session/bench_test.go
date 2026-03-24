package session_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/yuyamada/cctail/session"
)

// largeSessionJSONL builds a realistic JSONL session with n message pairs
// (user + assistant with a tool call each).
func largeSessionJSONL(n int) []byte {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		ts := fmt.Sprintf("2024-01-01T12:%02d:%02dZ", i/60, i%60)
		userUUID := fmt.Sprintf("u%d", i)
		asstUUID := fmt.Sprintf("a%d", i)
		toolID := fmt.Sprintf("t%d", i)

		// User message.
		fmt.Fprintf(&sb,
			`{"type":"user","uuid":%q,"timestamp":%q,"message":{"role":"user","content":"task %d"}}`+"\n",
			userUUID, ts, i)

		// Assistant message with text + tool_use.
		fmt.Fprintf(&sb,
			`{"type":"assistant","uuid":%q,"timestamp":%q,"message":{"role":"assistant","content":[{"type":"text","text":"working on task %d"},{"type":"tool_use","id":%q,"name":"Bash","input":{"command":"echo task%d"}}]},"usage":{"input_tokens":%d,"output_tokens":%d}}`+"\n",
			asstUUID, ts, i, toolID, i, 100+i, 50+i)

		// Tool result (user message).
		fmt.Fprintf(&sb,
			`{"type":"user","uuid":%q,"timestamp":%q,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":%q,"content":"task%d output","is_error":false}]}}`+"\n",
			userUUID+"r", ts, toolID, i)
	}
	return []byte(sb.String())
}

// BenchmarkParseAll_Small benchmarks parsing a 10-message-pair session.
func BenchmarkParseAll_Small(b *testing.B) {
	data := largeSessionJSONL(10)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := bytes.NewReader(data)
		_, _, _ = session.ParseAll(r)
	}
}

// BenchmarkParseAll_Medium benchmarks parsing a 100-message-pair session.
func BenchmarkParseAll_Medium(b *testing.B) {
	data := largeSessionJSONL(100)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := bytes.NewReader(data)
		_, _, _ = session.ParseAll(r)
	}
}

// BenchmarkParseAll_Large benchmarks parsing a 500-message-pair session (large agentic run).
func BenchmarkParseAll_Large(b *testing.B) {
	data := largeSessionJSONL(500)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := bytes.NewReader(data)
		_, _, _ = session.ParseAll(r)
	}
}
