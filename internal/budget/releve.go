// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"bytes"
	"encoding/csv"
	"io"
	"slices"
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
	Avant     int  // opérations du même jour, sens et montant déjà notées au moment de l'aperçu
}

const (
	releveMax        = 400 // opérations par import
	releveLibelleMax = 80  // comme le formulaire
	releveColonnes   = 100 // colonnes d'un relevé : au-delà, ce n'en est pas un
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

// separateurs : « ; », tabulation et « , », du plus fréquent dans les
// premières lignes au moins fréquent.
func separateurs(s string) []rune {
	lignes := strings.SplitN(s, "\n", 30)
	l := []rune{';', '\t', ','}
	compte := map[rune]int{}
	for _, sep := range l {
		for _, x := range lignes {
			compte[sep] += strings.Count(x, string(sep))
		}
	}
	sort.SliceStable(l, func(i, j int) bool { return compte[l[i]] > compte[l[j]] })
	return l
}

// lireCSV : les lignes du fichier avec ce séparateur.
func lireCSV(s string, sep rune) ([][]string, error) {
	lc := csv.NewReader(strings.NewReader(s))
	lc.Comma = sep
	lc.FieldsPerRecord = -1
	lc.LazyQuotes = true
	// Tabulations : elles comptent comme des espaces, et une case vide (débit
	// d'un virement reçu) décalerait les colonnes.
	lc.TrimLeadingSpace = sep != '\t'
	var lignes [][]string
	for {
		l, err := lc.Read()
		if err == io.EOF {
			return lignes, nil
		}
		if err != nil {
			return nil, err
		}
		// Fichier piégé : chercher les colonnes parmi des centaines de milliers
		// de cases occupait le processeur 15 secondes.
		if len(l) > releveColonnes {
			return nil, csv.ErrFieldCount
		}
		lignes = append(lignes, l)
	}
}

// tableau : les lignes du fichier et ses colonnes. Chaque séparateur est
// essayé, du plus fréquent au moins fréquent : le premier qui donne une
// ligne de titres, sinon le premier dont on devine une date et un montant.
// (Avant : le plus fréquent seulement ; des libellés pleins de virgules
// « PRLV SEPA EDF, REF 12 » faisaient choisir la virgule dans un fichier
// séparé par des « ; ».)
func tableau(s string) (lignes [][]string, debut int, col colonnes, ok bool) {
	var essais [][][]string
	for _, sep := range separateurs(s) {
		l, err := lireCSV(s, sep)
		if err != nil || len(l) == 0 {
			continue
		}
		if i, c, ok := trouverTitres(l); ok {
			return l, i + 1, c, true
		}
		essais = append(essais, l)
	}
	for _, l := range essais {
		if c := devinerColonnes(l); c.date >= 0 && (c.montant >= 0 || c.debit >= 0) {
			return l, 0, c, true
		}
	}
	return nil, 0, colonnes{}, len(essais) > 0
}

// dateReleve : les formats des banques françaises (et l'ISO).
func dateReleve(s string) (string, bool) {
	s = strings.TrimSpace(s)
	for _, f := range []string{"02/01/2006", "2006-01-02", "02-01-2006", "02.01.2006", "02/01/06", "2006/01/02", "2/1/2006",
		"02-01-06", "02.01.06", "2/1/06", "20060102"} {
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
	s = strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "", "€", "", "EUR", "", "'", "", "−", "-").Replace(strings.TrimSpace(s))
	if s == "" {
		return 0, false
	}
	if _, date := dateReleve(s); date { // « 02.01.2026 » n'est pas 2 012 026 €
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
	// Le dernier séparateur est celui des décimales, sauf s'il est suivi de
	// trois chiffres (« 1.234 ») ; les autres séparent les milliers.
	der := strings.LastIndexAny(s, ".,")
	arrondi := int64(0)
	if n := len(s) - der - 1; der >= 0 && (n >= 4 || n == 3 && s[:der] == "0") { // « 12.5000 », « 0,005 »
		if s[der+3] >= '5' && s[der+3] <= '9' {
			arrondi = 1
		}
		if strings.Trim(s[der+1:], "0123456789") != "" {
			return 0, false
		}
		s = s[:der+3]
	}
	if der >= 0 && len(s)-der-1 <= 2 && len(s)-der-1 >= 1 {
		s = strings.NewReplacer(".", "", ",", "").Replace(s[:der]) + "." + s[der+1:]
	} else {
		s = strings.NewReplacer(".", "", ",", "").Replace(s)
	}
	c, err := LireMontantOuZero(s)
	if err != nil {
		return 0, false
	}
	return signe * (c + arrondi), true
}

// trouverTitres : la ligne des titres de colonnes, parmi les 15 premières.
func trouverTitres(lignes [][]string) (int, colonnes, bool) {
	for i := range min(15, len(lignes)) {
		c := colonnes{-1, -1, -1, -1, -1}
		valeur := false // une date « de valeur » prise faute de mieux
		tiers := -1     // nom de l'autre personne : le libellé, s'il n'y en a pas
		court := false  // « Libellé court » (« Carte ») pris faute de mieux
		colValeur := -1 // colonne « Valeur » : un montant, ou une date de valeur
		for j, brut := range lignes[i] {
			t := txt.Plier(strings.TrimSpace(brut))
			switch {
			case strings.Contains(t, "date"):
				// « Date opération » plutôt que « Date de valeur ».
				if c.date < 0 || (valeur && !strings.Contains(t, "valeur")) {
					c.date, valeur = j, strings.Contains(t, "valeur")
				}
			case strings.Contains(t, "debit") && strings.Contains(t, "credit"):
				// « Débit/Crédit » : une seule colonne, montant signé.
				if c.montant < 0 {
					c.montant = j
				}
			case strings.Contains(t, "debit"):
				c.debit = j
			case strings.Contains(t, "credit"):
				c.credit = j
			case strings.Contains(t, "montant") || strings.Contains(t, "amount") || t == "somme":
				if c.montant < 0 {
					c.montant = j
				}
			case t == "valeur":
				colValeur = j
			case strings.Contains(t, "libelle") || t == "label" || strings.Contains(t, "intitule") ||
				t == "description" || t == "nature" || t == "operation" || t == "detail":
				if c.libelle < 0 || (court && !strings.Contains(t, "court") && strings.Contains(t, "libelle")) {
					c.libelle, court = j, strings.Contains(t, "court")
				}
			case strings.Contains(t, "beneficiaire") || strings.Contains(t, "partner name") || t == "payee" || t == "tiers":
				if tiers < 0 {
					tiers = j
				}
			}
		}
		if c.montant < 0 && c.debit < 0 && c.credit < 0 {
			c.montant = colValeur
		}
		if c.libelle < 0 {
			c.libelle = tiers
		}
		if c.date >= 0 && c.libelle >= 0 && (c.montant >= 0 || c.debit >= 0 || c.credit >= 0) {
			return i, c, true
		}
	}
	return 0, colonnes{}, false
}

// devinerColonnes : sans titres, d'après le contenu des lignes : la
// première colonne de dates, la colonne de texte la plus longue (libellé)
// et les colonnes de montants (toutes leurs cases remplies sont des
// nombres) :
//   - deux colonnes voisines jamais remplies sur la même ligne : Débit et
//     Crédit (celle où il y a des « - » est le débit) ;
//   - sinon la première après le libellé (avant : la dernière, souvent le
//     solde, qui faisait tout passer en revenus).
func devinerColonnes(lignes [][]string) colonnes {
	c := colonnes{-1, -1, -1, -1, -1}
	largeur := 0
	for _, l := range lignes {
		largeur = max(largeur, len(l))
	}
	// Les lignes qui ont une date : ni titres inconnus, ni en-tête.
	var echantillon [][]string
	for _, l := range lignes {
		if len(echantillon) < 20 && slices.ContainsFunc(l, func(s string) bool { _, ok := dateReleve(s); return ok }) {
			echantillon = append(echantillon, l)
		}
	}
	moitie := (len(echantillon) + 1) / 2
	// valeur : le montant d'une case (0 et faux : vide ou pas un nombre).
	valeur := func(l []string, j int) (int64, bool) {
		if j >= len(l) {
			return 0, false
		}
		m, ok := montantReleve(l[j])
		return m, ok && m != 0
	}
	longueur := 0
	var montants []int // colonnes de nombres
	pleines := map[int]int{}
	pos, neg := map[int]bool{}, map[int]bool{} // elle a des montants « + », des « - »
	for j := range largeur {
		dates, nombres, remplies, texte := 0, 0, 0, 0
		for _, l := range echantillon {
			if j >= len(l) || strings.TrimSpace(l[j]) == "" {
				continue
			}
			remplies++
			if _, ok := dateReleve(l[j]); ok {
				dates++
			} else if _, ok := montantReleve(l[j]); ok {
				nombres++
				if v, ok := valeur(l, j); ok {
					pos[j], neg[j] = pos[j] || v > 0, neg[j] || v < 0
				}
			} else {
				texte += utf8.RuneCountInString(strings.TrimSpace(l[j]))
			}
		}
		switch {
		case dates >= moitie && c.date < 0:
			c.date = j
		case nombres > 0 && nombres == remplies && dates == 0 && (pos[j] || neg[j]): // que des 0 : pas un montant
			montants = append(montants, j)
			pleines[j] = nombres
		case texte > longueur:
			c.libelle, longueur = j, texte
		}
	}
	// Débit et Crédit : voisines, jamais toutes les deux sur une ligne.
	for i := 0; i+1 < len(montants); i++ {
		a, b := montants[i], montants[i+1]
		// Des « + » et des « - » dans la même colonne : un montant signé.
		if b != a+1 || pleines[a]+pleines[b] < moitie || pos[a] && neg[a] || pos[b] && neg[b] {
			continue
		}
		seules, negA, negB := true, false, false
		for _, l := range echantillon {
			va, okA := valeur(l, a)
			vb, okB := valeur(l, b)
			if okA && okB {
				seules = false
				break
			}
			negA, negB = negA || va < 0, negB || vb < 0
		}
		if seules && pleines[a] > 0 && pleines[b] > 0 {
			c.debit, c.credit = a, b
			if negB && !negA {
				c.debit, c.credit = b, a
			}
			return c
		}
	}
	// Une colonne : la première bien remplie après le libellé, sinon la
	// dernière bien remplie.
	for _, j := range montants {
		if pleines[j] >= moitie && j > c.libelle {
			c.montant = j
			return c
		}
	}
	for _, j := range montants {
		if pleines[j] >= moitie {
			c.montant = j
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
	lignes, debut, col, ok := tableau(texteUTF8(b))
	if !ok {
		return nil, 0, "Ce fichier n'est pas un relevé CSV lisible."
	}
	if lignes == nil {
		return nil, 0, "Colonnes introuvables : il faut au moins une date et un montant."
	}
	cellule := func(l []string, j int) string {
		if j < 0 || j >= len(l) {
			return ""
		}
		return strings.TrimSpace(l[j])
	}
	sens := colonneSens(lignes[debut:], col)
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
		if sens >= 0 && sensReleve(cellule(l, sens)) < 0 {
			montant = -abs(montant)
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
	return ops, ignorees, ""
}

// sensReleve : -1 pour « D » ou « Débit », 1 pour « C » ou « Crédit », 0 sinon.
func sensReleve(s string) int {
	switch strings.TrimSuffix(txt.Plier(strings.TrimSpace(s)), ".") {
	case "d", "db", "debit", "debiteur", "-":
		return -1
	case "c", "cr", "credit", "crediteur", "+":
		return 1
	}
	return 0
}

// colonneSens : la colonne qui dit « Débit » ou « Crédit » à côté d'un montant
// toujours écrit sans signe (-1 : aucune). Sans elle, tout passerait en revenus.
func colonneSens(lignes [][]string, col colonnes) int {
	if col.montant < 0 {
		return -1
	}
	remplies, debits := map[int]int{}, map[int]int{} // par colonne
	n := 0
	for _, l := range lignes {
		if col.montant >= len(l) || col.date >= len(l) {
			continue
		}
		m, ok := montantReleve(l[col.montant])
		if _, date := dateReleve(l[col.date]); !date || !ok || m == 0 {
			continue
		}
		if m < 0 {
			return -1 // montants signés
		}
		n++
		for j, x := range l {
			if s := sensReleve(x); s != 0 {
				remplies[j]++
				if s < 0 {
					debits[j]++
				}
			}
		}
	}
	for j := range releveColonnes {
		if n > 0 && remplies[j] == n && debits[j] > 0 {
			return j
		}
	}
	return -1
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
