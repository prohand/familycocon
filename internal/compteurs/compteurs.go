// SPDX-License-Identifier: GPL-3.0-or-later

// Package compteurs : les relevés d'eau, d'électricité et de gaz. Un chiffre
// par mois, une courbe, et une alerte quand la consommation grimpe (une
// fuite, un appareil qui consomme).
//
// Droits : toute la famille voit et note un relevé ; un parent crée, renomme
// et supprime les compteurs, et supprime un relevé.
package compteurs

import (
	"context"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/graphique"
	"familycocon/internal/repetition"
)

// Module : le module Compteurs.
type Module struct{ a *appli.App }

const mod = "compteurs"

// Bornes.
const (
	compteursMax = 20
	relevesMax   = 600 // par compteur (50 ans à un par mois)
	nomMax       = 40
	uniteMax     = 8
	pointsCourbe = 24 // périodes montrées
	lignesMax    = 12 // relevés montrés (les autres : « … et 8 plus anciens »)
)

// genre : une sorte de compteur.
type genre struct{ Cle, Nom, Emoji, Unite string }

var genres = []genre{
	{"eau", "Eau", "💧", "m³"},
	{"electricite", "Électricité", "⚡", "kWh"},
	{"gaz", "Gaz", "🔥", "m³"},
	{"autre", "Autre", "🔢", ""},
}

func genreDe(cle string) genre {
	if i := slices.IndexFunc(genres, func(g genre) bool { return g.Cle == cle }); i >= 0 {
		return genres[i]
	}
	return genres[len(genres)-1]
}

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /compteurs", mod, appli.Membre, m.liste)
	a.Route("GET /compteurs/nouveau", mod, appli.Parent, m.nouveau)
	a.Route("POST /compteurs", mod, appli.Parent, m.creer)
	a.Route("GET /compteurs/{id}", mod, appli.Membre, m.fiche)
	a.Route("POST /compteurs/{id}", mod, appli.Parent, m.modifier)
	a.Route("POST /compteurs/{id}/supprimer", mod, appli.Parent, m.supprimer)
	a.Route("POST /compteurs/{id}/releves", mod, appli.Membre, m.noter)
	a.Route("POST /compteurs/{id}/releves/{releve}/supprimer", mod, appli.Parent, m.supprimerReleve)
	a.AjouterResume(mod, m.resume)
	a.AjouterEcheances(mod, m.echeances)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🔢", Texte: "Un relevé de compteur", URL: "/compteurs"})
}

// etat : un compteur, ses relevés et ce qu'on en tire.
type etat struct {
	donnees.Compteur
	Genre    genre
	releves  []donnees.CompteurReleve
	periodes []periode
	Dernier  string // « 1234,5 m³, le 03/12 »
	ParMois  string // « 12,5 m³ » pour 30 jours
	Cout     string // « 25,20 € » pour 30 jours (parents, si le prix est connu)
	Hausse   int    // % au-dessus de l'habitude (0 : rien d'anormal)
	AnPasse  bool   // comparé à l'an dernier
	ARelever bool   // plus d'un mois depuis le dernier relevé
}

// prochain : la date du relevé suivant, un mois après le dernier.
func prochain(jour string) time.Time { return repetition.AjouterMois(jourDe(jour), 1) }

func (m *Module) etats(ctx context.Context, c *appli.Contexte) ([]etat, error) {
	l, err := m.a.Q.CompteursFamille(ctx, c.Famille.ID)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	releves, err := m.a.Q.RelevesFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	par := map[int64][]donnees.CompteurReleve{}
	for _, r := range releves {
		par[r.CompteurID] = append(par[r.CompteurID], r)
	}
	maintenant := c.Maintenant()
	out := make([]etat, 0, len(l))
	for _, x := range l {
		e := etat{Compteur: x, Genre: genreDe(x.Genre), releves: par[x.ID]}
		e.periodes = periodes(e.releves)
		if n := len(e.releves); n > 0 {
			d := e.releves[n-1]
			e.Dernier = ecrireValeur(d.Valeur) + " " + x.Unite + ", le " + appli.DateCourte(jourDe(d.Jour), maintenant)
			e.ARelever = repetition.CleJour(prochain(d.Jour)) <= repetition.CleJour(maintenant)
		}
		if n := len(e.periodes); n > 0 {
			e.ParMois = ecrireVolume(e.periodes[n-1].ParJour*30) + " " + x.Unite
			if x.Prix > 0 && c.EstParent() {
				e.Cout = appli.Montant(cout(e.periodes[n-1].ParJour*30, x.Prix), c.Famille.Devise)
			}
			// Compteur remplacé à l'instant : la dernière période est celle de
			// l'ancien, l'alerte a déjà été donnée.
			if e.releves[len(e.releves)-1].Neuf == 0 {
				e.Hausse, e.AnPasse = hausse(e.periodes)
			}
		}
		out = append(out, e)
	}
	return out, nil
}

func (m *Module) liste(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	l, err := m.etats(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "compteurs/liste", "Compteurs", mod, l)
}

func (m *Module) nouveau(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	m.a.Afficher(w, r, c, "compteurs/formulaire", "Nouveau compteur", mod, map[string]any{"Genres": genres, "NomMax": nomMax, "UniteMax": uniteMax})
}

// lireCompteur : nom, unité et prix ; msg : ce qui ne va pas.
func lireCompteur(r *http.Request, g genre) (nom, unite string, prix int64, msg string) {
	nom = strings.Join(strings.Fields(r.PostFormValue("nom")), " ")
	unite = strings.Join(strings.Fields(r.PostFormValue("unite")), " ")
	if nom == "" {
		nom = g.Nom
	}
	if unite == "" {
		unite = g.Unite
	}
	prix, ok := lirePrix(r.PostFormValue("prix"))
	switch {
	case utf8.RuneCountInString(nom) > nomMax:
		return "", "", 0, "Nom trop long (40 caractères)."
	case unite == "":
		return "", "", 0, "Indiquez l'unité (m³, kWh, L…)."
	case utf8.RuneCountInString(unite) > uniteMax:
		return "", "", 0, "Unité trop longue (8 caractères)."
	case !ok:
		return "", "", 0, "Prix invalide (ex. : 0,2016)."
	}
	return nom, unite, prix, ""
}

func adresse(id int64) string { return "/compteurs/" + strconv.FormatInt(id, 10) }

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	i := slices.IndexFunc(genres, func(g genre) bool { return g.Cle == r.PostFormValue("genre") })
	if i < 0 {
		m.a.Echec(w, r, http.StatusBadRequest, "Choisissez une sorte de compteur.")
		return
	}
	nom, unite, prix, msg := lireCompteur(r, genres[i])
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if n, err := m.a.Q.CompterCompteurs(ctx, c.Famille.ID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= compteursMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Il y a déjà 20 compteurs.")
		return
	}
	var id int64
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) (err error) {
		// Double envoi : le même compteur, ajouté à l'instant, n'est pas répété.
		maintenant := time.Now().Unix()
		if id, err = q.CompteurIdentiqueRecent(ctx, donnees.CompteurIdentiqueRecentParams{FamilleID: c.Famille.ID, Nom: nom, Genre: genres[i].Cle,
			Unite: unite, Prix: prix, CreeLe: maintenant - 10}); err != nil || id > 0 {
			return err
		}
		id, err = q.CreerCompteur(ctx, donnees.CreerCompteurParams{FamilleID: c.Famille.ID, Nom: nom, Genre: genres[i].Cle, Unite: unite, Prix: prix, CreeLe: maintenant})
		return err
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, nom+" ajouté : notez un premier relevé ✓")
	m.a.Rediriger(w, r, adresse(id))
}

// compteur : le compteur {id} de la famille. Répond s'il n'existe pas.
func (m *Module) compteur(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (*etat, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	l, err := m.etats(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return nil, false
	}
	i := slices.IndexFunc(l, func(e etat) bool { return e.ID == id })
	if i < 0 {
		m.a.Echec(w, r, http.StatusNotFound, "Ce compteur n'existe plus.")
		return nil, false
	}
	return &l[i], true
}

// ligneReleve : un relevé de la fiche.
type ligneReleve struct {
	donnees.CompteurReleve
	Date   string
	Texte  string // « 1234,5 »
	Volume string // « + 12,5 en 31 jours, 25,20 € »
}

type vueFiche struct {
	E          *etat
	Courbe     template.HTML
	Lignes     []ligneReleve
	Plus       int
	Aujourdhui string
	NomMax     int
	UniteMax   int
	Prix       string // du champ de saisie
}

func (m *Module) fiche(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	e, ok := m.compteur(w, r, c)
	if !ok {
		return
	}
	maintenant := c.Maintenant()
	v := vueFiche{E: e, Aujourdhui: repetition.CleJour(maintenant), NomMax: nomMax, UniteMax: uniteMax, Prix: ecrirePrix(e.Prix)}
	par := map[string]periode{} // jour du relevé → période qui y finit
	for _, p := range e.periodes {
		par[repetition.CleJour(p.Au)] = p
	}
	for _, x := range slices.Backward(e.releves) {
		if len(v.Lignes) == lignesMax {
			v.Plus = len(e.releves) - lignesMax
			break
		}
		l := ligneReleve{CompteurReleve: x, Date: appli.DateLongueAn(jourDe(x.Jour), maintenant), Texte: ecrireValeur(x.Valeur)}
		if p, ok := par[x.Jour]; ok && x.Neuf == 0 {
			l.Volume = "+ " + ecrireVolume(p.Volume) + " " + e.Unite + " en " + appli.Pluriel(p.Jours, "jour", "jours")
			if e.Prix > 0 && c.EstParent() {
				l.Volume += ", " + appli.Montant(cout(p.Volume, e.Prix), c.Famille.Devise)
			}
		}
		v.Lignes = append(v.Lignes, l)
	}
	if len(e.periodes) > 1 {
		var points []graphique.Point
		for _, p := range e.periodes[max(0, len(e.periodes)-pointsCourbe):] {
			points = append(points, graphique.Point{Date: p.Au, Valeur: p.ParJour * 30})
		}
		v.Courbe = graphique.Courbe("Consommation pour 30 jours ("+e.Unite+")", points, ecrireVolume,
			func(t time.Time) string { return appli.DateCourte(t, maintenant) })
	}
	m.a.Afficher(w, r, c, "compteurs/fiche", e.Nom, mod, v)
}

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	e, ok := m.compteur(w, r, c)
	if !ok {
		return
	}
	nom, unite, prix, msg := lireCompteur(r, e.Genre)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if err := m.a.Q.ModifierCompteur(r.Context(), donnees.ModifierCompteurParams{Nom: nom, Unite: unite, Prix: prix, ID: e.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Compteur enregistré ✓")
	m.a.Rediriger(w, r, adresse(e.ID))
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	e, ok := m.compteur(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerCompteur(r.Context(), donnees.SupprimerCompteurParams{ID: e.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, e.Nom+" supprimé")
	m.a.Rediriger(w, r, "/compteurs")
}

// verifier : un compteur ne recule pas (sauf s'il a été remplacé). Compare
// avec le relevé juste avant et celui juste après (l : rangés par jour ; le même
// jour, l'ancien compteur puis le neuf).
func verifier(l []donnees.CompteurReleve, jour string, valeur int64, neuf bool) string {
	var avant, apres *donnees.CompteurReleve
	for i := range l {
		if l[i].Jour < jour || l[i].Jour == jour && neuf && l[i].Neuf == 0 {
			avant = &l[i]
		} else if (l[i].Jour > jour || l[i].Jour == jour && !neuf && l[i].Neuf == 1) && apres == nil {
			apres = &l[i]
		}
	}
	switch {
	case avant != nil && !neuf && valeur < avant.Valeur:
		return "C'est moins que le relevé d'avant (" + ecrireValeur(avant.Valeur) + "). Compteur remplacé ? Cochez la case."
	case apres != nil && apres.Neuf == 0 && valeur > apres.Valeur:
		return "C'est plus que le relevé d'après (" + ecrireValeur(apres.Valeur) + ") : vérifiez le chiffre et la date."
	}
	return ""
}

func (m *Module) noter(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	e, ok := m.compteur(w, r, c)
	if !ok {
		return
	}
	valeur, ok := lireValeur(r.PostFormValue("valeur"))
	if !ok {
		m.a.Echec(w, r, http.StatusBadRequest, "Chiffre illisible (ex. : 1234,5).")
		return
	}
	jour, auj := r.PostFormValue("jour"), repetition.CleJour(c.Maintenant())
	if jour == "" {
		jour = auj
	}
	if j, err := time.Parse(formatJour, jour); err != nil || j.Year() < 2000 || jour > auj {
		m.a.Echec(w, r, http.StatusBadRequest, "Date invalide (pas dans le futur).")
		return
	}
	neuf := r.PostFormValue("neuf") == "1"
	if msg := verifier(e.releves, jour, valeur, neuf); msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if len(e.releves) >= relevesMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Trop de relevés pour ce compteur (600 au plus).")
		return
	}
	p := donnees.NoterReleveParams{CompteurID: e.ID, Jour: jour, Valeur: valeur}
	if neuf {
		p.Neuf = 1
	}
	// Le départ du compteur neuf noté après coup : le relevé suivant, déjà coché
	// « remplacé », est du même compteur. Il compte de nouveau à partir de là.
	i := slices.IndexFunc(e.releves, func(x donnees.CompteurReleve) bool { return x.Jour > jour || x.Jour == jour && x.Neuf == 1 })
	suite := neuf && i >= 0 && e.releves[i].Jour > jour && e.releves[i].Neuf == 1 && e.releves[i].Valeur >= valeur
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := q.NoterReleve(ctx, p); err != nil || !suite {
			return err
		}
		return q.ReleveNeuf(ctx, donnees.ReleveNeufParams{Neuf: 0, ID: e.releves[i].ID, CompteurID: e.ID})
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	texte := "Relevé noté ✓"
	if apres, err := m.etats(ctx, c); err == nil {
		for _, x := range apres {
			if x.ID == e.ID && x.Hausse > 0 {
				texte = "Relevé noté. ⚠️ " + strconv.Itoa(x.Hausse) + " % de plus que d'habitude"
			}
		}
	}
	m.a.Flash(w, texte)
	m.a.Rediriger(w, r, adresse(e.ID))
}

func (m *Module) supprimerReleve(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	e, ok := m.compteur(w, r, c)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("releve"), 10, 64)
	if err := m.a.Transaction(r.Context(), func(q *donnees.Queries) error {
		if n, err := q.SupprimerReleve(r.Context(), donnees.SupprimerReleveParams{ID: id, CompteurID: e.ID, FamilleID: c.Famille.ID}); err != nil || n == 0 {
			return err
		}
		// Le relevé « compteur neuf » retiré : le suivant, plus petit que celui
		// d'avant, prend sa place (sinon la consommation serait négative).
		i := slices.IndexFunc(e.releves, func(x donnees.CompteurReleve) bool { return x.ID == id })
		if i > 0 && i < len(e.releves)-1 && e.releves[i+1].Valeur < e.releves[i-1].Valeur {
			return q.ReleveNeuf(r.Context(), donnees.ReleveNeufParams{Neuf: 1, ID: e.releves[i+1].ID, CompteurID: e.ID})
		}
		return nil
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Relevé supprimé")
	m.a.Rediriger(w, r, adresse(e.ID))
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	l, err := m.etats(ctx, c)
	if err != nil {
		return appli.Resume{}
	}
	if len(l) == 0 {
		return appli.Resume{Info: "Eau, électricité, gaz", Vide: true}
	}
	hausses, aRelever := 0, 0
	for _, e := range l {
		if e.Hausse > 0 {
			hausses++
		}
		if e.ARelever {
			aRelever++
		}
	}
	switch {
	case hausses > 0:
		return appli.Resume{Info: "Consommation en hausse", Badge: hausses}
	case aRelever > 0:
		return appli.Resume{Info: appli.Pluriel(aRelever, "relevé à faire", "relevés à faire"), Badge: aRelever}
	}
	return appli.Resume{Info: appli.Pluriel(len(l), "compteur", "compteurs")}
}

// echeances : le relevé suivant, un mois après le dernier (pour les parents).
func (m *Module) echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	l, err := m.a.Q.DerniersReleves(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	du, au := repetition.CleJour(debut), repetition.CleJour(fin)
	var out []appli.Echeance
	for _, x := range l {
		if x.Jour == "" {
			continue
		}
		cle := repetition.CleJour(prochain(x.Jour))
		if cle < du || cle >= au {
			continue
		}
		j, err := time.ParseInLocation(formatJour, cle, debut.Location())
		if err != nil {
			continue
		}
		out = append(out, appli.Echeance{Jour: j, Titre: "Relever le compteur : " + x.Nom, Emoji: genreDe(x.Genre).Emoji, URL: adresse(x.ID), Module: mod, Parents: true})
	}
	return out, nil
}
