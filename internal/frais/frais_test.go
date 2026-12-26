// SPDX-License-Identifier: GPL-3.0-or-later

package frais

import (
	"database/sql"
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

func brancher(a *appli.App) {
	budget.Brancher(a)
	Brancher(a)
}

func TestFraisSante(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	marie.Get("/frais/nouveau")
	for nom, x := range map[string]map[string]string{
		"sans titre": {"montant": "60", "jour": cle(0)}, "sans montant": {"titre": "A", "jour": cle(0)},
		"montant nul": {"titre": "A", "montant": "0", "jour": cle(0)}, "futur": {"titre": "A", "montant": "60", "jour": cle(1)},
	} {
		if code, _ := marie.Post("/frais", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	if code, p := lea.Get("/frais"); code == 200 && strings.Contains(p, "En attente") {
		t.Error("Léa voit les frais")
	}
	_, p := marie.Post("/frais", map[string]string{"titre": "Orthodontiste", "montant": "60", "jour": cle(-40), "membre": "2", "secu": "1", "mutuelle": "1", "budget": "1"})
	if !strings.Contains(p, "Toujours rien de la Sécu ni de la mutuelle") || !strings.Contains(p, "Léa") {
		t.Fatal("liste : relance attendue")
	}
	operations := func() (l []donnees.Operation) {
		l, err := a.Q.ExporterOperations(t.Context(), donnees.ExporterOperationsParams{FamilleID: 1, Du: "2000-01-01", Au: "2100-01-01", Categorie: "", Motif: "", Limite: 100})
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	if l := operations(); len(l) != 1 || l[0].Montant != 6000 || l[0].Categorie != "sante" {
		t.Fatalf("budget : %+v", l)
	}
	if _, p := marie.Get("/"); !strings.Contains(p, "1 frais à relancer") {
		t.Error("tuile")
	}
	// Relancé : un mois de plus, et un rappel ce jour-là.
	if _, p := marie.Post("/frais/1/relance", nil); strings.Contains(p, "Toujours rien") {
		t.Error("relance")
	}
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	debut := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, auj.Location())
	rappels := func() int {
		l, err := (&Module{a: a}).echeances(t.Context(), f, debut, debut.AddDate(0, 0, 40))
		if err != nil {
			t.Fatal(err)
		}
		return len(l)
	}
	if rappels() != 1 {
		t.Error("rappel dans un mois")
	}
	// La Sécu rend 16,50 € (au budget) ; la mutuelle est encore attendue.
	retour := map[string]string{"source": "secu", "montant": "16,50", "jour": cle(0), "budget": "1"}
	_, p = marie.Post("/frais/1/retours", retour)
	if !strings.Contains(p, "Rien encore de la mutuelle") || strings.Contains(p, "Rien encore de la Sécu") {
		t.Error("mutuelle attendue")
	}
	if code, _ := marie.Post("/frais/1/retours", retour); code != http.StatusConflict {
		t.Errorf("double envoi : %d", code)
	}
	if code, _ := marie.Post("/frais/1/retours", map[string]string{"source": "mutuelle", "montant": "50", "jour": cle(0)}); code != http.StatusConflict {
		t.Errorf("plus que payé : %d", code)
	}
	if l := operations(); len(l) != 2 {
		t.Errorf("remboursement au budget : %d", len(l))
	}
	if _, p = marie.Post("/frais/1/retours", map[string]string{"source": "mutuelle", "montant": "43,50", "jour": cle(0)}); !strings.Contains(p, "✅ Terminé") {
		t.Error("remboursé en entier")
	}
	if rappels() != 0 {
		t.Error("terminé : plus de rappel")
	}
	// Montant corrigé : le budget suit.
	marie.Post("/frais/1", map[string]string{"titre": "Orthodontiste", "montant": "70", "jour": cle(-40), "secu": "1", "mutuelle": "1"})
	if l := operations(); len(l) != 2 || l[0].Montant+l[1].Montant != 7000+1650 {
		t.Errorf("budget corrigé : %+v", l)
	}
	if _, p := marie.Get("/partages?frais=1"); !strings.Contains(p, "Partager des frais") {
		t.Error("partager le reste")
	}
	if _, p := marie.Get("/chercher?q=orthodontiste"); !strings.Contains(p, "/frais/1") {
		t.Error("recherche")
	}
	// Supprimé : ses opérations partent avec lui.
	marie.Post("/frais/1/supprimer", nil)
	if l := operations(); len(l) != 0 {
		t.Errorf("budget après suppression : %+v", l)
	}
}

func TestCloreFrais(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/frais/nouveau")
	marie.Post("/frais", map[string]string{"titre": "Lunettes", "montant": "200", "jour": essai.Maintenant().Format(formatJour), "mutuelle": "1"})
	if _, p := marie.Post("/frais/1/clore", nil); !strings.Contains(p, "✅ Terminé") || !strings.Contains(p, "Resté à votre charge") {
		t.Error("clore")
	}
	if _, p := marie.Post("/frais/1/clore", map[string]string{"annuler": "1"}); !strings.Contains(p, "⏳ En attente") {
		t.Error("rouvrir")
	}
	// Refus noté (0 €) : la mutuelle a répondu.
	if _, p := marie.Post("/frais/1/retours", map[string]string{"source": "mutuelle", "montant": "0", "jour": essai.Maintenant().Format(formatJour)}); !strings.Contains(p, "✅ Terminé") {
		t.Error("rien à rembourser")
	}
	if _, p := marie.Post("/frais/1/retours/1/supprimer", nil); !strings.Contains(p, "⏳ En attente") {
		t.Error("remboursement retiré")
	}
}

func TestEffet(t *testing.T) {
	for _, x := range []struct {
		montant, nous, reglement, part, attendu int64
	}{
		{8000, 1, 0, 50, 4000}, {8000, 0, 0, 50, -4000}, {1001, 1, 0, 50, 501}, {1001, 0, 0, 50, -500},
		{10000, 1, 0, 30, 3000}, {10000, 0, 0, 30, -7000}, {4000, 0, 1, 50, -4000}, {4000, 1, 1, 50, 4000}, {500, 1, 0, 0, 0}, {500, 1, 0, 100, 500},
	} {
		if s := effet(donnees.PartageLigne{Montant: x.montant, ParNous: x.nous, Reglement: x.reglement, Part: x.part}); s != x.attendu {
			t.Errorf("%+v : %d", x, s)
		}
	}
}

func TestPartages(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	auj := essai.Maintenant()
	marie.Get("/partages")
	if code, _ := marie.Post("/partages", map[string]string{"nom": "Paul", "part": "150"}); code != 400 {
		t.Errorf("part folle : %d", code)
	}
	if _, p := marie.Post("/partages", map[string]string{"nom": "Paul", "part": "50"}); !strings.Contains(p, "Vous êtes quittes") {
		t.Fatal("nouveau partage")
	}
	jour := auj.Format(formatJour)
	ligne := map[string]string{"libelle": "Cantine", "montant": "80", "jour": jour, "paye": "nous", "part": "50", "membre": "2"}
	marie.Post("/partages/1/lignes", ligne)
	_, p := marie.Post("/partages/1/lignes", ligne) // double envoi
	if !strings.Contains(p, "Paul vous doit") || !strings.Contains(p, "40,00") || strings.Count(p, "lignes/") != 1+strings.Count(p, "/lignes/1/")-1 {
		t.Error("cantine : Paul doit 40 €")
	}
	_, p = marie.Post("/partages/1/lignes", map[string]string{"libelle": "Manteau", "montant": "100", "jour": jour, "paye": "autre", "part": "50"})
	if !strings.Contains(p, "Vous devez à Paul") || !strings.Contains(p, `value="10,00"`) {
		t.Error("on doit 10 €")
	}
	// Relevé pour l'autre parent : page et fichier.
	if _, p := marie.Get("/partages/1/releve"); !strings.Contains(p, "doit à Paul") || !strings.Contains(p, "Cantine (Léa)") {
		t.Error("relevé")
	}
	if code, p := marie.Get("/partages/1/csv?annee=" + auj.Format("2006")); code != 200 || !strings.Contains(p, `Cantine;Léa;80,00;`) || !strings.Contains(p, ";10,00") {
		t.Errorf("fichier : %d %s", code, p)
	}
	// Une vieille année : le solde d'avant est repris.
	vieux := auj.AddDate(-1, 0, 0).Format("2006")
	if err := a.Q.CreerLignePartage(t.Context(), donnees.CreerLignePartageParams{PartageID: 1, Jour: vieux + "-01-05", Libelle: "Vélo", Montant: 20000, ParNous: 1, Part: 50, CreePar: sql.NullInt64{}, CreeLe: 1}); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/partages/1/releve?annee=" + auj.Format("2006")); !strings.Contains(p, "Solde des années d") || strings.Contains(p, "Vélo") || !strings.Contains(p, "Paul doit à") {
		t.Error("solde d'avant")
	}
	// Réglé : quittes.
	if _, p := marie.Post("/partages/1/lignes", map[string]string{"reglement": "1", "montant": "90", "jour": jour, "paye": "autre"}); !strings.Contains(p, "Vous êtes quittes") {
		t.Error("règlement")
	}
	if _, p := marie.Post("/partages/1/lignes/1/supprimer", nil); strings.Contains(p, "Cantine <") {
		t.Error("ligne supprimée")
	}
	if _, p := marie.Post("/partages/1/supprimer", nil); !strings.Contains(p, "Partager des frais") {
		t.Error("partage supprimé")
	}
}

// Double envoi : un seul frais. La même séance pour deux enfants : deux
// frais, chacun avec sa dépense au budget.
func TestFraisDoubleEnvoi(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	essai.Enfant(t, srv, marie, "Tom")
	marie.Get("/frais/nouveau")
	for _, membre := range []string{"2", "2", "3"} {
		marie.Post("/frais", map[string]string{"titre": "Dentiste", "montant": "30", "jour": essai.Maintenant().Format(formatJour), "secu": "1", "budget": "1", "membre": membre})
	}
	var n, lies, ops int
	if err := a.DB.QueryRow("SELECT count(*), count(DISTINCT operation_id), (SELECT count(*) FROM operations) FROM frais").Scan(&n, &lies, &ops); err != nil {
		t.Fatal(err)
	}
	if n != 2 || lies != 2 || ops != 2 {
		t.Errorf("%d frais, %d liés, %d opérations ; attendu 2, 2, 2", n, lies, ops)
	}
}

// Le montant payé ne descend pas sous ce qui est déjà revenu.
func TestFraisPasSousLeRembourse(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/frais/nouveau")
	auj := essai.Maintenant().Format(formatJour)
	x := map[string]string{"titre": "Orthodontiste", "montant": "600", "jour": auj, "mutuelle": "1"}
	marie.Post("/frais", x)
	marie.Post("/frais/1/retours", map[string]string{"source": "mutuelle", "montant": "400", "jour": auj})
	x["montant"] = "60"
	if code, p := marie.Post("/frais/1", x); code != http.StatusConflict || !strings.Contains(p, "déjà revenus") {
		t.Errorf("60 € pour 400 € revenus : %d", code)
	}
	x["montant"] = "400"
	if code, _ := marie.Post("/frais/1", x); code != 200 {
		t.Errorf("400 € pour 400 € revenus : %d", code)
	}
	var m int
	if err := a.DB.QueryRow("SELECT montant FROM frais").Scan(&m); err != nil || m != 40000 {
		t.Errorf("montant %d (%v)", m, err)
	}
}
