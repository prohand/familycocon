// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
	"familycocon/internal/texte"
)

// Catégorie devinée d'après le libellé : accents, majuscules, pluriels,
// plusieurs mots, sens (dépense ou revenu).
func TestDevinerCategorie(t *testing.T) {
	for _, c := range []struct{ libelle, sens, cat string }{
		{"Essence", "depense", "transport"},
		{"ESSENCE TOTAL", "depense", "transport"},
		{"Plein carburant", "depense", "transport"},
		{"Station-service Total", "depense", "transport"},
		{"Péage A7", "depense", "transport"},
		{"PEAGE", "depense", "transport"},
		{"Pneus hiver", "depense", "transport"},
		{"Cantine de Léa", "depense", "ecole"},
		{"L'École", "depense", "ecole"},
		{"fournitures scolaires", "depense", "ecole"},
		{"Pharmacie du centre", "depense", "sante"},
		{"Médecin", "depense", "sante"},
		{"Dr Martin", "depense", "sante"},
		{"dentiste", "depense", "sante"},
		{"Loyer décembre", "depense", "logement"},
		{"Facture EDF", "depense", "energie"},
		{"Électricité", "depense", "energie"},
		{"Eau", "depense", "energie"},
		{"Box internet", "depense", "abonnements"},
		{"Assurance voiture", "depense", "assurances"},
		{"Assurance vie", "depense", "epargne"},
		{"Restaurant", "depense", "restaurants"},
		{"Uber Eats", "depense", "restaurants"},
		{"Uber", "depense", "transport"},
		{"Cinéma", "depense", "loisirs"},
		{"Centre de loisirs", "depense", "garde"},
		{"Restos du cœur", "depense", "dons"},
		{"Œuvre", "depense", ""},
		{"Boxe", "depense", "sport"},
		{"Carrefour", "depense", "courses"},
		{"Totalement autre chose", "depense", ""},
		{"", "depense", ""},
		{"🎁 Cadeau", "depense", "cadeaux"},
		// Revenus : seulement les catégories de revenu.
		{"Salaire novembre", "revenu", "salaire"},
		{"Prime d'activité", "revenu", "aides"},
		{"Prime", "revenu", "salaire"},
		{"Remboursement mutuelle", "revenu", "remboursements"},
		{"Mutuelle", "depense", "assurances"},
		{"Essence", "revenu", ""},
	} {
		if got := DevinerCategorie(c.libelle, c.sens); got != c.cat {
			t.Errorf("DevinerCategorie(%q, %s) = %q, attendu %q", c.libelle, c.sens, got, c.cat)
		}
	}
}

// La table : des catégories qui existent, des mots déjà « pliés » (sans
// accent, minuscules, lettres et chiffres), jamais deux fois dans un même sens.
func TestMotsCategories(t *testing.T) {
	vus := map[string]string{}
	for cle, mots := range motsCategories {
		cat, ok := CategorieParCle(cle)
		if !ok || estVirement(cle) {
			t.Errorf("catégorie inconnue : %q", cle)
			continue
		}
		for _, m := range mots {
			if m == "" || strings.Join(motsLibelle(m), " ") != m || texte.Plier(m) != m || strings.Contains(m, "|") {
				t.Errorf("%s : mot mal écrit %q", cle, m)
			}
			if autre, ok := vus[cat.Sens+":"+m]; ok {
				t.Errorf("%q dans %s et %s", m, autre, cle)
			}
			vus[cat.Sens+":"+m] = cle
		}
	}
}

// Le formulaire porte les mots (data-mots) de ses catégories seulement ;
// un libellé déjà vu garde sa catégorie (data-cat, prioritaire dans app.js).
func TestFormulaireMots(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	_, f := marie.Get("/budget/nouvelle")
	if !strings.Contains(f, `value="transport" data-mots="essence|carburant|`) || strings.Contains(f, `data-mots="salaire|`) {
		t.Fatal("formulaire de dépense : mots des catégories")
	}
	// Libellé juste sous le montant, catégories après.
	if i, j, k := strings.Index(f, `name="montant"`), strings.Index(f, `name="libelle"`), strings.Index(f, `name="categorie"`); i < 0 || !(i < j && j < k) {
		t.Fatal("formulaire : le libellé doit suivre le montant, avant les catégories")
	}
	// « Jusqu'au » et « Date variable » dans le bloc caché pour « Une seule fois ».
	if !strings.Contains(f, `class="champ si-revient"><span>Jusqu'au`) || !strings.Contains(f, `<div class="si-revient">`) {
		t.Fatal("formulaire : bloc si-revient")
	}
	_, f = marie.Get("/budget/nouvelle?sens=revenu")
	if !strings.Contains(f, `data-mots="salaire|paie|`) || strings.Contains(f, `data-mots="essence|`) {
		t.Fatal("formulaire de revenu : mots des catégories")
	}
	// Modifier une opération : rien à deviner.
	jour := essai.Maintenant().Format("2006-01-02")
	marie.Post("/budget", map[string]string{"montant": "50", "categorie": "transport", "libelle": "Plein", "jour": jour})
	_, p := marie.Get("/budget?mois=" + jour[:7])
	id := essai.Trouver(t, p, `href="/budget/(\d+)"`)
	if _, f = marie.Get("/budget/" + id); strings.Contains(f, "data-mots") || strings.Contains(f, "data-cat-auto") {
		t.Fatal("fiche d'une opération : mots des catégories")
	}
	if _, f = marie.Get("/budget/nouvelle"); !strings.Contains(f, `<option value="Plein" data-cat="transport">`) {
		t.Fatal("libellé déjà vu : catégorie de la dernière fois")
	}
}
