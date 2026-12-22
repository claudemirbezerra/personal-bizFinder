package business

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/gofiber/fiber/v2"
)

const (
	GetBusinessesHandlerPath    = "/businesses"
	SearchBusinessesHandlerPath = "/businesses/search"
	GetBusinessByIdHandlerPath  = "/businesses/:id"
	PostBusinessHandlerPath     = "/businesses"
)

var (
	businessService BusinessService
)

func init() {
	businessService = NewService()
}

// SetBusinessService points the HTTP handlers at svc. Integration tests use
// this after disposable Postgres and Elasticsearch are ready.
func SetBusinessService(svc BusinessService) {
	businessService = svc
}

// SearchBusinesses godoc
//
//	@Summary		Search businesses by term, category, and location
//	@Description	Word match on name and description when the index answers (case-insensitive, accents preserved, cafe does not match Cafeteria). Category is exact. location is exact city or exact state. Results are ranking_score descending, then id ascending. page defaults to 1 and size to 10. An empty match is 200 with an empty array. sort and term are accepted and ignored. When the index is unavailable, the same JSON shape is returned from the catalog, and the term matches the name only (substring). A repeat inside the lifetime may be served from the cache, and that page may be up to 120 seconds behind a fresh search.
//	@Tags			businesses
//	@Produce		json
//	@Param			q			query		string	false	"Words to find in the name or the description"
//	@Param			category	query		string	false	"Exact category"
//	@Param			location	query		string	false	"Exact city or exact state"
//	@Param			page		query		int		false	"Page number starting at 1. Non-numeric values are rejected. Values below 1 become 1"
//	@Param			size		query		int		false	"Page size. Non-numeric values are rejected. Values below 1 become 10"
//	@Success		200			{array}		domain.BusinessResponse
//	@Failure		400			{object}	common.DefaultResponse
//	@Failure		500			{object}	common.DefaultResponse
//	@Router			/businesses/search [get]
func SearchBusinesses(c *fiber.Ctx) error {
	term := strings.TrimSpace(c.Query("q"))
	category := strings.TrimSpace(c.Query("category"))
	location := strings.TrimSpace(c.Query("location"))
	pageQuery := c.Query("page")
	sizeQuery := c.Query("size")
	// sort and term are accepted and ignored for this route.

	page, err := strconv.Atoi(pageQuery)
	if pageQuery != "" && err != nil {
		return common.BadRequest(c, fmt.Sprintf("%s is not a valid integer for page", pageQuery))
	}

	size, err := strconv.Atoi(sizeQuery)
	if sizeQuery != "" && err != nil {
		return common.BadRequest(c, fmt.Sprintf("%s is not a valid integer for size", sizeQuery))
	}

	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 10
	}

	req := domain.SearchBusinessesRequest{
		Term:     term,
		Category: category,
		Location: location,
		Page:     page,
		Size:     size,
	}

	resp, err := businessService.SearchBusinesses(c.UserContext(), req)
	if err != nil {
		// Index and catalog both failed: 500 DefaultResponse, never a JSON array.
		return common.InternalServerError(c, err.Error())
	}
	if resp == nil {
		resp = []domain.BusinessResponse{}
	}

	return common.WriteJSONResponse(c, http.StatusOK, resp)
}

// GetBusinesses godoc
//
//	@Summary		List businesses
//	@Description	Search businesses by name, category and location. q matches when the name contains the value. term is an alias of q; q wins when both are set. Category must match exactly. location matches city or state exactly. Default sort is ranking (ranking_score DESC, id ASC); sort=name keeps alphabetical order. Page size defaults to 10. An empty result returns 404.
//	@Tags			businesses
//	@Produce		json
//	@Param			q			query		string	false	"Name contains"
//	@Param			term		query		string	false	"Alias of q"
//	@Param			category	query		string	false	"Business category"
//	@Param			location	query		string	false	"City or state, exact match"
//	@Param			page		query		int		false	"Page number, starting at 1"
//	@Param			size		query		int		false	"Page size. Defaults to 10"
//	@Param			sort		query		string	false	"Order: ranking (default) or name"	Enums(ranking, name)
//	@Success		200			{array}		domain.BusinessResponse
//	@Failure		400			{object}	common.DefaultResponse
//	@Failure		404
//	@Failure		500			{object}	common.DefaultResponse
//	@Router			/businesses [get]
func GetBusinesses(c *fiber.Ctx) error {
	term := queryTerm(c)
	category := strings.TrimSpace(c.Query("category"))
	location := strings.TrimSpace(c.Query("location"))
	pageQuery := c.Query("page")
	sizeQuery := c.Query("size")

	page, err := strconv.Atoi(pageQuery)
	if pageQuery != "" && err != nil {
		return common.BadRequest(c, fmt.Sprintf("%s is not a valid integer for page", pageQuery))
	}

	size, err := strconv.Atoi(sizeQuery)
	if sizeQuery != "" && err != nil {
		return common.BadRequest(c, fmt.Sprintf("%s is not a valid integer for size", sizeQuery))
	}

	sort, err := parseBusinessSort(c.Query("sort"))
	if err != nil {
		return common.BadRequest(c, err.Error())
	}

	req := domain.GetBusinessesRequest{
		Term:     term,
		Category: category,
		Location: location,
		Page:     page,
		Size:     size,
		Sort:     sort,
	}

	resp, err := businessService.GetBusinesses(c.UserContext(), req)
	if err != nil {
		return common.InternalServerError(c, err.Error())
	}

	if len(resp) == 0 {
		return common.NotFound(c)
	}

	return common.WriteJSONResponse(c, http.StatusOK, resp)
}

// GetBusinessById godoc
//
//	@Summary		Get a business by ID
//	@Description	Returns a single business. A repeat within 5 minutes may be served from the cache, and the detail may stay cached for up to 5 minutes when a ranking change is written outside this service.
//	@Tags			businesses
//	@Produce		json
//	@Param			id	path		string	true	"Business ID"
//	@Success		200	{object}	domain.BusinessResponse
//	@Failure		404
//	@Failure		500	{object}	common.DefaultResponse
//	@Router			/businesses/{id} [get]
func GetBusinessById(c *fiber.Ctx) error {
	Id := strings.TrimSpace(c.Params("id"))

	resp, err := businessService.GetBusinessById(c.UserContext(), Id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return common.NotFound(c)
		}
		return common.InternalServerError(c, err.Error())
	}

	return common.WriteJSONResponse(c, http.StatusOK, resp)
}

// PostBusiness godoc
//
//	@Summary		Create a business
//	@Description	Inserts a new business. Name, category, city, state and country are required. Requires the X-User-Id header (the realm subject UUID the gateway sets). No owner is stored.
//	@Tags			businesses
//	@Accept			json
//	@Produce		json
//	@Param			X-User-Id	header		string				true	"Realm subject UUID"
//	@Param			business	body		domain.BusinessDTO	true	"Business payload"
//	@Success		201			{object}	domain.BusinessResponse
//	@Failure		400			{object}	common.DefaultResponse
//	@Failure		401			{object}	common.DefaultResponse
//	@Failure		500			{object}	common.DefaultResponse
//	@Router			/businesses [post]
func PostBusiness(c *fiber.Ctx) error {
	var businessDTO domain.BusinessDTO
	err := json.Unmarshal(c.Body(), &businessDTO)
	if err != nil {
		return common.BadRequest(c, "Invalid request body")
	}

	err = businessDTO.Validate(http.MethodPost)
	if err != nil {
		return common.BadRequest(c, err.Error())
	}

	resp, err := businessService.InsertBusiness(c.UserContext(), businessDTO)
	if err != nil {
		return common.InternalServerError(c, err.Error())
	}

	return common.WriteJSONResponse(c, http.StatusCreated, resp)
}

func queryTerm(c *fiber.Ctx) string {
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		return q
	}
	return strings.TrimSpace(c.Query("term"))
}

func parseBusinessSort(raw string) (string, error) {
	sort := strings.TrimSpace(raw)
	if sort == "" {
		return domain.SortByRanking, nil
	}
	switch sort {
	case domain.SortByRanking, domain.SortByName:
		return sort, nil
	default:
		return "", fmt.Errorf("%s is not a valid sort", sort)
	}
}
