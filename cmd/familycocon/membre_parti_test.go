// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Paul a quitté la famille. Ouvrir une fiche à son nom et l'enregistrer sans
// rien changer ne l'efface pas : elle reste à « Ancien membre ».
func TestFicheDeMembrePartiGardeSonNom(t *testing.T) {
	b, _ := bancRiche(t)
	paul := b.parID["Paul"]
	fiches := []struct{ table, ou, page, action string }{
		{"operations", "perso_de = 0 AND virement_id IS NULL", "/budget/{id}", "/budget/{id}"},
		{"recurrences", "perso_de = 0 AND virement = 0 AND libelle = 'Assurance'", "/recurrences/{id}", "/recurrences/{id}"},
		{"abonnements", "1", "/abonnements/{id}", "/abonnements/{id}"},
		{"frais", "1", "/frais/{id}", "/frais/{id}"},
		{"activites", "1", "/activites/{id}/modifier", "/activites/{id}"},
		{"projet_etapes", "projet_id IN (SELECT id FROM projets WHERE perso_de = 0)", "/projets/{projet}", "/projets/etapes/{id}/modifier"},
	}
	for _, x := range []string{"operations", "recurrences", "frais", "activites", "projet_etapes", "partages_lignes"} {
		b.sql(fmt.Sprintf("UPDATE %s SET membre_id = %d", x, paul))
	}
	b.marie.Get("/budget/nouvelle")
	b.marie.Post("/budget", map[string]string{"montant": "50", "categorie": "logement", "libelle": "Assurance", "jour": essai.Maintenant().Format("2006-01-02"),
		"frequence": "mois", "membre": fmt.Sprint(paul)})
	b.marie.Get("/famille")
	if code, _ := b.marie.Post(fmt.Sprintf("/famille/membres/%d/retirer", paul), nil); code != 200 {
		t.Fatalf("retrait de Paul : %d", code)
	}
	if _, p := b.marie.Get("/partages"); !strings.Contains(p, "Ancien membre") {
		t.Error("frais partagés : la ligne a perdu « Ancien membre »")
	}
	for _, f := range fiches {
		projet, de, lien := "0", f.table, "x.id"
		if f.table == "projet_etapes" {
			projet = "projet_id"
		}
		if f.table == "abonnements" {
			de, lien = "recurrences", "(SELECT recurrence_id FROM abonnements WHERE id = x.id)"
		}
		var id, autre int64
		if err := b.a.DB.QueryRow(fmt.Sprintf("SELECT id, %s FROM %s x WHERE %s ORDER BY id LIMIT 1", projet, f.table, f.ou)).Scan(&id, &autre); err != nil {
			t.Errorf("%s : rien à essayer (%v)", f.table, err)
			continue
		}
		adresse := func(s string) string {
			return strings.NewReplacer("{id}", fmt.Sprint(id), "{projet}", fmt.Sprint(autre)).Replace(s)
		}
		_, p := b.marie.Get(adresse(f.page))
		if !strings.Contains(p, "Ancien membre") {
			t.Errorf("%s : « Ancien membre » absent de la fiche", f.table)
		}
		if code, r := b.marie.PostValeurs(adresse(f.action), essai.Formulaire(t, p, adresse(f.action))); code != 200 {
			t.Errorf("%s : enregistrement refusé (%d) %s", f.table, code, r)
		}
		var apres int64
		if err := b.a.DB.QueryRow(fmt.Sprintf("SELECT COALESCE((SELECT membre_id FROM %s WHERE id = %s), 0) FROM %s x WHERE id = %d", de, lien, f.table, id)).Scan(&apres); err != nil || apres != paul {
			t.Errorf("%s : au nom de %d après enregistrement, attendu %d (%v)", f.table, apres, paul, err)
		}
	}
}
