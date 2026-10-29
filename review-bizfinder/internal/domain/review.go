package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

const (
	MaxCommentRunes   = 2000
	DefaultListLimit  = 20
	MaxListLimit      = 100
	MinListLimit      = 1
	DefaultListOffset = 0
)

// CreateReviewRequest is the POST body. Author identity is never accepted here.
type CreateReviewRequest struct {
	Rating  int     `json:"rating"`
	Comment *string `json:"comment"`
}

// ListReviewsRequest is the GET list query after parsing path and query params.
type ListReviewsRequest struct {
	BusinessID int64
	Limit      int
	Offset     int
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

// ReviewListResponse is a paginated list of reviews.
type ReviewListResponse struct {
	Items  []ReviewResponse `json:"items"`
	Limit  int              `json:"limit"`
	Offset int              `json:"offset"`
}

// NormalizeListQuery clamps limit to 1–100 (default 20) and offset to ≥ 0 (default 0).
func NormalizeListQuery(limit, offset int) (int, int) {
	if limit < MinListLimit || limit > MaxListLimit {
		if limit < MinListLimit {
			limit = DefaultListLimit
		} else {
			limit = MaxListLimit
		}
	}
	if offset < DefaultListOffset {
		offset = DefaultListOffset
	}
	return limit, offset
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
