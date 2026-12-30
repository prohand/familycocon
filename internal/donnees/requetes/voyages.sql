-- Voyages.

-- name: VoyagesFamille :many
SELECT * FROM voyages WHERE famille_id = ? ORDER BY du, id;

-- name: VoyageParID :one
SELECT * FROM voyages WHERE id = ? AND famille_id = ?;

-- name: CompterVoyages :one
SELECT count(*) FROM voyages WHERE famille_id = ?;

-- name: CreerVoyage :one
INSERT INTO voyages (famille_id, nom, emoji, du, au, adresse, notes, budget, cree_par, cree_le) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id;

-- name: ModifierVoyage :exec
UPDATE voyages SET nom = ?, emoji = ?, du = ?, au = ?, adresse = ?, notes = ?, budget = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerVoyage :exec
DELETE FROM voyages WHERE id = ? AND famille_id = ?;

-- name: VoyageursFamille :many
SELECT x.* FROM voyages_membres x JOIN voyages v ON v.id = x.voyage_id WHERE v.famille_id = ? ORDER BY x.voyage_id, x.membre_id;

-- name: OublierVoyageurs :exec
DELETE FROM voyages_membres WHERE voyage_id = ?;

-- name: AjouterVoyageur :exec
INSERT INTO voyages_membres (voyage_id, membre_id) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: RetirerVoyageur :exec
DELETE FROM voyages_membres WHERE membre_id = ?;

-- name: ResasVoyage :many
SELECT * FROM voyages_resas WHERE voyage_id = ? ORDER BY jour = '', jour, heure = '', heure, id;

-- name: ResaParID :one
SELECT r.* FROM voyages_resas r JOIN voyages v ON v.id = r.voyage_id WHERE r.id = ? AND v.famille_id = ?;

-- name: CreerResa :one
INSERT INTO voyages_resas (voyage_id, genre, titre, jour, heure, reference, prix, operation_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id;

-- name: SupprimerResa :exec
DELETE FROM voyages_resas WHERE id = ?;

-- name: ResasPeriode :many
SELECT r.*, v.nom AS voyage FROM voyages_resas r JOIN voyages v ON v.id = r.voyage_id
WHERE v.famille_id = sqlc.arg(famille_id) AND r.jour >= sqlc.arg(du) AND r.jour < sqlc.arg(au) ORDER BY r.jour, r.heure, r.id;

-- name: DepartsPeriode :many
SELECT * FROM voyages WHERE famille_id = sqlc.arg(famille_id) AND du >= sqlc.arg(debut) AND du < sqlc.arg(fin) ORDER BY du, id;

-- name: ValiseVoyage :many
SELECT * FROM voyages_valise WHERE voyage_id = ? ORDER BY membre_id IS NOT NULL, membre_id, pret, id;

-- name: AffaireValise :one
SELECT x.* FROM voyages_valise x JOIN voyages v ON v.id = x.voyage_id WHERE x.id = ? AND v.famille_id = ?;

-- name: CreerAffaire :exec
INSERT INTO voyages_valise (voyage_id, membre_id, texte) VALUES (?, ?, ?);

-- Affaire retiree par erreur : remise comme avant, cochee ou non.
-- name: RemettreAffaire :exec
INSERT INTO voyages_valise (voyage_id, membre_id, texte, pret) VALUES (?, ?, ?, ?);

-- name: CocherAffaire :exec
UPDATE voyages_valise SET pret = ? WHERE id = ?;

-- name: SupprimerAffaire :exec
DELETE FROM voyages_valise WHERE id = ?;

-- name: SupprimerAffairesMembre :exec
DELETE FROM voyages_valise WHERE membre_id = ?;

-- name: ExportResas :many
SELECT r.* FROM voyages_resas r JOIN voyages v ON v.id = r.voyage_id WHERE v.famille_id = ? ORDER BY r.id;

-- name: ExportValises :many
SELECT x.* FROM voyages_valise x JOIN voyages v ON v.id = x.voyage_id WHERE v.famille_id = ? ORDER BY x.id;

-- name: ChercherVoyages :many
SELECT * FROM voyages WHERE famille_id = sqlc.arg(famille_id)
  AND (instr(plier(nom), plier(sqlc.arg(motif))) > 0 OR instr(plier(adresse), plier(sqlc.arg(motif))) > 0
    OR EXISTS (SELECT 1 FROM voyages_resas r WHERE r.voyage_id = voyages.id AND instr(plier(r.titre), plier(sqlc.arg(motif))) > 0))
ORDER BY du DESC LIMIT 9;

-- Valises d'autres voyages, a reprendre (les plus recents).
-- name: ValisesAReprendre :many
SELECT v.id, v.nom, v.emoji, v.du, count(*) AS affaires FROM voyages v JOIN voyages_valise x ON x.voyage_id = v.id
WHERE v.famille_id = sqlc.arg(famille_id) AND v.id <> sqlc.arg(sauf) GROUP BY v.id ORDER BY v.du DESC, v.id DESC LIMIT 6;
