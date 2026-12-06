package storage_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"eclat/internal/storage"
)

// saved сохраняет картинку и возвращает то, что легло на диск.
func saved(t *testing.T, l *storage.Local, src []byte) (image.Image, int) {
	t.Helper()
	url, err := l.Save(context.Background(), bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(url, ".jpg") {
		t.Fatalf("url = %q, want .jpg", url)
	}
	raw, err := os.ReadFile(filepath.Join(l.Dir(), filepath.Base(url)))
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("на диске не JPEG: %v", err)
	}
	return img, len(raw)
}

func TestSaveCompressesImages(t *testing.T) {
	l, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// Большое фото уменьшается до 1600 по длинной стороне и худеет.
	big := image.NewRGBA(image.Rect(0, 0, 3200, 2400))
	for y := 0; y < 2400; y++ {
		for x := 0; x < 3200; x++ {
			big.Set(x, y, color.RGBA{R: uint8(x / 13), G: uint8(y / 10), B: uint8((x + y) / 7), A: 255})
		}
	}
	var src bytes.Buffer
	if err := jpeg.Encode(&src, big, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	img, size := saved(t, l, src.Bytes())
	if b := img.Bounds(); b.Dx() != 1600 || b.Dy() != 1200 {
		t.Fatalf("размер = %dx%d, want 1600x1200", b.Dx(), b.Dy())
	}
	if size >= src.Len()/2 {
		t.Fatalf("файл %d байт из %d: почти не сжался", size, src.Len())
	}

	// Маленькая картинка не растягивается; прозрачный фон PNG становится белым, а не чёрным.
	small := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	var pngSrc bytes.Buffer
	if err := png.Encode(&pngSrc, small); err != nil {
		t.Fatal(err)
	}
	img, _ = saved(t, l, pngSrc.Bytes())
	if b := img.Bounds(); b.Dx() != 40 || b.Dy() != 20 {
		t.Fatalf("размер = %dx%d, want 40x20", b.Dx(), b.Dy())
	}
	if r, g, b, _ := img.At(10, 10).RGBA(); r>>8 < 250 || g>>8 < 250 || b>>8 < 250 {
		t.Fatalf("прозрачный фон стал цветом %d,%d,%d, want белый", r>>8, g>>8, b>>8)
	}

	// Не картинка и файл с сигнатурой картинки без содержимого отклоняются.
	for _, junk := range [][]byte{[]byte("<html>"), []byte("\x89PNG\r\n\x1a\nмусор"), {}} {
		if _, err := l.Save(context.Background(), bytes.NewReader(junk)); err == nil {
			t.Fatalf("принят файл %q", junk)
		}
	}
}
