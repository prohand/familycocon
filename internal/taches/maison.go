// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Entretien de la maison : une liste toute prête. On coche, et chaque ligne
// devient une tâche qui revient (« 3 mois après la dernière fois »). Les
// délais sont ceux qu'on conseille d'habitude ; la notice de l'appareil passe
// avant, et chaque tâche se modifie ensuite comme une autre.
//
// La chaudière et le ramonage sont dans Prestataires (avec le nom du
// chauffagiste) : pas répétés ici.

// entretien : une ligne de la liste, tous les Mois mois.
type entretien struct {
	Cle, Emoji, Titre, Conseil string
	Mois                       int
}

// groupe : les lignes d'un endroit.
type groupe struct {
	Nom    string
	Lignes []entretien
}

var maison = []groupe{
	{"🚨 Sécurité", []entretien{
		{"fumee", "🚨", "Tester le détecteur de fumée", "Appuyer sur le bouton de test, enlever la poussière. L'appareil se remplace au bout de 10 ans.", 1},
		{"differentiel", "⚡", "Tester le disjoncteur différentiel", "Bouton « T » ou « Test » du tableau électrique : il doit couper le courant.", 3},
		{"pharmacie", "💊", "Trier la pharmacie", "Rapporter les médicaments périmés à la pharmacie.", 12},
	}},
	{"🍳 Cuisine", []entretien{
		{"hotte", "🍳", "Dégraisser le filtre de la hotte", "Filtre en métal : au lave-vaisselle. Filtre à charbon : le changer selon la notice.", 1},
		{"lave-vaisselle", "🍽️", "Nettoyer le filtre du lave-vaisselle", "Remettre du sel et du liquide de rinçage au passage.", 1},
		{"joints-frigo", "🧊", "Nettoyer les joints du frigo", "Eau tiède et vinaigre ; un joint qui bâille se change.", 3},
		{"congelateur", "❄️", "Dégivrer le congélateur", "Dès 3 mm de givre. Dépoussiérer la grille derrière le frigo.", 6},
	}},
	{"🚿 Eau et linge", []entretien{
		{"chauffe-eau", "🚰", "Manœuvrer la sécurité du chauffe-eau", "Tourner la manette du groupe de sécurité quelques secondes, pour éviter le calcaire.", 1},
		{"lave-linge", "🧺", "Nettoyer le filtre du lave-linge", "Et un lavage à vide à 60 °C ou plus.", 3},
		{"joints-bain", "🛁", "Vérifier les joints de la salle de bain", "Noirs ou décollés : à refaire, l'eau passe derrière.", 6},
		{"mousseurs", "💧", "Détartrer les robinets et la douche", "Mousseurs et pommeau une heure dans le vinaigre.", 6},
	}},
	{"🏠 Maison", []entretien{
		{"vmc", "🌬️", "Nettoyer les bouches d'aération", "Bouches de la VMC à l'eau savonneuse ; ne jamais les boucher.", 3},
		{"radiateurs", "🔥", "Purger les radiateurs", "Avant de rallumer le chauffage, puis vérifier la pression.", 12},
		{"gouttieres", "🍂", "Vider les gouttières", "Après la chute des feuilles.", 12},
		{"matelas", "🛏️", "Retourner les matelas", "Et les aérer.", 6},
	}},
}

// tousLesEntretiens : les lignes de tous les groupes, dans l'ordre.
func tousLesEntretiens() []entretien {
	var l []entretien
	for _, g := range maison {
		l = append(l, g.Lignes...)
	}
	return l
}

// Quand : « chaque mois », « tous les 3 mois », « chaque année ».
func (x entretien) Quand() string {
	switch x.Mois {
	case 1:
		return "chaque mois"
	case 12:
		return "chaque année"
	}
	return fmt.Sprintf("tous les %d mois", x.Mois)
}

// dejaLa : les titres des tâches que ce membre voit.
func dejaLa(ctx context.Context, q *donnees.Queries, c *appli.Contexte) ([]string, error) {
	return q.TitresTachesVisibles(ctx, donnees.TitresTachesVisiblesParams{FamilleID: c.Famille.ID, MembreID: moi(c), Parent: estParent(c)})
}

func (m *Module) pageMaison(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	titres, err := dejaLa(r.Context(), m.a.Q, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	deja := map[string]bool{}
	for _, t := range titres {
		deja[t] = true
	}
	m.a.Afficher(w, r, c, "taches/maison", "Entretien de la maison", mod, struct {
		Groupes []groupe
		Deja    map[string]bool // par titre
	}{maison, deja})
}

// premierJour : le n-ième samedi à partir de demain (n : 0, 1, 2…). Une
// tâche par semaine : pas tout le même jour.
func premierJour(maintenant time.Time, n int) time.Time {
	j := maintenant.AddDate(0, 0, 1)
	for j.Weekday() != time.Saturday {
		j = j.AddDate(0, 0, 1)
	}
	return j.AddDate(0, 0, 7*n)
}

// ajouterMaison : les lignes cochées deviennent des tâches.
func (m *Module) ajouterMaison(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		m.a.Echec(w, r, http.StatusBadRequest, "Formulaire invalide.")
		return
	}
	choix := r.PostForm["choix"]
	ajoutees, plein := 0, false
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		titres, err := dejaLa(ctx, q, c)
		if err != nil {
			return err
		}
		n, err := q.CompterTachesActives(ctx, donnees.CompterTachesActivesParams{FamilleID: c.Famille.ID, Depuis: debutDuJour(c)})
		if err != nil {
			return err
		}
		for _, x := range tousLesEntretiens() {
			if !slices.Contains(choix, x.Cle) || slices.Contains(titres, x.Titre) {
				continue
			}
			if plein = n+int64(ajoutees) >= tachesMax; plein {
				return nil
			}
			regle := repetition.Regle{Type: repetition.Apres, N: x.Mois, Unite: repetition.UniteMois, Depuis: repetition.CleJour(premierJour(c.Maintenant(), ajoutees))}
			if _, err := q.CreerTache(ctx, donnees.CreerTacheParams{FamilleID: c.Famille.ID, Titre: x.Titre, Emoji: x.Emoji, Repetition: regle.String(),
				Description: x.Conseil, CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix()}); err != nil {
				return err
			}
			ajoutees++
		}
		return nil
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if ajoutees == 0 && !plein {
		m.a.Echec(w, r, http.StatusBadRequest, "Cochez au moins une ligne.")
		return
	}
	bilan := appli.Pluriel(ajoutees, "tâche ajoutée", "tâches ajoutées")
	if plein {
		bilan += fmt.Sprintf(" (%d tâches au plus)", tachesMax)
	}
	if ajoutees > 0 {
		m.a.Publier(c, mod, "")
	}
	m.a.Flash(w, bilan)
	m.a.Rediriger(w, r, "/taches")
}
