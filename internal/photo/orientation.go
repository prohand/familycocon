// SPDX-License-Identifier: GPL-3.0-or-later

package photo

import (
	"bufio"
	"encoding/binary"
	"image"
	"io"
)

// Le sens de la photo : un téléphone garde l'image telle que le capteur l'a
// vue et note dans l'en-tête (EXIF, étiquette 0x0112) comment la tourner.
// La photo est réécrite sans cet en-tête : il faut donc la tourner ici,
// sinon un ticket pris debout s'affiche couché.

// orientation : le sens noté dans un JPEG (1 à 8) ; 1 (rien à faire) s'il
// n'y en a pas ou si l'en-tête est illisible.
func orientation(r io.Reader) int {
	b := bufio.NewReader(r)
	var x [4]byte
	if _, err := io.ReadFull(b, x[:2]); err != nil || x[0] != 0xff || x[1] != 0xd8 {
		return 1
	}
	for range 50 { // l'en-tête EXIF est dans les tout premiers blocs
		if _, err := io.ReadFull(b, x[:4]); err != nil || x[0] != 0xff {
			return 1
		}
		n := int(binary.BigEndian.Uint16(x[2:])) - 2
		if n < 0 || x[1] == 0xda || x[1] == 0xd9 { // début de l'image, ou fin
			return 1
		}
		if x[1] != 0xe1 {
			if _, err := b.Discard(n); err != nil {
				return 1
			}
			continue
		}
		bloc := make([]byte, n) // 64 Kio au plus
		if _, err := io.ReadFull(b, bloc); err != nil {
			return 1
		}
		if len(bloc) > 14 && string(bloc[:6]) == "Exif\x00\x00" {
			return sensExif(bloc[6:])
		}
	}
	return 1
}

// sensExif : l'étiquette 0x0112 du premier répertoire.
func sensExif(t []byte) int {
	var o binary.ByteOrder = binary.LittleEndian
	switch string(t[:2]) {
	case "II":
	case "MM":
		o = binary.BigEndian
	default:
		return 1
	}
	debut := int64(o.Uint32(t[4:]))
	if debut+2 > int64(len(t)) {
		return 1
	}
	n := int64(o.Uint16(t[debut:]))
	for i := range n {
		e := debut + 2 + 12*i
		if e+12 > int64(len(t)) {
			return 1
		}
		if o.Uint16(t[e:]) == 0x0112 {
			if v := int(o.Uint16(t[e+8:])); v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

// tourner : l'image remise dans le bon sens (déjà réduite : peu de mémoire).
func tourner(img *image.RGBA, sens int) *image.RGBA {
	if sens < 2 || sens > 8 {
		return img
	}
	l, h := img.Bounds().Dx(), img.Bounds().Dy()
	nl, nh := l, h
	if sens >= 5 {
		nl, nh = h, l
	}
	out := image.NewRGBA(image.Rect(0, 0, nl, nh))
	for y := range h {
		for x := range l {
			nx, ny := x, y
			switch sens {
			case 2:
				nx = l - 1 - x
			case 3:
				nx, ny = l-1-x, h-1-y
			case 4:
				ny = h - 1 - y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, l-1-x
			case 8:
				nx, ny = y, l-1-x
			}
			copy(out.Pix[out.PixOffset(nx, ny):][:4], img.Pix[img.PixOffset(x, y):][:4])
		}
	}
	return out
}
