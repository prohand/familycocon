-- Compteur remplace : le dernier chiffre de l'ancien et le premier du nouveau
-- peuvent etre notes le meme jour (avant : le second effacait le premier).
-- Table refaite : SQLite ne sait pas changer une contrainte UNIQUE.
CREATE TABLE compteurs_releves_neuve (
  id          INTEGER PRIMARY KEY,
  compteur_id INTEGER NOT NULL REFERENCES compteurs(id) ON DELETE CASCADE,
  jour        TEXT    NOT NULL,
  valeur      INTEGER NOT NULL, -- milliemes d'unite
  neuf        INTEGER NOT NULL DEFAULT 0, -- 1 : premier releve d'un compteur remplace
  UNIQUE (compteur_id, jour, neuf)
);
INSERT INTO compteurs_releves_neuve (id, compteur_id, jour, valeur, neuf)
  SELECT id, compteur_id, jour, valeur, neuf FROM compteurs_releves;
DROP TABLE compteurs_releves;
ALTER TABLE compteurs_releves_neuve RENAME TO compteurs_releves;
