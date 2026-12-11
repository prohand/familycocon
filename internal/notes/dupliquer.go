// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/riche"
)

// Dupliquer une note (surtout une liste : valise, courses de Noël…) :
// une copie « Titre (copie) », cases décochées, même catégorie, même
// couleur. Droits :
//   - seul celui qui voit la note peut la dupliquer (m.note) ;
//   - la copie est à lui (il en devient l'auteur) ;
//   - une note privée donne une copie privée (seul son auteur la voit, donc
//     la copie reste au même auteur) ; « parents seulement » est gardé.
// Les photos et les pièces jointes ne sont pas copiées (dit sur la page).

// errPlein : la famille a déjà notesMax notes.
var errPlein = errors.New("notes : plafond atteint")

// titreCopie : « Valise (copie) », en 80 caractères au plus (le titre est
// raccourci). Sans titre : la première ligne du texte (sans sa case) sert
// de titre, en 40 caractères au plus.
func titreCopie(titre, texte string) string {
	const suffixe = " (copie)"
	base := titre
	if base == "" {
		ligne := strings.TrimSpace(strings.SplitN(texte, "\n", 2)[0])
		if _, t, _, ok := lireCase(ligne); ok {
			ligne = t
		}
		r := []rune(strings.TrimSpace(riche.LigneSimple(ligne)))
		if len(r) > 40 {
			r = r[:40]
		}
		base = strings.TrimSpace(string(r))
	}
	if base == "" {
		return "Copie"
	}
	r := []rune(base)
	if place := 80 - utf8.RuneCountInString(suffixe); len(r) > place {
		base = strings.TrimSpace(string(r[:place]))
	}
	return base + suffixe
}

// decocherTout : le texte avec toutes ses cases décochées (« [x] » → « [ ] »).
func decocherTout(texte string) string {
	lignes := strings.Split(texte, "\n")
	for i, l := range lignes {
		prefixe, t, cochee, ok := lireCase(strings.TrimRight(l, "\r"))
		if ok && cochee {
			lignes[i] = prefixe + "[ ] " + t
		}
	}
	return strings.Join(lignes, "\n")
}

// dupliquer : POST /notes/{id}/dupliquer.
func (m *Module) dupliquer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	n, ok := m.note(r, c) // introuvable aussi pour qui ne la voit pas
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Note introuvable.")
		return
	}
	// Le texte : cases décochées, repères de photos retirés (les photos
	// ne sont pas copiées).
	texte := garderMarques(decocherTout(n.Texte), nil)
	var copie donnees.Note
	err := m.a.Transaction(r.Context(), func(q *donnees.Queries) error {
		// Plafond de la famille, compté dans la transaction.
		nb, err := q.CompterNotesFamille(r.Context(), c.Famille.ID)
		if err != nil {
			return err
		}
		if nb >= notesMax {
			return errPlein
		}
		t := time.Now().Unix()
		copie, err = q.CreerNote(r.Context(), donnees.CreerNoteParams{
			FamilleID: c.Famille.ID, AuteurID: sqlNul(c.Membre.ID), Titre: titreCopie(n.Titre, n.Texte), Texte: texte,
			Couleur: n.Couleur, Epinglee: 0, Privee: n.Privee, Parents: n.Parents, CreeLe: t, ModifieLe: t,
		})
		if err != nil {
			return err
		}
		// Même catégorie (la note la voyait déjà : rien de nouveau n'est montré).
		if err := q.ChangerCategorieNote(r.Context(), donnees.ChangerCategorieNoteParams{CategorieID: n.CategorieID, ID: copie.ID, FamilleID: c.Famille.ID}); err != nil {
			return err
		}
		// Même réglage « cochés en bas ».
		return q.ChangerCocheesEnBas(r.Context(), donnees.ChangerCocheesEnBasParams{EnBas: n.CocheesEnBas, ID: copie.ID, FamilleID: c.Famille.ID})
	})
	if errors.Is(err, errPlein) {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("%d notes au plus : demandez à un parent d'en supprimer.", notesMax))
		return
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Mise à jour en direct de la liste chez les autres, sans notification
	// (une copie n'apporte rien de nouveau à annoncer).
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Copie créée ✓ (sans les photos ni les pièces jointes)")
	m.a.Rediriger(w, r, "/notes/"+strconv.FormatInt(copie.ID, 10))
}
