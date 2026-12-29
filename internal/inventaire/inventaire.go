// SPDX-License-Identifier: GPL-3.0-or-later

// Package inventaire : ce que contient la maison, pour l'assurance. Après un
// vol, un incendie ou un dégât des eaux, on a la liste, les photos et les
// numéros de série sous la main. Une page se lit pièce par pièce et
// s'imprime.
//
// Droits : les parents seulement (la liste des objets de valeur ne circule
// pas). Une photo par objet, plus des documents joints (facture, notice).
package inventaire

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/donnees"
	"familycocon/internal/photo"
	"familycocon/internal/texte"
)

// Module : le module « Inventaire ».
type Module struct{ a *appli.App }

const mod = "inventaire"

const (
	objetsMax  = 1000 // par famille
	nomMax     = 80
	pieceMax   = 40
	marqueMax  = 80
	serieMax   = 80
	noteMax    = 500
	photoCote  = 900 // pixels : assez pour reconnaître l'objet et lire une étiquette
	formatJour = "2006-01-02"
)

// piecesProposees : pour ne pas tout taper.
var piecesProposees = []string{"Salon", "Cuisine", "Chambre", "Chambre des enfants", "Bureau", "Salle de bain", "Garage", "Cave", "Grenier", "Jardin"}

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /inventaire", mod, appli.Parent, m.liste)
	a.Route("GET /inventaire/imprimer", mod, appli.Parent, m.imprimer)
	a.Route("GET /inventaire/reprendre", mod, appli.Parent, m.pageReprendre)
	a.Route("POST /inventaire/reprendre", mod, appli.Parent, m.reprendre)
	a.Route("GET /inventaire/nouveau", mod, appli.Parent, m.nouveau)
	a.Route("POST /inventaire", mod, appli.Parent, m.enregistrer)
	a.Route("GET /inventaire/{id}", mod, appli.Parent, m.fiche)
	a.Route("POST /inventaire/{id}", mod, appli.Parent, m.enregistrer)
	a.Route("POST /inventaire/{id}/supprimer", mod, appli.Parent, m.supprimer)
	a.Route("GET /inventaire/{id}/photo", mod, appli.Parent, m.voirPhoto)
	a.Route("POST /inventaire/{id}/photo", mod, appli.Parent, m.ajouterPhoto)
	a.Route("POST /inventaire/{id}/photo/retirer", mod, appli.Parent, m.retirerPhoto)
	a.AjouterResume(mod, m.resume)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterJoints(mod, func(ctx context.Context, c *appli.Contexte, id int64) (bool, bool) {
		if !c.Voit(mod) || !c.EstParent() {
			return false, false
		}
		_, err := a.Q.InventaireParID(ctx, donnees.InventaireParIDParams{ID: id, FamilleID: c.Famille.ID})
		return err == nil, err == nil
	})
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🏷️", Texte: "Un objet de valeur", URL: "/inventaire/nouveau", Parents: true})
}

func adresse(id int64) string { return "/inventaire/" + strconv.FormatInt(id, 10) }

// piece : une pièce et ce qu'elle contient.
type piece struct {
	Nom    string
	Objets []donnees.Inventaire
	Valeur int64
}

type vueListe struct {
	Pieces     []piece
	Nombre     int
	Valeur     int64
	SansPhoto  int
	SansValeur int
	Garanties  int    // achats sous garantie à reprendre
	Jour       string // page à imprimer
}

func (m *Module) lire(ctx context.Context, c *appli.Contexte) (vueListe, error) {
	l, err := m.a.Q.InventaireFamille(ctx, c.Famille.ID)
	v := vueListe{Nombre: len(l)}
	for i, x := range l { // triés par pièce
		if i == 0 || texte.Plier(l[i-1].Piece) != texte.Plier(x.Piece) {
			v.Pieces = append(v.Pieces, piece{Nom: x.Piece})
		}
		p := &v.Pieces[len(v.Pieces)-1]
		p.Objets = append(p.Objets, x)
		p.Valeur += x.Valeur
		v.Valeur += x.Valeur
		if x.Photo == "" {
			v.SansPhoto++
		}
		if x.Valeur == 0 {
			v.SansValeur++
		}
	}
	return v, err
}

func (m *Module) liste(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.lire(r.Context(), c)
	if err == nil && c.Voit("garanties") {
		var g []donnees.Garantie
		g, err = m.a.Q.GarantiesSansInventaire(r.Context(), c.Famille.ID)
		v.Garanties = len(g)
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "inventaire/liste", "Inventaire", mod, v)
}

func (m *Module) imprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.lire(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	for _, p := range v.Pieces { // « 2025-11-02 » → « 02/11/2025 »
		for i, x := range p.Objets {
			if d, err := time.Parse(formatJour, x.Achat); err == nil {
				p.Objets[i].Achat = d.Format("02/01/2006")
			}
		}
	}
	v.Jour = appli.Minuscule(appli.DateLongue(c.Maintenant())) + " " + strconv.Itoa(c.Maintenant().Year())
	m.a.Afficher(w, r, c, "inventaire/imprimer", "Inventaire de la maison", mod, v)
}

type vueFiche struct {
	Nouveau                                      bool
	X                                            donnees.Inventaire
	Valeur                                       string
	Pieces                                       []string
	Garantie                                     bool // repris d'un achat sous garantie, encore là
	Joints                                       appli.VueJoints
	NomMax, PieceMax, MarqueMax, SerieMax, NotMx int
}

func (m *Module) vueFiche(ctx context.Context, c *appli.Contexte, x donnees.Inventaire) (vueFiche, error) {
	v := vueFiche{Nouveau: x.ID == 0, X: x, NomMax: nomMax, PieceMax: pieceMax, MarqueMax: marqueMax, SerieMax: serieMax, NotMx: noteMax,
		Garantie: x.GarantieID.Valid && c.Voit("garanties")}
	if x.Valeur > 0 {
		v.Valeur = budget.MontantSaisie(x.Valeur)
	}
	l, err := m.a.Q.InventaireFamille(ctx, c.Famille.ID)
	for _, o := range l {
		if !slices.Contains(v.Pieces, o.Piece) {
			v.Pieces = append(v.Pieces, o.Piece)
		}
	}
	for _, p := range piecesProposees {
		if !slices.ContainsFunc(v.Pieces, func(s string) bool { return texte.Plier(s) == texte.Plier(p) }) {
			v.Pieces = append(v.Pieces, p)
		}
	}
	return v, err
}

func (m *Module) nouveau(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p := propre(r.FormValue("piece"))
	if trop(p, pieceMax) {
		p = ""
	}
	v, err := m.vueFiche(r.Context(), c, donnees.Inventaire{Piece: p})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "inventaire/fiche", "Un objet", mod, v)
}

func (m *Module) un(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Inventaire, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.InventaireParID(r.Context(), donnees.InventaireParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Cet objet n'est plus dans l'inventaire.")
		return x, false
	}
	return x, true
}

func (m *Module) fiche(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.un(w, r, c)
	if !ok {
		return
	}
	v, err := m.vueFiche(r.Context(), c, x)
	if err == nil {
		v.Joints, err = m.a.Joints(r.Context(), c, mod, x.ID, true, adresse(x.ID))
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "inventaire/fiche", x.Nom, mod, v)
}

func propre(s string) string { return strings.Join(strings.Fields(s), " ") }

func trop(s string, max int) bool { return utf8.RuneCountInString(s) > max }

func (m *Module) enregistrer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x := donnees.Inventaire{Nom: propre(r.PostFormValue("nom")), Piece: propre(r.PostFormValue("piece")), Marque: propre(r.PostFormValue("marque")),
		Serie: propre(r.PostFormValue("serie")), Achat: r.PostFormValue("achat"), Note: strings.TrimSpace(r.PostFormValue("note"))}
	if x.Nom == "" || x.Piece == "" {
		m.a.Echec(w, r, http.StatusBadRequest, "Dites quel objet, et dans quelle pièce.")
		return
	}
	if trop(x.Nom, nomMax) || trop(x.Piece, pieceMax) || trop(x.Marque, marqueMax) || trop(x.Serie, serieMax) || trop(x.Note, noteMax) {
		m.a.Echec(w, r, http.StatusBadRequest, "Un texte est trop long.")
		return
	}
	if d, err := time.Parse(formatJour, x.Achat); x.Achat != "" && (err != nil || d.Year() < 1900 || x.Achat > c.Maintenant().Format(formatJour)) {
		m.a.Echec(w, r, http.StatusBadRequest, "Date d'achat invalide.")
		return
	}
	var err error
	if v := strings.TrimSpace(r.PostFormValue("valeur")); v != "" {
		if x.Valeur, err = budget.LireMontantOuZero(v); err != nil {
			m.a.Echec(w, r, http.StatusBadRequest, err.Error())
			return
		}
	}
	nouvel := r.PathValue("id") == ""
	if nouvel {
		t, errT := m.a.Q.TotalInventaire(ctx, c.Famille.ID)
		if errT == nil && t.Nombre >= objetsMax {
			m.a.Echec(w, r, http.StatusBadRequest, "1 000 objets au plus.")
			return
		}
		if err = errT; err == nil {
			x.ID, err = m.a.Q.CreerInventaire(ctx, donnees.CreerInventaireParams{FamilleID: c.Famille.ID, Nom: x.Nom, Piece: x.Piece, Marque: x.Marque, Serie: x.Serie,
				Valeur: x.Valeur, Achat: x.Achat, Note: x.Note, CreeLe: time.Now().Unix()})
		}
	} else {
		ancien, ok := m.un(w, r, c)
		if !ok {
			return
		}
		x.ID = ancien.ID
		err = m.a.Q.ModifierInventaire(ctx, donnees.ModifierInventaireParams{Nom: x.Nom, Piece: x.Piece, Marque: x.Marque, Serie: x.Serie, Valeur: x.Valeur,
			Achat: x.Achat, Note: x.Note, ID: x.ID, FamilleID: c.Famille.ID})
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	switch {
	case r.PostFormValue("suite") == "autre":
		m.a.Flash(w, x.Nom+" : ajouté ✓")
		m.a.Rediriger(w, r, "/inventaire/nouveau?piece="+url.QueryEscape(x.Piece))
	case nouvel:
		m.a.Flash(w, x.Nom+" : ajouté ✓ Une photo ?")
		m.a.Rediriger(w, r, adresse(x.ID))
	default:
		m.a.Flash(w, x.Nom+" : enregistré ✓")
		m.a.Rediriger(w, r, "/inventaire")
	}
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.un(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerInventaire(r.Context(), donnees.SupprimerInventaireParams{ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.effacerPhoto(c.Famille.ID, x.Photo)
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Nom+" : enlevé de l'inventaire")
	m.a.Rediriger(w, r, "/inventaire")
}

func (m *Module) voirPhoto(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.un(w, r, c)
	if !ok {
		return
	}
	if x.Photo == "" {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(photo.Chemin(m.a.DossierPieces(), c.Famille.ID, x.Photo))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "image/jpeg")
	appli.EnvoiLong(w)
	_, _ = io.Copy(w, f)
}

// ajouterPhoto : POST d'une photo (corps brut, réduite par le navigateur) ;
// elle remplace l'ancienne.
func (m *Module) ajouterPhoto(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.un(w, r, c)
	if !ok {
		return
	}
	corps, err := io.ReadAll(r.Body) // borné par le serveur (1 Mio)
	if err != nil {
		m.a.Echec(w, r, http.StatusRequestEntityTooLarge, "Photo trop lourde.")
		return
	}
	jpeg, err := photo.PreparerCote(corps, photoCote)
	if errors.Is(err, photo.ErrPhoto) || errors.Is(err, photo.ErrTropGrande) {
		m.a.Echec(w, r, http.StatusBadRequest, "Photo illisible ou trop grande (JPEG ou PNG).")
		return
	}
	nom := ""
	if err == nil {
		nom, err = photo.Ranger(m.a.DossierPieces(), c.Famille.ID, jpeg)
	}
	if err == nil {
		if err = m.changerPhoto(r.Context(), x, nom); err != nil {
			m.effacerPhoto(c.Famille.ID, nom)
		}
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Photo ajoutée 📷")
	m.a.Rediriger(w, r, adresse(x.ID))
}

func (m *Module) retirerPhoto(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.un(w, r, c)
	if !ok {
		return
	}
	if err := m.changerPhoto(r.Context(), x, ""); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Photo retirée")
	m.a.Rediriger(w, r, adresse(x.ID))
}

// changerPhoto : note le nouveau fichier (« » : aucun), puis efface l'ancien.
func (m *Module) changerPhoto(ctx context.Context, x donnees.Inventaire, nom string) error {
	if err := m.a.Q.PhotoInventaire(ctx, donnees.PhotoInventaireParams{Photo: nom, ID: x.ID, FamilleID: x.FamilleID}); err != nil {
		return err
	}
	m.effacerPhoto(x.FamilleID, x.Photo)
	return nil
}

func (m *Module) effacerPhoto(famille int64, nom string) {
	if nom == "" {
		return
	}
	if err := photo.Effacer(m.a.DossierPieces(), famille, nom); err != nil {
		m.a.Journal.Warn("photo de l'inventaire non effacée", "fichier", nom, "erreur", err)
	}
}

// pageReprendre : les achats sous garantie, pas encore dans l'inventaire.
func (m *Module) pageReprendre(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	if !c.Voit("garanties") {
		m.a.Rediriger(w, r, "/inventaire")
		return
	}
	l, err := m.a.Q.GarantiesSansInventaire(r.Context(), c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v, err := m.vueFiche(r.Context(), c, donnees.Inventaire{})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "inventaire/reprendre", "Reprendre des achats", mod, struct {
		L        []donnees.Garantie
		Pieces   []string
		PieceMax int
	}{l, v.Pieces, pieceMax})
}

// reprendre : POST (g_<id>=1, piece_<id>=Salon).
func (m *Module) reprendre(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	if !c.Voit("garanties") {
		m.a.Echec(w, r, http.StatusNotFound, "Le module Garanties est masqué.")
		return
	}
	n, msg := 0, ""
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.GarantiesSansInventaire(ctx, c.Famille.ID)
		if err != nil {
			return err
		}
		t, err := q.TotalInventaire(ctx, c.Famille.ID)
		if err != nil {
			return err
		}
		for _, g := range l {
			cle := strconv.FormatInt(g.ID, 10)
			if r.PostFormValue("g_"+cle) != "1" {
				continue
			}
			p := propre(r.PostFormValue("piece_" + cle))
			if p == "" {
				p = "Maison"
			}
			if trop(p, pieceMax) || t.Nombre+int64(n) >= objetsMax {
				msg = "Pièce trop longue, ou plus de 1 000 objets."
				return errors.New(msg)
			}
			if _, err := q.CreerInventaire(ctx, donnees.CreerInventaireParams{FamilleID: c.Famille.ID, Nom: g.Nom, Piece: p, Marque: g.Marque, Valeur: g.Prix,
				Achat: g.Achat, GarantieID: sql.NullInt64{Int64: g.ID, Valid: true}, CreeLe: time.Now().Unix()}); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	switch {
	case msg != "":
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	case err != nil:
		m.a.ErreurInterne(w, r, err)
		return
	case n == 0:
		m.a.Echec(w, r, http.StatusBadRequest, "Cochez au moins un achat.")
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, appli.Pluriel(n, "objet repris", "objets repris")+" ✓")
	m.a.Rediriger(w, r, "/inventaire")
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	t, err := m.a.Q.TotalInventaire(ctx, c.Famille.ID)
	if err != nil {
		return appli.Resume{}
	}
	if t.Nombre == 0 {
		return appli.Resume{Info: "Pour l'assurance", Vide: true}
	}
	return appli.Resume{Info: appli.Pluriel(t.Nombre, "objet", "objets")}
}

func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	if !c.EstParent() {
		return nil, nil
	}
	l, err := m.a.Q.InventaireFamille(ctx, c.Famille.ID)
	var out []appli.Resultat
	for _, x := range l {
		if texte.Contient(x.Nom+" "+x.Marque+" "+x.Serie+" "+x.Piece, q) {
			out = append(out, appli.Resultat{Emoji: "🏷️", Titre: x.Nom, Detail: x.Piece, URL: adresse(x.ID)})
		}
	}
	return out, err
}
