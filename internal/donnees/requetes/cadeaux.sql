-- Listes de cadeaux. Regle a garder partout : la personne concernee
-- (pour_id) ne voit ni les idees secretes, ni qui a reserve.

-- Ce que ce membre peut voir ; pour ses propres cadeaux, la reservation est
-- effacee des la lecture.
-- name: CadeauxVisibles :many
SELECT k.id, k.pour_id, k.propose_par, k.titre, k.lien, k.detail, k.prix, k.secret, k.offert_le, k.cree_le,
  CAST(CASE WHEN k.pour_id = sqlc.arg(membre) THEN 0 ELSE coalesce(k.reserve_par, 0) END AS INTEGER) AS reserve_par
FROM cadeaux k JOIN membres m ON m.id = k.pour_id
WHERE k.famille_id = sqlc.arg(famille_id) AND m.actif = 1
  AND NOT (k.pour_id = sqlc.arg(membre) AND k.secret = 1 AND k.offert_le = '')
ORDER BY k.pour_id, k.offert_le <> '', k.offert_le DESC, k.id DESC;

-- Meme regle : une idee secrete est introuvable pour la personne concernee.
-- name: CadeauVisible :one
SELECT * FROM cadeaux WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id)
  AND NOT (pour_id = sqlc.arg(membre) AND secret = 1 AND offert_le = '');

-- name: CompterCadeaux :one
SELECT count(*) FROM cadeaux WHERE famille_id = ? AND pour_id = ?;

-- name: CreerCadeau :exec
INSERT INTO cadeaux (famille_id, pour_id, propose_par, titre, lien, detail, prix, secret, cree_le) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ModifierCadeau :exec
UPDATE cadeaux SET titre = ?, lien = ?, detail = ?, prix = ? WHERE id = ? AND famille_id = ?;

-- Reserver : le premier l'emporte (0 ligne : deja pris).
-- name: ReserverCadeau :execrows
UPDATE cadeaux SET reserve_par = ? WHERE id = ? AND famille_id = ? AND reserve_par IS NULL AND offert_le = '';

-- name: LibererCadeau :execrows
UPDATE cadeaux SET reserve_par = NULL WHERE id = ? AND famille_id = ? AND reserve_par = ? AND offert_le = '';

-- name: OffrirCadeau :execrows
UPDATE cadeaux SET offert_le = ? WHERE id = ? AND famille_id = ? AND reserve_par = ? AND offert_le = '';

-- name: SupprimerCadeau :exec
DELETE FROM cadeaux WHERE id = ? AND famille_id = ?;

-- name: SupprimerCadeauxMembre :exec
DELETE FROM cadeaux WHERE famille_id = ? AND pour_id = ?;

-- name: LibererCadeauxMembre :exec
UPDATE cadeaux SET reserve_par = NULL WHERE famille_id = ? AND reserve_par = ? AND offert_le = '';

-- Rappel avant l'anniversaire d'un membre (familles qui ont les cadeaux).
-- name: AnniversairesCadeaux :many
SELECT m.id, m.famille_id, m.nom, m.naissance, f.fuseau,
  (SELECT count(*) FROM cadeaux k WHERE k.pour_id = m.id AND k.offert_le = '') AS idees,
  (SELECT count(*) FROM cadeaux k WHERE k.pour_id = m.id AND k.offert_le = '' AND k.reserve_par IS NOT NULL) AS reserves
FROM membres m JOIN familles f ON f.id = m.famille_id
WHERE m.actif = 1 AND m.naissance <> '' AND instr(',' || f.modules || ',', ',cadeaux,') > 0 ORDER BY m.id;
