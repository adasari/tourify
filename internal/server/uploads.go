package server

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"boat-tourism/internal/model"
)

const (
	previewMaxDimension    = 600
	previewJPEGQuality     = 80
	previewMaxDecodePixels = 40_000_000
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
	if previewName, err := model.PreviewMediaFilename(name); err == nil {
		_ = os.Remove(filepath.Join(uploadsDir, previewName))
	}
}

func detectLocalImageContentType(path string) string {
	f, err := os.Open(path)
	if err == nil {
		var hdr [12]byte
		n, _ := io.ReadFull(f, hdr[:])
		_ = f.Close()
		if _, ct := detectImageExt(hdr[:n]); ct != "" {
			return ct
		}
	}
	return contentTypeForExt(filepath.Ext(path))
}

func buildPreviewAsset(original model.MediaAsset) (model.MediaAsset, bool) {
	previewName, err := model.PreviewMediaFilename(original.Filename)
	if err != nil || len(original.Data) == 0 {
		return model.MediaAsset{}, false
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(original.Data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return model.MediaAsset{}, false
	}
	if int64(cfg.Width)*int64(cfg.Height) > previewMaxDecodePixels {
		return model.MediaAsset{}, false
	}

	img, _, err := image.Decode(bytes.NewReader(original.Data))
	if err != nil {
		return model.MediaAsset{}, false
	}

	orientation := 1
	if format == "jpeg" {
		orientation = readJPEGExifOrientation(original.Data)
		if orientation > 1 {
			img = applyEXIFOrientation(img, orientation)
		}
	}

	bounds := img.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return model.MediaAsset{}, false
	}

	resized := false
	dstW, dstH := srcW, srcH
	if srcW > previewMaxDimension || srcH > previewMaxDimension {
		resized = true
		if srcW >= srcH {
			dstW = previewMaxDimension
			dstH = max(1, int(math.Round(float64(srcH)*float64(previewMaxDimension)/float64(srcW))))
		} else {
			dstH = previewMaxDimension
			dstW = max(1, int(math.Round(float64(srcW)*float64(previewMaxDimension)/float64(srcH))))
		}
	}

	var target image.Image = img
	if resized {
		dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, bounds, xdraw.Over, nil)
		target = dst
	}

	var buf bytes.Buffer
	var ct string
	if isImageOpaque(target) {
		if err := jpeg.Encode(&buf, target, &jpeg.Options{Quality: previewJPEGQuality}); err != nil {
			return model.MediaAsset{}, false
		}
		ct = "image/jpeg"
	} else {
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&buf, target); err != nil {
			return model.MediaAsset{}, false
		}
		ct = "image/png"
	}

	outData := buf.Bytes()
	outCT := ct
	// Avoid bloating already-small images that needed neither downscaling nor EXIF rotation.
	if !resized && orientation <= 1 && len(outData) >= len(original.Data) {
		outData = original.Data
		outCT = original.ContentType
		if outCT == "" {
			_, outCT = detectImageExt(original.Data)
		}
	}
	if outCT == "" {
		outCT = model.ContentTypeForMediaFilename(original.Filename)
	}
	createdAt := original.CreatedAt
	if createdAt == "" {
		createdAt = time.Now().UTC().Format(time.RFC3339)
	}
	return model.MediaAsset{
		Filename:    previewName,
		ContentType: outCT,
		Data:        outData,
		SizeBytes:   int64(len(outData)),
		CreatedAt:   createdAt,
	}, true
}

func isImageOpaque(img image.Image) bool {
	if op, ok := img.(interface{ Opaque() bool }); ok {
		return op.Opaque()
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0xffff {
				return false
			}
		}
	}
	return true
}

// readJPEGExifOrientation scans APP1 EXIF headers for TIFF tag 0x0112 (Orientation).
// Returns 1 when absent or malformed.
func readJPEGExifOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return 1
	}
	pos := 2
	for pos+4 <= len(data) {
		if data[pos] != 0xff {
			return 1
		}
		for pos < len(data) && data[pos] == 0xff {
			pos++
		}
		if pos >= len(data) {
			return 1
		}
		marker := data[pos]
		pos++
		// SOS (0xDA) or EOI (0xD9): metadata segments have ended.
		if marker == 0xda || marker == 0xd9 {
			return 1
		}
		if pos+2 > len(data) {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(data) {
			return 1
		}
		segData := data[pos+2 : pos+segLen]
		pos += segLen
		if marker != 0xe1 || len(segData) < 14 || !bytes.Equal(segData[:6], []byte("Exif\x00\x00")) {
			continue
		}
		tiff := segData[6:]
		var bo binary.ByteOrder
		switch string(tiff[:2]) {
		case "II":
			bo = binary.LittleEndian
		case "MM":
			bo = binary.BigEndian
		default:
			return 1
		}
		if bo.Uint16(tiff[2:4]) != 42 {
			return 1
		}
		ifdOffset := int(bo.Uint32(tiff[4:8]))
		if ifdOffset < 8 || ifdOffset+2 > len(tiff) {
			return 1
		}
		entries := int(bo.Uint16(tiff[ifdOffset : ifdOffset+2]))
		entryPos := ifdOffset + 2
		for i := 0; i < entries && entryPos+12 <= len(tiff); i++ {
			tag := bo.Uint16(tiff[entryPos : entryPos+2])
			if tag == 0x0112 {
				val := int(bo.Uint16(tiff[entryPos+8 : entryPos+10]))
				if val >= 1 && val <= 8 {
					return val
				}
				return 1
			}
			entryPos += 12
		}
		return 1
	}
	return 1
}

func applyEXIFOrientation(src image.Image, orientation int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	var dst *image.NRGBA
	switch orientation {
	case 2, 3, 4:
		dst = image.NewNRGBA(image.Rect(0, 0, w, h))
	case 5, 6, 7, 8:
		dst = image.NewNRGBA(image.Rect(0, 0, h, w))
	default:
		return src
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := src.At(b.Min.X+x, b.Min.Y+y)
			switch orientation {
			case 2: // flip horizontal
				dst.Set(w-1-x, y, c)
			case 3: // rotate 180
				dst.Set(w-1-x, h-1-y, c)
			case 4: // flip vertical
				dst.Set(x, h-1-y, c)
			case 5: // transpose
				dst.Set(y, x, c)
			case 6: // rotate 90 CW
				dst.Set(h-1-y, x, c)
			case 7: // transverse
				dst.Set(h-1-y, w-1-x, c)
			case 8: // rotate 270 CW (90 CCW)
				dst.Set(y, w-1-x, c)
			}
		}
	}
	return dst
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
