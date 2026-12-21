-- Recettes plus completes : nombre de personnes (0 : inconnu), temps total
-- (minutes), page d'ou elle vient, photo (pieces/<famille>/<fichier>.jpg).
ALTER TABLE recettes ADD COLUMN personnes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE recettes ADD COLUMN minutes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE recettes ADD COLUMN source TEXT NOT NULL DEFAULT '';
ALTER TABLE recettes ADD COLUMN photo TEXT NOT NULL DEFAULT '';
-- Repas prevu pour un autre nombre de personnes que la recette (0 : pareil) :
-- ses quantites sont adaptees, la recette ne change pas.
ALTER TABLE repas ADD COLUMN personnes INTEGER NOT NULL DEFAULT 0;
