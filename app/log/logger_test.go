package log_test

import (
	"context"
	"errors"
	"testing"

	"github.com/yyh-gl/hobigon-golang-api-server/app/log"
)

func TestInfo_doesNotPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Info panicked: %v", r)
		}
	}()
	log.NewLogger()
	log.Info(context.Background(), "test message")
}

func TestError_doesNotPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Error panicked: %v", r)
		}
	}()
	log.NewLogger()
	log.Error(context.Background(), errors.New("test error"))
}
