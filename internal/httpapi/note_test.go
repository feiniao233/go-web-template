package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	noteapi "go-web-template/internal/httpapi/note"
	"go-web-template/internal/note"
)

func noteDependencies(repo *note.Repository) Dependencies {
	deps := testDependencies()
	deps.RegisterAPI = func(api *gin.RouterGroup) {
		noteapi.Register(api, deps.Logger, repo)
	}
	return deps
}

func TestNoteRouteValidation(t *testing.T) {
	router := NewRouter(noteDependencies(note.NewRepository(nil)))
	for _, test := range []struct {
		path   string
		status int
	}{
		{"/api/v1/notes", http.StatusServiceUnavailable},
		{"/api/v1/notes/not-a-number", http.StatusBadRequest},
		{"/api/v1/notes?page=0", http.StatusBadRequest},
		{"/api/v1/notes?page_size=101", http.StatusBadRequest},
	} {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, test.path, nil))
		require.Equal(t, test.status, res.Code, test.path)
	}
}

func TestNoteRequestValidation(t *testing.T) {
	router := NewRouter(noteDependencies(note.NewRepository(nil)))
	for _, test := range []struct {
		name   string
		body   string
		status int
	}{
		{name: "unicode title", body: `{"title":"` + strings.Repeat("中", 200) + `","content":""}`, status: http.StatusServiceUnavailable},
		{name: "title too long", body: `{"title":"` + strings.Repeat("中", 201) + `","content":""}`, status: http.StatusBadRequest},
		{name: "body too large", body: `{"title":"ok","content":"` + strings.Repeat("x", 1<<20) + `"}`, status: http.StatusRequestEntityTooLarge},
	} {
		t.Run(test.name, func(t *testing.T) {
			res := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/notes", strings.NewReader(test.body))
			req.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(res, req)
			assert.Equal(t, test.status, res.Code)
		})
	}
}

func TestNotesPagination(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               gormlogger.Default.LogMode(gormlogger.Silent),
	})
	require.NoError(t, err)
	now := time.Now().UTC()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*) FROM "notes"`)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "notes" ORDER BY id LIMIT $1 OFFSET $2`)).
		WithArgs(2, 2).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "content", "created_at", "updated_at"}).
			AddRow(3, "third", "note", now, now))
	deps := noteDependencies(note.NewRepository(db))
	res := httptest.NewRecorder()
	NewRouter(deps).ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/notes?page=2&page_size=2", nil))

	require.Equal(t, http.StatusOK, res.Code)
	var body struct {
		Code     int   `json:"code"`
		Total    int64 `json:"total"`
		Page     int   `json:"page"`
		PageSize int   `json:"page_size"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))
	assert.Equal(t, 200, body.Code)
	assert.Equal(t, int64(3), body.Total)
	assert.Equal(t, 2, body.Page)
	assert.Equal(t, 2, body.PageSize)
	require.NoError(t, mock.ExpectationsWereMet())
}
