package business

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/claudemirbezera/business-yelp/internal/common"
	"github.com/claudemirbezera/business-yelp/internal/domain"
	"github.com/gofiber/fiber/v2"
)

const (
	GetBusinessesHandlerPath     = "/businesses"
	GetBusinessesByIdHandlerPath = "/businesses/:id"
	PostBusinessHandlerPath      = "/businesses"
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
