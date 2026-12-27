// SPDX-License-Identifier: GPL-3.0-or-later

package reserves

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/donnees"
	"familycocon/internal/fidelite"
)

// Ranger les courses : les produits pris d'une liste passent dans les
// réserves d'un toucher. L'endroit choisi pour un produit est retenu pour la
// fois d'après, comme le nom d'un code-barres scanné.
//
// Un produit rangé reste sur la liste, marqué (produits.range_le) : il n'est
// plus proposé ici, et peut encore passer au budget.

const (
	memoiresMax = 1000 // par famille (les plus anciennes sont oubliées)
	rangerMax   = 150  // produits montrés d'un coup
)

// lieuDuRayon : où va un produit, à défaut de souvenir. Les rayons absents
// (fruits, pain, hygiène…) ne sont pas cochés d'office.
var lieuDuRayon = map[string]string{
	"frais": "frigo", "boucherie": "frigo", "surgeles": "congelateur",
	"epicerie": "placard", "petitdej": "placard", "boissons": "placard",
}

func cleNom(nom string) string   { return "nom:" + courses.Cle(nom) }
func cleCode(code string) string { return "code:" + code }

// lireCode : un code-barres de produit (EAN-8, UPC-A, EAN-13, GTIN-14). Le
// même produit est lu avec 12 ou 13 chiffres selon le téléphone.
func lireCode(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if strings.Trim(s, "0123456789") != "" {
		return "", false
	}
	switch len(s) {
	case 8, 13, 14:
		return s, true
	case 12:
		return "0" + s, true
	}
	return "", false
}

// aRanger : un produit pris, avec l'endroit proposé.
type aRanger struct {
	donnees.Produit
	Lieu  string
	Garde bool // coché d'office
}

type vueRanger struct {
	Liste    donnees.Liste
	Produits []aRanger
	Lieux    []lieu
}

// liste : la liste de courses demandée. Répond si elle n'est pas là.
func (m *Module) liste(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Liste, bool) {
	id, _ := strconv.ParseInt(r.FormValue("liste"), 10, 64)
	x, err := m.a.Q.ListeParID(r.Context(), donnees.ListeParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil || !c.Voit("courses") {
		m.a.Echec(w, r, http.StatusNotFound, "Cette liste de courses n'existe plus.")
		return x, false
	}
	return x, true
}

func (m *Module) pageRanger(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	l, ok := m.liste(w, r, c)
	if !ok {
		return
	}
	produits, err := m.a.Q.ProduitsDeListe(ctx, l.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	memoires, err := m.a.Q.MemoiresReserves(ctx, c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	connus := make(map[string]string, len(memoires))
	for _, x := range memoires {
		connus[x.Cle] = x.Lieu
	}
	v := vueRanger{Liste: l, Lieux: lieux}
	for _, p := range produits {
		if p.Pris == 0 || p.RangeLe != 0 || len(v.Produits) == rangerMax {
			continue
		}
		x := aRanger{Produit: p, Lieu: cmp.Or(connus[cleNom(p.Nom)], lieuDuRayon[p.Rayon])}
		x.Garde = x.Lieu != ""
		x.Lieu = cmp.Or(x.Lieu, "placard")
		v.Produits = append(v.Produits, x)
	}
	m.a.Afficher(w, r, c, "reserves/ranger", "Ranger les courses", mod, v)
}

var errPlein = errors.New("réserves pleines")

// ranger : « vu » : les produits montrés ; « p » : ceux à mettre en réserve
// (lieu_<id>, limite_<id>). Les autres sont juste marqués : ils ne seront
// plus proposés.
func (m *Module) ranger(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	l, ok := m.liste(w, r, c)
	if !ok {
		return
	}
	vus, gardes := r.PostForm["vu"], r.PostForm["p"]
	if len(vus) > rangerMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Trop de produits d'un coup.")
		return
	}
	n := 0
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		n = 0
		reserves, err := q.ReservesFamille(ctx, c.Famille.ID)
		if err != nil {
			return err
		}
		for _, s := range vus {
			id, _ := strconv.ParseInt(s, 10, 64)
			p, err := q.ProduitParID(ctx, donnees.ProduitParIDParams{ID: id, FamilleID: c.Famille.ID})
			if err != nil {
				continue // retiré de la liste entre-temps
			}
			if k, err := q.RangerProduit(ctx, donnees.RangerProduitParams{Quand: time.Now().Unix(), ID: id, ListeID: l.ID}); err != nil {
				return err
			} else if k == 0 || !slices.Contains(gardes, s) {
				continue // déjà rangé par quelqu'un d'autre, ou pas à garder
			}
			nombre, detail := courses.Compte(p.Quantite)
			x := donnees.Reserve{Nom: p.Nom, Lieu: r.PostForm.Get("lieu_" + s), Nombre: min(nombre, nombreMax), Detail: detail, Limite: r.PostForm.Get("limite_" + s)}
			if !lieuConnu(x.Lieu) || !limiteValide(x.Limite) {
				return errSaisie{p.Nom}
			}
			// « Racheter quand il n'en reste que… » : choisi une fois, retenu.
			if y, err := q.MemoireReserve(ctx, donnees.MemoireReserveParams{FamilleID: c.Famille.ID, Cle: cleNom(x.Nom)}); err == nil {
				x.Seuil = y.Seuil
			}
			if reserves, err = m.poser(ctx, q, c, reserves, x); err != nil {
				return err
			}
			if err := retenir(ctx, q, c, cleNom(x.Nom), x); err != nil {
				return err
			}
			n++
		}
		return q.OublierReserves(ctx, donnees.OublierReservesParams{FamilleID: c.Famille.ID, Garder: memoiresMax})
	})
	var saisie errSaisie
	switch {
	case errors.Is(err, errPlein):
		m.a.Echec(w, r, http.StatusBadRequest, "Il y a déjà 500 produits en réserve : retirez-en d'abord.")
		return
	case errors.As(err, &saisie):
		m.a.Echec(w, r, http.StatusBadRequest, "« "+saisie.nom+" » : endroit ou date invalide.")
		return
	case err != nil:
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Publier(c, "courses", "")
	texte := "Rien à garder ✓"
	if n > 0 {
		texte = appli.Pluriel(n, "produit rangé", "produits rangés") + " 🧊"
	}
	m.a.Flash(w, texte)
	m.a.Rediriger(w, r, fmt.Sprintf("/courses/liste/%d", l.ID))
}

// errSaisie : un produit du formulaire est mal rempli.
type errSaisie struct{ nom string }

func (e errSaisie) Error() string { return "saisie invalide : " + e.nom }

// poser : ajoute x aux réserves, ou au même produit déjà là (même endroit,
// même détail, même date, ni ouvert ni « Congelé le… »). Rend la liste à jour.
func (m *Module) poser(ctx context.Context, q *donnees.Queries, c *appli.Contexte, l []donnees.Reserve, x donnees.Reserve) ([]donnees.Reserve, error) {
	i := slices.IndexFunc(l, func(y donnees.Reserve) bool {
		return y.ID != 0 && courses.Cle(y.Nom) == courses.Cle(x.Nom) && y.Lieu == x.Lieu && y.Detail == x.Detail && y.Limite == x.Limite && y.OuvertLe == "" && y.CongeleLe == ""
	})
	if i >= 0 {
		n, err := q.CompterReserveAutrement(ctx, donnees.CompterReserveAutrementParams{Delta: x.Nombre, ID: l[i].ID, FamilleID: c.Famille.ID})
		if err != nil || n > 0 {
			return l, err
		}
	}
	if len(l) >= reservesMax {
		return l, errPlein
	}
	return append(l, donnees.Reserve{}), q.CreerReserve(ctx, donnees.CreerReserveParams{FamilleID: c.Famille.ID, Nom: x.Nom, Lieu: x.Lieu,
		Nombre: x.Nombre, Detail: x.Detail, Limite: x.Limite, Seuil: x.Seuil, CreeLe: time.Now().Unix()})
}

func retenir(ctx context.Context, q *donnees.Queries, c *appli.Contexte, cle string, x donnees.Reserve) error {
	return q.RetenirReserve(ctx, donnees.RetenirReserveParams{FamilleID: c.Famille.ID, Cle: cle, Nom: x.Nom, Lieu: x.Lieu, Detail: x.Detail, Seuil: x.Seuil, VuLe: time.Now().Unix()})
}

// ---------- Code-barres ----------

// code : GET /reserves/code?code=… : le produit déjà rangé avec ce
// code-barres ({"nom", "lieu", "detail"}), ou {"nom": ""} la première fois.
// D'abord la mémoire de la famille ; un code inconnu n'est cherché sur
// Internet que si l'option est ouverte (voir openfoodfacts.go).
func (m *Module) code(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	var out struct {
		Code   string `json:"code"`
		Nom    string `json:"nom"`
		Lieu   string `json:"lieu"`
		Detail string `json:"detail"`
		Seuil  int64  `json:"seuil"`
		Source string `json:"source"` // « Open Food Facts » : à relire
		Marque string `json:"marque"`
	}
	if code, ok := lireCode(r.URL.Query().Get("code")); ok {
		out.Code = code
		if x, err := m.a.Q.MemoireReserve(r.Context(), donnees.MemoireReserveParams{FamilleID: c.Famille.ID, Cle: cleCode(code)}); err == nil {
			out.Nom, out.Lieu, out.Detail, out.Seuil = x.Nom, x.Lieu, x.Detail, x.Seuil
		} else if m.off != nil {
			p, err := m.off.chercher(r.Context(), code)
			if err != nil {
				m.a.Journal.Warn("réserves : Open Food Facts", "erreur", err)
			} else if p != nil {
				out.Nom, out.Detail, out.Marque, out.Source = p.Nom, p.Detail, p.Marque, "Open Food Facts"
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// scanner : la photo d'un code-barres, quand le téléphone ne le lit pas.
func (m *Module) scanner(w http.ResponseWriter, r *http.Request, _ *appli.Contexte) {
	fidelite.LirePhoto(w, r)
}
