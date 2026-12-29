// SPDX-License-Identifier: GPL-3.0-or-later

package base

import (
	"context"
	"database/sql"
	"sync"
)

// preparesMax : requêtes gardées prêtes. Chacune prend quelques Kio de mémoire
// (hors de celle que Go surveille) : assez pour les pages courantes, pas pour
// toutes les requêtes de l'appli.
const preparesMax = 128

// Preparees : la base, avec ses requêtes les plus courantes gardées prêtes.
// SQLite met souvent plus de temps à comprendre une requête qu'à la faire ;
// l'accueil en fait des dizaines, toujours les mêmes.
//
// S'utilise à la place de *sql.DB (donnees.New). Les transactions n'y passent
// pas : elles gardent leur *sql.Tx.
type Preparees struct {
	db      *sql.DB
	mu      sync.Mutex
	gardees map[string]*preparee
	tour    uint64 // avance à chaque requête : la plus ancienne est retirée
}

type preparee struct {
	st      *sql.Stmt
	encours int    // appels en train de s'en servir : pas retirée
	vue     uint64 // tour de la dernière utilisation
}

// Garder : les requêtes de db, gardées prêtes.
func Garder(db *sql.DB) *Preparees {
	return &Preparees{db: db, gardees: map[string]*preparee{}}
}

// prendre : la requête prête ; rendre est à appeler une fois la requête lancée
// (database/sql attend lui-même la fin de la lecture avant de la fermer).
func (p *Preparees) prendre(ctx context.Context, requete string) (*preparee, error) {
	if x := p.connue(requete, nil); x != nil {
		return x, nil
	}
	// Hors du verrou : la seule connexion est peut-être prise.
	st, err := p.db.PrepareContext(ctx, requete)
	if err != nil {
		return nil, err
	}
	return p.connue(requete, st), nil
}

// connue : la requête déjà gardée, ou st gardée à partir de maintenant.
func (p *Preparees) connue(requete string, st *sql.Stmt) *preparee {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tour++
	x := p.gardees[requete]
	switch {
	case x == nil && st == nil:
		return nil
	case x == nil:
		if len(p.gardees) >= preparesMax {
			p.retirer()
		}
		x = &preparee{st: st}
		p.gardees[requete] = x
	case st != nil:
		defer st.Close() // préparée deux fois en même temps
	}
	x.encours++
	x.vue = p.tour
	return x
}

// retirer : la requête qui n'a pas servi depuis le plus longtemps.
func (p *Preparees) retirer() {
	ancienne := ""
	for r, x := range p.gardees {
		if x.encours == 0 && (ancienne == "" || x.vue < p.gardees[ancienne].vue) {
			ancienne = r
		}
	}
	if ancienne != "" {
		_ = p.gardees[ancienne].st.Close()
		delete(p.gardees, ancienne)
	}
}

func (p *Preparees) rendre(x *preparee) {
	p.mu.Lock()
	x.encours--
	p.mu.Unlock()
}

func (p *Preparees) ExecContext(ctx context.Context, requete string, args ...any) (sql.Result, error) {
	x, err := p.prendre(ctx, requete)
	if err != nil {
		return nil, err
	}
	defer p.rendre(x)
	return x.st.ExecContext(ctx, args...)
}

func (p *Preparees) QueryContext(ctx context.Context, requete string, args ...any) (*sql.Rows, error) {
	x, err := p.prendre(ctx, requete)
	if err != nil {
		return nil, err
	}
	defer p.rendre(x)
	return x.st.QueryContext(ctx, args...)
}

func (p *Preparees) QueryRowContext(ctx context.Context, requete string, args ...any) *sql.Row {
	x, err := p.prendre(ctx, requete)
	if err != nil {
		return p.db.QueryRowContext(ctx, requete, args...) // la même erreur, rendue par Scan
	}
	defer p.rendre(x)
	return x.st.QueryRowContext(ctx, args...)
}

func (p *Preparees) PrepareContext(ctx context.Context, requete string) (*sql.Stmt, error) {
	return p.db.PrepareContext(ctx, requete)
}
