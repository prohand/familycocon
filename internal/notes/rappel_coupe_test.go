// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Les notifications des notes sont décochées au départ : sans un mot sur la
// page, on programme un rappel qui n'arrivera jamais (les tâches le disent).
func TestRappelDeNoteCoupeDitSurLaPage(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/notes/nouvelle")
	marie.Post("/notes", map[string]string{"titre": "Plombier", "texte": "Rappeler le plombier"})
	const lien = `href="/moi?ouvrir=notifications#notifications"`

	// Aucun appareil abonné.
	if _, p := marie.Get("/notes/1"); !strings.Contains(p, "Me le rappeler") || !strings.Contains(p, "Notifications non activées") || !strings.Contains(p, lien) {
		t.Error("sans appareil : la page ne dit pas que le rappel n'arrivera pas")
	}
	// Un appareil abonné, réglages de départ : le module Notes est décoché.
	if _, err := a.DB.Exec(`INSERT INTO abonnements_push (membre_id, adresse, p256dh, auth, cree_le) VALUES (1, 'https://exemple.invalid/x', x'00', x'00', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/notes/1"); !strings.Contains(p, "Notifications « Notes » décochées") {
		t.Error("réglages de départ : la page ne dit pas que le rappel n'arrivera pas")
	}
	// Module coché : plus d'avertissement.
	if _, err := a.DB.Exec(`UPDATE membres SET push_modules = push_modules || ',notes'`); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/notes/1"); strings.Contains(p, "vous ne recevrez pas ce rappel") {
		t.Error("module coché : avertissement en trop")
	}
}
