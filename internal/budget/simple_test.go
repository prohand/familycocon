// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"fmt"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Formulaire simple : 6 catégories montrées (les plus utilisées d'abord),
// les autres derrière « Voir toutes » ; le budget choisi est visible.
func TestFormulaireSimple(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().Format("2006-01-02")
	_, f := marie.Get("/budget/nouvelle?compte=commun")
	// Rien de noté : les plus courantes.
	montrees := func(f string) (l []string) {
		for _, x := range strings.Split(f, `<label class="depense`)[1:] {
			if !strings.HasPrefix(x, " en-plus") {
				_, x, _ = strings.Cut(x, `value="`)
				cle, _, _ := strings.Cut(x, `"`)
				l = append(l, cle)
			}
		}
		return l
	}
	if s := strings.Join(montrees(f), " "); s != "courses restaurants transport sante loisirs vetements" {
		t.Fatalf("catégories de départ : %s", s)
	}
	if strings.Count(f, `<label class="depense`) != 25 || !strings.Contains(f, "Voir toutes les catégories") {
		t.Fatal("catégories manquantes, ou pas de « Voir toutes »")
	}
	for i := range 3 {
		marie.Post("/budget", map[string]string{"compte": "commun", "montant": fmt.Sprint(10 + i), "categorie": "animaux", "jour": jour})
	}
	marie.Post("/budget", map[string]string{"compte": "commun", "montant": "9", "categorie": "dons", "jour": jour})
	// Une opération régulière ne compte pas : on ne la saisit pas chaque fois.
	marie.Post("/budget", map[string]string{"compte": "commun", "montant": "700", "categorie": "logement", "jour": jour, "frequence": "mois"})
	_, f = marie.Get("/budget/nouvelle?compte=commun")
	if s := strings.Join(montrees(f), " "); s != "animaux dons courses restaurants transport sante" {
		t.Fatalf("catégories les plus utilisées : %s", s)
	}
	// Chaque budget a les siennes.
	_, f = marie.Get("/budget/nouvelle?compte=perso")
	if s := strings.Join(montrees(f), " "); strings.Contains(s, "animaux") {
		t.Fatalf("catégories du commun dans le perso : %s", s)
	}
	if !strings.Contains(f, `name="compte" value="perso" checked`) || strings.Contains(f, `name="compte" value="commun" checked`) {
		t.Fatal("budget perso pas choisi dans le formulaire")
	}
	// Le choix du formulaire l'emporte sur le dernier budget ouvert (perso).
	marie.Post("/budget", map[string]string{"compte": "commun", "montant": "33", "categorie": "courses", "libelle": "Choisi commun", "jour": jour})
	if _, p := marie.Get("/budget?compte=commun"); !strings.Contains(p, "Choisi commun") {
		t.Fatal("opération pas au compte commun")
	}
	if _, p := marie.Get("/budget?compte=perso"); strings.Contains(p, "Choisi commun") {
		t.Fatal("opération du commun dans le perso")
	}
	// Depuis les opérations régulières : options ouvertes, « Chaque mois » choisi.
	if _, f = marie.Get("/budget/nouvelle?revient=1"); !strings.Contains(f, `<option value="mois" selected>`) || !strings.Contains(f, `<details class="plus-options" open>`) {
		t.Fatal("opération régulière : fréquence pas choisie")
	}
}

// Page du mois : 5 dernières opérations ; la liste complète repliée ensuite.
func TestDernieresOperations(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().Format("2006-01-02")
	marie.Get("/budget/nouvelle")
	ajouter := func(n int) {
		marie.Post("/budget", map[string]string{"compte": "commun", "montant": "5", "categorie": "courses", "libelle": fmt.Sprint("Achat ", n), "jour": jour})
	}
	for n := range maxRecentes {
		ajouter(n)
	}
	_, p := marie.Get("/budget?compte=commun")
	if strings.Count(p, `class="ligne op"`) != maxRecentes || strings.Contains(p, `id="operations"`) {
		t.Fatal("5 opérations : toutes montrées, une seule fois")
	}
	ajouter(maxRecentes)
	_, p = marie.Get("/budget?compte=commun")
	debut, reste, ok := strings.Cut(p, `id="operations"`)
	if !ok || strings.Count(debut, `class="ligne op"`) != maxRecentes || strings.Contains(debut, "Achat 0") || !strings.Contains(debut, "Achat 5") ||
		strings.Count(reste, `class="ligne op"`) != maxRecentes+1 || !strings.Contains(p, "Voir les 6 opérations du mois") {
		t.Fatalf("dernières opérations :\n%s", p)
	}
}
