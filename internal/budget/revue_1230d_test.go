// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"strings"
	"testing"
)

// « 12€50 » : douze euros cinquante (ou un refus), jamais 1 250 €.
func TestRevue1230EuroAuMilieu(t *testing.T) {
	for _, s := range []string{"12€50", "12 € 50", "12 50"} {
		if v, err := LireMontant(s); err == nil && v != 1250 {
			t.Errorf("%q → %s €", s, MontantSaisie(v))
		}
	}
	for s, v := range map[string]int64{"1 234,56 €": 123456, "1\u202f234": 123400, "12 €": 1200, "12€50": 1250, "12 € 50": 1250, "€ 12,5": 1250, "12 ,50": 1250, "1 234 567": 123456700, "0": 0} {
		if x, err := LireMontantOuZero(s); err != nil || x != v {
			t.Errorf("%q → %d (%v)", s, x, err)
		}
	}
}

// Montants sans signe et une colonne « Débit » / « Crédit » (ou D / C) : une
// dépense ne devient pas un revenu.
func TestRevue1230ReleveSens(t *testing.T) {
	for _, f := range []string{
		"Date;Libellé;Montant;Sens\n22/11/2026;LECLERC;45,60;D\n21/11/2026;SALAIRE;2100,00;C\n",
		"Date;Libellé;Montant;Type\n22/11/2026;LECLERC;45,60;Débit\n21/11/2026;SALAIRE;2100,00;Crédit\n",
	} {
		ops, _, msg := lireReleve(strings.NewReader(f))
		if msg != "" {
			t.Fatal(msg)
		}
		for _, o := range ops {
			if veut := map[string]string{"LECLERC": "depense", "SALAIRE": "revenu"}[o.Libelle]; o.Sens != veut {
				t.Errorf("%s → %s", o.Libelle, o.Sens)
			}
		}
	}
}

// Dates courtes et signe moins d'un tableur.
func TestRevue1230ReleveFormats(t *testing.T) {
	for _, jour := range []string{"22-11-26", "22.11.26", "22/11/26", "20261122"} {
		ops, _, msg := lireReleve(strings.NewReader("Date;Libellé;Montant\n" + jour + ";LECLERC;−45,60\n"))
		if len(ops) != 1 || ops[0].Jour != "2026-11-22" || ops[0].Sens != "depense" || ops[0].Montant != 4560 {
			t.Errorf("%s : %q %+v", jour, msg, ops)
		}
	}
}
