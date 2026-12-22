// SPDX-License-Identifier: GPL-3.0-or-later

// Package allergies : prévient quand un plat contient quelque chose qu'un
// membre ne peut pas manger. Lu par les menus et les recettes.
//
// Deux endroits disent qui est allergique à quoi, et les deux comptent :
//   - le champ « Allergies alimentaires » de la fiche urgence (« arachide,
//     lait »), où l'on peut écrire n'importe quel aliment ;
//   - le texte libre « Santé » d'un enfant (« Allergique aux arachides »),
//     où seuls les allergènes connus ci-dessous sont reconnus.
//
// Ce n'est qu'une recherche de mots : elle peut rater un ingrédient caché
// (sauce toute faite, « peut contenir… »). Les pages le disent.
package allergies

import (
	"context"
	"slices"
	"strings"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/donnees"
)

// allergene : une famille d'aliments, d'après les 14 allergènes que les
// étiquettes doivent signaler dans l'Union européenne.
type allergene struct {
	nom string
	// noms : comment on l'écrit dans la fiche, en plus des mots.
	noms []string
	// mots : les aliments qui en contiennent (ou presque toujours).
	mots []string
	// sauf : ce qui y ressemble sans en être (« lait de coco »).
	sauf []string
	// sans : « sans gluten » dans la ligne : pas d'alerte.
	sans []string
}

var connus = []allergene{
	{nom: "gluten", noms: []string{"gluten", "coeliaque"},
		mots: []string{"blé", "farine", "pain", "baguette", "pâte", "nouille", "spaghetti", "macaroni", "coquillette", "tagliatelle", "penne", "lasagne", "ravioli", "gnocchi",
			"semoule", "boulgour", "couscous", "épeautre", "seigle", "orge", "avoine", "chapelure", "pané", "biscuit", "gâteau", "brioche", "croissant", "crêpe", "pizza", "quiche",
			"tarte", "cake", "crouton", "biscotte", "seitan", "bière", "tortilla", "wrap", "pancake", "gaufre", "beignet", "béchamel"},
		sauf: []string{"farine de riz", "farine de maïs", "farine de sarrasin", "farine de châtaigne", "farine de pois chiche", "farine de coco", "nouille de riz", "vermicelle de riz",
			"galette de riz", "galette de sarrasin", "pâte d'arachide", "pâte de curry", "pâte de sésame", "tortilla de maïs"},
		sans: []string{"gluten", "blé"}},
	{nom: "crustacés", noms: []string{"crustacé", "fruit de mer"},
		mots: []string{"crevette", "crabe", "homard", "langouste", "langoustine", "écrevisse", "gambas", "surimi", "paella"}},
	{nom: "œuf", noms: []string{"oeuf"},
		mots: []string{"oeuf", "omelette", "mayonnaise", "mayo", "meringue", "quiche", "crêpe", "flan", "gaufre", "pancake", "brioche", "gâteau", "île flottante", "carbonara", "tiramisu", "aïoli"},
		sans: []string{"oeuf"}},
	{nom: "poisson", noms: []string{"poisson"},
		mots: []string{"poisson", "saumon", "cabillaud", "colin", "thon", "sardine", "maquereau", "truite", "dorade", "anchois", "merlu", "lieu noir", "hareng", "surimi", "nuoc mam", "tarama", "brandade", "morue"},
		sans: []string{"poisson"}},
	{nom: "arachide", noms: []string{"arachide", "cacahuète", "cacahouète"},
		mots: []string{"arachide", "cacahuète", "cacahouète", "cacahuete", "peanut", "satay", "saté", "mafé"},
		sans: []string{"arachide", "cacahuète"}},
	{nom: "soja", noms: []string{"soja"}, mots: []string{"soja", "tofu", "edamame", "miso", "tempeh", "shoyu", "teriyaki"}, sans: []string{"soja"}},
	{nom: "lait", noms: []string{"lait", "lactose", "laitage", "produit laitier", "plv", "aplv"},
		mots: []string{"lait", "beurre", "crème", "fromage", "yaourt", "yogourt", "gruyère", "emmental", "comté", "mozzarella", "parmesan", "camembert", "raclette", "reblochon", "roquefort",
			"cheddar", "chèvre", "feta", "ricotta", "mascarpone", "béchamel", "gratin", "petit suisse", "fondue", "tartiflette", "pizza", "quiche", "crêpe", "croque monsieur", "tiramisu",
			"glace", "nutella", "pâte à tartiner", "purée", "bleu d'auvergne", "saint nectaire", "boursin", "brie", "mimolette", "cantal", "halloumi", "burrata"},
		sauf: []string{"lait de coco", "crème de coco", "lait d'amande", "lait de riz", "lait d'avoine", "lait de soja", "crème de soja", "crème de riz", "crème d'avoine", "yaourt au soja",
			"yaourt de soja", "beurre de cacahuète", "beurre de cacahouète", "beurre de cacao", "beurre d'amande", "beurre d'arachide", "crème de marron", "crème de sésame",
			"purée de sésame", "purée d'amande", "purée de noisette", "purée de tomate", "purée de cacahuète"},
		sans: []string{"lait"}},
	{nom: "fruits à coque", noms: []string{"fruit à coque", "noix"},
		mots: []string{"noix", "noisette", "amande", "cajou", "pistache", "pécan", "macadamia", "praline", "praliné", "pralin", "nutella", "pâte à tartiner", "frangipane", "massepain", "nougat", "pesto", "marzipan"},
		sauf: []string{"noix de coco", "noix de muscade", "noix de saint jacques", "noix de st jacques", "noix de veau", "noix de porc", "noix de jambon", "noix de boeuf", "noix de beurre", "pomme noisette"},
		sans: []string{"noix", "fruit à coque"}},
	{nom: "céleri", noms: []string{"céleri"}, mots: []string{"céleri", "bouillon cube", "cube de bouillon"}},
	{nom: "moutarde", noms: []string{"moutarde"}, mots: []string{"moutarde", "vinaigrette", "mayonnaise", "mayo"}, sans: []string{"moutarde"}},
	{nom: "sésame", noms: []string{"sésame"}, mots: []string{"sésame", "tahin", "tahini", "houmous", "gomasio", "falafel"}},
	{nom: "sulfites", noms: []string{"sulfite"}, mots: []string{"sulfite", "vin", "vin blanc", "vin rouge", "abricot sec", "fruit sec"}},
	{nom: "lupin", noms: []string{"lupin"}, mots: []string{"lupin"}},
	{nom: "mollusques", noms: []string{"mollusque", "fruit de mer", "coquillage"},
		mots: []string{"moule", "huître", "calamar", "calmar", "encornet", "seiche", "poulpe", "bulot", "palourde", "coque de mer", "saint jacques", "st jacques", "escargot", "paella"}},
}

// Tout est comparé sous la même forme : sans accents, au singulier, un espace
// entre les mots.
func init() {
	for i := range connus {
		for _, l := range [][]string{connus[i].noms, connus[i].mots, connus[i].sauf, connus[i].sans} {
			for j, s := range l {
				l[j] = cle(s)
			}
		}
	}
	for i, s := range negations {
		negations[i] = cle(s)
	}
}

// motSans : « sans », sous sa forme comparée.
var motSans = cle("sans")

// ponctuation : remplacée par un espace.
var ponctuation = strings.NewReplacer("'", " ", "’", " ", "(", " ", ")", " ", ":", " ", ",", " ", ";", " ", ".", " ", "!", " ", "?", " ", "/", " ", "-", " ", "+", " ", "«", " ", "»", " ", "\"", " ", "\n", " ", "\t", " ", " ", " ")

// cle : « Beurre d'arachides » → « beurre d arachide ».
func cle(s string) string { return courses.Cle(ponctuation.Replace(s)) }

// contient : texte (déjà en clé) contient-il ce mot entier (ou ces mots) ?
func contient(texte, mot string) bool {
	return mot != "" && strings.Contains(" "+texte+" ", " "+mot+" ")
}

// terme : une chose à éviter.
type terme struct {
	nom              string
	mots, sauf, sans []string
}

// ecarte : la ligne dit « sans gluten » (ou sans lait, sans œuf…).
func (t terme) ecarte(ligne string) bool {
	s := cle(ligne)
	return slices.ContainsFunc(t.sans, func(x string) bool { return contient(s, motSans+" "+x) })
}

// trouve : cette ligne en contient-elle ?
func (t terme) trouve(ligne string) bool {
	if t.ecarte(ligne) {
		return false
	}
	s := " " + cle(ligne) + " "
	for _, x := range t.sauf {
		s = strings.ReplaceAll(s, " "+x+" ", " | ")
	}
	return slices.ContainsFunc(t.mots, func(m string) bool { return strings.Contains(s, " "+m+" ") })
}

func (x allergene) terme() terme { return terme{x.nom, x.mots, x.sauf, x.sans} }

// reconnus : les allergènes connus dont parle ce bout de texte. tout : aussi
// par le nom d'un aliment (« saumon » : poisson).
func reconnus(texte string, tout bool) []terme {
	var out []terme
	s := cle(texte)
	for _, x := range connus {
		dit := slices.ContainsFunc(x.noms, func(m string) bool {
			// « noix de coco » n'est pas « noix ».
			return contient(s, m) && !slices.ContainsFunc(x.sauf, func(e string) bool { return contient(s, e) })
		})
		if dit || tout && x.terme().trouve(texte) {
			out = append(out, x.terme())
		}
	}
	return out
}

// vides : mots qui ne disent pas de quoi il s'agit.
var vides = []string{"allergie", "allergique", "intolerance", "intolerant", "intolerante", "alimentaire", "a", "au", "aux", "la", "le", "les", "l", "d", "de", "du", "des", "en", "et", "tout", "toute"}

// lireChamp : « arachides, kiwi et lait ». Un aliment inconnu (« kiwi ») est
// cherché tel quel.
func lireChamp(texte string) []terme {
	var out []terme
	for _, bout := range strings.FieldsFunc(texte, func(r rune) bool { return strings.ContainsRune(",;/\n+", r) }) {
		for _, s := range strings.Split(bout, " et ") {
			if l := reconnus(s, true); len(l) > 0 {
				out = append(out, l...)
				continue
			}
			mots := strings.Fields(cle(s))
			for len(mots) > 0 && (slices.Contains(vides, mots[0]) || slices.Contains(vides, strings.TrimSuffix(mots[0], "x"))) {
				mots = mots[1:]
			}
			if m := strings.Join(mots, " "); m != "" {
				out = append(out, terme{nom: m, mots: []string{m}})
			}
		}
	}
	return out
}

// negations : « pas d'allergie connue » n'est pas une allergie.
var negations = []string{"pas d allergie", "pas allergique", "aucune allergie", "sans allergie", "plus allergique", "plus d allergie", "non allergique", "pas d intolerance", "pas intolerant", "aucune intolerance"}

// lireSante : les allergènes connus du texte libre, dans une phrase qui parle
// d'allergie ou d'intolérance.
func lireSante(texte string) []terme {
	var out []terme
	for _, phrase := range strings.FieldsFunc(texte, func(r rune) bool { return strings.ContainsRune(".;\n", r) }) {
		parle := false // « Allergique aux œufs, arachides » : la suite compte aussi
		for _, bout := range strings.Split(strings.ReplaceAll(phrase, " mais ", ","), ",") {
			s := cle(bout)
			switch {
			case slices.ContainsFunc(negations, func(n string) bool { return contient(s, n) }):
				parle = false
			case strings.Contains(s, "allerg") || strings.Contains(s, "intoler"):
				parle = true
			}
			if parle {
				out = append(out, reconnus(bout, false)...)
			}
		}
	}
	return out
}

// Personne : un membre et ce qu'il doit éviter.
type Personne struct {
	ID     int64
	Nom    string
	termes []terme
}

// Noms : « arachide, lait ».
func (p Personne) Noms() string {
	var l []string
	for _, t := range p.termes {
		l = append(l, t.nom)
	}
	return strings.Join(l, ", ")
}

// Pour : ce que ce membre évite, d'après les deux textes.
func Pour(m donnees.Membre, champ, sante string) Personne {
	p := Personne{ID: m.ID, Nom: m.Nom}
	for _, t := range append(lireChamp(champ), lireSante(sante)...) {
		if !slices.ContainsFunc(p.termes, func(x terme) bool { return x.nom == t.nom }) {
			p.termes = append(p.termes, t)
		}
	}
	return p
}

// Famille : les membres qui ont une allergie alimentaire.
func Famille(ctx context.Context, a *appli.App, c *appli.Contexte) ([]Personne, error) {
	champs, err := a.Q.AllergiesFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	sante, err := a.Q.SanteFamille(ctx, c.Famille.ID)
	if err != nil || len(champs) == 0 && len(sante) == 0 {
		return nil, err
	}
	membres, err := a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	parChamp, parSante := map[int64]string{}, map[int64]string{}
	for _, x := range champs {
		parChamp[x.MembreID] = x.Texte
	}
	for _, x := range sante {
		parSante[x.MembreID] = x.Sante
	}
	var out []Personne
	for _, m := range membres {
		if p := Pour(m, parChamp[m.ID], parSante[m.ID]); len(p.termes) > 0 {
			out = append(out, p)
		}
	}
	return out, nil
}

// Alerte : « Léa : arachide » (dans « beurre de cacahuète »).
type Alerte struct {
	Qui, Quoi string
	Dans      string // la ligne, ou le nom du plat
}

// Chercher : ce qui pose problème dans un plat (son nom, puis ses
// ingrédients, un par ligne).
func Chercher(l []Personne, nom, ingredients string) []Alerte {
	if len(l) == 0 {
		return nil
	}
	lignes := strings.Split(ingredients, "\n")
	var out []Alerte
	for _, p := range l {
		for _, t := range p.termes {
			// Les ingrédients d'abord : plus précis que le nom du plat, qui ne
			// compte plus si l'un d'eux dit « sans gluten » (« Pâtes »).
			if i := slices.IndexFunc(lignes, t.trouve); i >= 0 {
				out = append(out, Alerte{Qui: p.Nom, Quoi: t.nom, Dans: strings.TrimSpace(lignes[i])})
			} else if t.trouve(nom) && !slices.ContainsFunc(lignes, t.ecarte) {
				out = append(out, Alerte{Qui: p.Nom, Quoi: t.nom, Dans: nom})
			}
		}
	}
	return out
}

// Texte : « Léa : arachide, lait ; Tom : œuf ».
func Texte(l []Alerte) string {
	var b strings.Builder
	qui := ""
	for _, x := range l {
		switch {
		case x.Qui == qui:
			b.WriteString(", ")
		case qui != "":
			b.WriteString(" ; ")
			fallthrough
		default:
			b.WriteString(x.Qui + " : ")
		}
		b.WriteString(x.Quoi)
		qui = x.Qui
	}
	return b.String()
}
