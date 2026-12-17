// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import "net/http"

// LireVisibilite : le choix « Qui la voit ? » des tâches et des notes (un
// seul bouton radio « visibilite », pour ne pas cocher deux réglages
// contraires) :
//   - "famille" : toute la famille la voit ;
//   - "parents" : cachée aux enfants (seul un parent peut le choisir ;
//     pour un enfant, parents vaut 0 et le module garde l'ancien réglage) ;
//   - "privee"  : son auteur seul la voit.
func LireVisibilite(r *http.Request, c *Contexte) (privee, parents int64) {
	switch r.PostFormValue("visibilite") {
	case "privee":
		return 1, 0
	case "parents":
		if c.EstParent() {
			return 0, 1
		}
	}
	return 0, 0
}
