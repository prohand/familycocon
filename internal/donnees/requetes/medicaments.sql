-- Medicaments (parents).

-- name: MedicamentsFamille :many
SELECT * FROM medicaments WHERE famille_id = ? ORDER BY membre_id, plier(nom), id;

-- name: MedicamentParID :one
SELECT * FROM medicaments WHERE id = ? AND famille_id = ?;

-- name: CompterMedicaments :one
SELECT count(*) FROM medicaments WHERE famille_id = ?;

-- name: CreerMedicament :exec
INSERT INTO medicaments (famille_id, membre_id, nom, dose, heures, tous_les, du, au, stock, stock_le, note, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- garder_stock = 1 : le stock n'a pas ete change dans le formulaire (il a pu
-- baisser depuis son ouverture). garder_date = 1 : ni recompte aujourd'hui.
-- name: ModifierMedicament :exec
UPDATE medicaments SET membre_id = sqlc.arg(membre_id), nom = sqlc.arg(nom), dose = sqlc.arg(dose), heures = sqlc.arg(heures),
  tous_les = sqlc.arg(tous_les), du = sqlc.arg(du), au = sqlc.arg(au), note = sqlc.arg(note),
  stock = CASE WHEN CAST(sqlc.arg(garder_stock) AS INTEGER) = 1 THEN stock ELSE sqlc.arg(stock) END,
  stock_le = CASE WHEN CAST(sqlc.arg(garder_date) AS INTEGER) = 1 THEN stock_le ELSE sqlc.arg(stock_le) END
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id);

-- name: SupprimerMedicament :exec
DELETE FROM medicaments WHERE id = ? AND famille_id = ?;

-- name: SupprimerMedicamentsMembre :exec
DELETE FROM medicaments WHERE famille_id = ? AND membre_id = ?;

-- name: PrisesDepuis :many
SELECT p.* FROM medicaments_prises p JOIN medicaments m ON m.id = p.medicament_id
WHERE m.famille_id = sqlc.arg(famille_id) AND p.jour >= sqlc.arg(depuis) ORDER BY p.jour DESC, p.heure DESC;

-- Les prises d'aujourd'hui, et celles du jour ou le stock a ete compte.
-- name: PrisesEtStock :many
SELECT p.* FROM medicaments_prises p JOIN medicaments m ON m.id = p.medicament_id
WHERE m.famille_id = sqlc.arg(famille_id) AND p.jour IN (m.stock_le, sqlc.arg(aujourdhui)) ORDER BY p.jour DESC, p.heure DESC;

-- La derniere prise des medicaments " si besoin " (seuls a la montrer).
-- name: DernieresPrises :many
SELECT p.medicament_id, CAST(max(p.pris_le) AS INTEGER) AS pris_le FROM medicaments_prises p JOIN medicaments m ON m.id = p.medicament_id
WHERE m.famille_id = ? AND m.heures = '' GROUP BY p.medicament_id;

-- name: NoterPrise :execrows
INSERT INTO medicaments_prises (medicament_id, jour, heure, pris_le, par, decompte) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING;

-- name: RetirerPrise :many
DELETE FROM medicaments_prises WHERE medicament_id = ? AND jour = ? AND heure = ? RETURNING decompte;

-- Stock suivi seulement, jamais sous 0.
-- name: BougerStock :exec
UPDATE medicaments SET stock = max(0, stock + sqlc.arg(delta)), stock_le = sqlc.arg(jour) WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND stock >= 0;

-- Rappels de la minute : tous ceux qui ont des heures.
-- name: MedicamentsARappeler :many
SELECT m.*, f.fuseau, mb.nom AS prenom FROM medicaments m
JOIN familles f ON f.id = m.famille_id JOIN membres mb ON mb.id = m.membre_id
WHERE m.heures <> '' AND mb.actif = 1 AND instr(',' || f.modules || ',', ',medicaments,') > 0
ORDER BY m.famille_id, m.membre_id, m.id LIMIT 5000;

-- 0 ligne : deja rappele.
-- name: MarquerRappelMedicament :execrows
UPDATE medicaments SET rappele = sqlc.arg(quand) WHERE id = sqlc.arg(id) AND rappele < sqlc.arg(quand);

-- name: PriseNotee :one
SELECT count(*) FROM medicaments_prises WHERE medicament_id = ? AND jour = ? AND heure = ?;

-- L'heure du traitement est corrigee : la prise deja donnee suit.
-- name: DeplacerPrise :exec
UPDATE OR IGNORE medicaments_prises SET heure = sqlc.arg(nouvelle)
WHERE medicament_id = sqlc.arg(medicament_id) AND jour = sqlc.arg(jour) AND heure = sqlc.arg(heure);

-- name: OublierPrises :exec
DELETE FROM medicaments_prises WHERE jour < ?;

-- name: ExportPrises :many
SELECT p.* FROM medicaments_prises p JOIN medicaments m ON m.id = p.medicament_id WHERE m.famille_id = ? ORDER BY p.medicament_id, p.jour, p.heure;

-- name: ChercherMedicaments :many
SELECT m.id, m.nom, m.dose, mb.nom AS prenom FROM medicaments m JOIN membres mb ON mb.id = m.membre_id
WHERE m.famille_id = sqlc.arg(famille_id) AND instr(plier(m.nom), plier(sqlc.arg(motif))) > 0 ORDER BY m.id LIMIT 9;
