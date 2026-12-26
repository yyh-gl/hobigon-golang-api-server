package cli

import (
	"context"

	"github.com/urfave/cli/v3"
	"github.com/yyh-gl/hobigon-golang-api-server/app"
	"github.com/yyh-gl/hobigon-golang-api-server/app/log"
	"github.com/yyh-gl/hobigon-golang-api-server/app/usecase"
)

// Notification : Notification用CLIサービスのインターフェース
type Notification interface {
	NotifyTodayTasksToSlack(ctx context.Context, cmd *cli.Command) error
	NotifyPokemonEventToSlack(ctx context.Context, cmd *cli.Command) error
	NotifyToLINE(ctx context.Context, cmd *cli.Command) error
}

type notification struct {
	u usecase.Notification
}

// NewNotification : Notification用CLIサービスを取得
func NewNotification(u usecase.Notification) Notification {
	return &notification{
		u: u,
	}
}

// NotifyTodayTasksToSlack : 今日のタスク一覧をSlackに通知
func (n notification) NotifyTodayTasksToSlack(ctx context.Context, cmd *cli.Command) error {
	ctx = context.WithValue(ctx, app.ContextKeyCLI, cmd)

	if _, err := n.u.NotifyTodayTasksToSlack(ctx); err != nil {
		log.Error(ctx, err)
		return err
	}
	return nil
}

// NotifyPokemonEventToSlack : ポケモンカードのイベント情報をSlackに通知
func (n notification) NotifyPokemonEventToSlack(ctx context.Context, cmd *cli.Command) error {
	ctx = context.WithValue(ctx, app.ContextKeyCLI, cmd)

	if _, err := n.u.NotifyPokemonEvent(ctx); err != nil {
		log.Error(ctx, err)
		return err
	}
	return nil
}

// NotifyToLINE : 指定されたBot・メッセージキーでLINEに通知
func (n notification) NotifyToLINE(ctx context.Context, cmd *cli.Command) error {
	ctx = context.WithValue(ctx, app.ContextKeyCLI, cmd)

	botKey := cmd.String("bot-key")
	messageKey := cmd.String("message-key")
	if err := n.u.NotifyToLINE(ctx, botKey, messageKey); err != nil {
		log.Error(ctx, err)
		return err
	}
	return nil
}
