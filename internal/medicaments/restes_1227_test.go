// SPDX-License-Identifier: GPL-3.0-or-later

package medicaments

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// Serveur arrêté à 23 h 50, reparti juste après minuit : le rappel part
// quand même, une seule fois.
func TestRappelApresMinuit(t *testing.T) {
	x := donnees.Medicament{Heures: "00:05,23:50", TousLes: 1, Du: "2026-12-01", Au: "2026-12-20"}
	le := func(j, h, min int) time.Time { return time.Date(2026, 12, j, h, min, 0, 0, time.UTC) }
	for _, c := range []struct {
		quand       time.Time
		rappele     string
		jour, heure string
	}{
		{le(20, 23, 55), "", "2026-12-20", "23:50"},
		{le(21, 0, 4), "2026-12-20 00:05", "2026-12-20", "23:50"}, // dernier jour du traitement
		{le(21, 0, 4), "2026-12-20 23:50", "", ""},                // déjà parti
		{le(21, 0, 6), "", "", ""},                                // trop tard ; fini le 20
		{le(20, 0, 6), "2026-12-19 23:50", "2026-12-20", "00:05"},
	} {
		x.Rappele = c.rappele
		if j, h, ok := aRappeler(x, c.quand); j != c.jour || h != c.heure || ok != (c.heure != "") {
			t.Errorf("%v (%s) : %q %q", c.quand, c.rappele, j, h)
		}
	}
	// Ajouté après l'heure : rien.
	x.Rappele, x.CreeLe = "", le(20, 23, 58).Unix()
	if j, h, ok := aRappeler(x, le(21, 0, 1)); ok {
		t.Errorf("créé après : %q %q", j, h)
	}
}

// La prise de la veille déjà cochée : pas de rappel après minuit.
func TestRappelApresMinuitDejaPris(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	essai.Famille(t, srv)
	m := &Module{a: a}
	if _, err := a.DB.Exec(`UPDATE familles SET fuseau = 'UTC';
		INSERT INTO medicaments (id, famille_id, membre_id, nom, heures, tous_les, du, stock, cree_le) VALUES (1, 1, 1, 'Pris', '23:50', 1, '2026-12-01', -1, 1), (2, 1, 1, 'Oublié', '23:50', 1, '2026-12-01', -1, 1);
		INSERT INTO medicaments_prises (medicament_id, jour, heure, pris_le) VALUES (1, '2026-12-20', '23:50', 1)`); err != nil {
		t.Fatal(err)
	}
	m.envoyerRappels(t.Context(), time.Date(2026, 12, 21, 0, 2, 0, 0, time.UTC))
	for id, attendu := range map[int]string{1: "", 2: "2026-12-20 23:50"} {
		var s string
		if err := a.DB.QueryRow("SELECT rappele FROM medicaments WHERE id = ?", id).Scan(&s); err != nil || s != attendu {
			t.Errorf("médicament %d : rappelé %q, %q attendu (%v)", id, s, attendu, err)
		}
	}
}

// Après minuit, la page montre les prises de la veille pas cochées ; une fois
// cochée (pour la veille), une prise n'y est plus.
func TestPageApresMinuit(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	c := contexteTest(t, a, fuseauA(1))
	auj, veille := repetition.CleJour(c.Maintenant()), repetition.CleJour(c.Maintenant().AddDate(0, 0, -1))
	// Fini hier soir : la dernière prise se coche encore.
	if _, err := a.DB.Exec("INSERT INTO medicaments (id, famille_id, membre_id, nom, heures, tous_les, du, au, stock, cree_le) VALUES (1, 1, 1, 'Sirop', '20:00,23:30', 1, ?, ?, 5, 1), (2, 1, 1, 'Matin', '08:00', 1, ?, '', -1, 1)", veille, veille, auj); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec("INSERT INTO medicaments_prises (medicament_id, jour, heure, pris_le) VALUES (1, ?, '20:00', 1)", veille); err != nil {
		t.Fatal(err)
	}
	champ := `name="jour" value="` + veille + `"`
	_, p := marie.Get("/medicaments")
	if strings.Count(p, champ) != 1 || !strings.Contains(p, "Pris : Sirop, Marie, 23:30") {
		t.Fatalf("la prise de 23 h 30 d'hier, et elle seule :\n%s", p)
	}
	code, p := marie.Post("/medicaments/1/prise", map[string]string{"jour": veille, "heure": "23:30", "fait": "1"})
	if code != http.StatusOK || strings.Contains(p, champ) {
		t.Errorf("cochée hier, encore proposée (%d)", code)
	}
	var jour string
	if err := a.DB.QueryRow("SELECT jour FROM medicaments_prises WHERE heure = '23:30'").Scan(&jour); err != nil || jour != veille {
		t.Errorf("notée le %q (%v)", jour, err)
	}
	// Le matin, la veille n'est plus montrée.
	if _, err := a.DB.Exec("DELETE FROM medicaments_prises"); err != nil {
		t.Fatal(err)
	}
	// 9 h dans un autre fuseau, donc parfois un autre jour : la veille est
	// recalculée, sinon l'essai échoue selon l'heure où il est lancé.
	c = contexteTest(t, a, fuseauA(9))
	veille = repetition.CleJour(c.Maintenant().AddDate(0, 0, -1))
	if _, err := a.DB.Exec("UPDATE medicaments SET du = ?, au = ? WHERE id = 1", veille, veille); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/medicaments"); strings.Contains(p, "Pris : Sirop") {
		t.Error("le matin : la veille est encore là")
	}
}
