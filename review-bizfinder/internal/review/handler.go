package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/claudemirbezera/review-bizfinder/internal/common"
	"github.com/claudemirbezera/review-bizfinder/internal/domain"
	"github.com/claudemirbezera/review-bizfinder/internal/repository/postgres"
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/gofiber/fiber/v2"
)

const (
	PostReviewHandlerPath = "/businesses/:businessId/reviews"
	userIDHeader          = "X-User-Id"
)

var reviewService ReviewService

func init() {
	reviewService = NewService()
}

// PostReview godoc
//
//	@Summary		Create a review
//	@Description	Creates a review for a business. Author comes from X-User-Id only.
//	@Tags			reviews
//	@Accept			json
//	@Produce		json
//	@Param			businessId	path		string						true	"Business ID"
//	@Param			X-User-Id	header		string						true	"Trusted author id"
//	@Param			review		body		domain.CreateReviewRequest	true	"Review payload"
//	@Success		201			{object}	domain.ReviewResponse
//	@Failure		400			{object}	common.DefaultResponse
//	@Failure		401			{object}	common.DefaultResponse
//	@Failure		404
//	@Failure		409			{object}	common.DefaultResponse
//	@Failure		500			{object}	common.DefaultResponse
//	@Router			/businesses/{businessId}/reviews [post]
func PostReview(c *fiber.Ctx) error {
	userID, err := requireUserID(c)
	if err != nil {
		return common.Unauthorized(c, err.Error())
	}

	businessID, err := parsePositiveInt64(c.Params("businessId"), "businessId")
	if err != nil {
		return common.BadRequest(c, err.Error())
	}

	var req domain.CreateReviewRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return common.BadRequest(c, "Invalid request body")
	}

	resp, err := reviewService.Create(c.UserContext(), userID, businessID, req)
	if err != nil {
		return mapCreateError(c, err)
	}

	return common.WriteJSONResponse(c, http.StatusCreated, resp)
}

func requireUserID(c *fiber.Ctx) (int64, error) {
	raw := strings.TrimSpace(c.Get(userIDHeader))
	if raw == "" {
		return 0, fmt.Errorf("X-User-Id header is required")
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("X-User-Id is invalid")
	}
	return id, nil
}

func parsePositiveInt64(raw, field string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("%s is required", field)
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%s is not a valid positive integer", field)
	}
	return id, nil
}

func mapCreateError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, postgres.ErrConflict):
		return common.Conflict(c, err.Error())
	case errors.Is(err, postgres.ErrBusinessNotFound):
		return common.NotFound(c)
	case errors.Is(err, postgres.ErrUserNotFound):
		return common.BadRequest(c, err.Error())
	case isValidationError(err):
		return common.BadRequest(c, err.Error())
	default:
		return common.InternalServerError(c, err.Error())
	}
}

func isValidationError(err error) bool {
	var verrs validation.Errors
	return errors.As(err, &verrs)
}
