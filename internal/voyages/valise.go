// SPDX-License-Identifier: GPL-3.0-or-later

package voyages

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/texte"
)

// La valise : ce qu'il faut emporter, pour tout le monde (papiers, clés…) ou
// pour un voyageur. Toute la famille ajoute, coche et retire.

const (
	affairesMax = 400 // par voyage
	affaireMax  = 60
	lignesMax   = 40 // ajoutées d'un coup
)

// modele : une liste toute prête, ajoutée d'un toucher.
type modele struct {
	Cle, Nom string
	Affaires []string
}

var modeles = []modele{
	{"base", "👕 L'essentiel", []string{"Vêtements", "Sous-vêtements", "Chaussettes", "Pyjama", "Brosse à dents", "Affaires de toilette", "Chargeur"}},
	{"papiers", "🛂 Papiers", []string{"Papiers d'identité", "Billets et réservations", "Carte bancaire", "Trousse à pharmacie", "Clés"}},
	{"plage", "🏖️ Plage", []string{"Maillot de bain", "Serviette de plage", "Crème solaire", "Lunettes de soleil", "Chapeau", "Sandales"}},
	{"neige", "🎿 Neige", []string{"Combinaison", "Gants", "Bonnet", "Chaussettes chaudes", "Masque", "Crème solaire"}},
	{"bebe", "👶 Bébé", []string{"Couches", "Lingettes", "Doudou", "Biberons", "Poussette", "Carnet de santé"}},
}

// partValise : les affaires d'un voyageur (Membre nil : pour tout le monde).
type partValise struct {
	Membre   *donnees.Membre
	Affaires []donnees.VoyageAffaire
	Reste    int
}

// valise : pour tous, puis chaque voyageur (même sans rien encore).
func (m *Module) valise(ctx context.Context, voyage int64, voyageurs []*donnees.Membre) ([]partValise, error) {
	l, err := m.a.Q.ValiseVoyage(ctx, voyage)
	if err != nil {
		return nil, err
	}
	out := []partValise{{}}
	for _, mb := range voyageurs {
		out = append(out, partValise{Membre: mb})
	}
	for _, x := range l {
		i := 0 // plus du voyage : montré avec les affaires de tous, rien n'est perdu
		if x.MembreID.Valid {
			i = max(0, slices.IndexFunc(out, func(p partValise) bool { return p.Membre != nil && p.Membre.ID == x.MembreID.Int64 }))
		}
		out[i].Affaires = append(out[i].Affaires, x)
		if x.Pret == 0 {
			out[i].Reste++
		}
	}
	return out, nil
}

// remplirValise : une ou plusieurs affaires (une par ligne), une liste toute
// prête, ou les deux (même formulaire : le texte écrit n'est pas perdu). Ce
// qui y est déjà n'est pas ajouté deux fois.
func (m *Module) remplirValise(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	v, ok := m.voyage(w, r, c)
	if !ok {
		return
	}
	if s := r.PostFormValue("reprendre"); s != "" {
		m.reprendreValise(w, r, c, v, s)
		return
	}
	var pour sql.NullInt64
	if id, _ := strconv.ParseInt(r.PostFormValue("membre"), 10, 64); id > 0 {
		l, err := m.a.Q.VoyageursFamille(ctx, c.Famille.ID)
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		if !slices.Contains(l, donnees.Voyageur{VoyageID: v.ID, MembreID: id}) {
			m.a.Echec(w, r, http.StatusBadRequest, "Cette personne ne part pas.")
			return
		}
		pour = sql.NullInt64{Int64: id, Valid: true}
	}
	var lignes []string
	for _, l := range strings.Split(r.PostFormValue("texte"), "\n") {
		if l = strings.Join(strings.Fields(l), " "); l == "" {
			continue
		}
		if utf8.RuneCountInString(l) > affaireMax {
			m.a.Echec(w, r, http.StatusBadRequest, "Une affaire est trop longue (60 caractères).")
			return
		}
		lignes = append(lignes, l)
	}
	cle := r.PostFormValue("modele")
	if len(lignes) == 0 && cle == "" || len(lignes) > lignesMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Écrivez entre 1 et 40 affaires, une par ligne.")
		return
	}
	if cle != "" {
		i := slices.IndexFunc(modeles, func(x modele) bool { return x.Cle == cle })
		if i < 0 {
			m.a.Echec(w, r, http.StatusBadRequest, "Liste inconnue.")
			return
		}
		lignes = append(lignes, modeles[i].Affaires...)
	}
	affaires := make([]donnees.CreerAffaireParams, len(lignes))
	for i, t := range lignes {
		affaires[i] = donnees.CreerAffaireParams{VoyageID: v.ID, MembreID: pour, Texte: t}
	}
	m.ajouterAffaires(w, r, c, v, affaires)
}

// reprendreValise : tout ce qu'il y avait dans la valise d'un autre voyage,
// à recocher. Les affaires de ceux qui ne partent pas cette fois sont sautées.
func (m *Module) reprendreValise(w http.ResponseWriter, r *http.Request, c *appli.Contexte, v donnees.Voyage, id string) {
	ctx := r.Context()
	n, _ := strconv.ParseInt(id, 10, 64)
	autre, err := m.a.Q.VoyageParID(ctx, donnees.VoyageParIDParams{ID: n, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce voyage n'existe plus.")
		return
	}
	l, err := m.a.Q.ValiseVoyage(ctx, autre.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	voyageurs, err := m.a.Q.VoyageursFamille(ctx, c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	var affaires []donnees.CreerAffaireParams
	for _, x := range l {
		if !x.MembreID.Valid || slices.Contains(voyageurs, donnees.Voyageur{VoyageID: v.ID, MembreID: x.MembreID.Int64}) {
			affaires = append(affaires, donnees.CreerAffaireParams{VoyageID: v.ID, MembreID: x.MembreID, Texte: x.Texte})
		}
	}
	m.ajouterAffaires(w, r, c, v, affaires)
}

// ajouterAffaires : sauf ce qui est déjà dans la valise de la même personne.
func (m *Module) ajouterAffaires(w http.ResponseWriter, r *http.Request, c *appli.Contexte, v donnees.Voyage, affaires []donnees.CreerAffaireParams) {
	ctx := r.Context()
	type cle struct {
		pour  sql.NullInt64
		texte string
	}
	n, plein := 0, false
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		n, plein = 0, false
		l, err := q.ValiseVoyage(ctx, v.ID)
		if err != nil {
			return err
		}
		deja := map[cle]bool{}
		for _, x := range l {
			deja[cle{x.MembreID, texte.Plier(x.Texte)}] = true
		}
		for _, x := range affaires {
			k := cle{x.MembreID, texte.Plier(x.Texte)}
			if deja[k] {
				continue
			}
			if len(l)+n >= affairesMax {
				plein = true
				return nil
			}
			deja[k] = true
			if err := q.CreerAffaire(ctx, x); err != nil {
				return err
			}
			n++
		}
		return nil
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	switch {
	case plein:
		m.a.Flash(w, "La valise est pleine (400 affaires au plus)")
	case n == 0:
		m.a.Flash(w, "Tout y était déjà")
	default:
		m.a.Flash(w, appli.Pluriel(n, "affaire ajoutée", "affaires ajoutées")+" ✓")
	}
	m.a.Rediriger(w, r, adresse(v.ID)+"#valise")
}

// affaire : l'affaire {id} d'un voyage de la famille. Répond sinon.
func (m *Module) affaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.VoyageAffaire, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.AffaireValise(r.Context(), donnees.AffaireValiseParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce n'est plus dans la valise.")
		return x, false
	}
	return x, true
}

func (m *Module) cocherAffaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.affaire(w, r, c)
	if !ok {
		return
	}
	pret := int64(0)
	if r.PostFormValue("pret") == "1" {
		pret = 1
	}
	if err := m.a.Q.CocherAffaire(r.Context(), donnees.CocherAffaireParams{Pret: pret, ID: x.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.repondreValise(w, r, c, x.VoyageID)
}

func (m *Module) supprimerAffaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.affaire(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerAffaire(r.Context(), x.ID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Toute la famille fait la valise, enfants compris : une affaire retirée
	// par erreur se remet d'un geste.
	famille := c.Famille.ID
	m.a.NotifierAnnulable(w, c, mod, "« "+x.Texte+" » retiré", func(ctx context.Context) error {
		// Voyage supprimé entre-temps : rien à remettre.
		if _, err := m.a.Q.VoyageParID(ctx, donnees.VoyageParIDParams{ID: x.VoyageID, FamilleID: famille}); errors.Is(err, sql.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		return m.a.Q.RemettreAffaire(ctx, donnees.RemettreAffaireParams{VoyageID: x.VoyageID, MembreID: x.MembreID, Texte: x.Texte, Pret: x.Pret})
	})
	m.repondreValise(w, r, c, x.VoyageID)
}

// repondreValise : la valise seule (la page ne saute pas en haut à chaque
// case cochée), ou la page entière sans htmx.
func (m *Module) repondreValise(w http.ResponseWriter, r *http.Request, c *appli.Contexte, voyage int64) {
	m.a.Publier(c, mod, "")
	if !appli.EstFragment(r) {
		m.a.Rediriger(w, r, adresse(voyage)+"#valise")
		return
	}
	r.SetPathValue("id", strconv.FormatInt(voyage, 10))
	m.fiche(w, r, c)
}
