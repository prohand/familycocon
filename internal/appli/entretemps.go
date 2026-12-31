// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"net/http"
	"strings"
)

// PasTouche : le champ est-il encore tel que la page le montrait ? Le
// formulaire envoie aussi, caché, champ_vu. Si oui, ce qu'un autre membre a
// changé pendant que la page était ouverte est à garder. Faux sans champ_vu
// (page d'avant la mise à jour, création).
func PasTouche(r *http.Request, champ string) bool {
	propre := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }
	valeur := r.PostFormValue(champ) // lit le formulaire
	vu, ok := r.PostForm[champ+"_vu"]
	return ok && propre(vu[0]) == propre(valeur)
}
