-- Le kilometrage ecrit a la main sur la fiche (creation, " Modifier ",
-- " Noter "), et quand. Supprimer une ligne fausse du carnet y revient, au lieu
-- de garder la faute. km_saisi_le = 0 : jamais note (fiches d'avant).
ALTER TABLE vehicules ADD COLUMN km_saisi INTEGER NOT NULL DEFAULT 0;
ALTER TABLE vehicules ADD COLUMN km_saisi_le INTEGER NOT NULL DEFAULT 0;
