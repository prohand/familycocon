// SPDX-License-Identifier: GPL-3.0-or-later

// Package fidelite : les cartes de fidélité de la famille. Chacun peut
// montrer la carte en caisse depuis son téléphone : le code-barres (ou le
// QR code) est dessiné par le serveur à partir du numéro.
//
// Droits : tout le monde consulte, ajoute et corrige ; seuls les parents
// suppriment.
package fidelite

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"html/template"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/aztec"
	"github.com/boombuler/barcode/codabar"
	"github.com/boombuler/barcode/code39"
	"github.com/boombuler/barcode/code93"
	"github.com/boombuler/barcode/datamatrix"
	"github.com/boombuler/barcode/pdf417"
	"github.com/boombuler/barcode/twooffive"
	"rsc.io/qr"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Module : les cartes de fidélité.
type Module struct{ a *appli.App }

const mod = "fidelite"

// Formats proposés.
var Formats = []struct{ Cle, Nom string }{
	{"auto", "Détecté tout seul"}, {"ean13", "EAN-13 (13 chiffres)"}, {"upca", "UPC-A (12 chiffres)"},
	{"ean8", "EAN-8 (8 chiffres)"}, {"code128", "Code 128"},
	{"code39", "Code 39"}, {"code93", "Code 93"}, {"codabar", "Codabar (bibliothèques…)"},
	{"itf", "ITF (2 parmi 5 entrelacé)"}, {"qr", "QR code"}, {"datamatrix", "Data Matrix"},
	{"pdf417", "PDF417 (code en blocs, ex. Starbucks)"}, {"aztec", "Aztec"}, {"aucun", "Pas de code (numéro seul)"},
}

func formatValide(f string) bool {
	for _, x := range Formats {
		if x.Cle == f {
			return true
		}
	}
	return false
}

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /fidelite", mod, appli.Membre, m.page)
	// Couleurs des enseignes (aucune donnée de la famille : sans session).
	a.Mux.HandleFunc("GET /fidelite/enseignes.css", feuilleEnseignes)
	a.AjouterRecherche(mod, m.chercher)
	a.Route("GET /fidelite/nouvelle", mod, appli.Membre, m.formulaire)
	a.Route("POST /fidelite/scanner", mod, appli.Membre, m.scanner)
	a.Route("POST /fidelite", mod, appli.Membre, m.creer)
	a.Route("GET /fidelite/{id}", mod, appli.Membre, m.carte)
	a.Route("GET /fidelite/{id}/modifier", mod, appli.Membre, m.formulaire)
	a.Route("POST /fidelite/{id}", mod, appli.Membre, m.modifier)
	a.Route("POST /fidelite/{id}/supprimer", mod, appli.Parent, m.supprimer)

	a.AjouterResume(mod, m.resume)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: appli.EmojiFidelite, Texte: "Une carte de fidélité", URL: "/fidelite/nouvelle"})
}

// CartesMax : cartes par famille (garde-fou).
const CartesMax = 200

// ligneCarte : une carte dans la liste, et la fin de son numéro.
type ligneCarte struct {
	donnees.Carte
	Fin    string
	Marque string // enseigne reconnue (classe « marque-… »), vide sinon
}

// finNumero : les 4 derniers caractères (pas les 4 derniers octets : un
// numéro peut contenir des lettres accentuées, formats « QR » et « aucun »).
func finNumero(numero string) string {
	r := []rune(Lisible(numero))
	if len(r) <= 4 {
		return string(r)
	}
	return string(r[len(r)-4:])
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	cartes, err := m.a.Q.CartesFamille(r.Context(), c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	lignes := make([]ligneCarte, 0, len(cartes))
	for _, ct := range cartes {
		lignes = append(lignes, ligneCarte{Carte: ct, Fin: finNumero(ct.Numero), Marque: Marque(ct.Enseigne, ct.CouleurEnseigne)})
	}
	m.a.Afficher(w, r, c, "fidelite/cartes", "Cartes de fidélité", mod, lignes)
}

func (m *Module) trouver(r *http.Request, c *appli.Contexte) (donnees.Carte, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return donnees.Carte{}, false
	}
	ct, err := m.a.Q.CarteParID(r.Context(), donnees.CarteParIDParams{ID: id, FamilleID: c.Famille.ID})
	return ct, err == nil
}

type vueCarte struct {
	Carte    donnees.Carte
	SVG      template.HTML // code-barres
	QR       template.URL  // QR code, PDF417 ou Aztec (image PNG)
	Large    bool          // image plus large que haute (PDF417)
	Probleme string
	Type     string // « EAN-13 (détecté) »
	Marque   string // enseigne reconnue (classe « marque-… »), vide sinon
	Numero   string // le numéro écrit sous le code (sans signe invisible)
}

// Long : code-barres long, aux barres fines sur un téléphone tenu droit.
func (v vueCarte) Long() bool {
	return strings.HasPrefix(string(v.SVG), `<svg class="code-barres long"`)
}

// imagePNG : le code agrandi (fx, fy : pixels par module, en largeur et en
// hauteur : barcode.Scale garderait les proportions), en image PNG noir et
// blanc dans l'adresse (data:), sans lissage.
func imagePNG(code barcode.Barcode, fx, fy int) template.URL {
	b := code.Bounds()
	grand := image.NewGray(image.Rect(0, 0, b.Dx()*fx, b.Dy()*fy))
	for y := 0; y < grand.Bounds().Dy(); y++ {
		for x := 0; x < grand.Bounds().Dx(); x++ {
			grand.Set(x, y, color.GrayModel.Convert(code.At(b.Min.X+x/fx, b.Min.Y+y/fy)))
		}
	}
	var tampon bytes.Buffer
	if err := png.Encode(&tampon, grand); err != nil {
		return ""
	}
	return template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(tampon.Bytes())) // #nosec G203 -- image produite ici
}

// lineaire : les codes-barres à une dimension dessinés par boombuler/barcode
// (Code 39, Code 93, Codabar, ITF).
func lineaire(numero, format string) (barcode.Barcode, error) {
	switch format {
	case "code39":
		// Sans clé de contrôle (comme sur les cartes) ; minuscules : mode ASCII complet.
		if code, err := code39.Encode(numero, false, false); err == nil {
			return code, nil
		}
		return code39.Encode(numero, false, true)
	case "code93":
		// Ses deux caractères de contrôle sont obligatoires (sinon illisible).
		if code, err := code93.Encode(numero, true, false); err == nil {
			return code, nil
		}
		return code93.Encode(numero, true, true)
	case "codabar":
		// Les lecteurs ne rendent pas les lettres de début et de fin (A à D) :
		// on les remet s'il le faut.
		n := strings.ToUpper(numero)
		if len(n) < 2 || !strings.ContainsRune("ABCD", rune(n[0])) || !strings.ContainsRune("ABCD", rune(n[len(n)-1])) {
			n = "A" + n + "A"
		}
		return codabar.Encode(n)
	case "itf":
		return twooffive.Encode(numero, true) // nombre pair de chiffres
	}
	return nil, ErrCode
}

// modules1D : un code à une dimension en « 1101… » (1 : barre noire), pour
// le dessiner en SVG comme les EAN et Code 128.
func modules1D(code barcode.Barcode) string {
	b := code.Bounds()
	var s strings.Builder
	for x := b.Min.X; x < b.Max.X; x++ {
		r, _, _, _ := code.At(x, b.Min.Y).RGBA()
		if r < 0x8000 {
			s.WriteByte('1')
		} else {
			s.WriteByte('0')
		}
	}
	return s.String()
}

// Dessin : le code de la carte (SVG ou QR), ou la raison s'il est impossible.
func Dessin(ct donnees.Carte) vueCarte {
	v := vueCarte{Carte: ct, Numero: Lisible(ct.Numero)}
	format := ct.Format
	if format == "auto" {
		format = FormatAuto(ct.Numero)
		v.Type = NomFormat(format) + " (détecté)"
	} else {
		v.Type = NomFormat(format)
	}
	switch format {
	case "aucun":
	case "qr":
		code, err := qr.Encode(ct.Numero, qr.M)
		if err != nil {
			v.Probleme = "Numéro trop long pour un QR code."
			break
		}
		code.Scale = 8
		v.QR = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG())) // #nosec G203 -- image produite ici
	case "pdf417":
		// Niveau de correction 2 : assez pour un écran de téléphone.
		code, err := pdf417.Encode(ct.Numero, 2)
		if err != nil {
			v.Probleme = "Numéro trop long pour un code PDF417."
			break
		}
		// Rangées étirées : environ trois fois plus large que haut (comme
		// sur les cartes ; un code trop plat se lit mal en caisse).
		b := code.Bounds()
		fy := max(3, b.Dx()/max(1, b.Dy()))
		v.QR, v.Large = imagePNG(code, 3, fy), true
	case "aztec":
		code, err := aztec.Encode([]byte(ct.Numero), 33, 0)
		if err != nil {
			v.Probleme = "Numéro trop long pour un code Aztec."
			break
		}
		v.QR = imagePNG(code, 8, 8)
	case "datamatrix":
		code, err := datamatrix.Encode(ct.Numero)
		if err != nil {
			v.Probleme = "Numéro trop long pour un code Data Matrix."
			break
		}
		v.QR = imagePNG(code, 8, 8)
	case "code39", "code93", "codabar", "itf":
		code, err := lineaire(ct.Numero, format)
		if err != nil {
			v.Probleme = "Ce numéro ne peut pas être mis dans ce format : essayez « Code 128 »."
			break
		}
		v.SVG = svgBarres(modules1D(code), ct.Numero)
	default:
		svg, err := SVG(ct.Numero, format)
		if err != nil {
			v.Probleme = "Ce numéro ne peut pas être mis dans ce format : essayez « Code 128 »."
			break
		}
		v.SVG = svg
	}
	return v
}

// carte : la carte en grand, à montrer en caisse.
func (m *Module) carte(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ct, ok := m.trouver(r, c)
	if !ok {
		m.a.PageErreur(w, r, c, http.StatusNotFound, "Carte introuvable", "Cette carte n'existe plus.")
		return
	}
	// Les cartes les plus montrées remontent en haut de la liste.
	if err := m.a.Q.CarteUtilisee(r.Context(), donnees.CarteUtiliseeParams{UtiliseeLe: time.Now().Unix(), ID: ct.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.Journal.Error("fidélité : carte utilisée", "erreur", err)
	}
	v := Dessin(ct)
	v.Marque = Marque(ct.Enseigne, ct.CouleurEnseigne)
	m.a.Afficher(w, r, c, "fidelite/carte", ct.Enseigne, mod, v)
}

type formCarte struct {
	Nouvelle bool
	Carte    donnees.Carte
	Formats  any
	Type     string // type de code de la carte (« EAN-13 (détecté) »)
	Reconnue bool   // enseigne reconnue : ses couleurs sont proposées
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := formCarte{Nouvelle: r.PathValue("id") == "", Formats: Formats, Carte: donnees.Carte{Format: "auto", Couleur: 1, CouleurEnseigne: 1}}
	if !f.Nouvelle {
		ct, ok := m.trouver(r, c)
		if !ok {
			m.a.PageErreur(w, r, c, http.StatusNotFound, "Carte introuvable", "Cette carte n'existe plus.")
			return
		}
		f.Carte = ct
		f.Type = Dessin(ct).Type
		f.Reconnue = trouverEnseigne(ct.Enseigne) != nil
	}
	titre := "Nouvelle carte"
	if !f.Nouvelle {
		titre = f.Carte.Enseigne
	}
	m.a.Afficher(w, r, c, "fidelite/formulaire", titre, mod, f)
}

type saisie struct {
	enseigne, numero, format, titulaire, notes string
	couleur, couleurEnseigne                   int64
}

func lire(r *http.Request) (saisie, string) {
	s := saisie{
		enseigne: strings.TrimSpace(r.PostFormValue("enseigne")), format: r.PostFormValue("format"),
		titulaire: strings.TrimSpace(r.PostFormValue("titulaire")), notes: strings.TrimSpace(r.PostFormValue("notes")),
	}
	// Numéro : sans les espaces (souvent tapés en groupes de 4), sauf pour
	// un QR code, un PDF417 ou un Aztec, qui peuvent en contenir (le code
	// redessiné doit être le même que celui de la carte).
	switch s.format {
	case "qr", "pdf417", "aztec", "datamatrix", "code39", "code93":
		s.numero = strings.TrimSpace(r.PostFormValue("numero"))
	case "code128":
		// Code 128 : des chiffres en groupes sont recollés ; avec des
		// lettres, les espaces font partie du code (carte scannée).
		s.numero = strings.TrimSpace(r.PostFormValue("numero"))
		if colle := strings.Join(strings.Fields(s.numero), ""); strings.Trim(colle, "0123456789") == "" {
			s.numero = colle
		}
	default:
		s.numero = strings.Join(strings.Fields(r.PostFormValue("numero")), "")
	}
	if n := utf8.RuneCountInString(s.enseigne); n < 1 || n > 60 {
		return s, "Le nom de l'enseigne doit faire entre 1 et 60 caractères."
	}
	if n := utf8.RuneCountInString(s.numero); n < 1 || n > 80 {
		return s, "Le numéro doit faire entre 1 et 80 caractères."
	}
	if !formatValide(s.format) {
		s.format = "auto"
	}
	if utf8.RuneCountInString(s.titulaire) > 60 || utf8.RuneCountInString(s.notes) > 500 {
		return s, "Titulaire (60) ou notes (500) trop longs."
	}
	s.couleur, _ = strconv.ParseInt(r.PostFormValue("couleur"), 10, 64)
	if s.couleur < 1 || s.couleur > 8 {
		s.couleur = 1
	}
	if r.PostFormValue("couleur_enseigne") == "1" {
		s.couleurEnseigne = 1
	}
	// Le format choisi doit pouvoir coder le numéro.
	if v := Dessin(donnees.Carte{Numero: s.numero, Format: s.format}); v.Probleme != "" {
		return s, v.Probleme
	}
	return s, ""
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	s, msg := lire(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if n, err := m.a.Q.CompterCartes(r.Context(), c.Famille.ID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= CartesMax {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("Trop de cartes (%d au plus) : supprimez-en d'abord.", CartesMax))
		return
	}
	ct, err := m.a.Q.CreerCarte(r.Context(), donnees.CreerCarteParams{
		FamilleID: c.Famille.ID, Enseigne: s.enseigne, Numero: s.numero, Format: s.format, Couleur: s.couleur,
		CouleurEnseigne: s.couleurEnseigne, Titulaire: s.titulaire, Notes: s.notes, CreeLe: time.Now().Unix(),
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Carte enregistrée ✓")
	m.a.Rediriger(w, r, fmt.Sprintf("/fidelite/%d", ct.ID))
}

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ct, ok := m.trouver(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Carte introuvable.")
		return
	}
	s, msg := lire(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if err := m.a.Q.ModifierCarte(r.Context(), donnees.ModifierCarteParams{
		Enseigne: s.enseigne, Numero: s.numero, Format: s.format, Couleur: s.couleur, CouleurEnseigne: s.couleurEnseigne,
		Titulaire: s.titulaire, Notes: s.notes, ID: ct.ID, FamilleID: c.Famille.ID,
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Carte enregistrée ✓")
	m.a.Rediriger(w, r, fmt.Sprintf("/fidelite/%d", ct.ID))
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ct, ok := m.trouver(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Carte introuvable.")
		return
	}
	if err := m.a.Q.SupprimerCarte(r.Context(), donnees.SupprimerCarteParams{ID: ct.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Carte « "+ct.Enseigne+" » supprimée")
	m.a.Rediriger(w, r, "/fidelite")
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	n, err := m.a.Q.CompterCartes(ctx, c.Famille.ID)
	if err != nil || n == 0 {
		return appli.Resume{Info: "Aucune carte", Vide: true}
	}
	return appli.Resume{Info: appli.Pluriel(n, "carte", "cartes")}
}
