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
	PostReviewHandlerPath           = "/businesses/:businessId/reviews"
	GetReviewsByBusinessHandlerPath = "/businesses/:businessId/reviews"
	GetReviewByIDHandlerPath        = "/reviews/:id"
	userIDHeader                    = "X-User-Id"
)

var reviewService ReviewService = NewService()

// SetOnReviewChanged injects the ranking (or other) hook into the package-level
// ReviewServiceImpl used by HTTP handlers. nil resets to NopReviewChanged.
func SetOnReviewChanged(hook ReviewChangedHook) {
	impl, ok := reviewService.(*ReviewServiceImpl)
	if !ok || impl == nil {
		return
	}
	impl.SetOnReviewChanged(hook)
}

// PostReview godoc
//
//	@Summary		Create a review
//	@Description	Creates a review for a business. Author comes from X-User-Id only. On 201, business avg_rating, review_count, and ranking_score are refreshed in the same transaction.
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

// GetReviewsByBusiness godoc
//
//	@Summary		List reviews for a business
//	@Description	Returns reviews newest-first. Unknown business ids return an empty list.
//	@Tags			reviews
//	@Produce		json
//	@Param			businessId	path		string	true	"Business ID"
//	@Param			limit		query		int		false	"Page size (1-100, default 20)"
//	@Param			offset		query		int		false	"Offset (>= 0, default 0)"
//	@Success		200			{object}	domain.ReviewListResponse
//	@Failure		400			{object}	common.DefaultResponse
//	@Failure		500			{object}	common.DefaultResponse
//	@Router			/businesses/{businessId}/reviews [get]
func GetReviewsByBusiness(c *fiber.Ctx) error {
	businessID, err := parsePositiveInt64(c.Params("businessId"), "businessId")
	if err != nil {
		return common.BadRequest(c, err.Error())
	}

	limit, err := parseOptionalInt(c.Query("limit"), "limit")
	if err != nil {
		return common.BadRequest(c, err.Error())
	}
	offset, err := parseOptionalInt(c.Query("offset"), "offset")
	if err != nil {
		return common.BadRequest(c, err.Error())
	}

	resp, err := reviewService.ListByBusiness(c.UserContext(), domain.ListReviewsRequest{
		BusinessID: businessID,
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		return common.InternalServerError(c, err.Error())
	}

	return common.WriteJSONResponse(c, http.StatusOK, resp)
}

// GetReviewByID godoc
//
//	@Summary		Get a review by ID
//	@Description	Returns a single review. Unknown ids return 404.
//	@Tags			reviews
//	@Produce		json
//	@Param			id	path		string	true	"Review ID"
//	@Success		200	{object}	domain.ReviewResponse
//	@Failure		400	{object}	common.DefaultResponse
//	@Failure		404
//	@Failure		500	{object}	common.DefaultResponse
//	@Router			/reviews/{id} [get]
func GetReviewByID(c *fiber.Ctx) error {
	id := strings.TrimSpace(c.Params("id"))
	if _, err := parsePositiveInt64(id, "id"); err != nil {
		return common.BadRequest(c, err.Error())
	}

	resp, err := reviewService.GetByID(c.UserContext(), id)
	if err != nil {
		if errors.Is(err, postgres.ErrReviewNotFound) {
			return common.NotFound(c)
		}
		return common.InternalServerError(c, err.Error())
	}

	return common.WriteJSONResponse(c, http.StatusOK, resp)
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

// parseOptionalInt returns 0 when raw is empty so NormalizeListQuery can apply defaults.
func parseOptionalInt(raw, field string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s is not a valid integer", field)
	}
	return value, nil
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
