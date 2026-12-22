-- Absences : " Paul en deplacement du 12 au 15 ". Montrees dans l'agenda ;
-- pendant ce temps, ses taches a tour de role reviennent au suivant.
CREATE TABLE absences (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  membre_id  INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  du         TEXT    NOT NULL, -- premier jour (2026-12-12)
  au         TEXT    NOT NULL, -- dernier jour, compris
  motif      TEXT    NOT NULL DEFAULT '',
  cree_par   INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX absences_famille ON absences(famille_id, au);
CREATE INDEX absences_membre ON absences(membre_id);

-- Un tour passe peut sauter plusieurs membres (ceux qui sont absents).
ALTER TABLE taches_tours_passes ADD COLUMN crans INTEGER NOT NULL DEFAULT 1;

-- Qui emmene, pour une seule fois d'un evenement qui revient (jour : date
-- d'origine de la fois). conducteur_id NULL : personne cette fois-la.
CREATE TABLE evenements_conducteurs (
  evenement_id  INTEGER NOT NULL REFERENCES evenements(id) ON DELETE CASCADE,
  jour          TEXT    NOT NULL,
  conducteur_id INTEGER REFERENCES membres(id) ON DELETE CASCADE,
  PRIMARY KEY (evenement_id, jour)
) WITHOUT ROWID;
CREATE INDEX evenements_conducteurs_membre ON evenements_conducteurs(conducteur_id);

-- Corbeille : une tache supprimee reste dans sa table (active = 0, pour
-- l'historique " Qui a fait quoi ") ; objet_id dit laquelle remettre.
ALTER TABLE corbeille ADD COLUMN objet_id INTEGER NOT NULL DEFAULT 0;
CREATE INDEX corbeille_objet ON corbeille(genre, objet_id) WHERE objet_id <> 0;

-- Emploi du temps des enfants : un cours, un jour de la semaine (1 lundi a
-- 7 dimanche), toutes les semaines ('') ou une sur deux ('A', 'B').
CREATE TABLE ecole_cours (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  membre_id  INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  jour       INTEGER NOT NULL,
  debut      TEXT    NOT NULL, -- 08:30
  fin        TEXT    NOT NULL,
  nom        TEXT    NOT NULL,
  salle      TEXT    NOT NULL DEFAULT '',
  semaine    TEXT    NOT NULL DEFAULT '',
  cree_le    INTEGER NOT NULL
);
CREATE INDEX ecole_cours_membre ON ecole_cours(membre_id, jour, debut);
CREATE INDEX ecole_cours_famille ON ecole_cours(famille_id);

-- Semaines A et B : le lundi d'une semaine A connue, pour chaque enfant.
CREATE TABLE ecole_semaines (
  membre_id  INTEGER PRIMARY KEY REFERENCES membres(id) ON DELETE CASCADE,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  lundi_a    TEXT    NOT NULL
);
CREATE INDEX ecole_semaines_famille ON ecole_semaines(famille_id);

-- Sondages en famille.
CREATE TABLE sondages (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  question   TEXT    NOT NULL,
  plusieurs  INTEGER NOT NULL DEFAULT 0, -- 1 : plusieurs reponses par membre
  clos_le    INTEGER NOT NULL DEFAULT 0, -- 0 : ouvert
  cree_par   INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX sondages_famille ON sondages(famille_id);
CREATE INDEX sondages_cree_par ON sondages(cree_par);

CREATE TABLE sondages_choix (
  id         INTEGER PRIMARY KEY,
  sondage_id INTEGER NOT NULL REFERENCES sondages(id) ON DELETE CASCADE,
  texte      TEXT    NOT NULL
);
CREATE INDEX sondages_choix_sondage ON sondages_choix(sondage_id);

CREATE TABLE sondages_votes (
  choix_id  INTEGER NOT NULL REFERENCES sondages_choix(id) ON DELETE CASCADE,
  membre_id INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  PRIMARY KEY (choix_id, membre_id)
) WITHOUT ROWID;
CREATE INDEX sondages_votes_membre ON sondages_votes(membre_id);

-- Les familles existantes ont les nouveaux modules (un parent peut les enlever).
UPDATE familles SET modules = modules || ',ecole' WHERE modules <> '' AND instr(',' || modules || ',', ',ecole,') = 0;
UPDATE familles SET modules = modules || ',sondages' WHERE modules <> '' AND instr(',' || modules || ',', ',sondages,') = 0;
-- Un sondage previent ceux qui recoivent deja les nouvelles de l'agenda.
UPDATE membres SET push_modules = push_modules || ',sondages'
WHERE instr(',' || push_modules || ',', ',agenda,') > 0 AND instr(',' || push_modules || ',', ',sondages,') = 0;
