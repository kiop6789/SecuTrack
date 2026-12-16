<p align="center">
  <img src="assets/logo.png" alt="Logo SecuTrack" width="110">
</p>

<h1 align="center">SecuTrack</h1>

<p align="center"><strong>Application web de suivi des incidents informatiques d'une équipe IT</strong><br>
Go · SQLite · HTML/CSS/JS — projet DevOps individuel</p>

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

## 5. Technologies

| Couche | Choix | Pourquoi |
|---|---|---|
| Backend | Go (`net/http`, `encoding/json`, `database/sql`) | stack imposée, binaire unique, pas de framework |
| Routage | `http.ServeMux` de Go 1.22+ | motifs `GET /api/incidents/{id}` : aucun routeur externe |
| Base | SQLite via `modernc.org/sqlite` v1.35.0 | **pur Go, sans CGO** : pas de gcc, pas d'utilitaire `sqlite3` à installer |
| Frontend | HTML5, CSS3, JavaScript natif | aucun framework, aucune étape de build |
| Version | Go **1.22 minimum** | exigé par les motifs du `ServeMux` ; testé avec Go 1.27.4 |
| CI | GitHub Actions | `go vet` + `go test` à chaque PR |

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
│   ├── screenshot-1.png         capture : tableau de bord + liste
│   └── screenshot-2.png         capture : formulaire de création
├── backend/
│   ├── main.go                  point d'entrée : config, routes, serveur HTTP, logs
│   ├── go.mod / go.sum          module Go et versions verrouillées
│   ├── models/incident.go       struct Incident, listes fermées, validation
│   ├── database/database.go     ouverture SQLite, schéma idempotent, WAL
│   ├── services/incident.go     les 5 opérations SQL paramétrées
│   ├── handlers/incident.go     HTTP ↔ services : JSON, statuts, erreurs
│   ├── services/incident_test.go  tests CRUD sur base temporaire
│   └── data/                    base locale (ignorée par Git, créée au 1er lancement)
├── frontend/
│   ├── index.html               page unique : tableau de bord, liste, modales
│   ├── css/style.css            thème sombre, badges, responsive
│   ├── js/app.js                fetch, rendu DOM sécurisé, validation affichée
│   └── img/logo.svg             logo vectoriel (source du PNG)
├── .github/workflows/ci.yml     CI : go vet + go test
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
| `created_at` | TEXT NOT NULL | date UTC RFC 3339, générée par le serveur |

Les valeurs sont stockées **telles quelles, avec accents** (« Sécurité », « Résolu »).
Les listes sont définies dans `models/incident.go` (`Categories`, `Priorities`,
`Statuses`) et reprises à l'identique dans `frontend/js/app.js` pour remplir les
listes déroulantes. **Le backend reste la source de vérité** : une valeur hors liste
est refusée en 400, même si le frontend était contourné.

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
| Erreur inattendue (base, écriture) | 500 |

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
fermeture/réouverture. Chaque test utilise `t.TempDir()` : la base réelle n'est
jamais touchée. La CI GitHub Actions rejoue `go vet` + `go test` à chaque PR.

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

### Issues

| # | Sujet | Fermée par |
|---|---|---|
| #1 | modèle de données Incident + initialisation SQLite | PR #6 |
| #2 | API REST CRUD `/api/incidents` + validation | PR #6 |
| #3 | interface frontend (tableau de bord, liste, formulaire, badges) | PR #7 |
| #4 | intégration frontend ↔ API (fetch, XSS) | PR #7 |
| #5 | documentation complète + `.env.example` + captures | PR #9 |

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
```

## 12. Utilisation de l'IA

L'outil réellement utilisé est un assistant de code (modèle DeepSeek) dans
**DeepSeek Harness**, pas Claude. Le détail complet est dans
[`JOURNAL_IA.md`](JOURNAL_IA.md) ; le README en reprend l'essentiel.

**Prompts utiles**

1. Le cahier des charges initial (rôle d'encadrant, stack imposée, barème, consigne
   « ne génère pas tout le projet en une réponse ») — il a cadré toute la démarche :
   étapes courtes, une question de conception par étape, test avant de continuer.
2. « Les plus récents d'abord (ORDER BY date DESC), afin de consulter immédiatement
   les incidents les plus récents et de faciliter le suivi des événements en cours. »
   — décision de tri appliquée dans `List`.
3. « a) — Le serveur doit créer automatiquement le fichier secutrack.db et la table
   incidents au premier démarrage afin de garantir une initialisation autonome et un
   démarrage sans intervention manuelle. » — décision d'initialisation autonome.

**Retenu** : découpage en couches, `make(..., 0)` pour un JSON `[]` et non `null`,
405 JSON maison, `created_at` en texte RFC 3339, SQL paramétré partout, échappement
`textContent`.

**Rejeté** : installer Go via Chocolatey (l'environnement était déjà prêt) ; créer la
base à la main ; garder le pilote SQLite v1.63 qui exigeait Go 1.26 (rétrogradé en
v1.35.0 pour rester compatible Go 1.22) ; ajouter un endpoint `/api/stats` (interdit
par l'énoncé) ; charger `.env` via une dépendance supplémentaire.

## 13. Difficulté rencontrée avec l'IA et résolution

**La validation n'était pas autonome.** L'IA avait écrit `Validate()` en testant
`in.Title == ""`, en comptant sur un appel préalable à `Normalize()` (fait par le
handler) pour retirer les espaces. L'API refusait donc bien un titre composé
d'espaces, mais `Validate()` appelée directement l'acceptait : n'importe quel autre
appelant aurait pu insérer un titre vide en base.

Je l'ai identifié en lançant les tests : `titre espaces` a échoué
(`Validate() = nil, attendu une erreur sur "title"`). Correction : `Validate()`
teste désormais `strings.TrimSpace(in.Title) == ""` (sans modifier la valeur), et le
test reste comme garde-fou. Commit `fix: refuser un titre ou une description
composés uniquement d'espaces` (PR #8).

Autre difficulté, corrigée avant toute publication : une règle CSS
(`.modal-small { display: flex }`) écrasait le `display:none` natif de `<dialog>`, ce
qui affichait en permanence la fenêtre de confirmation de suppression. Repéré sur la
capture d'écran, corrigé avec `.modal-small[open]`.

## 14. Captures d'écran

Tableau de bord et liste :

![Tableau de bord et liste des incidents](assets/screenshot-1.png)

Formulaire de création :

![Formulaire de création d'un incident](assets/screenshot-2.png)

Les captures montrent un jeu d'exemples créé pour les besoins de la démonstration :
l'application démarre, elle, avec une base vide.

## 15. Limites et améliorations possibles

Cette application a été développée seule, en temps limité. Ses limites, assumées :

- **Pas d'authentification** : toute personne qui atteint le serveur peut lire et
  modifier les incidents. Elle est prévue pour un usage local / réseau de confiance.
- **Pas de journal d'audit** : aucune trace de qui a modifié quoi.
- **Pas de chiffrement** : ni HTTPS, ni chiffrement de la base.
- **`PUT` remplace tous les champs** (pas de mise à jour partielle `PATCH`).
- **Listes fermées dupliquées** entre le backend et le frontend : cohérentes
  aujourd'hui, mais à générer depuis une seule source serait plus sûr.
- **Pas de pagination, recherche ni filtre** : inutile pour une petite équipe, à
  ajouter au-delà de quelques centaines d'incidents.
- **Frontend** : sur mobile, le tableau défile horizontalement (l'en-tête et le
  tableau de bord s'adaptent, pas les colonnes).
- **`.env` non chargé automatiquement** : les variables sont lues dans
  l'environnement.
- **Tests** : le modèle et les services sont couverts ; les handlers HTTP sont
  vérifiés manuellement (`curl` + navigateur), pas par des tests automatiques.
- **SQLite** : un seul écrivain à la fois — suffisant pour une équipe IT, pas pour une
  forte concurrence.

Améliorations possibles, par ordre d'intérêt : authentification et rôles, journal
d'audit, migration du schéma versionnée, tests des handlers (`httptest`), pagination
et filtres, `PATCH`, export CSV.
