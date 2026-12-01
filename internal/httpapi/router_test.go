package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go-web-template/internal/httpapi/response"
)

func testDependencies() Dependencies {
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	return Dependencies{
		Logger:     logger,
		HTTPPrefix: "/api/v1", GinMode: "test", CORSAllowedOrigins: []string{"*"},
	}
}

func TestRouterResponseShapeAndBoundaries(t *testing.T) {
	router := NewRouter(testDependencies())
	for _, test := range []struct {
		path   string
		status int
	}{
		{"/health", http.StatusOK},
		{"/ready", http.StatusOK},
		{"/version", http.StatusOK},
		{"/api/v1/missing", http.StatusNotFound},
	} {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, test.path, nil))
		require.Equal(t, test.status, res.Code, test.path)
		require.NotEmpty(t, res.Header().Get("X-Request-ID"))
		assert.Equal(t, "nosniff", res.Header().Get("X-Content-Type-Options"))
		var body map[string]any
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))
		assert.Equal(t, float64(test.status), body["code"])
		assert.Contains(t, body, "msg")
		assert.Contains(t, body, "data")
		assert.NotContains(t, body, "success")
		assert.NotContains(t, body, "datas")
		if test.status >= 400 {
			assert.Nil(t, body["data"])
		}
		if test.path == "/version" {
			data, ok := body["data"].(map[string]any)
			require.True(t, ok)
			assert.Equal(t, "dev", data["version"])
			assert.Contains(t, data, "commit")
			assert.Contains(t, data, "build_time")
		}
	}
}

func TestCORSPreflight(t *testing.T) {
	router := NewRouter(testDependencies())
	req := httptest.NewRequest(http.MethodOptions, "/health", nil)
	req.Header.Set("Origin", "https://client.example")
	req.Header.Set("Access-Control-Request-Method", http.MethodGet)
	req.Header.Set("Access-Control-Request-Headers", "Authorization")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	assert.Equal(t, http.StatusNoContent, res.Code)
	assert.Equal(t, "*", res.Header().Get("Access-Control-Allow-Origin"))
	assert.Contains(t, res.Header().Get("Access-Control-Allow-Methods"), "GET")
	assert.Contains(t, res.Header().Get("Access-Control-Allow-Headers"), "Authorization")

	req = httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("Origin", "https://client.example")
	res = httptest.NewRecorder()
	router.ServeHTTP(res, req)
	assert.Contains(t, res.Header().Get("Access-Control-Expose-Headers"), "X-Request-Id")
}

func TestCreatedAndDeletedResponseCodes(t *testing.T) {
	for _, test := range []struct {
		httpStatus int
		msg        string
	}{
		{http.StatusCreated, "created"},
		{http.StatusOK, "deleted"},
	} {
		res := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(res)
		response.Success(c, test.httpStatus, test.msg, nil)
		assert.Equal(t, test.httpStatus, res.Code)
		var body struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))
		assert.Equal(t, test.httpStatus, body.Code)
		assert.Equal(t, test.msg, body.Msg)
	}
}
