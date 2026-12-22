-- Garde alternee (agenda) : lue avec les absences.

-- name: GardesFamille :many
SELECT g.* FROM gardes g JOIN membres m ON m.id = g.membre_id WHERE g.famille_id = ? AND m.actif = 1 ORDER BY g.membre_id;

-- name: EchangesFamille :many
SELECT e.* FROM gardes_echanges e JOIN gardes g ON g.membre_id = e.membre_id WHERE g.famille_id = ? ORDER BY e.membre_id, e.semaine;

-- name: NoterGarde :exec
INSERT INTO gardes (membre_id, famille_id, debut, depuis, chez) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (membre_id) DO UPDATE SET debut = excluded.debut, depuis = excluded.depuis, chez = excluded.chez;

-- name: SupprimerGarde :execrows
DELETE FROM gardes WHERE membre_id = ? AND famille_id = ?;

-- name: EchangerSemaine :exec
INSERT INTO gardes_echanges (membre_id, semaine) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: PasEchangerSemaine :execrows
DELETE FROM gardes_echanges WHERE membre_id = ? AND semaine = ?;

-- name: OublierEchanges :exec
DELETE FROM gardes_echanges WHERE membre_id = ?;
