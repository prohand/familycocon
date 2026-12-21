-- Prix aux courses (facultatif), en centimes ; 0 : pas de prix.
-- Prix d'un seul (« 3 » yaourts : x 3) ; avec une unite (« 500 g »), prix
-- de la ligne entiere. Le dernier prix est retenu avec le produit connu.
ALTER TABLE produits ADD COLUMN prix INTEGER NOT NULL DEFAULT 0;
ALTER TABLE produits_connus ADD COLUMN prix INTEGER NOT NULL DEFAULT 0;
