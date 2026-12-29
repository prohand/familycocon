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
	"cmp"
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
			"tarte", "cake", "crouton", "biscotte", "seitan", "bière", "tortilla", "wrap", "pancake", "gaufre", "beignet", "béchamel",
			"vermicelle", "linguine", "fusilli", "farfalle", "rigatoni", "tortellini", "cannelloni", "conchiglie", "orecchiette", "pappardelle", "fettuccine", "crozet", "quenelle", "ramen", "udon",
			"cookie", "muffin", "madeleine", "brownie", "sablé", "spéculoos", "boudoir", "génoise", "crumble", "clafoutis", "éclair", "profiterole", "chouquette", "panettone", "donut", "churros",
			"burger", "hamburger", "cheeseburger", "sandwich", "hot dog", "toast", "panini", "pita", "naan", "bagel", "focaccia", "ciabatta", "bruschetta", "calzone", "croque monsieur", "croque madame",
			"tartelette", "tourte", "feuilleté", "feuille de brick", "filo", "samoussa", "panure", "nugget", "cordon bleu", "taboulé", "pilpil", "kamut", "malt", "sauce soja", "teriyaki"},
		sauf: []string{"farine de riz", "farine de maïs", "farine de sarrasin", "farine de châtaigne", "farine de pois chiche", "farine de coco", "nouille de riz", "vermicelle de riz",
			"galette de riz", "galette de sarrasin", "pâte d'arachide", "pâte de curry", "pâte de sésame", "tortilla de maïs", "vermicelle de soja"},
		sans: []string{"gluten", "blé"}},
	{nom: "crustacés", noms: []string{"crustacé", "fruit de mer"},
		mots: []string{"crevette", "crabe", "homard", "langouste", "langoustine", "écrevisse", "gambas", "surimi", "paella", "tourteau", "araignée de mer", "étrille", "scampi", "bisque"}},
	{nom: "œuf", noms: []string{"oeuf"},
		mots: []string{"oeuf", "omelette", "mayonnaise", "mayo", "meringue", "quiche", "crêpe", "flan", "gaufre", "pancake", "brioche", "gâteau", "île flottante", "carbonara", "tiramisu", "aïoli",
			"hollandaise", "béarnaise", "rémoulade", "soufflé", "clafoutis", "génoise", "macaron", "madeleine", "financier", "cookie", "muffin", "brownie", "cake", "profiterole", "éclair", "panettone",
			"frittata", "crème anglaise", "crème brûlée", "crème caramel", "crème pâtissière", "sabayon", "surimi"},
		sans: []string{"oeuf"}},
	{nom: "poisson", noms: []string{"poisson"},
		mots: []string{"poisson", "saumon", "cabillaud", "colin", "thon", "sardine", "maquereau", "truite", "dorade", "anchois", "merlu", "lieu noir", "hareng", "surimi", "nuoc mam", "tarama", "brandade", "morue",
			"daurade", "sole", "limande", "merlan", "lotte", "bar", "haddock", "églefin", "flétan", "turbot", "rouget", "raie", "espadon", "lieu jaune", "tilapia", "panga", "sandre", "brochet", "perche",
			"anguille", "bonite", "éperlan", "rollmops", "caviar", "bouillabaisse", "sushi", "sashimi", "maki", "ceviche", "pissaladière", "tapenade"},
		sans: []string{"poisson"}},
	{nom: "arachide", noms: []string{"arachide", "cacahuète", "cacahouète", "cacahuette", "cacahouette"},
		mots: []string{"arachide", "cacahuète", "cacahouète", "cacahuette", "cacahouette", "peanut", "satay", "saté", "mafé", "pad thaï"},
		sans: []string{"arachide", "cacahuète", "cacahouète"}},
	{nom: "soja", noms: []string{"soja"}, mots: []string{"soja", "tofu", "edamame", "miso", "tempeh", "shoyu", "teriyaki", "tamari"}, sans: []string{"soja"}},
	{nom: "lait", noms: []string{"lait", "lactose", "laitage", "produit laitier", "plv", "aplv"},
		mots: []string{"lait", "beurre", "crème", "fromage", "yaourt", "yogourt", "gruyère", "emmental", "comté", "mozzarella", "parmesan", "camembert", "raclette", "reblochon", "roquefort",
			"cheddar", "chèvre", "feta", "ricotta", "mascarpone", "béchamel", "gratin", "petit suisse", "fondue", "tartiflette", "pizza", "quiche", "crêpe", "croque monsieur", "tiramisu",
			"glace", "nutella", "pâte à tartiner", "purée", "bleu d'auvergne", "saint nectaire", "boursin", "brie", "mimolette", "cantal", "halloumi", "burrata",
			"gorgonzola", "gouda", "edam", "skyr", "munster", "tomme", "faisselle", "pecorino", "beaufort", "morbier", "vacherin", "fourme", "maroilles", "époisses", "livarot", "coulommiers", "saint marcellin",
			"provolone", "padano", "manchego", "babybel", "kiri", "vache qui rit", "philadelphia", "saint môret", "carré frais", "kéfir", "lassi", "labneh", "paneer", "tzatziki", "ghee", "caséine", "lactose",
			"lactosérum", "chantilly", "ganache", "cheesecake", "panna cotta", "milkshake", "chocolat blanc", "cheeseburger", "croque madame", "cordon bleu", "aligot", "truffade", "carbonara", "lasagne", "risotto",
			"hollandaise", "béarnaise", "brioche", "croissant", "flan", "clafoutis", "gaufre", "pancake"},
		sauf: []string{"lait de coco", "crème de coco", "lait d'amande", "lait de riz", "lait d'avoine", "lait de soja", "crème de soja", "crème de riz", "crème d'avoine", "yaourt au soja",
			"yaourt de soja", "beurre de cacahuète", "beurre de cacahouète", "beurre de cacao", "beurre d'amande", "beurre d'arachide", "crème de marron", "crème de sésame",
			"purée de sésame", "purée d'amande", "purée de noisette", "purée de tomate", "purée de cacahuète", "beurre de cacahuette", "beurre de cacahouette",
			"sucre glace",
		},
		sans: []string{"lait"}},
	{nom: "fruits à coque", noms: []string{"fruit à coque", "fruit sec", "noix"},
		mots: []string{"noix", "noisette", "amande", "cajou", "pistache", "pécan", "macadamia", "praline", "praliné", "pralin", "nutella", "pâte à tartiner", "frangipane", "massepain", "nougat", "pesto", "marzipan", "fruit à coque", "fruit sec", "macaron", "financier", "amaretti",
			"calisson", "gianduja", "baklava", "dacquoise", "galette des rois"},
		sauf: []string{"noix de coco", "noix de muscade", "noix de saint jacques", "noix de st jacques", "noix de veau", "noix de porc", "noix de jambon", "noix de boeuf", "noix de beurre", "pomme noisette", "amande de mer"},
		sans: []string{"noix", "fruit à coque"}},
	{nom: "céleri", noms: []string{"céleri"}, mots: []string{"céleri", "bouillon cube", "cube de bouillon"}},
	{nom: "moutarde", noms: []string{"moutarde"}, mots: []string{"moutarde", "vinaigrette", "mayonnaise", "mayo"}, sans: []string{"moutarde"}},
	{nom: "sésame", noms: []string{"sésame"}, mots: []string{"sésame", "tahin", "tahini", "houmous", "gomasio", "falafel"}},
	{nom: "sulfites", noms: []string{"sulfite"}, mots: []string{"sulfite", "vin", "vin blanc", "vin rouge", "abricot sec", "fruit sec"}},
	{nom: "lupin", noms: []string{"lupin"}, mots: []string{"lupin"}},
	{nom: "mollusques", noms: []string{"mollusque", "fruit de mer", "coquillage"},
		mots: []string{"moule", "huître", "calamar", "calmar", "encornet", "seiche", "poulpe", "bulot", "palourde", "coque de mer", "amande de mer", "pétoncle", "bigorneau", "praire", "supion", "chipiron", "pieuvre", "vongole", "saint jacques", "st jacques", "escargot", "paella"}},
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
	for _, l := range [][]string{negations, vides, refus, donne, defend, attenue, interdits} {
		for i, s := range l {
			l[i] = cle(s)
		}
	}
}

// motSans : « sans », sous sa forme comparée.
var motSans = cle("sans")

// ponctuation : remplacée par un espace.
var ponctuation = strings.NewReplacer("'", " ", "’", " ", "(", " ", ")", " ", ":", " ", ",", " ", ";", " ", ".", " ", "!", " ", "?", " ", "/", " ", "-", " ", "+", " ", "«", " ", "»", " ", "\"", " ", "\n", " ", "\t", " ", " ", " ",
	"*", " ", "[", " ", "]", " ", "…", " ", "–", " ", "—", " ", "•", " ", "&", " ", "\u2011", " ")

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

// enleve : s (en clé) sans ces mots, remplacés par une barre.
func enleve(s string, mots []string) string {
	s = " " + s + " "
	for _, x := range mots {
		s = strings.ReplaceAll(s, " "+x+" ", " | ")
	}
	return s
}

// ecarte : la ligne dit « sans gluten » (ou sans lait, sans œuf…).
func (t terme) ecarte(ligne string) bool {
	s := cle(ligne)
	return slices.ContainsFunc(t.sans, func(x string) bool { return contient(s, motSans+" "+x) })
}

// trouve : cette ligne en contient-elle ? « Farine sans gluten ou farine de
// blé » : chaque choix est regardé à part.
func (t terme) trouve(ligne string) bool {
	return slices.ContainsFunc(strings.Split(ligne, " ou "), func(x string) bool {
		s := enleve(cle(x), t.sauf)
		return !t.ecarte(x) && slices.ContainsFunc(t.mots, func(m string) bool { return strings.Contains(s, " "+m+" ") })
	})
}

func (x allergene) terme() terme { return terme{x.nom, x.mots, x.sauf, x.sans} }

// reconnus : les allergènes connus dont parle ce bout de texte (en clé), par
// leur nom ou celui d'un aliment (« saumon » : poisson). Un nom déjà compris
// ne compte pas une seconde fois : « fruits secs » veut dire « fruits à
// coque », pas aussi « sulfites ».
func reconnus(s string) []terme {
	var out []terme
	var compris []string
	for _, x := range connus {
		reste := enleve(s, x.sauf) // « noix de coco » n'est pas « noix »
		if i := slices.IndexFunc(x.noms, func(m string) bool { return contient(reste, m) }); i >= 0 {
			out = append(out, x.terme())
			compris = append(compris, x.noms[i])
		}
	}
	for _, x := range connus {
		reste := enleve(strings.TrimSpace(enleve(s, x.sauf)), compris)
		if slices.ContainsFunc(x.mots, func(m string) bool { return contient(reste, m) }) {
			out = append(out, x.terme())
		}
	}
	return out
}

// Lecture des deux textes de la fiche. Mieux vaut une alerte de trop qu'une
// alerte oubliée : dans le doute, l'aliment compte.
var (
	// vides : mots qui ne disent pas de quoi il s'agit.
	vides = []string{"allergie", "allergique", "intolérance", "intolérant", "intolérante", "alimentaire", "a", "au", "aux", "la", "le", "les", "l", "d", "de", "du", "des", "en", "et", "tout", "toute", "tous",
		"très", "sévère", "grave", "fort", "forte", "léger", "légère", "modéré", "modérée", "important", "importante", "mortel", "mortelle", "choc", "anaphylactique", "anaphylaxie", "oedème", "quincke", "urticaire",
		"trace", "même", "attention", "danger", "cru", "crue", "cuit", "cuite", "pas", "ne", "jamais", "éviter", "interdit", "interdite", "non", "ras", "néant", "rien", "aucun", "aucune", "sauf", "connu", "connue", "depuis"}
	// negations : « pas d'allergie connue » n'est pas une allergie.
	negations = []string{"pas d'allergie", "pas allergique", "aucune allergie", "sans allergie", "plus allergique", "plus d'allergie", "non allergique", "ni allergique",
		"pas d'intolérance", "pas intolérant", "pas intolérante", "aucune intolérance", "plus intolérant", "plus intolérante", "plus d'intolérance", "non intolérant", "non intolérante",
		"pas de réaction à", "pas de réaction au", "pas de réaction aux", "aucune réaction à", "aucune réaction au", "aucune réaction aux", "plus de réaction à", "plus de réaction au", "plus de réaction aux",
		"pas coeliaque", "non coeliaque", "pas de maladie coeliaque", "pas aplv", "pas d'aplv", "plus aplv", "plus d'aplv", "mais pas", "et pas", "et non"}
	// attenue : « mais pas de réaction grave aux œufs », « et pas seulement
	// cru » : ce « pas » n'écarte pas l'aliment.
	attenue = []string{"de", "d", "que", "seulement", "uniquement", "toujours", "encore", "trop", "très", "si", "forcément", "grave", "sévère", "au point"}
	// interdits : la phrase dit d'éviter un aliment, sans le mot « allergie ».
	interdits = []string{"anaphylactique", "anaphylaxie", "réaction", "ne supporte pas", "ne tolère pas", "ne digère pas", "ne doit pas manger", "ne peut pas manger", "ne mange pas", "ne pas donner", "ne pas manger",
		"ne jamais donner", "éviter", "évite", "interdit", "interdite", "régime sans"}
	// refus : ce qui suit fait exception (« pas d'allergie sauf arachide »).
	refus = []string{"sauf", "hormis", "excepté", "à part", "en dehors de", "en dehors des", "en dehors du"}
	// donne : ce qu'on peut manger (« lui donner du lait d'amande »), si
	// rien dans la phrase ne l'interdit (defend).
	donne  = []string{"donner", "donne", "boit", "boire", "mange", "manger", "aime", "adore", "prend", "prendre", "tolère", "supporte", "remplacer", "remplace", "remplacé"}
	defend = []string{"ne", "pas", "jamais", "sans", "éviter", "évite", "interdit", "interdite", "si", "cas", "contre", "mal", "quand", "réaction", "gonfle"}
)

// dit : la phrase (en clé) parle d'allergie, d'intolérance ou d'un aliment à éviter.
func dit(s string) bool {
	return strings.Contains(s, "allerg") || strings.Contains(s, "intoler") || slices.ContainsFunc(interdits, func(m string) bool { return contient(s, m) })
}

// finitParAllergie : « lait : allergique », « ne pas donner de lait, allergie » :
// l'aliment est dit avant le mot.
func finitParAllergie(s string) bool {
	return dit(s[strings.LastIndexByte(s, ' ')+1:])
}

// morceaux : les bouts d'un texte (entre virgules, parenthèses, « mais »,
// « sauf »…), en clé, sans ceux que le texte écarte (« pas d'allergie aux
// œufs »). parle : le texte parle déjà d'allergie ; faux : seulement à partir
// du mot (« allergique aux œufs, arachides » : la suite compte aussi). Rend
// aussi l'état à la fin.
func morceaux(texte string, parle bool) ([]string, bool) {
	var out []string
	// nie : après « pas d'allergie ». avant : l'état avant la parenthèse, ou
	// avant « pas » (« allergique au lait, pas aux œufs, arachide »).
	avant, nie := parle, false
	var attente []string // avant qu'il soit question d'allergie
	for _, bout := range decouper(texte) {
		if nie && avant {
			parle, nie = true, false
		}
		switch bout {
		case "(":
			avant = parle
			continue
		case ")":
			parle, nie = avant, false
			continue
		}
		s := " " + cle(bout) + " "
		for _, x := range []string{" pas a ", " pas au ", " pas aux "} { // « (pas aux œufs) »
			if strings.HasPrefix(s, x) {
				s = " et" + s
			}
		}
		s = strings.ReplaceAll(s, " mais ", " | mais ")
		for _, x := range slices.Concat(negations, refus) {
			s = strings.ReplaceAll(s, " "+x+" ", " | "+x+" ")
		}
		for _, x := range strings.Split(s, "|") {
			if x = strings.TrimSpace(x); x == "" {
				continue
			}
			debut := func(l []string) bool {
				return slices.ContainsFunc(l, func(m string) bool { return strings.HasPrefix(x+" ", m+" ") })
			}
			doux := false
			for _, n := range []string{"mais pas ", "et pas "} {
				if reste, ok := strings.CutPrefix(x, n); ok {
					doux = slices.ContainsFunc(attenue, func(m string) bool { return strings.HasPrefix(reste+" ", m+" ") })
				}
			}
			switch {
			case doux && !nie: // rien ne change : la suite compte
			case debut(negations):
				if !nie {
					avant = parle
				}
				parle, nie = false, true
			case nie && debut(refus), nie && strings.HasPrefix(x, "mais "), dit(x):
				// « Plus allergique aux œufs mais toujours à l'arachide ».
				if !parle && finitParAllergie(x) { // « arachide, lait : allergique »
					out = append(out, attente...)
				}
				parle, nie, attente = true, false, nil
			}
			if parle {
				out = append(out, x)
				continue
			}
			if !nie {
				attente = append(attente, x)
			}
			for _, m := range []string{"coeliaque", "aplv"} { // le mot suffit
				if !nie && contient(x, m) {
					out = append(out, m)
				}
			}
		}
	}
	return out, parle
}

// decouper : aux virgules, points-virgules, tirets et parenthèses (gardées).
func decouper(texte string) []string {
	r := strings.NewReplacer(" - ", "\x00", " – ", "\x00", ",", "\x00", ";", "\x00", "(", "\x00(\x00", ")", "\x00)\x00")
	return strings.Split(r.Replace(texte), "\x00")
}

// separateurs du champ : « arachides - kiwi », « kiwi / lait & œufs ». Le
// trait d'union d'un mot (« petits-suisses ») n'en est pas un.
var separateurs = strings.NewReplacer("St. ", "st ", "st. ", "st ", "St.", "st ", "/", ",", "\n", ",", "+", ",", "&", ",", "•", ",", ":", ",", " - ", ",", "- ", ",", " -", ",", "–", ",", "—", ",", ".", ",")

// lireChamp : « arachides, kiwi et lait ». Un aliment inconnu (« kiwi ») est
// cherché tel quel.
func lireChamp(texte string) []terme {
	var out []terme
	// Les mots comme ils sont écrits (« pêches »), pour l'affichage : la forme
	// comparée est sans accent et au singulier (« peche »).
	ecrits := map[string]string{}
	for _, m := range strings.Fields(ponctuation.Replace(strings.ToLower(texte))) {
		if k := cle(m); ecrits[k] == "" || ecrits[k] == k {
			ecrits[k] = m
		}
	}
	l, _ := morceaux(separateurs.Replace(texte), true)
	for _, bout := range l {
		for _, x := range strings.Split(strings.ReplaceAll(bout, " ou ", " et "), " et ") {
			if l := reconnus(x); len(l) > 0 {
				out = append(out, l...)
				continue
			}
			vide := func(m string) bool { return slices.Contains(vides, m) || strings.Trim(m, "0123456789") == "" }
			mots := strings.Fields(x)
			for len(mots) > 0 && vide(mots[0]) {
				mots = mots[1:]
			}
			for len(mots) > 0 && vide(mots[len(mots)-1]) {
				mots = mots[:len(mots)-1]
			}
			if m := strings.Join(mots, " "); m != "" {
				for i, x := range mots {
					mots[i] = cmp.Or(ecrits[x], x)
				}
				out = append(out, terme{nom: strings.Join(mots, " "), mots: []string{m}})
			}
		}
	}
	return out
}

// lireSante : les allergènes connus du texte libre, dans une phrase qui parle
// d'allergie ou d'intolérance, ou dans la liste qui la suit (« Allergies : »
// puis un aliment par ligne).
func lireSante(texte string) []terme {
	var out []terme
	liste := false // dans une liste d'allergies
	for _, ligne := range strings.Split(texte, "\n") {
		ligne = strings.TrimSpace(ligne)
		if ligne == "" {
			continue
		}
		puce := strings.IndexAny(ligne, "-*•–") == 0
		// Un autre titre (« Traitement : »), ou une vraie phrase : fin de la liste.
		titre, _, deux := strings.Cut(ligne, ":")
		mots := strings.Fields(cle(ligne))
		if !puce && (deux && len(reconnus(cle(titre))) == 0 || len(mots) > 6 && !strings.Contains(ligne, ",") ||
			slices.ContainsFunc(mots, func(m string) bool { return slices.Contains(donne, m) })) {
			liste = false
		}
		for _, phrase := range strings.Split(ligne, ".") {
			l, parle := morceaux(phrase, liste)
			suite := parle && strings.HasSuffix(strings.TrimSpace(phrase), ",") // la phrase continue à la ligne
			for _, x := range l {
				out = append(out, reconnus(permis(x))...)
			}
			// « Allergies » ou « Allergies de Léa : » : la suite est une liste.
			if suite {
				liste = true
			} else if dit(cle(phrase)) {
				titre, _, deux := strings.Cut(phrase, ":")
				mots := strings.Fields(cle(titre))
				vide := !slices.ContainsFunc(mots, func(m string) bool { return !slices.Contains(vides, m) })
				liste = parle && (vide || deux && dit(cle(titre)) && len(mots) <= 4 && len(reconnus(cle(titre))) == 0)
			}
		}
	}
	return out
}

// permis : le bout s'arrête à ce qu'on peut donner (« allergique au lait :
// lui donner du lait de soja »), sauf s'il dit ce qu'il ne faut pas donner.
func permis(s string) string {
	mots := strings.Fields(s)
	if slices.ContainsFunc(mots, func(m string) bool { return slices.Contains(defend, m) }) {
		return s
	}
	if i := slices.IndexFunc(mots, func(m string) bool { return slices.Contains(donne, m) }); i >= 0 {
		return strings.Join(mots[:i], " ")
	}
	// « Allergie au pollen, crème pour l'eczéma » : pas du lait.
	return enleve(s, []string{"creme pour", "creme solaire", "creme hydratante"})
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
		if !slices.ContainsFunc(p.termes, func(x terme) bool { return x.nom == t.nom || slices.Equal(x.mots, t.mots) }) {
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
