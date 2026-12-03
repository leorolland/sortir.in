# Promenades — tracés sur la carte (rapport de faisabilité, octobre 2026)

Objectif : afficher les tracés de promenade/randonnée directement en overlay sur
la carte (lignes GeoJSON, pas des pins), pour répondre au manque d'événements en
campagne.

Exigence produit confirmée : les paths sont affichés **directement sur la map**,
pas des pins. La géométrie est le produit, les métadonnées le bonus.

## TL;DR

Faisable, mais pas avec Komoot ni Strava (CGU). Les sources légales qui
fournissent vraiment des tracés en France : OpenStreetMap (extract national sur
data.gouv), PDIPR des départements, DATAtourisme (fiches, peu de géométries) et
instances publiques Geotrek. Le vrai chantier n'est pas la collecte, c'est le
modèle de données : une promenade n'est pas un event daté.

## Le point bloquant à trancher d'abord

Le modèle actuel est fait pour des events : `Event` a `Begin`/`End`
obligatoires, `IsValid` rejette ce qui a fini ou dépasse 15 jours, les fenêtres
Aujourd'hui/Demain/Cette semaine structurent toute l'UI (ADR 0001/0003). Une
promenade est un objet permanent, sans date.

1. **Forcer des events** : hack, casserait les fenêtres de dates et le cron de
   purge. À écarter.
2. **Nouvelle entité `Route`** (recommandé) : table séparée, jamais purgée,
   rendue dans une couche dédiée. Décision à consigner dans un ADR.

L'interface `application.Collector` (dates + `CollectLocation` par ville) ne
colle pas ; prévoir un `RouteCollector` parallèle, rafraîchi par cron
hebdomadaire plutôt que via `cmd/populate`.

## Rendu en overlay (exigence : pas de pins)

Principe MapLibre : une source GeoJSON de `LineString`, une couche `line` au
dessus du fond de carte, sous les events existants. Clic sur une ligne → popup
avec nom, distance, durée (mécanisme `queryRenderedFeatures` déjà utilisé dans
`MapView.svelte` sur `event_points`). Zéro pin, zéro SVG.

- `MapView.svelte` utilise déjà le composant `GeoJSON` de svelte-maplibre
  nourri par `pinsToGeoJSON` ; on branche une deuxième instance avec des lignes.
- **Requête par bbox** : `GET /api/routes?bbox=...` renvoie la
  FeatureCollection des tracés intersectant la fenêtre visible, comme
  `/api/pins`. Géométries simplifiées à l'ingestion (Douglas-Peucker,
  ~200-500 points par tracé, quelques Ko par ligne).
- **LOD par zoom** : zoom faible = seules les nationales/régionales OSM
  (`nwn`/`rwn`) ; les PR locaux (`lwn`) apparaissent au zoom moyen. Deux
  géométries stockées (simplifiée/détaillée) ou seuil côté serveur selon zoom.
- **Si le volume explose** (France entière à zoom faible) : vector tiles en
  PMTiles générés avec tippecanoe, servis en statique, consommés nativement par
  MapLibre. Phase 2, pas le prototype.
- **Fond de carte** : Plan IGN (tuiles WMTS gratuites) qui dessine déjà les
  chemins physiques en campagne, overlay OSM par-dessus pour les tracés
  cliquables nommés.

Stockage : collection PocketBase `routes` (name, kind, source, loc de départ,
geometry GeoJSON simplifié, distance, durée, difficulté, description, image,
bbox min/max pour le filtrage SQL). Volumétrie après simplification : quelques
Ko par itinéraire, de quelques milliers à quelques dizaines de milliers
d'objets pour la France, raisonnable en SQLite.

## Vue d'ensemble des sources

| Source | Accès | Tracés ? | France | Verdict |
|---|---|---|---|---|
| **OSM / Overpass** | API publique sans clé | Lignes complètes | Tout, balisé GR/PR | ★★★ |
| **Extract national OSM randonnée** (data.gouv) | WFS/WMS + téléchargement, quotidien | Lignes complètes | France métropolitaine | ★★★ |
| **Geotrek (instances publiques)** | API v2 REST/GeoJSON | Lignes complètes + fiches riches | Parcs/départements adhérents | ★★ |
| **PDIPR (départements, data.gouv)** | Téléchargement, formats hétérogènes | Lignes massives | Départements publishers (denses en campagne) | ★★ (phase 2) |
| **DATAtourisme `/tour`** | API clé gratuite / ES explorateur | Surtout des points | 10 000+ itinéraires pédestres | ★ (déclassé sans pins) |
| **IGN BD TOPO** (itineraire_autre) | Téléchargement Géoplateforme | Lignes partielles (zones TOP25) | Partiel | Complément / basemap Plan IGN |
| **Komoot** | Pas d'API publique (B2B partenaires) | — | — | ✗ |
| **Strava** | API v3 + OAuth | — | — | ✗ (CGU) |
| **FFRandonnée / GR** | Licence contractuelle | — | — | ✗ (droit d'auteur) |
| **Cirkwi** | Flux sous licence payante | — | 350+ flux connectés | ✗ (partenaire) |
| **Outdooractive** | API projet partenaire | — | — | ✗ (pas un dump ouvert) |
| **AllTrails, Visorando, Wikiloc, HiiKER** | Pas d'API, scraping interdit | — | — | ✗ |
| **Waymarked Trails / TrailSplits** | APIs non officielles | Lignes OSM | — | Démo seulement |

## Fiches détaillées

### 1. Komoot — rejeté

Pas d'API publique (confirmé par leur support) ; l'API officielle est réservée
aux partenaires B2B (Garmin, Suunto, Bosch, Wahoo) via OAuth2 sur
`external-api.komoot.de`. L'API interne `v007` utilisée par les scrapers donne
les tours d'un utilisateur identifié, pas de recherche géographique des tours
publics ; captchas et 403 déjà constatés par les projets open source. Scrapper
va contre leurs CGU et le contenu appartient à Komoot et aux créateurs.

### 2. Strava — rejeté contractuellement

API v3 bien documentée mais incompatible avec sortir.in :

- `segments/explore` : max 10 segments par bbox ; les routes de l'API ne sont
  que celles de l'athlète authentifié.
- API Policy : interdiction d'accumuler les données dans une base (index
  persistant), cache max 7 jours, interdiction d'afficher les données à des
  tiers. Sortir.in stocke en SQLite et sert tout le monde : exactement ce qui
  est interdit.

### 3. FFRandonnée / GR — interdit en direct

La FFRandonnée revendique le droit d'auteur sur ses itinéraires (jurisprudence
Cass. civ. 1, 30 juin 1998, 96-15.151), des marques (GR®, GR® de Pays) et les
droits sur sa base. GPX (Ma Rando, GR@ccess payant) pour usage privé. Toute
reproduction demande un contrat de licence. Par contre, le chemin physique d'un
GR est cartographié dans OpenStreetMap sous ODbL : on affiche le tracé depuis
OSM, sans brander "GR®" ni reprendre leurs descriptifs.

### 4. OpenStreetMap via Overpass — la base (mesures réelles)

- Creuse rurale (bbox 45.9,1.7 → 46.3,2.3, ~1350 km²) : **11 relations** de
  randonnée (`lwn`+`rwn`+`nwn`).
- Périgord touristique (bbox autour de Sarlat, ~300 km²) : **16 relations**.
- Payload `out geom` sur les seules nationales/régionales de la bbox Creuse :
  **2,7 Mo pour 9 relations** → simplification obligatoire à l'ingestion.

Requête type (User-Agent obligatoire, sinon 406) :

```
[out:json][timeout:60];
rel["route"="hiking"]["network"~"^(lwn|rwn|nwn)$"]({{bbox}});
out geom;
```

Attributs utiles : `name`, `ref` (GR34...), `osmc:symbol`, `description`,
`website`, `distance`, `symbol`. Licence ODbL : attribution obligatoire
("© les contributeurs d'OpenStreetMap"), partage à l'identique si
rediffusion du dataset brut.

Limite : en campagne profonde, OSM n'a pas tant d'itinéraires nommés (11 dans
la bbox Creuse). Les chemins physiques (`highway=path/track`) sont très denses
partout mais sans fiche ni nom.

### 5. Extract national data.gouv — le pivot technique recommandé

Jeu de données **"Itinéraires de randonnée dans OpenStreetMap"** : extrait
quotidien de tous les itinéraires de randonnée OSM de France métropolitaine,
exposé en WFS/WMS + téléchargement, sous ODbL. Un job quotidien delta-sync cet
extract et on a le réseau balisé national à jour, sans piloter Overpass
soi-même.

### 6. PDIPR (départements) — dense en campagne, hétérogène

Chaque département doit maintenir son Plan Départemental des Itinéraires de
Promenades et de Randonnée (art. L361-1 Code de l'environnement) ; beaucoup le
publient en open data (Doubs, Ain, Calvados GPKG, Hauts-de-Seine, Haute-Savoie
GR/GRP/Itinéraires de Pays, Loire-Atlantique JSON ~11 Mo...). Source la plus
dense pour la campagne. Contraintes : pas d'API nationale, ~100 jeux
hétérogènes (GeoJSON/CSV/SHP/GPKG, souvent Lambert-93), normalisation WGS84,
dédoublonnage, fraîcheur variable. Phase 2.

### 7. DATAtourisme — déclassé sans pins, reste un très bon fond de fiches

Déjà branché dans le repo (`pkg/infrastructure/collector/datatourisme.go`,
endpoint ES anonyme de l'explorateur public). Ontologie : `dt:Tour` avec
`dt:WalkingTour`. Test live : **10 000+ WalkingTour** (cap pagination), nom FR,
description, thèmes (Pédestre, Randonnée), géopoint, commune/département INSEE.
Géométries (`schema:line`, `polygon`, `box`) prévues par l'ontologie mais
rarement présentes sur les fiches vues. Licence Ouverte 2.0. Nouvelle API REST
officielle avec clé gratuite : `api.datatourisme.fr`, endpoint `GET /tour`.
Sans pins, cette source ne contribue presque rien en l'état.

### 8. Geotrek — meilleurs contenus, périmètre inégal

Outil open source (Parc national des Écrins) utilisé par beaucoup de parcs et
départements ; beaucoup d'instances exposent une **API v2 publique** :
`/api/v2/trek?format=geojson` avec tracé, GPX/KML, difficulté, durée, dénivelé,
photos, filtres bbox/pratiques. Instances testées (HTTP 200) : Haut-Jura
(`randoadmin.parc-haut-jura.fr/api/v2/`), Port-Cros
(`geotrek-admin.portcros-parcnational.fr/api/v2/`), Chemins des Parcs (HdF).
L'instance Écrins exige une auth HTTP. Il existe aussi un schéma national
"Itinéraires de randonnées" sur schema.data.gouv.fr (PnX-SI/schema_randonnee)
que de nombreux producteurs publient : on peut chercher les jeux conformes sur
data.gouv et les ingérer de façon uniforme.

### 9. IGN — complément, pas source d'itinéraires

BD TOPO couche "itineraire_autre" (itinéraires balisés/entretenus, parfois
PDIPR), téléchargement gratuit sur la Géoplateforme (data.geopf.fr), couverture
liée aux zones TOP25. Vrai apport : le fond de carte **Plan IGN** en tuiles
WMTS gratuites comme basemap de randonnée dans MapLibre. À noter : Géoportail
fusionne dans cartes.gouv.fr (2026).

### 10. Bonus non officiels

API de Waymarked Trails (GPX par relation :
`/api/v1/details/relation/{id}/gpx`) et TrailSplits (API bbox sur les
relations OSM) existent mais non documentées/non contractuelles. Pas pour la
fondation, éventuellement un raccourci de démo.

## Liens pour explorer les données en ligne

### Explorer les tracés sur une carte

- **Waymarked Trails** : https://hiking.waymarkedtrails.org/ — tous les
  itinéraires OSM sur carte interactive, clic sur une ligne → fiche. C'est
  l'overlay cible.
- **Overpass Turbo** : https://overpass-turbo.eu/ — requête ci-dessus,
  `network` limité à `^(nwn|rwn)$` pour GR/régionales seulement.

### Données téléchargeables / requêtables

- Extract national OSM randonnée :
  https://www.data.gouv.fr/datasets/itineraires-de-randonnee-dans-openstreetmap
- GRs de France (visualisation Opendatasoft, provenance à vérifier) :
  https://data.smartidf.services/explore/dataset/grs-de-france/
- Schéma national itinéraires de randonnées :
  https://schema.data.gouv.fr/PnX-SI/schema_randonnee/latest.html
- Recherche PDIPR : https://www.data.gouv.fr/fr/search/?q=pdipr
  - Loire-Atlantique (~11 Mo de polylignes) :
    https://www.data.gouv.fr/datasets/plan-departemental-des-itineraires-de-promenade-et-de-randonnee-pdipr-en-loire-atlantique
  - Haute-Savoie (GR+GRP+Pays) :
    https://www.data.gouv.fr/datasets/itineraires-pdipr-sentiers-de-randonnee-de-la-haute-savoie-2023-2
- BD TOPO (couche itinéraires balisés) :
  https://data.geopf.fr/telechargement
- Fond de carte Plan IGN : https://cartes.gouv.fr

### Fiches randonnées avec tracés (Geotrek)

- Haut-Jura : https://randoadmin.parc-haut-jura.fr/api/v2/trek/?page_size=5
  (ajouter `&format=geojson` pour les tracés)
- Port-Cros : https://geotrek-admin.portcros-parcnational.fr/api/v2/trek/?page_size=5
- Chemins des Parcs (HdF) : https://www.cheminsdesparcs.fr/
- Documentation : https://geotrek.readthedocs.io/

### DATAtourisme

- Explorateur (facette type "Itinéraire pédestre") : https://explore.datatourisme.fr/
- Doc API officielle (`/tour`) : https://api.datatourisme.fr/v1/docs

## Plan proposé

1. **Prototype OSM** : `RouteCollector` Overpass sur une zone test
   (Creuse/Périgord), table `routes`, couche de lignes sur la map, ADR.
2. **Extract national OSM** à la place d'Overpass en direct.
3. **Geotrek + jeux conformes au schéma data.gouv**, puis PDIPR.
4. Phase 2 rendu : PMTiles si la France entière à zoom faible devient lourde.

Komoot et Strava sont des morts définitives pour raisons de CGU, plus que de
technique.
