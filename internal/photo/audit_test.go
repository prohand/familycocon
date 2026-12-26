// SPDX-License-Identifier: GPL-3.0-or-later

package photo

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"testing"
)

// leurreJPEG : Go y voit une image de 20 000 × 20 000. « FF 00 » faisait lire
// au contrôle une fausse longueur, qui sautait cette taille et tombait sur
// une autre, de 16 × 16.
func leurreJPEG() []byte {
	sof := func(cote int) []byte {
		h, l := byte(cote>>8), byte(cote)
		return []byte{0xFF, 0xC2, 0, 17, 8, h, l, h, l, 3, 1, 0x11, 0, 2, 0x11, 0, 3, 0x11, 0}
	}
	b := append([]byte{0xFF, 0xD8, 0xFF, 0x00}, sof(20000)...)
	debut := len(b)
	b = append(b, 0xFF, 0xFE, 0xFF, 0xFF) // commentaire : cache le leurre à Go
	b = append(b, bytes.Repeat([]byte{0xFF}, 4+0xFFC2-len(b))...)
	b = append(b, sof(16)...)
	b = append(b, make([]byte, debut+2+0xFFFF-len(b))...)
	return append(b, 0xFF, 0xDA, 0, 12, 3, 1, 0, 2, 0, 3, 0, 0, 0, 0)
}

func TestControlerLeurreJPEG(t *testing.T) {
	b := leurreJPEG()
	if c, _, err := image.DecodeConfig(bytes.NewReader(b)); err != nil || c.Width != 20000 {
		t.Fatalf("image d'essai : %d pixels, %v", c.Width, err)
	}
	if err := Controler(bytes.NewReader(b), PixelsMax); err == nil {
		t.Fatal("leurre accepté")
	}
}

// Un gris avec une couleur transparente est décodé en couleur : 4 fois plus
// gros. Compté comme tel ; le même sans transparence passe toujours.
func TestControlerGrisTransparent(t *testing.T) {
	gris := func(img image.Image, blocs ...string) []byte {
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		d := b.Bytes()
		out := bytes.Clone(d[:33]) // signature et IHDR
		for _, x := range blocs {
			out = binary.BigEndian.AppendUint32(out, uint32(len(x)-4))
			out = append(out, x...)
			out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE([]byte(x)))
		}
		return append(out, d[33:]...)
	}
	g8, g16 := image.NewGray(image.Rect(0, 0, 4800, 4800)), image.NewGray16(image.Rect(0, 0, 4800, 4800))
	for _, c := range []struct {
		nom     string
		d       []byte
		attendu error
	}{
		{"8 bits", gris(g8), nil},
		{"8 bits, bloc ordinaire", gris(g8, "tEXtTitre\x00x"), nil},
		{"8 bits transparent", gris(g8, "tRNS\x00\x01"), ErrTropGrande},
		{"16 bits", gris(g16), nil},
		{"16 bits transparent", gris(g16, "tEXtTitre\x00x", "tRNS\x00\x01"), ErrTropGrande},
		{"petit transparent", gris(image.NewGray(image.Rect(0, 0, 1000, 1000)), "tRNS\x00\x01"), nil},
	} {
		if err := Controler(bytes.NewReader(c.d), PixelsMax); err != c.attendu {
			t.Errorf("%s : %v, attendu %v", c.nom, err, c.attendu)
		}
	}
}
