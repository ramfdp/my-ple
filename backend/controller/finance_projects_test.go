package controller

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

func TestProjectRasterValidation(t *testing.T) {
	var p, j bytes.Buffer
	im := image.NewRGBA(image.Rect(0, 0, 2, 2))
	if e := png.Encode(&p, im); e != nil {
		t.Fatal(e)
	}
	if e := jpeg.Encode(&j, im, nil); e != nil {
		t.Fatal(e)
	}
	const pngPrefix = "data:image/png;base64,"
	enc := base64.StdEncoding.EncodeToString
	for _, valid := range []string{"", pngPrefix + enc(p.Bytes()), "data:image/jpeg;base64," + enc(j.Bytes()), "data:image/webp;base64,UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA"} {
		if !validProjectImage(valid) {
			t.Errorf("valid image rejected: %.25s", valid)
		}
	}
	var wide bytes.Buffer
	png.Encode(&wide, image.NewRGBA(image.Rect(0, 0, 2049, 1)))
	for _, bad := range []string{"https://example.org/p.png", "data:image/svg+xml;base64," + enc([]byte("<svg/>")), pngPrefix + enc([]byte("<svg/>")), pngPrefix + enc(j.Bytes()), pngPrefix + enc(p.Bytes()[:40]), pngPrefix + enc(wide.Bytes()), pngPrefix + strings.Repeat("A", 350000), pngPrefix + "?"} {
		if validProjectImage(bad) {
			t.Errorf("invalid image accepted: %.25s", bad)
		}
	}
}
