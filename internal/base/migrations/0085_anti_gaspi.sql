-- Anti-gaspi (SPEC " Cuisiner ce qu'on a, moins jeter ").

-- Produit ouvert, produit congele : le jour (vide : non).
ALTER TABLE reserves ADD COLUMN ouvert_le  TEXT NOT NULL DEFAULT '';
ALTER TABLE reserves ADD COLUMN congele_le TEXT NOT NULL DEFAULT '';

-- " Racheter quand il n'en reste que 2 " (0 : jamais). Retenu pour la
-- prochaine fois avec l'endroit du produit.
ALTER TABLE reserves         ADD COLUMN seuil INTEGER NOT NULL DEFAULT 0;
ALTER TABLE reserves_memoire ADD COLUMN seuil INTEGER NOT NULL DEFAULT 0;

-- Ce qui sort des reserves : fini ou jete, avec sa valeur si le prix est
-- connu des courses (centimes, 0 : inconnue). Garde 2 ans.
CREATE TABLE reserves_sorties (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  nom        TEXT    NOT NULL,
  jour       TEXT    NOT NULL,
  jete       INTEGER NOT NULL DEFAULT 0,
  nombre     INTEGER NOT NULL DEFAULT 1,
  valeur     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX reserves_sorties_famille ON reserves_sorties(famille_id, jour);
