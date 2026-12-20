-- Abonnement a un agenda externe (.ics de l'ecole, du club...) : relu toutes
-- les 6 heures. Ses evenements vont dans la table evenements avec
-- abonnement_id (lecture seule), et partent avec l'abonnement.
CREATE TABLE agenda_abonnements (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  nom        TEXT    NOT NULL,
  url        TEXT    NOT NULL,
  lu_le      INTEGER NOT NULL DEFAULT 0,
  erreur     TEXT    NOT NULL DEFAULT '',
  nb         INTEGER NOT NULL DEFAULT 0,
  cree_par   INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX agenda_abonnements_lu ON agenda_abonnements(lu_le);

ALTER TABLE evenements ADD COLUMN abonnement_id INTEGER REFERENCES agenda_abonnements(id) ON DELETE CASCADE;
CREATE INDEX evenements_abonnement ON evenements(abonnement_id);
