-- Taches : rappel en avance, modeles, commentaires.
--
-- rappel_avant : en plus du rappel du jour, '15min' ou '1h' avant l'heure,
-- ou 'veille' (la veille a 18 h) ; vide : aucun.
ALTER TABLE taches ADD COLUMN rappel_avant TEXT NOT NULL DEFAULT '';

-- Modeles (" Depart en vacances ") : ouvrent le formulaire d'une nouvelle
-- tache deja rempli. Dans leur propre table : jamais a faire, jamais
-- rappeles. etapes : les sous-taches, une par ligne.
CREATE TABLE taches_modeles (
  id          INTEGER PRIMARY KEY,
  famille_id  INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  titre       TEXT    NOT NULL,
  description TEXT    NOT NULL DEFAULT '',
  etapes      TEXT    NOT NULL DEFAULT '',
  important   INTEGER NOT NULL DEFAULT 0,
  -- Comme la tache d'origine : vu par son createur seul, ou les parents.
  privee      INTEGER NOT NULL DEFAULT 0,
  parents     INTEGER NOT NULL DEFAULT 0,
  cree_par    INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  cree_le     INTEGER NOT NULL
);
CREATE INDEX taches_modeles_famille ON taches_modeles(famille_id);

-- Commentaires (" Il manque du produit ") : vus par ceux qui voient la tache.
CREATE TABLE taches_commentaires (
  id        INTEGER PRIMARY KEY,
  tache_id  INTEGER NOT NULL REFERENCES taches(id) ON DELETE CASCADE,
  membre_id INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  texte     TEXT    NOT NULL,
  cree_le   INTEGER NOT NULL
);
CREATE INDEX taches_commentaires_tache ON taches_commentaires(tache_id, id);
