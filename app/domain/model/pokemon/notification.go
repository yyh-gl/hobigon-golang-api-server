package pokemon

import (
	"strings"
	"time"
)

type Notification struct {
	category string
	title    string
	date     string
}

// jst : お知らせの日付は日本時間のため、実行環境のタイムゾーンによらず日本時間で比較する
var jst = time.FixedZone("Asia/Tokyo", 9*60*60)

// importantEventKeywords are the keywords to judge whether the event is important or not.
var importantEventKeywords = []string{
	"シティリーグ",
}

func NewNotification(category, title, date string) Notification {
	return Notification{
		category: category,
		title:    title,
		date:     date,
	}
}

func (n Notification) Title() string {
	return n.title
}

func (n Notification) IsEventCategory() bool {
	return n.category == "イベント"
}

func (n Notification) IsReceivedInToday(now time.Time) bool {
	today := now.In(jst).Format("2006.1.2")
	return n.date == today
}

func (n Notification) IsReceivedInYesterday(now time.Time) bool {
	yesterday := now.In(jst).AddDate(0, 0, -1).Format("2006.1.2")
	return n.date == yesterday
}

func (n Notification) IsImportantEvent() bool {
	for _, keyword := range importantEventKeywords {
		if strings.Contains(n.title, keyword) {
			return true
		}
	}
	return false
}
