package swagger

import (
	_ "embed"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

//go:embed swagger.json
var document []byte

func Register(router *gin.Engine, apiPrefix string) {
	spec, err := documentForPrefix(apiPrefix)
	if err != nil {
		panic("invalid embedded Swagger document: " + err.Error())
	}
	router.GET("/swagger/doc.json", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json; charset=utf-8", spec)
	})
	router.GET("/swagger/:asset", ginSwagger.WrapHandler(swaggerFiles.NewHandler()))
}

func documentForPrefix(prefix string) ([]byte, error) {
	const defaultPrefix = "/api/v1"
	if prefix == defaultPrefix {
		return document, nil
	}
	var spec struct {
		Paths map[string]jsontext.Value `json:"paths"`
		Other jsontext.Value            `json:",embed"`
	}
	if err := json.Unmarshal(document, &spec); err != nil {
		return nil, err
	}
	paths := make(map[string]jsontext.Value, len(spec.Paths))
	for route, operations := range spec.Paths {
		if relative, ok := strings.CutPrefix(route, defaultPrefix+"/"); ok {
			route = path.Join("/", prefix, relative)
		}
		paths[route] = operations
	}
	spec.Paths = paths
	return json.Marshal(&spec)
}
