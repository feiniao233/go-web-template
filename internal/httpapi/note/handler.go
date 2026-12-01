package noteapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	"go-web-template/internal/httpapi/response"
	"go-web-template/internal/note"
)

type handler struct {
	logger     *logrus.Logger
	repository *note.Repository
}

type input struct {
	// 去除首尾空白后必须为 1 到 200 个字符。
	Title string `json:"title" validate:"required" minLength:"1" maxLength:"200" example:"会议记录"`
	// 最多 10000 个 UTF-8 字节。
	Content string `json:"content"`
}

func decode(c *gin.Context) (input, bool) {
	defer c.Request.Body.Close()
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	var values input
	if err := decoder.Decode(&values); err != nil {
		writeDecodeError(c, err)
		return input{}, false
	}
	if err := decoder.Decode(&struct{}{}); err == nil {
		response.Error(c, http.StatusBadRequest, "body must contain one JSON object")
		return input{}, false
	} else if !errors.Is(err, io.EOF) {
		writeDecodeError(c, err)
		return input{}, false
	}
	values.Title = strings.TrimSpace(values.Title)
	if values.Title == "" || utf8.RuneCountInString(values.Title) > 200 || len(values.Content) > 10000 {
		response.Error(c, http.StatusBadRequest, "title is required (max 200 characters); content max 10000 bytes")
		return input{}, false
	}
	return values, true
}

func writeDecodeError(c *gin.Context, err error) {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		response.Error(c, http.StatusRequestEntityTooLarge, "request body is too large")
		return
	}
	response.Error(c, http.StatusBadRequest, "invalid JSON body")
}

func id(c *gin.Context) (int64, bool) {
	value, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || value <= 0 {
		response.Error(c, http.StatusBadRequest, "id must be a positive integer")
		return 0, false
	}
	return value, true
}

func pagination(c *gin.Context) (int, int, bool) {
	page, pageSize := 1, 20
	var err error
	if value := c.Query("page"); value != "" {
		page, err = strconv.Atoi(value)
		if err != nil || page <= 0 {
			response.Error(c, http.StatusBadRequest, "page must be a positive integer")
			return 0, 0, false
		}
	}
	if value := c.Query("page_size"); value != "" {
		pageSize, err = strconv.Atoi(value)
		if err != nil || pageSize <= 0 || pageSize > 100 {
			response.Error(c, http.StatusBadRequest, "page_size must be between 1 and 100")
			return 0, 0, false
		}
	}
	if page > int(^uint(0)>>1)/pageSize {
		response.Error(c, http.StatusBadRequest, "page is too large")
		return 0, 0, false
	}
	return page, pageSize, true
}

// @Summary 分页列出笔记
// @ID listNotes
// @Tags 笔记
// @Param page query int false "页码" minimum(1) default(1)
// @Param page_size query int false "每页条数" minimum(1) maximum(100) default(20)
// @Success 200 {object} response.pageBody{data=[]note.Note}
// @Failure 400 {object} response.body "分页参数无效"
// @Failure 503 {object} response.body "数据库不可用或数据库操作超时"
// @Router /api/v1/notes [get]
func (h handler) list(c *gin.Context) {
	page, pageSize, ok := pagination(c)
	if !ok {
		return
	}
	notes, total, err := h.repository.List(c.Request.Context(), page, pageSize)
	if err != nil {
		h.writeError(c, err)
		return
	}
	response.Page(c, "ok", notes, total, page, pageSize)
}

// @Summary 获取笔记
// @ID getNote
// @Tags 笔记
// @Param id path int64 true "笔记 ID" minimum(1)
// @Success 200 {object} response.body{data=note.Note}
// @Failure 400 {object} response.body "ID 无效"
// @Failure 404 {object} response.body "笔记不存在"
// @Failure 503 {object} response.body "数据库不可用或数据库操作超时"
// @Router /api/v1/notes/{id} [get]
func (h handler) get(c *gin.Context) {
	noteID, ok := id(c)
	if !ok {
		return
	}
	n, err := h.repository.Get(c.Request.Context(), noteID)
	if err != nil {
		h.writeError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "ok", n)
}

// @Summary 创建笔记
// @ID createNote
// @Tags 笔记
// @Accept json
// @Param note body input true "笔记内容"
// @Success 201 {object} response.body{data=note.Note}
// @Failure 400 {object} response.body "请求体或字段无效"
// @Failure 413 {object} response.body "请求体超过 1 MiB"
// @Failure 503 {object} response.body "数据库不可用或数据库操作超时"
// @Router /api/v1/notes [post]
func (h handler) create(c *gin.Context) {
	values, ok := decode(c)
	if !ok {
		return
	}
	n, err := h.repository.Create(c.Request.Context(), note.Values{Title: values.Title, Content: values.Content})
	if err != nil {
		h.writeError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "created", n)
}

// @Summary 更新笔记
// @ID updateNote
// @Tags 笔记
// @Accept json
// @Param id path int64 true "笔记 ID" minimum(1)
// @Param note body input true "笔记内容"
// @Success 200 {object} response.body{data=note.Note}
// @Failure 400 {object} response.body "ID、请求体或字段无效"
// @Failure 404 {object} response.body "笔记不存在"
// @Failure 413 {object} response.body "请求体超过 1 MiB"
// @Failure 503 {object} response.body "数据库不可用或数据库操作超时"
// @Router /api/v1/notes/{id} [put]
func (h handler) update(c *gin.Context) {
	noteID, ok := id(c)
	if !ok {
		return
	}
	values, ok := decode(c)
	if !ok {
		return
	}
	n, err := h.repository.Update(c.Request.Context(), noteID, note.Values{Title: values.Title, Content: values.Content})
	if err != nil {
		h.writeError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "ok", n)
}

// @Summary 删除笔记
// @ID deleteNote
// @Tags 笔记
// @Param id path int64 true "笔记 ID" minimum(1)
// @Success 200 {object} response.body "已删除，data 为 null"
// @Failure 400 {object} response.body "ID 无效"
// @Failure 404 {object} response.body "笔记不存在"
// @Failure 503 {object} response.body "数据库不可用或数据库操作超时"
// @Router /api/v1/notes/{id} [delete]
func (h handler) delete(c *gin.Context) {
	noteID, ok := id(c)
	if !ok {
		return
	}
	if err := h.repository.Delete(c.Request.Context(), noteID); err != nil {
		h.writeError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "deleted", nil)
}

func (h handler) writeError(c *gin.Context, err error) {
	if errors.Is(err, note.ErrNotFound) {
		response.Error(c, http.StatusNotFound, err.Error())
		return
	}
	h.logger.WithError(err).Error("note operation failed")
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(c.Request.Context().Err(), context.DeadlineExceeded) {
		response.Error(c, http.StatusServiceUnavailable, "database operation timed out")
		return
	}
	response.Error(c, http.StatusServiceUnavailable, "database is unavailable")
}
