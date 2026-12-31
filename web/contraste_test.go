// SPDX-License-Identifier: GPL-3.0-or-later

package web

import (
	"math"
	"os"
	"regexp"
	"strconv"
	"testing"
)

// luminance d'une couleur « #RRVVBB » (formule du WCAG).
func luminance(t *testing.T, c string) float64 {
	t.Helper()
	n, err := strconv.ParseUint(c[1:], 16, 32)
	if err != nil {
		t.Fatal(err)
	}
	f := func(v uint64) float64 {
		x := float64(v&255) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*f(n>>16) + 0.7152*f(n>>8) + 0.0722*f(n)
}

// Couleurs des modules : le texte (« --x-t ») se lit sur son fond (« --x »),
// 4,5:1 au moins, en clair et en sombre.
func TestContrasteDesModules(t *testing.T) {
	css, err := os.ReadFile("statique/app.css")
	if err != nil {
		t.Fatal(err)
	}
	l := regexp.MustCompile(`--([a-z]+): (#[0-9A-Fa-f]{6});\s+--([a-z]+)-t: (#[0-9A-Fa-f]{6});`).FindAllStringSubmatch(string(css), -1)
	if len(l) < 60 {
		t.Fatalf("%d couples de couleurs lus seulement", len(l))
	}
	for _, x := range l {
		if x[1] != x[3] {
			t.Errorf("couple mal lu : %s et %s", x[1], x[3])
			continue
		}
		a, b := luminance(t, x[2]), luminance(t, x[4])
		if r := (max(a, b) + 0.05) / (min(a, b) + 0.05); r < 4.5 {
			t.Errorf("%s : %s sur %s = %.2f:1, il faut 4,5", x[1], x[4], x[2], r)
		}
	}
}
