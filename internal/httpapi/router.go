package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	"go-web-template/internal/health"
	"go-web-template/internal/httpapi/middleware"
	"go-web-template/internal/httpapi/response"
	"go-web-template/internal/httpapi/swagger"
	"go-web-template/internal/httpapi/system"
)

type Dependencies struct {
	Logger               *logrus.Logger
	Readiness            []health.Check
	RegisterAPI          func(*gin.RouterGroup)
	Frontend             func(*gin.Engine, string) gin.HandlerFunc
	HTTPPrefix           string
	CRUDTimeout          time.Duration
	SwaggerEnabled       bool
	GinMode              string
	CORSAllowedOrigins   []string
	CORSAllowCredentials bool
}

func NewRouter(dependencies Dependencies) http.Handler {
	gin.SetMode(dependencies.GinMode)
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(middleware.Request(dependencies.Logger), middleware.CORS(dependencies.CORSAllowedOrigins, dependencies.CORSAllowCredentials))
	notFound := func(c *gin.Context) { response.Error(c, http.StatusNotFound, "not found") }
	if dependencies.Frontend != nil {
		notFound = dependencies.Frontend(router, dependencies.HTTPPrefix)
	}
	router.NoRoute(notFound)
	router.NoMethod(func(c *gin.Context) { response.Error(c, http.StatusMethodNotAllowed, "method not allowed") })
	system.Register(router, dependencies.Readiness)
	api := router.Group(dependencies.HTTPPrefix)
	if dependencies.CRUDTimeout > 0 {
		api.Use(middleware.Deadline(dependencies.CRUDTimeout))
	}
	if dependencies.RegisterAPI != nil {
		dependencies.RegisterAPI(api)
	}
	if dependencies.SwaggerEnabled {
		swagger.Register(router, api.BasePath())
	}
	return router
}
