-- Covoiturage avec d'autres familles.

-- name: CovoituragesFamille :many
SELECT * FROM covoiturages WHERE famille_id = ? ORDER BY plier(nom), id;

-- name: CovoiturageParID :one
SELECT * FROM covoiturages WHERE id = ? AND famille_id = ?;

-- name: CovoiturageParJeton :one
SELECT * FROM covoiturages WHERE jeton = ? AND jeton <> '';

-- name: CompterCovoiturages :one
SELECT count(*) FROM covoiturages WHERE famille_id = ?;

-- name: CreerCovoiturage :one
INSERT INTO covoiturages (famille_id, nom, jours, aller, retour, rotation, alterne, vacances, depuis, rappel, note, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id;

-- name: ModifierCovoiturage :exec
UPDATE covoiturages SET nom = ?, jours = ?, aller = ?, retour = ?, rotation = ?, alterne = ?, vacances = ?, depuis = ?, rappel = ?, note = ?
WHERE id = ? AND famille_id = ?;

-- name: LienCovoiturage :exec
UPDATE covoiturages SET jeton = ?, jeton_fin = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerCovoiturage :exec
DELETE FROM covoiturages WHERE id = ? AND famille_id = ?;

-- name: CovoituragesARappeler :many
SELECT * FROM covoiturages WHERE rappel = 1 ORDER BY famille_id, id;

-- name: CovoiturageRappele :exec
UPDATE covoiturages SET rappele = ? WHERE id = ?;

-- name: FamillesCovoiturages :many
SELECT f.* FROM covoiturages_familles f JOIN covoiturages c ON c.id = f.covoiturage_id
WHERE c.famille_id = ? ORDER BY f.covoiturage_id, f.rang, f.id;

-- name: CreerFamilleCovoiturage :exec
INSERT INTO covoiturages_familles (covoiturage_id, nom, tel, nous, rang) VALUES (?, ?, ?, ?, ?);

-- name: ModifierFamilleCovoiturage :exec
UPDATE covoiturages_familles SET nom = ?, tel = ?, rang = ? WHERE id = ? AND covoiturage_id = ?;

-- name: SupprimerFamilleCovoiturage :exec
DELETE FROM covoiturages_familles WHERE id = ? AND covoiturage_id = ? AND nous = 0;

-- name: FoisCovoiturages :many
SELECT x.* FROM covoiturages_fois x JOIN covoiturages c ON c.id = x.covoiturage_id WHERE c.famille_id = ?;

-- name: ChangerFoisCovoiturage :exec
INSERT INTO covoiturages_fois (covoiturage_id, jour, sens, qui) VALUES (?, ?, ?, ?)
ON CONFLICT (covoiturage_id, jour, sens) DO UPDATE SET qui = excluded.qui;

-- name: OublierFoisCovoiturage :exec
DELETE FROM covoiturages_fois WHERE covoiturage_id = ? AND jour = ? AND sens = ?;

-- name: ExportCovoiturages :many
SELECT id, nom, jours, aller, retour, rotation, alterne, vacances, depuis, rappel, note, cree_le FROM covoiturages WHERE famille_id = ? ORDER BY id;
