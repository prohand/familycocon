// SPDX-License-Identifier: GPL-3.0-or-later

package abonnements

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/repetition"
	"familycocon/internal/texte"
)

// ---------- Prochains prélèvements ----------

const (
	joursProchains = 30 // jours montrés
	prochainsVus   = 5  // lignes montrées, le reste derrière « Voir les autres »
)

// prelevement : une ligne de « 30 prochains jours ».
type prelevement struct {
	Ligne
	Jour string // « 2026-12-29 »
	Date string // « Dans 3 jours · 29/12 »
	Du   int64  // montant ce jour-là (le nouveau, s'il a changé)
}

// prochains : ce qui sera prélevé d'ici 30 jours, dans l'ordre, et le total.
// Ce qui est tombé aujourd'hui est déjà dans le budget : pas compté ici.
func prochains(l []Ligne, maintenant time.Time) ([]prelevement, int64) {
	du, au := repetition.CleJour(maintenant), repetition.CleJour(maintenant.AddDate(0, 0, joursProchains))
	var out []prelevement
	var total int64
	for _, x := range l {
		rec := recurrence(x.ListeAbonnementsRow)
		for range joursProchains + 1 { // une fois par jour au plus : la boucle finit toujours
			j, ok := budget.Prochaine(rec)
			cle := repetition.CleJour(j)
			if !ok || cle > au {
				break
			}
			rec.Faites++
			if cle < du { // en retard, à confirmer dans le budget
				continue
			}
			jour := time.Date(j.Year(), j.Month(), j.Day(), 0, 0, 0, 0, maintenant.Location())
			p := prelevement{Ligne: x, Jour: cle, Date: appli.Quand(jour, maintenant), Du: budget.MontantDu(rec, cle)}
			if strings.HasPrefix(p.Date, "Dans ") {
				p.Date += " · " + appli.DateCourte(jour, maintenant)
			}
			out = append(out, p)
			total += p.Du
		}
	}
	slices.SortStableFunc(out, func(a, b prelevement) int { return cmp.Compare(a.Jour, b.Jour) })
	return out, total
}

// ---------- Image devinée ----------

const imageDefaut = "📺"

// images : des mots du nom et l'image qui va avec ; la première trouvée gagne.
var images = []struct {
	emoji string
	mots  []string
}{
	{"📱", []string{"mobile", "telephone", "forfait", "portable", "sim"}},
	{"🖨️", []string{"imprimante", "ink", "encre", "cartouche"}},
	{"🌐", []string{"internet", "box", "fibre", "adsl", "domaine", "vpn", "ndd"}},
	{"🖥️", []string{"serveur", "vps", "hebergement", "hebergeur", "nas", "proxy"}},
	{"☁️", []string{"cloud", "icloud", "icloud+", "drive", "dropbox", "sauvegarde", "backup", "stockage"}},
	{"🎵", []string{"musique", "spotify", "deezer", "music"}},
	{"🎮", []string{"jeu", "jeux", "game", "gamepass", "playstation", "xbox", "nintendo", "steam"}},
	{"📰", []string{"journal", "presse", "magazine", "news"}},
	{"📚", []string{"livre", "livres", "lecture", "kindle", "audible"}},
	{"🏋️", []string{"sport", "fitness", "gym", "salle", "piscine"}},
	{"🚗", []string{"auto", "voiture", "parking", "peage", "telepeage"}},
	{"🐶", []string{"chien", "chat", "croquettes", "animal", "animaux"}},
	{"🍼", []string{"assmat", "nounou", "creche", "bebe"}},
	{"🛡️", []string{"assurance", "mutuelle", "antivirus", "alarme", "protection"}},
	{"🔥", []string{"gaz", "chauffage", "chaudiere"}},
	{"💡", []string{"electricite", "edf", "energie"}},
	{"💧", []string{"eau"}},
	{"🏦", []string{"banque", "compte", "patrimoine", "bourse"}},
	{"💳", []string{"carte"}},
	{"📦", []string{"prime", "livraison", "colis"}},
	{"🏠", []string{"loyer", "maison", "logement"}},
}

// image : l'image choisie ou, si c'est celle de départ, une qui va avec le
// nom (« Forfait mobile » → 📱). Rien trouvé : 📺, comme avant.
func image(emoji, nom string) string {
	if emoji != imageDefaut {
		return emoji
	}
	mots := strings.FieldsFunc(texte.Plier(nom), func(r rune) bool { return strings.ContainsRune(" /-_.,:;()'’&", r) })
	for _, x := range images {
		for _, m := range mots {
			if slices.Contains(x.mots, m) {
				return x.emoji
			}
		}
	}
	return emoji
}
