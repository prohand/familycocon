// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"regexp"
	"strings"
	"testing"
)

// « Ce qui s'est passé » : la nouvelle d'une note supprimée n'ouvre pas la
// note écrite après elle (SQLite redonne son numéro).
func TestRevueVieNouvelleOuvreUneAutreNote(t *testing.T) {
	b := nouveauBanc(t)
	creer := func(titre string) string {
		b.marie.Get("/notes/nouvelle")
		if code, p := b.marie.Post("/notes", map[string]string{"titre": titre, "texte": "Texte", "visibilite": "famille", "couleur": "1"}); code != 200 {
			t.Fatalf("%d %.300s", code, p)
		}
		return b.un(`SELECT max(id) FROM notes`)
	}
	a := creer("Dentiste")
	b.jeter(b.marie, "/notes/"+a)
	c := creer("Barbecue")
	_, page := b.marie.Get("/activite")
	vu := false
	for _, m := range regexp.MustCompile(`(?s)<a[^>]*href="(/notes[^"]*)"[^>]*>(.*?)</a>`).FindAllStringSubmatch(page, -1) {
		if !strings.Contains(m[2], "Dentiste") {
			continue
		}
		vu = true
		if code, fiche := b.marie.Get(m[1]); code != 200 || (m[1] != "/notes" && strings.Contains(fiche, "Barbecue")) {
			t.Errorf("« Dentiste » (n° %s, supprimée) ouvre %s (n° %s) : %d", a, m[1], c, code)
		}
	}
	if !vu {
		t.Fatal("nouvelle absente")
	}
}
