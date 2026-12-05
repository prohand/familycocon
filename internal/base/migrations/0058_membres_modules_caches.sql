-- Modules caches a un enfant (choisis par un parent, page Famille) : cles
-- separees par des virgules. Vide : l'enfant voit tous les modules de la
-- famille (sauf ceux reserves aux parents). Un parent voit toujours tout.
ALTER TABLE membres ADD COLUMN modules_caches TEXT NOT NULL DEFAULT '';
