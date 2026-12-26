package dao

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/yyh-gl/hobigon-golang-api-server/app"
	"github.com/yyh-gl/hobigon-golang-api-server/app/domain/gateway"
	modelB "github.com/yyh-gl/hobigon-golang-api-server/app/domain/model/blog"
	"github.com/yyh-gl/hobigon-golang-api-server/app/domain/model/pokemon"
	modelS "github.com/yyh-gl/hobigon-golang-api-server/app/domain/model/slack"
	modelT "github.com/yyh-gl/hobigon-golang-api-server/app/domain/model/task"
)

// TODO: It's strange that this file is under the dao package, so fix it.

// slackHTTPClient : リダイレクトは追従せず、エラーとして扱う
// otelhttpはURL全体をトレースに記録し、秘密情報であるWebHook URLが漏れるため使用しない
var slackHTTPClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("unexpected redirect")
	},
}

// slackPayload : Incoming Webhookのリクエストボディ
type slackPayload struct {
	Username string `json:"username,omitempty"`
	Channel  string `json:"channel,omitempty"`
	Text     string `json:"text,omitempty"`
}

type slack struct{}

// NewSlack : Slack用のゲートウェイを取得
func NewSlack() gateway.Slack {
	return &slack{}
}

// send : Slackに通知を送信
func (s slack) send(ctx context.Context, data modelS.Slack) error {
	err := s.post(ctx, data)
	if err != nil && !app.IsTest() {
		return fmt.Errorf("failed to send slack message: %w", err)
	}
	return nil
}

// post : Incoming WebhookへPOST
func (s slack) post(ctx context.Context, data modelS.Slack) error {
	body, err := json.Marshal(slackPayload{
		Username: data.Username,
		Channel:  data.Channel,
		Text:     data.Text,
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, data.GetWebHookURL(), bytes.NewReader(body))
	if err != nil {
		return withoutURL(err)
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := slackHTTPClient.Do(req)
	if err != nil {
		return withoutURL(err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode >= http.StatusBadRequest {
		resBody, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
		return fmt.Errorf("slack returned status %d: %s", res.StatusCode, resBody)
	}
	return nil
}

// withoutURL : エラーからURLを除去（WebHook URLは秘密情報のためログに残さない）
func withoutURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}
	return err
}

// SendTasks : Slack にタスクを送信
func (s slack) SendTasks(ctx context.Context, todayTasks []modelT.Task, dueOverTasks []modelT.Task) error {
	data := modelS.Slack{
		Username: "まりお",
		Channel:  "00_today_tasks",
	}

	data.Text = data.CreateTaskMessage(todayTasks, dueOverTasks)

	if err := s.send(ctx, data); err != nil {
		return err
	}
	return nil
}

// SendLikeNotification : Slack にいいね（ブログ）通知を送信
func (s slack) SendLikeNotification(ctx context.Context, blog modelB.Blog) error {
	data := modelS.Slack{
		Username: "くりぼー",
		Channel:  "51_tech_blog",
		Text:     modelS.EscapeText(blog.CreateLikeMessage()),
	}

	if err := s.send(ctx, data); err != nil {
		return err
	}
	return nil
}

func (s slack) SendPokemonEvents(ctx context.Context, events []pokemon.Notification) error {
	text := "<https://www.pokemon-card.com/info/#event|ポケカイベント通知>：\n"
	if len(events) == 0 {
		text += "新しいイベント情報はありません。"
	} else {
		for _, e := range events {
			text += "・" + modelS.EscapeText(e.Title())
			if e.IsImportantEvent() {
				text += ":star2:"
			}
			text += "\n"
		}
	}

	data := modelS.Slack{
		Username: "まりお",
		Channel:  "03_pokemon",
		Text:     text,
	}

	if err := s.send(ctx, data); err != nil {
		return err
	}
	return nil
}
