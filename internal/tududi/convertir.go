// SPDX-License-Identifier: GPL-3.0-or-later

package tududi

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/repetition"
	"familycocon/internal/riche"
)

const (
	formatHeure = "15:04"
	formatJour  = "02/01/2006"
)

// jourDe : le jour d'une échéance sans heure. Tududi garde la fin de la
// journée, dans le fuseau de l'utilisateur ; les vieilles versions, minuit UTC.
func jourDe(i instant, fuseau *time.Location) time.Time {
	t := i.Time
	if h, m, s := t.Clock(); h != 0 || m != 0 || s != 0 {
		t = t.In(fuseau)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// regleDe traduit la répétition d'une tâche. depart : son échéance (ou
// aujourd'hui) ; ecart : ce qui n'est pas pareil qu'avant (vide : rien).
func regleDe(t tache, depart, aujourdhui time.Time) (r repetition.Regle, ecart string) {
	n := max(t.Intervalle.entier(), 1)
	r = repetition.Regle{Type: repetition.Tous, N: n, Depuis: repetition.CleJour(depart)}
	var limite int
	switch t.Repetition {
	case "", "none":
		return repetition.Regle{}, ""
	case "daily":
		r.Unite, limite = repetition.UniteJours, 365
		if n == 1 && !bool(t.ApresFaite) && !depart.After(aujourdhui) {
			return repetition.Regle{Type: repetition.Jour}, ""
		}
	case "weekly":
		r.Unite, limite = repetition.UniteSemaines, 52
		var jours [8]bool
		nb, seul := 0, 0
		liste := t.Jours
		if len(liste) == 0 {
			liste = nombres{t.Jour}
		}
		for _, j := range liste {
			if !j.ok || j.v < 0 || j.v > 6 {
				continue
			}
			// Dimanche : 0 là-bas, 7 ici.
			if k := (j.entier()+6)%7 + 1; !jours[k] {
				jours[k] = true
				nb, seul = nb+1, k
			}
		}
		if nb > 1 && !bool(t.ApresFaite) {
			r = repetition.Regle{Type: repetition.Jours, Jours: jours}
			if n > 1 {
				ecart = fmt.Sprintf("revenait toutes les %d semaines, plusieurs jours : chaque semaine ici", n)
			} else if depart.After(aujourdhui.AddDate(0, 0, 7)) {
				ecart = "commence tout de suite (prévue à partir du " + depart.Format(formatJour) + ")"
			}
			return r, ecart
		}
		if nb == 1 && !bool(t.ApresFaite) {
			for repetition.NumeroJour(depart) != seul {
				depart = depart.AddDate(0, 0, 1)
			}
			r.Depuis = repetition.CleJour(depart)
		}
	case "monthly", "monthly_last_day", "monthly_weekday":
		r.Unite, limite = repetition.UniteMois, 60
		j := t.JourMois.entier()
		if !t.JourMois.ok || j == 0 || j > 31 {
			j = depart.Day()
		}
		if j < 0 || t.Repetition == "monthly_last_day" {
			j = 31 // le dernier jour, dans un mois plus court
		}
		switch {
		case t.Repetition == "monthly_weekday":
			ecart = "revenait un jour de semaine précis du mois (le 2e mardi…) : ici, le " + depart.Format("2") + " du mois"
		case n == 1 && !bool(t.ApresFaite):
			return repetition.Regle{Type: repetition.JourDuMois, N: j, Depuis: r.Depuis}, ""
		case j == 31 && !bool(t.ApresFaite):
			ecart = "revenait le dernier jour du mois : ici, le " + depart.Format("2") + " du mois"
		}
	default:
		return repetition.Regle{}, "répétition inconnue (" + couper(string(t.Repetition), 30) + ") : une seule fois ici"
	}
	if t.ApresFaite {
		r.Type = repetition.Apres
	}
	if r.N > limite {
		r.N, ecart = limite, fmt.Sprintf("revenait tous les %d : %d au plus ici", n, limite)
	}
	return r, ecart
}

// --- Textes ---

var (
	reSouligne = regexp.MustCompile(`(^|[^\w_])__([^_\s](?:[^_\n]*[^_\s])?)__([^\w_]|$)`)
	reBloc     = regexp.MustCompile("^\\s*(```+|~~~+)")
	reEncadre  = regexp.MustCompile(`(?m)^(\s*>\s*)\[!(\w+)\][+-]?\s*`)
	reImage    = regexp.MustCompile(`!\[([^\]\n]*)\]\((/[^)\s]*|[^):\s]*)\)`)
	reCode     = regexp.MustCompile("`[^`\n]+`")
	rePlus     = regexp.MustCompile(`https?://\S+|\+\+`)
	rePhoto    = regexp.MustCompile(`(?m)^(\s*)\[(photo \d+\]\s*)$`)
)

var nomsEncadres = map[string]string{"NOTE": "Note", "TIP": "Astuce", "WARNING": "Attention", "IMPORTANT": "Important", "DANGER": "Danger"}

// markdown : le texte de Tududi, avec les signes de l'appli (voir riche). Le
// code est laissé comme il est écrit.
func markdown(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out, suite []string
	vider := func() {
		if len(suite) > 0 {
			out = append(out, markdownSimple(strings.Join(suite, "\n")))
			suite = nil
		}
	}
	bloc := ""
	for _, l := range strings.Split(s, "\n") {
		m := reBloc.FindStringSubmatch(l)
		switch {
		case bloc == "" && m != nil:
			vider()
			bloc = m[1]
		case bloc != "" && m != nil && strings.HasPrefix(m[1], bloc):
			bloc = ""
		case bloc == "":
			suite = append(suite, l)
		case strings.TrimSpace(l) == "":
			out = append(out, "")
		case strings.Contains(l, "`"):
			out = append(out, riche.Echapper(l))
		default:
			debut := l[:len(l)-len(strings.TrimLeft(l, " \t"))]
			out = append(out, debut+"`"+strings.TrimSpace(l)+"`")
		}
	}
	vider()
	return strings.Trim(strings.Join(out, "\n"), "\n")
}

func markdownSimple(s string) string {
	// Le code sort le temps de la traduction (un caractère privé à sa place).
	s = strings.ReplaceAll(s, "\ue000", "")
	var codes []string
	s = reCode.ReplaceAllStringFunc(s, func(c string) string {
		codes = append(codes, c)
		return "\ue000"
	})
	s = reImage.ReplaceAllString(s, "🖼️ $1 (fichier joint)")
	s = reEncadre.ReplaceAllStringFunc(s, func(m string) string {
		p := reEncadre.FindStringSubmatch(m)
		nom := nomsEncadres[strings.ToUpper(p[2])]
		if nom == "" {
			nom = p[2]
		}
		return p[1] + "**" + nom + "** "
	})
	// « C++ » : pas du souligné (les adresses restent telles quelles).
	s = rePlus.ReplaceAllStringFunc(s, func(m string) string {
		if m == "++" {
			return `\+\+`
		}
		return m
	})
	s = rePhoto.ReplaceAllString(s, `$1\[$2`)
	s = reSouligne.ReplaceAllString(s, "$1**$2**$3")
	// Seules les fins de ligne du collage sont enlevées : les remettre.
	s = riche.DepuisCollage(s)
	for _, c := range codes {
		s = strings.Replace(s, "\ue000", c, 1)
	}
	return s
}

// uneLigne : un nom sur une ligne, sans signe de mise en forme, pour une
// phrase écrite par la reprise.
func uneLigne[T ~string](s T) string {
	return riche.Echapper(strings.Join(strings.Fields(string(s)), " "))
}

func longueur(s string) int { return utf8.RuneCountInString(s) }

// couper à n caractères (« … » compris).
func couper(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// decouper un texte long en morceaux de n caractères au plus, entre deux
// lignes quand c'est possible. Rien n'est perdu.
func decouper(s string, n int) []string {
	var out []string
	r := []rune(s)
	for len(r) > n {
		k := n
		for i := n; i > n/2; i-- {
			if r[i-1] == '\n' {
				k = i
				break
			}
		}
		out = append(out, strings.TrimRight(string(r[:k]), "\n"))
		for r = r[k:]; len(r) > 0 && r[0] == '\n'; r = r[1:] {
		}
	}
	if len(r) > 0 || len(out) == 0 {
		out = append(out, string(r))
	}
	return out
}

// avecInfos : le texte, puis les informations sans place ici (étiquettes…).
func avecInfos(corps string, infos []string) string {
	corps = strings.TrimSpace(corps)
	if len(infos) == 0 {
		return corps
	}
	return strings.TrimSpace(corps + "\n\n" + strings.Join(infos, "\n"))
}
