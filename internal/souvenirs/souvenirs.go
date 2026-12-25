// SPDX-License-Identifier: GPL-3.0-or-later

// Package souvenirs : les mots drôles des enfants et les premières fois,
// avec la date. L'accueil les ressort le même jour, un an après. Du texte
// seulement : les photos ont leur place dans une vraie photothèque.
//
// Droits : toute la famille lit et ajoute ; l'auteur ou un parent corrige.
package souvenirs

import (
	"context"
	"database/sql"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/texte"
)

// Module : le module « Souvenirs ».
type Module struct{ a *appli.App }

const mod = "souvenirs"

const (
	souvenirsMax = 5000 // par famille
	texteMax     = 600
	parPage      = 100
	formatJour   = "2006-01-02"
)

// genre : une sorte de souvenir.
type genre struct{ Cle, Emoji, Nom string }

var genres = []genre{{"mot", "💬", "Mot drôle"}, {"premiere", "🌟", "Première fois"}, {"moment", "💛", "Bon moment"}}

func unGenre(cle string) genre {
	if i := slices.IndexFunc(genres, func(g genre) bool { return g.Cle == cle }); i >= 0 {
		return genres[i]
	}
	return genres[len(genres)-1]
}

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /souvenirs", mod, appli.Membre, m.liste)
	a.Route("GET /souvenirs/imprimer", mod, appli.Membre, m.imprimer)
	a.Route("GET /souvenirs/nouveau", mod, appli.Membre, m.formulaire)
	a.Route("POST /souvenirs", mod, appli.Membre, m.enregistrer)
	a.Route("GET /souvenirs/{id}", mod, appli.Membre, m.formulaire)
	a.Route("POST /souvenirs/{id}", mod, appli.Membre, m.enregistrer)
	a.Route("POST /souvenirs/{id}/supprimer", mod, appli.Membre, m.supprimer)
	a.AjouterResume(mod, m.resume)
	a.AjouterBloc(appli.BlocAccueil{Module: mod, Ordre: 9, Rendre: m.blocAccueil})
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "💭", Texte: "Un souvenir", URL: "/souvenirs/nouveau"})
}

func modifiable(x donnees.Souvenir, c *appli.Contexte) bool {
	return c.EstParent() || x.CreePar.Valid && x.CreePar.Int64 == c.Membre.ID
}

// ligne : un souvenir de la liste.
type ligne struct {
	donnees.Souvenir
	Emoji, Date string
	Qui, Age    string // « Léa », « 3 ans »
	IlYA        string // « Il y a 2 ans » (accueil)
	Annee       string // titre au-dessus du souvenir : le premier de son année
	Modifiable  bool
}

// titrerAnnees : l'année au-dessus du premier souvenir de chacune (rien si
// tous sont de la même année).
func titrerAnnees(l []ligne) {
	if len(l) == 0 || l[0].Jour[:4] == l[len(l)-1].Jour[:4] {
		return
	}
	for i := range l {
		if i == 0 || l[i].Jour[:4] != l[i-1].Jour[:4] {
			l[i].Annee = l[i].Jour[:4]
		}
	}
}

func lignes(l []donnees.Souvenir, membres []donnees.Membre, c *appli.Contexte) []ligne {
	out := make([]ligne, len(l))
	for i, x := range l {
		j, _ := time.ParseInLocation(formatJour, x.Jour, c.Lieu)
		out[i] = ligne{Souvenir: x, Emoji: unGenre(x.Genre).Emoji, Date: appli.DateLongueAn(j, c.Maintenant()), Modifiable: modifiable(x, c)}
		if k := slices.IndexFunc(membres, func(mb donnees.Membre) bool { return x.MembreID.Valid && mb.ID == x.MembreID.Int64 }); k >= 0 {
			out[i].Qui, out[i].Age = membres[k].Nom, appli.Age(membres[k].Naissance, j)
		} else if x.MembreID.Valid {
			out[i].Qui = "Ancien membre"
		}
	}
	return out
}

type vue struct {
	L        []ligne
	Total    int
	Qui      int64 // 0 : tous
	Nom      string
	Filtres  []donnees.Membre // ceux qui ont des souvenirs
	Suite    int              // nombre à montrer pour voir la suite (0 : tout est là)
	Imprimer bool
}

// lire : les souvenirs demandés (?qui=, ?n=).
func (m *Module) lire(r *http.Request, c *appli.Contexte, tout bool) (vue, error) {
	ctx := r.Context()
	v := vue{Imprimer: tout}
	l, err := m.a.Q.SouvenirsFamille(ctx, c.Famille.ID)
	if err != nil {
		return v, err
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return v, err
	}
	for _, mb := range membres {
		if slices.ContainsFunc(l, func(x donnees.Souvenir) bool { return x.MembreID.Int64 == mb.ID }) {
			v.Filtres = append(v.Filtres, mb)
			if strconv.FormatInt(mb.ID, 10) == r.FormValue("qui") {
				v.Qui, v.Nom = mb.ID, mb.Nom
			}
		}
	}
	if v.Qui != 0 {
		l = slices.DeleteFunc(l, func(x donnees.Souvenir) bool { return x.MembreID.Int64 != v.Qui })
	}
	v.Total = len(l)
	n, _ := strconv.Atoi(r.FormValue("n"))
	if n = max(n, parPage); !tout && n < len(l) {
		l, v.Suite = l[:n], n+parPage
	}
	v.L = lignes(l, membres, c)
	return v, nil
}

func (m *Module) liste(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.lire(r, c, false)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	titrerAnnees(v.L)
	m.a.Afficher(w, r, c, "souvenirs/liste", "Souvenirs", mod, v)
}

func (m *Module) imprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.lire(r, c, true)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	slices.Reverse(v.L) // comme un livre : du plus ancien au plus récent
	titrerAnnees(v.L)
	m.a.Afficher(w, r, c, "souvenirs/imprimer", "Nos souvenirs", mod, v)
}

type formSouvenir struct {
	Nouveau    bool
	X          donnees.Souvenir
	Genres     []genre
	Membres    []donnees.Membre
	Ancien     int64 // celui du souvenir, s'il a quitté la famille (0 : non)
	Aujourdhui string
	TexteMax   int
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	auj := c.Maintenant().Format(formatJour)
	f := formSouvenir{Nouveau: r.PathValue("id") == "", Genres: genres, Aujourdhui: auj, TexteMax: texteMax}
	if f.Nouveau {
		f.X = donnees.Souvenir{Genre: genres[0].Cle, Jour: auj}
	} else {
		var ok bool
		if f.X, ok = m.un(w, r, c); !ok {
			return
		}
	}
	var err error
	if f.Membres, err = m.a.Membres(r.Context(), c); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if f.X.MembreID.Valid && !present(f.Membres, f.X.MembreID.Int64) {
		f.Ancien = f.X.MembreID.Int64
	}
	m.a.Afficher(w, r, c, "souvenirs/formulaire", "Un souvenir", mod, f)
}

func present(membres []donnees.Membre, id int64) bool {
	return slices.ContainsFunc(membres, func(mb donnees.Membre) bool { return mb.ID == id })
}

// un : le souvenir {id}, que ce membre peut corriger.
func (m *Module) un(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Souvenir, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.SouvenirParID(r.Context(), donnees.SouvenirParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce souvenir n'existe plus.")
		return x, false
	}
	if !modifiable(x, c) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul son auteur ou un parent peut le changer.")
		return x, false
	}
	return x, true
}

func (m *Module) enregistrer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	var ancien donnees.Souvenir
	if r.PathValue("id") != "" {
		var ok bool
		if ancien, ok = m.un(w, r, c); !ok {
			return
		}
	}
	x := donnees.Souvenir{Genre: r.PostFormValue("genre"), Texte: strings.TrimSpace(r.PostFormValue("texte")), Jour: r.PostFormValue("jour")}
	if n := utf8.RuneCountInString(x.Texte); n < 1 || n > texteMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Écrivez le souvenir (600 caractères au plus).")
		return
	}
	if d, err := time.Parse(formatJour, x.Jour); err != nil || d.Year() < 1900 || x.Jour > c.Maintenant().Format(formatJour) {
		m.a.Echec(w, r, http.StatusBadRequest, "Date invalide.")
		return
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	qui, _ := strconv.ParseInt(r.PostFormValue("membre"), 10, 64)
	x.MembreID = sql.NullInt64{Int64: qui, Valid: qui > 0}
	// Un membre parti reste accepté sur ses souvenirs (« Ancien membre »).
	if unGenre(x.Genre).Cle != x.Genre || x.MembreID.Valid && x.MembreID != ancien.MembreID && !present(membres, qui) {
		m.a.Echec(w, r, http.StatusBadRequest, "Choix invalide : rechargez la page.")
		return
	}
	if ancien.ID != 0 {
		err = m.a.Q.ModifierSouvenir(ctx, donnees.ModifierSouvenirParams{MembreID: x.MembreID, Genre: x.Genre, Texte: x.Texte, Jour: x.Jour, ID: ancien.ID, FamilleID: c.Famille.ID})
	} else {
		var n int64
		if n, err = m.a.Q.CompterSouvenirs(ctx, c.Famille.ID); err == nil && n >= souvenirsMax {
			m.a.Echec(w, r, http.StatusBadRequest, "5 000 souvenirs au plus.")
			return
		}
		if err == nil {
			err = m.a.Q.CreerSouvenir(ctx, donnees.CreerSouvenirParams{FamilleID: c.Famille.ID, MembreID: x.MembreID, Genre: x.Genre, Texte: x.Texte, Jour: x.Jour,
				CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix()})
		}
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Souvenir gardé 💭")
	m.a.Rediriger(w, r, "/souvenirs")
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.un(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerSouvenir(r.Context(), donnees.SupprimerSouvenirParams{ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Souvenir supprimé")
	m.a.Rediriger(w, r, "/souvenirs")
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	n, err := m.a.Q.CompterSouvenirs(ctx, c.Famille.ID)
	if err != nil {
		return appli.Resume{}
	}
	if n == 0 {
		return appli.Resume{Info: "Mots drôles, premières fois", Vide: true}
	}
	return appli.Resume{Info: appli.Pluriel(n, "souvenir", "souvenirs")}
}

// memeJour : la fin des dates à ressortir ce jour-là (« -12-22 »). Un
// souvenir du 29 février ressort le 28 les années sans 29, comme un anniversaire.
func memeJour(auj time.Time) (jour, aussi string) {
	jour = auj.Format("-01-02")
	if jour == "-02-28" && auj.AddDate(0, 0, 1).Month() == time.March {
		return jour, "-02-29"
	}
	return jour, jour
}

// blocAccueil : le même jour, les années d'avant.
func (m *Module) blocAccueil(ctx context.Context, c *appli.Contexte) (template.HTML, error) {
	auj := c.Maintenant()
	jour, aussi := memeJour(auj)
	l, err := m.a.Q.SouvenirsDuJour(ctx, donnees.SouvenirsDuJourParams{FamilleID: c.Famille.ID, MoisJour: jour, Aussi: aussi, Jour: auj.Format(formatJour)})
	if err != nil || len(l) == 0 {
		return "", err
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return "", err
	}
	v := lignes(l, membres, c)
	for i := range v {
		an, _ := strconv.Atoi(v[i].Jour[:4])
		v[i].IlYA = "Il y a " + appli.Pluriel(auj.Year()-an, "an", "ans")
	}
	return m.a.RendreBloc("souvenirs/liste", "accueil-souvenirs", c, v)
}

func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.SouvenirsFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	l = slices.DeleteFunc(l, func(x donnees.Souvenir) bool { return !texte.Contient(x.Texte, q) })
	membres, err := m.a.Membres(ctx, c)
	var out []appli.Resultat
	for _, x := range lignes(l, membres, c) {
		r := appli.Resultat{Emoji: x.Emoji, Titre: x.Texte, Detail: x.Date, URL: "/souvenirs"}
		if t := []rune(x.Texte); len(t) > 90 {
			r.Titre = string(t[:90]) + "…"
		}
		if x.Modifiable {
			r.URL += "/" + strconv.FormatInt(x.ID, 10)
		}
		out = append(out, r)
	}
	return out, err
}
