-- Notes : une note privee n'est visible que par son auteur ; une note
-- reservee aux parents (elle-meme ou sa categorie) est cachee aux enfants,
-- sauf a son auteur. parent : 1 pour un parent.

-- Liste : debut du texte seulement, nombre borne. motif '' : pas de
-- recherche ; sinon le texte cherche, tel quel (% et _ compris), sans les " \ " que
-- l'editeur met devant un signe (jean\_dupont) ; filtre : '', 'partagees' ou 'privees'.
-- Filtre : '' toutes, 'privees', 'partagees' ou 'enfants' (celles que les enfants voient) ; categorie : 0 toutes, -1 sans categorie, sinon son numero.
-- name: NotesVisibles :many
SELECT n.id, n.auteur_id, n.titre, CAST(substr(n.texte, 1, 300) AS TEXT) AS debut, n.couleur, n.epinglee, n.privee, n.modifie_le, n.modele,
  n.rappel_le, n.rappel_envoye, n.categorie_id, (SELECT count(*) FROM photos_notes p WHERE p.note_id = n.id) AS photos,
  CAST((n.parents = 1 OR EXISTS (SELECT 1 FROM categories_notes k WHERE k.id = n.categorie_id AND k.parents = 1)) AS INTEGER) AS cachee
FROM notes n
WHERE n.famille_id = sqlc.arg(famille_id) AND (n.auteur_id = sqlc.arg(membre_id) OR (n.privee = 0 AND (CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (n.parents = 1 OR EXISTS (SELECT 1 FROM categories_notes k WHERE k.id = n.categorie_id AND k.parents = 1)))))
  AND (sqlc.arg(filtre) = '' OR (sqlc.arg(filtre) = 'privees' AND n.privee = 1) OR (sqlc.arg(filtre) = 'partagees' AND n.privee = 0)
    OR (sqlc.arg(filtre) = 'enfants' AND n.privee = 0 AND (NOT (n.parents = 1 OR EXISTS (SELECT 1 FROM categories_notes k WHERE k.id = n.categorie_id AND k.parents = 1))
      OR EXISTS (SELECT 1 FROM membres e WHERE e.id = n.auteur_id AND e.role = 'enfant'))))
  AND (sqlc.arg(categorie) = 0 OR (sqlc.arg(categorie) = -1 AND n.categorie_id IS NULL) OR n.categorie_id = sqlc.arg(categorie))
  AND (sqlc.arg(motif) = '' OR instr(plier(n.titre), plier(sqlc.arg(motif))) > 0 OR instr(replace(replace(plier(n.texte), char(92), ''), '[photo ', ''), replace(plier(sqlc.arg(motif)), char(92), '')) > 0
    OR instr(replace(replace(replace(replace(replace(replace(plier(n.texte), '[photo ', ''), '**', ''), '++', ''), '~~', ''), '_', ''), char(92), ''), plier(sqlc.arg(motif))) > 0)
ORDER BY n.epinglee DESC, n.modifie_le DESC LIMIT sqlc.arg(nombre);

-- name: NoteParID :one
SELECT * FROM notes WHERE id = ? AND famille_id = ?;

-- name: CreerNote :one
INSERT INTO notes (famille_id, auteur_id, titre, texte, couleur, epinglee, privee, parents, cree_le, modifie_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- Rien n'est ecrit si la note a change depuis son ouverture (avant : 0 =
-- pas de controle) : deux membres ne s'effacent pas l'un l'autre.
-- name: ModifierNote :execrows
UPDATE notes SET titre = sqlc.arg(titre), texte = sqlc.arg(texte), couleur = sqlc.arg(couleur), epinglee = sqlc.arg(epinglee),
  privee = sqlc.arg(privee), parents = sqlc.arg(parents), modifie_le = sqlc.arg(modifie_le)
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND (sqlc.arg(avant) = 0 OR modifie_le = sqlc.arg(avant));

-- Case d'une liste cochee : seulement le texte change.
-- name: CocherNote :execrows
UPDATE notes SET texte = sqlc.arg(texte), modifie_le = sqlc.arg(modifie_le)
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND texte = sqlc.arg(ancien);

-- name: EpinglerNote :exec
UPDATE notes SET epinglee = ? WHERE id = ? AND famille_id = ?;

-- name: CompterNotes :one
SELECT count(*) FROM notes n WHERE n.famille_id = sqlc.arg(famille_id) AND (n.auteur_id = sqlc.arg(membre_id) OR (n.privee = 0 AND (CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (n.parents = 1 OR EXISTS (SELECT 1 FROM categories_notes k WHERE k.id = n.categorie_id AND k.parents = 1)))));

-- name: CompterNotesFamille :one
SELECT count(*) FROM notes WHERE famille_id = ?;

-- Membre retire : ses notes privees, que personne d'autre ne peut voir ni supprimer.
-- name: SupprimerNotesPriveesMembre :exec
DELETE FROM notes WHERE famille_id = ? AND auteur_id = ? AND privee = 1;

-- Photos des notes.

-- name: AjouterPhotoNote :one
INSERT INTO photos_notes (famille_id, note_id, fichier, taille, cree_par, cree_le) VALUES (?, ?, ?, ?, ?, ?) RETURNING *;

-- name: PhotoNoteParID :one
SELECT * FROM photos_notes WHERE id = ? AND famille_id = ?;

-- name: PhotosNote :many
SELECT * FROM photos_notes WHERE note_id = ? AND famille_id = ? ORDER BY id;

-- name: CompterPhotosNote :one
SELECT count(*) FROM photos_notes WHERE note_id = ?;

-- name: CompterPhotosNotesFamille :one
SELECT count(*) FROM photos_notes WHERE famille_id = ?;

-- name: SupprimerPhotoNote :exec
DELETE FROM photos_notes WHERE id = ? AND famille_id = ?;

-- Photos des notes privees d'un membre retire (effacees avec elles).
-- name: PhotosNotesPriveesMembre :many
SELECT p.* FROM photos_notes p JOIN notes n ON n.id = p.note_id
WHERE n.famille_id = ? AND n.auteur_id = ? AND n.privee = 1;

-- Listes : cases cochees en bas (affichage) ou a leur place.
-- name: ChangerCocheesEnBas :exec
UPDATE notes SET cochees_en_bas = sqlc.arg(en_bas) WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id);

-- Rappel d'une note (0 : aucun) ; un nouveau rappel repart a zero.
-- name: ChangerRappelNote :exec
UPDATE notes SET rappel_le = sqlc.arg(rappel_le), rappel_envoye = 0 WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id);

-- Rappels arrives a echeance (toutes les familles).
-- module_actif = 0 : le module Notes est retire de la famille (rappel marque
-- envoye sans partir, comme pour les taches).
-- name: NotesARappeler :many
SELECT n.id, n.famille_id, n.auteur_id, n.titre, n.texte, n.privee, n.rappel_le, CAST((n.parents = 1 OR EXISTS (SELECT 1 FROM categories_notes k WHERE k.id = n.categorie_id AND k.parents = 1)) AS INTEGER) AS cachee,
  CAST(instr(',' || f.modules || ',', ',notes,') > 0 AS INTEGER) AS module_actif
FROM notes n JOIN familles f ON f.id = n.famille_id
WHERE n.rappel_le > 0 AND n.rappel_envoye = 0 AND n.rappel_le <= sqlc.arg(maintenant) ORDER BY n.rappel_le LIMIT 200;

-- name: RappelNoteEnvoye :exec
UPDATE notes SET rappel_envoye = 1 WHERE id = ?;

-- Categories des notes que ce membre voit (celles des parents : parents seulement),
-- avec le nombre de notes qu'il y voit.
-- name: CategoriesNotes :many
SELECT c.id, c.nom, c.emoji, c.parents,
  (SELECT count(*) FROM notes n WHERE n.categorie_id = c.id AND (n.auteur_id = sqlc.arg(membre_id) OR (n.privee = 0 AND (CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (n.parents = 1 OR EXISTS (SELECT 1 FROM categories_notes k WHERE k.id = n.categorie_id AND k.parents = 1)))))) AS nombre
FROM categories_notes c WHERE c.famille_id = sqlc.arg(famille_id) AND (CAST(sqlc.arg(parent) AS INTEGER) = 1 OR c.parents = 0)
ORDER BY plier(c.nom);

-- name: CompterCategoriesNotes :one
SELECT count(*) FROM categories_notes WHERE famille_id = ?;

-- Categorie utilisable par ce membre (parent : 1 pour un parent).
-- name: CategorieNoteExiste :one
SELECT count(*) FROM categories_notes
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND (parents = 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1);

-- name: CategorieNoteParents :one
SELECT parents FROM categories_notes WHERE id = ?;

-- name: CreerCategorieNote :one
INSERT INTO categories_notes (famille_id, nom, emoji, parents, cree_le) VALUES (?, ?, ?, ?, ?) RETURNING *;

-- name: ModifierCategorieNote :exec
UPDATE categories_notes SET nom = sqlc.arg(nom), emoji = sqlc.arg(emoji)
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND (parents = 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1);

-- Reserver une categorie aux parents (ou la rendre a tous) : un parent seulement.
-- name: ChangerParentsCategorie :exec
UPDATE categories_notes SET parents = ? WHERE id = ? AND famille_id = ?;

-- Les notes de la categorie restent, sans categorie (ON DELETE SET NULL).
-- name: SupprimerCategorieNote :exec
DELETE FROM categories_notes
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND (parents = 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1);

-- name: ChangerCategorieNote :exec
UPDATE notes SET categorie_id = sqlc.arg(categorie_id) WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id);

-- Rappels des notes que ce membre voit, entre deux instants (agenda).
-- name: NotesRappelsEntre :many
SELECT n.id, n.auteur_id, n.titre, CAST(substr(n.texte, 1, 200) AS TEXT) AS debut, n.privee, n.rappel_le,
  CAST((n.parents = 1 OR EXISTS (SELECT 1 FROM categories_notes k WHERE k.id = n.categorie_id AND k.parents = 1)) AS INTEGER) AS cachee
FROM notes n
WHERE n.famille_id = sqlc.arg(famille_id) AND n.rappel_le >= sqlc.arg(depuis) AND n.rappel_le < sqlc.arg(jusqua)
  AND (n.auteur_id = sqlc.arg(membre_id) OR (n.privee = 0 AND (CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (n.parents = 1 OR EXISTS (SELECT 1 FROM categories_notes k WHERE k.id = n.categorie_id AND k.parents = 1)))))
ORDER BY n.rappel_le LIMIT 300;

-- Nombres du filtre " Voir " (avec la categorie et la recherche choisies).
-- name: CompterNotesVoir :one
SELECT CAST(count(*) AS INTEGER) AS toutes,
  CAST(coalesce(sum(n.privee = 0), 0) AS INTEGER) AS partagees,
  CAST(coalesce(sum(n.privee = 1), 0) AS INTEGER) AS privees,
  CAST(coalesce(sum(n.privee = 0 AND (NOT (n.parents = 1 OR EXISTS (SELECT 1 FROM categories_notes k WHERE k.id = n.categorie_id AND k.parents = 1)) OR EXISTS (SELECT 1 FROM membres e WHERE e.id = n.auteur_id AND e.role = 'enfant'))), 0) AS INTEGER) AS enfants
FROM notes n
WHERE n.famille_id = sqlc.arg(famille_id) AND (n.auteur_id = sqlc.arg(membre_id) OR (n.privee = 0 AND (CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (n.parents = 1 OR EXISTS (SELECT 1 FROM categories_notes k WHERE k.id = n.categorie_id AND k.parents = 1)))))
  AND (sqlc.arg(categorie) = 0 OR (sqlc.arg(categorie) = -1 AND n.categorie_id IS NULL) OR n.categorie_id = sqlc.arg(categorie))
  AND (sqlc.arg(motif) = '' OR instr(plier(n.titre), plier(sqlc.arg(motif))) > 0 OR instr(replace(replace(plier(n.texte), char(92), ''), '[photo ', ''), replace(plier(sqlc.arg(motif)), char(92), '')) > 0
    OR instr(replace(replace(replace(replace(replace(replace(plier(n.texte), '[photo ', ''), '**', ''), '++', ''), '~~', ''), '_', ''), char(92), ''), plier(sqlc.arg(motif))) > 0);


-- Modeles : notes a reutiliser (modele = 1), avec les memes regles de
-- visibilite que NotesVisibles.
-- name: NotesModeles :many
SELECT n.id, n.titre FROM notes n
WHERE n.famille_id = sqlc.arg(famille_id) AND n.modele = 1
  AND (n.auteur_id = sqlc.arg(membre_id) OR (n.privee = 0 AND (CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (n.parents = 1 OR EXISTS (SELECT 1 FROM categories_notes k WHERE k.id = n.categorie_id AND k.parents = 1)))))
ORDER BY plier(n.titre) LIMIT 30;

-- name: ChangerModeleNote :exec
UPDATE notes SET modele = sqlc.arg(modele) WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id);

-- Avant de supprimer une categorie " Parents seulement " : ses notes restent
-- cachees aux enfants (sans elle, ils les verraient d'un coup).
-- name: CacherNotesCategorie :exec
UPDATE notes SET parents = 1
WHERE notes.categorie_id = sqlc.arg(id) AND notes.famille_id = sqlc.arg(famille_id) AND notes.privee = 0
  AND EXISTS (SELECT 1 FROM categories_notes k WHERE k.id = sqlc.arg(id) AND k.famille_id = sqlc.arg(famille_id) AND k.parents = 1);

-- Meme chose pour une seule note, avant de la mettre a la corbeille : sa
-- categorie peut disparaitre d'ici la.
-- name: CacherNoteCategorie :exec
UPDATE notes SET parents = 1
WHERE notes.id = sqlc.arg(id) AND notes.famille_id = sqlc.arg(famille_id) AND notes.privee = 0
  AND EXISTS (SELECT 1 FROM categories_notes k WHERE k.id = notes.categorie_id AND k.parents = 1);

-- Remise de la corbeille : un rappel deja passe n'est pas envoye.
-- name: PasserRappelNote :exec
UPDATE notes SET rappel_envoye = 1 WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND rappel_le > 0 AND rappel_le <= sqlc.arg(maintenant);

-- Note remise de la corbeille : ses photos ont pu changer de numero.
-- name: RenumeroterNote :exec
UPDATE notes SET texte = sqlc.arg(texte) WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id);

-- Categorie devenue " Parents seulement " : ses notes pas privees.
-- name: NotesDeCategorie :many
SELECT * FROM notes WHERE categorie_id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND privee = 0;
