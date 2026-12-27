// SPDX-License-Identifier: GPL-3.0-or-later

package medicaments

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

func TestPrevues(t *testing.T) {
	x := donnees.Medicament{Heures: "08:00,20:00", TousLes: 2, Du: "2026-12-20", Au: "2026-12-24"}
	for j, n := range map[string]int{"2026-12-19": 0, "2026-12-20": 2, "2026-12-21": 0, "2026-12-24": 2, "2026-12-26": 0} {
		if l := prevues(x, j); len(l) != n {
			t.Errorf("%s : %v", j, l)
		}
	}
}

func TestFinStock(t *testing.T) {
	auj := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	for nom, x := range map[string]struct {
		m      donnees.Medicament
		prises int
		fin    string // vide : pas de fin connue
	}{
		"deux par jour":     {donnees.Medicament{Heures: "08:00,20:00", TousLes: 1, Du: "2026-12-01", Stock: 5}, 0, "2026-12-21"},
		"une déjà prise":    {donnees.Medicament{Heures: "08:00,20:00", TousLes: 1, Du: "2026-12-01", Stock: 5}, 1, "2026-12-22"},
		"vide":              {donnees.Medicament{Heures: "08:00", TousLes: 1, Du: "2026-12-01", Stock: 0}, 0, "2026-12-19"},
		"assez pour finir":  {donnees.Medicament{Heures: "08:00", TousLes: 1, Du: "2026-12-01", Au: "2026-12-22", Stock: 3}, 0, ""},
		"stock pas suivi":   {donnees.Medicament{Heures: "08:00", TousLes: 1, Du: "2026-12-01", Stock: -1}, 0, ""},
		"si besoin":         {donnees.Medicament{Du: "2026-12-01", TousLes: 1, Stock: 2}, 0, ""},
		"un jour sur trois": {donnees.Medicament{Heures: "08:00", TousLes: 3, Du: "2026-12-20", Stock: 2}, 0, "2026-12-25"},
	} {
		j, ok := finStock(x.m, auj, x.prises)
		if ok != (x.fin != "") || (ok && j.Format(formatJour) != x.fin) {
			t.Errorf("%s : %v %v", nom, j, ok)
		}
	}
}

func TestARappeler(t *testing.T) {
	x := donnees.Medicament{Heures: "08:00,20:00", TousLes: 1, Du: "2026-12-01"}
	le := func(h, min int) time.Time { return time.Date(2026, 12, 20, h, min, 0, 0, time.UTC) }
	for _, c := range []struct {
		quand   time.Time
		rappele string
		heure   string
	}{
		{le(7, 59), "", ""}, {le(8, 0), "", "08:00"}, {le(8, 15), "", "08:00"}, {le(8, 16), "", ""},
		{le(8, 5), "2026-12-20 08:00", ""}, {le(20, 1), "2026-12-20 08:00", "20:00"}, {le(8, 0), "2026-12-19 20:00", "08:00"},
	} {
		x.Rappele = c.rappele
		if _, h, ok := aRappeler(x, c.quand); h != c.heure || ok != (c.heure != "") {
			t.Errorf("%v (%s) : %q", c.quand, c.rappele, h)
		}
	}
	// Créé après l'heure : pas de rappel pour ce matin.
	x.Rappele, x.CreeLe = "", le(8, 3).Unix()
	if _, h, ok := aRappeler(x, le(8, 5)); ok {
		t.Errorf("créé après : %q", h)
	}
}

func TestMedicaments(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa") // n° 2
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	marie.Get("/medicaments/nouveau")
	champs := func(nom, stock string, heures ...string) url.Values {
		return url.Values{"membre": {"2"}, "nom": {nom}, "dose": {"1 dose"}, "heure": heures, "tous_les": {"1"}, "du": {cle(0)}, "stock": {stock}}
	}
	for nom, x := range map[string]url.Values{
		"sans nom": champs("", ""), "heure": champs("A", "", "25:00"), "stock": champs("A", "-4"),
		"membre": {"membre": {"99"}, "nom": {"A"}, "du": {cle(0)}}, "fin": {"membre": {"2"}, "nom": {"A"}, "du": {cle(0)}, "au": {cle(-1)}},
	} {
		if code, _ := marie.PostValeurs("/medicaments", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	code, p := marie.PostValeurs("/medicaments", champs("Sirop", "3", "20:00", "", "08:00", "08:00"))
	if code != 200 || !strings.Contains(p, "08:00, 20:00") || !strings.Contains(p, "Reste 3 prises") {
		t.Fatalf("créer : %d", code)
	}
	marie.PostValeurs("/medicaments", champs("Granulés", "", ""))

	// Un enfant ne voit rien : ni page, ni tuile, ni recherche.
	for _, u := range []string{"/medicaments", "/medicaments/1", "/medicaments/nouveau"} {
		if code, p := lea.Get(u); code == 200 || strings.Contains(p, "Sirop") {
			t.Errorf("Léa voit %s : %d", u, code)
		}
	}
	if code, _ := lea.Post("/medicaments/1/prise", map[string]string{"heure": "08:00", "fait": "1"}); code == 200 {
		t.Error("Léa coche une prise")
	}
	for _, u := range []string{"/", "/chercher?q=sirop"} {
		if _, p := lea.Get(u); strings.Contains(p, "Sirop") || strings.Contains(p, "/medicaments") {
			t.Errorf("Léa voit les médicaments sur %s", u)
		}
	}
	if _, p := marie.Get("/"); !strings.Contains(p, `data-bloc="medicaments"`) || !strings.Contains(p, "Sirop") {
		t.Error("bloc de l'accueil")
	}

	// Prises : le stock suit, jamais deux fois.
	stock := func() int64 {
		x, err := a.Q.MedicamentParID(t.Context(), donnees.MedicamentParIDParams{ID: 1, FamilleID: 1})
		if err != nil {
			t.Fatal(err)
		}
		return x.Stock
	}
	prise := func(id, heure, fait string) (int, string) {
		return marie.Post("/medicaments/"+id+"/prise", map[string]string{"heure": heure, "fait": fait, "jour": cle(0)})
	}
	prise("1", "08:00", "1")
	if _, p := prise("1", "08:00", "1"); stock() != 2 || !strings.Contains(p, "coché par Marie") {
		t.Errorf("coché deux fois : reste %d", stock())
	}
	prise("1", "08:00", "0")
	if prise("1", "08:00", "0"); stock() != 3 {
		t.Errorf("décoché deux fois : reste %d", stock())
	}
	if code, _ := prise("1", "12:00", "1"); code != 400 {
		t.Errorf("heure pas prévue : %d", code)
	}
	if code, _ := marie.Post("/medicaments/1/prise", map[string]string{"heure": "08:00", "fait": "1", "jour": cle(-1)}); code != 400 {
		t.Errorf("page d'hier : %d", code)
	}
	if _, p := prise("2", "", "1"); !strings.Contains(p, "Dernière prise : aujourd") {
		t.Error("si besoin : dernière prise")
	}

	// À racheter, pour les parents.
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	debut := time.Date(auj.Year(), auj.Month(), auj.Day()-10, 0, 0, 0, 0, auj.Location())
	l, err := (&Module{a: a}).echeances(t.Context(), f, debut, debut.AddDate(0, 0, 30))
	if err != nil || len(l) != 1 || !l[0].Parents || l[0].Titre != "Racheter : Sirop" {
		t.Errorf("échéances : %v %v", l, err)
	}

	// Stock déjà bas (reste 3 et 0 jours) : dans « À venir » aujourd'hui, mais
	// pas répété par le rappel de chaque matin.
	marie.PostValeurs("/medicaments", champs("Gélules", "0", "08:00"))
	minuit := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, auj.Location())
	l, _ = (&Module{a: a}).echeances(t.Context(), f, minuit, minuit.AddDate(0, 0, 31))
	if len(l) != 2 || !l[0].Jour.Equal(minuit) || !l[1].Jour.Equal(minuit) {
		t.Errorf("stock bas dans « À venir » : %v", l)
	}
	if l, _ = (&Module{a: a}).echeances(t.Context(), f, minuit, minuit.AddDate(0, 0, 1)); len(l) != 0 {
		t.Errorf("rappel du matin : %v", l)
	}

	// Départ de Léa : ses médicaments partent avec elle.
	marie.Get("/famille")
	if code, _ := marie.Post("/famille/membres/2/retirer", map[string]string{"mdp": "un grand nid douillet"}); code != http.StatusOK {
		t.Fatalf("départ : %d", code)
	}
	if n, _ := a.Q.CompterMedicaments(t.Context(), 1); n != 0 {
		t.Errorf("après le départ : %d", n)
	}
}

// Le rappel est marqué en base, une fois ; pas si la prise est cochée.
func TestRappels(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/medicaments/nouveau")
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	lieu, _ := time.LoadLocation(f.Fuseau)
	demain := time.Now().In(lieu).AddDate(0, 0, 1)
	du := demain.Format(formatJour)
	for _, nom := range []string{"Matin", "Coché"} {
		marie.PostValeurs("/medicaments", url.Values{"membre": {"1"}, "nom": {nom}, "heure": {"08:00"}, "du": {du}})
	}
	if _, err := a.Q.NoterPrise(t.Context(), donnees.NoterPriseParams{MedicamentID: 2, Jour: du, Heure: "08:00"}); err != nil {
		t.Fatal(err)
	}
	m := &Module{a: a}
	rappeles := func() []string {
		l, err := a.Q.MedicamentsFamille(t.Context(), 1)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, x := range l {
			if x.Rappele != "" {
				out = append(out, x.Nom+" "+x.Rappele)
			}
		}
		return out
	}
	m.envoyerRappels(t.Context(), time.Date(demain.Year(), demain.Month(), demain.Day(), 7, 59, 0, 0, lieu).UTC())
	if l := rappeles(); len(l) != 0 {
		t.Fatalf("trop tôt : %v", l)
	}
	m.envoyerRappels(t.Context(), time.Date(demain.Year(), demain.Month(), demain.Day(), 8, 1, 0, 0, lieu).UTC())
	if l := rappeles(); !slices.Equal(l, []string{"Matin " + du + " 08:00"}) {
		t.Fatalf("à l'heure : %v", l)
	}
}

// Revue du 22/12 : le stock ne revient pas en arrière.
func TestStockGarde(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	auj := repetition.CleJour(essai.Maintenant())
	marie.Get("/medicaments/nouveau")
	champs := func(stock, avant string) url.Values {
		return url.Values{"membre": {"1"}, "nom": {"Sirop"}, "heure": {"08:00"}, "tous_les": {"1"}, "du": {auj}, "stock": {stock}, "stock_avant": {avant}}
	}
	stock := func() (n int) {
		if err := a.DB.QueryRow("SELECT stock FROM medicaments WHERE id = 1").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	prise := func(fait string) {
		t.Helper()
		if code, _ := marie.Post("/medicaments/1/prise", map[string]string{"heure": "08:00", "fait": fait}); code != 200 {
			t.Fatal(code)
		}
	}
	marie.PostValeurs("/medicaments", champs("10", ""))
	prise("1")
	// Formulaire ouvert avant la prise, stock pas touché : reste 9.
	marie.PostValeurs("/medicaments/1", champs("10", "10"))
	if n := stock(); n != 9 {
		t.Errorf("reste %d", n)
	}
	marie.PostValeurs("/medicaments/1", champs("0", "9"))
	if n := stock(); n != 0 {
		t.Errorf("changé à la main : %d", n)
	}
	// Boîte vide : cocher puis décocher ne crée pas une prise.
	prise("0")
	marie.PostValeurs("/medicaments/1", champs("0", "1"))
	prise("1")
	prise("0")
	if n := stock(); n != 0 {
		t.Errorf("boîte vide : %d", n)
	}
	// La liste pour le médecin.
	if code, p := marie.Get("/medicaments/imprimer"); code != 200 || !strings.Contains(p, "Sirop") || !strings.Contains(p, "Marie") {
		t.Errorf("imprimer : %d", code)
	}
	lea := essai.Enfant(t, srv, marie, "Léa")
	if code, p := lea.Get("/medicaments/imprimer"); code == 200 || strings.Contains(p, "Sirop") {
		t.Errorf("Léa imprime : %d", code)
	}
}
