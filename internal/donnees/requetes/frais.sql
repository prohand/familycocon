-- Frais de sante a rembourser et frais partages.

-- Avec ce qui est deja revenu, et de qui.
-- name: FraisFamille :many
SELECT f.*,
  CAST(coalesce((SELECT sum(r.montant) FROM frais_retours r WHERE r.frais_id = f.id), 0) AS INTEGER) AS recu,
  CAST((SELECT count(*) FROM frais_retours r WHERE r.frais_id = f.id AND r.source = 'secu') AS INTEGER) AS nb_secu,
  CAST((SELECT count(*) FROM frais_retours r WHERE r.frais_id = f.id AND r.source = 'mutuelle') AS INTEGER) AS nb_mutuelle
FROM frais f WHERE f.famille_id = ? ORDER BY f.jour DESC, f.id DESC LIMIT 1000;

-- name: FraisParID :one
SELECT * FROM frais WHERE id = ? AND famille_id = ?;

-- name: CompterFrais :one
SELECT count(*) FROM frais WHERE famille_id = ?;

-- name: CreerFrais :exec
INSERT INTO frais (famille_id, membre_id, titre, jour, montant, secu, mutuelle, rappel, operation_id, cree_par, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- Le meme frais, pour la meme personne, note a l'instant (double envoi).
-- name: FraisIdentiqueRecent :one
SELECT count(*) FROM frais
WHERE famille_id = sqlc.arg(famille_id) AND coalesce(membre_id, 0) = CAST(sqlc.arg(membre) AS INTEGER) AND titre = sqlc.arg(titre)
  AND jour = sqlc.arg(jour) AND montant = sqlc.arg(montant) AND cree_par = sqlc.arg(cree_par) AND cree_le >= sqlc.arg(depuis);

-- name: ModifierFrais :exec
UPDATE frais SET membre_id = ?, titre = ?, jour = ?, montant = ?, secu = ?, mutuelle = ?, rappel = ? WHERE id = ? AND famille_id = ?;

-- name: CloreFrais :exec
UPDATE frais SET clos = ? WHERE id = ? AND famille_id = ?;

-- name: RepousserFrais :exec
UPDATE frais SET rappel = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerFrais :exec
DELETE FROM frais WHERE id = ? AND famille_id = ?;

-- L'operation du budget suit le frais corrige.
-- name: SuivreOperation :exec
UPDATE operations SET montant = ?, libelle = ?, jour = ? WHERE id = ? AND famille_id = ?;

-- name: RetoursFrais :many
SELECT * FROM frais_retours WHERE frais_id = ? ORDER BY jour, id;

-- name: CreerRetourFrais :exec
INSERT INTO frais_retours (frais_id, source, jour, montant, operation_id) VALUES (?, ?, ?, ?, ?);

-- name: SupprimerRetourFrais :execrows
DELETE FROM frais_retours WHERE id = ? AND frais_id = ?;

-- name: ExportFrais :many
SELECT * FROM frais WHERE famille_id = ? ORDER BY id;

-- name: ExportFraisRetours :many
SELECT r.* FROM frais_retours r JOIN frais f ON f.id = r.frais_id WHERE f.famille_id = ? ORDER BY r.id;

-- name: ChercherFrais :many
SELECT * FROM frais WHERE famille_id = sqlc.arg(famille_id) AND instr(plier(titre), plier(sqlc.arg(motif))) > 0
ORDER BY jour DESC, id DESC LIMIT 8;

-- name: PartagesFamille :many
SELECT * FROM partages WHERE famille_id = ? ORDER BY id;

-- name: PartageParID :one
SELECT * FROM partages WHERE id = ? AND famille_id = ?;

-- name: CreerPartage :one
INSERT INTO partages (famille_id, nom, part, cree_le) VALUES (?, ?, ?, ?) RETURNING id;

-- name: ModifierPartage :exec
UPDATE partages SET nom = ?, part = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerPartage :exec
DELETE FROM partages WHERE id = ? AND famille_id = ?;

-- name: LignesPartage :many
SELECT * FROM partages_lignes WHERE partage_id = ? ORDER BY jour, id;

-- name: CreerLignePartage :exec
INSERT INTO partages_lignes (partage_id, membre_id, jour, libelle, montant, par_nous, reglement, part, cree_par, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: SupprimerLignePartage :execrows
DELETE FROM partages_lignes WHERE id = ? AND partage_id = ?;

-- name: ExportPartagesLignes :many
SELECT l.* FROM partages_lignes l JOIN partages p ON p.id = l.partage_id WHERE p.famille_id = ? ORDER BY l.id;

-- name: ChercherPartages :many
SELECT l.* FROM partages_lignes l JOIN partages p ON p.id = l.partage_id
WHERE p.famille_id = sqlc.arg(famille_id) AND instr(plier(l.libelle), plier(sqlc.arg(motif))) > 0
ORDER BY l.jour DESC, l.id DESC LIMIT 8;
