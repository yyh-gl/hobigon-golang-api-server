package usecase

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gocolly/colly/v2"
	"github.com/yyh-gl/hobigon-golang-api-server/app/domain/gateway"
	"github.com/yyh-gl/hobigon-golang-api-server/app/domain/model/line"
	"github.com/yyh-gl/hobigon-golang-api-server/app/domain/model/pokemon"
	"github.com/yyh-gl/hobigon-golang-api-server/app/domain/model/task"
	"github.com/yyh-gl/hobigon-golang-api-server/app/log"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// Notification : Notification用ユースケースのインターフェース
type Notification interface {
	NotifyTodayTasksToSlack(ctx context.Context) (int, error)
	NotifyPokemonEvent(ctx context.Context) (int, error)
	NotifyToLINE(ctx context.Context, botKey, messageKey string) error
}

type notification struct {
	tg  gateway.Task
	sg  gateway.Slack
	lg  gateway.LINE
	lmc gateway.LINEMessageConfig
}

// NewNotification : Notification用ユースケースを取得
func NewNotification(
	tg gateway.Task,
	sg gateway.Slack,
	lg gateway.LINE,
	lmc gateway.LINEMessageConfig,
) Notification {
	return &notification{
		tg:  tg,
		sg:  sg,
		lg:  lg,
		lmc: lmc,
	}
}

var nowFunc = time.Now

// TODO: 通知内容のコンテンツ数を返すようにする（ex. タスク一覧通知の場合はタスクの数）

// NotifyTodayTasksToSlack : 今日のタスク一覧をSlackに通知
func (n notification) NotifyTodayTasksToSlack(ctx context.Context) (int, error) {
	now := nowFunc()

	activeTasks, err := n.tg.FetchActiveTasks(ctx)
	if err != nil {
		return 0, fmt.Errorf("taskGateway.FetchActiveTasks()内でのエラー: %w", err)
	}

	deadTasks := activeTasks.GetDeadTasks(now)
	for _, t := range deadTasks.GetToDoTasks() {
		if err := n.tg.UpdateTaskStatus(ctx, t, task.StatusDoing); err != nil {
			log.Error(ctx, err)
		}
	}

	approachingTasks := activeTasks.GetToDoTasks().GetDeadlineApproachingTasks(now)
	for _, t := range approachingTasks {
		if err := n.tg.UpdateTaskStatus(ctx, t, task.StatusDoing); err != nil {
			log.Error(ctx, err)
		}
	}

	keyTasks := append(activeTasks.GetDoingTasks().ExcludeDeadTasks(now), approachingTasks...)

	if err := n.sg.SendTasks(ctx, keyTasks, deadTasks); err != nil {
		return 0, fmt.Errorf("slackGateway.SendTasks()内でのエラー: %w", err)
	}

	return len(keyTasks) + len(deadTasks), nil
}

// NotifyPokemonEvent : Notify event notifications about Pokemon card to Slack.
func (n notification) NotifyPokemonEvent(ctx context.Context) (int, error) {
	notifications, err := crawlNotifications(ctx, pokemonInfoURL)
	if err != nil {
		return 0, err
	}

	events := extractNewEventNotifications(notifications, nowFunc())
	if err := n.sg.SendPokemonEvents(ctx, events); err != nil {
		return 0, err
	}

	return len(events), nil
}

// NotifyToLINE : 指定されたBot・メッセージキーでLINEに通知
func (n notification) NotifyToLINE(ctx context.Context, botKey, messageKey string) error {
	msg, err := n.lmc.GetMessage(ctx, messageKey)
	if err != nil {
		return fmt.Errorf("lineMessageConfigGateway.GetMessage(): %w", err)
	}
	return n.lg.SendMessage(ctx, botKey, line.LINE{Text: msg})
}

// pokemonInfoURL : ポケモンカード公式サイトのお知らせ一覧
const pokemonInfoURL = "https://www.pokemon-card.com/info"

func crawlNotifications(ctx context.Context, url string) ([]pokemon.Notification, error) {
	c := colly.NewCollector(colly.StdlibContext(ctx))
	c.WithTransport(otelhttp.NewTransport(http.DefaultTransport))

	var events []pokemon.Notification
	invalidNum := 0
	c.OnHTML("li.List_item a div.List_body", func(e *colly.HTMLElement) {
		strs := strings.Split(e.Text, "\n")
		if len(strs) < 4 {
			invalidNum++
			log.Error(ctx, fmt.Errorf("unexpected format of pokemon notification: %q", e.Text))
			return
		}
		events = append(events, pokemon.NewNotification(
			strings.TrimSpace(strs[1]),
			strings.TrimSpace(strs[2]),
			strings.TrimSpace(strs[3]),
		))
	})

	if err := c.Visit(url); err != nil {
		return nil, err
	}

	// 1件も読み取れない場合はサイトの構造が変わった可能性が高く、「新着なし」と区別する
	if len(events) == 0 && invalidNum > 0 {
		return nil, fmt.Errorf("failed to parse all %d pokemon notifications", invalidNum)
	}
	return events, nil
}

func extractNewEventNotifications(notifications []pokemon.Notification, now time.Time) []pokemon.Notification {
	existenceMap := make(map[string]struct{})
	events := make([]pokemon.Notification, 0, len(notifications))
	for _, n := range notifications {
		if !n.IsEventCategory() {
			continue
		}

		if _, ok := existenceMap[n.Title()]; ok {
			continue
		}

		if n.IsReceivedInToday(now) || n.IsReceivedInYesterday(now) {
			events = append(events, n)
			existenceMap[n.Title()] = struct{}{}
		}
	}
	return events
}
