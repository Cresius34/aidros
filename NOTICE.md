# Notices

## Ascendance

Ce dépôt est un **fork** de
[**nathaninline/ajean**](https://github.com/nathaninline/ajean), le projet
d'origine — la source des versions publiées sous ce nom-là. Le nom `ajean` de
l'amont est cité ici **en tant que nom de l'amont**, pas en tant que nom de ce
produit : depuis le 21/11, **ce produit s'appelle Aidros**.

Le 20/11, l'amont a réécrit son historique et publié une lignée `v1.0.x` sans
ancêtre commun avec la nôtre (mesuré : `git merge-base` ne rend **rien**). Nos
modifications vivent donc sur notre propre sol, `aidros`, et l'amont a annoncé
qu'il **migrait nos données** depuis l'ancien AJEAN 0.x. Cette page décrit le
nôtre.

## Ce que ce fork ajoute à l'amont

Huit fronts, tous dans notre code, aucun dans le leur :

| Front | Ce qui est ajouté |
| --- | --- |
| **Moteur MoE Strata** | `backend_moe_strata.go`, `backend_moe_windows/_linux/_other.go`, `moe_probe.go` (route `/api/moe`), catalogue de modèles **lu dans le moteur** plutôt que recopié à la main |
| **Mémoire sémantique EmbeddingGemma 2** | `mem_embeddings.go`, `mem_embedding_backend/_media/_settings/_transformers.go`, `embedding_server.py` — un moteur d'embeddings local, sur carte AMD |
| **Pont Aidros↔Aidros** | `parallel_bridge.go`, `parallel_peer.go`, `parallel_bridge_agent/_control/_files/_pilot.go` — deux instances d'un même réseau local se parlent, chacune garde sa mémoire ; protocole `X-Aidros-*` |
| **Cluster : registre, ordonnanceur, baux** | `cluster_registre.go`, `cluster_allocation*.go`, `cluster_bail*.go`, `cluster_battement*.go`, `cluster_job_magasin.go`, `cluster_regime.go`, `cluster_vram_moteur.go`, `cluster_vue_materielle.go` (neuf routes, relues dans `web_server.go:197-205` : `/api/cluster/node`, `/storage`, `/operations`, `/registry`, `/agent`, `/allocation`, `/leases`, `/jobs`, `/rapport`) — une tâche demande de la VRAM, est placée sur une machine mesurée, **réservée** par un bail à échéance ; chaque relevé porte **le nom de l'outil qui l'a pris**. Le contrat du protocole vit dans `internal/cluster/contracts.go` |
| **Déduplication des appels d'outils** | `repeat_exempt.go`, tests `llm_dedup_*` |
| **Outillage d'installation Windows** | `tools/patch-canal/` — poseur, points de retour, pose du moteur sur carte AMD |
| **Réglage du seuil de compactage** | `COMPACT_FRAC` (pourcentage) + marge de sécurité |
| **Ascendance assumée** | ce fichier, entête `LICENSE`, README FR/EN, `RELEASE_NOTES.md` |

## Ce qui est embarqué, et ce qui ne l'est pas

Écrit parce que la différence était régulièrement floue. Mesuré dans le dépôt le
21/11, et non d'après les intentions :

- **Embarqué** : moteur MoE Strata, moteur d'embeddings local, pont entre
  instances, pilotage à distance du voisin (presets, mode), mémoire par projet,
  trackers, applications, tâches planifiées, MCP, point d'accès compatible
  OpenAI.
- **Retiré de l'interface, gardé comme matière première** : la carte **AJEAN
  LINK** (masquée le 21/11). Le relais `ajean.link` appartient à l'opérateur de
  l'amont et garde son nom ; il n'est pas à nous.
- **Absent du dépôt** : **ComfyUI** — mesuré à **0 occurrence dans le code**
  (`.go`, `.js`, `.html`, `.ps1`, `.py`, `.json`), aucun dossier, aucun script.
  La génération d'images est **une fonction envisagée, pas une fonction
  livrée**. Le dépôt supprime explicitement le générateur d'images de la
  configuration du moteur (`delete(out, "images")` dans
  `backend_moe_strata.go:292`). Un prototype mesuré, hors dépôt, existe.
- **Absent aussi** : `/api/secrets` et `/api/images` (mesuré à 0 occurrence) —
  un coffre à secrets et une sauvegarde sont les deux trous nommés à combler.

## Ce que Windows et macOS affichent de nous

Le nom, plus un changelog. La règle est posée et gardée par un test
(`logo_marque_test.go`, qui lit le fichier **généré** `ui/index.html`, pas sa
source) : ce que l'explorateur Windows, la barre de menus macOS et le raccourci
affichent **portent un nom** — `Aidros`. Le détail chiffré est dans
[RELEASE_NOTES.md](RELEASE_NOTES.md).

## Deux millésimes, deux sens

Un **preset** nomme le millésime de moteur qu'il **demande** ; le **moteur posé
à côté de l'exécutable** déclare celui qui **est là** (dans son `engine/BUILD.json`).
Depuis le 21/11, un désaccord **avertit et s'affiche** (pastille verte ou rouge
sur la ligne du preset, avis nommé dans l'interface) au lieu de **refuser** le
démarrage : un preset rouge **démarre quand même**. Un seul exécutable peut donc
servir plusieurs millésimes de moteur — changer le moteur d'une machine voisine
ne coûte plus de recompilation. L'installeur, lui, épingle toujours.

## Modèles

Les modèles téléchargés par le programme sont distribués sous leurs propres
licences (voir la page du modèle concerné sur Hugging Face) ; leur utilisation
est régie par les conditions du modèle, pas par la licence d'Aidros.

## Dépendances

Aidros s'appuie sur les composants suivants, chacun sous sa licence :

- **llama.cpp** (MIT) — moteur d'inférence, utilisé via les binaires officiels
  publiés sur les releases `ggml-org/llama.cpp`.
- **Strata** (moteur MoE, voir la licence du dépôt `Niko1221/Strata`) — pack
  Windows téléchargé à l'installation du moteur MoE.
- **EmbeddingGemma 2** (`google/embeddinggemma-2`) — modèle d'embeddings de la
  mémoire sémantique, sous sa propre licence.
- **bbolt** (Apache-2.0) — base locale. Elle s'appelle **`bddtchat.db`** depuis le
  26/11, et **`ajean.db` reste admis** en second : une machine installée avant y a
  déjà ses réglages, et l'application redémarre sur une base vide si elle ne le
  retrouve pas. Sur la machine de développement, mesuré le 26/11 : `bddtchat.db`
  présent, `ajean.db` absent.

## Le nom, et ce qui ne se renomme pas

Le produit, l'exécutable et le paquet Go s'appellent **Aidros** (mesuré : les
fichiers de release sont `aidros-linux`, `aidros-windows.exe`, etc. ; le paquet
est `internal/aidros`). Le 26/11, une campagne a renommé les identifiants du code
et ce que l'application **écrit**. Ce qui suit garde le nom d'hier, **parce que le
code le lit sous ce nom** ou parce que le nom appartient à quelqu'un d'autre :

- **dix-neuf variables d'environnement sur vingt-trois** se lisent encore seulement
  sous `AJEAN_…` : `AJEAN_BRIDGE*`, `AJEAN_ENGINE_BIN`, `AJEAN_MODEL_DIRS`,
  `AJEAN_CHROME`, `AJEAN_DL_CONNS`, `AJEAN_ENGINE_PORT`, `AJEAN_BROWSER`,
  `AJEAN_JEAN_*`… (mesuré ce 16/12, en littéraux Go exacts de la production seule,
  tests exclus : `AJEAN_MODEL_DIRS` 2, `AJEAN_CHROME` 1, `AJEAN_DL_CONNS` 1,
  `AJEAN_ENGINE_BIN` 1 ; leurs jumeaux `AIDROS_MODEL_DIRS`, `AIDROS_CHROME`,
  `AIDROS_DL_CONNS` comptent **0** occurrence). Ces chiffres sont un relevé, pas une
  loi : leur mesure du 26/11 disait 6 et 4, et le code a depuis garni d'autres voies.
  Ce sont des réglages posés par l'humain sur des postes déjà installés : les
  renommer sans les admettre, ce serait lui faire perdre un réglage sans qu'il ait
  rien demandé.
- **quatre seulement** admettent les deux noms **à la lecture** (mesuré ce 16/12 en
  littéraux Go exacts de la production seule) : `AIDROS_HOME` **et** `AJEAN_HOME`,
  `AIDROS_SERVICE` **et** `AJEAN_SERVICE`, `AIDROS_WORKSPACE` **et**
  `AJEAN_WORKSPACE` (le dossier où l'agent écrit, garni le 26/11),
  `AIDROS_UI_PORT` **et** `AJEAN_UI_PORT` (le port de l'interface, garni le 16/12
  pour que l'entrée officielle et le portable lisent le port **par la même voie**).
  Les deux dernières s'ajoutent aux deux premières depuis la mesure du 26/11, qui
  n'en comptait que deux. **Le neuf gagne s'il existe, l'ancien reste lu.** ⚠ Ce sont
  **deux variables distinctes**, qui peuvent coexister avec des valeurs différentes :
  ne pas les poser toutes les deux à deux valeurs.
- **trois noms sont écrits sous les deux formes à la fois**, pour que survive une app
  rédigée avant la campagne : `AIDROS_APP_ID` / `AIDROS_APP_DATA` /
  `AIDROS_APP_FILES`, chacun posé **côte à côte** avec son `AJEAN_APP_*`
  (`apps.go:574-575`, mesuré). Son entrée arrive aussi par `AJEAN_APP_INPUT`.
- le **service moteur** s'appelle encore `ajean-engine` — c'est le nom que rend
  `serviceName()` quand aucune variable ne le nomme, donc **un poste qui installe
  aujourd'hui écrit encore `ajean-engine.service`** (mesuré : `aidros-engine`
  compte 0 occurrence en littéral). Le changer casserait les postes installés, qui
  pilotent ce service par son nom.
- le **relais** `ajean.link` et son domaine : ils appartiennent à l'opérateur de
  l'amont, pas à nous (mesuré : `ajean.link` résout, `aidros.link` **ne résout
  pas**). Le texte est renommé, le serveur non ; renommer l'adresse sans le
  serveur, c'est couper le bouton.
- le **nom de l'amont** : `nathaninline/ajean`, et l'ancien nom de son produit,
  cités ici **en tant que noms de l'amont**.

Ce qui a **basculé** vers le nom neuf, mesuré dans le code : l'unité de
l'interface est `aidros-ui` (`ajean-ui` reste admise, et le désinstallateur
cherche les deux — sinon une unité orpheline se relance à chaque démarrage sur un
poste d'avant) ; le dossier de mémoire du mode, les scripts de l'application et
les journaux du moteur s'écrivent sous le nom neuf et **lisent l'ancien** s'il
existe ; le fichier de la base s'écrit `bddtchat.db`.

Le mode de l'assistant s'appelle **Aidros** dans l'interface, depuis le renommage de
ses clés d'i18n (mesuré : la clé `chat.mode_aidros` vaut « Aidros » en français comme
en anglais, et les 154 clés de la famille portent le nom neuf dans les deux langues).
Ce qui **reste** sous le nom d'hier, et n'est pas un reste de campagne : les contrats
laissés exprès (`ajean-svc-*`, `AJEAN_*`) et le nom sous lequel l'humain l'appelle à
l'oral — l'écran n'est pas la bouche.
