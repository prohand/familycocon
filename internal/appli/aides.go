// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"database/sql"
	"strconv"
	"strings"
	"sync"
	"time"

	"familycocon/internal/donnees"
)

// Petites aides communes aux modules (elles étaient recopiées dans chacun).

// MembresParID : les membres rangés par identifiant (les pointeurs visent
// la liste donnée : ne pas la modifier ensuite).
func MembresParID(membres []donnees.Membre) map[int64]*donnees.Membre {
	parID := make(map[int64]*donnees.Membre, len(membres))
	for i := range membres {
		parID[membres[i].ID] = &membres[i]
	}
	return parID
}

// QuantiemeFR : le jour du mois comme on le dit : « 1er », « 2 »… « 31 ».
func QuantiemeFR(t time.Time) string {
	if t.Day() == 1 {
		return "1er"
	}
	return strconv.Itoa(t.Day())
}

// TitreJour : « Lundi 16 ».
func TitreJour(t time.Time) string {
	j := JourFR(t)
	return string(j[0]-32) + j[1:] + " " + QuantiemeFR(t)
}

// PeutModifier : un parent modifie tout ; les autres, ce qu'ils ont créé.
func PeutModifier(c *Contexte, creePar int64, connu bool) bool {
	return c.EstParent() || (connu && creePar == c.Membre.ID)
}

// MemoRequete garde le dernier résultat calculé pour une requête (un
// Contexte) : sur l'accueil, la tuile et le bloc d'un même module demandent
// la même chose l'un après l'autre, le calcul n'est fait qu'une fois.
// Une seule case : une autre requête la remplace (jamais de mémoire qui gonfle).
type MemoRequete[T any] struct {
	mu  sync.Mutex
	c   *Contexte
	v   T
	err error
}

// Lire renvoie le résultat déjà calculé pour ce Contexte, sinon appelle f.
func (m *MemoRequete[T]) Lire(c *Contexte, f func() (T, error)) (T, error) {
	m.mu.Lock()
	if m.c == c && c != nil {
		v, err := m.v, m.err
		m.mu.Unlock()
		return v, err
	}
	m.mu.Unlock()
	v, err := f()
	m.mu.Lock()
	m.c, m.v, m.err = c, v, err
	m.mu.Unlock()
	return v, err
}

// IDMembre : le membre de la requête, pour une colonne « qui l'a fait »
// (vide s'il quitte la famille).
func IDMembre(c *Contexte) sql.NullInt64 {
	return sql.NullInt64{Int64: c.Membre.ID, Valid: c.Membre.ID != 0}
}

// Periode : « Mardi 12 décembre », « Du 12 au 15 décembre », « Du 30
// décembre au 2 janvier » (dates AAAA-MM-JJ ; vide si elles sont illisibles).
func Periode(du, au string, maintenant time.Time) string {
	d, err1 := time.Parse("2006-01-02", du)
	f, err2 := time.Parse("2006-01-02", au)
	if err1 != nil || err2 != nil {
		return ""
	}
	fin := QuantiemeFR(f) + " " + MoisFR(f.Month())
	if f.Year() != maintenant.Year() {
		fin += " " + strconv.Itoa(f.Year())
	}
	switch {
	case du == au:
		return DateLongueAn(d, maintenant)
	case d.Month() == f.Month() && d.Year() == f.Year():
		return "Du " + QuantiemeFR(d) + " au " + fin
	}
	return "Du " + QuantiemeFR(d) + " " + MoisFR(d.Month()) + " au " + fin
}

// Enumerer : « Léa », « Léa et Paul », « Léa, Paul et Tom ».
func Enumerer(l []string) string {
	if len(l) < 2 {
		return strings.Join(l, "")
	}
	return strings.Join(l[:len(l)-1], ", ") + " et " + l[len(l)-1]
}
