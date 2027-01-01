// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// dansColonne : la tâche est-elle dans cette colonne du tableau ?
func dansColonne(page, colonne, id string) bool {
	_, apres, ok := strings.Cut(page, `data-colonne="`+colonne+`"`)
	if !ok {
		return false
	}
	bloc, _, _ := strings.Cut(apres, "</section>")
	return strings.Contains(bloc, `id="carte-`+id+`"`)
}

func TestKanban(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Peindre le portail", "repetition": "unique"})
	demain := repetition.CleJour(essai.Maintenant().AddDate(0, 0, 1))
	marie.Post("/taches", map[string]string{"titre": "Appeler la banque", "repetition": "unique", "date_rappel": demain})
	marie.Post("/taches", map[string]string{"titre": "Vaisselle", "repetition": "jour"})

	// La liste d'abord ; le tableau au besoin, puis gardé par l'appareil.
	_, page := marie.Get("/taches")
	if strings.Contains(page, "data-kanban") {
		t.Fatal("kanban montré sans être demandé")
	}
	id := essai.Trouver(t, page, `/taches/(\d+)/faire"[^>]*Peindre le portail`)
	jour := essai.Trouver(t, page, `/taches/(\d+)/faire"[^>]*Vaisselle`)
	banque := essai.Trouver(t, page, `/taches/(\d+)/faire"[^>]*Appeler la banque`)
	marie.Get("/taches?vue=kanban")
	_, page = marie.Get("/taches")
	if !dansColonne(page, "afaire", id) || !dansColonne(page, "afaire", jour) || !dansColonne(page, "afaire", banque) {
		t.Fatalf("tâches absentes de « À faire » :\n%s", page)
	}

	// Changer de colonne.
	marie.Htmx = true
	code, frag := marie.Post("/taches/"+id+"/etat", map[string]string{"etat": "encours"})
	if code != 200 || !dansColonne(frag, "encours", id) || dansColonne(frag, "afaire", id) {
		t.Fatalf("en cours : %d\n%s", code, frag)
	}
	if _, frag = marie.Post("/taches/"+banque+"/etat", map[string]string{"etat": "attente"}); !dansColonne(frag, "attente", banque) {
		t.Fatal("une tâche de demain commencée n'est pas « En attente »")
	}
	// « Fait » est une coche ; en la retirant, la tâche revient où elle était.
	if _, frag = marie.Post("/taches/"+id+"/etat", map[string]string{"etat": "fait"}); !dansColonne(frag, "fait", id) {
		t.Fatal("pas dans « Fait »")
	}
	if _, frag = marie.Post("/taches/"+id+"/defaire", nil); !dansColonne(frag, "encours", id) {
		t.Fatal("décochée : pas revenue dans « En cours »")
	}
	marie.Post("/taches/"+id+"/faire", nil)
	if _, frag = marie.Post("/taches/"+id+"/etat", map[string]string{"etat": "afaire"}); !dansColonne(frag, "afaire", id) || dansColonne(frag, "fait", id) {
		t.Fatal("« Fait » → « À faire » sans effet")
	}
	if code, _ = marie.Post("/taches/"+id+"/etat", map[string]string{"etat": "ailleurs"}); code != http.StatusBadRequest {
		t.Fatalf("colonne inconnue acceptée : %d", code)
	}

	// Une tâche qui revient : « En cours » ne vaut que pour cette fois.
	marie.Post("/taches/"+jour+"/etat", map[string]string{"etat": "encours"})
	l, err := a.Q.TachesActives(t.Context(), donnees.TachesActivesParams{FamilleID: 1, Parent: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range l {
		if x.Titre != "Vaisselle" {
			continue
		}
		if x.Etat != etapeEnCours || etapeKanban(x, x.EtatCle) != etapeEnCours || etapeKanban(x, demain) != etapeAFaire {
			t.Fatalf("état de la fois suivante : %+v", x)
		}
	}
	// La liste le dit aussi.
	marie.Htmx = false
	if _, page = marie.Get("/taches?vue=liste"); strings.Contains(page, "data-kanban") || !strings.Contains(page, "▶️ En cours") {
		t.Fatal("retour à la liste")
	}
}

// Un enfant déplace les tâches qu'il voit, mais ne sort pas de « Fait » celle
// de quelqu'un d'autre ; une tâche privée n'existe pas pour les autres.
func TestKanbanDroits(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Mettre la table", "repetition": "jour"})
	marie.Post("/taches", map[string]string{"titre": "Cadeau surprise", "repetition": "unique", "visibilite": "privee"})
	_, page := marie.Get("/taches")
	table := essai.Trouver(t, page, `/taches/(\d+)/faire"[^>]*Mettre la table`)
	cadeau := essai.Trouver(t, page, `/taches/(\d+)/faire"[^>]*Cadeau surprise`)
	lea.Get("/taches?vue=kanban")
	lea.Htmx, marie.Htmx = true, true
	if code, frag := lea.Post("/taches/"+table+"/etat", map[string]string{"etat": "encours"}); code != 200 || !dansColonne(frag, "encours", table) {
		t.Fatalf("déplacée par un enfant : %d", code)
	}
	marie.Post("/taches/"+table+"/faire", nil)
	if code, _ := lea.Post("/taches/"+table+"/etat", map[string]string{"etat": "afaire"}); code != http.StatusForbidden {
		t.Fatalf("sortie de « Fait » par un enfant : %d", code)
	}
	if code, _ := lea.Post("/taches/"+cadeau+"/etat", map[string]string{"etat": "encours"}); code != http.StatusNotFound {
		t.Fatalf("tâche privée déplacée par une autre : %d", code)
	}
}

// Catégorie personnelle : ni vue, ni utilisable, ni modifiable par les autres.
func TestCategoriePersonnelle(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/taches/categories")
	_, page := marie.Post("/taches/categories", map[string]string{"nom": "Projet secret", "perso": "1", "parents": "1"})
	if !strings.Contains(page, "Projet secret") || !strings.Contains(page, "🔒 Moi seul</span>") {
		t.Fatal("catégorie personnelle absente")
	}
	cat := essai.Trouver(t, page, `/taches\?cat=(\d+)"`)
	marie.Post("/taches", map[string]string{"titre": "Plan du jardin", "repetition": "unique", "categorie": cat})
	for _, adresse := range []string{"/taches", "/taches/categories", "/taches/nouvelle"} {
		if _, page := paul.Get(adresse); strings.Contains(page, "Projet secret") {
			t.Errorf("%s montre la catégorie personnelle d'un autre", adresse)
		}
	}
	paul.Post("/taches/categories", map[string]string{"action": "modifier", "id": cat, "nom": "Volée"})
	paul.Post("/taches/categories", map[string]string{"action": "supprimer", "id": cat})
	// Paul modifie la tâche partagée : elle reste dans la catégorie de Marie.
	_, page = paul.Get("/taches")
	id := essai.Trouver(t, page, `/taches/(\d+)/modifier"[^>]*Plan du jardin`)
	paul.Post("/taches/"+id, map[string]string{"titre": "Plan du potager", "repetition": "unique"})
	if _, page = marie.Get("/taches?cat=" + cat); !strings.Contains(page, "Plan du potager") || !regexp.MustCompile(`etiquette-categorie">[^<]*Projet secret`).MatchString(page) {
		t.Fatalf("catégorie perdue :\n%s", page)
	}
}
