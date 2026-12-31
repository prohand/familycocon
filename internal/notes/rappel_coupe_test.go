// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
)

// Le rappel d'une note suit l'interrupteur « Rappels », coché au départ : il
// part sans autre réglage. Coupé, ou sans appareil, la page le dit. (Avant :
// il suivait « Notes », décoché au départ, et n'arrivait jamais.)
func TestRappelDeNoteReglagesDeDepart(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	if err := a.DemarrerPush(t.Context()); err != nil {
		t.Fatal(err)
	}
	marie := essai.Famille(t, srv)
	marie.Get("/notes/nouvelle")
	marie.Post("/notes", map[string]string{"titre": "Plombier", "texte": "Rappeler le plombier"})
	sql := func(s string) {
		t.Helper()
		if _, err := a.DB.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	const lien, coupe = `href="/moi?ouvrir=notifications#notifications"`, "vous ne recevrez pas ce rappel"

	if _, p := marie.Get("/notes/1"); !strings.Contains(p, "Me le rappeler") || !strings.Contains(p, "Notifications non activées") || !strings.Contains(p, lien) {
		t.Error("sans appareil : la page ne dit pas que le rappel n'arrivera pas")
	}
	// Un appareil abonné, à l'adresse impossible : essayer de lui envoyer
	// quelque chose le supprime (rien ne sort sur le réseau).
	sql(`INSERT INTO abonnements_push (membre_id, adresse, p256dh, auth, cree_le) VALUES (1, 'https://exemple.invalid/x', x'01', x'02', 1)`)
	if _, p := marie.Get("/notes/1"); strings.Contains(p, coupe) {
		t.Error("réglages de départ : avertissement en trop")
	}
	sql(`UPDATE membres SET push_modules = 'notes'`)
	if _, p := marie.Get("/notes/1"); !strings.Contains(p, "Notifications « Rappels » décochées") {
		t.Error("« Rappels » décoché : la page ne le dit pas")
	}
	sql(`UPDATE membres SET push_modules = 'agenda,taches,rappels'`) // « Notes » décoché, comme au départ
	sql(`UPDATE notes SET rappel_le = 1000, rappel_envoye = 0`)
	(&Module{a: a}).envoyerRappels(t.Context(), time.Now())
	n := 1
	for fin := time.Now().Add(5 * time.Second); n > 0 && time.Now().Before(fin); time.Sleep(20 * time.Millisecond) {
		if err := a.DB.QueryRow("SELECT count(*) FROM abonnements_push").Scan(&n); err != nil {
			t.Fatal(err)
		}
	}
	if n != 0 {
		t.Error("le rappel n'est pas parti vers l'appareil")
	}
}
