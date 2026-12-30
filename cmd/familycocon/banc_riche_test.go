// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"familycocon/internal/appli"
	"familycocon/internal/essai"
	"fmt"
	"strings"
	"testing"
)

// Banc riche : une famille qui se sert de tout (Marie, Paul parents ; Léa, Tom enfants).
func bancRiche(t *testing.T) (*banc, *essai.Navigateur) {
	t.Helper()
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { _ = brancherModules(a) })
	b := &banc{t: t, a: a, marie: essai.Famille(t, srv), parID: map[string]int64{}}
	b.lea = essai.Enfant(t, srv, b.marie, "Léa")
	paul := essai.Parent(t, srv, b.marie, "Paul")
	essai.Enfant(t, srv, b.marie, "Tom")
	b.sql(`UPDATE familles SET modules = ?`, tousLesModules())
	rows, _ := b.a.DB.Query(`SELECT nom, id FROM membres`)
	for rows.Next() {
		var n string
		var id int64
		_ = rows.Scan(&n, &id)
		b.parID[n] = id
	}
	rows.Close()
	M, P, L, T := b.parID["Marie"], b.parID["Paul"], b.parID["Léa"], b.parID["Tom"]
	auj := essai.Maintenant()
	j := func(n int) string { return auj.AddDate(0, 0, n).Format("2006-01-02") }
	ts := auj.Unix()
	for _, x := range []struct {
		r string
		a []any
	}{
		{`INSERT INTO contacts (id,famille_id,nom,pro,metier,telephone,cree_le,modifie_le) VALUES (1,1,'Garage Dupont',1,'garagiste','0102030405',11,11),(2,1,'Mamie',0,'','0601020304',12,12)`, nil},
		{`INSERT INTO categories_taches (id,famille_id,nom,parents,cree_le) VALUES (1,1,'Maison',0,13),(2,1,'Secret',1,14)`, nil},
		{`INSERT INTO categories_notes (id,famille_id,nom,parents,cree_le) VALUES (1,1,'Voiture',0,13),(2,1,'NSecret',1,14)`, nil},
		{`INSERT INTO taches (id,famille_id,titre,emoji,assigne_a,repetition,cree_par,cree_le,tour,categorie_id,rappel) VALUES
		 (1,1,'Vaisselle','🍽️',NULL,'jour',?1,?5,?1||','||?2||','||?3,1,'18:00'),
		 (2,1,'Poubelle','🗑️',?2,'jour',?1,?5,'',1,'19:00'),
		 (3,1,'Chambre','🛏️',?3,'jour',?2,?5,'',1,''),
		 (4,1,'Duo','🧹',NULL,'jour',?1,?5,?1||','||?2,1,'18:00')`, []any{M, P, L, T, ts - 86400*5}},
		{`INSERT INTO taches (id,famille_id,titre,emoji,cree_par,cree_le,privee) VALUES (5,1,'Privee Paul','🤫',?1,?2,1)`, []any{P, ts}},
		{`INSERT INTO taches_faites (tache_id,occurrence,fait_par,fait_le) VALUES (2,?1,?2,?3)`, []any{j(-1), P, ts - 86400}},
		{`INSERT INTO taches_etapes (tache_id,rang,texte) VALUES (1,1,'Rincer')`, nil},
		{`INSERT INTO taches_commentaires (tache_id,membre_id,texte,cree_le) VALUES (1,?1,'Oui !',?2)`, []any{P, ts}},
		{`INSERT INTO taches_modeles (famille_id,titre,cree_par,cree_le) VALUES (1,'Modele',?1,?2)`, []any{P, ts}},
		{`INSERT INTO taches_tours_passes (tache_id,numero,de_membre,a_membre,passe_par,passe_le) VALUES (1,2,?1,?2,?1,?3)`, []any{P, M, ts}},
		{`INSERT INTO agenda_abonnements (id,famille_id,nom,url,cree_par,cree_le,lu_le) VALUES (1,1,'Club','https://exemple.invalid/a.ics',?1,?2,?2)`, []any{P, ts}},
		{`INSERT INTO evenements (id,famille_id,titre,lieu,debut,fin,cree_par,cree_le,repetition,rappel,rappel_avant,conducteur_id) VALUES
		 (1,1,'Judo','Dojo',?1,?1+3600,?2,20,'semaine',0,'1h',?2),
		 (2,1,'Dentiste','Cabinet',?1+86400,?1+90000,?2,21,'',1,'1h',?2)`, []any{ts + 7200, P}},
		{`INSERT INTO evenements_membres VALUES (1,?1),(1,?2),(2,?1)`, []any{P, L}},
		{`INSERT INTO evenements_contacts VALUES (1,1),(2,2)`, nil},
		{`INSERT INTO evenements_conducteurs VALUES (1,?1,?2)`, []any{j(7), P}},
		{`INSERT INTO evenements_exceptions (evenement_id,jour,modifiee,nouveau_debut,nouveau_fin,nouveau_titre) VALUES (1,?1,1,?2,?3,'Judo (salle 2)')`, []any{j(14), ts + 14*86400, ts + 14*86400 + 3600}},
		{`INSERT INTO evenements_rappels VALUES (1,?1,?1)`, []any{ts - 7*86400}},
		{`INSERT INTO gardes (membre_id,famille_id,debut,depuis,chez) VALUES (?1,1,?2,?2,'Papa')`, []any{T, j(-7)}},
		{`INSERT INTO gardes_echanges VALUES (?1,?2)`, []any{T, j(7)}},
		{`INSERT INTO notes (id,famille_id,auteur_id,titre,texte,categorie_id,cree_le,modifie_le,rappel_le) VALUES (1,1,?1,'Codes','[ ] un',1,30,30,?2),(2,1,?1,'Cachee','x',2,31,31,0)`, []any{P, ts + 86400}},
		{`INSERT INTO notes (id,famille_id,auteur_id,titre,texte,privee,cree_le,modifie_le) VALUES (3,1,?1,'Privee P','x',1,32,32)`, []any{P}},
		{`INSERT INTO vehicules (id,famille_id,nom,kilometrage,cree_le,garage_id,assureur_id,budget,budget_perso_de) VALUES (1,1,'Zoé',1200,40,1,1,'perso',?1),(2,1,'Clio',90000,41,1,NULL,'commun',0)`, []any{P}},
		{`INSERT INTO animaux (id,famille_id,nom,veterinaire_id,cree_le) VALUES (1,1,'Rex',1,42)`, nil},
		{`INSERT INTO garanties (id,famille_id,nom,achat,prix,magasin_id,cree_le) VALUES (1,1,'Lave-linge',?1,50000,1,43)`, []any{j(-30)}},
		{`INSERT INTO inventaire (id,famille_id,nom,piece,valeur,garantie_id,cree_le) VALUES (1,1,'Lave-linge','cuisine',50000,1,44)`, nil},
		{`INSERT INTO papiers (id,famille_id,membre_id,genre,fin,cree_le) VALUES (1,1,?1,'passeport',?2,45),(2,1,?3,'cni',?2,46)`, []any{P, j(60), L}},
		{`INSERT INTO recurrences (id,famille_id,sens,montant,categorie,libelle,membre_id,frequence,debut,cree_par,cree_le) VALUES (1,1,'depense',1000,'loisirs','Netflix',?1,'mois',?2,?1,50)`, []any{P, j(3)}},
		{`INSERT INTO recurrences (id,famille_id,sens,montant,categorie,libelle,membre_id,frequence,debut,cree_par,cree_le,perso_de,virement) VALUES (2,1,'depense',5000,'virement','',?1,'mois',?2,?1,51,?1,1),(3,1,'depense',700,'loisirs','Salle',?1,'mois',?2,?1,52,?1,0)`, []any{P, j(4)}},
		{`INSERT INTO abonnements (id,famille_id,recurrence_id,cree_le) VALUES (1,1,1,53),(2,1,3,54)`, nil},
		{`INSERT INTO operations (id,famille_id,sens,montant,categorie,libelle,jour,membre_id,cree_par,cree_le,perso_de) VALUES
		 (1,1,'depense',4200,'transport','Plein Clio',?1,?2,?2,60,0),(2,1,'depense',4300,'transport','Plein Zoé',?1,?2,?2,61,?2),
		 (3,1,'depense',2500,'sante','Médecin',?1,?2,?2,62,0),(4,1,'revenu',1600,'remboursements','Retour',?1,?2,?2,63,0),
		 (5,1,'depense',10000,'epargne','Epargne',?1,?2,?2,64,0),(6,1,'depense',30000,'vacances','Train',?1,?2,?2,65,0),(7,1,'depense',8000,'maison','Plombier',?1,?2,?2,66,0)`, []any{j(-2), P}},
		{`INSERT INTO carnet (id,famille_id,module,objet_id,jour,libelle,montant,km,litres,cree_par,cree_le,operation_id) VALUES
		 (1,1,'vehicules',2,?1,'Plein',4200,90000,4000,?2,60,1),(2,1,'vehicules',1,?1,'Plein',4300,1200,4000,?2,61,2),(3,1,'prestataires',1,?1,'Fuite',8000,0,0,?2,66,7),
		 (4,1,'projets',1,?1,'Peinture',900,0,0,?2,67,NULL),(5,1,'animaux',1,?1,'Vaccin',900,0,0,?2,68,NULL)`, []any{j(-2), P}},
		{`INSERT INTO echeances (id,famille_id,module,objet_id,libelle,jour,repetition_mois,cree_le) VALUES (1,1,'vehicules',2,'CT',?1,24,70),(2,1,'prestataires',1,'Chaudière',?1,12,71),(3,1,'animaux',1,'Vaccin',?1,12,72)`, []any{j(10)}},
		{`INSERT INTO projets (id,famille_id,nom,objectif,epargne,cree_le) VALUES (1,1,'Jardin',?1,50000,80)`, []any{j(90)}},
		{`INSERT INTO projets (id,famille_id,nom,perso_de,cree_le) VALUES (2,1,'Prive P',?1,81)`, []any{P}},
		{`INSERT INTO projet_etapes (projet_id,famille_id,texte,jour,membre_id,cree_le) VALUES (1,1,'Semer',?1,?2,82)`, []any{j(7), P}},
		{`INSERT INTO projet_versements (projet_id,famille_id,montant,jour,membre_id,operation_id,cree_le) VALUES (1,1,10000,?1,?2,5,83)`, []any{j(-2), P}},
		{`INSERT INTO frais (id,famille_id,membre_id,titre,jour,montant,rappel,operation_id,cree_par,cree_le) VALUES (1,1,?1,'Médecin',?2,2500,?3,3,?1,90)`, []any{P, j(-2), j(28)}},
		{`INSERT INTO frais_retours (frais_id,source,jour,montant,operation_id) VALUES (1,'secu',?1,1600,4)`, []any{j(-2)}},
		{`INSERT INTO partages (id,famille_id,nom,cree_le) VALUES (1,1,'Papa',91)`, nil},
		{`INSERT INTO partages_lignes (partage_id,membre_id,jour,libelle,montant,cree_par,cree_le) VALUES (1,?1,?2,'Cantine',5000,?3,92)`, []any{T, j(-2), P}},
		{`INSERT INTO voyages (id,famille_id,nom,emoji,du,au,cree_par,cree_le,budget) VALUES (1,1,'Rome','🏖️',?1,?2,?3,100,100000)`, []any{j(20), j(27), P}},
		{`INSERT INTO voyages_membres VALUES (1,?1),(1,?2)`, []any{P, L}},
		{`INSERT INTO voyages_resas (voyage_id,genre,titre,prix,operation_id) VALUES (1,'transport','Train',30000,6)`, nil},
		{`INSERT INTO voyages_valise (voyage_id,membre_id,texte) VALUES (1,?1,'Rasoir'),(1,NULL,'Tente')`, []any{P}},
		{`INSERT INTO absences (famille_id,membre_id,du,au,motif,cree_par,cree_le,voyage_id) VALUES (1,?1,?2,?3,'Rome',?1,101,1),(1,?4,?2,?3,'Rome',?1,101,1)`, []any{P, j(20), j(27), L}},
		{`INSERT INTO missions (id,famille_id,enfant_id,titre,emoji,etoiles,repetition,cree_par,cree_le) VALUES (1,1,?1,'Lit','🛏️',1,'jour',?2,110),(2,1,?3,'Lit','🛏️',1,'jour',?2,111)`, []any{L, P, T}},
		{`INSERT INTO missions_faites (mission_id,occurrence,etat,etoiles,coche_le) VALUES (1,?1,'validee',1,?2),(2,?1,'attente',1,?2)`, []any{j(-1), ts - 86400}},
		{`INSERT INTO recompenses (id,famille_id,titre,emoji,prix,cree_le) VALUES (1,1,'Ciné','🎬',1,112)`, nil},
		{`INSERT INTO echanges (recompense_id,enfant_id,prix,etat,demande_le) VALUES (1,?1,1,'attente',?2)`, []any{T, ts}},
		{`INSERT INTO poche_regles (enfant_id,famille_id,montant,depuis) VALUES (?1,1,200,?2)`, []any{T, j(-10)}},
		{`INSERT INTO poche (famille_id,enfant_id,jour,montant,cree_le) VALUES (1,?1,?2,200,113)`, []any{T, j(-9)}},
		{`INSERT INTO medicaments (id,famille_id,membre_id,nom,heures,du,stock,cree_le) VALUES (1,1,?1,'Doliprane','08:00,20:00',?2,5,120)`, []any{P, j(-3)}},
		{`INSERT INTO habitudes (id,famille_id,membre_id,nom,emoji,rappel,cree_le) VALUES (1,1,?1,'Eau','💧','20:00',121)`, []any{P}},
		{`INSERT INTO sondages (id,famille_id,question,cree_par,cree_le) VALUES (1,1,'Pizza ?',?1,?2)`, []any{P, ts}},
		{`INSERT INTO sondages_choix (id,sondage_id,texte) VALUES (1,1,'Oui'),(2,1,'Non')`, nil},
		{`INSERT INTO sondages_votes VALUES (1,?1),(2,?2)`, []any{P, M}},
		{`INSERT INTO cadeaux (famille_id,pour_id,propose_par,titre,secret,reserve_par,cree_le) VALUES (1,?1,?2,'Livre',1,?2,?3),(1,?2,?1,'Pull',1,?1,?3)`, []any{M, P, ts}},
		{`INSERT INTO colis (famille_id,quoi,cree_par,cree_le) VALUES (1,'Chaussures',?1,?2)`, []any{P, ts}},
		{`INSERT INTO poubelles (id,famille_id,nom,emoji,jour,rythme,membre_id,cree_le) VALUES (1,1,'Bac jaune','♻️',?1,'semaine',?2,130)`, []any{(int(auj.Weekday()) + 1) % 7, P}},
		{`INSERT INTO poubelles_sorties VALUES (1,?1,?2)`, []any{j(-6), P}},
		{`INSERT INTO activites (id,famille_id,membre_id,nom,contact_id,prix,cree_le) VALUES (1,1,?1,'Yoga',1,1000,131),(2,1,?2,'Judo',2,1000,132)`, []any{P, L}},
		{`INSERT INTO souvenirs (famille_id,membre_id,genre,texte,jour,cree_par,cree_le) VALUES (1,?1,'mot','Hihi',?2,?1,?3)`, []any{P, j(-3), ts}},
		{`INSERT INTO rangements (famille_id,quoi,lieu,cree_par,modifie_le) VALUES (1,'Skis','Cave',?1,?2)`, []any{P, ts}},
		{`INSERT INTO prets (famille_id,objet,qui,depuis,cree_par,cree_le) VALUES (1,'Perceuse','Jean',?1,?2,?3)`, []any{j(-3), P, ts}},
		{`INSERT INTO sante_mesures (famille_id,membre_id,jour,taille_mm,cree_le) VALUES (1,?1,?2,1100,133)`, []any{T, j(-3)}},
		{`INSERT INTO allergies VALUES (?1,1,'arachide')`, []any{T}},
		{`INSERT INTO tailles (membre_id,famille_id,haut,modifie_le) VALUES (?1,1,'8 ans',134)`, []any{T}},
		{`INSERT INTO urgence_sante VALUES (?1,1,'asthme')`, []any{T}},
		{`INSERT INTO ecole_cours (famille_id,membre_id,jour,debut,fin,nom,cree_le) VALUES (1,?1,1,'08:30','09:30','Maths',135)`, []any{T}},
		{`INSERT INTO ecole_devoirs (famille_id,membre_id,texte,jour,cree_le) VALUES (1,?1,'Lire',?2,136)`, []any{T, j(1)}},
		{`INSERT INTO ecole_papiers (famille_id,membre_id,quoi,jour,cree_le) VALUES (1,?1,'Photo',?2,137)`, []any{T, j(2)}},
		{`INSERT INTO listes (id,famille_id,nom,cree_le) SELECT 50,1,'Brico',138`, nil},
		{`INSERT INTO produits (liste_id,nom,rayon,emoji,ajoute_par,cree_le) VALUES (50,'Vis','autre','🔩',?1,?2)`, []any{P, ts}},
		{`INSERT INTO recettes (famille_id,cle,nom,ingredients,preparation,vu_le) VALUES (1,'lasagne','Lasagnes','1 kg pâtes','Cuire',?1)`, []any{ts}},
		{`INSERT INTO repas (famille_id,jour,moment,nom,ingredients,cree_par,cree_le) VALUES (1,?1,'soir','Lasagnes','1 kg pâtes',?2,?3)`, []any{j(1), P, ts}},
		{`INSERT INTO reserves (famille_id,nom,lieu,nombre,cree_le) VALUES (1,'Lait','placard',5,?1)`, []any{ts}},
		{`INSERT INTO compteurs (id,famille_id,nom,genre,unite,cree_le) VALUES (1,1,'Eau','eau','m³',140)`, nil},
		{`INSERT INTO compteurs_releves (compteur_id,jour,valeur) VALUES (1,?1,100000),(1,?2,120000)`, []any{j(-40), j(-3)}},
		{`INSERT INTO nounous (id,famille_id,nom,cree_le) VALUES (1,1,'Zoé N',141)`, nil},
		{`INSERT INTO nounous_heures (nounou_id,jour,arrivee,depart) VALUES (1,?1,'08:00','17:00')`, []any{j(-1)}},
		{`INSERT INTO covoiturages (id,famille_id,nom,jours,aller,rotation,depuis,cree_le) VALUES (1,1,'École','1,2,3,4,5','08:00','1,2',?1,142)`, []any{j(-3)}},
		{`INSERT INTO covoiturages_familles (id,covoiturage_id,nom,nous,rang) VALUES (1,1,'Nous',1,1),(2,1,'Durand',0,2)`, nil},
		{`INSERT INTO fetes (id,famille_id,titre,jour,cree_le) VALUES (1,1,'Anniv',?1,143)`, []any{j(9)}},
		{`INSERT INTO fetes_invites (fete_id,nom,cree_le) VALUES (1,'Zoé',144)`, nil},
		{`INSERT INTO cartes (id,famille_id,enseigne,numero,cree_le) VALUES (1,1,'Carrefour','123456',145)`, nil},
		{`INSERT INTO wifi VALUES (1,'Maison','motdepasse',0)`, nil},
		{`INSERT INTO urgence (famille_id,adresse,modifie_par) VALUES (1,'1 rue',?1)`, []any{P}},
	} {
		b.sql(x.r, x.a...)
	}
	// Pièces jointes sur chaque genre.
	for i, m := range []struct {
		mod string
		id  int64
	}{{"notes", 1}, {"taches", 1}, {"projets", 1}, {"carnet", 1}, {"carnet", 3}, {"vehicules", 2}, {"animaux", 1}, {"garanties", 1}, {"papiers", 1}, {"voyages", 1}, {"activites", 1}, {"inventaire", 1}, {"sante", T}} {
		f := fmt.Sprintf("j%d.pdf", i)
		b.fichier(f)
		b.sql(`INSERT INTO pieces_jointes (famille_id,module,objet_id,nom,type,taille,fichier,cree_par,cree_le) VALUES (1,?,?,'doc.pdf','application/pdf',1,?,?,150)`, m.mod, m.id, f, P)
	}
	b.fichier("p1.jpg")
	b.fichier("p2.jpg")
	b.sql(`INSERT INTO pieces (famille_id,carnet_id,fichier,taille,cree_par,cree_le) VALUES (1,1,'p1.jpg',1,?,151)`, P)
	b.sql(`INSERT INTO photos_notes (famille_id,note_id,fichier,taille,cree_par,cree_le) VALUES (1,1,'p2.jpg',1,?,152)`, P)
	return b, paul
}

func tousLesModules() string {
	var l []string
	for _, m := range appli.Catalogue {
		l = append(l, m.Cle)
	}
	return strings.Join(l, ",")
}
