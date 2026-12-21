// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

func TestDevinerEmojiMots(t *testing.T) {
	for titre, attendu := range map[string]string{
		"Changer la litière": "🐈", "Faire son lit": "🛏️", "Faire les lits": "🛏️", "Politesse": "✅",
		"Achats de Noël": "✅", "Nourrir le chat": "🐈", "Vider le lave-vaisselle": "🍽️", "Acheter 1 litre d'eau": "✅",
		"Ranger la chambre": "🧸", "Orange": "✅",
	} {
		if e := DevinerEmoji(titre); e != attendu {
			t.Errorf("%s : %s, attendu %s", titre, e, attendu)
		}
	}
}

// Catégorie des parents supprimée : ses tâches ne deviennent pas visibles
// des enfants.
func TestSupprimerCategorieParents(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	if _, err := a.DB.Exec(`INSERT INTO categories_taches (id, famille_id, nom, emoji, parents, cree_le) VALUES (7, 1, 'Cadeaux', '🎁', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Cacher le vélo", "categorie": "7"})
	if _, p := lea.Get("/taches"); strings.Contains(p, "Cacher le vélo") {
		t.Fatal("tâche déjà visible avant")
	}
	if code, p := marie.Post("/taches/categories", map[string]string{"action": "supprimer", "id": "7"}); code != 200 {
		t.Fatalf("suppression : %d\n%s", code, p)
	}
	if _, p := lea.Get("/taches"); strings.Contains(p, "Cacher le vélo") {
		t.Fatal("la tâche des parents est visible d'un enfant")
	}
	if _, p := marie.Get("/taches"); !strings.Contains(p, "Cacher le vélo") {
		t.Fatal("tâche perdue pour les parents")
	}
}

// Tâche déjà cochée par quelqu'un d'autre : l'accueil donne le vrai prénom.
// Filtre sur un membre inconnu : toutes les tâches.
func TestDejaFaiteEtFiltreInconnu(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Sortir le chien", "repetition": "jour"})
	if _, p := marie.Get("/taches?pour=999"); !strings.Contains(p, "Sortir le chien") {
		t.Fatal("filtre sur un membre parti : liste vide")
	}
	lea.Get("/taches")
	lea.Post("/taches/1/faire", nil)
	marie.Htmx = true
	if _, p := marie.Post("/taches/1/faire", map[string]string{"depuis": "accueil"}); !strings.Contains(p, "Fait par Léa") {
		t.Fatalf("mauvais prénom :\n%s", p)
	}
}

// Formulaire simple envoyé par htmx (hx-boost) : une page entière revient.
func TestReponseEntiereSiBooste(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Balayer", "repetition": "jour"})
	marie.Htmx, marie.Booste = true, true
	if _, p := marie.Post("/taches/1/faire", nil); !strings.Contains(p, "<html") && marie.EnTetes.Get("HX-Redirect")+marie.EnTetes.Get("HX-Location") == "" {
		t.Fatalf("un morceau de page à la place de la page :\n%.300s", p)
	}
}
