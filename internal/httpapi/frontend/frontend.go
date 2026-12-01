package frontend

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"

	"go-web-template/internal/httpapi/response"
)

//go:embed dist/*
var assets embed.FS

func Handler(apiPrefix string) gin.HandlerFunc {
	dist, _ := fs.Sub(assets, "dist")
	return serve(dist, apiPrefix, false)
}

func RegisterUI(router *gin.Engine, apiPrefix string, notesEnabled bool) gin.HandlerFunc {
	router.GET("/frontend-config.json", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"apiPrefix": apiPrefix, "notesEnabled": notesEnabled})
	})
	dist, _ := fs.Sub(assets, "dist/app")
	if _, err := fs.Stat(dist, "index.html"); err != nil {
		return Handler(apiPrefix)
	}
	return serve(dist, apiPrefix, true)
}

func serve(dist fs.FS, apiPrefix string, bundled bool) gin.HandlerFunc {
	files := http.FileServer(http.FS(dist))
	return func(c *gin.Context) {
		requestPath := c.Request.URL.Path
		if bundled && strings.HasPrefix(requestPath, "/assets/") &&
			(c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead) {
			files.ServeHTTP(c.Writer, c.Request)
			return
		}
		if requestPath == "/swagger" || strings.HasPrefix(requestPath, "/swagger/") ||
			(apiPrefix != "" && (requestPath == apiPrefix || strings.HasPrefix(requestPath, apiPrefix+"/"))) {
			response.Error(c, http.StatusNotFound, "not found")
			return
		}
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			response.Error(c, http.StatusNotFound, "not found")
			return
		}
		name := strings.TrimPrefix(path.Clean(c.Request.URL.Path), "/")
		if name == "." {
			name = "index.html"
		}
		if _, err := fs.Stat(dist, name); err != nil {
			c.Request.URL.Path = "/"
		}
		if bundled {
			c.Header("Cache-Control", "no-cache")
		}
		files.ServeHTTP(c.Writer, c.Request)
	}
}
