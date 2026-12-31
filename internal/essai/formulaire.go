// SPDX-License-Identifier: GPL-3.0-or-later

package essai

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

var (
	reChamp   = regexp.MustCompile(`(?s)<input\b[^>]*>|<select\b[^>]*>.*?</select>|<textarea\b[^>]*>.*?</textarea>`)
	reOption  = regexp.MustCompile(`<option\b[^>]*>`)
	reContenu = regexp.MustCompile(`(?s)^<textarea\b[^>]*>(.*)</textarea>$`)
)

// attribut : la valeur d'un attribut (vrai : présent).
func attribut(balise, nom string) (string, bool) {
	m := regexp.MustCompile(`\s` + nom + `(?:="([^"]*)")?(?:[\s>/]|$)`).FindStringSubmatch(balise)
	if m == nil {
		return "", false
	}
	return html.UnescapeString(m[1]), true
}

// Formulaire : ce que le navigateur enverrait pour le formulaire de cette
// adresse, sans rien changer (page restée ouverte : changer un seul champ,
// puis l'envoyer avec PostValeurs).
func Formulaire(t *testing.T, page, action string) url.Values {
	t.Helper()
	i := strings.Index(page, `action="`+action+`"`)
	if i < 0 {
		i = strings.Index(page, `hx-post="`+action+`"`)
	}
	if i < 0 {
		t.Fatalf("formulaire %s absent de la page", action)
	}
	page, _, _ = strings.Cut(page[i:], "</form>")
	v := url.Values{}
	for _, champ := range reChamp.FindAllString(page, -1) {
		balise := champ[:strings.Index(champ, ">")+1]
		nom, _ := attribut(balise, "name")
		if nom == "" {
			continue
		}
		valeur, _ := attribut(balise, "value")
		switch genre, _ := attribut(balise, "type"); {
		case strings.HasPrefix(champ, "<textarea"):
			valeur = html.UnescapeString(reContenu.FindStringSubmatch(champ)[1])
		case strings.HasPrefix(champ, "<select"):
			for k, o := range reOption.FindAllString(champ, -1) {
				if _, choisie := attribut(o, "selected"); choisie || k == 0 {
					valeur, _ = attribut(o, "value")
				}
			}
		case genre == "checkbox" || genre == "radio":
			if _, coche := attribut(balise, "checked"); !coche {
				continue
			}
		}
		v.Add(nom, valeur)
	}
	return v
}
