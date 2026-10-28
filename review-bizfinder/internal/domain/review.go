package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

const MaxCommentRunes = 2000

// CreateReviewRequest is the POST body. Author identity is never accepted here.
type CreateReviewRequest struct {
	Rating  int     `json:"rating"`
	Comment *string `json:"comment"`
}

// ReviewResponse is the shared review payload.
// id, user_id, and business_id are strings so JSON matches the business service.
type ReviewResponse struct {
	ID         string    `json:"id"`
	UserID     string    `json:"user_id"`
	BusinessID string    `json:"business_id"`
	Rating     int       `json:"rating"`
	Comment    *string   `json:"comment"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Normalize trims comment and turns a blank comment into nil.
func (r *CreateReviewRequest) Normalize() {
	if r.Comment == nil {
		return
	}
	trimmed := strings.TrimSpace(*r.Comment)
	if trimmed == "" {
		r.Comment = nil
		return
	}
	r.Comment = &trimmed
}

func (r *CreateReviewRequest) Validate() error {
	r.Normalize()
	return validation.ValidateStruct(r,
		validation.Field(&r.Rating, validation.Required, validation.Min(1), validation.Max(5)),
		validation.Field(&r.Comment, validation.By(optionalCommentMaxRunes)),
	)
}

func optionalCommentMaxRunes(value interface{}) error {
	comment, ok := value.(*string)
	if !ok || comment == nil {
		return nil
	}
	if utf8.RuneCountInString(*comment) > MaxCommentRunes {
		return validation.NewError("validation_rune_length_too_long", "comment is too long")
	}
	return nil
}
