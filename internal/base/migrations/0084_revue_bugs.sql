-- Revue des bugs du 25/12/2026 (SPEC « Revue des bugs (25/12/2026) »).

-- Documents d'un voyage, d'une activite ou d'un objet de l'inventaire :
-- detaches des qu'il est supprime, comme en 0056 et 0069. Sans cela, le
-- suivant reprenait son id et montrait ses documents.
CREATE TRIGGER joints_voyages AFTER DELETE ON voyages BEGIN
  UPDATE pieces_jointes SET objet_id = 0 WHERE famille_id = OLD.famille_id AND module = 'voyages' AND objet_id = OLD.id;
END;
CREATE TRIGGER joints_activites AFTER DELETE ON activites BEGIN
  UPDATE pieces_jointes SET objet_id = 0 WHERE famille_id = OLD.famille_id AND module = 'activites' AND objet_id = OLD.id;
END;
CREATE TRIGGER joints_inventaire AFTER DELETE ON inventaire BEGIN
  UPDATE pieces_jointes SET objet_id = 0 WHERE famille_id = OLD.famille_id AND module = 'inventaire' AND objet_id = OLD.id;
END;
UPDATE pieces_jointes SET objet_id = 0
WHERE (module = 'voyages' AND NOT EXISTS (SELECT 1 FROM voyages v WHERE v.id = pieces_jointes.objet_id AND v.famille_id = pieces_jointes.famille_id))
   OR (module = 'activites' AND NOT EXISTS (SELECT 1 FROM activites a WHERE a.id = pieces_jointes.objet_id AND a.famille_id = pieces_jointes.famille_id))
   OR (module = 'inventaire' AND NOT EXISTS (SELECT 1 FROM inventaire i WHERE i.id = pieces_jointes.objet_id AND i.famille_id = pieces_jointes.famille_id));

-- Un plein a ete oublie juste avant celui-ci : pas de consommation calculee.
ALTER TABLE carnet ADD COLUMN oublie INTEGER NOT NULL DEFAULT 0;

-- Lignes deja reprises de Fuelio (leur identifiant). Une ligne corrigee ou
-- supprimee ensuite dans l'appli ne revient pas a la reprise suivante.
CREATE TABLE fuelio_lignes (
  vehicule_id INTEGER NOT NULL REFERENCES vehicules(id) ON DELETE CASCADE,
  cle         TEXT    NOT NULL,
  PRIMARY KEY (vehicule_id, cle)
) WITHOUT ROWID;

-- Anciennes regles d'une habitude : les jours d'avant « jusqu_au » (non
-- compris) se comptent avec elles. Changer la cible ne casse plus la serie.
CREATE TABLE habitudes_avant (
  habitude_id INTEGER NOT NULL REFERENCES habitudes(id) ON DELETE CASCADE,
  jusqu_au    TEXT    NOT NULL,  -- AAAA-MM-JJ : jour du changement
  repetition  TEXT    NOT NULL,
  cible       INTEGER NOT NULL,
  PRIMARY KEY (habitude_id, jusqu_au)
) WITHOUT ROWID;
