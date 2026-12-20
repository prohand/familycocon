// SPDX-License-Identifier: GPL-3.0-or-later

package projets

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Modifier une étape (texte, date, qui) : tous ceux qui voient le projet ;
// projet privé : son propriétaire seul.
func TestModifierEtape(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")

	marie.Get("/projets/nouveau")
	_, page := marie.Post("/projets", map[string]string{"nom": "Déménagement"})
	id := essai.Trouver(t, page, `action="/projets/(\d+)/etapes"`)
	_, page = marie.Post("/projets/"+id+"/etapes", map[string]string{"texte": "Réserver le camion"})
	etape := essai.Trouver(t, page, `action="/projets/etapes/(\d+)/modifier"`)
	idLea := essai.Trouver(t, page, `<option value="(\d+)">Léa</option>`)
	if !strings.Contains(page, `<summary class="quoi" title="Modifier l'étape">Réserver le camion`) {
		t.Fatalf("étape pas modifiable en la touchant :\n%s", page)
	}

	// Léa (elle voit le projet) change le texte, la date et qui s'en occupe.
	demain := essai.Maintenant().AddDate(0, 0, 1).Format("2006-01-02")
	lea.Get("/projets/" + id)
	code, page := lea.Post("/projets/etapes/"+etape+"/modifier", map[string]string{"texte": "Réserver le grand camion", "jour": demain, "membre": idLea})
	if code != 200 || !strings.Contains(page, "Réserver le grand camion") || !strings.Contains(page, `value="`+demain+`"`) ||
		!strings.Contains(page, `<option value="`+idLea+`" selected>Léa</option>`) {
		t.Fatalf("modification : %d\n%s", code, page)
	}
	if code, _ := lea.Post("/projets/etapes/"+etape+"/modifier", map[string]string{"texte": " "}); code != http.StatusBadRequest {
		t.Fatalf("texte vide : %d", code)
	}
	if code, _ := lea.Post("/projets/etapes/"+etape+"/modifier", map[string]string{"texte": "X", "jour": "demain"}); code != http.StatusBadRequest {
		t.Fatalf("date invalide : %d", code)
	}
	// Plus de date ni de responsable.
	if _, page = marie.Post("/projets/etapes/"+etape+"/modifier", map[string]string{"texte": "Réserver le grand camion", "membre": "0"}); strings.Contains(page, `<option value="`+idLea+`" selected>`) {
		t.Fatal("responsable gardé")
	}

	// Projet privé de Léa : Marie ne modifie pas ses étapes.
	lea.Get("/projets/nouveau")
	_, page = lea.Post("/projets", map[string]string{"nom": "Cabane secrète", "prive": "1"})
	prive := essai.Trouver(t, page, `action="/projets/(\d+)/etapes"`)
	_, page = lea.Post("/projets/"+prive+"/etapes", map[string]string{"texte": "Trouver des planches"})
	etapePrivee := essai.Trouver(t, page, `action="/projets/etapes/(\d+)/modifier"`)
	marie.Get("/projets")
	if code, _ := marie.Post("/projets/etapes/"+etapePrivee+"/modifier", map[string]string{"texte": "Rien"}); code != http.StatusNotFound {
		t.Fatalf("étape d'un projet privé modifiée par un autre : %d", code)
	}
	if code, page := lea.Post("/projets/etapes/"+etapePrivee+"/modifier", map[string]string{"texte": "Trouver de belles planches"}); code != 200 || !strings.Contains(page, "Trouver de belles planches") {
		t.Fatalf("propriétaire : %d", code)
	}
	// Personne d'autre ne voit son projet privé : Léa peut en supprimer une
	// étape et le projet (avant : réservé aux parents, il restait pour toujours).
	if _, page := lea.Get("/projets/" + prive); !strings.Contains(page, `action="/projets/`+prive+`/supprimer"`) {
		t.Fatal("bouton Supprimer absent du projet privé de Léa")
	}
	if code, _ := lea.Post("/projets/etapes/"+etapePrivee+"/supprimer", nil); code != 200 {
		t.Fatalf("étape du projet privé : %d", code)
	}
	if code, _ := lea.Post("/projets/"+prive+"/supprimer", nil); code != 200 {
		t.Fatalf("projet privé : %d", code)
	}
	if code, _ := lea.Get("/projets/" + prive); code != http.StatusNotFound {
		t.Fatalf("projet privé toujours là : %d", code)
	}
}

// Glisser-déposer : POST /projets/{id}/etapes/ordre (id des étapes dans le
// nouvel ordre). Une étape d'un autre projet, un doublon ou un projet
// privé d'un autre : refusés. Une étape ajoutée ensuite va à la fin.
func TestOrdreEtapes(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")

	marie.Get("/projets/nouveau")
	_, page := marie.Post("/projets", map[string]string{"nom": "Déménagement"})
	id := essai.Trouver(t, page, `action="/projets/(\d+)/etapes"`)
	etape := map[string]string{}
	for _, x := range []string{"Cartons", "Camion", "Clés"} {
		_, page = marie.Post("/projets/"+id+"/etapes", map[string]string{"texte": x})
		etape[x] = essai.Trouver(t, page, `data-glisser-id="(\d+)">\s*<span class="poignee"[^>]*>⠿</span>\s*<form method="post" action="/projets/etapes/\d+/cocher">\s*<input type="hidden" name="_jeton" value="[^"]*"><input type="hidden" name="faite" value="1">\s*<button class="coche" aria-label="Fait : `+x+`"`)
	}
	ordre := func(n *essai.Navigateur) string {
		_, p := n.Get("/projets/" + id)
		var l []string
		for _, x := range []string{"Cartons", "Camion", "Clés", "Peinture"} {
			if i := strings.Index(p, "Fait : "+x); i >= 0 {
				l = append(l, x)
			}
		}
		slices.SortFunc(l, func(a, b string) int { return strings.Index(p, "Fait : "+a) - strings.Index(p, "Fait : "+b) })
		return strings.Join(l, ",")
	}
	if got := ordre(marie); got != "Cartons,Camion,Clés" {
		t.Fatalf("ordre de départ : %s", got)
	}
	// Léa voit le projet : elle peut le ranger.
	lea.Get("/projets/" + id)
	if code, _ := lea.Post("/projets/"+id+"/etapes/ordre", map[string]string{"ordre": etape["Clés"] + "," + etape["Cartons"] + "," + etape["Camion"]}); code != 200 {
		t.Fatalf("ordre : %d", code)
	}
	if got := ordre(marie); got != "Clés,Cartons,Camion" {
		t.Fatalf("après glisser-déposer : %s", got)
	}
	_, page = marie.Post("/projets/"+id+"/etapes", map[string]string{"texte": "Peinture"})
	if got := ordre(marie); got != "Clés,Cartons,Camion,Peinture" {
		t.Fatalf("étape ajoutée après un rangement : %s", got)
	}

	// Projet privé de Léa : Marie ne le range pas ; une étape d'un autre
	// projet ou un doublon sont refusés.
	lea.Get("/projets/nouveau")
	_, page = lea.Post("/projets", map[string]string{"nom": "Cabane secrète", "prive": "1"})
	prive := essai.Trouver(t, page, `action="/projets/(\d+)/etapes"`)
	_, page = lea.Post("/projets/"+prive+"/etapes", map[string]string{"texte": "Planches"})
	planches := essai.Trouver(t, page, `data-glisser-id="(\d+)"`)
	marie.Get("/projets/" + id)
	if code, _ := marie.Post("/projets/"+prive+"/etapes/ordre", map[string]string{"ordre": planches}); code != http.StatusNotFound {
		t.Fatalf("projet privé d'un autre : %d", code)
	}
	for _, o := range []string{etape["Camion"] + "," + planches, etape["Camion"] + "," + etape["Camion"], "", "x"} {
		if code, _ := marie.Post("/projets/"+id+"/etapes/ordre", map[string]string{"ordre": o}); code != http.StatusBadRequest {
			t.Errorf("ordre %q : %d", o, code)
		}
	}
	if got := ordre(marie); got != "Clés,Cartons,Camion,Peinture" {
		t.Fatalf("ordre touché par un envoi refusé : %s", got)
	}
}

// Rangement avec une étape faite (qu'on ne glisse pas) : chaque rang reste
// unique ; décochée, l'étape ne revient pas en tête.
func TestOrdreEtapesAvecFaite(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/projets/nouveau")
	_, page := marie.Post("/projets", map[string]string{"nom": "Jardin"})
	id := essai.Trouver(t, page, `action="/projets/(\d+)/etapes"`)
	for _, x := range []string{"Bêcher", "Semer", "Arroser"} {
		marie.Post("/projets/"+id+"/etapes", map[string]string{"texte": x})
	}
	ids := map[string]string{}
	rows, err := a.DB.Query(`SELECT id, texte FROM projet_etapes WHERE projet_id = ?`, id)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var i, x string
		_ = rows.Scan(&i, &x)
		ids[x] = i
	}
	_ = rows.Close()
	// Bêcher est faite ; on range les deux autres (Arroser avant Semer).
	marie.Post("/projets/etapes/"+ids["Bêcher"]+"/cocher", map[string]string{"faite": "1"})
	if code, _ := marie.Post("/projets/"+id+"/etapes/ordre", map[string]string{"ordre": ids["Arroser"] + "," + ids["Semer"]}); code != 200 {
		t.Fatalf("ordre : %d", code)
	}
	var doublons, rangFaite int
	_ = a.DB.QueryRow(`SELECT count(*) - count(DISTINCT rang) FROM projet_etapes WHERE projet_id = ?`, id).Scan(&doublons)
	_ = a.DB.QueryRow(`SELECT rang FROM projet_etapes WHERE id = ?`, ids["Bêcher"]).Scan(&rangFaite)
	if doublons != 0 || rangFaite != 3 {
		t.Fatalf("rangs en double : %d, rang de l'étape faite : %d", doublons, rangFaite)
	}
	// Décochée, elle va après les autres.
	marie.Post("/projets/etapes/"+ids["Bêcher"]+"/cocher", map[string]string{"faite": "0"})
	_, p := marie.Get("/projets/" + id)
	if !(strings.Index(p, "Fait : Arroser") < strings.Index(p, "Fait : Semer") && strings.Index(p, "Fait : Semer") < strings.Index(p, "Fait : Bêcher")) {
		t.Fatalf("ordre après décochage :\n%s", p)
	}
}
