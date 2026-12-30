// SPDX-License-Identifier: GPL-3.0-or-later

package courses

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/donnees"
)

// Prix aux courses : facultatif, saisi avec le crayon d'un produit et
// retenu pour la prochaine fois. Le total de la liste est une estimation.
// Au retour du magasin, un parent met le total au budget en un geste.

// prixMax : 10 000 € pour un produit (au-delà : faute de frappe).
const prixMax = 10_000_00

// PrixLigne : le prix d'une ligne. « 3 » yaourts : trois fois le prix ;
// « 500 g » : le prix est celui de la ligne entière.
func PrixLigne(prix int64, quantite string) int64 {
	if n, unite, ok := nombreEtUnite(quantite); ok && unite == "" && n > 0 {
		return prix * int64(n)
	}
	return prix
}

// lirePrix : le champ « Prix » de la modification (vide : pas de prix).
// saisi faux : le champ n'est pas dans le formulaire (rien à changer).
func lirePrix(r *http.Request) (prix int64, saisi bool, msg string) {
	_ = r.PostFormValue("prix") // lit le formulaire
	v, ok := r.PostForm["prix"]
	if !ok || len(v) == 0 {
		return 0, false, ""
	}
	if strings.TrimSpace(v[0]) == "" {
		return 0, true, ""
	}
	prix, err := budget.LireMontantOuZero(v[0])
	if err != nil || prix > prixMax {
		return 0, true, "Prix invalide (ex. : 2,50)."
	}
	return prix, true, ""
}

// LibelleBudget : texte de la dépense proposé (« Courses », « Courses, Drive »).
func (v *vueListe) LibelleBudget() string {
	if Cle(v.Liste.Nom) == Cle("Courses") {
		return "Courses"
	}
	return "Courses, " + v.Liste.Nom
}

// ouvrirBudget : GET /courses/liste/{id}/budget : le bloc de la liste, avec
// le petit formulaire « Mettre au budget » (montant : total des produits pris).
func (m *Module) ouvrirBudget(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	liste, err := m.liste(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Liste introuvable.")
		return
	}
	if !c.Voit("budget") {
		m.a.Echec(w, r, http.StatusNotFound, "Le module Budget est désactivé.")
		return
	}
	v, err := m.vue(r.Context(), c, liste)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v.VersBudget, v.Rafraichir = true, false // pas de rechargement pendant la saisie
	m.a.Fragment(w, r, c, "courses/liste", "liste", v)
}

// versBudget : POST /courses/liste/{id}/budget : une dépense « Courses » sur
// le compte commun, à la date du jour ; les produits pris sont retirés si
// c'est demandé. « Annuler » défait les deux.
func (m *Module) versBudget(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	liste, err := m.liste(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Liste introuvable.")
		return
	}
	if !c.Voit("budget") {
		m.a.Echec(w, r, http.StatusNotFound, "Le module Budget est désactivé.")
		return
	}
	montant, err := budget.LireMontant(r.PostFormValue("montant"))
	if err != nil {
		m.a.Echec(w, r, http.StatusBadRequest, err.Error())
		return
	}
	libelle := strings.TrimSpace(r.PostFormValue("libelle"))
	if utf8.RuneCountInString(libelle) > 80 {
		m.a.Echec(w, r, http.StatusBadRequest, "Libellé : 80 caractères au plus.")
		return
	}
	var op donnees.Operation
	var cree bool
	var pris []donnees.Produit
	err = m.a.Transaction(ctx, func(q *donnees.Queries) (err error) {
		if op, cree, err = budget.Ecrire(ctx, q, c, budget.Ecriture{Montant: montant, Categorie: "courses", Libelle: libelle,
			Jour: c.Maintenant().Format("2006-01-02")}); err != nil || !cree || r.PostFormValue("retirer") != "1" {
			return err
		}
		pris, err = retirerPris(ctx, q, liste.ID)
		return err
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if cree {
		m.a.Publier(c, "budget", "")
		m.a.Publier(c, "courses", "")
		remettre := m.remettre(c, pris)
		m.a.NotifierAnnulable(w, c, "courses", appli.Montant(montant, c.Famille.Devise)+" au budget ✓", func(ctx context.Context) error {
			// Relue avant : retirée entre-temps, son numéro a pu être redonné à
			// une autre dépense.
			if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
				x, err := q.OperationParID(ctx, donnees.OperationParIDParams{ID: op.ID, FamilleID: op.FamilleID})
				if errors.Is(err, sql.ErrNoRows) || err == nil && (x.CreeLe != op.CreeLe || x.Montant != op.Montant || x.Libelle != op.Libelle) {
					return nil
				} else if err != nil {
					return err
				}
				return q.SupprimerOperation(ctx, donnees.SupprimerOperationParams{ID: op.ID, FamilleID: op.FamilleID})
			}); err != nil {
				return err
			}
			m.a.Publier(c, "budget", "")
			return remettre(ctx)
		})
	}
	m.renvoyerContenu(w, r, c, liste, 0)
}

// retirerPris : retire les produits pris de la liste et les rend (pour
// « Annuler »). À appeler dans une transaction : un produit coché entre la
// lecture et la suppression serait retiré sans pouvoir être remis.
func retirerPris(ctx context.Context, q *donnees.Queries, liste int64) ([]donnees.Produit, error) {
	tous, err := q.ProduitsDeListe(ctx, liste)
	if err != nil {
		return nil, err
	}
	var pris []donnees.Produit
	for _, p := range tous {
		if p.Pris == 1 {
			pris = append(pris, p)
		}
	}
	_, err = q.ViderPris(ctx, liste)
	return pris, err
}
