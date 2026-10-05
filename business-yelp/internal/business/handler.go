package business

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/claudemirbezera/business-yelp/internal/common"
	"github.com/claudemirbezera/business-yelp/internal/domain"
	"github.com/gofiber/fiber/v2"
)

const (
	GetBusinessesHandlerPath   = "/businesses"
	GetBusinessByIdHandlerPath = "/businesses/:id"
	PostBusinessHandlerPath    = "/businesses"
)

var (
	businessService BusinessService
)

func init() {
	businessService = NewService()
}

func GetBusinesses(c *fiber.Ctx) error {
	// TODO implement the logic to get businesses
	term := c.Query("term")
	category := c.Query("category")
	location := c.Query("location")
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

	req := domain.GetBusinessesRequest{
		Term:     term,
		Category: category,
		Location: location,
		Page:     page,
		Size:     size,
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
