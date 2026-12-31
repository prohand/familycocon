// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
)

// Agenda dans le téléphone : la note arrive sans les signes de mise en forme
// de l'éditeur ; l'adresse d'un lien reste.
func TestFluxNoteSansSignes(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paris, _ := time.LoadLocation("Europe/Paris")
	marie.Get("/agenda/nouveau")
	marie.Post("/agenda", map[string]string{"titre": "Sortie", "date": time.Now().In(paris).AddDate(0, 0, 2).Format("2006-01-02"),
		"note": "**Apporter** le ++sac++\n[x] goûter\n[Plan](https://exemple.fr/a_b)"})
	_, page := marie.Post("/agenda/calendrier", nil)
	lien := essai.Trouver(t, page, `value="(http[^"]+\.ics)"`)
	_, ics := essai.NouveauNavigateur(t, srv).Get(lien[strings.Index(lien, "/ical/"):])
	ics = strings.ReplaceAll(ics, "\r\n ", "") // lignes dépliées
	if attendu := `DESCRIPTION:Apporter le sac\n☑ goûter\nPlan (https://exemple.fr/a_b)` + "\r\n"; !strings.Contains(ics, attendu) {
		_, note, _ := strings.Cut(ics, "DESCRIPTION:")
		note, _, _ = strings.Cut(note, "\r\n")
		t.Errorf("DESCRIPTION:%s", note)
	}
}

// Google Agenda envoie les descriptions mises en forme en HTML : pas de
// « <br> » affiché dans la note. Un texte simple ne change pas.
func TestDescriptionHTML(t *testing.T) {
	for recu, attendu := range map[string]string{
		`Bonjour\,<br>Apporter <b>un pique-nique</b>&nbsp;!<br><a href="https://exemple.fr/plan">Plan</a>`: "Bonjour,\nApporter **un pique-nique** !\n[Plan](https://exemple.fr/plan)",
		`Salle 3\; moins de 12 ans < 30 €\nJean <jean@exemple.fr>`:                                         "Salle 3; moins de 12 ans < 30 €\nJean <jean@exemple.fr>",
	} {
		l, err := lireICS(strings.NewReader("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:1\r\nSUMMARY:Sortie\r\nDTSTART:20270105T080000Z\r\nDESCRIPTION:"+recu+"\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"),
			time.UTC, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC))
		if err != nil || len(l) != 1 {
			t.Fatal(l, err)
		}
		if l[0].Note != attendu {
			t.Errorf("obtenu  %q\nattendu %q", l[0].Note, attendu)
		}
	}
}
