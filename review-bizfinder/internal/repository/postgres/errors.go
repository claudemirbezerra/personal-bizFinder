package postgres

import "errors"

var (
	ErrConflict         = errors.New("review already exists for this user and business")
	ErrBusinessNotFound = errors.New("business not found")
	ErrReviewNotFound   = errors.New("review not found")
)
