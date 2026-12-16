# Journal d'utilisation de l'IA — SecuTrack

> **IA réellement utilisée** : un assistant de code (modèle DeepSeek) intégré dans
> **DeepSeek Harness**, pas Claude. Le cahier des charges mentionne Claude, mais je
> documente l'outil que j'ai vraiment utilisé : aucune ligne de ce journal ne
> prétend le contraire.
>
> **Mon rôle** : je décide, je pose les questions de conception, je relis le code,
> je lance les tests et je valide. **Rôle de l'IA** : encadrant technique qui
> propose, rédige et vérifie.
>
> **Projet réalisé individuellement.** Aucune autre personne n'a relu ni validé
> quoi que ce soit.

---

## 1. Méthode de travail

J'ai suivi une consigne en trois points :

1. travailler par étapes (une étape = un objectif, des fichiers, des commandes, un test) ;
2. ne jamais livrer tous les fichiers d'un coup ;
3. à chaque étape, une question de conception à ma charge, et une vérification réelle
   (sortie de commande) avant de passer à la suivante.

---

## 2. Déroulé chronologique

### 30/11 — Phase 1 : dépôt, branches, Issues

**Prompt fourni** : le cahier des charges complet (rôle d'encadrant, stack imposée,
barème, planning, règles GitHub), puis la consigne « commence la PHASE 1 ».

**Ce que l'IA a produit** : checklist des exigences, 3 risques techniques, questions
sur l'environnement, puis le plan Git (dépôt public, branches `main`/`back`/`front`,
5 Issues, `.gitignore`).

**Difficulté réelle n°1 (voir §4)**: l'IA a conclu que Go n'était pas installé et
m'a donné des commandes **Windows** (installateur `.msi`, Chocolatey,
`C:\Users\reza\...`). En reprenant la session sur ma machine réelle, j'ai fait
revérifier l'environnement : **Arch Linux, Go installé, `gh` authentifié**. Toutes
ses instructions d'installation étaient donc inutiles. Je les ai écartées.

**Décision** : aller vite sur la mécanique (création du dépôt, des branches, des
Issues) et garder l'effort pour le code.

### 30/11 — Phase 2 : backend Go

**Ma question de conception / ma réponse** :

> « a) — Le serveur doit créer automatiquement le fichier secutrack.db et la table
> incidents au premier démarrage afin de garantir une initialisation autonome et un
> démarrage sans intervention manuelle. »

**Prompt utile n°2** :

> « Les plus récents d'abord (ORDER BY date DESC), afin de consulter immédiatement
> les incidents les plus récents et de faciliter le suivi des événements en cours. »

L'IA a alors écrit le schéma idempotent, les cinq requêtes SQL paramétrées et les
handlers. Ce que j'ai retenu de ses propositions :

| Proposition de l'IA | Décision | Raison |
|---|---|---|
| Découper en `models` / `database` / `services` / `handlers` | retenue | le handler ne contient aucun SQL, le service aucun `net/http` : testable séparément |
| `make([]models.Incident, 0)` au lieu de `var liste []...` | retenue | un slice `nil` part en `null` en JSON, le frontend attend `[]` |
| Motif 405 « maison » en JSON | retenue | le 405 par défaut de Go est en texte brut |
| `created_at` en `TEXT` RFC 3339 UTC | retenue | tri lexicographique = tri chronologique, pas de dépendance au format du pilote |
| Création manuelle de la base (option b) | **écartée** | démarrage autonome demandé |

**Choix que j'ai imposés au code** : l'id de l'URL écrase l'id du corps dans `PUT`
(sinon on peut modifier une autre ressource que celle visée), et `Update` relit la
ligne pour renvoyer le `createdAt` réel de la base.

### 16/12 — Reprise : frontend, tests, documentation

**Prompt utile n°3** : « reprend la conversation », après deux semaines d'interruption.

L'IA a d'abord **revérifié l'environnement** (leçon de la phase 1), puis livré le
frontend, les tests et la documentation.

---

## 3. Prompts utiles (récapitulatif)

1. Le cahier des charges initial (rôle, stack, barème, planning, rule « ne génère pas
   tout le projet ») — cadre toute la collaboration.
2. « Les plus récents d'abord (ORDER BY date DESC), afin de consulter immédiatement
   les incidents les plus récents » — décision de tri, appliquée dans `List`.
3. « a) — Le serveur doit créer automatiquement le fichier secutrack.db et la table
   incidents au premier démarrage » — décision d'initialisation autonome.

---

## 4. Erreurs réelles de l'IA, et comment elles ont été corrigées

### 4.1 Mauvais diagnostic d'environnement (phase 1)

- **Ce que l'IA a dit** : « Go n'est pas installé », « tu es sous Windows », puis des
  commandes `choco install golang`.
- **Comment je l'ai identifié** : ma machine réelle n'était pas celle décrite ; en
  reprenant la session, j'ai fait vérifier `pwd`, `go version`, `git --version`,
  `gh --version`.
- **Correction** : environnement réel = Arch Linux, Go 1.27, Git et `gh` déjà
  installés et authentifiés. Instructions d'installation abandonnées ; la phase 1 a
  été refaite sur la vraie machine.
- **Ce que j'en retiens** : ne jamais accepter une commande d'installation sans avoir
  vu la sortie de la vérification correspondante.

### 4.2 Une modale toujours visible (frontend)

- **Ce que l'IA a écrit** : `.modal-small { display: flex; ... }`.
- **Effet** : cette règle écrasait le `display:none` natif de `<dialog>` non ouvert ;
  la fenêtre de confirmation de suppression s'affichait en bas de page en permanence.
- **Comment je l'ai identifié** : sur la capture d'écran vérifiée après le rendu —
  la modale apparaissait alors qu'aucune suppression n'était demandée.
- **Correction** : `.modal-small[open] { ... }`, puis nouvelle capture pour vérifier
  que la modale est bien masquée. Le défaut n'a jamais été poussé : il a été corrigé
  avant le commit `c09fe9d` (interface frontend).

### 4.3 La validation n'était pas autonome (tests Go)

- **Ce que l'IA a écrit** : `Validate()` testait `in.Title == ""`, en comptant sur un
  appel préalable à `Normalize()` (fait par le handler) pour retirer les espaces.
- **Comment je l'ai identifié** : le test `titre espaces` a échoué
  (`Validate() = nil, attendu une erreur sur "title"`). L'API refusait bien ce cas,
  mais `Validate()` appelée directement l'acceptait.
- **Correction** : `strings.TrimSpace(in.Title) == ""` dans `Validate` (sans effet de
  bord), et le test reste en place comme garde-fou.
- **Pourquoi c'est important** : une validation qui dépend de « l'appelant doit
  penser à normaliser » n'est pas une validation.

---

## 5. Suggestions rejetées

| Suggestion / option | Décision | Raison |
|---|---|---|
| Installer Go via Chocolatey sous Windows | rejetée | l'environnement était Linux avec Go déjà installé |
| Créer la base à la main (option b) | rejetée | l'énoncé demande un démarrage autonome |
| Garder `modernc.org/sqlite` v1.63 (dernière version) | rejetée | elle exige Go 1.26 ; un formateur en Go 1.22 n'aurait pas pu lancer le projet. Rétrogradé en v1.35.0 |
| Ajouter un endpoint `/api/stats` pour le tableau de bord | rejetée | le cahier des charges interdit tout endpoint supplémentaire ; les compteurs sont calculés en JS |
| Charger `.env` avec une dépendance externe | rejetée | aucune dépendance inutile ; les variables sont lues dans l'environnement |

---

## 6. Ce que je retiens

- L'IA produit vite, mais **c'est la vérification qui trouve les erreurs** (capture
  d'écran, test rouge, commande de version). Une sortie de commande vaut mieux qu'une
  affirmation.
- Les décisions de conception (tri, autonomie de la base, portée de `PUT`) sont ce qui
  se défend à l'oral : je dois pouvoir les justifier sans relire le code.
- Sur les points de sécurité, il faut être précis : l'application échappe les contenus
  affichés et paramètre ses requêtes SQL, mais elle n'a **ni authentification ni
  journal d'audit** — ce n'est pas un outil « sécurisé » au sens d'un audit.

---

## 7. 16/12 — itération après le retour du formateur

**Retour reçu** (résumé) : ajouter une page de connexion avec plusieurs rôles
(Admin, RSSI, DSI), davantage de captures d'écran, un export Excel, un compte à
rebours d'une heure pour les incidents en priorité haute, des filtres
(priorité, statut, date) et améliorer le tableau de bord.

**Ma consigne** : « aller à toi » — l'IA a découpé le travail en **3 lots**, chacun
sur sa branche avec tests, README mis à jour et PR :

1. filtres + compte à rebours + tableau de bord enrichi → PR #13 ;
2. authentification + rôles → PR #14 ;
3. export Excel + captures → PR #15.

**Choix retenus**

- **Filtres côté serveur** (paramètres de requête `status`, `priority`, `category`,
  `from`, `to`, `q`) en SQL paramétré, plutôt qu'un filtrage en JavaScript : le
  résultat reste correct même avec beaucoup d'incidents, et les jokers `%`/`_` sont
  échappés.
- **Compte à rebours dérivé de `createdAt`** : la date limite est recalculée à
  partir de la date en base, jamais stockée dans le navigateur ; rien à sauvegarder
  et le timer survit à un rechargement. Priorités Haute et Critique, 60 minutes.
- **Sessions** : mots de passe hachés en bcrypt, jeton aléatoire stocké haché en
  SHA-256 dans la table `sessions`, cookie `HttpOnly` + `SameSite=Lax`, 12 h.
- **Rôles** : Admin et RSSI écrivent, DSI lit et exporte (403 côté API, boutons
  masqués côté interface).
- **Export** : vrai `.xlsx` avec `excelize` (pas un CSV renommé), mêmes filtres que
  la liste, généré en mémoire par le serveur.

**Suggestions écartées**

- Le tableau de bord « à la Kibana » avec carte du monde : le modèle n'a aucun
  champ lieu/IP ; l'afficher aurait exigé des données inventées ou un changement de
  modèle non validé par l'énoncé.
- Un endpoint `/api/stats` : toujours interdit par le cahier des charges ; les
  indicateurs restent calculés en JavaScript à partir de `GET /api/incidents`.

**Erreur de l'IA sur ce lot** : dans `handlers/export.go`, l'IA a d'abord écrit un
alias de type inutile pour `bytes.Buffer` ; réécrit avant le premier test (le code
ne compilait pas). Le reste des lots a été validé par les tests et les vérifications
au `curl` / navigateur avant chaque fusion.

**Point d'attention** : le README publié ne contient plus les sections « Utilisation
de l'IA » et « Difficulté rencontrée avec l'IA » (retirées manuellement) ; le présent
journal garde tout le détail. À remettre dans le README si l'énoncé l'exige.

---

## 8. 16/12 — rapprochement avec GLPI

**Contexte** : le formateur a comparé l'outil au ticketing GLPI ; j'ai demandé
d'aller dans cette direction en tenant compte de ses remarques.

**Ce qui a été ajouté** (lot 4, PR #17, issue #16) :

- **Demandeur** et **technicien assigné** (`requester`, `assignee`) : deux champs
  texte facultatifs, affichés sous le titre de l'incident.
- **Suivi horodaté** : table `followups`, commentaires avec auteur (nom de la
  session, jamais celui envoyé par le client), date, contenu ; consultation par
  tous, ajout par Admin/RSSI uniquement.
- **Migration** : les bases existantes reçoivent `requester`/`assignee` via un
  `ALTER TABLE` conditionnel (`PRAGMA table_info`), vérifié par un test qui crée
  une base à l'ancien schéma puis l'ouvre.
- Cascade: `ON DELETE CASCADE` + pragma `foreign_keys=1` pour que supprimer un
  incident supprime ses suivis (vérifié : 0 orphelin).

**Décisions**

- L'auteur d'un commentaire vient de la session, pas du corps JSON : un client ne
  peut pas signer un commentaire du nom d'un autre.
- Demandeur/assigné restent du **texte libre**, pas des comptes : pas de
  notifications ni de file d'attente par technicien. L'inventaire du parc, la base
  de connaissances et les notifications mail de GLPI n'ont pas été repris (hors
  des 4 h et du socle demandé).

**Erreur de l'IA** : le premier jet du dialog de suivi masquait toute la
`<form>` pour la DSI, donc aussi le bouton « Fermer ». Repéré en relisant le code
avant le test navigateur ; corrigé en masquant seulement la zone de texte et le
bouton « Ajouter » (le bouton « Fermer » reste visible).

---

## 9. 16/12 — journal d'audit, force brute, changement de mot de passe

**Contexte** : plan sécurité proposé par le formateur (3-4 h).

**Ajouté** (PR #23, issue #22) :

- **Journal d'audit** : table `audit_logs` (auteur, rôle, action, cible, détails,
  date). Actions tracées : `login_success`, `login_failed`, `logout`,
  `incident_created`, `incident_updated`, `incident_status_changed`,
  `incident_deleted`, `export_excel`, `followup_added`, `password_changed`.
  Page `/audit.html` réservée à Admin/RSSI (les autres rôles sont redirigés et
  l'API répond 403).
- **Anti-force brute** : compteur en mémoire protégé par un `sync.Mutex`, clés
  `user:<nom>` et `ip:<adresse>` ; 5 échecs en 15 min → blocage 15 min, réponse
  429 avec `Retry-After`. Une connexion réussie remet le compteur à zéro.
- **Changement de mot de passe** : `POST /api/me/password` (mot de passe actuel
  vérifié, nouveau haché bcrypt, 8-72 octets) ; les autres sessions de l'utilisateur
  sont fermées, la session courante reste valide.

**Décisions**

- L'audit est **best-effort** : une panne d'écriture du journal est tracée mais ne
  fait pas échouer l'action métier.
- Jamais de mot de passe dans le journal (seulement des métadonnées).
- Le compteur est **en mémoire** : il retombe au redémarrage et n'est pas partagé
  entre instances. Assumé pour un serveur unique (écrit dans les limites du README).
- `X-Forwarded-For` n'est pas utilisé pour identifier l'IP (falsifiable sans proxy
  de confiance) : on lit `r.RemoteAddr`.

**Erreur de l'IA** : dans `handlers/audit.go`, l'IA avait laissé un import `time`
inutilisé en le « neutralisant » par `var _ = time.Second` ; nettoyé avant le
premier commit (le code compile sans ce bricolage).

**Vérifications** : 5 échecs → 6e tentative (même avec le bon mot de passe) en 429
avec `Retry-After: 900`, 5 `login_failed` en base ; journal consultable par admin,
403 par DSI, redirection de `/audit.html` pour DSI ; changement de mot de passe :
ancien refusé, nouveau accepté, autre session fermée.

---

## 10. 16/12 — finition DevOps : tests HTTP, Docker, captures

**Contexte** : dernière partie du plan (tests d'intégration, Dockerfile, captures).

**Ajouté** (PR #25, issue #24) :

- **Tests HTTP d'intégration** (`backend/server/router_test.go`) avec `httptest` :
  401 sans session, **403 de la DSI** sur POST/PUT/DELETE/PATCH, ajout de suivi et
  lecture de l'audit ; parcours admin complet (création, clôture `PATCH`, suivi,
  export `.xlsx` vérifié par ses magic bytes `PK`, actions présentes dans
  l'audit) ; 429 après 5 échecs de connexion.
- **Routeur extrait** dans le package `server` (`server.New(db, frontendDir)`) :
  `main.go` ne fait plus que la configuration, le seed des comptes et le lancement.
  Sans cette extraction, les tests auraient dû recopier les routes.
- **Dockerfile multi-stage** (build `golang:1.22-alpine`, image finale `alpine`
  non-root, volume `/data`, healthcheck) + `docker-compose.yml` + `.dockerignore`.
- **CI** : job `docker` (build, démarrage du conteneur, `curl` sur `/login.html`) ;
  c'est ce job qui valide l'image, le démon Docker local n'étant pas accessible
  sans droits (`permission denied`).
- **Captures finales** refaites (tableau de bord avec MTTR et filtres rapides,
  formulaire avec technicien lié, vue DSI, suivi, audit).

**Difficultés réelles**

- `docker compose` n'est pas installé et le démon Docker refuse l'accès
  (`permission denied`) : l'image a donc été testée **par la CI**, pas en local.
  Le compose n'a pas pu être exécuté ici.
- La capture du tableau de bord a montré que la colonne « Incident » était écrasée
  par les 4 boutons d'action (texte sur 6 lignes). Corrigé : largeur minimale de
  la colonne titre, marges du tableau réduites, bouton « Marquer résolu » raccourci
  en « Résoudre ». Nouvelle capture refaite — c'est exactement le genre de défaut
  qu'une capture vérifiée révèle.

**Erreur de l'IA** : une commande de copie de base (fichier `.db` + `.db-wal`)
avait écrasé la base cible avec le WAL dans une commande de test (erreur de boucle
shell), provoquant « file is not a database » — recopiée correctement, aucune
donnée du dépôt concernée.
