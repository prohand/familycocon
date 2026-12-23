// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"net/http"
	"net/url"
	"time"
)

// Classement de la liste : les notes épinglées d'abord, puis les autres par
// groupes. Le choix (catégorie ou date) est gardé par l'appareil.
const (
	parCategorie = "categorie" // par défaut : un groupe par catégorie
	parDate      = "date"      // 7 derniers jours, 30 derniers jours, plus anciennes
	prefTri      = "notes_tri"
)

// groupe : des notes sous un même titre (vide : pas de titre).
type groupe struct {
	Titre string
	URL   string // la liste de cette catégorie seule (vide : titre simple)
	Notes []carteNote
}

// lireTri : le classement choisi, dans l'adresse sinon gardé par l'appareil.
func (m *Module) lireTri(r *http.Request) string {
	tri := r.URL.Query().Get("tri")
	if tri == "" {
		tri = m.a.LirePreference(r, prefTri)
	}
	if tri == parDate {
		return parDate
	}
	return parCategorie
}

// grouper range les notes non épinglées (déjà de la plus récente à la plus
// ancienne ; cet ordre est gardé dans chaque groupe).
func (v *vueNotes) grouper(autres []carteNote, maintenant time.Time) {
	switch {
	case len(autres) == 0:
	case v.Categorie != 0 || v.Recherche != "":
		// Une seule catégorie ou une recherche : pas besoin de les séparer.
		g := groupe{Notes: autres}
		if len(v.Epinglees) > 0 {
			g.Titre = "Les autres"
		}
		v.Groupes = []groupe{g}
	case v.Tri == parCategorie && len(v.Categories) > 0:
		v.Groupes = groupesCategories(autres, v.Categories, v.Filtre)
	default:
		v.Groupes = groupesDates(autres, maintenant)
	}
}

// groupesCategories : un groupe par catégorie, dans l'ordre des filtres du
// haut de la page, puis « Sans catégorie ». L'étiquette, qui répéterait le
// titre du groupe, est retirée des cartes.
func groupesCategories(notes []carteNote, cats []Categorie, filtre string) []groupe {
	parCat := map[int64][]carteNote{}
	connue := map[int64]bool{}
	for _, c := range cats {
		connue[c.ID] = true
	}
	for _, n := range notes {
		id := n.CategorieID.Int64
		if !connue[id] {
			id = 0 // sans catégorie, ou catégorie que ce membre ne voit pas
		}
		n.Categorie = ""
		parCat[id] = append(parCat[id], n)
	}
	var out []groupe
	for _, c := range cats {
		if l := parCat[c.ID]; len(l) > 0 {
			out = append(out, groupe{Titre: c.Etiquette(), URL: "/notes?" + paramsListe(filtre, c.ID, ""), Notes: l})
		}
	}
	if l := parCat[0]; len(l) > 0 {
		out = append(out, groupe{Titre: "Sans catégorie", URL: "/notes?" + paramsListe(filtre, -1, ""), Notes: l})
	}
	return out
}

// groupesDates : selon le jour de la dernière modification.
func groupesDates(notes []carteNote, maintenant time.Time) []groupe {
	a, mo, j := maintenant.Date()
	jour := func(avant int) int64 { return time.Date(a, mo, j-avant, 0, 0, 0, 0, maintenant.Location()).Unix() }
	semaine, mois := jour(6), jour(29) // aujourd'hui compris
	l := []groupe{{Titre: "7 derniers jours"}, {Titre: "30 derniers jours"}, {Titre: "Plus anciennes"}}
	for _, n := range notes {
		i := 2
		switch {
		case n.ModifieLe >= semaine:
			i = 0
		case n.ModifieLe >= mois:
			i = 1
		}
		l[i].Notes = append(l[i].Notes, n)
	}
	var out []groupe
	for _, g := range l {
		if len(g.Notes) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// Classable : le choix du classement sert à quelque chose (toutes les
// catégories montrées, et il y en a).
func (v *vueNotes) Classable() bool {
	return v.Categorie == 0 && v.Recherche == "" && len(v.Categories) > 0
}

// AdresseTri : la même liste, classée autrement.
func (v *vueNotes) AdresseTri(tri string) string {
	q := url.Values{"tri": {tri}}
	if v.Filtre != toutes {
		q.Set("voir", v.Filtre)
	}
	return "/notes?" + q.Encode()
}

// ResumeAffichage : ce qui est choisi, à côté du bouton « Affichage ».
func (v *vueNotes) ResumeAffichage() string {
	s := map[string]string{partagees: "👪 Partagées", privees: "🔒 Privées", enfants: "🧒 Vues des enfants"}[v.Filtre]
	if v.Classable() {
		if s != "" {
			s += " · "
		}
		if v.Tri == parDate {
			return s + "par date"
		}
		return s + "par catégorie"
	}
	return s
}

// garderTri : le classement choisi dans l'adresse est gardé par l'appareil.
func (m *Module) garderTri(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("tri") {
		m.a.PoserPreference(w, prefTri, m.lireTri(r))
	}
}
