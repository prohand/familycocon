// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Agenda dans le téléphone : l'adresse d'un lien « mailto: » (l'éditeur
// l'accepte) part avec la note, comme celle d'une page web.
func TestFluxLienMail(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/agenda/nouveau")
	marie.Post("/agenda", map[string]string{"titre": "Tournoi", "date": essai.Maintenant().AddDate(0, 0, 2).Format("2006-01-02"),
		"note": "[Écrire au club](mailto:club_foot@exemple.fr)"})
	_, page := marie.Post("/agenda/calendrier", nil)
	lien := essai.Trouver(t, page, `value="(http[^"]+\.ics)"`)
	_, ics := essai.NouveauNavigateur(t, srv).Get(lien[strings.Index(lien, "/ical/"):])
	ics = strings.ReplaceAll(ics, "\r\n ", "") // lignes dépliées
	if !strings.Contains(ics, "DESCRIPTION:Écrire au club (club_foot@exemple.fr)\r\n") {
		_, note, _ := strings.Cut(ics, "DESCRIPTION:")
		note, _, _ = strings.Cut(note, "\r\n")
		t.Errorf("DESCRIPTION:%s : l'adresse est perdue", note)
	}
}
