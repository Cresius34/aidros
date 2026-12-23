# Aidros

[**English**](README.md) · Français

![La fenêtre entière d'Aidros en thème sombre : la barre d'onglets (Conversation, Mémoire sémantique), le champ « Filtrer les réglages… » et la barre latérale avec ses douze sections dans l'ordre (appareil, configuration, presets, moteur, outils de l'IA, mémoire sémantique, voix d'Aidros, tâches, API, Réseau des Aidros, apparence, paramètres), les jauges GPU et mémoire vive et le composeur](docs/ui-fr.png)

> **Aidros suit sa propre ligne.** À la suite d'un changement de direction du
> projet originel, Aidros continue en produit à part entière, avec ses propres
> versions. Il descend de [**nathaninline/ajean**](https://github.com/nathaninline/ajean),
> créé et maintenu par **nathaninline**. Les deux lignes se sont séparées en
> `v0.18.17` : Aidros ne suit plus la base amont, il la lit et y puise quand un
> changement vaut la peine d'être repris chez lui.
>
> Ce qu'Aidros y ajoute, et ce qu'est ce dépôt : un moteur **Mixture-of-Experts**
> ([**Strata**](https://github.com/Niko1221/Strata)) installé et piloté sur cartes
> **AMD et NVIDIA**, un **catalogue de modèles lu dans le moteur lui-même** plutôt
> que recopié à la main, une mémoire sémantique **EmbeddingGemma 2**, le **pont
> Aidros↔Aidros** (deux instances d'un même réseau local qui se parlent, chacune
> gardant son propre cerveau), le dédupliquage des appels d'outils, un seuil de
> compactage réglable, et un avertissement honnête quand le moteur sur le disque
> et celui que réclame un preset ne sont pas d'accord.
>
> Tout est décrit ci-dessous. Ce que ce dépôt change, exactement :
> [NOTICE.md](NOTICE.md).

**Faites tourner votre IA chez vous, et mettez les mains dedans.** Aidros tient
en un seul programme qui transforme un ordinateur doté d'une carte graphique (ou
d'un simple CPU) en assistant IA complet : interface de discussion, mémoire,
outils, accès web, tâches planifiées, accès depuis son téléphone — et rien qui
ne quitte votre machine.

Aidros est construit pour être **démonté**. Le moteur, le modèle, la taille de
contexte, le cache, les GPU, l'effort de réflexion, les réglages mémoire, les
outils, les tâches : tout est un réglage à portée de main, depuis l'interface ou
depuis la ligne de commande. C'est une boîte à outils à laquelle on se sert, pas
un produit qui fait un peu de tout sans laisser y toucher.

Le modèle lui-même tourne sur [llama.cpp](https://github.com/ggml-org/llama.cpp)
ou sur [Strata](https://github.com/Niko1221/Strata), et Aidros s'occupe de tout
le reste. Rien n'est envoyé chez quelqu'un d'autre : pas de compte, pas
d'abonnement, pas de quota.

---

## Sommaire

- [Installer](#installer)
- [Se servir d'Aidros](#se-servir-daidros)
- [Ce que l'IA peut faire](#ce-que-lia-peut-faire)
- [Moteurs et modèles](#moteurs-et-modèles)
- [Deux machines qui se connaissent](#deux-machines-qui-se-connaissent)
- [Accès depuis n'importe où](#accès-depuis-nimporte-où)
- [Vos données](#vos-données)
- [Référence](#référence)
- [Compiler depuis la source](#compiler-depuis-la-source)
- [Licence](#licence)

---

## Installer

Téléchargez le fichier de votre système depuis la
[dernière release](https://github.com/Cresius34/aidros/releases/latest) de ce
dépôt :

| Système | Fichier |
|---|---|
| Windows | `aidros-windows.exe` (`aidros-windows-arm.exe` pour ARM) |
| macOS | `aidros-macos-arm.zip` (Apple Silicon), `aidros-macos.zip` (Intel) — un vrai paquet `Aidros.app`, signé de façon ad hoc |
| Linux | `aidros-linux` (`aidros-linux-arm` pour ARM) — le binaire nu, sans archive |

Chaque release embarque un fichier `SHA256SUMS`, et Aidros vérifie ses propres
mises à jour contre ce fichier avant d'en installer une.

### Windows

Double-cliquez sur `aidros-windows.exe`. Aidros s'installe seul, pose ses
raccourcis et s'ouvre dans sa propre fenêtre, avec une icône dans la barre des
tâches ou la zone de notification. Rien d'autre à faire.

### macOS

Décompressez, glissez **Aidros.app** dans Applications, puis **clic droit →
Ouvrir** la première fois (l'app n'est signée que de façon ad hoc). Aidros
s'ouvre dans sa fenêtre et vit dans la barre de menus. Le moteur s'installe
tout seul ; ajoutez ensuite un modèle comme sous Windows. Pour la ligne de
commande, prenez le binaire nu `aidros-macos-arm` / `aidros-macos`.

### Linux (serveur)

```bash
curl -L -o aidros https://github.com/Cresius34/aidros/releases/latest/download/aidros-linux
chmod +x aidros && sudo mv aidros /usr/local/bin/aidros

sudo aidros install        # services, droits, dossiers
aidros edit                # indiquer MODEL=/chemin/vers/modele.gguf
aidros start               # démarre le modèle
aidros ui start            # interface sur http://<hote>:8090
```

Le moteur est téléchargé au premier démarrage, dans la variante qui va à la
machine : seul le pilote graphique est requis (pas de `git`, de `cmake` ni de
CUDA toolkit). `aidros engine` montre ce qui est installé ; pour imposer une
variante : `aidros engine repair --variant=vulkan` (ou `cuda`, `rocm`, `cpu`,
`auto`).

Sous Linux, Aidros tourne en **deux services** : `ajean-engine` fait tourner le
modèle — il **garde son nom d'hier**, c'est celui sous lequel les postes installés
le pilotent — et `aidros-ui` sert l'interface et l'endpoint OpenAI. Redémarrer
l'interface est instantané et ne recharge jamais le modèle.

### Mise à jour

```bash
aidros update
```

Ou le bouton de mise à jour dans l'interface. Aidros cherche les releases de
**ce dépôt** : il se met donc à jour depuis Aidros, pas depuis ailleurs.

---

## Se servir d'Aidros

### Deux modes de discussion

Choisissez le mode sur le bouton à gauche de la barre de saisie.

| Mode | Pour | Ce que l'IA a à portée de main |
|---|---|---|
| **Projet** | du travail qui s'étale sur plusieurs conversations | mémoire, traceurs, web, navigateur, MCP, tâches |
| **Aidros** | un assistant personnel qui vous connaît | sa propre mémoire, des rappels, une seule conversation en cours |

Une conversation garde le mode dans lequel elle a commencé. Les outils dépendent
du **mode agent**, activé par défaut ; `aidros agent off` le coupe (le modèle
répond alors sans toucher à votre machine).

### Des onglets, sans nouvelle fenêtre du navigateur

La conversation et la mémoire sémantique vivent dans **deux onglets de la même fenêtre** :
pas de fenêtre de navigateur en plus, pas de seconde copie de l'interface qui mange la
mémoire vive pour elle. Un onglet ouvre la mémoire **sur place** ; les boutons sous la barre
la rechargent, ou la rendent à une vraie fenêtre de navigateur si c'est ce que vous
préférez. Les onglets apparaissent quand il y a quelque chose à montrer et disparaissent
quand il n'y a plus rien à montrer : la barre n'offre jamais une porte qui ne mène nulle part.

### Les projets

Un projet, c'est un dossier, une mémoire, un espace de travail et un jeu de
traceurs. Changer de projet bascule tout cela d'un coup. L'IA travaille dans un
espace de travail jetable et ne touche pas vos fichiers par accident.

### Le mode Aidros, assistant personnel

Le mode « assistant personnel » porte le nom du produit. C'est un mode, pas un
logiciel à part : la même interface, le même moteur, et une mémoire qui parle de
vous plutôt que d'une tâche. Il garde des rappels, et on peut lui donner des règles
qui survivent à chaque conversation.

Son nom d'hier était celui du produit avant la séparation. Une conversation
commencée sous ce nom est toujours relue et continue de fonctionner : l'ancienne
orthographe est tolérée là où elle est trouvée dans les données enregistrées, elle
n'est jamais effacée.

### L'historique

Chaque conversation est conservée, consultable, et reprenable. Les conversations
longues sont résumées au fil de l'eau (voir
[Conversations longues](#ce-que-lia-peut-faire)), et le résumé garde ce qui
comptait, pas ce qui faisait le plus de bruit.

### Dans le terminal

Tout ce que fait l'interface, la ligne de commande le fait aussi :
`aidros chat`, `aidros engine status`, `aidros switch`, `aidros peer list`.
Utile en SSH, et utile dans un script.

---

## Ce que l'IA peut faire

Ces outils sont donnés au modèle tant que le mode agent est activé (c'est le cas
par défaut).

**Terminal et fichiers.** L'IA lance des commandes (bash, ou `cmd.exe` sous
Windows) et écrit ou modifie des fichiers. Elle travaille dans un **espace de
travail** jetable ; les scripts qui méritent de rester vont dans un dossier
**scripts** à part, qu'un ménage ne touche jamais.

**Mémoire, avec des embeddings.** La mémoire est tenue par projet, en pages, et
indexée par [EmbeddingGemma 2](https://huggingface.co/google/embeddinggemma-2) :
l'IA peut la chercher par le sens, pas seulement par mot-clé. Quatre réglages :
*injectée* (l'index est chargé d'avance), *recherche* (l'IA va chercher quand il
faut, plus léger en contexte), *à la demande* ( seulement quand vous le demandez),
ou *coupée*. Le moteur d'embeddings tourne sur votre machine, et un veilleur le
garde vivant. Ce qu'il a déjà encodé est gardé sur le disque (`.memcache`, en
dessous du dossier mémoire du projet) : redémarrer ne repaie plus les ~25 minutes
de réencodage, et une indexation arrêtée en chemin reprend là où elle s'était
arrêtée au lieu de repartir du premier fragment.

Un index **partiel** se sert quand même, et il **dit ce qu'il couvre** : « 194
pages sur 195 classées par le sens ; les autres par les mots ». Personne ne lit
plus « index complet » là où il manque une page. Le refus qui ne se négocie pas
reste l'**empreinte du moteur** : deux moteurs ne rendent pas des vecteurs
comparables, et aucune couverture ne rattrape un classement faux. Un partiel
classe **moins** de pages, jamais mal. Un second veilleur relance l'indexation
quand le poste est au calme — encodeur prêt, aucune marche en cours, dossier
sans écriture depuis deux minutes — pour qu'une séance de travail qui écrit une
page ne condamne plus la recherche au seul mot-clé. La carte « Mémoire
sémantique » affiche le statut de l'encodeur en **pastille**, au-dessus du
nombre de pages, et les deux lignes que le sélecteur « Encodage par » gouverne
— « Périphérique GPU » et « Cœurs CPU », qui ne se montrent jamais ensemble —
se lisent **côte à côte**, sous leur sélecteur.

**Traceurs.** Les données datées qui s'accumulent : compteurs, mesures, un
suivi qui court. L'IA les écrit, et vous les parcourez par niveau — une année,
un mois, un point — au lieu de relire une longue note.

**Web.** `web_search`, `web_open`, `web_read` et `web_grep`, avec le moteur
intégré : rien à installer. Il lit les pages servies en HTML, sans exécuter leur
JavaScript.

```bash
aidros internet on
```

**Contrôle du navigateur.** Avec `aidros computer on`, l'IA pilote un vrai
Chrome, Chromium ou Edge sur la machine : ouvrir une page, cliquer, taper,
faire défiler. Elle vise les éléments par l'arbre d'accessibilité, donc ça
marche même avec un petit modèle sans texte long. Vous voyez un aperçu en direct
pendant qu'elle navigue.

**Images en entrée.** Joignez une image à un message : un modèle multimodal la
voit et peut s'en servir. Les images sont redimensionnées avant d'être envoyées.

**Fichiers.** Envoyez des fichiers à l'IA depuis la discussion (jusqu'à 1 Go
chacun), et téléchargez en un clic ceux qu'elle crée.

**Serveurs MCP.** Branchez n'importe quel serveur
[Model Context Protocol](https://modelcontextprotocol.io) (fichiers, bases de
données, messagerie, API) depuis l'interface, en stdio ou en HTTP. Le format est
celui de Claude Desktop : une configuration existante se recopie telle quelle.
On peut activer et couper les serveurs et chaque outil séparément.

**Tâches planifiées.** L'IA travaille seule, à la fréquence que vous choisissez
(toutes les N minutes, heures ou jours, ou une expression cron) : surveiller une
boîte, résumer des nouvelles, suivre une valeur. Une tâche peut aussi être un
**script seul**, lancé sans charger le modèle du tout — pas de jetons, pas de
conversation. Chaque tâche choisit son projet, son preset, et si elle a droit à
la mémoire et au web. Un interrupteur général met tout en pause.

**Applications.** Aidros peut garder ses propres petites applications en un seul
fichier HTML/JS, servies sur leur propre port : un tableau de bord, un
formulaire, une visionneuse sur des données que l'IA a collectées. L'IA les
écrit, et elles tournent à côté de lui.

**Notifications.** Soyez prévenu quand une réponse est prête, même avec
l'application fermée ou le téléphone verrouillé. Sur iPhone, ajoutez d'abord
Aidros à l'écran d'accueil.

**Conversations longues.** Quand le contexte se remplit, les anciens tours sont
résumés automatiquement. `COMPACT_FRAC` en règle le seuil en pourcentage, par
machine. Les longs résultats d'outils sont archivés et l'IA peut les rappeller
quand il le faut : rien n'est vraiment perdu. Un tour résumé est transporté comme
**donnée, pas comme consigne** : un ordre lancé une fois en discutant ne revient
pas donner des ordres plus tard.

---

## Moteurs et modèles

### Les presets

Un preset est une configuration de modèle complète : fichier de modèle, taille
de contexte, couches sur GPU, cache KV, échantillonnage, effort de réflexion,
décodage spéculatif, vision. Changer de preset recharge le modèle, depuis
l'interface ou avec `aidros switch`. Les presets s'éditent dans l'interface ; les
fichiers de modèle peuvent vivre sur n'importe quel disque.

Un preset tourne de trois façons :

| Exécution | Ce que ça fait |
|---|---|
| **Local** | le moteur livré avec Aidros charge un `.gguf` sur vos GPU (on choisit lesquels par preset) |
| **API** | n'importe quel endpoint compatible OpenAI |
| **Service** | une commande de votre choix (vLLM, un autre `llama-server`, TabbyAPI, un script…) qui expose une API OpenAI sur la machine. Aidros la lance dans son service moteur, à la place du moteur (démarrer, arrêter, journaux, redémarrage en cas de panne), et utilise son API. |

**Télécharger un modèle.** Dans l'éditeur de preset, le champ « Télécharger un
modèle » cherche directement sur Hugging Face : tapez un nom (« qwen »,
« gemma »…), choisissez un dépôt puis une quantification, et Aidros le
télécharge. Un lien direct vers un `.gguf` fonctionne toujours.

### llama.cpp, à la manière d'Ollama

Aidros livre **une version précise de llama.cpp**, testée avec lui. Pas de moteur
à choisir, pas de mise à jour de moteur à lancer.

- **Installation automatique** : le `llama-server` officiel de cette version est
  téléchargé au premier lancement et vérifié contre l'empreinte SHA-256 consignée
  dans Aidros.
- **Variante choisie pour la machine** : **CUDA (NVIDIA)**, **ROCm (AMD)**,
  **Vulkan (AMD, Intel, et le reste)**, **Metal (Apple)** ou **CPU**. Chaque
  variante est essayée dans un process séparé ; si elle ne démarre pas ou ne voit
  pas de carte graphique, Aidros passe à la suivante, jusqu'au CPU. Les
  bibliothèques CUDA sont livrées avec le moteur : seul le pilote est nécessaire.
- **Mis à jour avec Aidros** : le moteur ne change que quand une mise à jour
  d'Aidros apporte une nouvelle version de llama.cpp ; il est alors remplacé au
  démarrage suivant.
- **En cas de panne** : la section **Moteur** affiche la version et la variante,
  et propose de le réparer (le retélécharger) ou d'imposer une variante.

### Strata MoE, le moteur qui connaît son propre catalogue

Sur une machine assez dotée, Aidros installe et pilote
[**Strata**](https://github.com/Niko1221/Strata), un moteur Mixture-of-Experts,
en un clic : sources et moteur précompilé, vérifiés par SHA-256.

- **AMD et NVIDIA.** Le moteur est installé pour la carte que vous avez. Sur AMD
  c'est le temps d'exécution HIP, avec une réserve de VRAM que vous fixez pour
  laisser de la place au bureau ; sur NVIDIA c'est CUDA.
- **Plusieurs moteurs sur la même machine, et le preset choisit le sien.** Strata
  publie d'un côté un **control** commun, de l'autre des **moteurs** de millésimes
  différents, dont des variantes taillées pour une carte. Aidros lit cette liste
  chez le fabricant et installe la variante de **votre** carte. **NemoChonk**
  (NVIDIA et AMD récents sous HIP) est de celles-là : il s'ajoute à côté du moteur
  déjà en place, il ne le remplace pas, et un preset peut désormais pointer le
  millésime qui porte son modèle. L'écran Moteur les énumère tous, du plus récent
  au plus ancien.
- **Le catalogue vient du moteur.** L'écran Moteur énumère les familles et les
  tailles que le moteur installé connaît vraiment, avec leur coût mesuré, si
  elles tiennent sur cette machine, et **la raison** quand l'une d'elles est
  écartée. C'est lu dans le moteur, pas recopié à la main dans Aidros : ça ne
  peut pas devenir faux.
- **La version est par machine, et elle avertit au lieu de refuser.** Un preset
  nomme la version de moteur qu'il veut ; le moteur sur le disque déclare la
  sienne (dans son `BUILD.json`). Quand les deux diffèrent, le preset est marqué
  en rouge et dit pourquoi, **et démarre quand même** : une seule version d'Aidros
  peut servir plusieurs versions de moteur, donc changer de moteur sur une machine
  ne coûte plus une recompilation.
- **La vision, quand le modèle a été préparé pour ça.** `MOE_VISION` se choisit à
  la préparation du modèle, et l'interface le dit plutôt que d'échouer plus tard.

Les détails sont dans [docs/moteur.md](docs/moteur.md).

---

## Deux machines qui se connaissent

Le **pont Aidros↔Aidros** relie deux instances Aidros d'un même réseau local. Il
est **libre, local et décentralisé** : personne d'autre ne tient de serveur au
milieu, pas de compte, pas de relais, rien à payer, et pas de tiers qui pourrait
voir votre trafic. Chacun garde **son propre cerveau** — sa mémoire, son projet,
son modèle — donc une conversation entre deux Aidros est un canal entre deux
assistants, pas un assistant avec une mémoire empruntée.

Par le pont, une machine peut :

- **demander quelque chose à l'autre**, et obtenir une réponse de son propre
  modèle, avec ses propres outils et ses propres journaux ;
- **lire ses fichiers**, et lui **envoyer des fichiers** par le pont, dans les
  deux sens ;
- **la piloter** : choisir quel preset elle fait tourner, changer de preset,
  activer ou couper le mode agent — trois portes sur la carte Pont. Utile quand
  un modèle est planté sur une machine et qu'on est assis sur l'autre ;
- **prêter du travail** : un projet, une conversation, un modèle disponible d'un
  côté peuvent être prêtés à l'autre.

Deux choses à savoir, parce que c'est la partie honnête : changer de preset
**redémarre** cette instance, donc son pont s'éteint le temps du redémarrage ;
et le pont répond avec le **modèle local**, donc sur une machine dont le moteur
est arrêté, la partie conversation du pont est muette — le pilotage (presets,
mode, fichiers) répond toujours.

Le pont parle son propre petit protocole (des en-têtes `X-Aidros-*`) et accepte
les deux orthographes du nom d'en-tête, pour ne pas laisser un voisin plus ancien
dehors.

**Le pont et le nœud du cluster ne font plus qu'une carte : « Réseau des Aidros »**
(elle est née de la fusion, avec la `2.0.0`). Ses trois sections portent un titre qui
dit **ce qu'elles règlent**, et non un geste : **Paramètres généraux** (le port,
l'adresse et la clé API qu'un voisin doit connaître), **Paramètres de cet Aidros** (ce
que cette machine prête, et dans quel mode) et **Aidros appairés** (les voisins à qui
elle parle).

**La carte « Réseau des Aidros » se met à la langue de l'interface.** Titre, badge d'état,
intitulés des réglages, messages d'erreur : tout passe par une clé, en **sept langues**
(fr, en, es, de, it, nl, pt). Le nom du projet par défaut aussi — mais lui se traduit **sans bouger le nom
stocké**, qui est celui qui nomme le dossier mémoire : un projet rebaptisé « Mon
atelier » garde « Mon atelier » dans les sept langues. Changer de langue **ne recharge
pas** le fil de conversation : le libellé se recalcule depuis ce qui est déjà en
mémoire, pour qu'un changement de langue ne coûte pas plus cher qu'une ouverture de
tchat.

**Le registre du cluster est sur cette même carte, et il est éteint par défaut.** Allumé,
cette machine tient la liste des Aidros qui se déclarent chez elle et leur **prête du
travail** : une tâche demande de la mémoire, un ordonnanceur choisit sur quelle machine
la faire tourner, et **réserve** — un bail avec une échéance, qui se renouvelle tant que
le travail court et se libère quand il s'arrête. Un moteur en train de tourner **refuse**
d'être libéré : le registre ne coupe pas ce qui tourne.

La carte rend la **vue matérielle** de chaque nœud et du cluster entier : les cartes GPU
**une par une** — leur nom, leur VRAM utilisée et disponible, et **l'outil qui a fait la
mesure**, car deux machines ne la relèvent pas de la même façon —, les réservations avec
leur échéance, les tâches par état réel, les moteurs actifs rassemblés **sans doublon**.
Une machine qui n'a rien mesuré ne rend **rien d'inventé** : pas de zéro volé à une
mesure absente, une ligne qui le dit. La charge et la température d'une carte ne
s'affichent que si elle les a mesurées ; sur une machine où Windows ne les expose pas, la
ligne se tait sur ce point.

**Le travail arrive à ce registre par une porte à lui** (`POST /api/cluster/jobs`, et une
route de compte rendu pour le suivre). Une demande est validée avant d'être gardée, et une
**clé d'idempotence** fait que la même demande deux fois reste **un seul** job. Un compte
rendu fait avancer l'état le long de la table que le contrat avait déjà — et la liste des
transitions interdites a le dernier mot : un résultat reçu deux fois est **refusé**, pas
appliqué deux fois. Annuler un job rend la machine **pour de vrai** : le bail est levé et
l'exécution est fermée. La carte range ensuite le travail en **cinq paniers**, et la page
montre la liste, l'historique et les exécutions. Les paniers **appellent la table d'états
qui existait déjà** dans la garde du bail : aucun état n'a été inventé pour l'écran, et les
comptes viennent **du Go**, non d'une seconde table recopiée en JavaScript.

Deux choses à savoir, parce que c'est la partie honnête : l'ordonnanceur **refuse** une
carte dont la VRAM libre ne dépasse pas la demande d'au moins 1024 Mio — la marge est
plate, elle protège la machine au lieu d'empiler les modèles ; et la **priorité**
n'ordonne pas encore les tâches qui attendent. Une de plus, mesurée et non supposée : un
nœud **mesure** son espace disque libre et le déclare au registre, mais la carte ne lit
pas encore cette clé ; et un nœud **nomme** les moteurs qui tournent sur lui — la voie
d'écriture est câblée depuis la 2.3.1, donc un **zéro** moteur veut dire aujourd'hui
**rien ne répond**, et non plus « le nœud ne sait pas le dire ». Un moteur installé et
muet, comme une API de service en service, n'est pas compté : on ne nomme que **ce qui
répond**, et le nom du moteur local se lit chez lui, jamais deviné depuis Aidros.

---

## L'orchestrateur Mobius — encore en ALPHA

**Un onglet, un canevas, des procédures.** Mobius tisse des procédures à la
manière d'un outil d'automatisation : des nœuds posés sur une scène, des liens
entre leurs entrées et leurs sorties, et un moteur qui les exécute dans l'ordre
que dessine le câble. Il se nomme **Orchestrateur Mobius** dans la barre
d'onglets, et il est **en ALPHA** : ce qui est écrit fonctionne chez celui qui
l'écrit, et rien ne garantit encore qu'il fonctionne chez vous.

**Le registre le dit lui-même.** `GET /api/trame/types` rend chaque brique avec
son propre degré d'assurance, et Mobius ne se présente pas mieux qu'il n'est.
Mesuré le 22 décembre 2026 sur un poste qui tourne : **vingt et une briques**,
dont **quinze `assure`**, **cinq `construit_non_teste`** (la voie est écrite,
mesurée seulement si le voisin répond sur ce réseau — le nœud du voisin,
l'encodeur d'images, la boîte mail) et **une `annonce_sans_executeur`**. Les
cinq déclencheurs déclarés sont `manuel`, `planifie`, `sur_mail`,
`sur_webhook`, `sur_evenement_aidros`.

**Ce que l'écran a traversé, et ce qui reste.** La page se charge et se relit,
le bouton `+` crée son nœud, les câbles se colorent par famille et une entrée
n'en reçoit qu'un seul, les nœuds se rangent et se nomment, les passes tissées
se relisent au magasin. Ce qui n'est pas encore joué : faire **tourner** une
procédure bout en bout sur un poste qui ne l'a pas tissée, et la reprendre là
où elle s'est arrêtée. Un poste qui n'a rien tissé rend `trames_total: 0` —
l'absence est affichée comme telle, pas comme un succès.

---

## Accès depuis n'importe où

**Sur votre réseau.** `aidros network on` rend l'interface et l'endpoint OpenAI
joignables sur le réseau local. Rien ne sort de votre réseau.

**Endpoint compatible OpenAI.** N'importe quel outil qui parle l'API OpenAI peut
utiliser votre modèle sur votre réseau : URL de base, votre clé API, terminé.
Scripts, IDE, autres clients de discussion, et l'autre Aidros du réseau.

L'accès distant par un relais (pour quand on est sorti et qu'on ne peut pas
ouvrir de port) ne fait plus partie d'Aidros : ce code est sorti du dépôt le
22 novembre 2026 et se relit dans la branche `link-relique`. Tout ce qui reste —
`aidros network on`, l'endpoint compatible OpenAI, le pont Aidros↔Aidros — reste
sur votre réseau.

---

## Vos données

Tout est sous **`$AIDROS_HOME`** : `/etc/aidros` sous Linux,
`%ProgramData%\Aidros` sous Windows (une installation plus ancienne sous `ajean`
est toujours trouvée et utilisée), `/etc/aidros` ou
`~/Library/Application Support/Aidros` sur macOS. `aidros where` donne les
chemins exacts. `AJEAN_HOME`, le nom d'hier, **reste lu** : c'est la variable que
posent les postes installés avant le 26/11. Les deux noms sont deux variables
**distinctes** ; si les deux existent, `AIDROS_HOME` gagne.

| | |
|---|---|
| `bddtchat.db` | réglages, conversations, clés (une seule base [bbolt](https://github.com/etcd-io/bbolt)) ; `ajean.db`, son nom d'hier, reste admis |
| `presets/` | un fichier `.env` par preset |
| `memory/` | les pages de mémoire, un dossier par projet |
| `models/` | les fichiers de modèle |
| `backends/` | le moteur (`backends/engine/`) |
| `logs/` | les journaux du moteur, un par moteur |
| `workspace/` | l'espace de travail jetable de l'IA |
| `scripts/` | les scripts que l'IA garde |

**Le chiffrement au repos** (facultatif, un interrupteur dans les réglages)
chiffre la mémoire et les conversations en AES-256. La clé, c'est votre clé
d'accès à l'interface : elle ne vit que dans vos navigateurs, le serveur n'en
garde que l'empreinte. Une **clé de récupération** est donnée quand on l'active.
Un instantané est pris avant chaque bascule : on ne peut rien perdre.

Pas de télémétrie. Aidros ne fait aucune requête qui rapporte quoi que ce soit
sur vous ; les seuls appels qu'il fait de lui-même sont pour chercher une
nouvelle release, et pour télécharger un modèle que vous avez demandé.

---

## Référence

### Commandes

Ce que `aidros help` affiche, en substance (l'aide réelle est plus longue : elle
détaille `serve` et la section `Env`). Les deux services sont `ajean-engine`
(le modèle, qui **garde son nom d'hier** — les postes installés le pilotent sous
ce nom) et `aidros-ui` (l'interface, l'endpoint OpenAI).

```
Moteur (ajean-engine)
  start | stop | restart        gérer le service
  status | logs                 état / journaux en direct
  enable | disable              démarrage au boot
  edit                          éditer la configuration dans $EDITOR
  switch [N]                    changer de preset
  test | bench [N]              vérifier que le modèle répond / mesurer tok/s
  vram                          usage GPU et VRAM
  gpu [index…]                  lister les GPU / choisir lesquels (gpu all = tous)
  set-api-key [clé]             protéger le moteur par une clé Bearer
  network [on|off|status]       rendre l'endpoint OpenAI joignable du réseau local

Interface (aidros-ui)
  ui [start|stop|restart|status]  piloter le service d'interface
  web [PORT]                      servir l'interface au premier plan (:8090)
  set-web-key [clé]               protéger l'API de pilotage
  # le port de l'interface est réglable (AIDROS_UI_PORT, ou le réglage enregistré) ;
  #   il vaut :8090 par défaut pour l'entrée officielle et :18090 pour le build
  #   portable, afin qu'une copie de réparation tourne à côté d'une installation en
  #   service. Le nœud déclare toujours le port qu'il écoute réellement, pas
  #   seulement le réglage.

Les outils de l'IA
  chat [consigne]                 discussion en terminal, en flux
  export [options] [fichier]      exporter la conversation de l'interface
  agent [on|off|status]           donner à l'IA ses outils (shell, fichiers, mémoire)
  computer [on|off|status]        laisser l'IA piloter un Chrome local
  internet [on|off|status]        laisser l'IA utiliser le web
  memory [off|ondemand|always|search|status]   le mode mémoire de l'IA

Le pont Aidros↔Aidros
  bridge [status|on|off|serve]  le côté de cette machine
  peer [list|add|rm|ask|files|send|get|drop]   les autres machines

Le moteur livré avec Aidros (une version précise, testée, installée seule)
  engine                        version, variante (CUDA/ROCm/Vulkan/Metal/CPU)
  engine install                l'installer tout de suite (sinon : au premier démarrage)
  engine repair [--variant=auto|cuda|rocm|vulkan|cpu]

La machine
  where                         tous les chemins qu'utilise Aidros
  install | uninstall
  update [--check]              vérifier et installer une mise à jour
  version                       la version qu'on fait tourner
```

### Clés de configuration

À poser avec `aidros edit`, ou dans les réglages. Les clés qui comptent le plus :
`MODEL`, `BIN`, `CTX`, `NGL`, `KV`, `PORT`, `HOST`, `REASONING_EFFORT`,
`COMPACT`, `COMPACT_MAX`, `COMPACT_FRAC`, `MEM_MODE`, `MEM_ENCRYPTED`,
`MACHINES`, `CUDA_VISIBLE_DEVICES`. Un preset MoE ajoute
`ENGINE=moe`, `MOE_RUNTIME`, `MOE_CONFIG`, `MOE_SOURCE`, `MOE_PYTHON`,
`MOE_BACKEND`, `MOE_TOOLKIT`, `MOE_KV`, `MOE_SPEC`, `MOE_VISION`,
`MOE_VRAM_RESERVE`, `MOE_HELPER`. **Il n'existe pas de clé `MOE_MODEL`** : le
modèle d'un MoE est désigné par le JSON que nomme `MOE_CONFIG` (mesuré dans le
code, qui ne lit pas `MOE_MODEL`).

Certaines clés sont **par machine** et survivent à un changement de preset
(`MEM_MODE`, `HOST`, `MEM_ENCRYPTED`, `COMPACT`, `COMPACT_MAX`,
`COMPACT_FRAC`, `MACHINES`, `CUDA_VISIBLE_DEVICES`) — la liste est
`preservedKeys` dans `backend_presets.go`. Un preset qui en nomme une
explicitement gagne quand même : `CUDA_VISIBLE_DEVICES` et `HOST` ne sont gardés
que si le preset qui arrive ne les nomme pas.

### Variables d'environnement

`AIDROS_HOME` déplace tout le dossier de données ; `AJEAN_HOME`, le nom d'hier,
**reste lu** en second (les deux sont des variables distinctes, `AIDROS_HOME`
gagne). `AIDROS_SERVICE` nomme le service moteur, `AJEAN_SERVICE` reste lu en
second — sans l'une ni l'autre, le service s'appelle `ajean-engine`, le nom que
portent les postes déjà installés. Vingt et une autres variables se lisent
seulement sous `AJEAN_…` (`AJEAN_ENGINE_BIN`, `AJEAN_MODEL_DIRS`, `AJEAN_CHROME`,
`AJEAN_BRIDGE`, `AJEAN_ENGINE_PORT`…) : ce sont des réglages que l'humain pose sur
des postes installés, et les renommer sans les admettre, ce serait les lui faire
perdre sans qu'il ait rien demandé.

### API de pilotage

L'interface est une petite API HTTP avec les mêmes clés que les boutons
(`/api/status`, `/api/presets`, `/api/peers`, `/api/tasks`, `/api/update`…),
protégée par votre clé API. Tout ce qu'on peut cliquer, un script peut l'appeler.

Le nœud du cluster répond sur ses propres routes (`/api/cluster/registry`, `/node`,
`/agent`, `/allocation`, `/leases`, `/storage`, `/operations`, et `/jobs` avec
`/rapport` pour le travail qu'il tient) : le registre est **éteint par défaut** et
s'allume depuis la carte ou par `POST /api/cluster/registry?activer=1`.

---

## Compiler depuis la source

Il faut [Go](https://go.dev) 1.25 ou plus récent. Rien d'autre : l'interface est
livrée en fichiers dans le dépôt, et le moteur se télécharge à l'exécution.

```bash
git clone https://github.com/Cresius34/aidros && cd aidros
go generate ./internal/aidros   # assemble l'interface
go build -o aidros ./cmd/aidros
```

- `cmd/aidros/` : le point d'entrée, l'icône et les infos Windows du binaire.
- `internal/aidros/` : tout le code.
- `internal/aidros/ui/` : l'interface (`src/` est la source, `index.html` est
  généré — ne pas l'éditer à la main).
- `tools/` : l'assembleur, les installeurs, les aides de test.

`go generate` puis `go test ./...` est ce que joue la CI, avec `gofmt`,
`go vet` et `staticcheck`.

---

## Licence

MIT, comme AJEAN en amont. Voir [LICENSE](LICENSE).

Ce bifurcateur est entretenu pour un petit nombre de machines et **n'est pas**
une version officielle d'AJEAN : notre ligne de correctifs est testée sur le
matériel où nous la faisons tourner, et nous le disons franchement plutôt que de
promettre que ça marche partout. Le projet amont reste l'origine de la base, et
c'est à son auteur qu'on le doit.
