-- Le jour a partir duquel les prix d'une recurrence se comparent : il change
-- avec la frequence (un prix par mois ne se compare pas a un prix par an),
-- pas quand seule la date du prelevement bouge. Vide : depuis toujours.
ALTER TABLE recurrences ADD COLUMN prix_depuis TEXT NOT NULL DEFAULT '';
UPDATE recurrences SET prix_depuis = debut;
