package dto_test

import (
	"testing"

	"github.com/yyh-gl/hobigon-golang-api-server/app/infra/dto"
)

func TestBlogDTO_ToDomainModel(t *testing.T) {
	b := dto.BlogDTO{Title: "dto-title", Count: 5}.ToDomainModel()
	if got := b.Title().String(); got != "dto-title" {
		t.Errorf("Title = %q, want \"dto-title\"", got)
	}
	if got := b.Count().Int(); got != 5 {
		t.Errorf("Count = %d, want 5", got)
	}
}
