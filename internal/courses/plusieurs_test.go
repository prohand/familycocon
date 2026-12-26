// SPDX-License-Identifier: GPL-3.0-or-later

package courses

import (
	"slices"
	"strings"
	"testing"
)

func TestSeparer(t *testing.T) {
	for s, veut := range map[string][]string{
		"poivre et sel": {"poivre et sel"}, "1,5 kg de pommes": {"1,5 kg de pommes"},
		"pain, 1,5 kg de pommes et 6 œufs":      {"pain", "1,5 kg de pommes", "6 œufs"},
		"du pain,des œufs , de l'eau; un melon": {"pain", "œufs", "eau", "melon"},
		"pain, lait, et beurre,":                {"pain", "lait", "beurre"},
	} {
		if l := separer(s); !slices.Equal(l, veut) {
			t.Errorf("%s : %q", s, l)
		}
	}
}

func TestAjouterPlusieurs(t *testing.T) {
	a, n, id := nouvelleFamille(t)
	n.Htmx = true
	aj := "/courses/liste/" + id + "/produits"
	n.Post(aj, map[string]string{"produit": "Thon, à l'huile"}) // sans « plusieurs » : un nom entier
	_, p := n.Post(aj, map[string]string{"produit": "du pain, 2 laits et 6 œufs", "plusieurs": "1"})
	if !strings.Contains(p, "Pain") || !strings.Contains(p, "Laits") || !strings.Contains(p, "Œufs") {
		t.Errorf("trois produits : %s", p)
	}
	n.Post(aj, map[string]string{"produit": "Thon, à l'huile", "plusieurs": "1"}) // déjà connu : pas coupé
	// Un nom trop long : rien n'est ajouté à moitié.
	if code, _ := n.Post(aj, map[string]string{"produit": "sel, " + strings.Repeat("a", 90), "plusieurs": "1"}); code != 400 {
		t.Errorf("trop long : %d", code)
	}
	var nb int
	if err := a.DB.QueryRow(`SELECT count(*) FROM produits`).Scan(&nb); err != nil || nb != 4 {
		t.Errorf("%d produits %v", nb, err)
	}
}
