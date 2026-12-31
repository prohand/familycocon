// SPDX-License-Identifier: GPL-3.0-or-later

package photo

import (
	"bytes"
	"testing"
)

// Une photo « 24 Mpx » d'iPhone (5 712 × 4 284, couleurs réduites de moitié)
// fait 24,5 millions de pixels et 37 Mo décodée : acceptée. 48 Mpx : non.
func TestPhoto24Mpx(t *testing.T) {
	entete := func(l, h int) []byte {
		return []byte{0xFF, 0xD8, 0xFF, 0xC0, 0, 17, 8, byte(h >> 8), byte(h), byte(l >> 8), byte(l), 3, 1, 0x22, 0, 2, 0x11, 0, 3, 0x11, 0}
	}
	if err := Controler(bytes.NewReader(entete(5712, 4284)), PixelsMax); err != nil {
		t.Errorf("24 Mpx refusée : %v", err)
	}
	if err := Controler(bytes.NewReader(entete(8064, 6048)), PixelsMax); err != ErrTropGrande {
		t.Errorf("48 Mpx : %v", err)
	}
}
