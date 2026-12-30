// SPDX-License-Identifier: GPL-3.0-or-later

package voyages

import (
	"testing"

	"familycocon/internal/agenda"
	"familycocon/internal/appli"
	"familycocon/internal/essai"
)

// « Annuler » après avoir retiré une affaire, voyage supprimé entre-temps :
// rien à remettre, pas d'erreur interne.
func TestRevueAnnulerVoyageSupprime(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { agenda.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().AddDate(0, 0, 5).Format("2006-01-02")
	marie.Post("/voyages", map[string]string{"nom": "Bretagne", "du": jour, "au": jour, "voyageur": "1"})
	if _, err := a.DB.Exec("INSERT INTO voyages_valise (voyage_id, texte) VALUES (1, 'Bottes')"); err != nil {
		t.Fatal(err)
	}
	marie.Htmx = true
	marie.Post("/voyages/affaires/1/supprimer", nil)
	u := essai.Trouver(t, marie.EnTetes.Get("HX-Trigger"), `(/annuler/[a-f0-9]+)`)
	if _, err := a.DB.Exec("DELETE FROM voyages"); err != nil {
		t.Fatal(err)
	}
	if code, _ := marie.Post(u, nil); code != 204 {
		t.Errorf("annuler : %d", code)
	}
}
