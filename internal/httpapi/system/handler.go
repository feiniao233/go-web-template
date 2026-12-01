package system

import (
	"context"
	"maps"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"go-web-template/internal/buildinfo"
	"go-web-template/internal/health"
	"go-web-template/internal/httpapi/response"
)

type handler struct {
	checks []health.Check
}

type healthStatus struct {
	Status string `json:"status" example:"ok"`
}

type readinessStatus struct {
	Status string            `json:"status" example:"ready"`
	Checks map[string]string `json:"checks"`
}

type versionInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildTime string `json:"build_time"`
}

func Register(router *gin.Engine, checks []health.Check) {
	h := handler{checks: checks}
	router.GET("/health", h.health)
	router.GET("/ready", h.ready)
	router.GET("/version", h.version)
}

// @Summary 检查服务是否存活
// @ID getHealth
// @Tags 系统
// @Success 200 {object} response.body{data=healthStatus}
// @Router /health [get]
func (h handler) health(c *gin.Context) {
	response.Success(c, http.StatusOK, "ok", healthStatus{Status: "ok"})
}

// @Summary 检查服务依赖是否就绪
// @ID getReadiness
// @Tags 系统
// @Success 200 {object} response.body{data=readinessStatus}
// @Failure 503 {object} response.body "依赖不可用"
// @Router /ready [get]
func (h handler) ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
	defer cancel()

	statuses := make(map[string]string, len(h.checks))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, check := range h.checks {
		wg.Go(func() {
			status := "ok"
			if err := check.Ping(ctx); err != nil {
				status = "unavailable"
			}
			mu.Lock()
			statuses[check.Name] = status
			mu.Unlock()
		})
	}
	wg.Wait()

	for status := range maps.Values(statuses) {
		if status != "ok" {
			response.Error(c, http.StatusServiceUnavailable, "dependency is unavailable")
			return
		}
	}
	response.Success(c, http.StatusOK, "ok", readinessStatus{Status: "ready", Checks: statuses})
}

// @Summary 获取服务构建信息
// @ID getVersion
// @Tags 系统
// @Success 200 {object} response.body{data=versionInfo}
// @Router /version [get]
func (h handler) version(c *gin.Context) {
	response.Success(c, http.StatusOK, "ok", versionInfo{Version: buildinfo.Version, Commit: buildinfo.Commit, BuildTime: buildinfo.BuildTime})
}
