-- Inventaire pour l'assurance.

-- name: InventaireFamille :many
SELECT * FROM inventaire WHERE famille_id = ? ORDER BY plier(piece), piece, plier(nom), id LIMIT 2000;

-- name: InventaireParID :one
SELECT * FROM inventaire WHERE id = ? AND famille_id = ?;

-- name: TotalInventaire :one
SELECT count(*) AS nombre, CAST(coalesce(sum(valeur), 0) AS INTEGER) AS valeur FROM inventaire WHERE famille_id = ?;

-- name: CreerInventaire :one
INSERT INTO inventaire (famille_id, nom, piece, marque, serie, valeur, achat, note, garantie_id, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id;

-- name: ModifierInventaire :exec
UPDATE inventaire SET nom = ?, piece = ?, marque = ?, serie = ?, valeur = ?, achat = ?, note = ? WHERE id = ? AND famille_id = ?;

-- name: PhotoInventaire :exec
UPDATE inventaire SET photo = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerInventaire :exec
DELETE FROM inventaire WHERE id = ? AND famille_id = ?;

-- Achats sous garantie pas encore dans l'inventaire.
-- name: GarantiesSansInventaire :many
SELECT g.* FROM garanties g WHERE g.famille_id = ?
  AND NOT EXISTS (SELECT 1 FROM inventaire i WHERE i.garantie_id = g.id) ORDER BY plier(g.nom), g.id;
