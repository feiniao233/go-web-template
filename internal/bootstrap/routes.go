package bootstrap

import (
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	"go-web-template/internal/httpapi"
	noteapi "go-web-template/internal/httpapi/note"
	"go-web-template/internal/note"
	"go-web-template/internal/storage"
)

func configureRoutes(routes *httpapi.Dependencies, stores *storage.Storage, logger *logrus.Logger) {
	notes := note.NewRepository(stores.Primary.ORM())
	routes.RegisterAPI = func(api *gin.RouterGroup) {
		noteapi.Register(api, logger, notes)
	}
}
