package event

import (
	"fmt"
	"strings"
)

// Title formats the notification heading shared by all harnesses and event versions.
func (e Event) Title() string {
	var label string
	switch e.Kind {
	case TurnCompleted:
		label = "完成"
	case InputRequested, ApprovalRequested:
		label = "需要输入"
	case AttentionRequired:
		switch e.Reason {
		case "error":
			label = "运行遇到问题"
		case "stop_signal":
			label = "收到停止信号，请查看"
		default:
			label = "已停下，请查看"
		}
	}
	title := label + " · " + LimitBytes(e.Project, 120)
	if e.DeviceName != "" {
		title += " · " + LimitBytes(e.DeviceName, 128)
	}
	return title + " · " + e.AgentName()
}

// Select a display name after the delivery-time lookup. SessionTitle holds
// the recorded name so an untitled queued event can still pick up a later rename.
func (e Event) displaySessionTitle() string {
	if title := strings.TrimSpace(e.SessionTitle); title != "" {
		return title
	}
	if e.Agent == "antigravity" {
		project := NormalizeSessionTitle(e.Project)
		if project == "" {
			project = e.AgentName()
		}
		return project + " 对话"
	}
	return "未命名对话"
}

// Body contains the conversation title, local event time, and information needed
// for a response. Full event metadata remains available in the webhook payload.
func (e Event) Body() string {
	var text strings.Builder
	text.WriteString(e.displaySessionTitle())
	if !e.OccurredAt.IsZero() {
		text.WriteString("\n时间：" + e.OccurredAt.Local().Format("2006-01-02 15:04:05 -07:00"))
	}
	switch e.Kind {
	case TurnCompleted:
		if detail := strings.TrimSpace(e.Detail); detail != "" {
			text.WriteString("\n\n" + LimitBytes(detail, 4000))
		}
	case InputRequested:
		for _, question := range e.Questions {
			text.WriteString("\n\n" + question.Text)
			for index, option := range question.Options {
				fmt.Fprintf(&text, "\n%s. %s", optionLetter(index), option)
			}
		}
	case ApprovalRequested:
		text.WriteString("\n\n请在 " + e.AgentName() + " 中确认审批。")
	case AttentionRequired:
		text.WriteString("\n\n请回到 " + e.AgentName() + " 查看并决定下一步。")
		if e.Detail != "" {
			text.WriteString("\n" + LimitBytes(e.Detail, 1500))
		}
	}
	return text.String()
}

func (e Event) Text() string { return e.Title() + "\n" + e.Body() }

func optionLetter(index int) string {
	label := ""
	for index++; index > 0; index = (index - 1) / 26 {
		label = string(rune('A'+(index-1)%26)) + label
	}
	return label
}
