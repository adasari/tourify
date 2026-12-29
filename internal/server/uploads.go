package server

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"boat-tourism/internal/model"
)

var safeUploadFilename = regexp.MustCompile(`^[a-zA-Z0-9_.-]+\.(jpg|jpeg|png|webp)$`)

func detectImageExt(data []byte) string {
	if len(data) < 12 {
		return ""
	}
	if data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return "jpg"
	}
	if bytes.Equal(data[:8], []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}) {
		return "png"
	}
	if string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "webp"
	}
	return ""
}

func saveImageUpload(w http.ResponseWriter, r *http.Request, uploadsDir string) (filename string, src string, status int, err error) {
	r.Body = http.MaxBytesReader(w, r.Body, model.MaxUploadBytes)
	data, readErr := io.ReadAll(r.Body)
	if readErr != nil {
		var maxErr *http.MaxBytesError
		if errors.As(readErr, &maxErr) {
			return "", "", http.StatusRequestEntityTooLarge, fmt.Errorf("Upload exceeds the %d MB limit.", model.MaxUploadBytes/(1024*1024))
		}
		return "", "", http.StatusBadRequest, errors.New("Could not read uploaded image.")
	}
	ext := detectImageExt(data)
	if ext == "" {
		return "", "", http.StatusBadRequest, errors.New("Unsupported image format. Upload a valid JPG, PNG, or WebP image.")
	}
	if err := os.MkdirAll(uploadsDir, 0o755); err != nil {
		return "", "", http.StatusInternalServerError, errors.New("Could not prepare uploads folder.")
	}
	rnd := make([]byte, 6)
	_, _ = rand.Read(rnd)
	filename = fmt.Sprintf("photo-%d-%s.%s", time.Now().UnixMilli(), hex.EncodeToString(rnd), ext)
	if err := os.WriteFile(filepath.Join(uploadsDir, filename), data, 0o644); err != nil {
		return "", "", http.StatusInternalServerError, errors.New("Could not save uploaded image.")
	}
	return filename, "uploads/" + filename, http.StatusCreated, nil
}

func removeUploadedFile(src, uploadsDir string) {
	if !strings.HasPrefix(src, "uploads/") {
		return
	}
	name := filepath.Base(src)
	if !safeUploadFilename.MatchString(name) {
		return
	}
	_ = os.Remove(filepath.Join(uploadsDir, name))
}
