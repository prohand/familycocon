// SPDX-License-Identifier: GPL-3.0-or-later

// Package nounou : les heures de la nounou (ou de la baby-sitter). Un bouton
// à l'arrivée, un au départ, et le total du mois. L'appli compte les heures ;
// elle ne calcule aucune paie.
//
// Droits : les parents seulement.
package nounou

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Module : le module Nounou.
type Module struct{ a *appli.App }

const mod = "nounou"

// Bornes.
const (
	nounousMax = 10  // par famille
	moisMax    = 200 // lignes d'un mois
	nomMax     = 40
	noteMax    = 80
	// oubli : au-delà, une arrivée sans départ est un départ oublié (et non
	// une nuit de garde).
	oubli = 16 * time.Hour
)

const (
	formatJour  = "2006-01-02"
	formatHeure = "15:04"
)

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /nounou", mod, appli.Parent, m.page)
	a.Route("POST /nounou", mod, appli.Parent, m.creer)
	a.Route("POST /nounou/{id}", mod, appli.Parent, m.renommer)
	a.Route("POST /nounou/{id}/supprimer", mod, appli.Parent, m.supprimer)
	a.Route("POST /nounou/{id}/arrivee", mod, appli.Parent, m.arrivee)
	a.Route("POST /nounou/{id}/depart", mod, appli.Parent, m.depart)
	a.Route("POST /nounou/{id}/heures", mod, appli.Parent, m.ajouter)
	a.Route("GET /nounou/{id}/heures/{ligne}", mod, appli.Parent, m.formulaire)
	a.Route("POST /nounou/{id}/heures/{ligne}", mod, appli.Parent, m.modifier)
	a.Route("POST /nounou/{id}/heures/{ligne}/supprimer", mod, appli.Parent, m.supprimerLigne)
	a.Route("GET /nounou/{id}/releve", mod, appli.Parent, m.releve)
	a.Route("GET /nounou/{id}/csv", mod, appli.Parent, m.releveCSV)
	a.AjouterResume(mod, m.resume)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🍼", Texte: "Arrivée ou départ de la nounou", URL: "/nounou"})
}

// minutes : de l'arrivée au départ ; un départ plus tôt que l'arrivée est le
// lendemain (baby-sitting du soir). Le jour et le fuseau comptent : la nuit du
// changement d'heure a une heure de plus ou de moins. 0 : pas encore partie.
func minutes(jour, arrivee, depart string, lieu *time.Location) int {
	a, err1 := time.ParseInLocation(formatJour+" "+formatHeure, jour+" "+arrivee, lieu)
	h, err2 := time.Parse(formatHeure, depart)
	if err1 != nil || err2 != nil {
		return 0
	}
	apres := 0
	if depart < arrivee {
		apres = 1
	}
	// L'heure de départ est lue sans jour : 2 h 30 n'existe pas la nuit du
	// passage à l'heure d'été, mais existe le lendemain.
	d := time.Date(a.Year(), a.Month(), a.Day()+apres, h.Hour(), h.Minute(), 0, 0, lieu)
	return max(0, int(d.Sub(a).Minutes()))
}

// Duree : 495 → « 8 h 15 », 45 → « 45 min ».
func Duree(n int) string {
	switch {
	case n < 60:
		return strconv.Itoa(n) + " min"
	case n%60 == 0:
		return strconv.Itoa(n/60) + " h"
	}
	return fmt.Sprintf("%d h %02d", n/60, n%60)
}

// heureFR : « 08:30 » → « 8 h 30 ».
func heureFR(s string) string {
	t, err := time.Parse(formatHeure, s)
	if err != nil {
		return s
	}
	if t.Minute() == 0 {
		return strconv.Itoa(t.Hour()) + " h"
	}
	return fmt.Sprintf("%d h %02d", t.Hour(), t.Minute())
}

// ligne : une présence.
type ligne struct {
	donnees.NounouHeures
	Titre   string // « Lundi 14 »
	De, A   string // « 8 h 30 », « 17 h »
	Duree   string
	Minutes int
	Nuit    bool // partie après minuit
}

func enLigne(x donnees.NounouHeures, lieu *time.Location) ligne {
	l := ligne{NounouHeures: x, De: heureFR(x.Arrivee)}
	if j, err := time.Parse(formatJour, x.Jour); err == nil {
		l.Titre = appli.TitreJour(j)
	}
	if x.Depart != "" {
		l.A, l.Minutes, l.Nuit = heureFR(x.Depart), minutes(x.Jour, x.Arrivee, x.Depart, lieu), x.Depart < x.Arrivee
		l.Duree = Duree(l.Minutes)
	}
	return l
}

// mois : les présences d'un mois et leur total.
type mois struct {
	N                  donnees.Nounou
	Cle, Titre         string // « 2026-12 », « Décembre 2026 »
	Precedent, Suivant string // Suivant vide : mois en cours
	Lignes             []ligne
	Total              string
	Minutes            int
	Jours              int // jours différents
	EnCours            int // sans départ, donc pas comptées
	Famille            string
}

func (m *Module) lireMois(ctx context.Context, c *appli.Contexte, n donnees.Nounou, cle string) (mois, error) {
	maintenant := c.Maintenant()
	d, err := time.Parse("2006-01", cle)
	if err != nil || d.Year() < 2000 || cle > maintenant.Format("2006-01") {
		d, _ = time.Parse("2006-01", maintenant.Format("2006-01"))
	}
	nom := appli.MoisFR(d.Month())
	v := mois{N: n, Cle: d.Format("2006-01"), Titre: strings.ToUpper(nom[:1]) + nom[1:] + " " + d.Format("2006"),
		Precedent: d.AddDate(0, -1, 0).Format("2006-01"), Famille: c.Famille.Nom}
	if s := d.AddDate(0, 1, 0).Format("2006-01"); s <= maintenant.Format("2006-01") {
		v.Suivant = s
	}
	l, err := m.a.Q.HeuresNounou(ctx, donnees.HeuresNounouParams{NounouID: n.ID, Du: repetition.CleJour(d), Au: repetition.CleJour(d.AddDate(0, 1, -1))})
	if err != nil {
		return v, err
	}
	avant := ""
	for _, x := range l {
		y := enLigne(x, c.Lieu)
		v.Lignes = append(v.Lignes, y)
		v.Minutes += y.Minutes
		if x.Depart == "" {
			v.EnCours++
		}
		if x.Jour != avant {
			v.Jours++
			avant = x.Jour
		}
	}
	v.Total = Duree(v.Minutes)
	return v, nil
}

// ouverte : l'arrivée sans départ la plus récente ; oubliee : trop vieille
// pour que ce soit encore la même garde.
func ouverte(l []donnees.NounouHeures, nounou int64, c *appli.Contexte) (x donnees.NounouHeures, oubliee, ok bool) {
	for _, y := range l {
		if y.NounouID != nounou {
			continue
		}
		t, err := time.ParseInLocation(formatJour+" "+formatHeure, y.Jour+" "+y.Arrivee, c.Lieu)
		return y, err != nil || c.Maintenant().Sub(t) > oubli, true
	}
	return donnees.NounouHeures{}, false, false
}

type vue struct {
	Nounous    []donnees.Nounou
	M          *mois  // nil : pas encore de nounou
	La         *ligne // là en ce moment
	Oublis     []ligne
	Aujourdhui string
	NomMax     int
	NoteMax    int
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	l, err := m.a.Q.NounousFamille(ctx, c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := vue{Nounous: l, Aujourdhui: repetition.CleJour(c.Maintenant()), NomMax: nomMax, NoteMax: noteMax}
	if len(l) > 0 {
		choisie := l[0]
		voulue, _ := strconv.ParseInt(r.URL.Query().Get("qui"), 10, 64)
		for _, n := range l {
			if n.ID == voulue {
				choisie = n
			}
		}
		mo, err := m.lireMois(ctx, c, choisie, r.URL.Query().Get("mois"))
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		v.M = &mo
		sans, err := m.a.Q.HeuresOuvertes(ctx, c.Famille.ID)
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		la, oubliee, ok := ouverte(sans, choisie.ID, c)
		for _, x := range sans {
			if x.NounouID != choisie.ID {
				continue
			}
			y := enLigne(x, c.Lieu)
			if ok && !oubliee && x.ID == la.ID {
				v.La = &y
			} else {
				v.Oublis = append(v.Oublis, y)
			}
		}
	}
	m.a.Afficher(w, r, c, "nounou/mois", "Nounou", mod, v)
}

func adresse(nounou int64, jour string) string {
	s := "/nounou?qui=" + strconv.FormatInt(nounou, 10)
	if len(jour) >= 7 {
		s += "&mois=" + jour[:7]
	}
	return s
}

// nounou : celle de l'adresse ({id}).
func (m *Module) nounou(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Nounou, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	l, err := m.a.Q.NounousFamille(r.Context(), c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return donnees.Nounou{}, false
	}
	for _, n := range l {
		if n.ID == id {
			return n, true
		}
	}
	m.a.Echec(w, r, http.StatusNotFound, "Cette personne n'est plus dans la liste.")
	return donnees.Nounou{}, false
}

func lireNom(r *http.Request) (string, bool) {
	nom := strings.Join(strings.Fields(r.PostFormValue("nom")), " ")
	n := utf8.RuneCountInString(nom)
	return nom, n >= 1 && n <= nomMax
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	nom, ok := lireNom(r)
	if !ok {
		m.a.Echec(w, r, http.StatusBadRequest, "Un prénom de 40 caractères au plus.")
		return
	}
	var id int64
	msg := ""
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.NounousFamille(ctx, c.Famille.ID)
		if err != nil {
			return err
		}
		if len(l) >= nounousMax {
			msg = "10 personnes au plus."
			return nil
		}
		for _, n := range l {
			if strings.EqualFold(n.Nom, nom) {
				msg = n.Nom + " est déjà dans la liste."
				return nil
			}
		}
		id, err = q.CreerNounou(ctx, donnees.CreerNounouParams{FamilleID: c.Famille.ID, Nom: nom, CreeLe: time.Now().Unix()})
		return err
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusConflict, msg)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Rediriger(w, r, adresse(id, ""))
}

func (m *Module) renommer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	n, ok := m.nounou(w, r, c)
	if !ok {
		return
	}
	nom, ok := lireNom(r)
	if !ok {
		m.a.Echec(w, r, http.StatusBadRequest, "Un prénom de 40 caractères au plus.")
		return
	}
	if err := m.a.Q.RenommerNounou(r.Context(), donnees.RenommerNounouParams{Nom: nom, ID: n.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Enregistré ✓")
	m.a.Rediriger(w, r, adresse(n.ID, ""))
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	n, ok := m.nounou(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerNounou(r.Context(), donnees.SupprimerNounouParams{ID: n.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, n.Nom+" et ses heures : supprimés")
	m.a.Rediriger(w, r, "/nounou")
}

// arrivee : « Arrivée », maintenant.
func (m *Module) arrivee(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	n, ok := m.nounou(w, r, c)
	if !ok {
		return
	}
	maintenant := c.Maintenant()
	deja := ""
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.HeuresOuvertes(ctx, c.Famille.ID)
		if err != nil {
			return err
		}
		// L'autre parent vient de le noter, ou double envoi.
		if x, oubliee, la := ouverte(l, n.ID, c); la && !oubliee {
			deja = heureFR(x.Arrivee)
			return nil
		}
		jour, heure := repetition.CleJour(maintenant), maintenant.Format(formatHeure)
		if k, err := q.CreerHeures(ctx, donnees.CreerHeuresParams{NounouID: n.ID, Jour: jour, Arrivee: heure}); err != nil || k > 0 {
			return err
		}
		// Une ligne commence déjà à cette minute. Départ touché par erreur :
		// elle est rouverte. Sinon elle a été saisie à la main avec son départ.
		if k, err := q.RouvrirHeures(ctx, donnees.RouvrirHeuresParams{NounouID: n.ID, Jour: jour, Arrivee: heure}); err != nil || k > 0 {
			return err
		}
		deja = heureFR(heure)
		return nil
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if deja != "" {
		m.a.Flash(w, "Arrivée déjà notée à "+deja)
	} else {
		m.a.Publier(c, mod, "")
		m.a.Flash(w, "Arrivée notée : "+heureFR(maintenant.Format(formatHeure))+" ✓")
	}
	m.a.Rediriger(w, r, adresse(n.ID, ""))
}

// depart : « Départ », maintenant. Un départ oublié la veille se corrige à la
// main : sinon la nuit entière serait comptée.
func (m *Module) depart(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	n, ok := m.nounou(w, r, c)
	if !ok {
		return
	}
	heure := c.Maintenant().Format(formatHeure)
	var fait int64
	var x donnees.NounouHeures
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.HeuresOuvertes(ctx, c.Famille.ID)
		if err != nil {
			return err
		}
		y, oubliee, la := ouverte(l, n.ID, c)
		if !la || oubliee {
			return nil
		}
		x = y
		fait, err = q.NoterDepart(ctx, donnees.NoterDepartParams{Depart: heure, ID: x.ID, NounouID: n.ID})
		return err
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if fait == 0 {
		m.a.Echec(w, r, http.StatusConflict, "Le départ est déjà noté.")
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Départ noté : "+Duree(minutes(x.Jour, x.Arrivee, heure, c.Lieu))+" ✓")
	m.a.Rediriger(w, r, adresse(n.ID, x.Jour)) // parti après minuit le 1er : le mois de l'arrivée
}

// lire : jour, heures et note saisis à la main. enCours : la personne est
// encore là, le départ peut rester vide.
func lire(r *http.Request, c *appli.Contexte, enCours bool) (x donnees.NounouHeures, msg string) {
	x.Jour, x.Arrivee, x.Depart = r.PostFormValue("jour"), r.PostFormValue("arrivee"), r.PostFormValue("depart")
	x.Note = strings.Join(strings.Fields(r.PostFormValue("note")), " ")
	heure := func(s string) bool {
		_, err := time.Parse(formatHeure, s)
		return err == nil && len(s) == len(formatHeure)
	}
	j, err := time.Parse(formatJour, x.Jour)
	switch {
	case err != nil || j.Year() < 2000 || x.Jour > repetition.CleJour(c.Maintenant()):
		return x, "Date invalide (pas dans le futur)."
	case !heure(x.Arrivee) || !heure(x.Depart) && !(enCours && x.Depart == ""):
		return x, "Il faut l'heure d'arrivée et l'heure de départ."
	case x.Arrivee == x.Depart:
		return x, "L'arrivée et le départ sont à la même heure."
	case utf8.RuneCountInString(x.Note) > noteMax:
		return x, "Note trop longue (80 caractères)."
	}
	return x, ""
}

func (m *Module) ajouter(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	n, ok := m.nounou(w, r, c)
	if !ok {
		return
	}
	x, msg := lire(r, c, false)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	var k int64
	plein := false
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.HeuresNounou(ctx, donnees.HeuresNounouParams{NounouID: n.ID, Du: x.Jour[:7] + "-01", Au: x.Jour[:7] + "-31"})
		if err != nil {
			return err
		}
		if plein = len(l) >= moisMax; plein {
			return nil
		}
		k, err = q.CreerHeures(ctx, donnees.CreerHeuresParams{NounouID: n.ID, Jour: x.Jour, Arrivee: x.Arrivee, Depart: x.Depart, Note: x.Note})
		return err
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	switch {
	case plein:
		m.a.Echec(w, r, http.StatusBadRequest, "200 lignes au plus par mois.")
		return
	case k == 0:
		m.a.Echec(w, r, http.StatusConflict, "Une arrivée est déjà notée ce jour-là à cette heure.")
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Heures notées : "+Duree(minutes(x.Jour, x.Arrivee, x.Depart, c.Lieu))+" ✓")
	m.a.Rediriger(w, r, adresse(n.ID, x.Jour))
}

type vueLigne struct {
	N          donnees.Nounou
	L          ligne
	Aujourdhui string
	NoteMax    int
}

// heures : la ligne de l'adresse ({ligne}).
func (m *Module) heures(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Nounou, donnees.NounouHeures, bool) {
	n, ok := m.nounou(w, r, c)
	if !ok {
		return n, donnees.NounouHeures{}, false
	}
	id, _ := strconv.ParseInt(r.PathValue("ligne"), 10, 64)
	x, err := m.a.Q.HeuresParID(r.Context(), donnees.HeuresParIDParams{ID: id, NounouID: n.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Cette ligne n'existe plus.")
		return n, x, false
	}
	return n, x, true
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	n, x, ok := m.heures(w, r, c)
	if !ok {
		return
	}
	m.a.Afficher(w, r, c, "nounou/ligne", "Heures de "+n.Nom, mod, vueLigne{N: n, L: enLigne(x, c.Lieu), Aujourdhui: repetition.CleJour(c.Maintenant()), NoteMax: noteMax})
}

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	n, ancien, ok := m.heures(w, r, c)
	if !ok {
		return
	}
	x, msg := lire(r, c, ancien.Depart == "")
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if _, err := m.a.Q.ModifierHeures(r.Context(), donnees.ModifierHeuresParams{Jour: x.Jour, Arrivee: x.Arrivee, Depart: x.Depart, Note: x.Note, ID: ancien.ID, NounouID: n.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Enregistré ✓")
	m.a.Rediriger(w, r, adresse(n.ID, x.Jour))
}

func (m *Module) supprimerLigne(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	n, x, ok := m.heures(w, r, c)
	if !ok {
		return
	}
	if _, err := m.a.Q.SupprimerHeures(r.Context(), donnees.SupprimerHeuresParams{ID: x.ID, NounouID: n.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Ligne supprimée")
	m.a.Rediriger(w, r, adresse(n.ID, x.Jour))
}

// releve : le mois à imprimer.
func (m *Module) releve(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	if v, ok := m.moisDemande(w, r, c); ok {
		m.a.Afficher(w, r, c, "nounou/releve", "Heures de "+v.N.Nom, mod, v)
	}
}

func (m *Module) moisDemande(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (mois, bool) {
	n, ok := m.nounou(w, r, c)
	if !ok {
		return mois{}, false
	}
	v, err := m.lireMois(r.Context(), c, n, r.URL.Query().Get("mois"))
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return v, false
	}
	return v, true
}

func (m *Module) releveCSV(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, ok := m.moisDemande(w, r, c)
	if !ok {
		return
	}
	// Heures en « 8:15 » : le tableur sait les additionner.
	hm := func(n int) string { return fmt.Sprintf("%d:%02d", n/60, n%60) }
	cw := appli.Tableur(w, "heures-"+v.Cle)
	_ = cw.Write([]string{"Date", "Arrivée", "Départ", "Durée", "Note"})
	for _, x := range v.Lignes {
		date := x.Jour
		if j, err := time.Parse(formatJour, x.Jour); err == nil {
			date = j.Format("02/01/2006")
		}
		duree := ""
		if x.Depart != "" {
			duree = hm(x.Minutes)
		}
		_ = cw.Write([]string{date, x.Arrivee, x.Depart, duree, appli.SansFormule(x.Note)})
	}
	_ = cw.Write([]string{"Total", "", "", hm(v.Minutes)})
	cw.Flush()
	if err := cw.Error(); err != nil {
		m.a.Journal.Warn("nounou : envoi interrompu", "erreur", err)
	}
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	l, err := m.a.Q.NounousFamille(ctx, c.Famille.ID)
	if err != nil {
		return appli.Resume{}
	}
	if len(l) == 0 {
		return appli.Resume{Info: "Heures du mois", Vide: true}
	}
	sans, err := m.a.Q.HeuresOuvertes(ctx, c.Famille.ID)
	if err != nil {
		return appli.Resume{}
	}
	for _, n := range l {
		if x, oubliee, ok := ouverte(sans, n.ID, c); ok && !oubliee {
			return appli.Resume{Info: n.Nom + " · depuis " + heureFR(x.Arrivee)}
		}
	}
	if len(sans) > 0 {
		return appli.Resume{Info: "Départ à compléter", Badge: len(sans)}
	}
	total := 0
	for _, n := range l {
		v, err := m.lireMois(ctx, c, n, "")
		if err != nil {
			return appli.Resume{}
		}
		total += v.Minutes
	}
	return appli.Resume{Info: Duree(total) + " ce mois-ci"}
}
