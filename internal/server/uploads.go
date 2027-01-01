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
	"strings"
	"sync"
	"time"

	"boat-tourism/internal/model"
)

func detectImageExt(data []byte) (ext string, contentType string) {
	if len(data) < 12 {
		return "", ""
	}
	if data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return "jpg", "image/jpeg"
	}
	if bytes.Equal(data[:8], []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}) {
		return "png", "image/png"
	}
	if string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "webp", "image/webp"
	}
	return "", ""
}

func parseImageUpload(w http.ResponseWriter, r *http.Request) (asset model.MediaAsset, src string, status int, err error) {
	r.Body = http.MaxBytesReader(w, r.Body, model.MaxUploadBytes)
	data, readErr := io.ReadAll(r.Body)
	if readErr != nil {
		var maxErr *http.MaxBytesError
		if errors.As(readErr, &maxErr) {
			return model.MediaAsset{}, "", http.StatusRequestEntityTooLarge, fmt.Errorf("Upload exceeds the %d MB limit.", model.MaxUploadBytes/(1024*1024))
		}
		return model.MediaAsset{}, "", http.StatusBadRequest, errors.New("Could not read uploaded image.")
	}
	ext, contentType := detectImageExt(data)
	if ext == "" {
		return model.MediaAsset{}, "", http.StatusBadRequest, errors.New("Unsupported image format. Upload a valid JPG, PNG, or WebP image.")
	}
	rnd := make([]byte, 6)
	_, _ = rand.Read(rnd)
	filename := fmt.Sprintf("photo-%d-%s.%s", time.Now().UnixMilli(), hex.EncodeToString(rnd), ext)
	asset = model.MediaAsset{
		Filename:    filename,
		ContentType: contentType,
		Data:        data,
		SizeBytes:   int64(len(data)),
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	}
	return asset, "uploads/" + filename, http.StatusCreated, nil
}

func writeLocalUploadFile(uploadsDir, filename string, data []byte) error {
	clean, err := model.ValidateMediaFilename(filename)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(uploadsDir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(uploadsDir, ".upload-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpPath)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpPath, filepath.Join(uploadsDir, clean)); err != nil {
		cleanup()
		return err
	}
	return nil
}

func resolveLocalUploadPath(uploadsDir, filename string) (string, bool) {
	clean, err := model.ValidateMediaFilename(filename)
	if err != nil {
		return "", false
	}
	realBase, err := filepath.EvalSymlinks(uploadsDir)
	if err != nil {
		return "", false
	}
	realTarget, err := filepath.EvalSymlinks(filepath.Join(uploadsDir, clean))
	if err != nil {
		return "", false
	}
	if !strings.HasPrefix(realTarget, realBase+string(filepath.Separator)) {
		return "", false
	}
	info, err := os.Stat(realTarget)
	if err != nil || info.IsDir() {
		return "", false
	}
	return realTarget, true
}

func uploadFilenameFromSrc(src string) (string, bool) {
	if !strings.HasPrefix(src, "uploads/") {
		return "", false
	}
	clean, err := model.ValidateMediaFilename(strings.TrimPrefix(src, "uploads/"))
	if err != nil {
		return "", false
	}
	return clean, true
}

func removeUploadedFile(src, uploadsDir string) {
	name, ok := uploadFilenameFromSrc(src)
	if !ok {
		return
	}
	_ = os.Remove(filepath.Join(uploadsDir, name))
}

type hydrateCall struct {
	done  chan struct{}
	asset *model.MediaAsset
	err   error
}

// uploadHydrator deduplicates concurrent DB fetches when multiple requests hit
// the same cold upload filename simultaneously after a restart or redeploy.
type uploadHydrator struct {
	mu    sync.Mutex
	calls map[string]*hydrateCall
}

func newUploadHydrator() *uploadHydrator {
	return &uploadHydrator{calls: make(map[string]*hydrateCall)}
}

func (h *uploadHydrator) do(key string, fn func() (*model.MediaAsset, error)) (*model.MediaAsset, error) {
	h.mu.Lock()
	if existing, ok := h.calls[key]; ok {
		h.mu.Unlock()
		<-existing.done
		return existing.asset, existing.err
	}
	call := &hydrateCall{done: make(chan struct{})}
	h.calls[key] = call
	h.mu.Unlock()

	call.asset, call.err = fn()
	close(call.done)

	h.mu.Lock()
	delete(h.calls, key)
	h.mu.Unlock()

	return call.asset, call.err
}
