// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"slices"
	"testing"

	"familycocon/internal/essai"
)

// Piano du lundi au mardi : la fois annulée, la fois modifiée et le conducteur
// d'un jour suivent, la même semaine.
func TestRevueSerieChangeDeJour(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lundi := essai.Maintenant()
	lundi = lundi.AddDate(0, 0, -int(lundi.Weekday()+6)%7)
	cle := func(j int) string { return lundi.AddDate(0, 0, j).Format("2006-01-02") }
	f := map[string]string{"titre": "Piano", "date": cle(0), "heure_debut": "17:00", "heure_fin": "18:00", "repetition": "semaine"}
	marie.Post("/agenda", f)
	marie.Post("/agenda/1/sauter", map[string]string{"jour": cle(7)})
	marie.Post("/agenda/1/fois", map[string]string{"jour": cle(14), "titre": "Piano (salle 2)", "date": cle(14), "heure_debut": "17:00", "heure_fin": "18:00"})
	marie.Post("/agenda/1/conducteur", map[string]string{"jour": cle(21), "conducteur": "1"})
	jours := func() (out []string) {
		t.Helper()
		for _, r := range []string{"SELECT jour || ' ' || modifiee || ' ' || CASE nouveau_debut WHEN 0 THEN '' ELSE date(nouveau_debut, 'unixepoch') END FROM evenements_exceptions ORDER BY jour",
			"SELECT jour FROM evenements_conducteurs ORDER BY jour"} {
			l, err := a.DB.Query(r)
			if err != nil {
				t.Fatal(err)
			}
			for l.Next() {
				var s string
				_ = l.Scan(&s)
				out = append(out, s)
			}
			_ = l.Close()
		}
		return
	}
	if l := jours(); !slices.Equal(l, []string{cle(7) + " 0 ", cle(14) + " 1 " + cle(14), cle(21)}) {
		t.Fatalf("avant : %q", l)
	}
	f["date"] = cle(1)
	marie.Post("/agenda/1", f)
	if l := jours(); !slices.Equal(l, []string{cle(8) + " 0 ", cle(15) + " 1 " + cle(15), cle(22)}) {
		t.Errorf("du lundi au mardi : %q", l)
	}
	// Puis au dimanche, puis de retour au lundi : rien ne se perd.
	f["date"] = cle(6)
	marie.Post("/agenda/1", f)
	f["date"] = cle(0)
	marie.Post("/agenda/1", f)
	if l := jours(); !slices.Equal(l, []string{cle(7) + " 0 ", cle(14) + " 1 " + cle(14), cle(21)}) {
		t.Errorf("retour au lundi : %q", l)
	}
}
