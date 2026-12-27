// SPDX-License-Identifier: GPL-3.0-or-later

// Package urgence : la fiche urgence / baby-sitter de la famille (page
// /urgence). Les numéros d'urgence nationaux, l'adresse du domicile, comment
// joindre les parents, le médecin, l'école, la santé de chaque enfant
// (allergies, traitement…), les allergies alimentaires de chacun et des consignes libres.
//
// Elle fait partie du socle (pas un module qu'on désactive) : on en a
// besoin le jour où rien d'autre ne compte.
//
// Droits : tous les membres la lisent ; seuls les parents la modifient.
// Imprimable (règles @media print d'app.css) et gardée par le service
// worker pour être lue sans réseau (comme la liste de courses).
package urgence

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/allergies"
	"familycocon/internal/appli"
	"familycocon/internal/contacts"
	"familycocon/internal/donnees"
)

// Plafonds de taille (en caractères).
const (
	courtMax     = 80   // médecin, école
	telMax       = 30   // un numéro de téléphone
	adresseMax   = 200  // adresse du domicile
	joindreMax   = 300  // pour joindre les parents
	santeMax     = 500  // santé d'un enfant
	allergiesMax = 200  // allergies alimentaires d'un membre
	consignesMax = 2000 // consignes libres
)

// Module : la fiche urgence.
type Module struct{ a *appli.App }

// Brancher ajoute les routes de la fiche.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /urgence", "", appli.Membre, m.page)
	a.Route("GET /urgence/modifier", "", appli.Parent, m.formulaire)
	a.Route("POST /urgence", "", appli.Parent, m.enregistrer)
	m.brancherSoiree() // lien de la baby-sitter (soiree.go)
	// Un enfant qui quitte la famille : ses données de santé partent avec lui.
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		if err := q.SupprimerSoireesDe(ctx, donnees.SupprimerSoireesDeParams{FamilleID: famille, CreePar: membre}); err != nil {
			return err
		}
		if err := q.SupprimerAllergies(ctx, donnees.SupprimerAllergiesParams{MembreID: membre, FamilleID: famille}); err != nil {
			return err
		}
		return q.SupprimerSante(ctx, donnees.SupprimerSanteParams{MembreID: membre, FamilleID: famille})
	})
}

// Numero : un numéro d'urgence national.
type Numero struct {
	Numero, Nom, Aide string
}

// Nationaux : les numéros d'urgence (France), écrits dans la page.
var Nationaux = []Numero{
	{"15", "SAMU", "urgence médicale"},
	{"18", "Pompiers", "incendie, accident, malaise"},
	{"17", "Police, gendarmerie", ""},
	{"112", "Urgence européenne", "depuis n'importe quel téléphone, dans toute l'Europe"},
	{"114", "Urgence par SMS", "pour qui ne peut pas parler ou entendre"},
}

// Enfant : la santé d'un enfant.
type Enfant struct {
	Membre donnees.Membre
	Sante  string
}

// Allergique : les allergies alimentaires d'un membre (parents compris),
// surveillées par les menus. Surveille : ce que l'appli a compris.
type Allergique struct {
	Membre           donnees.Membre
	Texte, Surveille string
}

// vueUrgence : la fiche affichée (ou le formulaire).
type vueUrgence struct {
	Fiche      donnees.Urgence
	Nationaux  []Numero
	Enfants    []Enfant
	Allergies  []Allergique // tous les membres, dans l'ordre
	ModifieLe  string       // « lundi 7 décembre », vide : jamais remplie
	ModifiePar string
	Max        map[string]int // plafonds, pour les maxlength du formulaire
}

// Tel : le numéro pour un lien tel: (chiffres et + seulement).
func (v *vueUrgence) Tel(t string) string { return contacts.LienTel(t) }

// ASurveiller : quelqu'un a une allergie alimentaire.
func (v *vueUrgence) ASurveiller() bool {
	return slices.ContainsFunc(v.Allergies, func(x Allergique) bool { return x.Surveille != "" })
}

// lire : la fiche de la famille (vide si jamais remplie) et la santé des enfants.
func (m *Module) lire(ctx context.Context, c *appli.Contexte) (*vueUrgence, error) {
	v := &vueUrgence{Nationaux: Nationaux, Max: map[string]int{"court": courtMax, "tel": telMax,
		"adresse": adresseMax, "joindre": joindreMax, "sante": santeMax, "allergies": allergiesMax, "consignes": consignesMax}}
	f, err := m.a.Q.LireUrgence(ctx, c.Famille.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	v.Fiche = f
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	if f.ModifieLe > 0 {
		// « le vendredi 11 décembre », avec l'année si elle est passée.
		v.ModifieLe = appli.Minuscule(appli.DateLongueAn(c.Heure(f.ModifieLe), c.Maintenant()))
		for _, mb := range membres {
			if f.ModifiePar.Valid && mb.ID == f.ModifiePar.Int64 {
				v.ModifiePar = mb.Nom
			}
		}
	}
	sante, err := m.a.Q.SanteFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	parMembre := map[int64]string{}
	for _, s := range sante {
		parMembre[s.MembreID] = s.Sante
	}
	champs, err := m.a.Q.AllergiesFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	textes := map[int64]string{}
	for _, x := range champs {
		textes[x.MembreID] = x.Texte
	}
	for _, mb := range membres {
		if mb.Role != appli.RoleParent {
			v.Enfants = append(v.Enfants, Enfant{Membre: mb, Sante: parMembre[mb.ID]})
		}
		v.Allergies = append(v.Allergies, Allergique{Membre: mb, Texte: textes[mb.ID],
			Surveille: allergies.Pour(mb, textes[mb.ID], parMembre[mb.ID]).Noms()})
	}
	return v, nil
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.lire(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "urgence/fiche", "Fiche urgence", "", v)
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.lire(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "urgence/formulaire", "Modifier la fiche urgence", "", v)
}

// champ : un champ du formulaire, sans espaces autour, à sa taille maximale.
type champ struct {
	nom, libelle string
	max          int
	tel          bool // un numéro de téléphone (chiffres, espaces, + . - ( ))
}

var champs = []champ{
	{"adresse", "Adresse", adresseMax, false},
	{"joindre", "Pour nous joindre", joindreMax, false},
	{"medecin", "Médecin", courtMax, false},
	{"medecin_tel", "Téléphone du médecin", telMax, true},
	{"ecole", "École", courtMax, false},
	{"ecole_tel", "Téléphone de l'école", telMax, true},
	{"antipoison", "Centre antipoison", telMax, true},
	{"consignes", "Consignes", consignesMax, false},
}

// telValide : un numéro (chiffres, espaces et + . - ( ) seulement).
func telValide(t string) bool {
	for _, r := range t {
		if !(r >= '0' && r <= '9') && !strings.ContainsRune(" +.-()", r) {
			return false
		}
	}
	return true
}

// lireChamps : les champs du formulaire, vérifiés (message d'erreur sinon).
func lireChamps(r *http.Request) (map[string]string, string) {
	v := map[string]string{}
	for _, ch := range champs {
		s := strings.TrimSpace(strings.ReplaceAll(r.PostFormValue(ch.nom), "\r\n", "\n"))
		if utf8.RuneCountInString(s) > ch.max {
			return nil, ch.libelle + " : " + strconv.Itoa(ch.max) + " caractères au plus."
		}
		if ch.tel && !telValide(s) {
			return nil, ch.libelle + " : un numéro de téléphone (chiffres seulement)."
		}
		v[ch.nom] = s
	}
	return v, ""
}

// errFicheChangee : quelqu'un a enregistré la fiche depuis l'ouverture du formulaire.
var errFicheChangee = errors.New("fiche urgence changée entre-temps")

func (m *Module) enregistrer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		m.a.Echec(w, r, http.StatusBadRequest, "Formulaire invalide.")
		return
	}
	v, msg := lireChamps(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	// Santé : seulement les enfants actifs de la famille (les champs
	// d'autres membres sont ignorés).
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	sante, manger := map[int64]string{}, map[int64]string{}
	for _, mb := range membres {
		if nom := "allergies_" + strconv.FormatInt(mb.ID, 10); r.PostForm.Has(nom) {
			s := strings.Join(strings.Fields(r.PostFormValue(nom)), " ")
			if utf8.RuneCountInString(s) > allergiesMax {
				m.a.Echec(w, r, http.StatusBadRequest, "Allergies de "+mb.Nom+" : "+strconv.Itoa(allergiesMax)+" caractères au plus.")
				return
			}
			manger[mb.ID] = s
		}
		if mb.Role == appli.RoleParent {
			continue
		}
		nom := "sante_" + strconv.FormatInt(mb.ID, 10)
		// Enfant absent du formulaire (arrivé après son ouverture) : sa
		// santé n'est pas touchée (ni effacée).
		if _, ok := r.PostForm[nom]; !ok {
			continue
		}
		s := strings.TrimSpace(strings.ReplaceAll(r.PostFormValue(nom), "\r\n", "\n"))
		if utf8.RuneCountInString(s) > santeMax {
			m.a.Echec(w, r, http.StatusBadRequest, "Santé de "+mb.Nom+" : "+strconv.Itoa(santeMax)+" caractères au plus.")
			return
		}
		sante[mb.ID] = s
	}
	// version : la fiche telle qu'elle était à l'ouverture du formulaire
	// (son modifie_le, 0 si jamais remplie). Absente : pas de vérification
	// (vieille page gardée par le service worker).
	version, avecVersion := int64(0), r.PostForm.Has("version")
	if avecVersion {
		version, _ = strconv.ParseInt(r.PostFormValue("version"), 10, 64)
	}
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		// Lue dans la transaction (une seule écriture à la fois) : personne
		// ne peut enregistrer entre la vérification et l'écriture.
		f, err := q.LireUrgence(ctx, c.Famille.ID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if avecVersion && f.ModifieLe != version {
			return errFicheChangee
		}
		// La version avance toujours, même pour deux envois dans la même seconde.
		if err := q.EnregistrerUrgence(ctx, donnees.EnregistrerUrgenceParams{FamilleID: c.Famille.ID,
			Adresse: v["adresse"], Joindre: v["joindre"], Medecin: v["medecin"], MedecinTel: v["medecin_tel"],
			Ecole: v["ecole"], EcoleTel: v["ecole_tel"], Antipoison: v["antipoison"], Consignes: v["consignes"],
			ModifieLe: max(time.Now().Unix(), f.ModifieLe+1), ModifiePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}}); err != nil {
			return err
		}
		for id, s := range manger {
			err := error(nil)
			if s == "" {
				err = q.SupprimerAllergies(ctx, donnees.SupprimerAllergiesParams{MembreID: id, FamilleID: c.Famille.ID})
			} else {
				err = q.EnregistrerAllergies(ctx, donnees.EnregistrerAllergiesParams{MembreID: id, FamilleID: c.Famille.ID, Texte: s})
			}
			if err != nil {
				return err
			}
		}
		for id, s := range sante {
			if s == "" {
				if err := q.SupprimerSante(ctx, donnees.SupprimerSanteParams{MembreID: id, FamilleID: c.Famille.ID}); err != nil {
					return err
				}
				continue
			}
			if err := q.EnregistrerSante(ctx, donnees.EnregistrerSanteParams{MembreID: id, FamilleID: c.Famille.ID, Sante: s}); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, errFicheChangee) {
		m.a.Echec(w, r, http.StatusConflict, "La fiche vient de changer : copiez vos ajouts, puis rechargez la page.")
		return
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Journal.Info("fiche urgence modifiée", "famille", c.Famille.ID, "par", c.Membre.ID)
	m.a.Publier(c, "menus", "") // les alertes des menus ont pu changer
	m.a.Flash(w, "Fiche urgence enregistrée ✓")
	// Page rechargée en entier : le service worker garde la nouvelle copie.
	m.a.RedirigerComplet(w, r, "/urgence")
}
