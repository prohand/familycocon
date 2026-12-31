// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
)

// Un mot en gras, ou une référence « REF_123 » (l'éditeur écrit « REF\_123 »),
// se trouve dans tous les modules qui ont l'éditeur, pas seulement les notes.
func TestRechercheTexteMisEnForme(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) {
		if err := brancherModules(a); err != nil {
			t.Fatal(err)
		}
	})
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant().Format("2006-01-02")
	const texte = `Dossier REF\_123, apporter la **clé rouge** du garage`
	marie.Post("/agenda", map[string]string{"titre": "Visite", "date": auj, "note": texte})
	marie.Post("/taches", map[string]string{"titre": "Plombier", "repetition": "unique", "description": texte})
	marie.Post("/projets", map[string]string{"nom": "Cuisine", "description": texte})
	marie.Post("/abonnements", map[string]string{"nom": "Assurance", "montant": "10", "frequence": "mois", "prochain": auj, "categorie": "abonnements", "notes": texte})
	for _, q := range []string{"dossier", "ref_123", "la+clé+rouge+du"} {
		_, page := marie.Get("/chercher?q=" + q)
		for _, nom := range []string{"Visite", "Plombier", "Cuisine", "Assurance"} {
			if !strings.Contains(page, nom) {
				t.Errorf("« %s » ne trouve pas « %s »", q, nom)
			}
		}
	}
}
