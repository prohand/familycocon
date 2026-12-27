// SPDX-License-Identifier: GPL-3.0-or-later

package courses

import (
	"slices"
	"strings"
	"testing"
)

// « 500g de farine » : l'unité collée au nombre est une quantité, pas un
// morceau du nom (elle s'ajoute à « 1 kg de farine »).
func TestAnalyserUniteCollee(t *testing.T) {
	for saisie, veut := range map[string][2]string{
		"500g de farine": {"Farine", "500 g"}, "1,5L de lait": {"Lait", "1,5 L"}, "2kg pommes": {"Pommes", "2 kg"},
		"1 500g de farine": {"Farine", "1500 g"}, "10cl d'huile": {"Huile", "10 cl"}, "1/2l de lait": {"Lait", "1/2 l"},
		// Pas des quantités : inchangés.
		"7 Up": {"Up", "7"}, "7up": {"7up", ""}, "4G": {"4G", ""}, "2 gousses d'ail": {"Gousses d'ail", "2"}, "3gousses": {"3gousses", ""},
	} {
		if nom, qte := Analyser(saisie); nom != veut[0] || qte != veut[1] {
			t.Errorf("%q : %q, %q", saisie, nom, qte)
		}
	}
	a, n, id := nouvelleFamille(t)
	n.Htmx = true
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "1 kg de farine", "plusieurs": "1"})
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "500g de farine", "plusieurs": "1"})
	var nb int
	var qte string
	if err := a.DB.QueryRow(`SELECT count(*), max(quantite) FROM produits`).Scan(&nb, &qte); err != nil || nb != 1 || qte != "1,5 kg" {
		t.Errorf("%d lignes, %q %v", nb, qte, err)
	}
}

// Il en manque une : « 1 boîte », pas « 1 boîtes ».
func TestDifferenceSingulier(t *testing.T) {
	for _, x := range [][3]string{{"2 boîtes", "3 boîtes", "1 boîte"}, {"4 rouleaux", "5 rouleaux", "1 rouleau"}, {"2 boîtes", "4 boîtes", "2 boîtes"}} {
		if d, ok := Difference(x[0], x[1]); !ok || d != x[2] {
			t.Errorf("%s → %s : %q", x[0], x[1], d)
		}
	}
}

// Dicté : un seul produit est lu comme plusieurs, « un kilo de » compte, et
// une longue liste n'est pas coupée en silence.
func TestDicterUnSeul(t *testing.T) {
	if l := separer("un kilo de pommes, une douzaine d'œufs et une baguette"); !slices.Equal(l, []string{"1 kilo de pommes", "1 douzaine d'œufs", "baguette"}) {
		t.Errorf("%q", l)
	}
	if l := separer(strings.Repeat("sel, ", 60)); len(l) != 60 {
		t.Errorf("%d produits gardés sur 60", len(l))
	}
	a, n, id := nouvelleFamille(t)
	n.Htmx = true
	for _, s := range []string{"du pain, du lait", "du pain", "pain,"} {
		n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": s, "plusieurs": "1"})
	}
	var nb int
	if err := a.DB.QueryRow(`SELECT count(*) FROM produits`).Scan(&nb); err != nil || nb != 2 {
		t.Errorf("%d lignes (attendu 2 : Pain, Lait) %v", nb, err)
	}
}

// « 7 Up » (écrit avec le crayon, ou venu des réserves) est connu : le toucher
// dans les habituels ne donne pas 7 fois « Up ».
func TestHabituelAvecUnNombre(t *testing.T) {
	a, n, id := nouvelleFamille(t)
	n.Htmx = true
	aj := "/courses/liste/" + id + "/produits"
	n.Post(aj, map[string]string{"produit": "Soda"})
	n.Post("/courses/produit/1", map[string]string{"nom": "7 Up", "quantite": "", "rayon": "boissons"})
	n.Post("/courses/produit/1/supprimer", nil)
	n.Post(aj, map[string]string{"produit": "7 Up"})
	n.Post(aj, map[string]string{"produit": "6 œufs"})
	var nom, qte, rayon string
	if err := a.DB.QueryRow(`SELECT nom, quantite, rayon FROM produits ORDER BY id LIMIT 1`).Scan(&nom, &qte, &rayon); err != nil || nom != "7 Up" || qte != "" || rayon != "boissons" {
		t.Errorf("%q %q %q %v", nom, qte, rayon, err)
	}
	if err := a.DB.QueryRow(`SELECT nom, quantite FROM produits ORDER BY id DESC LIMIT 1`).Scan(&nom, &qte); err != nil || nom != "Œufs" || qte != "6" {
		t.Errorf("%q %q %v", nom, qte, err)
	}
}

// Coché sans réseau, envoyé plus tard : le produit a été retiré, et son
// numéro redonné à un autre (SQLite). Celui-ci n'est pas coché.
func TestCocherNumeroRepris(t *testing.T) {
	a, n, id := nouvelleFamille(t)
	n.Htmx = true
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Beurre"})
	pris := func() (numero, cree string, x int) {
		if err := a.DB.QueryRow(`SELECT id, cree_le, pris FROM produits`).Scan(&numero, &cree, &x); err != nil {
			t.Fatal(err)
		}
		return
	}
	numero, cree, _ := pris()
	if _, err := a.DB.Exec(`UPDATE produits SET nom = 'Riz', cree_le = cree_le + 60`); err != nil { // un autre, même numéro
		t.Fatal(err)
	}
	cocher := "/courses/produit/" + numero + "/cocher"
	if r, _ := n.Post(cocher, map[string]string{"pris": "1", "ne": cree}); r != 404 {
		t.Errorf("mauvais produit : %d", r)
	}
	if _, _, x := pris(); x != 0 {
		t.Error("un autre produit a été coché")
	}
	_, cree, _ = pris()
	if r, _ := n.Post(cocher, map[string]string{"pris": "1", "ne": cree}); r != 200 {
		t.Errorf("bon produit : %d", r)
	}
	if _, _, x := pris(); x != 1 {
		t.Error("pas coché")
	}
}
