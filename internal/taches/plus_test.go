// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

func TestLireReportDate(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	auj := time.Date(2026, 12, 22, 10, 0, 0, 0, paris) // mardi
	for _, x := range []struct {
		regle, date string
		ok          bool
	}{
		{"", "2027-03-14", true},
		{"", "2026-12-22", false}, // aujourd'hui
		{"", "2026-12-21", false},
		{"", "2300-01-01", false},
		{"", "14/03/2027", false},
		{"jour", "2026-12-23", false},      // déjà prévue demain
		{"jours:2,5", "2026-12-24", true},  // la veille de vendredi
		{"jours:2,5", "2026-12-25", false}, // vendredi : la suivante
		{"semaine", "2026-12-27", true},
		{"semaine", "2026-12-28", false},
		{"mois", "2026-12-31", true},
		{"mois", "2027-01-01", false},
		{"tous:10j:2026-12-22", "2026-12-31", true},
		{"tous:10j:2026-12-22", "2027-01-01", false},
		{"lemois:20:2026-12-01", "2027-01-19", true}, // en retard depuis le 20
		{"lemois:20:2026-12-01", "2027-01-20", false},
	} {
		tache := donnees.Tache{Repetition: x.regle, CreeLe: auj.AddDate(0, 0, -30).Unix()}
		regle := repetition.Lire(x.regle)
		p := passageDuJour(tache, regle, auj, derniere{})
		if _, ok := lireReport("date", x.date, regle, p, auj); ok != x.ok {
			dernier, _ := limiteReport(regle, p, auj)
			t.Errorf("%q au %s : %v (limite %q, %+v)", x.regle, x.date, ok, dernier, p)
		}
	}
}

func TestReporterADate(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Assurance", "repetition": "unique"})
	id := idTache(t, a, "Assurance")
	_, page := marie.Get("/taches")
	if !strings.Contains(page, `class="report-date"`) || !strings.Contains(page, `min="`+jourEssai(1)+`"`) {
		t.Fatal("date au choix absente de la page")
	}
	adresse := fmt.Sprintf("/taches/%d/reporter", id)
	if code, _ := marie.Post(adresse, map[string]string{"quand": "date", "date": jourEssai(40)}); code != 200 {
		t.Fatalf("report : %d", code)
	}
	x, _ := a.Q.TacheParID(context.Background(), donnees.TacheParIDParams{ID: id, FamilleID: 1})
	if x.DateRappel != jourEssai(40) {
		t.Fatalf("date : %q", x.DateRappel)
	}
	if code, _ := marie.Post(adresse, map[string]string{"quand": "date", "date": jourEssai(0)}); code != 400 {
		t.Fatalf("aujourd'hui : %d", code)
	}
}

func TestRappelAvance(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	h := func(jour, heure, minute int) time.Time { return time.Date(2026, 12, jour, heure, minute, 0, 0, paris) }
	for _, x := range []struct {
		nom, regle, date, rappel, avant string
		quand                           time.Time
		texte                           string // vide : pas de rappel
	}{
		{"1 h avant", "", "2026-12-22", "18:00", "1h", h(22, 17, 0), "À 18:00"},
		{"1 h avant, pas encore", "", "2026-12-22", "18:00", "1h", h(22, 16, 59), ""},
		{"1 h avant, trop tard", "", "2026-12-22", "18:00", "1h", h(22, 17, 16), ""},
		{"1 h avant, pas la veille", "", "2026-12-22", "18:00", "1h", h(21, 17, 0), ""},
		{"15 min avant", "jour", "", "08:00", "15min", h(22, 7, 45), "À 08:00"},
		{"15 min avant, déjà l'heure", "jour", "", "08:00", "15min", h(22, 8, 0), ""},
		{"passe minuit", "", "2026-12-23", "00:30", "1h", h(22, 23, 30), "À 00:30"},
		{"la veille", "", "2026-12-23", "", "veille", h(22, 18, 0), "Demain"},
		{"la veille, avec l'heure", "", "2026-12-23", "09:00", "veille", h(22, 18, 5), "Demain à 09:00"},
		{"la veille, pas le jour même", "", "2026-12-23", "", "veille", h(23, 18, 0), ""},
		{"la veille, chaque mercredi", "jours:3", "", "", "veille", h(22, 18, 0), "Demain"},
		{"la veille, pas demain", "jours:4", "", "", "veille", h(22, 18, 0), ""},
		{"la veille, chaque semaine : dimanche", "semaine", "", "", "veille", h(27, 18, 0), "Demain"},
		{"la veille, chaque semaine : mardi", "semaine", "", "", "veille", h(22, 18, 0), ""},
		{"la veille, tous les 10 jours", "tous:10j:2026-12-13", "", "", "veille", h(22, 18, 0), "Demain"},
	} {
		tache := donnees.Tache{Repetition: x.regle, DateRappel: x.date, Rappel: x.rappel, RappelAvant: x.avant, CreeLe: h(1, 9, 0).Unix()}
		_, cle, texte, _, du := rappelAvance(tache, x.quand, derniere{})
		if texte = map[bool]string{true: texte}[du]; texte != x.texte || du != (cle != "") {
			t.Errorf("%s : %q (clé %q), attendu %q", x.nom, texte, cle, x.texte)
		}
	}
}

// Envoyé une seule fois, sans empêcher le rappel du jour ; pas si elle est
// déjà faite.
func TestEnvoiRappelAvance(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	m := &Module{a: a}
	ctx := context.Background()
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Colis", "repetition": "unique", "date_rappel": jourEssai(3), "rappel": "18:00", "rappel_avant": "1h"})
	id := idTache(t, a, "Colis")
	envois := func() (n int) {
		if err := a.DB.QueryRow("SELECT count(*) FROM taches_rappels WHERE tache_id = ?", id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	j := essai.Maintenant().AddDate(0, 0, 3)
	h := func(heure, minute int) time.Time {
		return time.Date(j.Year(), j.Month(), j.Day(), heure, minute, 0, 0, j.Location())
	}
	for _, x := range []struct {
		quand time.Time
		total int
	}{{h(16, 0), 0}, {h(17, 0), 1}, {h(17, 1), 1}, {h(18, 0), 2}, {h(18, 1), 2}} {
		m.envoyerRappels(ctx, x.quand)
		if n := envois(); n != x.total {
			t.Fatalf("%s : %d envois, attendu %d", x.quand.Format("15:04"), n, x.total)
		}
	}
	// Une autre avance, choisie après l'envoi : rappelée de nouveau.
	marie.Post(fmt.Sprintf("/taches/%d", id), map[string]string{"titre": "Colis", "repetition": "unique", "date_rappel": jourEssai(3), "rappel": "18:00", "rappel_avant": "15min"})
	if m.envoyerRappels(ctx, h(17, 45)); envois() != 3 {
		t.Fatal("15 min avant, après 1 h avant : pas de rappel")
	}
	// Faite : plus rien.
	marie.Post("/taches", map[string]string{"titre": "Colis", "repetition": "jour", "rappel": "18:00", "rappel_avant": "1h"})
	id = idTache(t, a, "Colis")
	a.Q.MarquerFaite(ctx, donnees.MarquerFaiteParams{TacheID: id, Occurrence: repetition.CleJour(j), FaitPar: sql.NullInt64{Int64: 1, Valid: true}, FaitLe: j.Unix()})
	m.envoyerRappels(ctx, h(17, 0))
	if envois() != 0 {
		t.Fatal("rappelée alors qu'elle est faite")
	}
	// Réglages impossibles.
	for _, champs := range []map[string]string{
		{"titre": "x", "repetition": "unique", "rappel_avant": "1h"},
		{"titre": "x", "repetition": "unique", "rappel_avant": "veille"},
		{"titre": "x", "repetition": "jour", "rappel_avant": "veille"},
		{"titre": "x", "repetition": "jour", "rappel": "18:00", "rappel_avant": "2h"},
	} {
		if code, _ := marie.Post("/taches", champs); code != 400 {
			t.Errorf("%v : %d", champs, code)
		}
	}
}

func TestDupliquerEtModeles(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Valise", "repetition": "jours", "jour2": "1", "important": "1", "etapes": "Maillots\nBrosses", "assigne": "2"})
	id := idTache(t, a, "Valise")
	_, page := marie.Get(fmt.Sprintf("/taches/nouvelle?copie=%d", id))
	for _, x := range []string{`action="/taches"`, `value="Valise"`, "Maillots\nBrosses", `name="jour2" value="1" checked`, `name="important" value="1" checked`, `<option value="2" selected>`} {
		if !strings.Contains(page, x) {
			t.Errorf("copie : %q absent", x)
		}
	}
	// Rien d'écrit en ouvrant la copie.
	var n int
	if a.DB.QueryRow("SELECT count(*) FROM taches").Scan(&n); n != 1 {
		t.Fatalf("%d tâches", n)
	}
	if code, _ := marie.Post(fmt.Sprintf("/taches/%d/modele", id), nil); code != 200 {
		t.Fatalf("modèle : %d", code)
	}
	// Léa voit et utilise le modèle, sans pouvoir le changer.
	_, page = lea.Get("/taches/modeles")
	if !strings.Contains(page, "Valise") || !strings.Contains(page, "2 sous-tâches") || strings.Contains(page, `value="supprimer"`) {
		t.Fatal("modèle vu par Léa")
	}
	if _, page = lea.Get("/taches/nouvelle?modele=1"); !strings.Contains(page, "Maillots\nBrosses") {
		t.Fatal("modèle : sous-tâches absentes")
	}
	if code, _ := lea.Post("/taches/modeles", map[string]string{"id": "1", "action": "supprimer"}); code != 403 {
		t.Fatalf("suppression par Léa : %d", code)
	}
	if code, _ := marie.Post("/taches/modeles", map[string]string{"id": "1", "action": "modifier", "titre": "Valise de ski", "etapes": "Gants"}); code != 200 {
		t.Fatalf("modifier : %d", code)
	}
	if _, page = marie.Get("/taches/modeles"); !strings.Contains(page, "Valise de ski") || !strings.Contains(page, "1 sous-tâche<") {
		t.Fatal("modèle pas modifié")
	}
	// Toutes les idées s'ouvrent, et leurs sous-tâches sont acceptées.
	for _, x := range idees {
		if _, page := marie.Get("/taches/nouvelle?idee=" + x.Cle); !strings.Contains(page, x.Etapes[:8]) {
			t.Errorf("idée %s", x.Cle)
		}
		if _, msg := lireEtapes(x.Etapes); msg != "" {
			t.Errorf("idée %s : %s", x.Cle, msg)
		}
	}
	for _, x := range []string{"modele=99", "idee=rien", "copie=99", "copie=a"} {
		if code, _ := marie.Get("/taches/nouvelle?" + x); code != 404 {
			t.Errorf("%s : %d", x, code)
		}
	}
}

// Ce qui est caché le reste : modèle, copie et commentaires.
func TestDroitsDuPlus(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/taches/nouvelle")
	for titre, visibilite := range map[string]string{"Cadeau secret": "parents", "Mon secret": "privee"} {
		marie.Post("/taches", map[string]string{"titre": titre, "repetition": "unique", "visibilite": visibilite})
		id := idTache(t, a, titre)
		if code, _ := marie.Post(fmt.Sprintf("/taches/%d/modele", id), nil); code != 200 {
			t.Fatalf("%s : modèle %d", titre, code)
		}
		marie.Post(fmt.Sprintf("/taches/%d/commentaires", id), map[string]string{"texte": "Chez Mamie"})
		for _, adresse := range []string{fmt.Sprintf("/taches/%d/commentaires", id), fmt.Sprintf("/taches/nouvelle?copie=%d", id)} {
			if code, page := lea.Get(adresse); code != 404 || strings.Contains(page, titre) || strings.Contains(page, "Mamie") {
				t.Errorf("%s vu par Léa : %d", adresse, code)
			}
			attendu := map[string]int{"parents": 200, "privee": 404}[visibilite]
			if code, _ := paul.Get(adresse); code != attendu {
				t.Errorf("%s vu par Paul : %d", adresse, code)
			}
		}
		if code, _ := lea.Post(fmt.Sprintf("/taches/%d/commentaires", id), map[string]string{"texte": "Coucou"}); code != 404 {
			t.Errorf("commentaire de Léa : %d", code)
		}
	}
	if _, page := lea.Get("/taches/modeles"); strings.Contains(page, "secret") {
		t.Error("modèle caché vu par Léa")
	}
	if _, page := paul.Get("/taches/modeles"); !strings.Contains(page, "Cadeau secret") || strings.Contains(page, "Mon secret") {
		t.Error("modèles vus par Paul")
	}
	for _, id := range []string{"1", "2"} {
		if code, _ := lea.Get("/taches/nouvelle?modele=" + id); code != 404 {
			t.Errorf("modèle %s ouvert par Léa : %d", id, code)
		}
		if code, _ := lea.Post("/taches/modeles", map[string]string{"id": id, "action": "supprimer"}); code != 404 {
			t.Errorf("modèle %s supprimé par Léa : %d", id, code)
		}
	}
}

func TestCommentaires(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Vitres", "repetition": "unique", "assigne": "1"})
	id := idTache(t, a, "Vitres")
	adresse := fmt.Sprintf("/taches/%d/commentaires", id)
	lea.Get(adresse)
	if _, page := lea.Post(adresse, map[string]string{"texte": "Il manque du <produit>"}); !strings.Contains(page, "Il manque du &lt;produit&gt;") || !strings.Contains(page, "Léa") {
		t.Fatal("commentaire absent")
	}
	if _, page := marie.Get("/taches"); !strings.Contains(page, "💬 1") {
		t.Fatal("nombre absent de la liste")
	}
	marie.Get(adresse)
	marie.Post(adresse, map[string]string{"texte": "J'en rachète"})
	// Léa retire le sien, pas celui de Marie ; Marie peut tout retirer.
	if code, _ := lea.Post(adresse+"/2/supprimer", nil); code != 403 {
		t.Fatalf("celui de Marie : %d", code)
	}
	if code, _ := lea.Post(adresse+"/1/supprimer", nil); code != 200 {
		t.Fatalf("le sien : %d", code)
	}
	if code, _ := lea.Post(adresse+"/1/supprimer", nil); code != 404 {
		t.Fatalf("déjà retiré : %d", code)
	}
	for _, texte := range []string{" ", strings.Repeat("é", commentaireLettre+1)} {
		if code, _ := marie.Post(adresse, map[string]string{"texte": texte}); code != 400 {
			t.Errorf("%d lettres : %d", len(texte), code)
		}
	}
	for i := 1; i < commentairesMax; i++ {
		a.Q.AjouterCommentaireTache(context.Background(), donnees.AjouterCommentaireTacheParams{TacheID: id, Texte: "x"})
	}
	if code, _ := marie.Post(adresse, map[string]string{"texte": "de trop"}); code != 400 {
		t.Fatalf("plafond : %d", code)
	}
}
