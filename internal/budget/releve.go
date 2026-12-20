// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"bytes"
	"encoding/csv"
	"io"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	txt "familycocon/internal/texte"
)

// Lecture d'un relevé bancaire exporté en CSV (« Télécharger mes
// opérations » sur le site de la banque). Chaque banque a son format :
// séparateur « ; », « , » ou tabulation, montant en une colonne signée ou
// en deux colonnes Débit / Crédit, date en 02/01/2006 ou 2006-01-02,
// fichier en UTF-8 ou en Windows-1252, lignes d'en-tête (numéro de compte,
// solde) avant le tableau. On cherche la ligne des titres de colonnes ; sans
// elle, on devine les colonnes d'après leur contenu.

// ligneReleve : une opération lue dans le relevé.
type ligneReleve struct {
	Jour      string // 2026-11-22
	Montant   int64  // en centimes, positif
	Sens      string // depense | revenu
	Libelle   string
	Categorie string
	Deja      bool // une opération du même jour, même sens, même montant existe déjà
}

const (
	releveMax        = 400 // opérations par import
	releveLibelleMax = 80  // comme le formulaire
)

// colonnes : la place des colonnes utiles (-1 : absente).
type colonnes struct {
	date, libelle, montant, debit, credit int
}

// texteUTF8 : le fichier en UTF-8. Un fichier qui n'est pas de l'UTF-8
// valide est lu comme du Windows-1252 (Latin-1 et « € »), le cas des
// banques françaises.
func texteUTF8(b []byte) string {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if utf8.Valid(b) {
		return string(b)
	}
	var s strings.Builder
	s.Grow(len(b) + len(b)/8)
	for _, c := range b {
		if r, ok := cp1252[c]; ok {
			s.WriteRune(r)
		} else {
			s.WriteRune(rune(c)) // Latin-1 : même valeur
		}
	}
	return s.String()
}

// cp1252 : les caractères de 0x80 à 0x9F, seuls différents du Latin-1.
var cp1252 = map[byte]rune{0x80: '€', 0x82: '‚', 0x84: '„', 0x85: '…', 0x86: '†', 0x87: '‡', 0x89: '‰', 0x8A: 'Š',
	0x8B: '‹', 0x8C: 'Œ', 0x8E: 'Ž', 0x91: '‘', 0x92: '’', 0x93: '“', 0x94: '”', 0x95: '•', 0x96: '–', 0x97: '—',
	0x99: '™', 0x9A: 'š', 0x9B: '›', 0x9C: 'œ', 0x9E: 'ž', 0x9F: 'Ÿ'}

// separateur : celui qui revient le plus dans les premières lignes.
func separateur(s string) rune {
	lignes := strings.SplitN(s, "\n", 30)
	meilleur, n := ';', 0
	for _, sep := range []rune{';', '\t', ','} {
		total := 0
		for _, l := range lignes {
			total += strings.Count(l, string(sep))
		}
		if total > n {
			meilleur, n = sep, total
		}
	}
	return meilleur
}

// dateReleve : les formats des banques françaises (et l'ISO).
func dateReleve(s string) (string, bool) {
	s = strings.TrimSpace(s)
	for _, f := range []string{"02/01/2006", "2006-01-02", "02-01-2006", "02.01.2006", "02/01/06", "2006/01/02", "2/1/2006"} {
		if t, err := time.Parse(f, s); err == nil && t.Year() >= 1990 && t.Year() <= 2200 {
			return t.Format("2006-01-02"), true
		}
	}
	// « 2026-11-22T00:00:00 » : la date seule.
	if len(s) > 10 && (s[10] == 'T' || s[10] == ' ') {
		return dateReleve(s[:10])
	}
	return "", false
}

// montantReleve : « -1 234,56 », « 1.234,56 », « 1,234.56 », « +12.5 € »
// → centimes signés. ok faux si ce n'est pas un montant.
func montantReleve(s string) (int64, bool) {
	s = strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "", "€", "", "EUR", "", "'", "").Replace(strings.TrimSpace(s))
	if s == "" {
		return 0, false
	}
	signe := int64(1)
	switch {
	case strings.HasPrefix(s, "-"):
		signe, s = -1, s[1:]
	case strings.HasPrefix(s, "+"):
		s = s[1:]
	case strings.HasSuffix(s, "-"): // « 12,50- »
		signe, s = -1, s[:len(s)-1]
	case strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")"):
		signe, s = -1, s[1:len(s)-1]
	}
	// Le dernier séparateur est celui des décimales s'il est suivi d'un ou
	// deux chiffres ; les autres séparent les milliers.
	der := strings.LastIndexAny(s, ".,")
	if der >= 0 && len(s)-der-1 <= 2 && len(s)-der-1 >= 1 {
		s = strings.NewReplacer(".", "", ",", "").Replace(s[:der]) + "." + s[der+1:]
	} else {
		s = strings.NewReplacer(".", "", ",", "").Replace(s)
	}
	c, err := LireMontantOuZero(s)
	if err != nil {
		return 0, false
	}
	return signe * c, true
}

// trouverTitres : la ligne des titres de colonnes, parmi les 15 premières.
func trouverTitres(lignes [][]string) (int, colonnes, bool) {
	for i := range min(15, len(lignes)) {
		c := colonnes{-1, -1, -1, -1, -1}
		valeur := false // une date « de valeur » prise faute de mieux
		for j, brut := range lignes[i] {
			t := txt.Plier(strings.TrimSpace(brut))
			switch {
			case strings.Contains(t, "date"):
				// « Date opération » plutôt que « Date de valeur ».
				if c.date < 0 || (valeur && !strings.Contains(t, "valeur")) {
					c.date, valeur = j, strings.Contains(t, "valeur")
				}
			case strings.Contains(t, "debit"):
				c.debit = j
			case strings.Contains(t, "credit"):
				c.credit = j
			case strings.Contains(t, "montant") || t == "amount" || t == "somme" || t == "valeur":
				if c.montant < 0 {
					c.montant = j
				}
			case strings.Contains(t, "libelle") || t == "label" || strings.Contains(t, "intitule") ||
				t == "description" || t == "nature" || t == "operation" || t == "detail":
				if c.libelle < 0 {
					c.libelle = j
				}
			}
		}
		if c.date >= 0 && c.libelle >= 0 && (c.montant >= 0 || c.debit >= 0 || c.credit >= 0) {
			return i, c, true
		}
	}
	return 0, colonnes{}, false
}

// devinerColonnes : sans titres, d'après le contenu des lignes : la
// première colonne de dates, la dernière colonne de montants, la colonne
// de texte la plus longue.
func devinerColonnes(lignes [][]string) colonnes {
	c := colonnes{-1, -1, -1, -1, -1}
	largeur := 0
	for _, l := range lignes {
		largeur = max(largeur, len(l))
	}
	echantillon := lignes[:min(20, len(lignes))]
	longueur := 0
	for j := range largeur {
		dates, montants, texte := 0, 0, 0
		for _, l := range echantillon {
			if j >= len(l) {
				continue
			}
			if _, ok := dateReleve(l[j]); ok {
				dates++
			} else if _, ok := montantReleve(l[j]); ok {
				montants++
			} else {
				texte += utf8.RuneCountInString(strings.TrimSpace(l[j]))
			}
		}
		moitie := (len(echantillon) + 1) / 2
		switch {
		case dates >= moitie && c.date < 0:
			c.date = j
		case montants >= moitie:
			c.montant = j
		case texte > longueur:
			c.libelle, longueur = j, texte
		}
	}
	return c
}

// lireReleve : les opérations du fichier, les plus récentes d'abord. ignorees :
// lignes qui ne sont pas des opérations (solde, total, ligne vide). msg :
// fichier illisible.
func lireReleve(r io.Reader) (ops []ligneReleve, ignorees int, msg string) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, 0, "Envoi interrompu : réessayez."
	}
	s := texteUTF8(b)
	lc := csv.NewReader(strings.NewReader(s))
	lc.Comma = separateur(s)
	lc.FieldsPerRecord = -1
	lc.LazyQuotes = true
	lc.TrimLeadingSpace = true
	lignes, err := lc.ReadAll()
	if err != nil || len(lignes) == 0 {
		return nil, 0, "Ce fichier n'est pas un relevé CSV lisible."
	}
	debut, col, ok := trouverTitres(lignes)
	if ok {
		debut++
	} else {
		col = devinerColonnes(lignes)
		if col.date < 0 || col.montant < 0 {
			return nil, 0, "Colonnes introuvables : il faut au moins une date et un montant."
		}
	}
	cellule := func(l []string, j int) string {
		if j < 0 || j >= len(l) {
			return ""
		}
		return strings.TrimSpace(l[j])
	}
	for _, l := range lignes[debut:] {
		jour, ok := dateReleve(cellule(l, col.date))
		if !ok {
			if strings.Join(l, "") != "" {
				ignorees++
			}
			continue
		}
		var montant int64
		var lu bool
		if col.montant >= 0 {
			montant, lu = montantReleve(cellule(l, col.montant))
		}
		// Deux colonnes : le débit est une dépense (écrit avec ou sans « - »).
		if !lu || montant == 0 {
			if d, ok := montantReleve(cellule(l, col.debit)); ok && d != 0 {
				montant, lu = -abs(d), true
			} else if c, ok := montantReleve(cellule(l, col.credit)); ok && c != 0 {
				montant, lu = abs(c), true
			}
		}
		if !lu || montant == 0 {
			ignorees++
			continue
		}
		op := ligneReleve{Jour: jour, Montant: abs(montant), Sens: "revenu", Libelle: libelleReleve(cellule(l, col.libelle))}
		if montant < 0 {
			op.Sens = "depense"
		}
		ops = append(ops, op)
	}
	if len(ops) == 0 {
		return nil, ignorees, "Aucune opération trouvée dans ce fichier."
	}
	// Les plus récentes d'abord (les banques rangent dans un sens ou l'autre).
	trierReleve(ops)
	if len(ops) > releveMax {
		ignorees += len(ops) - releveMax
		ops = ops[:releveMax]
	}
	return ops, ignorees, ""
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// libelleReleve : espaces en trop retirés, coupé à 80 caractères.
func libelleReleve(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > releveLibelleMax {
		s = strings.TrimSpace(string(r[:releveLibelleMax]))
	}
	return s
}

// trierReleve : par date décroissante, l'ordre du fichier gardé pour un
// même jour.
func trierReleve(ops []ligneReleve) {
	sort.SliceStable(ops, func(i, j int) bool { return ops[i].Jour > ops[j].Jour })
}
