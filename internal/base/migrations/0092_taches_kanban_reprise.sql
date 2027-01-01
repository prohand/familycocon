-- Taches : vue kanban, categories personnelles, reprise d'une autre appli.

-- Ou en est la tache : '' (a faire), 'encours' ou 'attente'. " Fait " reste une
-- coche (taches_faites). etat_cle : l'occurrence pour laquelle il vaut ; a la
-- fois suivante la cle change, et la tache est de nouveau " a faire " (comme
-- les sous-taches).
ALTER TABLE taches ADD COLUMN etat TEXT NOT NULL DEFAULT '';
ALTER TABLE taches ADD COLUMN etat_cle TEXT NOT NULL DEFAULT '';

-- Categorie personnelle : vue par ce membre seul (0 : toute la famille).
ALTER TABLE categories_taches ADD COLUMN perso_de INTEGER NOT NULL DEFAULT 0;

-- Ce qu'un membre a deja repris d'une autre appli (source : 'tududi') : la
-- meme sauvegarde envoyee deux fois n'ajoute rien en double.
CREATE TABLE reprises (
  membre_id INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  source    TEXT    NOT NULL,
  cle       TEXT    NOT NULL,
  PRIMARY KEY (membre_id, source, cle)
) WITHOUT ROWID;
