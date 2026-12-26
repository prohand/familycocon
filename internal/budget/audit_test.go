// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"strings"
	"testing"
	"time"
)

// Des centaines de milliers de colonnes occupaient le processeur 15 secondes.
func TestReleveTropLarge(t *testing.T) {
	debut := time.Now()
	for _, motif := range []string{"1;", "1;\t,", "date;"} {
		if _, _, msg := lireReleve(strings.NewReader(strings.Repeat(motif, 1<<20/len(motif)))); msg == "" {
			t.Errorf("%q : accepté", motif)
		}
	}
	if d := time.Since(debut); d > 5*time.Second {
		t.Errorf("refusé en %s", d)
	}
}
