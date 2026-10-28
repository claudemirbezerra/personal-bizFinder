package domain

import "time"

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
