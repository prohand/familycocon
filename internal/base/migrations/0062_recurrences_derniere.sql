-- Budget : date prevue de la derniere fois deja ecrite (ou passee avec
-- " Pas cette fois ") d'une operation qui revient. Elle reste quand
-- " faites " repart de zero (nouvelle date ou nouvelle frequence) : la
-- prochaine date doit toujours la suivre, sinon une fois serait ecrite deux fois.
ALTER TABLE recurrences ADD COLUMN derniere TEXT NOT NULL DEFAULT '';
-- Celles d'avant : la date de leur derniere operation deja ecrite.
UPDATE recurrences SET derniere = coalesce(
  (SELECT max(o.jour) FROM operations o WHERE o.recurrence_id = recurrences.id), '');
