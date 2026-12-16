<p align="center">
  <img src="assets/logo.png" alt="Logo SecuTrack" width="110">
</p>

<h1 align="center">SecuTrack</h1>

<p align="center"><strong>Application web de suivi des incidents informatiques d'une équipe IT</strong><br>
Go · SQLite · HTML/CSS/JS  projet DevOps individuel</p>

![Interface SecuTrack : tableau de bord et liste des incidents](assets/screenshot-1.png)

---

## 1. Présentation

**SecuTrack** est une application web CRUD (créer, lire, modifier, supprimer) qui
permet à une équipe IT de suivre ses incidents : panne réseau, poste défectueux,
imprimante indisponible, compte bloqué, accès à une application, etc.

Un seul serveur Go : il expose une API REST JSON et sert le frontend, sur la même
origine. La base est un simple fichier SQLite local, persistant entre deux
démarrages.

> **Ce que SecuTrack n'est pas** : ni un SIEM, ni un IDS, ni un outil de détection
> automatique d'attaques. C'est un **registre de suivi** : c'est l'utilisateur qui
> crée, qualifie et ferme les incidents.

## 2. Objectif et contexte

- Projet DevOps individuel (durée prévue : 4 h, réalisé seul).
- Énoncé : une application web CRUD connectée à une base locale persistante, avec un
  dépôt GitHub propre (branches, commits conventionnels, Issues, Pull Requests), une
  documentation complète et un usage documenté de l'IA.
- Travail réalisé **individuellement** : les PR sont **auto-relues** (checklist dans
  la description), sans aucun relecteur fictif. Les consignes prévues pour un binôme
  ont été adaptées, sans simuler de partenaire.

## 3. Pourquoi ce choix

Je m'intéresse à la cybersécurité, à l'administration Linux/Windows et à la
supervision. SecuTrack est le premier maillon de ce domaine : **qualifier et suivre**
les incidents (une panne réseau, un compte bloqué, des connexions VPN suspectes)
avant de pouvoir les analyser. La catégorie « Sécurité » et la priorité « Critique »
existent pour cela, mais l'outil reste un outil de **suivi**, pas de détection.

## 4. Fonctionnalités

- **Tableau de bord** : total des incidents, répartition par statut (Ouvert, En cours,
  Résolu) et par priorité (Basse, Moyenne, Haute, Critique), nombre d'incidents
  **en retard**, et **répartition par catégorie** en barres — calculé côté navigateur
  à partir de `GET /api/incidents`. Les indicateurs portent toujours sur *tous* les
  incidents ; seul le tableau est restreint par les filtres.
- **Liste** des incidents, les plus récents en premier, avec badges colorés.
- **Filtres** : recherche plein texte (titre + description), statut, priorité,
  catégorie, et période (du / au). Appliqués **côté serveur** en SQL paramétré
  (`GET /api/incidents?status=...&priority=...&from=...&to=...&q=...`).
- **Compte à rebours SLA** : un incident de priorité **Haute** ou **Critique** non
  résolu doit être traité en **60 minutes** ; la colonne « Délai » affiche le temps
  restant qui diminue chaque seconde, puis « Dépassé » en rouge. La date limite est
  dérivée de `createdAt` (base de données) : elle survit à un rechargement, aucun
  état n'est stocké dans le navigateur.
- **Création** via un formulaire (titre, description, catégorie, priorité, statut).
- **Modification** via le même formulaire, pré-rempli.
- **Suppression** avec fenêtre de confirmation.
- **Validation côté serveur** : champs obligatoires, longueurs, listes fermées. Les
  messages d'erreur s'affichent sous le champ concerné.
- **Échappement** de tout contenu affiché : `textContent`/`createElement`, jamais
  d'`innerHTML` avec des données de l'API (testé avec un titre piégé).
- **Connexion et rôles** : page de connexion, mots de passe hachés (bcrypt),
  sessions en cookie `HttpOnly`, et trois rôles — **Admin** (tout), **RSSI**
  (création/modification/suppression), **DSI** (consultation seule). Les boutons
  d'écriture sont masqués pour la DSI, et l'API répond 403 si elle tente
  d'écrire.
- **Export Excel** : bouton « Exporter Excel » qui télécharge un vrai fichier
  `.xlsx` (OOXML) contenant les incidents, en respectant les filtres actifs.
  Accessible à tous les rôles, DSI comprise.
- **Demandeur et technicien assigné** (façon ticket GLPI) : demandeur en texte libre
  et technicien choisi dans une **liste déroulante de comptes** (Admin et RSSI),
  affichés sous le titre. L'API refuse un assigné qui n'est pas un compte valide.
- **Raccourcis de filtrage** en un clic : « Mes tickets assignés », « Critiques en
  cours », « SLA dépassés » (paramètres `assignee` et `overdue`).
- **Listes de référence uniques** : catégories, priorités, statuts et règle SLA sont
  servis par `GET /api/meta` et lus par le frontend — plus de copie Go/JS.
- **Suivi horodaté** : bouton « Suivi » sur chaque incident → historique des
  commentaires (auteur = utilisateur connecté, date, contenu). Admin et RSSI
  ajoutent des commentaires, la DSI consulte seulement (403 à l'écriture).
- **MTTR** (temps moyen de résolution) : moyenne de `resolvedAt - createdAt` sur
  les incidents résolus, affichée en tête du tableau de bord. Les incidents
  antérieurs à l'horodatage de résolution sont exclus du calcul (pas de valeur
  inventée).
- **Clôture rapide** : bouton « Résoudre » sur chaque ligne →
  `PATCH /api/incidents/{id}/status`, sans ouvrir le formulaire d'édition.
- **Journal d'audit** : chaque action sensible est horodatée avec son auteur
  (connexion réussie ou échouée, création, modification, suppression, changement
  de statut, export Excel, ajout de suivi, changement de mot de passe).
  Consultable sur `/audit.html`, réservé à **Admin** et **RSSI** (403 pour la DSI).
- **Protection contre la force brute** : après 5 échecs de connexion, le compte
  et l'IP sont bloqués pendant 15 min (429 + en-tête `Retry-After`). Compteur en
  mémoire protégé par un `sync.Mutex`.
- **Changement de mot de passe** : bouton « Mot de passe » → `POST
  /api/me/password` (mot de passe actuel vérifié, nouveau haché bcrypt, autres
  sessions du compte fermées).

## 5. Technologies

| Couche | Choix | Pourquoi |
|---|---|---|
| Backend | Go (`net/http`, `encoding/json`, `database/sql`) | stack imposée, binaire unique, pas de framework |
| Routage | `http.ServeMux` de Go 1.22+ | motifs `GET /api/incidents/{id}` : aucun routeur externe |
| Base | SQLite via `modernc.org/sqlite` v1.35.0 | **pur Go, sans CGO** : pas de gcc, pas d'utilitaire `sqlite3` à installer |
| Frontend | HTML5, CSS3, JavaScript natif | aucun framework, aucune étape de build |
| Authentification | `golang.org/x/crypto/bcrypt` + sessions en base | mots de passe hachés, jetons de session stockés hachés (SHA-256) |
| Export | `github.com/xuri/excelize/v2` | vrai `.xlsx` généré côté Go, sans passer par un tableur ou un service externe |
| Version | Go **1.22 minimum** | exigé par les motifs du `ServeMux` ; testé avec Go 1.27.4 |
| CI | GitHub Actions | `go vet` + `go test` + build/démarrage Docker à chaque PR |

## 6. Architecture générale

```text
Frontend (HTML/CSS/JS, même origine)
        ↓ fetch HTTP/JSON
API REST Go (http.ServeMux)
        ↓
Services (SQL paramétré)
        ↓
SQLite (backend/data/secutrack.db)
```

Un seul binaire sert **et** l'API (`/api/...`) **et** les fichiers statiques
(`/`), donc pas de CORS à configurer.

### Arborescence

```text
SecuTrack/
├── assets/
│   ├── logo.png                 export PNG du logo (512×512) pour le README
│   └── screenshot-1…6.png       captures (tableau de bord, formulaire, connexion, DSI, suivi, audit)
├── backend/
│   ├── main.go                  point d'entrée : config, seed des comptes, lancement HTTP
│   ├── server/router.go         assemblage des routes + protections (testable)
│   ├── server/router_test.go    tests HTTP d'intégration (httptest)
│   ├── go.mod / go.sum          module Go et versions verrouillées
│   ├── models/incident.go       struct Incident, listes fermées, validation
│   ├── models/followup.go       struct Followup (commentaire de suivi)
│   ├── models/user.go           struct User et rôles (Admin, RSSI, DSI)
│   ├── database/database.go     ouverture SQLite, schéma idempotent, WAL
│   ├── services/incident.go     les 5 opérations SQL paramétrées
│   ├── services/followup.go     liste et ajout des commentaires de suivi
│   ├── services/meta.go         techniciens assignables (Admin/RSSI)
│   ├── services/audit.go        journal d'audit (écriture, lecture)
│   ├── services/auth.go         comptes, hachage bcrypt, sessions
│   ├── handlers/incident.go     HTTP ↔ services : JSON, statuts, erreurs
│   ├── handlers/followup.go     routes de suivi d'un incident
│   ├── handlers/audit.go        route /api/audit + helper d'audit
│   ├── handlers/auth.go         connexion/déconnexion + contrôle des rôles
│   ├── handlers/export.go       export Excel (.xlsx) via excelize
│   ├── services/incident_test.go  tests CRUD sur base temporaire
│   ├── services/auth_test.go    tests comptes, mots de passe et sessions
│   └── data/                    base locale (ignorée par Git, créée au 1er lancement)
├── frontend/
│   ├── index.html               page principale : tableau de bord, liste, modales
│   ├── login.html               page de connexion
│   ├── audit.html               journal d'audit (Admin/RSSI)
│   ├── css/style.css            thème sombre, badges, responsive
│   ├── js/app.js                fetch, rendu DOM sécurisé, validation affichée
│   ├── js/login.js              soumission du formulaire de connexion
│   ├── js/audit.js              rendu du journal d'audit
│   └── img/logo.svg             logo vectoriel (source du PNG)
├── .github/workflows/ci.yml     CI : go vet + go test + build Docker + healthcheck
├── Dockerfile                   build multi-stage (Go → alpine non-root, volume /data)
├── docker-compose.yml           lancement en une commande (docker compose up --build)
├── .dockerignore
├── .env.example                 variables d'environnement (aucun secret)
├── .gitignore                   .env, *.db, data/, binaires
├── JOURNAL_IA.md                journal d'usage de l'IA (prompts, erreurs, choix)
└── README.md
```

Rôle de chaque couche :

- **`models`** : la forme métier d'un incident et ses règles (obligatoires, longueurs,
  listes fermées). Ne connaît ni HTTP ni SQL.
- **`database`** : ouvre/crée le fichier SQLite, applique le schéma au démarrage.
- **`services`** : la seule couche qui parle SQL ; renvoie `ErrNotFound` si l'id
  n'existe pas, sans savoir ce qu'est un code HTTP.
- **`handlers`** : lit le JSON, appelle la validation, traduit les erreurs en 400/404/500,
  écrit les réponses JSON. Aucune requête SQL ici.
- **`frontend`** : consomme l'API, affiche, échappe, ne fait aucune règle métier.

## 7. Modèle de données

Table `incidents` :

| Champ | Type SQLite | Règle |
|---|---|---|
| `id` | INTEGER PRIMARY KEY AUTOINCREMENT | généré par SQLite |
| `title` | TEXT NOT NULL | obligatoire, 120 caractères max |
| `description` | TEXT NOT NULL | obligatoire, 2000 caractères max |
| `category` | TEXT NOT NULL | Réseau, Matériel, Compte, Application, Sécurité, Autre |
| `priority` | TEXT NOT NULL | Basse, Moyenne, Haute, Critique |
| `status` | TEXT NOT NULL | Ouvert, En cours, Résolu |
| `requester` | TEXT NOT NULL DEFAULT '' | demandeur (facultatif, 120 caractères max) |
| `assignee` | TEXT NOT NULL DEFAULT '' | technicien assigné (facultatif, 120 caractères max) |
| `created_at` | TEXT NOT NULL | date UTC RFC 3339, générée par le serveur |
| `resolved_at` | TEXT NULL | date UTC RFC 3339 du passage à « Résolu » (`NULL` sinon), gérée par le serveur |

Table `followups` (commentaires de suivi d'un incident) :

| Champ | Type SQLite | Règle |
|---|---|---|
| `id` | INTEGER PRIMARY KEY AUTOINCREMENT | généré par SQLite |
| `incident_id` | INTEGER NOT NULL REFERENCES incidents(id) ON DELETE CASCADE | incident rattaché |
| `author` | TEXT NOT NULL | nom d'utilisateur de la **session** (jamais le corps de la requête) |
| `content` | TEXT NOT NULL | obligatoire, 2000 caractères max |
| `created_at` | TEXT NOT NULL | date UTC RFC 3339, générée par le serveur |

Un incident supprimé supprime ses suivis (`ON DELETE CASCADE`, activé par le
pragma `foreign_keys=1` sur la connexion). Les bases créées avant l'ajout de
`requester`/`assignee` sont migrées automatiquement au démarrage (`ALTER TABLE`
conditionnel).

Table `audit_logs` (journal d'audit) :

| Champ | Type SQLite | Rôle |
|---|---|---|
| `id` | INTEGER PRIMARY KEY AUTOINCREMENT | généré par SQLite |
| `at` | TEXT NOT NULL | date UTC RFC 3339 de l'action |
| `actor` | TEXT NOT NULL | nom d'utilisateur (ou identifiant tenté en cas d'échec) |
| `role` | TEXT NOT NULL | rôle au moment de l'action (`-` si inconnu) |
| `action` | TEXT NOT NULL | ex. `login_success`, `login_failed`, `incident_created`, `incident_status_changed`, `incident_deleted`, `export_excel`, `password_changed` |
| `target` | TEXT | id de l'incident, `me`, `incidents`… |
| `details` | TEXT | complément lisible (titre, `statut Ouvert → Résolu`, nombre d'exportés) |

Les valeurs sont stockées **telles quelles, avec accents** (« Sécurité », « Résolu »).
Les listes sont définies dans `models/incident.go` (`Categories`, `Priorities`,
`Statuses`) et exposées par `GET /api/meta` : le frontend remplit ses listes
déroulantes avec cette réponse, sans copie en JavaScript. **Le backend reste la
source de vérité** : une valeur hors liste est refusée en 400, même si le frontend
était contourné.

La date est en texte RFC 3339 UTC (`2026-12-16T13:13:41Z`) : c'est lisible, et son
ordre alphabétique est l'ordre chronologique, donc `ORDER BY created_at DESC` suffit.

## 8. Endpoints API

| Méthode | Route | Fonction | Succès |
|---|---|---|---|
| GET | `/api/incidents` | Lister (plus récents d'abord), filtres optionnels | 200 |
| GET | `/api/incidents/{id}` | Consulter | 200 |
| POST | `/api/incidents` | Créer | 201 + `Location` |
| PUT | `/api/incidents/{id}` | Modifier (remplacement complet) | 200 |
| DELETE | `/api/incidents/{id}` | Supprimer | 204 |
| PATCH | `/api/incidents/{id}/status` | Changer le statut (`{"status":"Résolu"}`) — clôture rapide | 200 |
| GET | `/api/incidents/export` | Télécharger les incidents en `.xlsx` (mêmes filtres que la liste) | 200 |
| GET | `/api/incidents/{id}/followups` | Lister le suivi d'un incident | 200 |
| POST | `/api/incidents/{id}/followups` | Ajouter un commentaire de suivi (`{"content":"..."}`) | 201 |
| GET | `/api/meta` | Listes de référence (catégories, priorités, statuts, techniciens, SLA) | 200 |
| GET | `/api/audit` | Journal d'audit (Admin/RSSI seulement) | 200 |
| POST | `/api/me/password` | Changer son mot de passe (`currentPassword`, `newPassword`) | 204 |

**Erreurs**, toujours en JSON avec le même format :

```json
{ "error": "données invalides",
  "details": { "title": "obligatoire" } }
```

| Cas | Statut |
|---|---|
| JSON illisible, id non numérique, champ obligatoire manquant, valeur hors liste | 400 |
| Id inexistant | 404 |
| Méthode non autorisée (ex. `PATCH`) | 405 + en-tête `Allow` |
| Session absente ou expirée | 401 |
| Rôle insuffisant (DSI qui tente d'écrire) | 403 |
| Trop de tentatives de connexion (bloqué 15 min) | 429 + `Retry-After` |
| Erreur inattendue (base, écriture) | 500 |

### Authentification et rôles

| Méthode | Route | Fonction | Succès |
|---|---|---|---|
| POST | `/api/login` | Ouvrir une session (`username`, `password`) | 200 + cookie `HttpOnly` |
| POST | `/api/logout` | Fermer la session | 204 |
| GET | `/api/me` | Utilisateur de la session courante | 200 |

| Rôle | Lecture | Création / modification / suppression | Export |
|---|---|---|---|
| `Admin` | oui | oui | oui |
| `RSSI` | oui | oui | oui |
| `DSI` | oui | **non (403)** | oui |

Les commentaires de suivi suivent la même règle : Admin et RSSI ajoutent, la DSI
consulte.

Toutes les routes `/api/incidents` exigent une session : sans cookie valide, elles
renvoient 401. La page d'accueil redirige vers `/login.html` sans session. Le jeton
de session est un aléa de 32 octets, stocké **haché (SHA-256)** dans la table
`sessions` : la base ne contient pas de jeton utilisable. Le cookie est `HttpOnly`
(inaccessible au JavaScript) et `SameSite=Lax` (pas d'envoi sur un POST venu d'un
autre site).

### Exemples `curl`

```bash
# lister
curl -s http://localhost:8080/api/incidents

# créer
curl -s -X POST http://localhost:8080/api/incidents \
  -H 'Content-Type: application/json' \
  -d '{"title":"Switch HS étage 2","description":"Le switch ne répond plus.","category":"Réseau","priority":"Haute","status":"Ouvert"}'

# consulter
curl -s http://localhost:8080/api/incidents/1

# modifier
curl -s -X PUT http://localhost:8080/api/incidents/1 \
  -H 'Content-Type: application/json' \
  -d '{"title":"Switch HS étage 2","description":"Switch remplacé.","category":"Réseau","priority":"Haute","status":"Résolu"}'

# supprimer
curl -s -o /dev/null -w '%{http_code}\n' -X DELETE http://localhost:8080/api/incidents/1
```

Aucun endpoint supplémentaire : les compteurs du tableau de bord sont calculés en
JavaScript à partir de `GET /api/incidents`.

### Filtres de `GET /api/incidents`

Tous les paramètres sont optionnels et combinables (ET logique) :

| Paramètre | Exemple | Règle |
|---|---|---|
| `status` | `Ouvert` | valeur de la liste fermée, sinon 400 |
| `priority` | `Haute` | valeur de la liste fermée, sinon 400 |
| `category` | `Sécurité` | valeur de la liste fermée, sinon 400 |
| `assignee` | `rssi` | incidents assignés à ce compte (liste vide si inconnu) |
| `overdue` | `1` | Haute/Critique non résolus, créés il y a plus de 60 min |
| `from` | `2026-12-16` | date incluse (AAAA-MM-JJ ou RFC 3339) |
| `to` | `2026-12-16` | date incluse ; une date seule vaut toute la journée |
| `q` | `vpn` | recherche dans le titre et la description (`LIKE`, jokers échappés) |

Les valeurs sont passées en paramètres SQL (`?`) ; seuls les fragments de requête
sont concaténés. Les jokers `%` et `_` saisis dans `q` sont échappés — un
utilisateur qui cherche `100%` n'obtient pas tous les incidents.

Limites connues : `LIKE` de SQLite n'est insensible à la casse que pour l'ASCII
(« vpn » trouve « VPN », mais « securite » ne trouve pas « Sécurité ») et les dates
seules sont interprétées dans le fuseau local du serveur.

## 9. Installation et lancement

**Prérequis** : Go **1.22 ou plus récent** et Git. Rien d'autre : pas de Node.js, pas
de Python, pas de gcc (pilote SQLite sans CGO), pas d'installation de SQLite.

```bash
git clone https://github.com/kiop6789/SecuTrack.git
cd SecuTrack/backend
go run .
```

Ouvrir ensuite **http://localhost:8080**.

- Au premier lancement, Go télécharge les dépendances (il faut un accès réseau la
  première fois), puis le serveur crée `backend/data/secutrack.db` tout seul.
- La base est vide au départ : aucune donnée fictive n'est insérée.
- Arrêt : `Ctrl+C`. Les données restent dans le fichier.

### Configuration (optionnelle)

| Variable | Défaut | Rôle |
|---|---|---|
| `PORT` | `8080` | port d'écoute HTTP |
| `DB_PATH` | `./data/secutrack.db` | fichier SQLite (relatif à `backend/`) |
| `FRONTEND_DIR` | `../frontend` | dossier des fichiers statiques |
| `ADMIN_PASSWORD` | `admin1234` | mot de passe initial du compte `admin` (rôle Admin) |
| `RSSI_PASSWORD` | `rssi1234` | mot de passe initial du compte `rssi` (rôle RSSI) |
| `DSI_PASSWORD` | `dsi12345` | mot de passe initial du compte `dsi` (rôle DSI) |

Au **premier démarrage** (table `users` vide), SecuTrack crée trois comptes :
`admin` (Admin), `rssi` (RSSI) et `dsi` (DSI). Les mots de passe ci-dessus sont des
mots de passe de démonstration : change-les via les variables d'environnement
**avant** le premier démarrage (ils ne sont lus qu'à la création des comptes), puis
supprime `backend/data/secutrack.db` si tu veux repartir de zéro.

`.env.example` documente ces variables. Le programme ne lit **pas** `.env`
automatiquement (aucune dépendance ajoutée pour ça) : exporter les variables dans le
shell, par exemple :

```bash
export PORT=9090
go run .
```

### Tests

```bash
cd backend
go test ./...      # tests du modèle et des services (base temporaire)
go vet ./...
```

Les tests couvrent : validation (obligatoires, longueurs en caractères, accents,
valeurs hors liste), normalisation, CRUD complet sur une base temporaire,
`ErrNotFound`, ordre de tri, slice vide non `nil`, persistance après
fermeture/réouverture, filtres (statut, priorité, catégorie, dates, recherche,
échappement des jokers) et authentification (création des comptes, mauvais mot de
passe, session valide, jeton inconnu, déconnexion), demandeur/assigné, suivi
(liste, ajout, ordre, incident inconnu), et migration d'une base créée dans
l'ancien schéma, horodatage de résolution (PATCH, réouverture, PUT), filtres
`assignee`/`overdue`, techniciens assignables (seuls Admin et RSSI le sont),
journal d'audit, changement de mot de passe (session courante conservée, autres
fermées) et limiteur de tentatives. Chaque test utilise `t.TempDir()` : la base
réelle n'est jamais touchée.

**Tests HTTP d'intégration** (`backend/server/router_test.go`) : ils passent par
le handler complet (routes + middlewares) via `httptest` et vérifient 401 sans
session, **403 de la DSI** sur l'écriture et l'audit, le parcours admin (création,
clôture `PATCH`, suivi, export `.xlsx`, actions d'audit) et le blocage après
5 échecs. La CI GitHub Actions rejoue `go vet`, `go test ./...`, construit
l'image Docker et démarre le conteneur pour vérifier `/login.html`.

### Docker (optionnel)

Sans Go installé, avec Docker :

```bash
docker compose up --build
# ou, sans compose :
docker build -t secutrack .
docker run -p 8080:8080 -v secutrack-data:/data secutrack
```

Le Dockerfile est multi-stage (compilation `golang:1.22-alpine`, image finale
`alpine` non-root), la base vit dans le volume `/data`, et un healthcheck
interroge `/login.html`. Le job CI `docker` construit l'image, démarre un
conteneur et vérifie que le serveur répond.

## 10. Base SQLite et persistance

- Fichier : `backend/data/secutrack.db` (chemin modifiable via `DB_PATH`), **ignoré
  par Git**.
- Au démarrage : `os.MkdirAll` crée `data/` si besoin, puis le schéma est appliqué
  avec `CREATE TABLE IF NOT EXISTS` (idempotent : un redémarrage ne modifie rien).
- Mode **WAL** et `busy_timeout(5000)` ; une seule connexion ouverte
  (`SetMaxOpenConns(1)`), car SQLite n'accepte qu'un écrivain à la fois.
- Persistance vérifiée : créer un incident, arrêter le serveur (`Ctrl+C`), le
  relancer, l'incident est toujours là. Le test `TestPersistance` automatise ce
  scénario.
- **Migrations** : au démarrage, `PRAGMA table_info` vérifie la présence des
  colonnes `requester`, `assignee` et `resolved_at` sur `incidents` et fait un
  `ALTER TABLE ADD COLUMN` si elles manquent. Une base créée par une version
  précédente est donc mise à niveau sans perdre ses incidents (test
  `TestMigrationAjouteLesColonnes`).
- **Suivis** : la table `followups` est liée à `incidents` avec
  `ON DELETE CASCADE` et le pragma `foreign_keys=1` est posé sur la connexion ;
  supprimer un incident supprime ses commentaires (vérifié : 0 suivi orphelin).
- **Résolution** : passer un incident à « Résolu » (par `PUT` ou par `PATCH`)
  renseigne `resolved_at` ; le rouvrir l'efface. C'est cette date qui alimente le
  MTTR, jamais une valeur calculée côté navigateur à partir de la mémoire.

## 11. Organisation GitHub

**Projet individuel** : Issues, PR et fusions sont mon travail ; les descriptions de
PR contiennent une **auto-revue** (checklist). Aucune autre personne n'est créditée.

### Branches

| Branche | Rôle | Fusion |
|---|---|---|
| `main` | état stable, toujours lançable | — |
| `back` | modèle, base SQLite, API REST | PR #6 → `main` |
| `front` | interface (créée depuis `main` après la fusion du back) | PR #7 → `main` |
| `tests` | tests Go, correctif de validation, dépendance Go 1.22, CI | PR #8 → `main` |
| `docs` | README, journal IA, `.env.example` | PR #9 → `main` |
| `feat/filtres-timer` | filtres, compte à rebours SLA, tableau de bord enrichi | PR #13 → `main` |
| `feat/auth` | connexion, sessions, rôles Admin / RSSI / DSI | PR #14 → `main` |
| `feat/export-xlsx` | export Excel (.xlsx) + nouvelles captures | PR #15 → `main` |
| `feat/ticket-suivi` | demandeur, technicien assigné, suivi horodaté (façon GLPI) | PR #17 → `main` |
| `feat/mttr-resolve` | MTTR, horodatage de résolution, clôture rapide (PATCH) | PR #19 → `main` |
| `feat/meta-quickfilters` | `/api/meta`, techniciens liés aux comptes, raccourcis de filtres | PR #21 → `main` |
| `feat/audit-security` | journal d'audit, anti-force brute, changement de mot de passe | PR #23 → `main` |
| `feat/devops-docker` | tests HTTP d'intégration, Dockerfile, compose, captures finales | PR #25 → `main` |

### Issues

| # | Sujet | Fermée par |
|---|---|---|
| #1 | modèle de données Incident + initialisation SQLite | PR #6 |
| #2 | API REST CRUD `/api/incidents` + validation | PR #6 |
| #3 | interface frontend (tableau de bord, liste, formulaire, badges) | PR #7 |
| #4 | intégration frontend ↔ API (fetch, XSS) | PR #7 |
| #5 | documentation complète + `.env.example` + captures | PR #9 |
| #10 | filtres, compte à rebours SLA, tableau de bord enrichi | PR #13 |
| #11 | authentification et rôles Admin / RSSI / DSI | PR #14 |
| #12 | export Excel et captures supplémentaires | PR #15 |
| #16 | demandeur, technicien assigné, suivi des incidents (façon GLPI) | PR #17 |
| #18 | MTTR et clôture rapide des incidents (PATCH /status) | PR #19 |
| #20 | `/api/meta`, techniciens liés aux comptes, raccourcis de filtrage | PR #21 |
| #22 | journal d'audit, protection force brute, changement de mot de passe | PR #23 |
| #24 | tests HTTP d'intégration et Docker | PR #25 |

### Commits (conventionnels)

```text
chore: initialiser le dépôt avec README et .gitignore
feat: initialiser la base SQLite et son schéma au démarrage
feat: ajouter le modèle Incident et ses règles de validation
feat: exposer l'API REST CRUD des incidents avec validation et erreurs JSON
feat: interface frontend (tableau de bord, liste, formulaire, badges)
docs: ajouter le logo PNG et les captures d'écran
fix: refuser un titre ou une description composés uniquement d'espaces
test: ajouter les tests du modèle et des services (base temporaire)
chore: cibler Go 1.22 avec modernc.org/sqlite v1.35.0
ci: ajouter un workflow GitHub Actions (go vet + go test)
feat: filtres serveur, compte à rebours SLA et tableau de bord enrichi
feat: authentification, sessions et rôles Admin/RSSI/DSI
feat: export Excel (.xlsx) et bouton d'export
feat: demandeur, technicien assigné et suivi horodaté des incidents
feat: MTTR et clôture rapide des incidents (PATCH /status)
feat: /api/meta, techniciens liés aux comptes et raccourcis de filtrage
feat: journal d'audit, anti-force brute et changement de mot de passe
test: tests HTTP d'intégration (httptest) et routeur extrait dans server/
build: Dockerfile multi-stage, docker-compose et job CI Docker
docs: documenter les filtres et le compte à rebours
docs: documenter la connexion, les rôles et les mots de passe initiaux
```

## 12. Utilisation de l'IA

L'IA réellement utilisée est un assistant de code (modèle DeepSeek) dans
**DeepSeek Harness**, pas Claude. Le détail complet (prompts, décisions, erreurs)
est dans [`JOURNAL_IA.md`](JOURNAL_IA.md) ; voici l'essentiel.

**Prompts utiles**

1. Le cahier des charges initial (rôle d'encadrant technique, stack imposée,
   barème, consigne « ne génère pas tout le projet en une réponse ») — il a cadré
   la démarche : une étape à la fois, une question de conception par étape, un
   test réel avant de continuer.
2. « Les plus récents d'abord (ORDER BY date DESC), afin de consulter immédiatement
   les incidents les plus récents et de faciliter le suivi des événements en cours. »
   — décision de tri appliquée dans `services.List`.
3. « a) — Le serveur doit créer automatiquement le fichier secutrack.db et la table
   incidents au premier démarrage afin de garantir une initialisation autonome et
   un démarrage sans intervention manuelle. » — décision d'initialisation autonome
   (schéma idempotent).

**Suggestions retenues** : découpage en couches (`handlers` / `services` /
`models`), `make([]models.Incident, 0)` pour un JSON `[]` et non `null`, 405 JSON
maison, `created_at` en texte RFC 3339, SQL paramétré partout, échappement via
`textContent`.

**Suggestions rejetées** : installer Go via Chocolatey (l'environnement était déjà
prêt), créer la base à la main, garder `modernc.org/sqlite` v1.63 qui exigeait
Go 1.26 (rétrogradé en v1.35.0 pour rester compatible Go 1.22), ajouter un
endpoint `/api/stats` (interdit par l'énoncé initial), charger `.env` via une
dépendance supplémentaire.

## 13. Difficulté rencontrée avec l'IA et résolution

**La validation n'était pas autonome.** L'IA avait écrit `Validate()` avec un test
`in.Title == ""`, en comptant sur l'appel préalable à `Normalize()` (fait par le
handler) pour retirer les espaces. L'API refusait donc bien un titre vide, mais
`Validate()` appelée directement l'acceptait : un futur appelant aurait pu insérer
un titre fait d'espaces en base.

Je l'ai identifié en lançant les tests : le cas `titre espaces` a échoué
(`Validate() = nil, attendu une erreur sur "title"`). Correction : `Validate()`
teste désormais `strings.TrimSpace(in.Title) == ""` (sans modifier la valeur), et
le test reste comme garde-fou — commit
`fix: refuser un titre ou une description composés uniquement d'espaces`.

Deux autres erreurs corrigées avant publication, détaillées dans le journal :

- un diagnostic d'environnement faux (l'IA avait supposé Windows sans Go ; la
  machine réelle était sous Arch Linux avec Go 1.27 — vérification refaite avant
  toute installation) ;
- une règle CSS (`.modal-small { display: flex }`) qui écrasait le `display:none`
  natif de `<dialog>` et affichait la confirmation de suppression en permanence —
  repéré sur une capture d'écran, corrigé avec `.modal-small[open]`.

## 14. Captures d'écran

Tableau de bord et liste :

![Tableau de bord et liste des incidents](assets/screenshot-1.png)

Formulaire de création :

![Formulaire de création d'un incident](assets/screenshot-2.png)

Page de connexion :

![Page de connexion](assets/screenshot-3.png)

Vue **DSI** : consultation et export seulement, les boutons d'écriture sont masqués
(l'API refuse aussi l'écriture avec un 403) :

![Vue DSI en lecture seule](assets/screenshot-4.png)

Suivi horodaté d'un incident (commentaires, auteur, date) :

![Suivi d'un incident](assets/screenshot-5.png)

Journal d'audit (réservé à Admin et RSSI) :

![Journal d'audit](assets/screenshot-6.png)

Les captures montrent un jeu d'exemples créé pour les besoins de la démonstration :
l'application démarre, elle, avec une base vide.

## 15. Limites et améliorations possibles

Cette application a été développée seule, en temps limité. Ses limites, assumées :

- **Authentification** : trois comptes fixes créés au premier démarrage, pas
  d'interface de gestion des utilisateurs ; le changement de mot de passe est
  disponible. Le blocage après 5 échecs (15 min) est **en mémoire** : il retombe
  au redémarrage et n'est pas partagé entre plusieurs instances. Pas de double
  authentification. Le cookie n'est pas marqué `Secure` (serveur local en HTTP) ;
  en production, il faudrait un reverse proxy HTTPS.
- **Le demandeur reste du texte libre** : il n'est pas relié à un compte (pas de
  notification, pas de file d'attente par technicien, pas d'historique des
  réaffectations). Le technicien assigné, lui, est choisi parmi les comptes
  Admin/RSSI ; une valeur textuelle saisie avant cette évolution n'est plus
  proposée à l'édition. Pas d'inventaire du parc ni de base de connaissances non
  plus (écarts assumés avec GLPI).
- **MTTR** : moyenne simple, non pondérée par la priorité ; les incidents résolus
  avant l'ajout de `resolved_at` ne sont pas comptés (pas de valeur inventée).
- **Journal d'audit** : il trace les actions sensibles mais pas les lectures
  (`GET`) ; il n'est ni exportable ni purgé automatiquement.
- **Pas de chiffrement** : ni HTTPS, ni chiffrement de la base.
- **`PUT` remplace tous les champs** (pas de mise à jour partielle `PATCH`).
- **Pas de pagination** : la liste charge tous les incidents (recherche et filtres
  sont, eux, disponibles) ; à ajouter au-delà de quelques centaines d'incidents.
- **Frontend** : sur mobile, le tableau défile horizontalement (l'en-tête et le
  tableau de bord s'adaptent, pas les colonnes).
- **`.env` non chargé automatiquement** : les variables sont lues dans
  l'environnement.
- **Tests** : le modèle, les services et les parcours HTTP (intégration
  `httptest`) sont couverts ; l'interface JavaScript n'a pas de tests
  automatiques (vérifiée manuellement via `curl` et le protocole de débogage
  Chromium).
- **SQLite** : un seul écrivain à la fois — suffisant pour une équipe IT, pas pour une
  forte concurrence.

Améliorations possibles, par ordre d'intérêt : journal d'audit, gestion des comptes
depuis l'interface (création, changement de mot de passe), tests automatiques des
handlers (`httptest`), pagination de la liste, `PATCH` partiel, graphiques
supplémentaires sur le tableau de bord.
