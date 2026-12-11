// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"strings"

	"familycocon/internal/texte"
)

// Catégorie devinée d'après le libellé d'une opération NOUVELLE (jamais vue
// dans ce budget) : « Essence Total » → Transport, « Cantine » → École.
// Un libellé déjà vu garde sa catégorie de la dernière fois (prioritaire,
// voir app.js). Le formulaire porte ces mots (data-mots) et app.js fait la
// même recherche que DevinerCategorie pendant la frappe.

// motsCategories : pour chaque catégorie, les mots qui la font deviner.
// Écrits en minuscules, sans accent, lettres et chiffres seulement ; un mot
// peut en contenir plusieurs (« station service »). Le pluriel en -s ou -x
// est reconnu tout seul (« pneu » trouve « Pneus »). Un même mot ne sert
// qu'une fois par sens (dépense ou revenu) : vérifié par les tests.
var motsCategories = map[string][]string{
	// Dépenses
	"courses": {"courses", "supermarche", "hypermarche", "carrefour", "leclerc", "auchan", "lidl", "aldi", "intermarche",
		"monoprix", "franprix", "casino", "super u", "hyper u", "picard", "biocoop", "boulangerie", "boucherie",
		"marche", "epicerie", "primeur", "drive"},
	"logement": {"loyer", "syndic", "copropriete", "charges locatives"},
	"maison": {"bricolage", "leroy merlin", "castorama", "brico", "ikea", "travaux", "plombier", "electricien",
		"jardinage", "jardin", "meuble", "electromenager", "conforama", "quincaillerie"},
	"energie": {"electricite", "edf", "engie", "enedis", "totalenergies", "gaz", "eau", "veolia", "fioul",
		"granules", "chauffage"},
	"transport": {"essence", "carburant", "gasoil", "gazole", "diesel", "sp95", "sp98", "e10", "station",
		"station service", "total", "esso", "shell", "bp", "avia", "peage", "autoroute", "parking", "stationnement",
		"sncf", "train", "tgv", "ter", "metro", "ratp", "bus", "tram", "navigo", "uber", "taxi", "garage", "pneu",
		"vidange", "controle technique", "covoiturage", "blablacar"},
	"sante": {"pharmacie", "medecin", "docteur", "dr", "dentiste", "orthodontiste", "ophtalmo", "ophtalmologue",
		"opticien", "lunettes", "kine", "kinesitherapeute", "osteo", "osteopathe", "hopital", "clinique",
		"laboratoire", "labo", "analyses", "radiologie", "pediatre", "generaliste", "psychologue",
		"orthophoniste", "infirmier", "infirmiere", "consultation", "vaccin", "sage femme"},
	"beaute": {"coiffeur", "coiffure", "barbier", "esthetique", "estheticienne", "manucure", "parfum",
		"parfumerie", "sephora", "maquillage", "cosmetique"},
	"ecole": {"ecole", "cantine", "fournitures", "fournitures scolaires", "scolaire", "periscolaire", "college",
		"lycee", "universite", "scolarite", "cartable", "cahier", "classe"},
	"enfants":  {"jouet", "couches", "biberon", "puericulture", "argent de poche"},
	"garde":    {"nounou", "creche", "garderie", "assistante maternelle", "baby sitter", "babysitting", "baby sitting", "centre de loisirs", "centre aere"},
	"loisirs":  {"cinema", "cine", "theatre", "concert", "musee", "spectacle", "zoo", "bowling", "livre", "librairie", "fnac", "cultura", "jeu", "jeu video", "manege", "parc", "sortie", "disneyland"},
	"sport":    {"sport", "salle de sport", "basic fit", "basicfit", "fitness", "decathlon", "licence", "foot", "football", "judo", "danse", "tennis", "natation", "piscine", "gym", "escalade", "equitation", "boxe"},
	"vacances": {"vacances", "voyage", "sejour", "hotel", "airbnb", "booking", "camping", "gite", "vol", "avion", "air france", "easyjet", "ryanair"},
	"restaurants": {"restaurant", "resto", "restau", "brasserie", "pizzeria", "pizza", "mcdo", "mcdonald", "mcdonalds",
		"burger king", "kfc", "sushi", "kebab", "cafe", "bar", "traiteur", "deliveroo", "uber eats", "ubereats"},
	"vetements": {"vetement", "habits", "chaussures", "kiabi", "zara", "primark", "uniqlo", "la halle", "celio", "jules"},
	"abonnements": {"abonnement", "netflix", "spotify", "deezer", "disney", "amazon prime", "canal", "canal plus",
		"internet", "box", "freebox", "livebox", "bbox", "sfr", "bouygues", "free", "orange", "sosh", "forfait",
		"telephone", "mobile", "icloud", "youtube", "journal", "magazine"},
	"cadeaux":         {"cadeau", "anniversaire", "noel", "fete des meres", "fete des peres", "liste de naissance"},
	"dons":            {"don", "association", "restos du coeur", "croix rouge", "unicef", "secours populaire", "quete"},
	"animaux":         {"veterinaire", "veto", "croquettes", "animalerie", "toilettage", "litiere", "chat", "chien", "maxi zoo"},
	"impots":          {"impot", "taxe fonciere", "taxe d habitation", "taxe habitation", "tresor public", "finances publiques", "dgfip", "amende", "urssaf"},
	"assurances":      {"assurance", "mutuelle", "maif", "macif", "matmut", "maaf", "axa", "allianz", "groupama", "gmf", "prevoyance"},
	"credit":          {"credit", "pret", "emprunt", "mensualite", "echeance"},
	"frais-bancaires": {"frais bancaires", "agios", "cotisation carte", "frais de tenue de compte", "banque"},
	"epargne":         {"epargne", "livret", "livret a", "assurance vie", "pel", "ldds", "placement", "bourse"},
	// Revenus
	"salaire":        {"salaire", "paie", "paye", "fiche de paie", "prime", "treizieme mois"},
	"aides":          {"caf", "allocation", "apl", "prime d activite", "pole emploi", "france travail", "chomage", "rsa", "cheque energie", "bourse"},
	"remboursements": {"remboursement", "rembourse", "cpam", "ameli", "secu", "securite sociale", "mutuelle"},
	"ventes":         {"vente", "vinted", "leboncoin", "le bon coin", "ebay"},
	"loyers":         {"loyer", "locataire"},
	"retraite":       {"retraite", "pension", "carsat", "agirc", "arrco", "agirc arrco"},
}

// motsLibelle : le libellé en mots, en minuscules et sans accent (« L'École
// Saint-Jean » → l, ecole, saint, jean).
func motsLibelle(libelle string) []string {
	return strings.FieldsFunc(texte.Plier(libelle), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
}

// memeMot : le mot du libellé est le mot cherché, ou son pluriel en -s / -x.
func memeMot(mot, cherche string) bool {
	return mot == cherche || mot == cherche+"s" || mot == cherche+"x"
}

// DevinerCategorie : la catégorie (clé) devinée pour un libellé, parmi
// celles de ce sens (« depense » ou « revenu ») ; « » si rien ne va.
// Le premier mot du libellé qui fait deviner une catégorie l'emporte
// (« Assurance voiture » → Assurances). À la même place, le mot cherché
// le plus long gagne (« Uber Eats » → Restaurants, pas Transport), puis
// l'ordre des catégories.
func DevinerCategorie(libelle, sens string) string {
	mots := motsLibelle(libelle)
	for i := range mots {
		trouve, long := "", 0
		for _, cat := range Categories {
			if cat.Sens != sens {
				continue
			}
			for _, m := range motsCategories[cat.Cle] {
				cherche := strings.Fields(m)
				if len(cherche) <= long || i+len(cherche) > len(mots) {
					continue
				}
				ok := true
				for j, c := range cherche {
					if !memeMot(mots[i+j], c) {
						ok = false
						break
					}
				}
				if ok {
					trouve, long = cat.Cle, len(cherche)
				}
			}
		}
		if trouve != "" {
			return trouve
		}
	}
	return ""
}

// motsFormulaire : les mots de chaque catégorie pour le formulaire
// (attribut data-mots, séparés par « | »), lus par app.js.
func motsFormulaire() map[string]string {
	out := make(map[string]string, len(motsCategories))
	for cle, mots := range motsCategories {
		out[cle] = strings.Join(mots, "|")
	}
	return out
}
