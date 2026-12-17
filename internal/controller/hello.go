package controller

import (
	"context"

	"goempty/internal/controller/response"
	"goempty/internal/entity"
	"goempty/internal/service"

	"github.com/gin-gonic/gin"
)

// HelloController handles greeting requests.
type HelloController struct {
	helloService *service.HelloService
}

// NewHelloController creates a controller with its service dependency.
func NewHelloController(helloService *service.HelloService) *HelloController {
	return &HelloController{helloService: helloService}
}

// Hello returns a greeting as JSON.
// @Summary Get a greeting
// @Description Per peer IP, the bucket holds 20 requests and refills at 10 requests per second.
// @Tags hello
// @Produce json
// @Success 200 {object} response.Response[entity.HelloResponse] "Greeting returned successfully; code is 0"
// @Failure 400 {object} response.Response[any] "Request rate exceeded for this IP (100007) or internal error (-1), data is null"
// @Header all {string} X-Request-ID "Request ID"
// @Router /goempty/v1/hello [get]
func (h *HelloController) Hello(c *gin.Context) {
	response.Success(c, entity.HelloResponse{Message: h.helloService.Hello()})
}

// PublishEvent submits a greeting for in-process handling.
// @Summary Submit a hello event
// @Tags hello
// @Produce json
// @Success 200 {object} response.Response[any] "Event accepted for asynchronous processing, data is null"
// @Failure 400 {object} response.Response[any] "Event submission failed"
// @Header all {string} X-Request-ID "Request ID"
// @Router /goempty/v1/hello/event [post]
func (h *HelloController) PublishEvent(c *gin.Context) {
	if err := h.helloService.PublishGreeting(c.Request.Context()); err != nil {
		response.RespondError(c, err)
		return
	}
	response.Success[any](c, nil)
}

// PublishMessage publishes one hello greeting message to Kafka.
// @Summary Publish a hello message
// @Tags hello
// @Accept json
// @Produce json
// @Param request body entity.HelloGreetingMessage true "Greeting message"
// @Success 200 {object} response.Response[entity.HelloResponse] "Message published successfully; code is 0"
// @Failure 400 {object} response.Response[any] "Invalid request or publish failure"
// @Header all {string} X-Request-ID "Request ID"
// @Router /goempty/v1/hello/message [post]
func (h *HelloController) PublishMessage(c *gin.Context) {
	var message entity.HelloGreetingMessage
	if err := c.ShouldBindJSON(&message); err != nil {
		response.RespondError(c, entity.ErrInvalidArgument)
		return
	}
	if err := h.helloService.PublishGreetingMessage(c.Request.Context(), message); err != nil {
		response.RespondError(c, err)
		return
	}
	response.Success(c, entity.HelloResponse{Message: message.Message})
}

// GetGreeting looks up a greeting using Redis.
// @Summary Get a cached greeting
// @Tags hello
// @Produce json
// @Param id path int true "Greeting ID" minimum(1) example(1)
// @Success 200 {object} response.Response[entity.Greeting] "Greeting found"
// @Failure 400 {object} response.Response[any] "Invalid ID, greeting not found or internal error"
// @Header all {string} X-Request-ID "Request ID"
// @Router /goempty/v1/hello/cache/{id} [get]
func (h *HelloController) GetGreeting(c *gin.Context) {
	respondGreeting(c, h.helloService.GetGreeting)
}

// GetGreetings returns cached greetings indexed by ID, omitting missing rows.
// @Summary Get cached greetings by ID
// @Tags hello
// @Produce json
// @Param ids query []int true "Positive IDs, repeated as ids=1&ids=2. Duplicates are merged." collectionFormat(multi)
// @Success 200 {object} response.Response[map[int64]entity.Greeting] "Greetings by ID, missing IDs omitted"
// @Failure 400 {object} response.Response[any] "Invalid IDs or internal error"
// @Header all {string} X-Request-ID "Request ID"
// @Router /goempty/v1/hello/cache/batch [get]
func (h *HelloController) GetGreetings(c *gin.Context) {
	var query struct {
		IDs []int64 `form:"ids" binding:"min=1,dive,gt=0"`
	}
	if err := c.ShouldBindQuery(&query); err != nil {
		response.RespondError(c, entity.ErrInvalidArgument)
		return
	}
	greetings, err := h.helloService.GetGreetings(c.Request.Context(), query.IDs)
	if err != nil {
		response.RespondError(c, err)
		return
	}
	response.Success(c, greetings)
}

// GetGreetingWithRefresh returns a greeting and refreshes stale hits in the background.
// @Summary Get a cached greeting with asynchronous refresh
// @Tags hello
// @Produce json
// @Param id path int true "Greeting ID" minimum(1) example(1)
// @Success 200 {object} response.Response[entity.Greeting] "Greeting found"
// @Failure 400 {object} response.Response[any] "Invalid ID, greeting not found or internal error"
// @Header all {string} X-Request-ID "Request ID"
// @Router /goempty/v1/hello/cache/refresh/{id} [get]
func (h *HelloController) GetGreetingWithRefresh(c *gin.Context) {
	respondGreeting(c, h.helloService.GetGreetingWithRefresh)
}

func respondGreeting(c *gin.Context, get func(context.Context, int64) (*entity.Greeting, error)) {
	var uri struct {
		ID int64 `uri:"id" binding:"gt=0"`
	}
	if err := c.ShouldBindUri(&uri); err != nil {
		response.RespondError(c, entity.ErrInvalidArgument)
		return
	}
	greeting, err := get(c.Request.Context(), uri.ID)
	if err != nil {
		response.RespondError(c, err)
		return
	}
	response.Success(c, greeting)
}
