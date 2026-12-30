-- Emploi du temps des enfants.

-- name: CoursFamille :many
SELECT * FROM ecole_cours WHERE famille_id = ? ORDER BY membre_id, jour, debut, fin, semaine, id;

-- name: CoursParID :one
SELECT * FROM ecole_cours WHERE id = ? AND famille_id = ?;

-- name: CompterCours :one
SELECT count(*) FROM ecole_cours WHERE famille_id = ? AND membre_id = ?;

-- name: CreerCours :exec
INSERT INTO ecole_cours (famille_id, membre_id, jour, debut, fin, nom, salle, semaine, affaires, cree_le) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ModifierCours :exec
UPDATE ecole_cours SET jour = ?, debut = ?, fin = ?, nom = ?, salle = ?, semaine = ?, affaires = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerCours :exec
DELETE FROM ecole_cours WHERE id = ? AND famille_id = ?;

-- name: SupprimerCoursMembre :exec
DELETE FROM ecole_cours WHERE famille_id = ? AND membre_id = ?;

-- name: SemainesEcole :many
SELECT * FROM ecole_semaines WHERE famille_id = ?;

-- name: ReglerSemaineEcole :exec
INSERT INTO ecole_semaines (membre_id, famille_id, lundi_a) VALUES (?, ?, ?)
ON CONFLICT (membre_id) DO UPDATE SET lundi_a = excluded.lundi_a;

-- name: RetirerSemaineEcole :exec
DELETE FROM ecole_semaines WHERE famille_id = ? AND membre_id = ?;

-- name: ChercherCours :many
SELECT c.id, c.nom, c.jour, c.debut, c.membre_id, m.nom AS prenom FROM ecole_cours c JOIN membres m ON m.id = c.membre_id
WHERE c.famille_id = sqlc.arg(famille_id) AND instr(plier(c.nom), plier(sqlc.arg(motif))) > 0
ORDER BY c.membre_id, c.jour, c.debut LIMIT 9;

-- Sac de demain.

-- name: SacsPrets :many
SELECT membre_id FROM ecole_sacs WHERE famille_id = ? AND jour = ?;

-- name: SacPret :exec
INSERT INTO ecole_sacs (membre_id, jour, famille_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING;

-- name: SacPasPret :exec
DELETE FROM ecole_sacs WHERE membre_id = ? AND jour = ? AND famille_id = ?;

-- name: OublierSacs :exec
DELETE FROM ecole_sacs WHERE jour < ?;

-- name: SupprimerSacsMembre :exec
DELETE FROM ecole_sacs WHERE famille_id = ? AND membre_id = ?;

-- Familles qui ont des affaires a prendre (rappel de la veille).
-- name: FamillesAffaires :many
SELECT DISTINCT famille_id FROM ecole_cours WHERE affaires <> '';

-- Devoirs.

-- A faire (meme en retard), et faits : pour un jour a partir de depuis, ou
-- coches depuis depuis_le (un vieux devoir coche reste montre un moment).
-- name: DevoirsFamille :many
SELECT * FROM ecole_devoirs WHERE famille_id = sqlc.arg(famille_id) AND (fait_le = 0 OR jour >= sqlc.arg(depuis) OR fait_le >= sqlc.arg(depuis_le))
ORDER BY jour, membre_id, id;

-- name: DevoirParID :one
SELECT * FROM ecole_devoirs WHERE id = ? AND famille_id = ?;

-- name: CompterDevoirs :one
SELECT count(*) FROM ecole_devoirs WHERE famille_id = ? AND membre_id = ?;

-- name: CreerDevoir :exec
INSERT INTO ecole_devoirs (famille_id, membre_id, matiere, texte, jour, cree_le) VALUES (?, ?, ?, ?, ?, ?);

-- name: ModifierDevoir :exec
UPDATE ecole_devoirs SET matiere = ?, texte = ?, jour = ? WHERE id = ? AND famille_id = ?;

-- name: CocherDevoir :exec
UPDATE ecole_devoirs SET fait_le = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerDevoir :exec
DELETE FROM ecole_devoirs WHERE id = ? AND famille_id = ?;

-- name: SupprimerDevoirsMembre :exec
DELETE FROM ecole_devoirs WHERE famille_id = ? AND membre_id = ?;

-- Menage : les devoirs d'il y a longtemps, faits ou non.
-- name: OublierDevoirs :exec
DELETE FROM ecole_devoirs WHERE jour < ?;

-- name: ExportDevoirs :many
SELECT * FROM ecole_devoirs WHERE famille_id = ? ORDER BY id;

-- eleve : 0, tous (parents) ; sinon celui-la.
-- name: ChercherDevoirs :many
SELECT d.id, d.matiere, d.texte, d.jour, d.membre_id, m.nom AS prenom FROM ecole_devoirs d JOIN membres m ON m.id = d.membre_id
WHERE d.famille_id = sqlc.arg(famille_id) AND (d.membre_id = sqlc.arg(eleve) OR sqlc.arg(eleve) = 0)
  AND (instr(plier(d.texte), plier(sqlc.arg(motif))) > 0 OR instr(plier(d.matiere), plier(sqlc.arg(motif))) > 0)
ORDER BY d.jour DESC LIMIT 9;

-- Papiers a rendre.

-- name: PapiersEcole :many
SELECT * FROM ecole_papiers WHERE famille_id = sqlc.arg(famille_id) AND (rendu_le = 0 OR jour >= sqlc.arg(depuis) OR rendu_le >= sqlc.arg(depuis_le))
ORDER BY rendu_le > 0, jour, id;

-- name: PapierEcoleParID :one
SELECT * FROM ecole_papiers WHERE id = ? AND famille_id = ?;

-- name: CompterPapiersEcole :one
SELECT count(*) FROM ecole_papiers WHERE famille_id = ? AND membre_id = ?;

-- name: CreerPapierEcole :exec
INSERT INTO ecole_papiers (famille_id, membre_id, quoi, jour, cree_le) VALUES (?, ?, ?, ?, ?);

-- name: RendrePapierEcole :exec
UPDATE ecole_papiers SET rendu_le = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerPapierEcole :exec
DELETE FROM ecole_papiers WHERE id = ? AND famille_id = ?;

-- name: SupprimerPapiersEcoleMembre :exec
DELETE FROM ecole_papiers WHERE famille_id = ? AND membre_id = ?;

-- name: OublierPapiersEcole :exec
DELETE FROM ecole_papiers WHERE jour < ?;

-- name: ExportPapiersEcole :many
SELECT * FROM ecole_papiers WHERE famille_id = ? ORDER BY id;

-- Familles qui ont un papier a rendre dans ces jours-la (rappel du soir).
-- name: FamillesPapiersEcole :many
SELECT DISTINCT famille_id FROM ecole_papiers WHERE rendu_le = 0 AND jour >= sqlc.arg(du) AND jour <= sqlc.arg(au);
