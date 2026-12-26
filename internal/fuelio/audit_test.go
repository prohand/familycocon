// SPDX-License-Identifier: GPL-3.0-or-later

package fuelio

import (
	"io"
	"strings"
	"testing"
)

// repete : un fichier sans fin, le même texte encore et encore.
type repete struct {
	texte string
	i, lu int
}

func (r *repete) Read(b []byte) (int, error) {
	for i := range b {
		b[i] = r.texte[r.i]
		r.i = (r.i + 1) % len(r.texte)
	}
	r.lu += len(b)
	return len(b), nil
}

// Une ligne sans fin, ou des lignes de milliers de cases vides : refusées
// bien avant la fin du fichier.
func TestCSVPiege(t *testing.T) {
	const debut = "## Log\nData,Odo\n"
	for nom, c := range map[string]struct {
		texte string
		max   int
	}{
		"ligne sans fin":          {",", 1 << 20},
		"guillemets sur 2 lignes": {"\"\n\",", 1 << 20},
		"lignes très larges":      {strings.Repeat(",", 50000) + "\n", 8 << 20},
		"titres sans fin":         {"## a\n", csvMemoire},
	} {
		r := &repete{texte: c.texte}
		if _, err := LireCSV(io.MultiReader(strings.NewReader(debut), r)); err == nil {
			t.Errorf("%s : accepté", nom)
		}
		if r.lu > c.max {
			t.Errorf("%s : %d Ko lus avant le refus", nom, r.lu>>10)
		}
	}
}
