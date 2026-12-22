-- Courses rangees dans les reserves, codes-barres retenus, garde alternee,
-- prix d'un compteur.

-- Produit pris et deja range dans les reserves.
ALTER TABLE produits ADD COLUMN range_le INTEGER NOT NULL DEFAULT 0;
-- Remis " a prendre " : il faudra le ranger de nouveau, quel que soit le chemin.
CREATE TRIGGER produits_a_ranger AFTER UPDATE OF pris ON produits WHEN NEW.pris = 0 AND NEW.range_le <> 0 BEGIN
  UPDATE produits SET range_le = 0 WHERE id = NEW.id;
END;

-- Ce que la famille a deja range : le nom d'un code-barres (cle
-- " code:3017620422003 ") et l'endroit d'un produit (cle " nom:farine ").
CREATE TABLE reserves_memoire (
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  cle        TEXT    NOT NULL,
  nom        TEXT    NOT NULL,
  lieu       TEXT    NOT NULL,
  detail     TEXT    NOT NULL DEFAULT '',
  vu_le      INTEGER NOT NULL,
  PRIMARY KEY (famille_id, cle)
) WITHOUT ROWID;

-- Garde alternee : une semaine sur deux a la maison, a partir du jour debut
-- (jour d'arrivee). Avant depuis, rien n'est calcule.
CREATE TABLE gardes (
  membre_id  INTEGER PRIMARY KEY REFERENCES membres(id) ON DELETE CASCADE,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  debut      TEXT    NOT NULL,
  depuis     TEXT    NOT NULL,
  chez       TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX gardes_famille ON gardes(famille_id);
-- Semaines echangees (vacances, imprevu) : jour ou la semaine commence.
CREATE TABLE gardes_echanges (
  membre_id INTEGER NOT NULL REFERENCES gardes(membre_id) ON DELETE CASCADE,
  semaine   TEXT    NOT NULL,
  PRIMARY KEY (membre_id, semaine)
) WITHOUT ROWID;

-- Prix d'une unite, en dix-milliemes (0,2016 : 2016 ; 0 : pas indique).
ALTER TABLE compteurs ADD COLUMN prix INTEGER NOT NULL DEFAULT 0;

-- La prise a-t-elle fait baisser le stock ? (decochee : seulement dans ce cas)
ALTER TABLE medicaments_prises ADD COLUMN decompte INTEGER NOT NULL DEFAULT 1;
-- " Tout le monde a vote " : dit une seule fois a celui qui a pose la question.
ALTER TABLE sondages ADD COLUMN avis_le INTEGER NOT NULL DEFAULT 0;

-- Agenda externe relu sans changement : ses evenements ne sont pas reecrits.
ALTER TABLE agenda_abonnements ADD COLUMN empreinte TEXT NOT NULL DEFAULT '';

-- Rappels des taches, lus chaque minute : seulement les taches qui en ont un.
DROP INDEX IF EXISTS taches_rappel;
CREATE INDEX taches_a_rappeler ON taches(famille_id) WHERE active = 1 AND (rappel <> '' OR reporte_heure <> '' OR rappel_avant <> '');
