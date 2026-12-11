-- Agenda : " Qui emmene ? ". Un membre (adulte) choisi par evenement,
-- facultatif. NULL : personne. Vide quand ce membre quitte la famille
-- (voir agenda.Brancher, AjouterDepart).
ALTER TABLE evenements ADD COLUMN conducteur_id INTEGER REFERENCES membres(id) ON DELETE SET NULL;

-- Resume de la semaine (notification du dimanche a 18 h) : nouvelle cle
-- " semaine " des notifications, activee pour les parents qui ont garde
-- les rappels (les autres peuvent l'activer dans Moi, Notifications).
UPDATE membres SET push_modules = push_modules || ',semaine'
WHERE role = 'parent' AND (',' || push_modules || ',') LIKE '%,rappels,%';
