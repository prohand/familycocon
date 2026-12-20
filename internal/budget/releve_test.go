// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"regexp"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Formats de relevés courants des banques françaises (inventés pour le test).
func TestLireReleve(t *testing.T) {
	cas := []struct {
		nom, fichier string
		attendu      []ligneReleve // dans l'ordre (plus récent d'abord)
		ignorees     int
	}{
		{"débit et crédit, Windows-1252, en-tête de compte",
			"Compte courant n\xb0 0000;;;\r\nSolde au 30/11/2026;1 234,56;;\r\n\r\nDate;Libell\xe9;D\xe9bit euros;Cr\xe9dit euros;\r\n" +
				"28/11/2026;\"CB CARREFOUR  27/11\";52,30;;\r\n27/11/2026;VIR SALAIRE NOVEMBRE;;2 150,00;\r\n" +
				"26/11/2026;PRLV SEPA EDF;-78,12;;\r\n",
			[]ligneReleve{{Jour: "2026-11-28", Montant: 5230, Sens: "depense", Libelle: "CB CARREFOUR 27/11"},
				{Jour: "2026-11-27", Montant: 215000, Sens: "revenu", Libelle: "VIR SALAIRE NOVEMBRE"},
				{Jour: "2026-11-26", Montant: 7812, Sens: "depense", Libelle: "PRLV SEPA EDF"}}, 0},
		{"montant signé, virgules, dates ISO, ordre croissant",
			"dateOp,dateVal,label,category,amount\n2026-11-02,2026-11-03,\"PHARMACIE DU CENTRE, LYON\",Santé,-12.50\n" +
				"2026-11-05,2026-11-05,REMBOURSEMENT CPAM,Santé,\"1,234.00\"\n",
			[]ligneReleve{{Jour: "2026-11-05", Montant: 123400, Sens: "revenu", Libelle: "REMBOURSEMENT CPAM"},
				{Jour: "2026-11-02", Montant: 1250, Sens: "depense", Libelle: "PHARMACIE DU CENTRE, LYON"}}, 0},
		{"sans titres, tabulations",
			"03/12/2026\tBOULANGERIE MARIE\t-4,20\n04/12/2026\tREMISE CHEQUE\t50\n",
			[]ligneReleve{{Jour: "2026-12-04", Montant: 5000, Sens: "revenu", Libelle: "REMISE CHEQUE"},
				{Jour: "2026-12-03", Montant: 420, Sens: "depense", Libelle: "BOULANGERIE MARIE"}}, 0},
		// Avant : la virgule (plus fréquente) était choisie, « Colonnes introuvables ».
		{"points-virgules, libellés pleins de virgules",
			"Date;Libellé;Montant\n01/12/2026;PRLV SEPA EDF, REF 12, ECH 01;-80,00\n02/12/2026;CB LECLERC, 01/12, CARTE 4;-25,10\n" +
				"03/12/2026;VIR M. DUPONT, LOYER, DEC;600,00\n",
			[]ligneReleve{{Jour: "2026-12-03", Montant: 60000, Sens: "revenu", Libelle: "VIR M. DUPONT, LOYER, DEC"},
				{Jour: "2026-12-02", Montant: 2510, Sens: "depense", Libelle: "CB LECLERC, 01/12, CARTE 4"},
				{Jour: "2026-12-01", Montant: 8000, Sens: "depense", Libelle: "PRLV SEPA EDF, REF 12, ECH 01"}}, 0},
		// Avant : la dernière colonne (crédit) seule était lue, dépenses en revenus.
		{"sans titres, débit et crédit",
			"05/12/2026;CB PHARMACIE;12,40;\n06/12/2026;VIR CAF;;150,00\n07/12/2026;CB BOULANGERIE;3,20;\n",
			[]ligneReleve{{Jour: "2026-12-07", Montant: 320, Sens: "depense", Libelle: "CB BOULANGERIE"},
				{Jour: "2026-12-06", Montant: 15000, Sens: "revenu", Libelle: "VIR CAF"},
				{Jour: "2026-12-05", Montant: 1240, Sens: "depense", Libelle: "CB PHARMACIE"}}, 0},
		// Avant : le solde (dernière colonne) était pris pour le montant.
		{"sans titres, solde en fin de ligne",
			"05/12/2026;CB PHARMACIE;-12,40;987,60\n06/12/2026;VIR CAF;150,00;1137,60\n",
			[]ligneReleve{{Jour: "2026-12-06", Montant: 15000, Sens: "revenu", Libelle: "VIR CAF"},
				{Jour: "2026-12-05", Montant: 1240, Sens: "depense", Libelle: "CB PHARMACIE"}}, 0},
	}
	for _, c := range cas {
		ops, ign, msg := lireReleve(strings.NewReader(c.fichier))
		if msg != "" {
			t.Fatalf("%s : %s", c.nom, msg)
		}
		if len(ops) != len(c.attendu) || ign != c.ignorees {
			t.Fatalf("%s : %d opérations, %d ignorées : %+v", c.nom, len(ops), ign, ops)
		}
		for i, o := range ops {
			if o != c.attendu[i] {
				t.Errorf("%s, ligne %d : %+v, attendu %+v", c.nom, i, o, c.attendu[i])
			}
		}
	}
	if _, _, msg := lireReleve(strings.NewReader("bonjour\nau revoir\n")); msg == "" {
		t.Fatal("un fichier sans opérations doit être refusé")
	}
}

func TestMontantReleve(t *testing.T) {
	for s, v := range map[string]int64{"-1 234,56": -123456, "1.234,56": 123456, "1,234.56": 123456, "+12.5 €": 1250,
		"12,50-": -1250, "(3,00)": -300, "1234": 123400, "1.234": 123400, "0,99": 99, "\u00a0-7,00\u00a0EUR": -700} {
		if c, ok := montantReleve(s); !ok || c != v {
			t.Errorf("%q : %d %v, attendu %d", s, c, ok, v)
		}
	}
	for _, s := range []string{"", "abc", "12,3,4,5x", "--3"} {
		if _, ok := montantReleve(s); ok {
			t.Errorf("%q accepté", s)
		}
	}
}

// De bout en bout : aperçu avec catégories devinées, doublon décoché,
// enregistrement des lignes cochées seulement.
func TestImportReleve(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/budget/nouvelle")
	marie.Post("/budget", map[string]string{"categorie": "courses", "montant": "52,30", "jour": "2026-11-28", "libelle": "Courses"})

	marie.Get("/budget/import?compte=commun")
	releve := "Date;Libellé;Montant\n28/11/2026;CB CARREFOUR 27/11;-52,30\n27/11/2026;PHARMACIE DU PARC;-8,40\n25/11/2026;VIR SALAIRE;2100\n"
	code, page := marie.PostFichiers("/budget/import?compte=commun", nil, essai.Fichier{Champ: "fichier", Nom: "releve.csv", Contenu: []byte(releve)})
	if code != 200 || !strings.Contains(page, "3 opérations lues, dont 1 déjà notée") {
		t.Fatalf("aperçu : %d\n%s", code, page)
	}
	if !strings.Contains(page, `<option value="sante" selected>`) || !strings.Contains(page, `<option value="salaire" selected>`) {
		t.Fatal("catégories non devinées")
	}
	coches := regexp.MustCompile(`name="garder" value="(\d+)"[^>]*checked`).FindAllStringSubmatch(page, -1)
	if len(coches) != 2 {
		t.Fatalf("2 lignes cochées attendues (le doublon décoché) : %v", coches)
	}
	// Le formulaire renvoyé tel quel, sans la ligne du salaire.
	champs := map[string][]string{}
	for _, m := range regexp.MustCompile(`name="(jour|sens|montant|libelle|avant)" value="([^"]*)"`).FindAllStringSubmatch(page, -1) {
		champs[m[1]] = append(champs[m[1]], m[2])
	}
	for _, m := range regexp.MustCompile(`(?s)<select name="categorie".*?<option value="([^"]+)" selected>`).FindAllStringSubmatch(page, -1) {
		champs["categorie"] = append(champs["categorie"], m[1])
	}
	champs["garder"] = []string{"1"}
	v := map[string][]string{}
	for k, x := range champs {
		v[k] = x
	}
	if code, page := marie.PostValeurs("/budget/import/valider?compte=commun", v); code != 200 || !strings.Contains(page, "1 opération importée") {
		t.Fatalf("enregistrement : %d\n%s", code, page)
	}
	// Le même aperçu envoyé une seconde fois (retour arrière) : rien en double.
	if code, page := marie.PostValeurs("/budget/import/valider?compte=commun", v); code != 200 || !strings.Contains(page, "déjà importées") {
		t.Fatalf("second envoi : %d\n%s", code, page)
	}
	_, page = marie.Get("/budget?compte=commun&mois=2026-11")
	if !strings.Contains(page, "PHARMACIE DU PARC") || strings.Contains(page, "VIR SALAIRE") || strings.Count(page, "52,30") < 1 {
		t.Fatalf("budget après import :\n%s", page)
	}
	if n := strings.Count(page, "PHARMACIE DU PARC"); n != 1 {
		t.Fatalf("opération importée %d fois", n)
	}
	// Une ligne « déjà notée ? » cochée exprès (deux achats identiques) :
	// importée quand même.
	v["garder"] = []string{"0"}
	if code, page := marie.PostValeurs("/budget/import/valider?compte=commun", v); code != 200 || !strings.Contains(page, "1 opération importée") {
		t.Fatalf("doublon voulu : %d\n%s", code, page)
	}
	// Un aperçu trafiqué est refusé.
	v["garder"] = []string{"1"}
	v["montant"][1] = "-5"
	if code, _ := marie.PostValeurs("/budget/import/valider?compte=commun", v); code != 400 {
		t.Fatalf("montant négatif accepté : %d", code)
	}
}
