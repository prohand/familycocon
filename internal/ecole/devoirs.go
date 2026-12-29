// SPDX-License-Identifier: GPL-3.0-or-later

package ecole

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Devoirs : « Maths : exercice 12, pour jeudi ». La matière vient de
// l'emploi du temps ; sans date, c'est pour le prochain cours de la matière.
//
// Droits : l'enfant voit et coche les siens, un parent ceux de chaque
// enfant ; les frères et sœurs ne les voient pas.

const (
	devoirsMax    = 300 // par enfant, faits compris
	texteMax      = 300
	joursFaits    = 7   // un devoir fait reste montré une semaine
	joursGardes   = 90  // ensuite effacé, fait ou non
	joursDevoir   = 366 // au plus loin
	joursAccueil  = 2   // devoirs montrés sur l'accueil : jusqu'à après-demain
	joursEnRetard = 14  // au-delà, un devoir oublié ne revient plus sur l'accueil
)

// ligneDevoir : un devoir à l'écran.
type ligneDevoir struct {
	donnees.EcoleDevoir
	Membre *donnees.Membre
	Quand  string // « Demain », « Jeudi 24 décembre »
	Retard bool
}

// jourDevoirs : les devoirs à rendre le même jour.
type jourDevoirs struct {
	Quand  string
	Retard bool
	Lignes []ligneDevoir
}

type vueDevoirs struct {
	Eleves   []donnees.Membre // ceux dont ce membre voit les devoirs
	Eleve    *donnees.Membre
	Jours    []jourDevoirs
	Faits    []ligneDevoir
	Matieres []string // les cours de l'enfant
	Devoir   donnees.EcoleDevoir
	TexteMax int
	Min, Max string
}

// elevesVus : les enfants dont ce membre voit les devoirs (le sien, ou tous
// pour un parent).
func (p *planning) elevesVus(c *appli.Contexte) []donnees.Membre {
	var out []donnees.Membre
	for _, mb := range p.eleves {
		if modifiable(c, mb.ID) {
			out = append(out, mb)
		}
	}
	return out
}

// choisi : l'enfant demandé (« enfant »), sinon soi-même, sinon le premier.
func choisi(l []donnees.Membre, c *appli.Contexte, r *http.Request) *donnees.Membre {
	if len(l) == 0 {
		return nil
	}
	voulu, _ := strconv.ParseInt(r.FormValue("enfant"), 10, 64)
	for _, id := range []int64{voulu, c.Membre.ID} {
		if i := slices.IndexFunc(l, func(mb donnees.Membre) bool { return mb.ID == id }); i >= 0 {
			return &l[i]
		}
	}
	return &l[0]
}

// matieres : les noms des cours de cet enfant, sans doublon.
func (p *planning) matieres(eleve int64) []string {
	var out []string
	for _, x := range p.cours[eleve] {
		if !slices.ContainsFunc(out, func(s string) bool { return strings.EqualFold(s, x.Nom) }) {
			out = append(out, x.Nom)
		}
	}
	slices.Sort(out)
	return out
}

// prochainCours : le prochain jour, après aujourd'hui, où l'enfant a cette
// matière (hors vacances). Vide : aucun dans les cinq semaines.
func (m *Module) prochainCours(ctx context.Context, c *appli.Contexte, p *planning, eleve int64, matiere string) (string, error) {
	auj := c.Maintenant()
	conges, err := m.conges(ctx, c, auj, 36)
	if err != nil {
		return "", err
	}
	for i := 1; i <= 35; i++ {
		// Midi : l'heure ne change pas le jour, même la nuit du changement d'heure.
		j := time.Date(auj.Year(), auj.Month(), auj.Day()+i, 12, 0, 0, 0, c.Lieu)
		if conges[repetition.CleJour(j)] != "" {
			continue
		}
		if slices.ContainsFunc(p.du(eleve, j), func(x donnees.Cours) bool { return strings.EqualFold(x.Nom, matiere) }) {
			return repetition.CleJour(j), nil
		}
	}
	return "", nil
}

// enLigneDevoir : avec le jour écrit en clair.
func enLigneDevoir(d donnees.EcoleDevoir, mb *donnees.Membre, c *appli.Contexte) ligneDevoir {
	l := ligneDevoir{EcoleDevoir: d, Membre: mb, Quand: d.Jour}
	if j, err := time.ParseInLocation(formatJour, d.Jour, c.Lieu); err == nil {
		l.Quand = appli.Quand(j, c.Maintenant())
	}
	l.Retard = d.FaitLe == 0 && d.Jour < repetition.CleJour(c.Maintenant())
	return l
}

// devoirs : ceux que ce membre voit, dans l'ordre des jours. Les faits : pour
// un jour depuis celui-là, ou cochés depuis.
func (m *Module) devoirs(ctx context.Context, c *appli.Contexte, p *planning, depuis time.Time) ([]ligneDevoir, error) {
	l, err := m.a.Q.DevoirsFamille(ctx, donnees.DevoirsFamilleParams{FamilleID: c.Famille.ID, Depuis: repetition.CleJour(depuis), DepuisLe: depuis.Unix()})
	if err != nil {
		return nil, err
	}
	eleves := appli.MembresParID(p.elevesVus(c))
	var out []ligneDevoir
	for _, d := range l {
		if mb := eleves[d.MembreID]; mb != nil {
			out = append(out, enLigneDevoir(d, mb, c))
		}
	}
	return out, nil
}

func (m *Module) vueDevoirs(ctx context.Context, c *appli.Contexte, r *http.Request) (*vueDevoirs, error) {
	p, err := m.charger(ctx, c)
	if err != nil {
		return nil, err
	}
	auj := c.Maintenant()
	v := &vueDevoirs{Eleves: p.elevesVus(c), TexteMax: texteMax, Min: repetition.CleJour(auj), Max: repetition.CleJour(auj.AddDate(0, 0, joursDevoir))}
	if v.Eleve = choisi(v.Eleves, c, r); v.Eleve == nil {
		return v, nil
	}
	v.Matieres = p.matieres(v.Eleve.ID)
	l, err := m.devoirs(ctx, c, p, auj.AddDate(0, 0, -joursFaits))
	if err != nil {
		return nil, err
	}
	for _, d := range l {
		if d.MembreID != v.Eleve.ID {
			continue
		}
		if d.FaitLe > 0 {
			v.Faits = append(v.Faits, d)
			continue
		}
		if n := len(v.Jours); n == 0 || v.Jours[n-1].Lignes[0].Jour != d.Jour {
			v.Jours = append(v.Jours, jourDevoirs{Quand: d.Quand, Retard: d.Retard})
		}
		j := &v.Jours[len(v.Jours)-1]
		j.Lignes = append(j.Lignes, d)
	}
	slices.Reverse(v.Faits) // les derniers d'abord
	return v, nil
}

func (m *Module) pageDevoirs(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.vueDevoirs(r.Context(), c, r)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "ecole/devoirs", "Devoirs", mod, v)
}

func adresseDevoirs(eleve int64) string {
	return "/ecole/devoirs?enfant=" + strconv.FormatInt(eleve, 10)
}

// lireDevoir : les champs du formulaire ; msg : ce qui ne va pas.
func (m *Module) lireDevoir(ctx context.Context, r *http.Request, c *appli.Contexte, eleve int64, ancien string) (d donnees.EcoleDevoir, msg string, err error) {
	d.Matiere = strings.Join(strings.Fields(r.PostFormValue("matiere")), " ")
	d.Texte = strings.TrimSpace(r.PostFormValue("texte"))
	d.Jour = r.PostFormValue("jour")
	switch n := utf8.RuneCountInString(d.Texte); {
	case n < 1 || n > texteMax:
		return d, "Écrivez le travail à faire (300 caractères au plus).", nil
	case utf8.RuneCountInString(d.Matiere) > nomMax:
		return d, "Matière trop longue (40 caractères).", nil
	}
	if d.Jour == "" {
		if d.Matiere == "" {
			return d, "Pour quel jour ? (Avec une matière, c'est pour le prochain cours.)", nil
		}
		p, err := m.charger(ctx, c)
		if err != nil {
			return d, "", err
		}
		if d.Jour, err = m.prochainCours(ctx, c, p, eleve, d.Matiere); err != nil {
			return d, "", err
		}
		if d.Jour == "" {
			return d, "Aucun cours de « " + d.Matiere + " » dans l'emploi du temps : choisissez le jour.", nil
		}
		return d, "", nil
	}
	auj := c.Maintenant()
	if _, err := time.Parse(formatJour, d.Jour); err != nil {
		return d, "Date invalide.", nil
	}
	if d.Jour != ancien && (d.Jour < repetition.CleJour(auj) || d.Jour > repetition.CleJour(auj.AddDate(0, 0, joursDevoir))) {
		return d, "Choisissez un jour à venir, dans l'année.", nil
	}
	return d, "", nil
}

func (m *Module) creerDevoir(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	eleve, ok := m.eleve(w, r, c)
	if !ok {
		return
	}
	d, msg, err := m.lireDevoir(ctx, r, c, eleve, "")
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if n, err := m.a.Q.CompterDevoirs(ctx, donnees.CompterDevoirsParams{FamilleID: c.Famille.ID, MembreID: eleve}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= devoirsMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Il y a déjà 300 devoirs : supprimez-en d'abord.")
		return
	}
	if err := m.a.Q.CreerDevoir(ctx, donnees.CreerDevoirParams{FamilleID: c.Famille.ID, MembreID: eleve, Matiere: d.Matiere, Texte: d.Texte,
		Jour: d.Jour, CreeLe: time.Now().Unix()}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Devoir noté, pour "+appli.Minuscule(enLigneDevoir(d, nil, c).Quand)+" ✓")
	m.a.Rediriger(w, r, adresseDevoirs(eleve))
}

// eleve : l'enfant du formulaire, si ce membre peut écrire pour lui.
func (m *Module) eleve(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (int64, bool) {
	id, _ := strconv.ParseInt(r.PostFormValue("enfant"), 10, 64)
	mb, err := m.a.Q.MembreParID(r.Context(), donnees.MembreParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil || mb.Actif == 0 {
		m.a.Echec(w, r, http.StatusBadRequest, "Choisissez un enfant.")
		return 0, false
	}
	if !modifiable(c, id) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou l'enfant lui-même) peut le faire.")
		return 0, false
	}
	return id, true
}

// devoir : le devoir {id}, si ce membre le voit. Répond sinon.
func (m *Module) devoir(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.EcoleDevoir, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	d, err := m.a.Q.DevoirParID(r.Context(), donnees.DevoirParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil || !modifiable(c, d.MembreID) {
		m.a.Echec(w, r, http.StatusNotFound, "Ce devoir n'existe plus.")
		return d, false
	}
	return d, true
}

func (m *Module) formulaireDevoir(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	d, ok := m.devoir(w, r, c)
	if !ok {
		return
	}
	p, err := m.charger(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := &vueDevoirs{Devoir: d, Matieres: p.matieres(d.MembreID), TexteMax: texteMax}
	m.a.Afficher(w, r, c, "ecole/devoir", "Devoir", mod, v)
}

func (m *Module) modifierDevoir(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ancien, ok := m.devoir(w, r, c)
	if !ok {
		return
	}
	d, msg, err := m.lireDevoir(r.Context(), r, c, ancien.MembreID, ancien.Jour)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if err := m.a.Q.ModifierDevoir(r.Context(), donnees.ModifierDevoirParams{Matiere: d.Matiere, Texte: d.Texte, Jour: d.Jour,
		ID: ancien.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Devoir enregistré ✓")
	m.a.Rediriger(w, r, adresseDevoirs(ancien.MembreID))
}

// retourDe : la page d'où vient le bouton (l'accueil, ou les devoirs).
func retourDe(r *http.Request, sinon string) string {
	if r.PostFormValue("retour") == "accueil" {
		return "/"
	}
	return sinon
}

func (m *Module) cocherDevoir(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	d, ok := m.devoir(w, r, c)
	if !ok {
		return
	}
	fait := int64(0)
	if r.PostFormValue("fait") == "1" {
		fait = time.Now().Unix()
	}
	if err := m.a.Q.CocherDevoir(r.Context(), donnees.CocherDevoirParams{FaitLe: fait, ID: d.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Rediriger(w, r, retourDe(r, adresseDevoirs(d.MembreID)))
}

func (m *Module) supprimerDevoir(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	d, ok := m.devoir(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerDevoir(r.Context(), donnees.SupprimerDevoirParams{ID: d.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Devoir supprimé")
	m.a.Rediriger(w, r, adresseDevoirs(d.MembreID))
}

// Titre : « Maths : exercice 12 » (une seule ligne, raccourcie).
func (d ligneDevoir) Titre() string {
	t := strings.Join(strings.Fields(d.Texte), " ")
	if r := []rune(t); len(r) > 60 {
		t = strings.TrimSpace(string(r[:59])) + "…"
	}
	if d.Matiere != "" {
		return d.Matiere + " : " + t
	}
	return t
}

// aRendre : les devoirs pas faits de l'accueil (en retard, ou à rendre
// d'ici après-demain).
func (m *Module) aRendre(ctx context.Context, c *appli.Contexte, p *planning) ([]ligneDevoir, error) {
	auj := c.Maintenant()
	l, err := m.devoirs(ctx, c, p, auj)
	if err != nil {
		return nil, err
	}
	debut, fin := repetition.CleJour(auj.AddDate(0, 0, -joursEnRetard)), repetition.CleJour(auj.AddDate(0, 0, joursAccueil))
	return slices.DeleteFunc(l, func(d ligneDevoir) bool { return d.FaitLe > 0 || d.Jour < debut || d.Jour > fin }), nil
}

// calendrier : les devoirs dans l'agenda, le jour où ils sont à rendre.
func (m *Module) calendrier(ctx context.Context, c *appli.Contexte, debut, fin time.Time) ([]appli.ElementJour, error) {
	p, err := m.charger(ctx, c)
	if err != nil {
		return nil, err
	}
	du, au := repetition.CleJour(debut), repetition.CleJour(fin)
	l, err := m.devoirs(ctx, c, p, debut)
	if err != nil {
		return nil, err
	}
	var out []appli.ElementJour
	for _, d := range l {
		if d.Jour >= du && d.Jour < au {
			out = append(out, appli.ElementJour{Jour: d.Jour, Emoji: "📚", Titre: d.Titre(), URL: adresseDevoirs(d.MembreID),
				Membre: d.Membre, Faite: d.FaitLe > 0, Module: mod})
		}
	}
	return out, nil
}

// chercherDevoirs : recherche globale.
func (m *Module) chercherDevoirs(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	eleve := c.Membre.ID
	if c.EstParent() {
		eleve = 0
	}
	l, err := m.a.Q.ChercherDevoirs(ctx, donnees.ChercherDevoirsParams{FamilleID: c.Famille.ID, Eleve: eleve, Motif: q})
	if err != nil {
		return nil, err
	}
	var out []appli.Resultat
	for _, x := range l {
		d := enLigneDevoir(donnees.EcoleDevoir{Matiere: x.Matiere, Texte: x.Texte, Jour: x.Jour}, nil, c)
		out = append(out, appli.Resultat{Emoji: "📚", Titre: d.Titre(), Detail: x.Prenom + ", " + appli.Minuscule(d.Quand), URL: adresseDevoirs(x.MembreID)})
	}
	return out, nil
}

// menage : une fois par jour, les vieux devoirs et les vieux sacs.
func (m *Module) menage(ctx context.Context, maintenant time.Time) {
	if maintenant.Hour() != 3 || maintenant.Minute() != 5 {
		return
	}
	if err := m.a.Q.OublierDevoirs(ctx, repetition.CleJour(maintenant.AddDate(0, 0, -joursGardes))); err != nil {
		m.a.Journal.Warn("devoirs : ménage", "erreur", err)
	}
	if err := m.a.Q.OublierPapiersEcole(ctx, repetition.CleJour(maintenant.AddDate(0, 0, -joursPapier))); err != nil {
		m.a.Journal.Warn("papiers : ménage", "erreur", err)
	}
	if err := m.a.Q.OublierSacs(ctx, repetition.CleJour(maintenant.AddDate(0, 0, -7))); err != nil {
		m.a.Journal.Warn("sacs : ménage", "erreur", err)
	}
}

// adresseNouveau : le formulaire du cours suivant.
func adresseNouveau(eleve int64, x donnees.Cours) string {
	v := url.Values{"enfant": {strconv.FormatInt(eleve, 10)}, "jour": {strconv.FormatInt(x.Jour, 10)}, "debut": {x.Fin}, "semaine": {x.Semaine}}
	return "/ecole/nouveau?" + v.Encode()
}
