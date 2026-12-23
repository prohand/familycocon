// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// dansLOrdre : les textes sont tous dans la page, l'un après l'autre.
func dansLOrdre(t *testing.T, page string, textes ...string) {
	t.Helper()
	i := strings.Index(page, `<div id="notes"`)
	if i < 0 {
		t.Fatalf("liste absente :\n%s", page)
	}
	page = page[i:]
	for _, x := range textes {
		i := strings.Index(page, x)
		if i < 0 {
			t.Fatalf("« %s » absent ou mal placé (ordre attendu : %q)", x, textes)
		}
		page = page[i+len(x):]
	}
}

// La liste est classée par catégorie, ou par date au choix (gardé par
// l'appareil) ; les épinglées restent en haut.
func TestClassement(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/notes")
	marie.Post("/notes", map[string]string{"titre": "Wifi", "texte": "x"})

	// Aucune catégorie : par date, sans choix proposé.
	_, p := marie.Get("/notes")
	dansLOrdre(t, p, "7 derniers jours", "Wifi")
	if strings.Contains(p, "Classer par") {
		t.Fatal("classement proposé sans catégorie")
	}

	id := map[string]string{}
	for _, nom := range []string{"Voiture", "Maison", "Vide"} {
		marie.Post("/notes/categories", map[string]string{"nom": nom, "emoji": ""})
		var x string
		if err := a.DB.QueryRow(`SELECT id FROM categories_notes WHERE nom = ?`, nom).Scan(&x); err != nil {
			t.Fatal(err)
		}
		id[nom] = x
	}
	marie.Post("/notes", map[string]string{"titre": "Pneus", "texte": "x", "categorie": id["Voiture"]})
	marie.Post("/notes", map[string]string{"titre": "Peinture", "texte": "x", "categorie": id["Maison"]})
	marie.Post("/notes", map[string]string{"titre": "Alarme", "texte": "x", "categorie": id["Maison"], "epinglee": "1"})
	for titre, jours := range map[string]int{"Wifi": 1, "Peinture": 60} {
		if _, err := a.DB.Exec(`UPDATE notes SET modifie_le = ? WHERE titre = ?`, time.Now().AddDate(0, 0, -jours).Unix(), titre); err != nil {
			t.Fatal(err)
		}
	}

	_, p = marie.Get("/notes")
	dansLOrdre(t, p, "📌 Épinglées", "Alarme", `href="/notes?cat=`+id["Maison"]+`">Maison ›`, "Peinture",
		`href="/notes?cat=`+id["Voiture"]+`">Voiture ›`, "Pneus", `href="/notes?cat=sans">Sans catégorie ›`, "Wifi")
	if strings.Contains(p, "Vide ›") {
		t.Fatal("titre d'une catégorie sans note")
	}
	// L'étiquette reste sur la note épinglée, pas dans les groupes.
	if n := strings.Count(p, `class="etiquette-categorie"`); n != 1 {
		t.Fatalf("%d étiquettes, 1 attendue", n)
	}

	// Par date : choisi, puis gardé (page, rafraîchissement) ; autre appareil inchangé.
	_, p = marie.Get("/notes?tri=date")
	dansLOrdre(t, p, "Épinglées", "Alarme", "7 derniers jours", "Pneus", "Wifi", "Plus anciennes", "Peinture")
	for _, u := range []string{"/notes", "/notes/contenu"} {
		_, p = marie.Get(u)
		dansLOrdre(t, p, "7 derniers jours", "Plus anciennes")
	}
	_, p = lea.Get("/notes")
	dansLOrdre(t, p, "Maison ›", "Voiture ›")
	_, p = marie.Get("/notes?tri=categorie")
	dansLOrdre(t, p, "Maison ›", "Voiture ›")

	// Le filtre « Voir » est gardé dans les liens des titres.
	_, p = marie.Get("/notes?voir=partagees")
	dansLOrdre(t, p, `href="/notes?cat=`+id["Maison"]+`&amp;voir=partagees"`)

	// Une catégorie ou une recherche : pas de groupes.
	_, p = marie.Get("/notes?cat=" + id["Maison"])
	dansLOrdre(t, p, "Épinglées", "Alarme", "Les autres", "Peinture")
	if _, p = marie.Get("/notes?q=pneus"); strings.Contains(p, "Voiture ›") || !strings.Contains(p, "Pneus") {
		t.Fatal("groupes montrés pendant une recherche")
	}

	// La note de Léa rangée dans une catégorie des parents : elle la voit
	// toujours, sans le nom de la catégorie.
	lea.Get("/notes/nouvelle")
	lea.Post("/notes", map[string]string{"titre": "Poème", "texte": "x", "categorie": id["Voiture"]})
	marie.Post("/notes/categories", map[string]string{"action": "parents", "id": id["Voiture"], "parents": "1"})
	_, p = lea.Get("/notes")
	dansLOrdre(t, p, "Sans catégorie ›", "Poème")
	if strings.Contains(p, "Voiture") {
		t.Fatal("catégorie des parents montrée à un enfant")
	}
}

// Les limites tombent à minuit, aujourd'hui compris.
func TestGroupesDates(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	le := func(mois time.Month, jour, h, m int) carteNote {
		return carteNote{Note: donnees.Note{ModifieLe: time.Date(2026, mois, jour, h, m, 0, 0, paris).Unix()}}
	}
	maintenant := time.Date(2026, 11, 10, 15, 0, 0, 0, paris) // le changement d'heure (25/10) est dans les 30 jours
	g := groupesDates([]carteNote{le(11, 10, 14, 0), le(11, 4, 0, 0), le(11, 3, 23, 59), le(10, 12, 0, 0), le(10, 11, 23, 59)}, maintenant)
	if len(g) != 3 || len(g[0].Notes) != 2 || len(g[1].Notes) != 2 || len(g[2].Notes) != 1 {
		t.Fatalf("groupes : %+v", g)
	}
	if g = groupesDates([]carteNote{le(1, 1, 0, 0)}, maintenant); len(g) != 1 || g[0].Titre != "Plus anciennes" {
		t.Fatalf("groupe vide gardé : %+v", g)
	}
}
