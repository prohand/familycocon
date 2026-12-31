// SPDX-License-Identifier: GPL-3.0-or-later

package riche

import (
	"html"
	"regexp"
	"slices"
	"strings"
)

// Texte collé depuis une autre appli (Méli-Mélo, Joplin, un éditeur
// Markdown…) : souvent du Markdown mêlé de balises HTML
// (« **<u>Pneu :</u>** », « ![](attachment:680) »). DepuisCollage le
// ramène à nos signes ; HTML le met ensuite en forme.

var (
	reImageMD   = regexp.MustCompile(`!\[([^\]\n]*)\]\(([^)\s]*)[^)]*\)`)
	reLienHTML  = regexp.MustCompile(`(?is)<a\s[^>]*href\s*=\s*["']([^"']+)["'][^>]*>(.*?)</a\s*>`)
	reTitreHTML = regexp.MustCompile(`(?i)<h([1-6])\b[^>]*>`)
	// Une vraie balise, ou un commentaire : pas « poids < 10 kg… > 10 kg »
	// ni « Jean <jean@exemple.fr> », gardés tels quels.
	reBalise = regexp.MustCompile(`(?s)<!--.*?-->|<[!?][^>]{0,500}>|</?[a-zA-Z][a-zA-Z0-9:-]*(?:\s[^>]{0,500})?/?>`)
	// « <https://…> » : une adresse seule, en Markdown.
	reAdresseSeule = regexp.MustCompile(`<(https?://[^<>\s]+)>`)
	// *italique* (une étoile, pas « ** », pas une puce « * »).
	reEtoile = regexp.MustCompile(`(^|[^*\w])\*([^*\s\n](?:[^*\n]*[^*\s\n])?)\*([^*\w]|$)`)
	// Balises de mise en forme → nos signes.
	balises = []balise{
		nouvelleBalise("b|strong", "**"),
		nouvelleBalise("i|em", "_"),
		nouvelleBalise("u|ins", "++"),
		nouvelleBalise("s|strike|del", "~~"),
		nouvelleBalise("code", "`"),
	}
	// Une entité entière (« &eacute; »). Sans « ; », html.UnescapeString en voit
	// aussi dans les adresses : « ?a=1&section=2 » devenait « ?a=1§ion=2 ».
	reEntite = regexp.MustCompile(`&#?[a-zA-Z0-9]+;`)
	// Markdown que nous n'avons pas : « #### » (trois niveaux ici), « ***fort*** ».
	reTitreMD   = regexp.MustCompile(`(?m)^([ \t]*)#{4,6} `)
	reTroisEt   = regexp.MustCompile(`\*\*\*([^*\s](?:[^*\n]*[^*\s])?)\*\*\*`)
	finsDeLigne = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|li|h[1-6]|blockquote|tr)\s*>`)
)

// balise : re, la balise seule ; paire, du début à la fin.
type balise struct {
	re, paire *regexp.Regexp
	signe     string
}

func nouvelleBalise(noms, signe string) balise {
	return balise{regexp.MustCompile(`(?i)</?(?:` + noms + `)\b[^>]*>`),
		regexp.MustCompile(`(?is)<(?:` + noms + `)\b[^>]*>(.*?)</(?:` + noms + `)\s*>`), signe}
}

// reDebutLigne : ce qui reste devant le signe (puce, citation, titre, espaces).
var reDebutLigne = regexp.MustCompile(`^\s*(?:(?:-|>|#{1,3}) )?\s*`)

// parLigne met le signe autour de chaque ligne : nos signes ne passent pas à la
// ligne suivante. Rien autour d'une ligne vide, les espaces restent dehors.
func parLigne(s, signe string) string {
	l := strings.Split(s, "\n")
	for i, x := range l {
		debut := reDebutLigne.FindString(x)
		texte := strings.TrimRight(x[len(debut):], " \t\r")
		if texte != "" {
			l[i] = debut + signe + texte + signe + x[len(debut)+len(texte):]
		}
	}
	return strings.Join(l, "\n")
}

// DepuisCollage : le texte collé, avec nos signes à la place des balises.
func DepuisCollage(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	// Images : une adresse web devient un lien ; une pièce jointe d'une
	// autre appli (« attachment:… ») ne peut pas venir : on le dit.
	s = reImageMD.ReplaceAllStringFunc(s, func(m string) string {
		p := reImageMD.FindStringSubmatch(m)
		if adresseOK(p[2]) {
			nom := strings.TrimSpace(p[1])
			if nom == "" {
				nom = "image"
			}
			return "[🖼️ " + nom + "](" + p[2] + ")"
		}
		return "🖼️ (image à coller à part)"
	})
	s = reLienHTML.ReplaceAllString(s, "[$2]($1)")
	s = reTitreHTML.ReplaceAllStringFunc(s, func(m string) string {
		n := int(reTitreHTML.FindStringSubmatch(m)[1][0] - '0')
		return "\n" + strings.Repeat("#", min(n, 3)) + " "
	})
	s = regexp.MustCompile(`(?i)<li\b[^>]*>`).ReplaceAllString(s, "- ")
	s = regexp.MustCompile(`(?i)<blockquote\b[^>]*>`).ReplaceAllString(s, "> ")
	s = regexp.MustCompile(`(?i)<hr\s*/?>`).ReplaceAllString(s, "\n---\n")
	s = finsDeLigne.ReplaceAllString(s, "\n")
	// Les autres balises (span, p, ul…) d'abord : seulement leur texte.
	s = reBalise.ReplaceAllStringFunc(s, func(m string) string {
		if !strings.HasPrefix(m, "<!") && slices.ContainsFunc(balises, func(b balise) bool { return b.re.MatchString(m) }) {
			return m
		}
		return ""
	})
	for _, b := range balises {
		s = b.paire.ReplaceAllStringFunc(s, func(m string) string {
			return parLigne(b.paire.FindStringSubmatch(m)[1], b.signe)
		})
		s = b.re.ReplaceAllString(s, b.signe)
	}
	s = reAdresseSeule.ReplaceAllString(s, "$1")
	s = reEntite.ReplaceAllStringFunc(s, html.UnescapeString)
	s = strings.ReplaceAll(s, " ", " ")
	s = reTitreMD.ReplaceAllString(s, "$1### ")
	s = reTroisEt.ReplaceAllString(s, "**_${1}_**")
	// *italique* → _italique_ (deux fois : deux mots qui se suivent).
	for range 2 {
		s = reEtoile.ReplaceAllString(s, "${1}_${2}_${3}")
	}
	return strings.Trim(s, "\n")
}
