// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
)

// jourDe : la partie de la vue semaine d'un jour (de son titre au suivant).
func jourDe(t *testing.T, page, titre string) string {
	t.Helper()
	i := strings.Index(page, "<h3>"+titre)
	if i < 0 {
		t.Fatalf("jour %q absent de la page", titre)
	}
	reste := page[i+4:]
	if j := strings.Index(reste, "<h3>"); j >= 0 {
		reste = reste[:j]
	}
	return reste
}

// « Modifier cette fois seulement » : la fois quitte sa date d'origine et
// apparaît à sa nouvelle date (agenda, fiche, « À venir », accueil, lien du
// téléphone) ; les autres fois ne changent pas ; « Comme les autres fois »
// la remet ; annuler une fois modifiée l'annule.
func TestModifierUneFois(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	// Chaque semaine, à partir de demain, 17:00-18:00, au gymnase, à rappeler.
	maintenant := essai.Maintenant()
	d0 := minuit(maintenant).AddDate(0, 0, 1)
	cle := func(j int) string { return d0.AddDate(0, 0, j).Format("2006-01-02") }
	// Le contenu du jour d0+j dans la vue semaine.
	jour := func(j int) string {
		t.Helper()
		_, page := marie.Get("/agenda?date=" + cle(j))
		return jourDe(t, page, appli.TitreJour(d0.AddDate(0, 0, j)))
	}
	marie.Get("/agenda/nouveau")
	marie.Post("/agenda", map[string]string{"titre": "Judo", "date": cle(0), "heure_debut": "17:00", "heure_fin": "18:00",
		"lieu": "Gymnase", "repetition": "semaine", "rappel": "1"})
	_, page := marie.Get("/agenda?date=" + cle(7))
	id := essai.Trouver(t, page, `href="/agenda/(\d+)\?jour=`+cle(7)+`"`)

	// La fiche ouverte depuis la 2e fois propose de la modifier seule.
	_, fiche := marie.Get("/agenda/" + id + "?jour=" + cle(7))
	if !strings.Contains(fiche, "Modifier cette fois seulement") || !strings.Contains(fiche, `action="/agenda/`+id+`/fois"`) {
		t.Fatalf("formulaire « cette fois » absent :\n%s", fiche)
	}
	// Refus : date qui n'est pas une fois, enfant qui ne l'a pas créé.
	if code, _ := marie.Post("/agenda/"+id+"/fois", map[string]string{"jour": cle(8), "titre": "Judo", "date": cle(8)}); code != http.StatusBadRequest {
		t.Fatalf("jour sans événement accepté : %d", code)
	}
	lea.Get("/agenda")
	if code, _ := lea.Post("/agenda/"+id+"/fois", map[string]string{"jour": cle(7), "titre": "Judo", "date": cle(8)}); code != http.StatusForbidden {
		t.Fatalf("modifié par un enfant : %d", code)
	}
	if code, _ := marie.Post("/agenda/"+id+"/fois", map[string]string{"jour": cle(7), "titre": "Judo", "date": cle(7),
		"heure_debut": "18:00", "heure_fin": "xx"}); code != http.StatusBadRequest {
		t.Fatalf("heure de fin invalide acceptée : %d", code)
	}

	// La 2e fois passe au lendemain, 18:00-19:30, à la piscine, autre titre.
	marie.Get("/agenda/" + id + "?jour=" + cle(7))
	if code, _ := marie.Post("/agenda/"+id+"/fois", map[string]string{"jour": cle(7), "titre": "Judo rattrapage", "date": cle(8),
		"heure_debut": "18:00", "heure_fin": "19:30", "lieu": "Piscine"}); code != 200 {
		t.Fatalf("modification : %d", code)
	}
	origine, nouveau := jour(7), jour(8)
	if strings.Contains(origine, "Judo") {
		t.Fatalf("la fois est encore à sa date d'origine :\n%s", origine)
	}
	if !strings.Contains(nouveau, "Judo rattrapage") || !strings.Contains(nouveau, "Piscine") || !strings.Contains(nouveau, "18:00") ||
		!strings.Contains(nouveau, "modifié cette fois") || !strings.Contains(nouveau, `href="/agenda/`+id+`?jour=`+cle(7)+`"`) {
		t.Fatalf("la fois modifiée n'est pas à sa nouvelle date :\n%s", nouveau)
	}
	// Les autres fois ne changent pas.
	if j := jour(14); !strings.Contains(j, "Judo") || !strings.Contains(j, "Gymnase") || strings.Contains(j, "rattrapage") {
		t.Fatalf("une autre fois a changé :\n%s", j)
	}
	// La fiche dit que cette fois est modifiée, et la liste des fois aussi.
	_, fiche = marie.Get("/agenda/" + id + "?jour=" + cle(7))
	if !strings.Contains(fiche, "est modifiée") || !strings.Contains(fiche, `value="Judo rattrapage"`) || !strings.Contains(fiche, "Comme les autres fois") {
		t.Fatalf("fiche de la fois modifiée :\n%s", fiche)
	}
	if _, fiche = marie.Get("/agenda/" + id); !strings.Contains(fiche, "Fois annulées ou modifiées") || !strings.Contains(fiche, "18 h 00") {
		t.Fatalf("liste des fois modifiées :\n%s", fiche)
	}
	// « À venir » (rappel du matin) : à la nouvelle date, avec le nouveau titre.
	if _, accueil := marie.Get("/"); !strings.Contains(accueil, "Judo rattrapage à 18 h 00") {
		t.Fatalf("« À venir » sans la fois modifiée :\n%s", accueil)
	}

	// Lien du téléphone : même UID (date d'origine), nouvelle heure.
	_, p := marie.Post("/agenda/calendrier", nil)
	lien := essai.Trouver(t, p, `value="(http[^"]+\.ics)"`)
	_, ics := essai.NouveauNavigateur(t, srv).Get(lien[strings.Index(lien, "/ical/"):])
	uid := "UID:" + id + "-" + strings.ReplaceAll(cle(7), "-", "") + "@familycocon"
	i := strings.Index(ics, uid)
	if i < 0 {
		t.Fatalf("fois modifiée absente du flux :\n%s", ics)
	}
	vevent := ics[i:]
	vevent = vevent[:strings.Index(vevent, "END:VEVENT")]
	nouvelle := time.Date(d0.Year(), d0.Month(), d0.Day()+8, 18, 0, 0, 0, d0.Location())
	if !strings.Contains(vevent, "DTSTART:"+nouvelle.UTC().Format("20060102T150405Z")) || !strings.Contains(vevent, "SUMMARY:Judo rattrapage") ||
		!strings.Contains(vevent, "LOCATION:Piscine") {
		t.Fatalf("fois modifiée dans le flux :\n%s", vevent)
	}
	if strings.Count(ics, uid) != 1 {
		t.Fatal("fois en double dans le flux")
	}

	// Déplacée à aujourd'hui : dans « Aujourd'hui » de l'accueil.
	marie.Get("/agenda/" + id + "?jour=" + cle(14))
	marie.Post("/agenda/"+id+"/fois", map[string]string{"jour": cle(14), "titre": "Judo exceptionnel", "date": maintenant.Format("2006-01-02")})
	if _, accueil := marie.Get("/"); !strings.Contains(accueil, "Judo exceptionnel") {
		t.Fatalf("fois déplacée à aujourd'hui absente de l'accueil :\n%s", accueil)
	}

	// « Comme les autres fois » : la 2e fois revient à sa date.
	marie.Post("/agenda/"+id+"/retablir", map[string]string{"jour": cle(7)})
	if j := jour(7); !strings.Contains(j, "Gymnase") || strings.Contains(jour(8), "rattrapage") {
		t.Fatal("fois non rétablie")
	}
	// Mêmes valeurs que les autres fois : rien n'est gardé.
	marie.Post("/agenda/"+id+"/fois", map[string]string{"jour": cle(7), "titre": "Judo", "date": cle(7),
		"heure_debut": "17:00", "heure_fin": "18:00", "lieu": "Gymnase"})
	if _, fiche = marie.Get("/agenda/" + id + "?jour=" + cle(7)); strings.Contains(fiche, "est modifiée") {
		t.Fatal("fois identique gardée comme modifiée")
	}
	// Annuler une fois modifiée : elle n'a plus lieu nulle part.
	marie.Post("/agenda/"+id+"/fois", map[string]string{"jour": cle(7), "titre": "Judo", "date": cle(8), "heure_debut": "18:00"})
	marie.Post("/agenda/"+id+"/sauter", map[string]string{"jour": cle(7)})
	if strings.Contains(jour(7), "Judo") || strings.Contains(jour(8), "Judo") {
		t.Fatal("fois modifiée puis annulée encore affichée")
	}
}

// « Modifier cette fois seulement » d'un événement qui passe minuit ou dure
// plusieurs jours : la fin garde l'écart de jours des autres fois, et une
// fin avant le début (sur un seul jour) est le lendemain.
func TestModifierUneFoisSurPlusieursJours(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	d0 := minuit(essai.Maintenant()).AddDate(0, 0, 1)
	cle := func(j int) string { return d0.AddDate(0, 0, j).Format("2006-01-02") }
	heure := func(j, h, mn int) string {
		return time.Date(d0.Year(), d0.Month(), d0.Day()+j, h, mn, 0, 0, d0.Location()).UTC().Format("20060102T150405Z")
	}
	marie.Get("/agenda/nouveau")
	// « Week-end » : chaque semaine, de 18:00 à 18:00 deux jours après.
	marie.Post("/agenda", map[string]string{"titre": "Week-end", "date": cle(0), "date_fin": cle(2),
		"heure_debut": "18:00", "heure_fin": "18:00", "repetition": "semaine"})
	// « Soirée » : chaque semaine, de 20:00 à 23:00.
	marie.Post("/agenda", map[string]string{"titre": "Soirée", "date": cle(1), "heure_debut": "20:00", "heure_fin": "23:00",
		"repetition": "semaine"})
	_, page := marie.Get("/agenda?date=" + cle(7))
	we := essai.Trouver(t, page, `href="/agenda/(\d+)\?jour=`+cle(7)+`"`)
	_, page = marie.Get("/agenda?date=" + cle(8))
	soiree := essai.Trouver(t, page, `href="/agenda/(\d+)\?jour=`+cle(8)+`"`)

	// Le week-end de la 2e semaine commence à 19:00 : fin toujours le dimanche.
	marie.Get("/agenda/" + we + "?jour=" + cle(7))
	if code, _ := marie.Post("/agenda/"+we+"/fois", map[string]string{"jour": cle(7), "titre": "Week-end", "date": cle(7),
		"heure_debut": "19:00", "heure_fin": "18:00"}); code != 200 {
		t.Fatalf("week-end modifié : %d", code)
	}
	// La soirée de la 2e semaine va de 22:00 à 01:00 (le lendemain).
	marie.Get("/agenda/" + soiree + "?jour=" + cle(8))
	if code, _ := marie.Post("/agenda/"+soiree+"/fois", map[string]string{"jour": cle(8), "titre": "Soirée", "date": cle(8),
		"heure_debut": "22:00", "heure_fin": "01:00"}); code != 200 {
		t.Fatalf("soirée jusqu'à 01:00 refusée : %d", code)
	}

	_, p := marie.Post("/agenda/calendrier", nil)
	lien := essai.Trouver(t, p, `value="(http[^"]+\.ics)"`)
	_, ics := essai.NouveauNavigateur(t, srv).Get(lien[strings.Index(lien, "/ical/"):])
	vevent := func(id, jour string) string {
		t.Helper()
		uid := "UID:" + id + "-" + strings.ReplaceAll(jour, "-", "") + "@familycocon"
		i := strings.Index(ics, uid)
		if i < 0 {
			t.Fatalf("%s absent du flux :\n%s", uid, ics)
		}
		v := ics[i:]
		return v[:strings.Index(v, "END:VEVENT")]
	}
	if v := vevent(we, cle(7)); !strings.Contains(v, "DTSTART:"+heure(7, 19, 0)) || !strings.Contains(v, "DTEND:"+heure(9, 18, 0)) {
		t.Fatalf("week-end modifié :\n%s", v)
	}
	if v := vevent(soiree, cle(8)); !strings.Contains(v, "DTSTART:"+heure(8, 22, 0)) || !strings.Contains(v, "DTEND:"+heure(9, 1, 0)) {
		t.Fatalf("soirée modifiée :\n%s", v)
	}
}

// Une soirée qui passe minuit, ramenée plus tôt une fois : elle finit le soir
// même, pas le lendemain.
func TestFoisQuiPassaitMinuit(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	d0 := minuit(essai.Maintenant()).AddDate(0, 0, 1)
	cle := func(j int) string { return d0.AddDate(0, 0, j).Format("2006-01-02") }
	marie.Get("/agenda/nouveau")
	marie.Post("/agenda", map[string]string{"titre": "Jeux", "date": cle(0), "date_fin": cle(1), "heure_debut": "22:00", "heure_fin": "01:00", "repetition": "semaine"})
	marie.Post("/agenda", map[string]string{"titre": "Film", "date": cle(0), "heure_debut": "23:30", "repetition": "semaine"})
	for _, x := range []struct{ id, debut, fin, voulu string }{
		{"1", "19:00", "22:00", cle(7) + " 22:00"},
		{"1", "21:00", "00:30", cle(8) + " 00:30"},
		{"1", "", "", cle(7) + " 23:59"},
		{"2", "20:00", "22:00", cle(7) + " 22:00"},
	} {
		if code, _ := marie.Post("/agenda/"+x.id+"/fois", map[string]string{"jour": cle(7), "titre": "Ce soir", "date": cle(7), "heure_debut": x.debut, "heure_fin": x.fin}); code != 200 {
			t.Fatalf("%+v : %d", x, code)
		}
		n, _ := strconv.ParseInt(x.id, 10, 64)
		l, err := a.Q.ExceptionsEvenement(t.Context(), n)
		if err != nil || len(l) != 1 {
			t.Fatalf("%+v : %v %v", x, l, err)
		}
		if fin := time.Unix(l[0].NouveauFin, 0).In(d0.Location()).Format("2006-01-02 15:04"); fin != x.voulu {
			t.Errorf("%s-%s : finit le %s, attendu %s", x.debut, x.fin, fin, x.voulu)
		}
	}
}

// Annuler le lendemain d'une fois sur plusieurs jours : refusé (rien
// n'aurait été annulé). Une fois annulée : pas de « modifier cette fois »
// qui la rétablirait sans le dire.
func TestFoisAnnuleeEtPlusieursJours(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	d0 := minuit(essai.Maintenant()).AddDate(0, 0, 1)
	cle := func(j int) string { return d0.AddDate(0, 0, j).Format("2006-01-02") }
	marie.Get("/agenda/nouveau")
	// Du jour d0 18:00 au surlendemain 18:00, chaque semaine.
	marie.Post("/agenda", map[string]string{"titre": "Week-end", "date": cle(0), "heure_debut": "18:00", "date_fin": cle(2), "heure_fin": "18:00",
		"repetition": "semaine"})
	_, page := marie.Get("/agenda?date=" + cle(7))
	id := essai.Trouver(t, page, `href="/agenda/(\d+)\?jour=`+cle(7)+`"`)
	if code, _ := marie.Post("/agenda/"+id+"/sauter", map[string]string{"jour": cle(8)}); code != http.StatusBadRequest {
		t.Fatalf("lendemain d'une fois annulé : %d", code)
	}
	if code, _ := marie.Post("/agenda/"+id+"/sauter", map[string]string{"jour": cle(7)}); code != 200 {
		t.Fatalf("annuler la fois : %d", code)
	}
	if code, _ := marie.Post("/agenda/"+id+"/fois", map[string]string{"jour": cle(7), "titre": "Week-end", "date": cle(7), "heure_debut": "18:00"}); code != http.StatusBadRequest {
		t.Fatalf("fois annulée modifiée : %d", code)
	}
	if _, fiche := marie.Get("/agenda/" + id + "?jour=" + cle(7)); strings.Contains(fiche, "Modifier cette fois seulement") {
		t.Fatal("formulaire « cette fois » proposé pour une fois annulée")
	}
}
