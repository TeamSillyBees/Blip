package event

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestV2IndependentOfAdapterAndNativeTurn(t *testing.T) {
	e := Event{SchemaVersion: 2, ID: SourceEventID("removed", "future-agent", "handoff", "s", "message"), Agent: "future-agent", SourceID: "removed", Source: "future-agent/hooks", Kind: AttentionRequired, Reason: "stop_signal", SessionID: "s", OccurredAt: time.Now()}
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(e)
	if err != nil || strings.Contains(string(data), "turn_id") {
		t.Fatalf("optional native turn fabricated: %s %v", data, err)
	}
	if strings.Contains(e.Text(), "完成") || !strings.Contains(e.Text(), "停止信号") {
		t.Fatalf("unknown outcome claims success: %s", e.Text())
	}
	for _, mutate := range []func(*Event){
		func(e *Event) { e.SourceID = "" }, func(e *Event) { e.SessionID = "" }, func(e *Event) { e.Reason = "success" }, func(e *Event) { e.SchemaVersion = 1 }, func(e *Event) { e.Kind = TurnCompleted },
	} {
		invalid := e
		mutate(&invalid)
		if invalid.Validate() == nil {
			t.Fatalf("accepted invalid event: %+v", invalid)
		}
	}
}

func TestSourceIdentityIsUnambiguousAndNamespaced(t *testing.T) {
	a := SourceEventID("a", "codex", "handoff", "x\x00y", "z")
	b := SourceEventID("a", "codex", "handoff", "x", "y\x00z")
	c := SourceEventID("b", "codex", "handoff", "x\x00y", "z")
	if a == b || a == c || a != SourceEventID("a", "codex", "handoff", "x\x00y", "z") {
		t.Fatal("unstable or colliding source identity")
	}
}

func TestAttentionNotificationUsesStopReason(t *testing.T) {
	for _, item := range []struct {
		reason, label string
	}{
		{"stopped", "已停下，请查看"},
		{"error", "运行遇到问题"},
		{"stop_signal", "收到停止信号，请查看"},
	} {
		e := Event{
			SchemaVersion: 2, Agent: "claude-code", Kind: AttentionRequired, Reason: item.reason,
			Project: "Blip", DeviceName: "workstation", Detail: "停止原因",
		}
		if e.Title() != item.label+" · Blip · workstation · Claude Code" || e.Body() != "未命名对话\n\n请回到 Claude Code 查看并决定下一步。\n停止原因" {
			t.Fatalf("wrong notification for %s: %s", item.reason, e.Text())
		}
	}
}
