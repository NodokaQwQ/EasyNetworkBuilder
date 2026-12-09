package upload

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/api"
	"github.com/gin-gonic/gin"
)

const (
	maxChunkRequestSize  = ChunkSize + 1*1024*1024
	maxUploadControlBody = 64 << 10
)

type Result struct {
	Message string
	Data    any
}

type Finalizer func(Session) (Result, error)
type OwnerResolver func(*gin.Context) string
type MergeAuthorizer func(*gin.Context, Purpose) error

type Handler struct {
	Store          *Store
	Finalizers     map[Purpose]Finalizer
	MaxSizes       map[Purpose]int64
	ResolveOwner   OwnerResolver
	AuthorizeMerge MergeAuthorizer
}

func NewHandler(store *Store, owner OwnerResolver, finalizers map[Purpose]Finalizer, maxSizes map[Purpose]int64) *Handler {
	return &Handler{Store: store, ResolveOwner: owner, Finalizers: finalizers, MaxSizes: maxSizes}
}

func (h *Handler) Init(c *gin.Context) {
	var request struct {
		Purpose  Purpose `json:"purpose" binding:"required"`
		Size     int64   `json:"size" binding:"required"`
		Filename string  `json:"filename"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		api.RespondError(c, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if _, ok := h.Finalizers[request.Purpose]; !ok {
		api.RespondError(c, http.StatusBadRequest, "unsupported upload purpose")
		return
	}
	if request.Filename == "" {
		request.Filename = string(request.Purpose) + ".zip"
	}
	session, err := h.Store.Init(h.owner(c), request.Purpose, request.Filename, request.Size, h.MaxSizes[request.Purpose])
	if err != nil {
		h.respondUploadError(c, err)
		return
	}
	api.RespondSuccess(c, gin.H{
		"upload_id":  session.ID,
		"chunk_size": ChunkSize,
		"chunks":     chunkCount(session.Metadata.Size),
	})
}

func (h *Handler) Chunk(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxChunkRequestSize)
	uploadID := c.PostForm("upload_id")
	index, err := strconv.ParseInt(c.PostForm("chunk_index"), 10, 64)
	if err != nil {
		api.RespondError(c, http.StatusBadRequest, "chunk_index must be an integer")
		return
	}
	chunk, _, err := c.Request.FormFile("chunk_data")
	if err != nil {
		api.RespondError(c, http.StatusBadRequest, fmt.Sprintf("get chunk data: %v", err))
		return
	}
	defer chunk.Close()
	if err := h.Store.SaveChunk(h.owner(c), uploadID, index, chunk); err != nil {
		h.respondUploadError(c, err)
		return
	}
	api.RespondSuccess(c, gin.H{"received": true, "chunk_index": index})
}

func (h *Handler) Merge(c *gin.Context) {
	bodyBytes, err := io.ReadAll(io.LimitReader(c.Request.Body, maxUploadControlBody+1))
	if err != nil {
		api.RespondError(c, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if int64(len(bodyBytes)) > maxUploadControlBody {
		api.RespondError(c, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(bodyBytes))

	var request struct {
		UploadID string `json:"upload_id"`
	}
	if err := json.Unmarshal(bodyBytes, &request); err != nil || request.UploadID == "" {
		api.RespondError(c, http.StatusBadRequest, "invalid request: upload_id is required")
		return
	}
	owner := h.owner(c)
	if h.AuthorizeMerge != nil {
		purpose, err := h.Store.SessionPurpose(owner, request.UploadID)
		if err != nil {
			h.respondUploadError(c, err)
			return
		}
		if err := h.AuthorizeMerge(c, purpose); err != nil {
			api.RespondError(c, http.StatusUnauthorized, err.Error())
			return
		}
	}
	result, err := h.Store.MergeAndFinalize(owner, request.UploadID, func(session Session) (Result, error) {
		finalize, ok := h.Finalizers[session.Metadata.Purpose]
		if !ok {
			return Result{}, errors.New("unsupported upload purpose")
		}
		return finalize(session)
	})
	if err != nil {
		h.respondUploadError(c, err)
		return
	}
	api.RespondSuccessMessage(c, result.Message, result.Data)
}

func (h *Handler) Cancel(c *gin.Context) {
	var request struct {
		UploadID string `json:"upload_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		api.RespondError(c, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if err := h.Store.Cancel(h.owner(c), request.UploadID); err != nil {
		h.respondUploadError(c, err)
		return
	}
	api.RespondSuccess(c, gin.H{})
}

func (h *Handler) owner(c *gin.Context) string {
	if h.ResolveOwner == nil {
		return "default"
	}
	return h.ResolveOwner(c)
}

func (h *Handler) respondUploadError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrOwnerMismatch):
		api.RespondError(c, http.StatusNotFound, ErrNotFound.Error())
	case errors.Is(err, ErrTooManyUploads), errors.Is(err, ErrStorageLimit):
		api.RespondError(c, http.StatusConflict, err.Error())
	default:
		api.RespondError(c, http.StatusBadRequest, err.Error())
	}
}
