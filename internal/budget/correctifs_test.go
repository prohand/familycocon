// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
)

// Relevés avec des colonnes particulières.
func TestReleveColonnes(t *testing.T) {
	for nom, c := range map[string]struct {
		fichier string
		montant int64
		sens    string
	}{
		"tabulations, débit vide":     {"Date\tLibellé\tDébit\tCrédit\n03/12/2026\tVIR SALAIRE\t\t2000,00\n", 200000, "revenu"},
		"débit/crédit en une colonne": {"Date;Libellé;Débit/Crédit\n03/12/2026;CB PAIN;-4,20\n", 420, "depense"},
		"valeur = date de valeur":     {"Date;Valeur;Libellé;Montant\n02.01.2026;03.01.2026;CB PAIN;-4,20\n", 420, "depense"},
		"valeur = montant":            {"Date;Libellé;Valeur\n03/12/2026;CB PAIN;-4,20\n", 420, "depense"},
	} {
		ops, _, msg := lireReleve(strings.NewReader(c.fichier))
		if msg != "" || len(ops) != 1 || ops[0].Montant != c.montant || ops[0].Sens != c.sens {
			t.Errorf("%s : %+v %q", nom, ops, msg)
		}
	}
}

// Arrêter une opération qui attend « C'est passé » : elle est bien finie.
func TestFinArretAConfirmer(t *testing.T) {
	auj := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	r := donnees.Recurrence{Debut: "2026-10-15", Frequence: "mois", Faites: 2, AConfirmer: 1}
	fin := FinArret(r, auj)
	r.Fin = fin
	if j, ok := Prochaine(r); ok {
		t.Fatalf("fin %s : encore une fois le %v", fin, j)
	}
	r = donnees.Recurrence{Debut: "2026-10-15", Frequence: "mois", Faites: 3}
	if fin := FinArret(r, auj); fin != "2026-12-21" {
		t.Fatalf("sans attente : %s", fin)
	}
}
