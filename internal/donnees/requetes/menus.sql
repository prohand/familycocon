-- Menus.

-- name: RepasPeriode :many
SELECT * FROM repas WHERE famille_id = ? AND jour >= sqlc.arg(du) AND jour <= sqlc.arg(au) ORDER BY jour, moment;

-- name: RepasDuCreneau :one
SELECT * FROM repas WHERE famille_id = ? AND jour = ? AND moment = ?;

-- Un autre plat (nom et ingredients changes) : ce qui avait ete envoye aux
-- courses pour l'ancien ne compte plus (les tomates de la ratatouille sont
-- envoyees meme si celles des pates l'avaient ete).
-- name: EnregistrerRepas :one
INSERT INTO repas (famille_id, jour, moment, nom, ingredients, cree_par, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (famille_id, jour, moment) DO UPDATE SET
  nom = excluded.nom, ingredients = excluded.ingredients,
  personnes = CASE WHEN repas.nom = excluded.nom THEN repas.personnes ELSE 0 END,
  dans_courses = CASE WHEN repas.ingredients = excluded.ingredients THEN repas.dans_courses ELSE 0 END,
  envoyes = CASE WHEN repas.nom <> excluded.nom AND repas.ingredients <> excluded.ingredients THEN '' ELSE repas.envoyes END
RETURNING *;

-- Meme plat ecrit autrement (" crepes ", " Crepe ") : renomme d'abord, et
-- EnregistrerRepas garde ses personnes et ce qui est deja aux courses.
-- name: RenommerRepas :exec
UPDATE repas SET nom = ? WHERE id = ? AND famille_id = ?;

-- name: ViderRepas :exec
DELETE FROM repas WHERE famille_id = ? AND jour = ? AND moment = ?;

-- Une seule fois : 0 ligne si le repas est deja aux courses (double envoi).
-- envoyes : les ingredients au moment de l'envoi (un renvoi apres
-- modification n'ajoute que les lignes nouvelles).
-- name: MarquerDansCourses :execrows
UPDATE repas SET dans_courses = 1, envoyes = ? WHERE id = ? AND famille_id = ? AND dans_courses = 0;

-- name: RecetteParCle :one
SELECT * FROM recettes WHERE famille_id = ? AND cle = ?;

-- Recettes reprises d'un site dont la preparation porte cette note
-- (ingredients raccourcis ou pas repris) : pour les allergies.
-- name: RecettesAvecNote :many
SELECT cle, preparation FROM recettes WHERE famille_id = sqlc.arg(famille_id) AND instr(preparation, sqlc.arg(note)) > 0;

-- name: RetenirRecette :exec
INSERT INTO recettes (famille_id, cle, nom, ingredients, compte, vu_le) VALUES (?, ?, ?, ?, 1, ?)
ON CONFLICT (famille_id, cle) DO UPDATE SET
  nom = excluded.nom,
  ingredients = CASE WHEN excluded.ingredients <> '' THEN excluded.ingredients ELSE recettes.ingredients END,
  compte = recettes.compte + 1, vu_le = excluded.vu_le;

-- name: RecettesConnues :many
SELECT nom FROM recettes WHERE famille_id = ? ORDER BY compte DESC, vu_le DESC LIMIT 80;

-- name: CompterRecettes :one
SELECT count(*) FROM recettes WHERE famille_id = ?;

-- Page Recettes : toutes les recettes retenues.
-- name: ToutesRecettes :many
SELECT * FROM recettes WHERE famille_id = ? ORDER BY nom COLLATE NOCASE;

-- name: ModifierRecette :exec
UPDATE recettes SET nom = ?, ingredients = ? WHERE famille_id = ? AND cle = ?;

-- Renommee : la cle suit le nouveau nom (sinon le nouveau nom ne retrouve
-- pas ses ingredients).
-- name: RenommerRecette :exec
UPDATE recettes SET cle = sqlc.arg(nouvelle), nom = sqlc.arg(nom), ingredients = sqlc.arg(ingredients)
WHERE famille_id = sqlc.arg(famille_id) AND cle = sqlc.arg(cle);

-- name: OublierRecette :exec
DELETE FROM recettes WHERE famille_id = ? AND cle = ?;

-- Reprendre la semaine derniere : seulement les creneaux encore vides.
-- name: CopierRepas :execrows
INSERT INTO repas (famille_id, jour, moment, nom, ingredients, personnes, cree_par, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (famille_id, jour, moment) DO NOTHING;

-- Recette creee depuis la page Recettes, sans repas prevu (compte 0).
-- 0 ligne : une recette de ce nom existe deja.
-- name: CreerRecette :execrows
INSERT INTO recettes (famille_id, cle, nom, ingredients, preparation, personnes, minutes, source, compte, vu_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?)
ON CONFLICT (famille_id, cle) DO NOTHING;

-- name: CompleterRecette :exec
UPDATE recettes SET preparation = ?, personnes = ?, minutes = ? WHERE famille_id = ? AND cle = ?;

-- Photo d'une recette ('' : aucune).
-- name: PhotoRecette :execrows
UPDATE recettes SET photo = ? WHERE famille_id = ? AND cle = ?;

-- name: PrefererRecette :execrows
UPDATE recettes SET favori = ? WHERE famille_id = ? AND cle = ?;

-- Derniere fois ou chaque plat a ete prevu (a venir compris).
-- name: DerniersRepas :many
SELECT nom, CAST(max(jour) AS TEXT) AS jour FROM repas WHERE famille_id = ? GROUP BY nom;
