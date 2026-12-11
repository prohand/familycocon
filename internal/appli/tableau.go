// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"html/template"
	"net/http"
	"sort"
)

// Tableau de cuisine (/tableau) : une page plein écran, en gros caractères,
// pour une tablette posée dans la cuisine. La date et l'heure, puis ce que
// chaque module y met (événements, repas et tâches du jour, liste de
// courses).
//
// Sécurité : ce n'est PAS un nouveau type de session. La tablette est
// connectée avec un compte normal de la famille et ne montre que ce que ce
// membre a le droit de voir (modules réservés aux parents, cachés à un
// enfant, tâches privées : chaque module lit avec le contexte du membre).
// Les blocs sont en lecture seule.
//
// Mise à jour : comme l'accueil, le contenu se recharge quand un membre
// change quelque chose (temps réel, événement « maj »), et toutes les
// 5 minutes (le jour qui change à minuit, les repas de midi puis du soir).
// L'heure avance toute seule (app.js, data-horloge).

// AjouterTableau : le module ajoute un bloc au tableau de cuisine (Module :
// le bloc n'est montré qu'aux membres qui voient ce module).
func (a *App) AjouterTableau(b BlocAccueil) {
	a.tableaux = append(a.tableaux, b)
	sort.SliceStable(a.tableaux, func(i, j int) bool { return a.tableaux[i].Ordre < a.tableaux[j].Ordre })
}

type donneesTableau struct {
	Date  string // « Vendredi 11 décembre »
	Heure string // « 18:05 » (puis avancée par app.js)
	Blocs []template.HTML
}

func (a *App) pageTableau(w http.ResponseWriter, r *http.Request, c *Contexte) {
	ctx := r.Context()
	maintenant := c.Maintenant()
	d := donneesTableau{Date: DateLongue(maintenant), Heure: maintenant.Format("15:04")}
	for _, b := range a.tableaux {
		if b.Module != "" && !c.Voit(b.Module) { // désactivé, caché ou réservé aux parents
			continue
		}
		h, err := b.Rendre(ctx, c)
		if err != nil {
			a.Journal.Error("bloc du tableau", "module", b.Module, "erreur", err)
			continue
		}
		if h != "" {
			d.Blocs = append(d.Blocs, h)
		}
	}
	a.Afficher(w, r, c, "tableau", "Tableau de cuisine", "", d)
}
