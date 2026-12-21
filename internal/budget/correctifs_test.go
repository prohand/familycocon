// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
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

// Virement ou opération qui revient envoyés deux fois de suite : un seul.
// Un autre montant, ou plus de 10 secondes après : bien écrit.
func TestDoubleEnvoi(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	compter := func(quoi, requete string, attendu int) {
		t.Helper()
		var n int
		if err := a.DB.QueryRow(requete).Scan(&n); err != nil || n != attendu {
			t.Errorf("%s : %d, attendu %d (%v)", quoi, n, attendu, err)
		}
	}
	jour := essai.Maintenant().Format("2006-01-02")
	marie.Get("/budget/nouvelle")
	virement := map[string]string{"montant": "500", "jour": jour}
	marie.Post("/budget/virement", virement)
	if code, _ := marie.Post("/budget/virement", virement); code != 200 {
		t.Errorf("second envoi : %d", code)
	}
	compter("virement en double", `SELECT count(*) FROM operations`, 2) // les deux moitiés
	marie.Post("/budget/virement", map[string]string{"montant": "501", "jour": jour})
	compter("autre montant", `SELECT count(*) FROM operations`, 4)
	if _, err := a.DB.Exec(`UPDATE operations SET cree_le = cree_le - 60`); err != nil {
		t.Fatal(err)
	}
	marie.Post("/budget/virement", virement)
	compter("une minute après", `SELECT count(*) FROM operations`, 6)

	mensuel := map[string]string{"montant": "300", "jour": jour, "frequence": "mois"}
	marie.Post("/budget/virement", mensuel)
	marie.Post("/budget/virement", mensuel)
	compter("virement qui revient", `SELECT count(*) FROM recurrences`, 1)
	loyer := map[string]string{"sens": "depense", "montant": "700", "categorie": "logement", "libelle": "Loyer", "jour": jour, "frequence": "mois"}
	marie.Post("/budget", loyer)
	marie.Post("/budget", loyer)
	compter("opération qui revient", `SELECT count(*) FROM recurrences`, 2)
}
