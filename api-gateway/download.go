package main

import (
	"context"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	storagepb "stashr/proto/storage"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const downloadTimeout = 10 * time.Minute

type downloadHandler struct {
	storage   storagepb.StorageServiceClient
	jwtSecret []byte
}

func newDownloadHandler(storage storagepb.StorageServiceClient, jwtSecret []byte) *downloadHandler {
	return &downloadHandler{storage: storage, jwtSecret: jwtSecret}
}

// handleDownload serves GET /api/files/{file_id}/download (any file type, attachment).
func (d *downloadHandler) handleDownload(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
	d.serveFile(w, r, pathParams, false)
}

// handlePreview serves GET /api/files/{file_id}/preview (text files and images only, inline).
func (d *downloadHandler) handlePreview(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
	d.serveFile(w, r, pathParams, true)
}

func (d *downloadHandler) serveFile(w http.ResponseWriter, r *http.Request, pathParams map[string]string, inlinePreview bool) {
	authHeader := r.Header.Get("Authorization")
	if !d.validToken(authHeader) {
		writeError(w, http.StatusUnauthorized, codes.Unauthenticated, "Missing or invalid Authorization header")
		return
	}

	fileID := strings.TrimSpace(pathParams["file_id"])
	if fileID == "" {
		writeError(w, http.StatusBadRequest, codes.InvalidArgument, "Missing file ID")
		return
	}

	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(downloadTimeout))

	ctx, cancel := context.WithTimeout(r.Context(), downloadTimeout)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", authHeader)

	stream, err := d.storage.DownloadFile(ctx, &storagepb.DownloadFileRequest{FileId: fileID})
	if err != nil {
		writeGRPCError(w, err)
		return
	}

	// First message from storage-service contains file metadata (after AC 2.5.1 ownership check).
	first, err := stream.Recv()
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	meta := first.GetMetadata()
	if meta == nil {
		writeError(w, http.StatusInternalServerError, codes.Internal, "Missing file metadata in download stream")
		return
	}

	mimeType := strings.TrimSpace(meta.GetMimeType())
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	// AC 2.5.3: browser preview is restricted to text files and images.
	if inlinePreview && !isPreviewableMime(mimeType) {
		writeError(w, http.StatusUnsupportedMediaType, codes.InvalidArgument, "Direct browser preview is only supported for text files and images")
		return
	}

	dispositionType := "attachment"
	if inlinePreview {
		dispositionType = "inline"
	}
	if cd := mime.FormatMediaType(dispositionType, map[string]string{"filename": meta.GetName()}); cd != "" {
		w.Header().Set("Content-Disposition", cd)
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if meta.GetSizeBytes() > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(meta.GetSizeBytes(), 10))
	}

	// Stream chunks directly to the HTTP response.
	for {
		msg, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			st := status.Convert(recvErr)
			log.Printf("download stream interrupted for file %s: %v", fileID, st.Message())
			return
		}
		if chunk := msg.GetChunk(); len(chunk) > 0 {
			if _, writeErr := w.Write(chunk); writeErr != nil {
				return
			}
		}
	}
}

func isPreviewableMime(mimeType string) bool {
	base := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	if strings.HasPrefix(base, "text/") {
		return true
	}
	switch base {
	case "application/json",
		"application/xml",
		"image/png",
		"image/jpeg",
		"image/gif",
		"image/webp":
		return true
	default:
		return false
	}
}

func (d *downloadHandler) validToken(authHeader string) bool {
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return false
	}
	token, err := jwt.Parse(strings.TrimPrefix(authHeader, "Bearer "), func(*jwt.Token) (any, error) {
		return d.jwtSecret, nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	return err == nil && token.Valid
}
