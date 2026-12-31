-- Recherche globale (page Chercher) : quelques resultats par module, sans
-- majuscules ni accents (fonction plier, voir internal/base/fonctions.go).
-- sans_signes : pareil, sans les signes de l'editeur (gras, " \_ "...).

-- name: ChercherEvenements :many
SELECT id, titre, lieu, debut, fin, journee, repetition, repetition_fin FROM evenements
WHERE evenements.famille_id = sqlc.arg(famille_id)
  AND (instr(plier(titre), plier(sqlc.arg(motif))) > 0 OR instr(plier(lieu), plier(sqlc.arg(motif))) > 0
       OR instr(plier(note), plier(sqlc.arg(motif))) > 0 OR instr(sans_signes(note), plier(sqlc.arg(motif))) > 0)
  -- Vieilles vacances : gardees pour le tour des covoiturages, pas montrees.
  AND NOT (fin < sqlc.arg(vieux) AND EXISTS (SELECT 1 FROM agenda_abonnements a WHERE a.id = evenements.abonnement_id AND a.genre = 'vacances'))
ORDER BY debut DESC LIMIT 9;

-- Comme TachesActives : sans les taches " une fois " faites avant
-- aujourd'hui (depuis = minuit, heure de la famille).
-- name: ChercherTaches :many
SELECT id, titre, emoji,
  CAST(instr(plier(taches.titre), plier(sqlc.arg(motif))) > 0 OR instr(plier(taches.description), plier(sqlc.arg(motif))) > 0 OR instr(sans_signes(taches.description), plier(sqlc.arg(motif))) > 0 AS INTEGER) AS dans_tache,
  CAST(COALESCE((SELECT e.texte FROM taches_etapes e WHERE e.tache_id = taches.id AND instr(plier(e.texte), plier(sqlc.arg(motif))) > 0 ORDER BY e.id LIMIT 1), '') AS TEXT) AS etape,
  CAST(COALESCE((SELECT x.texte FROM taches_commentaires x WHERE x.tache_id = taches.id AND instr(plier(x.texte), plier(sqlc.arg(motif))) > 0 ORDER BY x.id DESC LIMIT 1), '') AS TEXT) AS commentaire
FROM taches
WHERE taches.famille_id = sqlc.arg(famille_id) AND taches.active = 1
  AND (instr(plier(taches.titre), plier(sqlc.arg(motif))) > 0 OR instr(plier(taches.description), plier(sqlc.arg(motif))) > 0 OR instr(sans_signes(taches.description), plier(sqlc.arg(motif))) > 0
    OR EXISTS (SELECT 1 FROM taches_etapes e WHERE e.tache_id = taches.id AND instr(plier(e.texte), plier(sqlc.arg(motif))) > 0)
    OR EXISTS (SELECT 1 FROM taches_commentaires x WHERE x.tache_id = taches.id AND instr(plier(x.texte), plier(sqlc.arg(motif))) > 0))
  AND (taches.cree_par = sqlc.arg(membre_id) OR (taches.privee = 0 AND (taches.assigne_a = sqlc.arg(membre_id) OR instr(',' || taches.tour || ',', ',' || sqlc.arg(membre_id) || ',') > 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (taches.parents = 1 OR EXISTS (SELECT 1 FROM categories_taches k WHERE k.id = taches.categorie_id AND k.parents = 1)))))
  AND NOT (taches.repetition = '' AND EXISTS (
    SELECT 1 FROM taches_faites f
    WHERE f.tache_id = taches.id AND f.occurrence = 'unique' AND f.fait_le < sqlc.arg(depuis)))
ORDER BY id DESC LIMIT 9;

-- Habitudes : les siennes, et celles des enfants pour un parent.
-- name: ChercherHabitudes :many
SELECT h.id, h.nom, h.emoji, h.membre_id, m.nom AS prenom FROM habitudes h JOIN membres m ON m.id = h.membre_id
WHERE h.famille_id = sqlc.arg(famille_id) AND instr(plier(h.nom), plier(sqlc.arg(motif))) > 0
  AND (h.membre_id = sqlc.arg(membre_id) OR (CAST(sqlc.arg(parent) AS INTEGER) = 1 AND m.role = 'enfant'))
ORDER BY m.role = 'enfant', h.id DESC LIMIT 9;

-- name: ChercherProjets :many
SELECT id, nom, emoji, termine_le FROM projets
WHERE famille_id = sqlc.arg(famille_id) AND perso_de IN (0, sqlc.arg(membre))
  AND (instr(plier(nom), plier(sqlc.arg(motif))) > 0 OR instr(plier(description), plier(sqlc.arg(motif))) > 0 OR instr(sans_signes(description), plier(sqlc.arg(motif))) > 0)
ORDER BY termine_le, id DESC LIMIT 9;

-- name: ChercherProduits :many
SELECT produits.id, produits.nom, produits.quantite, produits.emoji, produits.liste_id, listes.nom AS liste
FROM produits JOIN listes ON listes.id = produits.liste_id
WHERE listes.famille_id = sqlc.arg(famille_id) AND produits.pris = 0
  AND instr(plier(produits.nom), plier(sqlc.arg(motif))) > 0
ORDER BY produits.id DESC LIMIT 9;

-- name: ChercherRecettes :many
SELECT cle, nom FROM recettes
WHERE famille_id = sqlc.arg(famille_id)
  AND (instr(plier(nom), plier(sqlc.arg(motif))) > 0 OR instr(plier(ingredients), plier(sqlc.arg(motif))) > 0)
ORDER BY compte DESC, vu_le DESC LIMIT 9;

-- name: ChercherRepas :many
SELECT jour, moment, nom FROM repas
WHERE famille_id = sqlc.arg(famille_id)
  AND (instr(plier(nom), plier(sqlc.arg(motif))) > 0 OR instr(plier(ingredients), plier(sqlc.arg(motif))) > 0)
ORDER BY jour DESC LIMIT 9;
