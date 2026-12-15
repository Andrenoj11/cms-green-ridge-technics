package imaging

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func encode(t *testing.T, img image.Image, asPNG bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	var err error
	if asPNG {
		err = png.Encode(&buf, img)
	} else {
		err = jpeg.Encode(&buf, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestResizesLargePhotosToJPEG(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3000, 1500))
	for i := range src.Pix {
		src.Pix[i] = 0xff
	}
	res, err := Process(encode(t, src, true), 1200)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mime != "image/jpeg" || res.Width != 1200 || res.Height != 600 {
		t.Fatalf("got %s %dx%d", res.Mime, res.Width, res.Height)
	}
}

func TestKeepsTransparencyAsPNG(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	src.Set(1, 1, color.NRGBA{R: 255, A: 128})
	res, err := Process(encode(t, src, true), 2400)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mime != "image/png" {
		t.Fatalf("transparent image should stay PNG, got %s", res.Mime)
	}
}

func TestRejectsNonImages(t *testing.T) {
	for _, input := range [][]byte{[]byte("<svg onload=alert(1)>"), []byte("%PDF-1.7"), {0xff, 0xd8, 0xff, 0x00}} {
		if _, err := Process(input, 2400); err == nil {
			t.Errorf("expected error for %q", input[:4])
		}
	}
}

func TestOrientationSwapsDimensions(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	src.Set(0, 0, color.RGBA{R: 255, A: 255})
	out := applyOrientation(src, 6) // rotate 90° clockwise
	if b := out.Bounds(); b.Dx() != 2 || b.Dy() != 4 {
		t.Fatalf("got %v", b)
	}
	if r, _, _, _ := out.At(1, 0).RGBA(); r == 0 {
		t.Fatal("top-left pixel should move to the top-right")
	}
}
