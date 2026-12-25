// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"strconv"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Liste des garanties : celle qui finit le plus tôt d'abord, sans date
// ensuite, les finies repliées en bas (sauf si un entretien y attend).
func TestGarantiesClassees(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/garanties/nouvelle")
	auj := essai.Maintenant()
	achat := func(mois int) string { return auj.AddDate(0, -mois, 0).Format("2006-01-02") }
	ajouter := func(nom, le string) {
		t.Helper()
		if code, p := marie.Post("/garanties", map[string]string{"nom": nom, "achat": le, "garantie_mois": "24"}); code != 200 {
			t.Fatalf("%s : %d\n%s", nom, code, p)
		}
	}
	ajouter("Finie seule", achat(40))
	_, p := marie.Get("/garanties")
	if !strings.Contains(p, `data-garder-ouvert="anciens-garanties" open>`) || strings.Contains(p, "Notez vos achats") {
		t.Fatalf("rien que des finies : dépliées, sans « aucun achat » :\n%s", p)
	}
	ajouter("Aspirateur", achat(2))
	ajouter("Bouilloire", "")
	ajouter("Cafetière", achat(12))
	ajouter("Chaudière", achat(50))
	ajouter("Drone", achat(30))
	var id int64
	if err := a.DB.QueryRow(`SELECT id FROM garanties WHERE nom = 'Chaudière'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(`DELETE FROM echeances WHERE objet_id = ? AND module = 'garanties'`, id); err != nil {
		t.Fatal(err)
	}
	if code, p := marie.Post("/suivi/garanties/"+strconv.FormatInt(id, 10)+"/echeances", map[string]string{"libelle": "Entretien", "jour": auj.AddDate(0, 0, 5).Format("2006-01-02"), "repetition_mois": "12"}); code != 200 {
		t.Fatalf("échéance : %d\n%s", code, p)
	}
	_, p = marie.Get("/garanties")
	avant := -1
	for _, x := range []string{"<b>Chaudière</b>", "Entretien", "<b>Cafetière</b>", "<b>Aspirateur</b>", "<b>Bouilloire</b>", "Garanties finies (2)", "<b>Drone</b>", "<b>Finie seule</b>"} {
		i := strings.Index(p, x)
		if i <= avant {
			t.Fatalf("« %s » absent ou mal placé :\n%s", x, p)
		}
		avant = i
	}
	// « Fin de garantie » jamais cochée, donc en retard : l'entretien reste
	// visible, en haut.
	if _, err := a.DB.Exec(`INSERT INTO echeances (famille_id, module, objet_id, libelle, jour, repetition_mois, cree_le) VALUES (1, 'garanties', ?, 'Fin de garantie', ?, 0, 1)`, id, achat(26)); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/garanties"); strings.Index(p, "<b>Chaudière</b>") > strings.Index(p, "Garanties finies (2)") || !strings.Contains(p, "⏰ Entretien") {
		t.Fatalf("entretien caché par la fin de garantie :\n%s", p)
	}
	if strings.Contains(p, `anciens-garanties" open`) {
		t.Fatal("garanties finies non repliées")
	}
}
