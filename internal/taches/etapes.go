// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Sous-tâches (« Préparer la valise » : maillots, brosses à dents…) :
// écrites dans le formulaire, une par ligne ; cochées sur la liste par tous
// ceux qui voient la tâche. Pour une tâche qui revient, elles sont de
// nouveau à faire à chaque fois : chacune garde la clé de la fois où elle a
// été cochée, et la clé change à la fois suivante.

// Bornes des sous-tâches d'une tâche.
const (
	etapesMax     = 30
	etapeLongueur = 120
)

// Etape : une sous-tâche et son état pour la fois en cours.
type Etape struct {
	ID     int64
	Texte  string
	Cochee bool
}

// lireEtapes : les sous-tâches du formulaire (une par ligne, sans les
// lignes vides ; un tiret en début de ligne est retiré).
func lireEtapes(texte string) ([]string, string) {
	var out []string
	for _, l := range strings.Split(texte, "\n") {
		l = strings.TrimSpace(l)
		for _, puce := range []string{"- ", "• ", "* "} {
			l = strings.TrimPrefix(l, puce)
		}
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if utf8.RuneCountInString(l) > etapeLongueur {
			return nil, fmt.Sprintf("Sous-tâches : %d caractères au plus par ligne.", etapeLongueur)
		}
		out = append(out, l)
	}
	if len(out) > etapesMax {
		return nil, fmt.Sprintf("%d sous-tâches au plus.", etapesMax)
	}
	return out, ""
}

// ecrireEtapes remplace les sous-tâches d'une tâche. Celles dont le texte
// n'a pas changé restent cochées ; rien n'est écrit si la liste est la même.
func ecrireEtapes(ctx context.Context, q *donnees.Queries, tache int64, textes []string) error {
	avant, err := q.EtapesTache(ctx, tache)
	if err != nil {
		return err
	}
	cochees := map[string][]string{}
	var ancien []string
	for _, e := range avant {
		ancien = append(ancien, e.Texte)
		cochees[e.Texte] = append(cochees[e.Texte], e.Cochee)
	}
	if slices.Equal(ancien, textes) {
		return nil
	}
	if err := q.SupprimerEtapesTache(ctx, tache); err != nil {
		return err
	}
	for i, x := range textes {
		var cochee string
		if l := cochees[x]; len(l) > 0 {
			cochee, cochees[x] = l[0], l[1:]
		}
		if err := q.AjouterEtapeTache(ctx, donnees.AjouterEtapeTacheParams{TacheID: tache, Rang: int64(i), Texte: x, Cochee: cochee}); err != nil {
			return err
		}
	}
	return nil
}

// suivreEtapes : les sous-tâches à écrire, avec ce qu'un autre a ajouté ou
// retiré pendant que la page était ouverte. vu : celles que la page montrait.
func suivreEtapes(ctx context.Context, q *donnees.Queries, tache int64, vu string, ecrites []string) ([]string, error) {
	l, err := q.EtapesTache(ctx, tache)
	if err != nil {
		return nil, err
	}
	var actuelles []string
	for _, e := range l {
		actuelles = append(actuelles, e.Texte)
	}
	vues, _ := lireEtapes(vu)
	switch {
	case slices.Equal(vues, actuelles):
		return ecrites, nil // rien n'a changé entre-temps
	case slices.Equal(vues, ecrites):
		return actuelles, nil // champ pas touché
	}
	out := slices.DeleteFunc(slices.Clone(ecrites), func(x string) bool {
		return slices.Contains(vues, x) && !slices.Contains(actuelles, x)
	})
	for _, x := range actuelles {
		if !slices.Contains(vues, x) && !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	if len(out) > etapesMax { // les siennes et celles de l'autre
		return nil, errTropEtapes
	}
	return out, nil
}

var errTropEtapes = errors.New("trop de sous-tâches")

// texteEtapes : les sous-tâches, une par ligne (pour le formulaire).
func (m *Module) texteEtapes(ctx context.Context, tache int64) (string, error) {
	l, err := m.a.Q.EtapesTache(ctx, tache)
	if err != nil {
		return "", err
	}
	var t []string
	for _, e := range l {
		t = append(t, e.Texte)
	}
	return strings.Join(t, "\n"), nil
}

// etapesFamille : les sous-tâches de la famille, rangées par tâche.
func (m *Module) etapesFamille(ctx context.Context, famille int64) (map[int64][]donnees.TachesEtape, error) {
	l, err := m.a.Q.EtapesTaches(ctx, famille)
	if err != nil {
		return nil, err
	}
	out := map[int64][]donnees.TachesEtape{}
	for _, e := range l {
		out[e.TacheID] = append(out[e.TacheID], e)
	}
	return out, nil
}

// etapesDe : l'état des sous-tâches pour la fois cle, et combien sont cochées.
func etapesDe(l []donnees.TachesEtape, cle string) (out []Etape, n int) {
	for _, e := range l {
		x := Etape{ID: e.ID, Texte: e.Texte, Cochee: cle != "" && e.Cochee == cle}
		if x.Cochee {
			n++
		}
		out = append(out, x)
	}
	return out, n
}

// cocherEtape : coche (cochee=1) ou décoche une sous-tâche. L'état voulu est
// envoyé (pas « l'inverse ») : deux touchers en même temps ne s'annulent pas.
func (m *Module) cocherEtape(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	t, err := m.tache(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Tâche introuvable.")
		return
	}
	p, err := m.passageDe(ctx, c, t)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if autreFois(r, p) {
		m.a.Echec(w, r, http.StatusConflict, "La page n'est plus à jour : rechargez-la.")
		return
	}
	if !p.AFaire {
		m.a.Echec(w, r, http.StatusBadRequest, "Cette tâche n'est pas prévue aujourd'hui.")
		return
	}
	var cochee string
	if r.PostFormValue("cochee") == "1" {
		cochee = p.Cle
	}
	etape, _ := strconv.ParseInt(r.PathValue("etape"), 10, 64)
	n, err := m.a.Q.CocherEtapeTache(ctx, donnees.CocherEtapeTacheParams{Cochee: cochee, ID: etape, TacheID: t.ID})
	if err == nil && n == 0 {
		err = sql.ErrNoRows
	}
	if err == sql.ErrNoRows {
		m.a.Echec(w, r, http.StatusNotFound, "Cette sous-tâche a changé : rechargez la page.")
		return
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.renvoyer(w, r, c, lirePourForm(r), lireFiltreCategorie(r.PostFormValue("cat")), lireVoir(r.PostFormValue("voir"), c))
}
