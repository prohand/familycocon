// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
)

// Une seule lettre : « Tapez au moins 2 lettres » (et aucun module n'est
// interrogé) ; deux lettres sans résultat : « Rien trouvé ».
func TestChercherDeuxLettres(t *testing.T) {
	a, _, marie := familleTest(t)
	var appels atomic.Int32 // lu ici, compté par le serveur
	a.AjouterRecherche("notes", func(ctx context.Context, c *Contexte, q string) ([]Resultat, error) {
		appels.Add(1)
		return nil, nil
	})
	_, p := marie.get("/chercher?q=a")
	if !strings.Contains(p, "Tapez au moins 2 lettres") || strings.Contains(p, "Rien trouvé") || appels.Load() != 0 {
		t.Fatalf("une lettre (%d appels) :\n%s", appels.Load(), p)
	}
	if _, p = marie.get("/chercher?q=ab"); !strings.Contains(p, "Rien trouvé") || strings.Contains(p, "Tapez au moins") || appels.Load() != 1 {
		t.Fatalf("deux lettres (%d appels) :\n%s", appels.Load(), p)
	}
	if _, p = marie.get("/chercher"); strings.Contains(p, "Rien trouvé") || strings.Contains(p, "Tapez au moins") {
		t.Fatal("message sans recherche")
	}
}
