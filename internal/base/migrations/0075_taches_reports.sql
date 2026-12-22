-- Taches : important, report d'une seule fois, sous-taches.
--
-- La date d'une tache " une fois " (date_rappel) est maintenant son jour,
-- avec ou sans heure de rappel : passee et pas faite, la tache est en retard.
--
-- important : 1, la tache passe en tete de la liste.
ALTER TABLE taches ADD COLUMN important INTEGER NOT NULL DEFAULT 0;

-- Report d'une tache qui revient : seule la fois reporte_cle (occurrence)
-- est decalee, au jour reporte_au (AAAA-MM-JJ) ; reporte_heure (HH:MM, vide :
-- l'heure habituelle) : rappel de ce jour-la (" Ce soir "). Une tache " une
-- fois " change simplement de date.
ALTER TABLE taches ADD COLUMN reporte_cle TEXT NOT NULL DEFAULT '';
ALTER TABLE taches ADD COLUMN reporte_au TEXT NOT NULL DEFAULT '';
ALTER TABLE taches ADD COLUMN reporte_heure TEXT NOT NULL DEFAULT '';

-- Sous-taches. cochee : la cle de l'occurrence ou elle a ete cochee ; a la
-- fois suivante la cle change, et la sous-tache est de nouveau a faire.
CREATE TABLE taches_etapes (
  id       INTEGER PRIMARY KEY,
  tache_id INTEGER NOT NULL REFERENCES taches(id) ON DELETE CASCADE,
  rang     INTEGER NOT NULL,
  texte    TEXT    NOT NULL,
  cochee   TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX taches_etapes_tache ON taches_etapes(tache_id, rang);
