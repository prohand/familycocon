// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/contacts"
	"familycocon/internal/essai"
	"familycocon/internal/suivi"
)

// Contacts, Adresses et Anniversaires cachés à Léa, Prestataires ouvert : elle
// ne choisit que parmi les « pro », et n'efface pas un contact qu'elle ne voit pas.
func TestRevueCarnetCacheListes(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { Brancher(a, suivi.Brancher(a)); contacts.Brancher(a) })
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Post("/contacts", map[string]string{"nom": "Dr Secret", "telephone": "06 99 88 77 66"})
	marie.Post("/contacts", map[string]string{"nom": "Véto Pro", "telephone": "06 11 11 11 11", "pro": "1"})
	mods := map[string]string{}
	for _, m := range appli.Catalogue {
		if m.Cle != "contacts" && m.Cle != "adresses" && m.Cle != "anniversaires" {
			mods["module_"+m.Cle] = "1"
		}
	}
	if code, _ := marie.Post("/famille/membres/2/modules", mods); code != 200 {
		t.Fatal(code)
	}
	if _, p := lea.Get("/animaux/nouveau"); strings.Contains(p, "Dr Secret") || !strings.Contains(p, "Véto Pro") {
		t.Error("liste de choix : tout le carnet, ou rien")
	}
	lea.Post("/animaux", map[string]string{"nom": "Rex", "espece": "chien", "veterinaire_id": "1"})
	if _, p := lea.Get("/animaux/1"); !strings.Contains(p, "Rex") || strings.Contains(p, "0699887766") {
		t.Error("contact caché cité sur la fiche")
	}
	veto := func() (n int64) {
		_ = a.DB.QueryRow("SELECT coalesce(veterinaire_id, 0) FROM animaux WHERE id = 1").Scan(&n)
		return
	}
	marie.Post("/animaux/1", map[string]string{"nom": "Rex", "espece": "chien", "veterinaire_id": "1"})
	lea.Post("/animaux/1", map[string]string{"nom": "Rex", "espece": "chien", "race": "Teckel", "veterinaire_id": ""})
	if veto() != 1 {
		t.Errorf("Léa enregistre la fiche : vétérinaire %d, il était caché pour elle", veto())
	}
	marie.Post("/animaux/1", map[string]string{"nom": "Rex", "espece": "chien", "veterinaire_id": ""})
	if veto() != 0 {
		t.Error("un parent peut l'enlever")
	}
}
