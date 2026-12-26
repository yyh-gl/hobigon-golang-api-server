package slack

import (
	"fmt"
	"os"
	"strings"

	"github.com/yyh-gl/hobigon-golang-api-server/app/domain/model/task"
)

// Slack : Slackを表すドメインモデル
// TODO: ドメインモデル貧血症を治す
type Slack struct {
	Username string
	// TODO: enum化
	Channel string
	Text    string
}

// GetWebHookURL : WebHook URLを取得
func (s Slack) GetWebHookURL() (webHookURL string) {
	switch s.Channel {
	case "00_today_tasks":
		return os.Getenv("WEBHOOK_URL_TO_00")
	case "03_pokemon":
		return os.Getenv("WEBHOOK_URL_TO_03")
	case "51_tech_blog":
		return os.Getenv("WEBHOOK_URL_TO_51")
	}
	return ""
}

// CreateTaskMessage : タスク通知用のメッセージを作成
// FIXME: Trello -> Notion への移行を突貫工事で作ったのでリファクタ推奨
func (s Slack) CreateTaskMessage(cautionTasks []task.Task, deadTasks []task.Task) string {
	if len(cautionTasks) == 0 && len(deadTasks) == 0 {
		return ":tada: 今日のタスクは全て片付いています！お疲れ様でした :tada:"
	}

	return ":mario2: Key Tasks :mario2:\n" + createTaskLines(cautionTasks) +
		"\n\n:space_invader: Dead Tasks :space_invader:\n" + createTaskLines(deadTasks)
}

// createTaskLines : タスクを1行ずつ番号付きで列挙
func createTaskLines(tasks []task.Task) string {
	var lines strings.Builder
	for i, t := range tasks {
		due := "なるはや"
		if t.Deadline != nil {
			due = t.Deadline.Format("2006-01-02")
		}
		fmt.Fprintf(&lines, "%d: <%s|%s> :alarm_clock:`%s`\n", i+1, t.ShortURL, EscapeText(t.Title), due)
	}
	return lines.String()
}

// textEscaper : Slackの制御文字を置換
// ref: https://docs.slack.dev/messaging/formatting-message-text/#escaping
var textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// EscapeText : 外部から取得した文字列を、Slackのメッセージに安全に埋め込める形へ変換
func EscapeText(s string) string {
	return textEscaper.Replace(s)
}
