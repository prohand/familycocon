// SPDX-License-Identifier: GPL-3.0-or-later

package photo

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

// jpegTourne : une photo 40×20, moitié gauche rouge, avec ce sens en EXIF.
func jpegTourne(t *testing.T, sens byte) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := range 20 {
		for x := range 40 {
			c := color.RGBA{0, 0, 255, 255}
			if x < 20 {
				c = color.RGBA{255, 0, 0, 255}
			}
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	exif := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	exif[len(exif)-7] = sens
	n := len(exif) + 2
	out := append([]byte{0xff, 0xd8, 0xff, 0xe1, byte(n >> 8), byte(n)}, exif...)
	return append(out, b.Bytes()[2:]...)
}

// Photo prise téléphone debout : redressée.
func TestSensDeLaPhoto(t *testing.T) {
	for sens, attendu := range map[byte]struct {
		l, h           int
		rougeX, rougeY int
	}{1: {40, 20, 5, 10}, 3: {40, 20, 35, 10}, 6: {20, 40, 10, 5}, 8: {20, 40, 10, 35}, 99: {40, 20, 5, 10}} {
		j, err := Preparer(jpegTourne(t, sens))
		if err != nil {
			t.Fatal(err)
		}
		img, err := jpeg.Decode(bytes.NewReader(j))
		if err != nil {
			t.Fatal(err)
		}
		r, _, bleu, _ := img.At(attendu.rougeX, attendu.rougeY).RGBA()
		if img.Bounds().Dx() != attendu.l || img.Bounds().Dy() != attendu.h || r < bleu {
			t.Errorf("sens %d : %v, rouge %d bleu %d", sens, img.Bounds(), r>>8, bleu>>8)
		}
	}
	// En-têtes abîmés : jamais de panne.
	b := jpegTourne(t, 6)
	for i := range 80 {
		orientation(bytes.NewReader(b[:i]))
	}
}
