// SPDX-License-Identifier: GPL-3.0-or-later

package reserves

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"familycocon/internal/dehors"
	"familycocon/internal/version"
)

// Open Food Facts : le nom d'un code-barres encore inconnu de la famille.
// Coupé par défaut (FC_OPENFOODFACTS=oui pour l'ouvrir) : c'est le serveur
// qui demande, avec le numéro du code-barres seulement, rien sur la famille.
// Le nom trouvé est proposé, jamais enregistré sans être relu.
//
// Données sous licence ODbL : la source est écrite sur la page.

const (
	offDelai     = 5 * time.Second
	offTailleMax = 256 << 10
	offParMinute = 12 // le service en permet 15 par adresse
)

// Changés par les tests (faux service sur 127.0.0.1).
var (
	offAdresse        = "https://world.openfoodfacts.org"
	offPermettreLocal = false
)

type openFoodFacts struct {
	client *http.Client
	mu     sync.Mutex
	debut  time.Time // de la minute en cours
	n      int       // demandes dans cette minute
}

func nouvelOpenFoodFacts() *openFoodFacts {
	return &openFoodFacts{client: dehors.Client(offPermettreLocal, offDelai)}
}

// permis : encore une demande dans cette minute ?
func (o *openFoodFacts) permis(maintenant time.Time) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if maintenant.Sub(o.debut) >= time.Minute {
		o.debut, o.n = maintenant, 0
	}
	o.n++
	return o.n <= offParMinute
}

type produitTrouve struct{ Nom, Marque, Detail string }

// chercher : le produit de ce code-barres. nil : inconnu, ou service pas
// joint (err) : on écrit alors le nom à la main, comme sans l'option.
func (o *openFoodFacts) chercher(ctx context.Context, code string) (*produitTrouve, error) {
	if !o.permis(time.Now()) {
		return nil, errors.New("trop de demandes cette minute")
	}
	corps, err := dehors.Lire(ctx, o.client, offAdresse+"/api/v3/product/"+url.PathEscape(code)+".json?lc=fr&fields=product_name,product_name_fr,brands,quantity",
		"FamilyCocon/"+version.Version, "application/json", offTailleMax)
	if errors.Is(err, dehors.ErrAbsent) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rep struct {
		Product struct {
			Nom      string `json:"product_name"`
			NomFR    string `json:"product_name_fr"`
			Marques  string `json:"brands"`
			Quantite string `json:"quantity"`
		} `json:"product"`
	}
	if err := json.Unmarshal(corps, &rep); err != nil {
		return nil, errors.New("réponse illisible")
	}
	x := rep.Product
	marque, _, _ := strings.Cut(x.Marques, ",")
	p := &produitTrouve{Nom: court(x.NomFR, nomMax), Marque: court(marque, nomMax), Detail: court(strings.TrimSuffix(strings.TrimSpace(x.Quantite), " e"), detailMax)}
	if p.Nom == "" {
		p.Nom = court(x.Nom, nomMax)
	}
	if p.Nom == "" {
		p.Nom = p.Marque
	}
	if p.Nom == "" {
		return nil, nil
	}
	return p, nil
}

// court : sur une ligne, sans caractère de contrôle, longueur bornée.
func court(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(strings.ToValidUTF8(s, "")), " "))
	return strings.TrimSpace(string(r[:min(len(r), n)]))
}
