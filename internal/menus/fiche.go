// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"

	"familycocon/internal/allergies"
	"familycocon/internal/appli"
	"familycocon/internal/dehors"
	"familycocon/internal/donnees"
	"familycocon/internal/photo"
	"familycocon/internal/repetition"
)

// Fiche d'une recette : photo, nombre de personnes (les quantités
// s'adaptent), ingrédients, étapes, et « Prévoir ce plat ».

func adresseRecette(cle string) string { return "/menus/recettes/voir?cle=" + url.QueryEscape(cle) }

type vueFiche struct {
	R       donnees.Recette
	Lignes  []string // ingrédients, pour « Pour » personnes
	Pour    int64    // 0 : la recette ne dit pas pour combien
	Adapte  bool     // quantités changées
	Moins   int64    // boutons − et + (0 : pas de bouton)
	Plus    int64
	Duree   string
	Alertes []allergies.Alerte
	Site    string // « www.exemple.fr » (recette reprise d'un site)
	// « Prévoir ce plat » : le premier repas encore libre, proposé par défaut.
	Jour, Moment, Min string
}

// duree : 95 → « 1 h 35 », 40 → « 40 min ».
func duree(minutes int64) string {
	switch {
	case minutes <= 0:
		return ""
	case minutes < 60:
		return strconv.FormatInt(minutes, 10) + " min"
	case minutes%60 == 0:
		return strconv.FormatInt(minutes/60, 10) + " h"
	}
	s := strconv.FormatInt(minutes%60, 10)
	if len(s) == 1 {
		s = "0" + s
	}
	return strconv.FormatInt(minutes/60, 10) + " h " + s
}

// recette : celle de l'adresse (?cle=…) ou du formulaire.
func (m *Module) recette(r *http.Request, c *appli.Contexte) (donnees.Recette, bool) {
	cle := r.URL.Query().Get("cle")
	if cle == "" {
		cle = r.PostFormValue("cle")
	}
	rec, err := m.a.Q.RecetteParCle(r.Context(), donnees.RecetteParCleParams{FamilleID: c.Famille.ID, Cle: cle})
	return rec, err == nil
}

func (m *Module) voirRecette(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	rec, ok := m.recette(r, c)
	if !ok {
		m.a.PageErreur(w, r, c, http.StatusNotFound, "Recette introuvable", "Cette recette n'existe plus.")
		return
	}
	v := vueFiche{R: rec, Pour: rec.Personnes, Duree: duree(rec.Minutes), Min: repetition.CleJour(c.Maintenant())}
	if rec.Personnes > 0 {
		if n, ok := lirePersonnes(r.URL.Query().Get("pour")); ok && n > 0 {
			v.Pour = n
		}
		v.Moins = v.Pour - 1
		if v.Pour < personnesMax {
			v.Plus = v.Pour + 1
		}
	}
	v.Adapte = v.Pour != rec.Personnes
	v.Lignes = lignes(adapter(rec.Ingredients, rec.Personnes, v.Pour))
	if rec.Source != "" {
		v.Site = dehors.Hote(rec.Source)
	}
	v.Alertes = allergies.Chercher(m.allergiques(r.Context(), c), rec.Nom, avecEntiers(rec.Ingredients, rec.Preparation))
	v.Jour, v.Moment = m.premierLibre(r, c)
	m.a.Afficher(w, r, c, "menus/fiche", rec.Nom, mod, v)
}

// voirPhoto : l'image (comme celles des notes, jamais gardée par le
// navigateur).
func (m *Module) voirPhoto(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	rec, ok := m.recette(r, c)
	if !ok || rec.Photo == "" {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(photo.Chemin(m.a.DossierPieces(), c.Famille.ID, rec.Photo))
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
	rec, ok := m.recette(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Recette introuvable.")
		return
	}
	corps, err := io.ReadAll(r.Body) // borné par le serveur (1 Mio)
	if err != nil {
		m.a.Echec(w, r, http.StatusRequestEntityTooLarge, "Photo trop lourde.")
		return
	}
	switch err := m.poserPhoto(r.Context(), c.Famille.ID, rec.Cle, corps); {
	case errors.Is(err, photo.ErrPhoto) || errors.Is(err, photo.ErrTropGrande):
		m.a.Echec(w, r, http.StatusBadRequest, "Photo illisible ou trop grande (JPEG ou PNG).")
		return
	case err != nil:
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Flash(w, "Photo ajoutée 📷")
	m.a.Rediriger(w, r, adresseRecette(rec.Cle))
}

func (m *Module) retirerPhoto(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	rec, ok := m.recette(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Recette introuvable.")
		return
	}
	if err := m.changerPhoto(r.Context(), c.Famille.ID, rec.Cle, ""); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Flash(w, "Photo retirée")
	m.a.Rediriger(w, r, adresseRecette(rec.Cle))
}
