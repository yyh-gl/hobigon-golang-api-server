package dto

import (
	"time"

	"github.com/yyh-gl/hobigon-golang-api-server/app/domain/model/blog"
)

// BlogDTO : ブログ用のDTO
type BlogDTO struct {
	Title     string `gorm:"primary_key;not null"`
	Count     int    `gorm:"default:0;not null"`
	CreatedAt *time.Time
	UpdatedAt *time.Time
	DeletedAt *time.Time
}

// TableName : DBアクセスにおける対応テーブル名
func (b BlogDTO) TableName() string {
	return "blog_posts"
}

// ToDomainModel : DTOからドメインモデルへ変換
func (b BlogDTO) ToDomainModel() blog.Blog {
	return blog.Reconstruct(b.Title, b.Count)
}
