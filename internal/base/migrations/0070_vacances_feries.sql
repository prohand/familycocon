-- Vacances scolaires : l'agenda officiel (.ics) de la zone choisie. Genre
-- « vacances » : montre en etiquette du jour, pas comme un evenement.
ALTER TABLE agenda_abonnements ADD COLUMN genre TEXT NOT NULL DEFAULT '';
-- Jours feries calcules : 'france', 'alsace' (Alsace-Moselle) ou '' (aucun).
ALTER TABLE familles ADD COLUMN feries TEXT NOT NULL DEFAULT 'france';
