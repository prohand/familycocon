// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"context"
	"strconv"
	"strings"

	"familycocon/internal/donnees"
	"familycocon/internal/riche"
)

// Photos dans le texte d'une note : une ligne « [photo 12] » (12 : le
// numéro de la photo de cette note) montre la photo à cet endroit.
//   - l'éditeur de la page (app.js) montre la photo pendant la saisie et
//     écrit cette ligne dans le texte enregistré ;
//   - une photo retirée du texte retourne en bas de la note (rien n'est
//     effacé sans le ✕ de la photo) ;
//   - la note reste du texte : recherche et export marchent comme avant.

// marque : voir riche.Marque.
var marque = riche.Marque

// placees : les photos placées dans le texte.
func placees(texte string) map[int64]bool {
	p := map[int64]bool{}
	for _, l := range strings.Split(texte, "\n") {
		if id := marque(l); id > 0 {
			p[id] = true
		}
	}
	return p
}

// garderMarques : le texte sans les repères d'une photo qui n'est pas à
// cette note (ou déjà placée plus haut).
func garderMarques(texte string, photos []donnees.PhotoNote) string {
	connues := map[int64]bool{}
	for _, p := range photos {
		connues[p.ID] = true
	}
	vues := map[int64]bool{}
	lignes := strings.Split(texte, "\n")
	out := lignes[:0]
	for _, l := range lignes {
		if id := marque(l); id > 0 {
			if !connues[id] || vues[id] {
				continue
			}
			vues[id] = true
			l = "[photo " + strconv.FormatInt(id, 10) + "]"
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// renumeroter : le texte avec les nouveaux numéros des photos (ancien →
// nouveau), en une seule passe : un nouveau numéro peut être l'ancien d'une
// autre photo. Un repère inconnu est retiré : son numéro peut être aujourd'hui
// celui d'une photo d'une autre note.
func renumeroter(texte string, nouveaux map[int64]int64) string {
	lignes := strings.Split(texte, "\n")
	out := lignes[:0]
	for _, l := range lignes {
		if id := marque(l); id > 0 {
			n, ok := nouveaux[id]
			if !ok {
				continue
			}
			l = "[photo " + strconv.FormatInt(n, 10) + "]"
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// renumeroterPhotos : note remise de la corbeille.
func renumeroterPhotos(ctx context.Context, q *donnees.Queries, famille, id int64, nouveaux map[string]map[int64]int64) error {
	n, err := q.NoteParID(ctx, donnees.NoteParIDParams{ID: id, FamilleID: famille})
	if err != nil {
		return err
	}
	texte := renumeroter(n.Texte, nouveaux["photos_notes"])
	if texte == n.Texte {
		return nil
	}
	return q.RenumeroterNote(ctx, donnees.RenumeroterNoteParams{Texte: texte, ID: id, FamilleID: famille})
}

// enBas : les photos qui ne sont pas placées dans le texte (montrées en bas).
func enBas(texte string, photos []donnees.PhotoNote) []donnees.PhotoNote {
	p := placees(texte)
	var l []donnees.PhotoNote
	for _, x := range photos {
		if !p[x.ID] {
			l = append(l, x)
		}
	}
	return l
}
