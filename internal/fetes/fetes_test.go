// SPDX-License-Identifier: GPL-3.0-or-later

package fetes

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

func TestFete(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	ctx, auj := t.Context(), essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	marie.Get("/fetes/nouvelle")
	lea.Get("/fetes")
	bonne := func() map[string]string {
		return map[string]string{"titre": "Les 8 ans de Léa", "jour": cle(10), "debut": "14:30", "fin": "17:00", "lieu": "3 rue des Lilas", "message": "Prévoir des chaussettes", "reponse_avant": cle(5)}
	}
	for nom, x := range map[string][2]string{
		"sans titre": {"titre", " "}, "jour": {"jour", "demain"}, "heure": {"debut", "25:00"}, "fin seule": {"debut", ""},
		"réponse après la fête": {"reponse_avant", cle(11)}, "message long": {"message", strings.Repeat("a", 601)},
	} {
		f := bonne()
		f[x[0]] = x[1]
		if code, _ := marie.Post("/fetes", f); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	if code, _ := lea.Post("/fetes", bonne()); code != http.StatusForbidden {
		t.Errorf("fête créée par un enfant : %d", code)
	}
	if _, p := marie.Post("/fetes", bonne()); !strings.Contains(p, "14 h 30 – 17 h") {
		t.Fatal("fête non créée")
	}
	// Invités : un par ligne, jamais deux fois le même.
	marie.Post("/fetes/1/invites", map[string]string{"noms": "Tom\nInès\n\ntom\n"})
	l, _ := a.Q.InvitesFete(ctx, 1)
	if len(l) != 2 {
		t.Fatalf("%d invités", len(l))
	}
	if code, _ := marie.Post("/fetes/1/invites", map[string]string{"noms": "TOM"}); code != 400 {
		t.Errorf("doublon accepté : %d", code)
	}
	if code, _ := marie.Post("/fetes/1/invites", map[string]string{"noms": strings.Repeat("a\nb\n", 10) + lignesInvites(79)}); code != 400 {
		t.Errorf("81 invités acceptés : %d", code)
	}
	// Échéances : la fête pour tous, les réponses pour les parents.
	f, _ := a.Q.FamilleParID(ctx, 1)
	m := &Module{a: a}
	debut := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, auj.Location())
	ech, err := m.echeances(ctx, f, debut, debut.AddDate(0, 0, 30))
	if err != nil || len(ech) != 2 {
		t.Fatalf("échéances : %v %v", ech, err)
	}
	for _, e := range ech {
		if e.Parents != strings.Contains(e.Titre, "répondu") {
			t.Errorf("échéance : %+v", e)
		}
	}
	// Une autre famille ne voit rien.
	autre := essai.NouveauNavigateur(t, srv)
	if code, _ := autre.Get("/fetes/1"); code == http.StatusOK && strings.Contains(corps(autre, "/fetes/1"), "Léa") {
		t.Error("fête vue sans compte")
	}
	// L'export ne donne pas le lien.
	marie.Post("/fetes/1/lien", map[string]string{"ouvrir": "1"})
	ex, _ := a.Q.ExportFetes(ctx, 1)
	if len(ex) != 1 {
		t.Error("export")
	}
}

func corps(n *essai.Navigateur, u string) string { _, p := n.Get(u); return p }

func lignesInvites(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString("Enfant " + strings.Repeat("x", i%40) + string(rune('A'+i%26)) + "\n")
	}
	return b.String()
}

// La page publique : répondre sans compte.
func TestReponse(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	ctx, auj := t.Context(), essai.Maintenant()
	marie.Get("/fetes/nouvelle")
	marie.Post("/fetes", map[string]string{"titre": "Goûter", "jour": auj.AddDate(0, 0, 3).Format(formatJour), "lieu": "3 rue des Lilas"})
	marie.Post("/fetes/1/invites", map[string]string{"noms": "Tom\nInès"})
	marie.Post("/fetes/1/lien", map[string]string{"ouvrir": "1"})
	f, _ := a.Q.FeteParID(ctx, donnees.FeteParIDParams{ID: 1, FamilleID: 1})
	if len(f.Jeton) < 40 {
		t.Fatal("pas de lien")
	}
	if _, p := lea.Get("/fetes/1"); strings.Contains(p, f.Jeton) {
		t.Error("lien montré à un enfant")
	}
	u := "/fete/" + f.Jeton
	invite := essai.NouveauNavigateur(t, srv)
	code, p := invite.Get(u)
	if code != http.StatusOK || !strings.Contains(p, "3 rue des Lilas") || strings.Contains(p, "Inès") || strings.Contains(p, "Tom") {
		t.Fatalf("page publique : %d", code)
	}
	rep, err := http.Get(srv.URL + u)
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	if h := rep.Header; h.Get("Cache-Control") != "no-store" || h.Get("Referrer-Policy") != "same-origin" || !strings.Contains(h.Get("X-Robots-Tag"), "noindex") {
		t.Errorf("en-têtes : %v", h)
	}
	for nom, x := range map[string]map[string]string{
		"sans nom": {"reponse": "1"}, "sans réponse": {"nom": "Tom"}, "réponse inconnue": {"nom": "Tom", "reponse": "7"}, "long": {"nom": "Tom", "reponse": "1", "mot": strings.Repeat("a", 201)},
	} {
		if code, _ := invite.Post(u, x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	// Tom était attendu : sa ligne est complétée. Une 2e réponse au même nom
	// ne l'écrase pas.
	if _, p := invite.Post(u, map[string]string{"nom": " tom ", "reponse": "1", "allergies": "arachides", "tel": "06 11 22 33 44", "mot": "Merci !"}); !strings.Contains(p, "à bientôt") {
		t.Error("pas de merci")
	}
	invite.Post(u, map[string]string{"nom": "Tom", "reponse": "2"})
	invite.Post(u, map[string]string{"nom": "<b>Zoé</b>", "reponse": "2"})
	l, _ := a.Q.InvitesFete(ctx, 1)
	n := compte{}
	for _, x := range l {
		n.ajouter(x.Reponse, 1)
	}
	if n != (compte{Oui: 1, Non: 2, Attente: 1}) {
		t.Fatalf("réponses : %+v", n)
	}
	_, p = marie.Get("/fetes/1")
	if !strings.Contains(p, "arachides") || !strings.Contains(p, "en double ?") || !strings.Contains(p, "tel:0611223344") || strings.Contains(p, "<b>Zoé") {
		t.Error("fiche du parent")
	}
	if _, p := lea.Get("/fetes/1"); strings.Contains(p, "arachides") || strings.Contains(p, "0611223344") || !strings.Contains(p, "Tom") {
		t.Error("fiche de l'enfant : trop ou pas assez")
	}
	// Un mois après : les allergies et les numéros sont effacés.
	loin := auj.AddDate(0, 0, 40)
	(&Module{a: a}).menage(ctx, time.Date(loin.Year(), loin.Month(), loin.Day(), 3, 35, 0, 0, loin.Location()))
	l, _ = a.Q.InvitesFete(ctx, 1)
	for _, x := range l {
		if x.Allergies+x.Tel+x.Mot != "" || x.Nom == "" {
			t.Errorf("gardé trop longtemps : %+v", x)
		}
	}
	// Trop d'envois de la même adresse.
	bloque := false
	for range seuilReponses + 2 {
		code, _ := invite.Post(u, map[string]string{"nom": "Robot", "reponse": "1"})
		bloque = bloque || code == http.StatusTooManyRequests
	}
	if !bloque {
		t.Error("envois sans limite")
	}
	// Lien coupé, inventé, ou fête passée : plus rien.
	marie.Post("/fetes/1/lien", nil)
	for _, u := range []string{u, "/fete/" + strings.Repeat("A", 43), "/fete/x"} {
		if code, _ := invite.Get(u); code != http.StatusNotFound {
			t.Errorf("%s : %d", u[:8], code)
		}
	}
	marie.Post("/fetes/1/lien", map[string]string{"ouvrir": "1"})
	marie.Post("/fetes/1", map[string]string{"titre": "Goûter", "jour": auj.AddDate(0, 0, -1).Format(formatJour)})
	f, _ = a.Q.FeteParID(ctx, donnees.FeteParIDParams{ID: 1, FamilleID: 1})
	if code, _ := invite.Post("/fete/"+f.Jeton, map[string]string{"nom": "Tard", "reponse": "1"}); code != http.StatusNotFound {
		t.Errorf("fête passée : %d", code)
	}
}

// L'invité répond par le lien pendant que le parent a sa fiche ouverte.
func TestReponsePendantLaSaisie(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/fetes/nouvelle")
	marie.Post("/fetes", map[string]string{"titre": "8 ans", "jour": essai.Maintenant().AddDate(0, 0, 10).Format(formatJour)})
	marie.Post("/fetes/1/invites", map[string]string{"noms": "Tom"})
	marie.Post("/fetes/1/lien", map[string]string{"ouvrir": "1"})
	f, _ := a.Q.FeteParID(t.Context(), donnees.FeteParIDParams{ID: 1, FamilleID: 1})
	fiche := func() donnees.FeteInvite {
		l, _ := a.Q.InvitesFete(t.Context(), 1)
		return l[0]
	}
	_, p := marie.Get("/fetes/1/invites/1")
	saisie := map[string]string{"nom": "Tom Martin", "reponse": "0", "version": essai.Trouver(t, p, `name="version" value="(\w+)"`)}
	inv := essai.NouveauNavigateur(t, srv)
	inv.Get("/fete/" + f.Jeton)
	inv.Post("/fete/"+f.Jeton, map[string]string{"nom": "Tom", "reponse": "1", "allergies": "arachides", "tel": "0611223344"})
	code, p := marie.Post("/fetes/1/invites/1", saisie)
	if x := fiche(); code != http.StatusConflict || x.Reponse != vient || x.Allergies != "arachides" || x.Tel == "" {
		t.Fatalf("réponse écrasée (code %d) : %+v", code, x)
	}
	if !strings.Contains(p, "a changé pendant votre saisie") || !strings.Contains(p, "arachides") || !strings.Contains(p, `value="Tom Martin"`) {
		t.Errorf("message ou saisie du parent absents :\n%s", p)
	}
	// Le parent a vu la réponse : il complète et enregistre.
	saisie["version"], saisie["reponse"], saisie["allergies"] = essai.Trouver(t, p, `name="version" value="(\w+)"`), "1", "arachides"
	if code, _ = marie.Post("/fetes/1/invites/1", saisie); code != http.StatusOK || fiche().Nom != "Tom Martin" {
		t.Errorf("second envoi : %d %+v", code, fiche())
	}
}

// La même réponse envoyée deux fois : une seule ligne ; une autre réponse au
// même nom est toujours ajoutée.
func TestReponseEnvoyeeDeuxFois(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/fetes/nouvelle")
	marie.Post("/fetes", map[string]string{"titre": "8 ans", "jour": essai.Maintenant().AddDate(0, 0, 10).Format(formatJour)})
	marie.Post("/fetes/1/lien", map[string]string{"ouvrir": "1"})
	f, _ := a.Q.FeteParID(t.Context(), donnees.FeteParIDParams{ID: 1, FamilleID: 1})
	inv := essai.NouveauNavigateur(t, srv)
	inv.Get("/fete/" + f.Jeton)
	x := map[string]string{"nom": "Zoé", "reponse": "1", "mot": "Merci"}
	for i := range 2 {
		if _, p := inv.Post("/fete/"+f.Jeton, x); !strings.Contains(p, "à bientôt") {
			t.Errorf("envoi %d : pas de merci", i+1)
		}
	}
	if n, _ := a.Q.CompterInvites(t.Context(), 1); n != 1 {
		t.Errorf("envoi répété : %d lignes, 1 attendue", n)
	}
	x["allergies"] = "œufs"
	inv.Post("/fete/"+f.Jeton, x)
	if n, _ := a.Q.CompterInvites(t.Context(), 1); n != 2 {
		t.Errorf("autre réponse : %d lignes, 2 attendues", n)
	}
}
