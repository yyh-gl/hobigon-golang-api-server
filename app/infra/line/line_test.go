package line

import (
	"context"
	"errors"
	"testing"

	modelLine "github.com/yyh-gl/hobigon-golang-api-server/app/domain/model/line"
)

func TestSendMessage_UsesContext(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("SON_LINE_BOT_CHANNEL_ACCESS_TOKEN", "dummy")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := NewLINE().SendMessage(ctx, "son", modelLine.LINE{Text: "test"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("SendMessage() error = %v, want context.Canceled", err)
	}
}
