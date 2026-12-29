// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"slices"
	"strings"
	"testing"
)

// Relevés sans titres reconnus : le bon montant, dans le bon sens.
func TestReleveColonnesDevinees(t *testing.T) {
	salaire := ligneReleve{Jour: "2026-11-27", Montant: 215000, Sens: "revenu", Libelle: "VIR SEPA RECU SALAIRE"}
	courses := ligneReleve{Jour: "2026-11-28", Montant: 5230, Sens: "depense", Libelle: "CB CARREFOUR 27/11"}
	for nom, c := range map[string]struct {
		fichier string
		veut    []ligneReleve
	}{
		// Le solde, seul dans sa colonne, faisait du salaire une dépense.
		"montant signé, solde en haut": {"Compte de chèques;Compte;****1234;30/11/2026;;1 234,56\n28/11/2026;;;CB CARREFOUR 27/11;-52,30;\n27/11/2026;;;VIR SEPA RECU SALAIRE;2150,00;\n",
			[]ligneReleve{courses, salaire}},
		"colonne de zéros": {"28/11/2026;-52,30;Carte;;CB CARREFOUR 27/11;0;Divers;\n27/11/2026;2150,00;Virement;;VIR SEPA RECU SALAIRE;0;Divers;\n",
			[]ligneReleve{courses, salaire}},
		"titres inconnus": {"Jour,Quoi,Combien\n2026-11-28,CB CARREFOUR 27/11,-52.30\n2026-11-27,VIR SEPA RECU SALAIRE,2150.00\n",
			[]ligneReleve{courses, salaire}},
		"bénéficiaire": {"\"Date\",\"Bénéficiaire\",\"Type de transaction\",\"Montant (EUR)\"\n\"2026-11-28\",\"CB CARREFOUR 27/11\",\"Paiement Mastercard à l'étranger\",\"-52.30\"\n\"2026-11-27\",\"VIR SEPA RECU SALAIRE\",\"Virement\",\"2150.0\"\n",
			[]ligneReleve{courses, salaire}},
		"libellé court puis libellé": {"Date operation;Libelle court;Type operation;Libelle operation;Montant operation en euro\n28/11/2026;CARTE;Carte;CB CARREFOUR 27/11;-52,30\n27/11/2026;VIREMENT;Virement;VIR SEPA RECU SALAIRE;2150,00\n",
			[]ligneReleve{courses, salaire}},
	} {
		if ops, _, msg := lireReleve(strings.NewReader(c.fichier)); !slices.Equal(ops, c.veut) {
			t.Errorf("%s : %q %+v", nom, msg, ops)
		}
	}
}
