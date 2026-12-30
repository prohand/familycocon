// SPDX-License-Identifier: GPL-3.0-or-later

package covoiturage

import (
	"database/sql"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

func jourTest(s string) time.Time {
	j, _ := time.ParseInLocation(formatJour, s, essai.Maintenant().Location())
	return j
}

// resumeTours : « 04a1 04r2 … » (jour, sens, famille).
func resumeTours(l []trajet) string {
	var s []string
	for _, t := range l {
		s = append(s, t.Jour[8:]+t.Sens[:1]+string(rune('0'+t.Qui)))
	}
	return strings.Join(s, " ")
}

func TestTours(t *testing.T) {
	trois := []donnees.CovoiturageFamille{{ID: 1, Nom: "Nous", Nous: 1}, {ID: 2, Nom: "Martin"}, {ID: 3, Nom: "Petit"}}
	// Janvier 2027 : le lundi 4 ouvre la première semaine. Vacances du 11 au 17.
	conges := map[string]string{}
	for j := jourTest("2027-01-11"); j.Day() < 18; j = j.AddDate(0, 0, 1) {
		conges[j.Format(formatJour)] = "Vacances"
	}
	base := donnees.Covoiturage{Jours: " 1 4 ", Aller: "08:15", Depuis: "2027-01-04", Rotation: parSemaine}
	for nom, x := range map[string]struct {
		change  func(p *plan)
		attendu string
	}{
		"semaine, les vacances ne comptent pas": {func(*plan) {}, "04a1 07a1 18a2 21a2 25a3 28a3"},
		"semaine, vacances comprises":           {func(p *plan) { p.Vacances = 1 }, "04a1 07a1 11a2 14a2 18a3 21a3 25a1 28a1"},
		"un jour chacun":                        {func(p *plan) { p.Rotation = parJour }, "04a1 07a2 18a3 21a1 25a2 28a3"},
		"retour par la suivante": {func(p *plan) { p.Jours, p.Retour, p.Alterne = " 1 ", "16:30", 1 },
			"04a1 04r2 18a2 18r3 25a3 25r1"},
		"un seul trajet change": {func(p *plan) {
			p.fois = []donnees.CovoiturageFois{{Jour: "2027-01-07", Sens: aller, Qui: sql.NullInt64{Int64: 3, Valid: true}}, {Jour: "2027-01-18", Sens: aller}}
		}, "04a1 07a3 18a0 21a2 25a3 28a3"},
		"commence en milieu de semaine": {func(p *plan) { p.Depuis = "2027-01-06" }, "07a1 18a2 21a2 25a3 28a3"},
	} {
		p := plan{Covoiturage: base, Familles: trois}
		x.change(&p)
		if s := resumeTours(p.trajets(jourTest("2027-01-01"), jourTest("2027-02-01"), conges)); s != x.attendu {
			t.Errorf("%s :\n  %s\n  attendu %s", nom, s, x.attendu)
		}
		// Le même tour, qu'on regarde tout le mois ou seulement la fin.
		if s := resumeTours(p.trajets(jourTest("2027-01-20"), jourTest("2027-02-01"), conges)); !strings.HasSuffix(x.attendu, s) {
			t.Errorf("%s, fin du mois : %s", nom, s)
		}
	}
}

func TestCovoiturage(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	ctx, auj := t.Context(), essai.Maintenant()
	demain := auj.AddDate(0, 0, 1)
	bon := func() map[string]string {
		x := map[string]string{"nom": "Judo", "aller": "14:00", "retour": "15:30", "rotation": "jour", "vacances": "1", "rappel": "1", "depuis": auj.Format(formatJour), "note": "Au portail",
			"f0_nous": "1", "f0_nom": "Nous", "f1_nom": "Martin", "f1_tel": "06 11 22 33 44"}
		for i := '1'; i <= '7'; i++ {
			x["jour"+string(i)] = "1"
		}
		return x
	}
	marie.Get("/covoiturage/nouveau")
	lea.Get("/covoiturage")
	for nom, retire := range map[string][]string{"sans nom": {"nom"}, "sans heure": {"aller", "retour"}, "sans autre famille": {"f1_nom", "f1_tel"}, "sans nous": {"f0_nous"}, "sans tour": {"rotation"}, "sans date": {"depuis"},
		"sans jour": {"jour1", "jour2", "jour3", "jour4", "jour5", "jour6", "jour7"}} {
		x := bon()
		for _, k := range retire {
			delete(x, k)
		}
		if code, _ := marie.Post("/covoiturage", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	if code, _ := lea.Post("/covoiturage", bon()); code != http.StatusForbidden {
		t.Errorf("créé par un enfant : %d", code)
	}
	if _, p := marie.Post("/covoiturage", bon()); !strings.Contains(p, "À nous") || !strings.Contains(p, "Martin") {
		t.Fatal("covoiturage non créé")
	}
	m := &Module{a: a}
	fam, _ := a.Q.FamilleParID(ctx, 1)
	c := a.NouveauContexte(donnees.Membre{FamilleID: 1, Role: "parent"}, fam, "", nil)
	// Aujourd'hui à nous, demain Martin : pas de rappel ce soir.
	soir := time.Date(auj.Year(), auj.Month(), auj.Day(), 19, 5, 0, 0, c.Lieu)
	rappels := func(quand time.Time) []rappel {
		t.Helper()
		l, _ := a.Q.CovoituragesARappeler(ctx)
		_, r, err := m.aRappeler(ctx, l, quand)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := rappels(soir); len(r) != 0 {
		t.Errorf("rappel alors que ce n'est pas à nous : %v", r)
	}
	// Un échange pour le retour de demain ; la suite ne bouge pas.
	u, dem := "/covoiturage/1/fois", demain.Format(formatJour)
	if code, _ := marie.Post(u, map[string]string{"jour": dem, "sens": "retour", "qui": "99"}); code != 400 {
		t.Errorf("famille inconnue : %d", code)
	}
	if code, _ := marie.Post(u, map[string]string{"jour": auj.AddDate(0, 0, -1).Format(formatJour), "sens": "retour", "qui": "1"}); code != 400 {
		t.Errorf("trajet passé : %d", code)
	}
	marie.Post(u, map[string]string{"jour": dem, "sens": "retour", "qui": "1"})
	l, _ := m.periode(ctx, c, minuit(auj), minuit(auj).AddDate(0, 0, 3))
	if s := aNous(l[0].Trajets[2:4]); s != "retour à 15 h 30" {
		t.Errorf("échange : %q", s)
	}
	if l[0].Trajets[4].Nom != "Nous" {
		t.Error("la suite a bougé")
	}
	if p, _ := m.demain(ctx, c, minuit(demain), minuit(demain).AddDate(0, 0, 1)); len(p) != 1 || !strings.Contains(p[0], "à nous de conduire (retour") {
		t.Errorf("résumé du soir : %v", p)
	}
	_ = a.Q.CovoiturageRappele(ctx, donnees.CovoiturageRappeleParams{ID: 1})
	if r := rappels(soir.Add(-time.Hour)); len(r) != 0 {
		t.Error("rappel trop tôt")
	}
	if r := rappels(soir); len(r) != 1 || !strings.Contains(r[0].texte, "Judo") {
		t.Errorf("rappel : %v", r)
	}
	if r := rappels(soir.Add(time.Minute)); len(r) != 0 {
		t.Error("deux rappels")
	}
	// Pas de trajet, puis comme prévu.
	marie.Post(u, map[string]string{"jour": dem, "sens": "aller", "qui": "personne"})
	if _, p := marie.Get("/covoiturage/1"); !strings.Contains(p, "Pas de trajet") {
		t.Error("trajet annulé")
	}
	marie.Post(u, map[string]string{"jour": dem, "sens": "aller", "qui": "tour"})
	if _, p := marie.Get("/covoiturage/1"); strings.Contains(p, "Pas de trajet") {
		t.Error("trajet non remis")
	}
	// Recaler : Martin commence.
	marie.Post("/covoiturage/1/recaler", map[string]string{"qui": "2"})
	// Le soir, trajets du jour passés : il commence demain.
	l, _ = m.periode(ctx, c, minuit(auj), minuit(auj).AddDate(0, 0, 2))
	if len(l) == 0 || l[0].Trajets[0].Nom != "Martin" {
		t.Error("tour non recalé")
	}
	// Modifier : la ligne vidée part, « nous » reste.
	x := bon()
	x["f0_id"], x["f1_id"], x["f1_nom"], x["f1_tel"], x["f2_nom"] = "1", "2", "", "", "Petit"
	marie.Post("/covoiturage/1", x)
	f, _ := a.Q.FamillesCovoiturages(ctx, 1)
	if len(f) != 2 || f[0].ID != 1 || f[1].Nom != "Petit" {
		t.Errorf("familles : %+v", f)
	}
	// Le lien : à lire seulement, sans numéro ni note.
	x["f2_tel"] = "06 99 88 77 66"
	marie.Post("/covoiturage/1", x)
	marie.Post("/covoiturage/1/lien", map[string]string{"ouvrir": "1"})
	p, _ := a.Q.CovoiturageParID(ctx, donnees.CovoiturageParIDParams{ID: 1, FamilleID: 1})
	autre := essai.NouveauNavigateur(t, srv)
	code, page := autre.Get("/trajets/" + p.Jeton)
	if code != http.StatusOK || !strings.Contains(page, "Petit") || strings.Contains(page, "0699") || strings.Contains(page, "06 99") || strings.Contains(page, "Au portail") {
		t.Errorf("page publique : %d", code)
	}
	if _, page := lea.Get("/covoiturage/1"); strings.Contains(page, p.Jeton) {
		t.Error("lien montré à un enfant")
	}
	_ = a.Q.LienCovoiturage(ctx, donnees.LienCovoiturageParams{Jeton: p.Jeton, JetonFin: auj.AddDate(0, 0, -1).Format(formatJour), ID: 1, FamilleID: 1})
	for _, j := range []string{p.Jeton, strings.Repeat("A", 43), "x"} {
		if code, _ := autre.Get("/trajets/" + j); code != http.StatusNotFound {
			t.Errorf("lien fini ou inventé : %d", code)
		}
	}
	if code, _ := marie.Post("/covoiturage/1/supprimer", nil); code != http.StatusOK {
		t.Errorf("suppression : %d", code)
	}
	if r := m.resume(ctx, c); !r.Vide {
		t.Error("résumé")
	}
}

// Une famille de plus ou de moins en cours d'année : celle dont c'est le tour
// le garde, au lieu de tout recompter depuis le premier jour.
func TestFamilleAjouteeOuEnlevee(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	auj := minuit(essai.Maintenant())
	lundi := repetition.Lundi(auj)
	depuis := lundi.AddDate(0, 0, -28).Format(formatJour)
	m := &Module{a: a}
	x := map[string]string{"nom": "École", "aller": "08:15", "rotation": "semaine", "vacances": "1", "depuis": depuis,
		"f0_nous": "1", "f0_nom": "Nous", "f1_nom": "Martin", "f2_nom": "Petit"}
	for i := 1; i <= 7; i++ {
		x["jour"+strconv.Itoa(i)] = "1"
	}
	// tour : la famille de chaque semaine, à partir de celle-ci.
	tour := func() string {
		t.Helper()
		l, err := m.plans(t.Context(), 1)
		if err != nil || len(l) != 1 {
			t.Fatal(err, len(l))
		}
		var noms []string
		for i, s := range l[0].trajets(lundi, lundi.AddDate(0, 0, 28), nil) {
			if i%7 == 0 || s.Nom != noms[len(noms)-1] {
				noms = append(noms, s.Nom)
			}
		}
		maps.DeleteFunc(x, func(k, _ string) bool { return k[0] == 'f' })
		for i, f := range l[0].Familles { // le formulaire suivant
			n := "f" + strconv.Itoa(i) + "_"
			x[n+"id"], x[n+"nom"] = strconv.FormatInt(f.ID, 10), f.Nom
			if f.Nous == 1 {
				x[n+"nous"] = "1"
			}
		}
		x["depuis"] = l[0].Depuis
		return strings.Join(noms, " ")
	}
	marie.Get("/covoiturage/nouveau")
	marie.Post("/covoiturage", x)
	if s := tour(); s != "Martin Petit Nous Martin" {
		t.Fatalf("au départ : %s", s)
	}
	x["f3_nom"] = "Durand"
	if _, p := marie.Post("/covoiturage/1", x); !strings.Contains(p, "Le tour repart") {
		t.Error("le parent n'est pas prévenu")
	}
	if s := tour(); s != "Martin Petit Durand Nous" && s != "Martin Petit Nous Durand" {
		t.Errorf("famille ajoutée : %s", s)
	}
	// Rien de changé dans le tour : il ne repart pas.
	x["note"] = "Au portail"
	if _, p := marie.Post("/covoiturage/1", x); strings.Contains(p, "Le tour repart") {
		t.Error("le tour repart pour une note")
	}
	// Martin, dont c'est la semaine, s'en va : c'est à la suivante.
	for i := range 4 {
		if n := "f" + strconv.Itoa(i) + "_nom"; x[n] == "Martin" {
			x[n] = ""
		}
	}
	marie.Post("/covoiturage/1", x)
	if s := tour(); !strings.HasPrefix(s, "Petit ") {
		t.Errorf("famille enlevée : %s", s)
	}
	// Commencé il y a plus de deux ans : le reste se modifie encore.
	if _, err := a.DB.Exec("UPDATE covoiturages SET depuis = ?", auj.AddDate(-3, 0, 0).Format(formatJour)); err != nil {
		t.Fatal(err)
	}
	tour()
	x["nom"] = "Collège"
	if code, p := marie.Post("/covoiturage/1", x); code != http.StatusOK || !strings.Contains(p, "Collège") {
		t.Errorf("vieux covoiturage : %d", code)
	}
	// Un autre premier jour trop vieux reste refusé.
	x["depuis"] = auj.AddDate(-4, 0, 0).Format(formatJour)
	if code, _ := marie.Post("/covoiturage/1", x); code != http.StatusBadRequest {
		t.Errorf("premier jour d'il y a 4 ans : %d", code)
	}
}
