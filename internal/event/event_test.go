package event

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestHumanNotificationFormats(t *testing.T) {
	occurredAt := time.Unix(1, 0).UTC()
	bodyPrefix := "优化通知展示\n时间：" + occurredAt.Local().Format("2006-01-02 15:04:05 -07:00")
	const lastReply = "已完成通知展示。\n保留回复中的换行。"
	questions := []Question{
		{Text: "请选择通知渠道", Options: []string{"飞书：团队群", "Gotify：手机提醒", "Webhook", "企业微信"}},
		{Text: "启用测试？", Options: []string{"是", "否"}},
	}
	for _, source := range []struct {
		agent, name string
		version     int
	}{
		{"codex", "Codex", 1},
		{"codex", "Codex", 2},
		{"antigravity", "Antigravity", 2},
		{"claude-code", "Claude Code", 2},
		{"hermes", "Hermes", 2},
		{"dsh", "DSH", 2},
		{"future-agent", "future-agent", 2},
	} {
		for _, entry := range []struct {
			kind        Kind
			label, body string
		}{
			{TurnCompleted, "完成", bodyPrefix + "\n\n" + lastReply},
			{InputRequested, "需要输入", bodyPrefix + "\n\n请选择通知渠道\nA. 飞书：团队群\nB. Gotify：手机提醒\nC. Webhook\nD. 企业微信\n\n启用测试？\nA. 是\nB. 否"},
			{ApprovalRequested, "需要输入", bodyPrefix + "\n\n请在 " + source.name + " 中确认审批。"},
		} {
			t.Run(fmt.Sprintf("%s/v%d/%s", source.agent, source.version, entry.kind), func(t *testing.T) {
				e := Event{
					SchemaVersion: source.version, Agent: source.agent, Kind: entry.kind,
					Project: "Blip", SessionTitle: "  优化通知展示  ", DeviceName: "开发工作站",
					SessionID: "private-session", TurnID: "private-turn", OccurredAt: occurredAt,
					Detail: lastReply, Questions: questions,
				}
				wantTitle := entry.label + " · Blip · 开发工作站 · " + source.name
				if e.Title() != wantTitle || e.Body() != entry.body || e.Text() != wantTitle+"\n"+entry.body {
					t.Fatalf("wrong human notification: title=%q body=%q text=%q", e.Title(), e.Body(), e.Text())
				}
			})
		}
	}
}

func TestCompletionDetailsAreOptionalAndBounded(t *testing.T) {
	const base = "对话"
	for _, schema := range []int{1, 2} {
		e := Event{SchemaVersion: schema, Kind: TurnCompleted, SessionTitle: base}
		if e.Body() != base {
			t.Fatalf("schema %d added text without a reply: %q", schema, e.Body())
		}
		e.Detail = " \n\t "
		if e.Body() != base {
			t.Fatalf("schema %d added blank reply content", schema)
		}
		e.Detail = strings.Repeat("最后回复🙂", 1000)
		body := e.Body()
		if !utf8.ValidString(body) || !strings.HasSuffix(body, "…") || !strings.HasPrefix(body, base+"\n\n") || len(body)-len(base)-2 > 4000 {
			t.Fatalf("schema %d did not safely bound reply content", schema)
		}
		if e.Detail != strings.Repeat("最后回复🙂", 1000) {
			t.Fatal("rendering changed the structured event")
		}
	}
}

func TestAntigravityUnnamedConversationDisplay(t *testing.T) {
	for _, tc := range []struct{ project, want string }{
		{"  项目\n一  ", "项目 一 对话"},
		{" \t ", "Antigravity 对话"},
	} {
		e := Event{Agent: "antigravity", Kind: TurnCompleted, Project: tc.project}
		if got := e.Body(); got != tc.want {
			t.Errorf("body with project %q = %q, want %q", tc.project, got, tc.want)
		}
	}
}

func TestNotificationTitleRemainsBoundedUTF8(t *testing.T) {
	e := Event{Kind: TurnCompleted, Project: strings.Repeat("项目🙂", 100), SessionTitle: "会话标题"}
	if title := e.Title(); !utf8.ValidString(title) || len(title) > len("完成 · ")+120+len(" · Codex") || !strings.HasSuffix(title, "… · Codex") {
		t.Fatalf("long Unicode project broke title bound: %q", title)
	}
	e.DeviceName = strings.Repeat("设备🙂", 100)
	title := e.Title()
	parts := strings.Split(title, " · ")
	if !utf8.ValidString(title) || len(parts) != 4 || len(parts[1]) > 120 || len(parts[2]) > 128 || !strings.HasSuffix(parts[1], "…") || !strings.HasSuffix(parts[2], "…") || parts[3] != "Codex" {
		t.Fatalf("long Unicode project or device broke title bound: %q", title)
	}
}

func TestNotificationTimeUsesLocalEventTime(t *testing.T) {
	originalLocal := time.Local
	t.Cleanup(func() { time.Local = originalLocal })
	e := Event{Kind: TurnCompleted, SessionTitle: "对话", OccurredAt: time.Date(2026, 11, 6, 20, 3, 4, 0, time.UTC)}
	for _, entry := range []struct {
		offset int
		want   string
	}{
		{8 * 60 * 60, "对话\n时间：2026-11-07 04:03:04 +08:00"},
		{-(4*60 + 30) * 60, "对话\n时间：2026-11-06 15:33:04 -04:30"},
	} {
		time.Local = time.FixedZone("test-local", entry.offset)
		if body := e.Body(); body != entry.want {
			t.Fatalf("event time was not converted to local time: got %q, want %q", body, entry.want)
		}
	}
	e.OccurredAt = time.Time{}
	if body := e.Body(); body != "对话" {
		t.Fatalf("zero event time should be omitted: %q", body)
	}
}

func TestLegacyEventsWithoutSessionTitleRemainValid(t *testing.T) {
	e := Event{SchemaVersion: 1, ID: ID("legacy"), Agent: "codex", Kind: InputRequested, OccurredAt: time.Unix(1, 0).UTC(), SessionID: "session", TurnID: "turn", Project: "project", Detail: "legacy verbose detail"}
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	wantBody := "未命名对话\n时间：" + e.OccurredAt.Local().Format("2006-01-02 15:04:05 -07:00")
	if e.Title() != "需要输入 · project · Codex" || e.Body() != wantBody {
		t.Fatal("legacy notification did not use the conversation fallback")
	}
	data, err := json.Marshal(e)
	if err != nil || strings.Contains(string(data), "session_title") || strings.Contains(string(data), "device_name") {
		t.Fatalf("empty metadata fields must remain optional: %s %v", data, err)
	}
	e.DeviceName, e.SessionTitle = "开发机", "优化通知展示"
	data, err = json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var restored Event
	if err = json.Unmarshal(data, &restored); err != nil || restored.DeviceName != e.DeviceName || restored.SessionTitle != e.SessionTitle || restored.ID != e.ID || restored.Detail != e.Detail {
		t.Fatalf("structured event lost metadata or identity: %+v %v", restored, err)
	}
	e.SessionTitle = " \t\n "
	if e.Body() != wantBody {
		t.Fatal("blank conversation title did not use fallback")
	}
}
