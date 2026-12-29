// SPDX-License-Identifier: GPL-3.0-or-later

package reserves

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Moins jeter : produit ouvert ou congelé, produit jeté, rachat avant la
// fin, et le bilan de ce qui est parti à la poubelle.

// joursOuvert : « à finir dans » proposé quand on ouvre un produit. Aucun
// conseil de conservation : c'est l'étiquette qui le dit.
var joursOuvert = []int{1, 2, 3, 5, 7}

const moisBilan = 12 // mois montrés

// etat : « Ouvert le 24/12 », « Congelé le 12/12 ».
func etat(x donnees.Reserve, maintenant time.Time) string {
	if j, err := time.ParseInLocation(formatJour, x.OuvertLe, maintenant.Location()); err == nil {
		switch s := appli.JourProche(j, maintenant); s {
		case "aujourd'hui":
			return "Ouvert " + s
		case "hier":
			return "Ouvert depuis hier"
		default:
			return "Ouvert le " + s
		}
	}
	if j, err := time.ParseInLocation(formatJour, x.CongeleLe, maintenant.Location()); err == nil {
		return "Congelé le " + appli.DateCourte(j, maintenant)
	}
	return ""
}

// racheter : après en avoir retiré un, le produit va aux courses s'il n'en
// reste plus que le nombre choisi (tous endroits et toutes dates réunis).
func racheter(ctx context.Context, q *donnees.Queries, c *appli.Contexte, x donnees.Reserve) (bool, error) {
	if !c.Voit("courses") {
		return false, nil
	}
	reste, seuil, err := stock(ctx, q, c, x)
	if err != nil || seuil == 0 || reste != seuil { // pas encore, ou déjà ajouté la fois d'avant
		return false, err
	}
	return true, courses.AjouterNom(ctx, q, c, x.Nom)
}

// stock : combien il reste de ce produit (tous endroits, toutes dates), et à
// combien on le rachète (0 : pas choisi).
func stock(ctx context.Context, q *donnees.Queries, c *appli.Contexte, x donnees.Reserve) (reste, seuil int64, err error) {
	l, err := q.ReservesFamille(ctx, c.Famille.ID)
	if err != nil {
		return 0, 0, err
	}
	seuil = x.Seuil
	for _, y := range l {
		if courses.Cle(y.Nom) == courses.Cle(x.Nom) {
			reste += y.Nombre
			if seuil == 0 {
				seuil = y.Seuil // choisi sur un autre lot du même produit
			}
		}
	}
	return reste, seuil, nil
}

// noterSortie : une ligne du bilan. La valeur vient du dernier prix connu
// des courses (0 : inconnue).
func noterSortie(ctx context.Context, q *donnees.Queries, c *appli.Contexte, x donnees.Reserve, nombre int64, jete bool) (int64, error) {
	maintenant := c.Maintenant()
	if err := q.OublierVieillesSorties(ctx, donnees.OublierVieillesSortiesParams{FamilleID: c.Famille.ID, Avant: repetition.CleJour(maintenant.AddDate(-2, 0, 0))}); err != nil {
		return 0, err
	}
	p := donnees.NoterSortieParams{FamilleID: c.Famille.ID, Nom: x.Nom, Jour: repetition.CleJour(maintenant), Nombre: nombre}
	if jete {
		p.Jete = 1
	}
	// Produit jamais acheté par les courses : pas de prix, ce n'est pas une erreur.
	if connu, err := q.ProduitConnu(ctx, donnees.ProduitConnuParams{FamilleID: c.Famille.ID, Cle: courses.Cle(x.Nom)}); err == nil {
		p.Valeur = connu.Prix * nombre
	}
	return q.NoterSortie(ctx, p)
}

// jeter : un seul à la fois (le dernier : le produit disparaît). Compté dans
// le bilan ; pas racheté d'office, sauf si le nombre choisi est atteint.
func (m *Module) jeter(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, ok := m.reserve(w, r, c)
	if !ok {
		return
	}
	var sortie int64
	rachete, jete := false, false
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		// Relu ici : un autre membre a pu en retirer un entre-temps.
		y, err := q.ReserveParID(ctx, donnees.ReserveParIDParams{ID: x.ID, FamilleID: c.Famille.ID})
		if err != nil {
			return err
		}
		x = y
		if x.Nombre > 1 {
			_, err = q.CompterReserveAutrement(ctx, donnees.CompterReserveAutrementParams{Delta: -1, ID: x.ID, FamilleID: c.Famille.ID})
		} else {
			_, err = q.SupprimerReserve(ctx, donnees.SupprimerReserveParams{ID: x.ID, FamilleID: c.Famille.ID})
		}
		if err != nil {
			return err
		}
		jete = true
		if sortie, err = noterSortie(ctx, q, c, x, 1, true); err != nil {
			return err
		}
		rachete, err = racheter(ctx, q, c, x)
		return err
	})
	if err != nil {
		m.echec(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	texte := x.Nom + " jeté 🗑️"
	if rachete {
		m.a.Publier(c, "courses", "")
		texte += ", et ajouté aux courses 🛒"
	}
	if !appli.EstFragment(r) {
		m.a.Flash(w, texte)
		m.a.Rediriger(w, r, "/reserves")
		return
	}
	if jete {
		m.a.NotifierAnnulable(w, c, mod, texte, m.dejeter(x, sortie))
	}
	m.contenu(w, r, c)
}

// dejeter : « Annuler » après « Jeté » : un de plus, ou le produit remis.
// Le dernier parti, son numéro a pu être redonné à un autre produit (SQLite).
func (m *Module) dejeter(x donnees.Reserve, sortie int64) func(ctx context.Context) error {
	dernier := x.Nombre == 1
	x.Nombre = 1
	return func(ctx context.Context) error {
		return m.a.Transaction(ctx, func(q *donnees.Queries) error {
			if err := q.OublierSortie(ctx, donnees.OublierSortieParams{ID: sortie, FamilleID: x.FamilleID}); err != nil {
				return err
			}
			if dernier {
				return q.CreerReserve(ctx, copie(x))
			}
			n, err := q.CompterReserveAutrement(ctx, donnees.CompterReserveAutrementParams{Delta: 1, ID: x.ID, FamilleID: x.FamilleID})
			if err != nil || n > 0 {
				return err
			}
			return q.CreerReserve(ctx, copie(x))
		})
	}
}

// ouvrir : « Je l'ai ouvert », à finir dans quelques jours. La date limite
// ne peut qu'avancer. Un seul est ouvert : les autres gardent leur date.
func (m *Module) ouvrir(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	jours, err := strconv.Atoi(cmp.Or(r.PostFormValue("jours"), "0"))
	if err != nil || jours != 0 && !slices.Contains(joursOuvert, jours) {
		m.a.Echec(w, r, http.StatusBadRequest, "Choisissez un nombre de jours.")
		return
	}
	x, ok := m.reserve(w, r, c)
	if !ok {
		return
	}
	maintenant := c.Maintenant()
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		x, err := q.ReserveParID(ctx, donnees.ReserveParIDParams{ID: x.ID, FamilleID: c.Famille.ID})
		if err != nil {
			return err
		}
		if x.Nombre > 1 {
			// Les autres, encore fermés, gardent la ligne d'origine.
			if n, err := q.CompterReserves(ctx, c.Famille.ID); err != nil {
				return err
			} else if n >= reservesMax {
				return errPlein
			}
			if _, err := q.CompterReserveAutrement(ctx, donnees.CompterReserveAutrementParams{Delta: -1, ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
				return err
			}
		}
		seul := x.Nombre == 1
		x.OuvertLe, x.Nombre = repetition.CleJour(maintenant), 1
		if fin := repetition.CleJour(maintenant.AddDate(0, 0, jours)); jours > 0 && (x.Limite == "" || fin < x.Limite) {
			x.Limite = fin
		}
		if seul {
			return ecrire(ctx, q, c, x)
		}
		return q.CreerReserve(ctx, copie(x))
	})
	if err != nil {
		m.echec(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Nom+" ouvert ✓")
	m.a.Rediriger(w, r, "/reserves")
}

// congeler : au congélateur aujourd'hui. L'ancienne date limite ne vaut
// plus : elle est retirée, le jour de congélation est noté.
func (m *Module) congeler(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.reserve(w, r, c)
	if !ok {
		return
	}
	x.Lieu, x.Limite, x.CongeleLe = "congelateur", "", repetition.CleJour(c.Maintenant())
	x.OuvertLe = ""
	if err := ecrire(r.Context(), m.a.Q, c, x); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Nom+" au congélateur ❄️")
	m.a.Rediriger(w, r, "/reserves")
}

// ---------- Bilan ----------

type moisSorties struct {
	Titre        string // « Décembre 2026 »
	Finis, Jetes int64
	Valeur       int64 // de ce qui est jeté, prix connus seulement
	SansPrix     int64
}

type souventJete struct {
	Nom            string
	Nombre, Valeur int64
}

type vueBilan struct {
	Mois    []moisSorties // le plus récent d'abord, sans les mois vides
	Total   moisSorties
	Souvent []souventJete
}

// bilan : les sorties rangées par mois, et ce qu'on jette le plus.
func bilan(l []donnees.SortieReserve) vueBilan {
	var v vueBilan
	souvent := map[string]*souventJete{}
	mois := ""
	for _, x := range l { // la plus récente d'abord
		if len(x.Jour) < 7 {
			continue
		}
		if x.Jour[:7] != mois {
			mois = x.Jour[:7]
			t, _ := time.Parse("2006-01", mois)
			nom := appli.MoisFR(t.Month())
			v.Mois = append(v.Mois, moisSorties{Titre: strings.ToUpper(nom[:1]) + nom[1:] + " " + mois[:4]})
		}
		for _, m := range []*moisSorties{&v.Mois[len(v.Mois)-1], &v.Total} {
			if x.Jete == 0 {
				m.Finis += x.Nombre
				continue
			}
			m.Jetes += x.Nombre
			m.Valeur += x.Valeur
			if x.Valeur == 0 {
				m.SansPrix += x.Nombre
			}
		}
		if x.Jete == 1 {
			cle := courses.Cle(x.Nom)
			if souvent[cle] == nil {
				souvent[cle] = &souventJete{Nom: x.Nom}
			}
			souvent[cle].Nombre += x.Nombre
			souvent[cle].Valeur += x.Valeur
		}
	}
	for _, x := range souvent {
		v.Souvent = append(v.Souvent, *x)
	}
	slices.SortFunc(v.Souvent, func(a, b souventJete) int {
		return cmp.Or(cmp.Compare(b.Nombre, a.Nombre), cmp.Compare(b.Valeur, a.Valeur), strings.Compare(a.Nom, b.Nom))
	})
	v.Souvent = v.Souvent[:min(len(v.Souvent), 5)]
	return v
}

func (m *Module) pageBilan(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	maintenant := c.Maintenant()
	premier := time.Date(maintenant.Year(), maintenant.Month(), 1, 0, 0, 0, 0, maintenant.Location())
	l, err := m.a.Q.SortiesDepuis(r.Context(), donnees.SortiesDepuisParams{FamilleID: c.Famille.ID, Depuis: repetition.CleJour(premier.AddDate(0, 1-moisBilan, 0))})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "reserves/bilan", "Ce qu'on jette", mod, bilan(l))
}

// Encore : les produits en réserve dont la date n'est pas passée, par clé
// des courses ; vrai : à finir vite. Pour « Cuisiner ce qu'on a » (menus).
// nil : module coupé ou caché.
func Encore(ctx context.Context, a *appli.App, c *appli.Contexte) (map[string]bool, error) {
	if !c.Voit(mod) {
		return nil, nil
	}
	l, err := a.Q.ReservesFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, x := range l {
		if x.Limite != "" && x.Limite < repetition.CleJour(c.Maintenant()) {
			continue // date dépassée : pas une idée de repas
		}
		cle := courses.Cle(x.Nom)
		out[cle] = out[cle] || enLigne(x, c.Maintenant()).Presse
	}
	return out, nil
}
