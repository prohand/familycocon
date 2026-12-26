// SPDX-License-Identifier: GPL-3.0-or-later

// Package fuelio : lire une sauvegarde de l'appli Fuelio (carnet de
// pleins et de dépenses d'un véhicule) pour la reprendre dans le carnet
// d'entretien. Bibliothèque standard seulement.
//
// Fichiers acceptés :
//   - la sauvegarde complète « .fuelio » (un ZIP) : un ou plusieurs
//     fichiers CSV, et les photos (tickets, factures) si elles y sont ;
//   - le ZIP de synchronisation « vehicle-N-sync.csv.zip » ;
//   - le CSV seul « vehicle-N-sync.csv ».
//
// Le CSV de Fuelio est fait de parties qui commencent par « ## Nom »
// (## Vehicle, ## Log, ## CostCategories, ## Costs…), chacune avec sa
// propre ligne de titres. Les colonnes sont retrouvées par leur titre, pas
// par leur place (elles changent selon les versions de Fuelio).
package fuelio

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"errors"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Limites (garde-fous contre un fichier piégé ou démesuré).
const (
	LignesMax    = 20000     // lignes lues par véhicule
	ImagesMax    = 2000      // photos lues dans le ZIP (chacune est décodée : ~0,5 s)
	csvMax       = 16 << 20  // taille d'un CSV une fois décompressé
	csvLigneMax  = 256 << 10 // octets d'une ligne du CSV
	csvMemoire   = 48 << 20  // mémoire des lignes gardées d'un CSV
	VehiculesMax = 50
	// ZIP rangés dans le ZIP : pictures.data (sauvegarde complète) et un
	// ZIP de synchro (vehicle-N-sync.csv.zip). Les suivants sont ignorés.
	internesMax = 2
	// Fichiers d'un ZIP : le répertoire est chargé en mémoire en entier par
	// Go (un ZIP « bombe » de 300 000 fichiers vides prend 56 Mio).
	fichiersZipMax = 20000
	// CSV décompressés pour y chercher « ## Log » (16 Mio chacun au plus).
	csvNombreMax = 100
)

// disqueMax : octets écrits au plus sur le disque pour toute une reprise
// (ZIP internes décompressés dans des fichiers provisoires). Une variable
// pour que les tests puissent la baisser.
var disqueMax int64 = 3 << 29 // 1,5 Gio

// ErrFormat : le fichier n'est pas une sauvegarde Fuelio lisible.
var ErrFormat = errors.New("fichier Fuelio illisible")

// Ligne : un plein ou une dépense, prêt pour le carnet.
type Ligne struct {
	Plein   bool   // plein (sinon dépense : entretien, péage…)
	Jour    string // AAAA-MM-JJ
	Libelle string
	Note    string
	Montant int64  // centimes
	Km      int64  // kilomètres (convertis si le compteur est en miles)
	Litres  int64  // centilitres (pleins)
	Cle     string // UniqueId de Fuelio
	Guid    string // guid de Fuelio (versions récentes)
	Oublie  bool   // plein : celui d'avant n'a pas été noté (« Missed »)
}

// Identifiants : ce qui désigne cette ligne d'une sauvegarde à l'autre (rien :
// Fuelio n'en donne pas). Pleins et dépenses ont chacun leurs UniqueId (1, 2,
// 3…), d'où la première lettre ; un UniqueId effacé peut resservir, le jour y
// est donc joint. Les deux sont gardés : le guid manque aux vieilles versions.
func (l Ligne) Identifiants() []string {
	sorte := "d:"
	if l.Plein {
		sorte = "p:"
	}
	var ids []string
	if l.Guid != "" {
		ids = append(ids, sorte+strings.ToLower(l.Guid))
	}
	if l.Cle != "" {
		ids = append(ids, sorte+l.Cle+":"+l.Jour)
	}
	return ids
}

// Photo : une ligne de la partie « ## Pictures » du CSV : le fichier
// (dans pictures.data), son type (plein, dépense… : un nombre propre à
// Fuelio) et l'identifiant de la ligne qu'il illustre.
type Photo struct {
	Fichier, Type, Cible string
}

// Vehicule : un véhicule de la sauvegarde.
type Vehicule struct {
	Nom    string
	Plaque string // immatriculation (« Plate »)
	Modele string // marque, modèle et année (« Ford Focus 2017 »)
	Lignes []Ligne
	Photos []Photo
	Ecart  Ecart // lignes de la sauvegarde laissées de côté (et pourquoi)
}

// Ecart : les lignes lues mais pas reprises, pour le dire à l'utilisateur.
type Ecart struct {
	PleinsSansDate   int // plein dont la date est illisible
	DepensesLues     int // lignes de « ## Costs » (toutes)
	DepensesSansDate int // dépense dont la date est illisible
	Modeles          int // modèle de dépense répétée (pas une dépense faite)
	Recettes         int // recette (revente…), pas une dépense
}

// Image : une photo trouvée dans le ZIP (lue plus tard, une à la fois).
type Image struct {
	Nom string // chemin dans le ZIP
	f   *zip.File
}

// Ouvrir : le contenu de la photo, lu par morceaux.
func (i Image) Ouvrir() (io.ReadCloser, error) { return i.f.Open() }

// Sauvegarde : ce qui a été lu dans le fichier.
type Sauvegarde struct {
	Vehicules []Vehicule
	Images    []Image
	fermer    []func() error // fichiers ouverts et provisoires
	dossier   string         // où écrire un fichier provisoire
	csvLus    int            // CSV décompressés (borné : csvNombreMax)
	internes  int            // ZIP internes ouverts (borné : internesMax)
	ecrits    int64          // octets écrits dans les fichiers provisoires (borné : disqueMax)
}

// Fermer : ferme les fichiers (les images ne sont plus lisibles ensuite)
// et efface les fichiers provisoires.
func (s *Sauvegarde) Fermer() error {
	var err error
	for i := len(s.fermer) - 1; i >= 0; i-- {
		if e := s.fermer[i](); e != nil && err == nil {
			err = e
		}
	}
	s.fermer = nil
	return err
}

// Ouvrir : lit le fichier (ZIP ou CSV) posé sur le disque. Un fichier
// provisoire peut être écrit dans le même dossier (ZIP dans le ZIP) ;
// Fermer l'efface.
func Ouvrir(chemin string) (*Sauvegarde, error) {
	f, err := os.Open(chemin)
	if err != nil {
		return nil, err
	}
	s := &Sauvegarde{dossier: filepath.Dir(chemin)}
	s.fermer = append(s.fermer, f.Close)
	debut := make([]byte, 4)
	n, _ := io.ReadFull(f, debut)
	if n == 4 && string(debut) == "PK\x03\x04" {
		info, err := f.Stat()
		if err != nil {
			_ = s.Fermer()
			return nil, err
		}
		z, err := lireZip(f, info.Size())
		if err != nil {
			_ = s.Fermer()
			return nil, ErrFormat
		}
		if err := s.parcourir(z, f, 0); err != nil {
			_ = s.Fermer()
			return nil, err
		}
	} else {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			_ = s.Fermer()
			return nil, err
		}
		v, err := LireCSV(io.LimitReader(f, csvMax))
		if err != nil {
			_ = s.Fermer()
			return nil, err
		}
		s.Vehicules = []Vehicule{v}
	}
	if len(s.Vehicules) == 0 {
		_ = s.Fermer()
		return nil, ErrFormat
	}
	return s, nil
}

// parcourir : les CSV de Fuelio (ceux qui ont une partie « ## Log ») et les
// photos. Un ZIP dans le ZIP (pictures.data de la sauvegarde complète, ou
// ZIP de synchro) est lu aussi, sur un seul niveau. base : le fichier qui
// porte ce ZIP (pour lire un ZIP interne rangé sans compression).
func (s *Sauvegarde) parcourir(z *zip.Reader, base io.ReaderAt, niveau int) error {
	for _, f := range z.File {
		if s.csvLus >= csvNombreMax {
			break
		}
		nom := strings.ToLower(f.Name)
		switch {
		case strings.HasSuffix(nom, "/"):
		case estImage(nom):
			if len(s.Images) < ImagesMax {
				s.Images = append(s.Images, Image{Nom: f.Name, f: f})
			}
		case strings.HasSuffix(nom, ".csv"):
			s.csvLus++
			b, err := lireEntree(f, csvMax)
			if err != nil || !bytes.Contains(b, []byte("## Log")) {
				continue
			}
			if v, err := LireCSV(bytes.NewReader(b)); err == nil {
				s.Vehicules = append(s.Vehicules, v)
			}
		case niveau == 0 && s.internes < internesMax && estZip(f):
			// Compté même s'il est illisible : un fichier piégé ne doit pas
			// pouvoir en faire décompresser des centaines.
			s.internes++
			interne, err := s.ouvrirInterne(f, base)
			if err != nil {
				continue // photos illisibles : les pleins sont repris quand même
			}
			if err := s.parcourir(interne, nil, 1); err != nil {
				return err
			}
		}
		if len(s.Vehicules) > VehiculesMax {
			return ErrFormat
		}
	}
	return nil
}

// estZip : le fichier commence comme un ZIP (pictures.data, .zip).
func estZip(f *zip.File) bool {
	r, err := f.Open()
	if err != nil {
		return false
	}
	defer r.Close()
	debut := make([]byte, 4)
	n, _ := io.ReadFull(r, debut)
	return n == 4 && string(debut) == "PK\x03\x04"
}

// ouvrirInterne : un ZIP rangé dans le ZIP. Sans compression, il est lu en
// place ; sinon il est d'abord décompressé dans un fichier provisoire (il
// peut peser des centaines de Mo : jamais en mémoire). Les fichiers
// provisoires d'une reprise ne dépassent pas disqueMax à eux tous.
func (s *Sauvegarde) ouvrirInterne(f *zip.File, base io.ReaderAt) (*zip.Reader, error) {
	if f.Method == zip.Store && base != nil && f.UncompressedSize64 == f.CompressedSize64 {
		debut, err := f.DataOffset()
		if err == nil {
			taille := int64(f.UncompressedSize64)
			return lireZip(io.NewSectionReader(base, debut, taille), taille)
		}
	}
	reste := disqueMax - s.ecrits // place encore permise sur le disque
	if reste <= 0 || f.UncompressedSize64 > uint64(reste) {
		return nil, ErrFormat
	}
	tmp, err := os.CreateTemp(s.dossier, "fuelio-*.tmp")
	if err != nil {
		return nil, err
	}
	s.fermer = append(s.fermer, func() error { return os.Remove(tmp.Name()) }, tmp.Close)
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	// La taille annoncée peut mentir : la copie s'arrête juste après reste.
	n, err := io.Copy(tmp, io.LimitReader(r, reste+1))
	_ = r.Close()
	s.ecrits += n
	if err != nil {
		return nil, err
	}
	if n > reste {
		return nil, ErrFormat
	}
	return lireZip(tmp, n)
}

// lireZip : zip.NewReader, après avoir compté les fichiers du répertoire
// central sans rien garder en mémoire. Go lit TOUT le répertoire (le
// nombre annoncé à la fin du ZIP ne compte pas : il peut mentir) et garde
// chaque fichier en mémoire : un ZIP de 300 000 fichiers vides prend 56 Mio.
func lireZip(r io.ReaderAt, taille int64) (*zip.Reader, error) {
	// La fin du répertoire : 22 octets, plus un commentaire de 64 Kio au plus.
	n := min(taille, 22+0xFFFF)
	fin := make([]byte, n)
	if _, err := r.ReadAt(fin, taille-n); err != nil && err != io.EOF {
		return nil, ErrFormat
	}
	i := bytes.LastIndex(fin, []byte("PK\x05\x06"))
	if i < 0 || len(fin)-i < 22 {
		return nil, ErrFormat
	}
	finRep := taille - n + int64(i) // où finit le répertoire
	tailleRep := int64(binary.LittleEndian.Uint32(fin[i+12:]))
	debutRep := int64(binary.LittleEndian.Uint32(fin[i+16:]))
	if tailleRep == 0xFFFFFFFF || debutRep == 0xFFFFFFFF {
		return nil, ErrFormat // ZIP64 : inutile sous 4 Gio, refusé
	}
	// Le répertoire est cherché aux deux endroits possibles (adresse
	// annoncée, ou juste avant sa fin quand des données précèdent le ZIP).
	for _, d := range []int64{debutRep, finRep - tailleRep} {
		if d >= 0 && d < taille && compterFichiers(io.NewSectionReader(r, d, taille-d)) > fichiersZipMax {
			return nil, ErrFormat
		}
	}
	return zip.NewReader(r, taille)
}

// compterFichiers : les fiches du répertoire central qui se suivent (comme
// les lit Go), en s'arrêtant un peu après fichiersZipMax.
func compterFichiers(r io.Reader) int {
	b := bufio.NewReader(r)
	var fiche [46]byte
	n := 0
	for n <= fichiersZipMax {
		if _, err := io.ReadFull(b, fiche[:]); err != nil || string(fiche[:4]) != "PK\x01\x02" {
			break
		}
		// Nom, champ « extra » et commentaire, à sauter.
		saut := int(binary.LittleEndian.Uint16(fiche[28:])) + int(binary.LittleEndian.Uint16(fiche[30:])) + int(binary.LittleEndian.Uint16(fiche[32:]))
		if _, err := b.Discard(saut); err != nil {
			break
		}
		n++
	}
	return n
}

func estImage(nom string) bool {
	switch path.Ext(nom) {
	case ".jpg", ".jpeg", ".png":
		return true
	}
	return false
}

// lireEntree : un fichier du ZIP, borné (un ZIP « bombe » est refusé).
func lireEntree(f *zip.File, max int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(max) {
		return nil, ErrFormat
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err == nil && int64(len(b)) > max {
		err = ErrFormat
	}
	return b, err
}

// partie : une partie du CSV (titres et lignes).
type partie struct {
	titres []string
	lignes [][]string
}

// col : la valeur de la colonne nommée (voir index) ; "" si absente.
func (p *partie) col(ligne []string, noms ...string) string {
	i := p.index(noms...)
	if i < 0 || i >= len(ligne) {
		return ""
	}
	return strings.TrimSpace(ligne[i])
}

func (p *partie) index(noms ...string) int {
	// Titre exact d'abord (« Cost » n'est pas « CostTitle »), puis le début
	// du titre (« Notes (optional) »).
	for _, n := range noms {
		for i, t := range p.titres {
			if strings.EqualFold(strings.TrimSpace(t), n) {
				return i
			}
		}
	}
	for _, n := range noms {
		for i, t := range p.titres {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(t)), strings.ToLower(n)) {
				return i
			}
		}
	}
	return -1
}

// titre : le titre complet de la colonne (pour l'unité : « Odo (mi) »).
func (p *partie) titre(noms ...string) string {
	if i := p.index(noms...); i >= 0 {
		return strings.ToLower(p.titres[i])
	}
	return ""
}

// LireCSV : un véhicule depuis le CSV de Fuelio.
func LireCSV(r io.Reader) (Vehicule, error) {
	br := bufio.NewReader(r)
	if debut, _ := br.Peek(3); string(debut) == "\ufeff" {
		_, _ = br.Discard(3) // marque UTF-8 en tête de fichier
	}
	// Ligne sans fin (fichier piégé) : chaque case vide prend 24 octets de
	// mémoire pour 1 octet dans le fichier. La lecture s'arrête avant.
	ligne := &io.LimitedReader{R: br}
	cr := csv.NewReader(ligne)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	cr.ReuseRecord = false
	parties := map[string]*partie{}
	var p *partie
	total, memoire := 0, int64(0)
	for {
		ligne.N = csvLigneMax
		avant := cr.InputOffset()
		l, err := cr.Read()
		if ligne.N <= 0 {
			return Vehicule{}, ErrFormat
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Vehicule{}, ErrFormat
		}
		if len(l) == 0 {
			continue
		}
		// Le texte de la ligne, et 16 octets par case.
		if memoire += cr.InputOffset() - avant + 16*int64(len(l)); memoire > csvMemoire {
			return Vehicule{}, ErrFormat
		}
		if strings.HasPrefix(strings.TrimSpace(l[0]), "##") {
			nom := strings.ToLower(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l[0]), "#")))
			p = &partie{}
			parties[nom] = p
			continue
		}
		if p == nil {
			continue
		}
		if p.titres == nil {
			p.titres = l
			continue
		}
		if total++; total > 4*LignesMax {
			return Vehicule{}, ErrFormat
		}
		p.lignes = append(p.lignes, l)
	}
	log := parties["log"]
	if log == nil || log.titres == nil {
		return Vehicule{}, ErrFormat
	}
	var v Vehicule
	enMiles, gallon := false, 0.0
	if vp := parties["vehicle"]; vp != nil && len(vp.lignes) > 0 {
		v.Nom = vp.col(vp.lignes[0], "Name")
		v.Plaque = couper(vp.col(vp.lignes[0], "Plate"), 20)
		annee := vp.col(vp.lignes[0], "Year")
		if annee == "0" {
			annee = ""
		}
		v.Modele = couper(strings.Join(strings.Fields(vp.col(vp.lignes[0], "Make")+" "+vp.col(vp.lignes[0], "Model")+" "+annee), " "), 80)
		// DistUnit : 0 km, 1 miles. FuelUnit : 0 litres, 1 gallon US, 2 gallon UK.
		enMiles = vp.col(vp.lignes[0], "DistUnit") == "1"
		switch vp.col(vp.lignes[0], "FuelUnit") {
		case "1":
			gallon = 3.78541
		case "2":
			gallon = 4.54609
		}
	}
	// L'unité écrite dans les titres l'emporte : « Odo (mi) », « Fuel (gal) ».
	if t := log.titre("Odo"); strings.Contains(t, "(mi") {
		enMiles = true
	} else if strings.Contains(t, "(km") {
		enMiles = false
	}
	if t := log.titre("Fuel"); strings.Contains(t, "gal") && gallon == 0 {
		gallon = 3.78541
	} else if strings.Contains(t, "lit") {
		gallon = 0
	}
	km := func(s string) int64 {
		f, ok := nombre(s)
		if !ok {
			return 0
		}
		if enMiles {
			f *= 1.609344
		}
		return entier(f, 5_000_000)
	}

	for _, l := range log.lignes {
		jour, ok := lireJour(log.col(l, "Data", "Date"))
		if !ok {
			v.Ecart.PleinsSansDate++
			continue
		}
		x := Ligne{Plein: true, Jour: jour, Libelle: "Plein", Km: km(log.col(l, "Odo")), Cle: log.col(l, "UniqueId"), Guid: log.col(l, "guid")}
		// Full : 1 plein complet ; 0 partiel ; 2 partiel dont Fuelio estime
		// le niveau du réservoir (TankCalc) : partiel aussi pour nous (ses
		// litres comptent au plein complet suivant).
		if f := log.col(l, "Full"); f == "0" || f == "2" {
			x.Libelle = "Plein partiel"
		}
		if f, ok := nombre(log.col(l, "Fuel")); ok {
			if gallon > 0 {
				f *= gallon
			}
			x.Litres = entier(f*100, 1_000_000) // centilitres : 10 000 L au plus
		}
		if f, ok := nombre(log.col(l, "Price")); ok {
			x.Montant = centimes(f)
		}
		x.Oublie = vrai(log.col(l, "Missed"))
		x.Note = joindre(log.col(l, "City"), log.col(l, "Notes"))
		v.Lignes = append(v.Lignes, x)
		if len(v.Lignes) >= LignesMax {
			break
		}
	}

	// Les dépenses : leur titre, sinon le nom de leur catégorie.
	categories := map[string]string{}
	if cp := parties["costcategories"]; cp != nil {
		for _, l := range cp.lignes {
			categories[cp.col(l, "CostTypeID")] = cp.col(l, "Name")
		}
	}
	if cp := parties["costs"]; cp != nil {
		for _, l := range cp.lignes {
			v.Ecart.DepensesLues++
			// Modèles de dépenses répétées et recettes : pas des dépenses faites.
			if vrai(cp.col(l, "isTemplate")) {
				v.Ecart.Modeles++
				continue
			}
			if vrai(cp.col(l, "isIncome")) {
				v.Ecart.Recettes++
				continue
			}
			jour, ok := lireJour(cp.col(l, "Date", "Data"))
			if !ok {
				v.Ecart.DepensesSansDate++
				continue
			}
			x := Ligne{Jour: jour, Km: km(cp.col(l, "Odo")), Note: cp.col(l, "Notes"), Cle: cp.col(l, "UniqueId"), Guid: cp.col(l, "guid")}
			x.Libelle = cp.col(l, "CostTitle")
			if x.Libelle == "" {
				x.Libelle = categories[cp.col(l, "CostTypeID")]
			}
			if x.Libelle == "" {
				x.Libelle = "Dépense"
			}
			if f, ok := nombre(cp.col(l, "Cost")); ok {
				x.Montant = centimes(f)
			}
			v.Lignes = append(v.Lignes, x)
			if len(v.Lignes) >= LignesMax {
				break
			}
		}
	}
	// Les photos : fichier, type et ligne illustrée.
	if pp := parties["pictures"]; pp != nil {
		for _, l := range pp.lignes {
			ph := Photo{Fichier: pp.col(l, "Filename"), Type: pp.col(l, "Type"), Cible: pp.col(l, "target_id")}
			if ph.Fichier != "" && ph.Cible != "" && len(v.Photos) < ImagesMax {
				v.Photos = append(v.Photos, ph)
			}
		}
	}
	for i := range v.Lignes {
		v.Lignes[i].Libelle = couper(v.Lignes[i].Libelle, 80)
		v.Lignes[i].Note = couper(v.Lignes[i].Note, 500)
	}
	return v, nil
}

// vrai : « 1 » ou « true » (selon la version de Fuelio).
func vrai(s string) bool { return s == "1" || strings.EqualFold(s, "true") }

// lireJour : « 2024-03-15 18:22 », « 2024-03-15 », « 15/03/2024 » ou
// « 15.03.2024 » (format choisi dans Fuelio) → « 2024-03-15 ».
func lireJour(s string) (string, bool) {
	if len(s) < 10 {
		return "", false
	}
	for _, f := range []string{"2006-01-02", "02/01/2006", "02.01.2006", "02-01-2006", "2006/01/02"} {
		t, err := time.Parse(f, s[:10])
		if err == nil && t.Year() >= 1950 && t.Year() <= 2200 {
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

// nombre : « 45.67 » ou « 45,67 ».
func nombre(s string) (float64, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", ".")
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

// centimes : un prix en euros (1 million d'euros au plus, sinon 0).
func centimes(f float64) int64 { return entier(f*100, 100_000_000) }

// entier : f arrondi, s'il est entre 0 (exclu) et plafond ; sinon 0 (valeur
// absente). Vérifié AVANT la conversion : un nombre trop grand converti en
// int64 donne n'importe quoi (un montant négatif géant sur amd64).
func entier(f, plafond float64) int64 {
	if math.IsNaN(f) || f <= 0 || f > plafond {
		return 0
	}
	return int64(math.Round(f))
}

func joindre(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + " · " + b
}

func couper(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// Rapprocher : la ligne à laquelle une photo appartient, ou -1. Le nom de
// la photo doit citer l'identifiant d'une seule ligne (UniqueId), ou, à
// défaut, une date (20240315, 2024-03-15, ou un horodatage) que porte une
// seule ligne. Dans le doute, la photo n'est pas rattachée.
func Rapprocher(nom string, lignes []Ligne) int {
	mots := morceaux.FindAllString(nom, -1)
	trouve := -1
	for _, m := range mots {
		if len(m) < 3 {
			continue // trop court pour être un identifiant sûr
		}
		for i, l := range lignes {
			if l.Cle != "" && l.Cle == m {
				if trouve >= 0 && trouve != i {
					return -1
				}
				trouve = i
			}
		}
	}
	if trouve >= 0 {
		return trouve
	}
	for _, j := range joursCites(nom) {
		for i, l := range lignes {
			if l.Jour == j {
				if trouve >= 0 && trouve != i {
					return -1
				}
				trouve = i
			}
		}
	}
	return trouve
}

var (
	morceaux = regexp.MustCompile(`[0-9A-Za-z]+`)
	chiffres = regexp.MustCompile(`[0-9]+`)
	jourTire = regexp.MustCompile(`(19|20)[0-9]{2}-[01][0-9]-[0-3][0-9]`)
)

// joursCites : les dates écrites dans un nom de fichier.
func joursCites(nom string) []string {
	var l []string
	for _, m := range jourTire.FindAllString(nom, -1) {
		if j, ok := lireJour(m); ok {
			l = append(l, j)
		}
	}
	for _, m := range chiffres.FindAllString(nom, -1) {
		var t time.Time
		switch len(m) {
		case 8, 14: // 20240315 ou 20240315182200
			x, err := time.Parse("20060102", m[:8])
			if err != nil {
				continue
			}
			t = x
		case 10, 13: // horodatage en secondes ou millisecondes
			n, _ := strconv.ParseInt(m, 10, 64)
			if len(m) == 13 {
				n /= 1000
			}
			t = time.Unix(n, 0)
		default:
			continue
		}
		if j, ok := lireJour(t.Format("2006-01-02")); ok {
			l = append(l, j)
		}
	}
	return l
}

// Lien : une photo et la ligne qu'elle illustre (place dans Vehicule.Lignes).
type Lien struct {
	Image Image
	Ligne int
}

// Rattacher : les photos du véhicule et leur ligne.
//   - Sauvegarde complète : la partie « ## Pictures » cite, pour chaque
//     photo, son fichier (dans pictures.data) et l'identifiant de sa ligne
//     (guid, ou UniqueId). Les pleins et les dépenses ont chacun leurs
//     UniqueId (1, 2, 3… des deux côtés) : le type de la photo dit lequel.
//     Fuelio ne publie pas ses numéros de type : ils sont déduits des photos
//     sans doute possible (un seul plein ou une seule dépense porte cet
//     identifiant), et un type n'est retenu que s'il désigne nettement une
//     seule sorte de ligne.
//   - Sinon : le nom du fichier (voir Rapprocher), parmi les photos
//     qu'aucun autre véhicule ne cite dans sa partie « ## Pictures ». Si un
//     autre véhicule de la sauvegarde n'a pas non plus de partie Pictures,
//     impossible de savoir à qui est une photo : aucune n'est rattachée.
//
// tous : les véhicules de la sauvegarde ; n : la place du véhicule repris.
// sansLigne : photos du véhicule laissées de côté (fichier absent, ligne
// introuvable ou douteuse). Dans le doute, une photo n'est jamais rattachée.
func Rattacher(tous []Vehicule, n int, images []Image) (liens []Lien, sansLigne int) {
	v := tous[n]
	if len(v.Photos) == 0 {
		// Les photos citées par un autre véhicule ne sont pas à celui-ci.
		prises := map[string]bool{}
		doute := false
		for i, a := range tous {
			if i == n {
				continue
			}
			if len(a.Photos) == 0 {
				doute = true
			}
			for _, p := range a.Photos {
				prises[nomPhoto(p.Fichier)] = true
			}
		}
		for _, img := range images {
			if prises[strings.ToLower(path.Base(img.Nom))] {
				continue
			}
			if i := Rapprocher(img.Nom, v.Lignes); i >= 0 && !doute {
				liens = append(liens, Lien{Image: img, Ligne: i})
			} else {
				sansLigne++
			}
		}
		return liens, sansLigne
	}
	parNom := make(map[string]Image, len(images))
	for _, img := range images {
		parNom[strings.ToLower(path.Base(img.Nom))] = img
	}
	candidats := func(p Photo) []int {
		var l []int
		for i, x := range v.Lignes {
			if (x.Guid != "" && strings.EqualFold(x.Guid, p.Cible)) || (x.Cle != "" && x.Cle == p.Cible) {
				l = append(l, i)
			}
		}
		return l
	}
	// Votes : pour chaque type, combien de photos sûres vont à un plein
	// [1] ou à une dépense [0].
	votes := map[string]*[2]int{}
	for _, p := range v.Photos {
		c := candidats(p)
		if len(c) == 0 {
			continue
		}
		plein := v.Lignes[c[0]].Plein
		pareil := true
		for _, i := range c[1:] {
			pareil = pareil && v.Lignes[i].Plein == plein
		}
		if !pareil {
			continue
		}
		if votes[p.Type] == nil {
			votes[p.Type] = &[2]int{}
		}
		if plein {
			votes[p.Type][1]++
		} else {
			votes[p.Type][0]++
		}
	}
	// Un type par sorte de ligne : celui qui a le plus de votes nets (au
	// moins 4 contre 1) ; les autres (trajets…) sont laissés de côté.
	meilleur := [2]string{}
	score := [2]int{}
	for t, n := range votes {
		for sorte := 0; sorte < 2; sorte++ {
			if n[sorte] > 0 && n[sorte] >= 4*n[1-sorte] && n[sorte] > score[sorte] {
				meilleur[sorte], score[sorte] = t, n[sorte]
			}
		}
	}
	for _, p := range v.Photos {
		img, ok := parNom[nomPhoto(p.Fichier)]
		sorte := -1
		for s := 0; s < 2; s++ {
			if score[s] > 0 && meilleur[s] == p.Type {
				sorte = s
			}
		}
		var garde []int
		for _, i := range candidats(p) {
			if sorte >= 0 && v.Lignes[i].Plein == (sorte == 1) {
				garde = append(garde, i)
			}
		}
		if !ok || len(garde) != 1 {
			sansLigne++
			continue
		}
		liens = append(liens, Lien{Image: img, Ligne: garde[0]})
	}
	return liens, sansLigne
}

// nomPhoto : le nom du fichier d'une photo de « ## Pictures », en
// minuscules, sans dossier (comparé au nom des images du ZIP).
func nomPhoto(fichier string) string {
	return strings.ToLower(path.Base(strings.ReplaceAll(fichier, `\`, "/")))
}
