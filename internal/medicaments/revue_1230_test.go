// SPDX-License-Identifier: GPL-3.0-or-later

package medicaments

import (
	"net/url"
	"strings"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// Rappel réessayé après une panne : une prise donnée entre-temps n'y est plus.
func TestRevueRappelDejaDonne(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	essai.Famille(t, srv)
	jour := repetition.CleJour(essai.Maintenant())
	var l []priseDue
	for i, nom := range []string{"Doliprane", "Sirop"} {
		if _, err := a.DB.Exec("INSERT INTO medicaments (id, famille_id, membre_id, nom, heures, du, cree_le) VALUES (?, 1, 1, ?, '08:00', ?, 0)", i+1, nom, jour); err != nil {
			t.Fatal(err)
		}
		l = append(l, priseDue{texte: nom, famille: 1, cle: donnees.PriseNoteeParams{MedicamentID: int64(i + 1), Jour: jour, Heure: "08:00"}})
	}
	m := &Module{a: a}
	for i, veut := range []string{"Doliprane\nSirop", "Sirop", ""} {
		if s := m.aDonner(t.Context(), l); s != veut {
			t.Errorf("%d donné : %q, attendu %q", i, s, veut)
		}
		if i < 2 {
			if _, err := a.Q.NoterPrise(t.Context(), donnees.NoterPriseParams{MedicamentID: int64(i + 1), Jour: jour, Heure: "08:00", PrisLe: 1}); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Heure corrigée après une prise : elle reste donnée, à la nouvelle heure.
func TestRevueHeureCorrigee(t *testing.T) {
	jour := repetition.CleJour(essai.Maintenant())
	for _, x := range []struct {
		nom, avant, apres, donnees, veut string
	}{
		{"une heure corrigée", "08:00", "08:30", "08:00", "08:30"},
		{"tout décalé", "08:00,12:00,20:00", "09:00,13:00,21:00", "08:00,12:00", "09:00,13:00"},
		{"une prise de plus", "08:00", "08:30,20:00", "08:00", "08:30"},
		{"midi retiré : le soir reste à donner", "08:00,12:00,20:00", "08:00,20:00", "08:00,12:00", "08:00,12:00"},
		{"rien donné", "08:00", "08:30", "", ""},
	} {
		a, srv := essai.NouvelleApp(t, Brancher)
		marie := essai.Famille(t, srv)
		f := url.Values{"membre": {"1"}, "nom": {"Amoxicilline"}, "heure": strings.Split(x.avant, ","), "du": {jour}, "tous_les": {"1"}}
		marie.PostValeurs("/medicaments", f)
		for _, h := range strings.Split(x.donnees, ",") {
			if h != "" {
				marie.Post("/medicaments/1/prise", map[string]string{"jour": jour, "heure": h, "fait": "1"})
			}
		}
		f["heure"] = strings.Split(x.apres, ",")
		if code, p := marie.PostValeurs("/medicaments/1", f); code >= 400 {
			t.Fatal(code, p)
		}
		var got string
		if err := a.DB.QueryRow("SELECT coalesce(group_concat(heure), '') FROM (SELECT heure FROM medicaments_prises ORDER BY heure)").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != x.veut {
			t.Errorf("%s : %q, attendu %q", x.nom, got, x.veut)
		}
	}
}

// Rappel réessayé après une panne : un médicament supprimé, terminé ou dont
// l'heure a changé entre-temps n'est plus demandé.
func TestRappelMedicamentArrete(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	essai.Famille(t, srv)
	jour := repetition.CleJour(essai.Maintenant())
	m := &Module{a: a}
	for i, x := range []struct{ change, veut string }{
		{"UPDATE medicaments SET dose = '5 ml' WHERE id = ?", "Sirop"},
		{"DELETE FROM medicaments WHERE id = ?", ""},
		{"UPDATE medicaments SET au = '2020-01-01' WHERE id = ?", ""},
		{"UPDATE medicaments SET heures = '09:30,20:00' WHERE id = ?", ""},
	} {
		if _, err := a.DB.Exec("INSERT INTO medicaments (id, famille_id, membre_id, nom, heures, du, cree_le) VALUES (?, 1, 1, 'Sirop', '08:00,20:00', ?, 0)", i+1, jour); err != nil {
			t.Fatal(err)
		}
		l := []priseDue{{texte: "Sirop", famille: 1, cle: donnees.PriseNoteeParams{MedicamentID: int64(i + 1), Jour: jour, Heure: "08:00"}}}
		if _, err := a.DB.Exec(x.change, i+1); err != nil {
			t.Fatal(err)
		}
		if s := m.aDonner(t.Context(), l); s != x.veut {
			t.Errorf("%s : %q, attendu %q", x.change, s, x.veut)
		}
	}
}
