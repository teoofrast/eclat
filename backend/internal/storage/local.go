// Package storage реализует usecase.ImageStorage на локальном диске.
package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp" // чтение WebP

	"eclat/internal/domain"
)

// URLPrefix — путь, по которому HTTP-слой раздаёт сохранённые файлы.
const URLPrefix = "/uploads/"

const (
	// Фото сохраняются уменьшенными: длинная сторона не больше maxImageSide пикселей.
	// Этого хватает для страницы товара на большом экране.
	maxImageSide = 1600
	jpegQuality  = 82
	// Файл больше maxSourceBytes или картинка больше maxSourcePixels не разбирается:
	// маленький файл может разворачиваться в гигабайты памяти.
	maxSourceBytes  = 6 << 20
	maxSourcePixels = 60_000_000
)

var supportedImages = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

var errNotImage = domain.Invalid("Поддерживаются только изображения JPEG, PNG и WebP")

type Local struct{ dir string }

func NewLocal(dir string) (*Local, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Local{dir: dir}, nil
}

func (l *Local) Dir() string { return l.dir }

// Save сжимает картинку и сохраняет её как JPEG: уменьшает до maxImageSide по длинной
// стороне, поворачивает по EXIF (снимки с телефона) и отбрасывает метаданные.
// Тип определяется по содержимому файла, а не по имени или заголовку клиента.
func (l *Local) Save(_ context.Context, r io.Reader) (string, error) {
	src, err := io.ReadAll(io.LimitReader(r, maxSourceBytes+1))
	if err != nil {
		return "", err
	}
	if len(src) > maxSourceBytes {
		return "", domain.Invalid("Файл слишком большой")
	}
	if !supportedImages[http.DetectContentType(src)] {
		return "", errNotImage
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return "", errNotImage
	}
	if cfg.Width*cfg.Height > maxSourcePixels {
		return "", domain.Invalid("Слишком большое разрешение фото")
	}
	img, err := imaging.Decode(bytes.NewReader(src), imaging.AutoOrientation(true))
	if err != nil {
		return "", errNotImage
	}
	// Fit не увеличивает картинки, которые и так меньше предела.
	img = imaging.Fit(img, maxImageSide, maxImageSide, imaging.Lanczos)
	// В JPEG нет прозрачности: кладём картинку на белый фон, иначе он станет чёрным.
	if o, ok := img.(interface{ Opaque() bool }); !ok || !o.Opaque() {
		img = imaging.Overlay(imaging.New(img.Bounds().Dx(), img.Bounds().Dy(), color.White), img, image.Point{}, 1)
	}

	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	name := hex.EncodeToString(raw) + ".jpg"
	full := filepath.Join(l.dir, name)
	f, err := os.Create(full)
	if err != nil {
		return "", err
	}
	err = imaging.Encode(f, img, imaging.JPEG, imaging.JPEGQuality(jpegQuality))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(full)
		return "", err
	}
	return URLPrefix + name, nil
}

func (l *Local) Delete(_ context.Context, url string) error {
	if url == "" {
		return nil
	}
	err := os.Remove(filepath.Join(l.dir, path.Base(url)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
