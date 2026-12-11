// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"encoding/csv"
	"net/http"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Export CSV : contenu (BOM, « ; », virgule décimale, dates françaises,
// formules neutralisées), filtres, et droits : le budget perso n'est vu que
// par son parent ; un enfant est refusé.
func TestExportCSV(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	lea := essai.Enfant(t, srv, marie, "Léa")
	m := essai.Maintenant()
	jour, mois := m.Format("2006-01-02"), m.Format("2006-01")

	_, f := marie.Get("/budget/nouvelle?compte=commun")
	idMarie := essai.Trouver(t, f, `<option value="(\d+)" selected>Marie`)
	marie.Post("/budget", map[string]string{"compte": "commun", "montant": "12,5", "categorie": "transport", "libelle": "Essence; Total", "jour": jour, "membre": idMarie})
	marie.Post("/budget", map[string]string{"compte": "commun", "montant": "1500", "categorie": "salaire", "libelle": "=Salaire", "jour": jour})
	marie.Post("/budget", map[string]string{"compte": "commun", "montant": "30", "categorie": "courses", "libelle": "Marché", "jour": jour})
	marie.Post("/budget", map[string]string{"compte": "perso", "montant": "40", "categorie": "loisirs", "libelle": "Cinéma de Marie", "jour": jour})

	lire := func(n *essai.Navigateur, chemin string) (int, http.Header, [][]string) {
		t.Helper()
		code, corps := n.Get(chemin)
		if code != http.StatusOK {
			return code, n.EnTetes, nil
		}
		if !strings.HasPrefix(corps, "\uFEFF") {
			t.Fatalf("%s : pas de BOM", chemin)
		}
		r := csv.NewReader(strings.NewReader(strings.TrimPrefix(corps, "\uFEFF")))
		r.Comma = ';'
		r.FieldsPerRecord = -1
		lignes, err := r.ReadAll()
		if err != nil {
			t.Fatalf("%s : CSV illisible : %v", chemin, err)
		}
		return code, n.EnTetes, lignes
	}

	// Le mois, compte commun.
	code, h, l := lire(marie, "/budget/csv?compte=commun&mois="+mois)
	if code != 200 || !strings.HasPrefix(h.Get("Content-Type"), "text/csv") || !strings.HasPrefix(h.Get("Content-Disposition"), `attachment; filename="budget-commun-`+mois) ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" {
		t.Fatalf("export du mois : %d %v", code, h)
	}
	if len(l) != 4 || strings.Join(l[0], "|") != "Date|Libellé|Catégorie|Montant|Qui|Compte" {
		t.Fatalf("export du mois : %q", l)
	}
	date := m.Format("02/01/2006")
	corps := strings.Join(l[1], "|") + "\n" + strings.Join(l[2], "|") + "\n" + strings.Join(l[3], "|")
	for _, attendu := range []string{
		date + "|Essence; Total|Transport|-12,50|Marie|Commun",
		date + "|'=Salaire|Salaire|1500,00||Commun",
		date + "|Marché|Courses|-30,00||Commun",
	} {
		if !strings.Contains(corps, attendu) {
			t.Fatalf("export du mois : %q absent de\n%s", attendu, corps)
		}
	}
	if strings.Contains(corps, "Cinéma") {
		t.Fatal("export du commun : une opération perso")
	}
	// Filtre par catégorie, comme la page.
	if _, _, l = lire(marie, "/budget/csv?compte=commun&mois="+mois+"&cat=transport"); len(l) != 2 || l[1][1] != "Essence; Total" {
		t.Fatalf("export filtré : %q", l)
	}
	// Le bouton est sur la page du mois et sur Chercher (mêmes filtres).
	if _, p := marie.Get("/budget?compte=commun&mois=" + mois + "&cat=transport"); !strings.Contains(p, `href="/budget/csv?compte=commun&amp;mois=`+mois+`&amp;cat=transport" download`) {
		t.Fatal("page du mois : bouton CSV")
	}
	if _, p := marie.Get("/budget/chercher?compte=commun&q=essence&periode=tout"); !strings.Contains(p, `href="/budget/chercher/csv?compte=commun&amp;periode=tout&amp;q=essence" download`) {
		t.Fatal("page Chercher : bouton CSV")
	}

	// La recherche : texte sans accent ni majuscule, période.
	if _, h, l = lire(marie, "/budget/chercher/csv?compte=commun&q=MARCHE&periode=tout"); len(l) != 2 || l[1][1] != "Marché" ||
		!strings.Contains(h.Get("Content-Disposition"), "budget-commun-recherche-") {
		t.Fatalf("export de la recherche : %q", l)
	}

	// Budget perso : Marie le voit…
	if _, _, l = lire(marie, "/budget/csv?compte=perso&mois="+mois); len(l) != 2 || l[1][1] != "Cinéma de Marie" || l[1][5] != "Perso" {
		t.Fatalf("export perso de Marie : %q", l)
	}
	// … Paul jamais (ni le mois, ni la recherche) ; il a le commun.
	for _, chemin := range []string{"/budget/csv?compte=perso&mois=" + mois, "/budget/chercher/csv?compte=perso&q=cinema&periode=tout",
		"/budget/chercher/csv?compte=perso&periode=tout&cat=loisirs"} {
		if _, _, l = lire(paul, chemin); len(l) != 1 {
			t.Fatalf("%s : Paul voit le budget perso de Marie : %q", chemin, l)
		}
	}
	if _, _, l = lire(paul, "/budget/csv?compte=commun&mois="+mois); len(l) != 4 {
		t.Fatalf("export du commun par Paul : %q", l)
	}
	// Un enfant : refusé.
	for _, chemin := range []string{"/budget/csv?compte=commun&mois=" + mois, "/budget/chercher/csv?compte=commun&q=essence"} {
		if code, corps := lea.Get(chemin); code == http.StatusOK || strings.Contains(corps, "Essence") {
			t.Fatalf("%s : export ouvert à un enfant (%d)", chemin, code)
		}
	}
}
