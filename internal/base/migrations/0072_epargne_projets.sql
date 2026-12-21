-- Epargne d'un projet : montant a mettre de cote (0 : pas d'epargne) et
-- versements (negatif : argent repris). operation_id : l'ecriture faite au
-- budget en meme temps (supprimees ensemble).
ALTER TABLE projets ADD COLUMN epargne INTEGER NOT NULL DEFAULT 0;

CREATE TABLE projet_versements (
  id           INTEGER PRIMARY KEY,
  projet_id    INTEGER NOT NULL REFERENCES projets(id) ON DELETE CASCADE,
  famille_id   INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  montant      INTEGER NOT NULL,
  jour         TEXT    NOT NULL,
  membre_id    INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  operation_id INTEGER REFERENCES operations(id) ON DELETE SET NULL,
  cree_le      INTEGER NOT NULL
);
CREATE INDEX projet_versements_projet ON projet_versements(projet_id);
CREATE INDEX projet_versements_operation ON projet_versements(operation_id);
