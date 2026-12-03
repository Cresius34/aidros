# Aidros `1.3.4` — le menu latéral se filtre, et les filets ROCm deviennent portables

## Vue d'ensemble

Cran de **correction** après `1.3.3`. **Trois commits, 14 fichiers, +667 / −231**, comptes relus
sur `v1.3.3..HEAD` au moment de publier.

Une interface **s'ajoute**, un filet **devient portable**, un millésime **monte** :

| | avant | après |
|---|---|---|
| réglages du menu latéral | onze sections à parcourir à l'œil | **un filtre**, qui ne laisse vivre que ce qui correspond |
| sections ouvertes | chacune dans son état, à refermer une par une | un bouton **« tout replier »** (⚠ son effet n'est pas encore prouvé, voir plus bas) |
| sections | une liste à plat | **rangées en groupes séparés**, chacune avec sa **icone** et sa **couleur** |
| jauges GPU et RAM | une couleur, la même pour toutes | **ambre dès 75 %, rouge dès 90 %** |
| filets ROCm sous Windows | **rouges sous Linux et macOS** | **portables** : les mêmes cas se jouent sous les trois systèmes |
| taille du binaire de ce poste | 18 044 416 o (`1.3.3`) | 18 056 704 o (**+12 288 o**, +0,07 %) |
| identité Windows du binaire | `1.3.3` | **`1.3.4`**, en version lisible **et** en version fixe |
| moteur MoE épinglé | 0.1.72 (source 0.2.24) | **inchangé** : 0.1.72, source 0.2.24 |

⭐ **Le millésime du moteur ne bouge pas dans cette version** : `moteur_epingle`, `control_epingle`
valent toujours **0.1.72**, `source_epinglee` toujours **0.2.24** (`moe_windows_manifest.json:2-5`,
relu). Cette release ne change **rien au moteur**, seulement à l'application qui le pilote.

## Nouveautés

- **Un filtre des réglages du menu latéral.** Une champ de recherche en tête de colonne. La saisie
  ne garde que les lignes dont le texte correspond, et **ouvre leurs sections** ; un titre de section
  ou une étiquette de groupe qui correspond **garde toute sa carte**. Le texte est **normalisé :
  sans accents et sans casse** (`sideNorm`, NFD puis suppression des diacritiques), donc « voix »
  trouve « VOIX » et « Voix ». **Les infobulles d'aide sont exclues de la recherche** — le fichier
  le dit lui-même : « elles sont longues et feraient correspondre presque tout ».
- **« Tout replier »**, le bouton qui remet toutes les sections en position fermée.
- **Les sections rangées en groupes, avec leur icône et leur couleur.** Onze sections portent
  désormais un attribut `data-sec` (device, config, presets, engine, tools, voice, tasks, api,
  bridge, look, settings) ; des séparateurs marquent les passages d'un groupe à l'autre ; chaque
  section a sa **pastille d'état colorée** (la classe `statuspill` prend la couleur de sa famille).
- **Les jauges GPU et RAM disent le danger.** `barLvl` (dans `05-status.js`) rend **ambre à partir
  de 75 %, rouge à partir de 90 %**, aux **deux** jauges — la VRAM et la RAM. Avant, une jauge à
  97 % et une jauge à 5 % se ressemblaient.
- **Quatre clés de texte dans les deux langues** (`sidebar.filter_ph`, `sidebar.filter_empty`,
  `sidebar.fold_all`, `settings.tools_title`), **une retirée dans les deux** (`settings.general_subhead`,
  le sous-titre « Général » devenu inutile avec les groupes). La parité français / anglais est tenue :
  quatre ajoutées d'un côté, quatre de l'autre.

Le tout tient dans **un fichier JavaScript neuf de 121 lignes** (`03g-side-sections.js`), plus 10
lignes de textes, 87 lignes de CSS et 258 lignes de gabarit. **Aucune ligne de Go n'est touchée par
cette partie** : c'est de l'interface, rien du serveur.

## Corrections

- ⭐ **Les cas ROCm Windows étaient importables sous Linux et macOS.** Le filet
  `TestROCmWindowsVersionsLisentLesDossiers` posait **sept racines Windows écrites en dur**
  (`C:\Program Files\AMD\ROCm\7.1\bin`). La fonction testée lit le millésime dans **le nom du dossier
  parent**, par `filepath.Dir` et `filepath.Base`, qui suivent **le séparateur du système qui
  exécute**. Sous Linux et macOS, le anti-slash n'est pas un séparateur : le dossier parent se lit
  « . », la regex de millésime ne mord pas, la fonction rend **une liste vide**. Résultat mesuré :
  **les quatre cas à résultat non vide échouaient, les trois cas à résultat vide passaient.**
  Corrigé par `racineRocm`, qui **joint** la racine à partir de ses segments ; **les valeurs attendues
  sont inchangées** (`6.4,7.1` / `7.1,10.0` / `7.2.1` / `6.4`, et vide pour « dossier sans millésime »,
  « rien », « liste vide ») — c'est le chemin qui change, pas le verdict.
- **Le garde-fou du garde-fou**, posé dans le même fichier : une **garde sur la table elle-même**,
  avant les assertions. Une racine qui porterait un anti-slash sous un système à barre oblique, ou qui
  ne porterait **aucun** séparateur, fait **rougir** le test au lieu de lui faire rendre une liste
  vide. Sans elle, la même table cassée plus tard se croirait vérifiée **sur des zéros**.

## Évolutions techniques

- **Le filtre masque par une classe (`.flt-hide`), jamais par l'attribut `hidden`**, et le fichier en
  dit la raison : « celui-ci appartient à l'application (`#bridge-details` se montre seul quand
  `/api/bridge` répond), le filtre ne doit pas le défaire ». La section que l'application n'affiche
  pas est **sautée**, pas masquée.
- **L'état ouvert / fermé de chaque section est rangé dans `localStorage`** (`aidros-side-open`) à
  chaque bascule et **relu au chargement**. Les attributs `open` du gabarit ne sont que l'état par
  défaut. **Pendant un filtrage, rien n'est mémorisé** : à l'effacement du champ, chaque section
  retrouve **l'état d'avant** (le mécanisme `SIDE_FILTER_SNAPSHOT`).
- **Les groupes de réglages devenus vides se masquent** : une carte qui ne contient plus aucune liste
  vivante disparaît avec elle, et le contenu hors carte (avis, notes) suit le même sort.

## Compatibilité matérielle

**Aucune table de puces n'est touchée** par cette version. La détection ROCm ouverte à `1.3.2` et
l'avis de divergence ajouté à la `1.3.3` restent tels quels, inchangés. La tranche du canal est du
JavaScript, du CSS et un gabarit : elle ne lit aucune carte.

## Compatibilité logicielle

- **Go 1.25.0** pour ce binaire (relu dans les octets par `go version -m`).
- **Le build portable refuse `--port`** et le dit : « commande désactivée dans cette version
  parallèle : --port ». Son port se règle **par l'environnement** — `AJEAN_UI_PORT` pour l'interface,
  `AJEAN_ENGINE_PORT` pour le moteur. Utile à qui veut en démarrer **une seconde copie à côté** de
  celle qui tourne : c'est exactement comme cela que cette version a été testée.
- **Le dossier de données se déduit de la position de l'exécutable**, pas d'une variable
  d'environnement : une copie posée dans un dossier à elle écrit ses données à côté d'elle. C'est ce
  qui permet d'essayer une version **sans toucher** à l'instance et à la mémoire de la vraie.

## Validation

Ce qui a été **exécuté** sur la tête publiée, et ce qui ne l'a pas été :

- `gofmt -l` sur les deux fichiers Go touchés : **propre aux deux**. `go vet` : **muet sous Windows**
  et **muet en `GOOS=linux`** (le suffixe `_windows` est une contrainte de compilation, leçon du 2/12).
- **`node --check` sur les trois fichiers JavaScript touchés** (`00a-i18n-data.js`,
  `03g-side-sections.js`, `05-status.js`) : **code 0, sortie muette aux trois**.
- **La suite complète du paquet, rejouée en verbeux sur la tête publiée, en `-count=1`, DEUX FOIS** :
  `ok … 141,924 s` puis `ok … 134,079 s`. **La seconde joue la version commitée des présentes fiches** —
  un filet lit `RELEASE_NOTES.md`, donc la version d'avant ne suffisait pas. **Comptes identiques aux
  deux jeux** : **944 `=== RUN`, 917 PASS, 0 FAIL, 27 SKIP, 0 panic, 0 « not empty »**. Les lignes
  `=== RUN ===` ont été relues : **les vingt-et-un filets ROCm y figurent**, et les quatre du « + »
  des presets aussi, chacun `lance=1 PASS=1 FAIL=0`. ⚠ **Le compte est identique à celui de la 1.3.3
  (944 aussi)** : la tranche du canal **n'ajoute aucun test Go**, elle est du JavaScript, et le dépôt
  ne possède **aucun banc pour le JavaScript** hors `node --check`, qui ne prouve que la syntaxe.
- **CI GitHub, déjà joué sur `a4e0be1`** : exécution `ci` **n° 41**, deux emplois — `test` (ubuntu) et
  `macos` (macos-latest) — **tous deux `success`**, de 17:05:22Z à 17:10:18Z, avec gofmt, go vet, go
  build, `go test ./...`, staticcheck et la cross-compile des cibles de release. **Aucune annotation
  rouge.** ⚠ **La nuance de cette preuve, écrite exprès** : les deux emplois sont **Linux et macOS**,
  et l'accident de chemins Windows **ne pouvait pas** s'y manifester avant la correction — **un CI
  vert ne disculpe pas un filet Windows.**
- **L'interface refondue, jouée dans le navigateur** sur une instance **isolée** (port 18093, hors de
  mes ports de service) : le **filtre mord, mesuré** — « bridge » rend **22 éléments** et ne laisse
  vivre **que** la section du pont ; « zzzpxx » rend **16 éléments**, **aucune** section, et le message
  de vide s'affiche (« No setting matches. », relu dans la page, clé définie **dans les deux langues**) ;
  **l'effacement restaure tout** et chaque section retrouve son état d'avant. Les six marques de la
  tranche sont **présentes dans ce qui est servi** (`sideFilter` ×4, `sideFoldAll` ×2, `data-sec` ×22,
  `sgroup-sep` ×5, `side-filter-empty` ×3, `tools-details` ×1) contre **zéro pour les six au 1.3.3** —
  mesure **appariée** : les deux versions, dans le même dossier isolé, à un port près.
- **L'identité du fichier embarqué, relue des deux côtés** : l'identifiant rendu par `/api/status`
  (`f6719f8c1f5c`) et le sha256 du fichier `ui/index.html` de l'atelier (`F6719F8C1F5C…`) sont **le
  même** — ce qui est servi est bien ce qui est embarqué.
- **La structure du menu, vérifiée dans le gabarit** : les **onze** `details[id]` sont des **enfants
  directs** de `#side-main` (aucun conteneur intermédiaire), donc la fonction qui les cherche les
  trouve. C'est ce qui rend le filtre possible.
- **Le garde-fou du préambule** (`TestSystemPromptStaysLean`) : **PASS**. La tranche ne touche aucun
  prompt ; elle est du JavaScript, du CSS, d'un gabarit et d'un fichier de test.
- **La consigne du 28/11 (pas de commentaires dans le code de production) est tenue, mesurée** : les
  44 lignes ajoutées par mes deux commits contiennent **six lignes de commentaire, toutes dans le
  fichier de test**, et **zéro dans le code de production**.
- **Les fichiers sont propres à la forme** : **LF pur** (CR = 0) sur les trois JavaScript, le CSS, le
  gabarit et le fichier généré ; **pas de BOM** ; **0 caractère corrompu** aux six.

## Performances

**Aucun chemin de calcul n'est touché** : pas de prompt, pas de réglage de calcul, pas de moteur. Ce
qui se mesure ici :

- **Taille du binaire** : 18 056 704 o contre 18 044 416 o = **+12 288 o (+0,07 %)**.
- **Le filtre est entièrement du côté du navigateur** : **aucun appel réseau** ajouté, aucune route
  d'API touchée. Les six routes que l'interface réclame au chargement répondent **200** sur l'instance
  isolée (`/api/moe`, `/api/presets`, `/api/telemetry`, `/api/config`, `/api/engine`, `/api/backends`).
- **Coût mesuré du filtre, côté interface** : de **44 à 22 éléments** interactifs sur « bridge », de
  44 à 16 sur un mot qui ne trouve rien. C'est le geste voulu, pas une perte.
- ⚠ **Ce nombre d'éléments n'est pas une horloge** : il **monte tout seul** pendant que l'application
  charge ses données (44 à l'ouverture, 72, puis 90 plus tard, sans qu'on y touche). Mes quatre essais
  de « tout replier » ont été lus sur ce chiffre, **ils ne prouvent donc rien** — c'est écrit plus bas,
  pas caché.

## Ce qui n'est pas là, dit franchement

- ⭐ **« Tout replier » n'est pas prouvé.** Quatre clics, quatre mesures, **aucune ne tranche**, pour
  la raison nommée ci-dessus : le compteur dont je me servais bougeait tout seul. Ce qui est établi,
  c'est le **terrain** (les onze sections sont bien des enfants directs, le bouton appelle bien la
  fonction, la fonction écrit bien `open = false`) ; **le résultat à l'œil reste à juger**. Ce n'est
  pas un défaut constaté, c'est **une absence de preuve**, et elle est dite au lieu d'être comptée
  comme un succès.
- **Le dépôt n'a aucun banc pour son interface.** `node --check` prouve la **syntaxe**, pas le
  comportement. Tout ce qui, dans cette version, est JavaScript, CSS et gabarit s'est jugé **à la main
  dans le navigateur** — le filtre oui, le repli non.
- **Une installation neuve du build portable refuse de démarrer tant que l'encodeur n'est pas dans son
  dossier** : « copier l'encodeur et son modèle dans le dossier portable ». ⚠ **Ce n'est pas une
  régression de cette version, et la preuve est appariée** : le **1.3.3 en service meurt de la même
  garde, au même octet** (132 o d'erreur) dans le même dossier isolé. Le défaut est **antérieur** ; il
  est nommé ici parce que je l'ai rencontré, pas parce qu'il est neuf.
- **La voie ROCm de llama.cpp n'a toujours pas abouti sur ce poste** : le paquet ne livre pas ses
  bibliothèques, la sonde refuse (`hipblas.dll` dans le dossier du binaire **et** le `bin` ROCm au
  PATH). Rien de cette version ne change cela.
- **Le mode « compilé » n'installe toujours rien**, et **`aidros update` reste court-circuité** sur ce
  poste : la release vaut pour une machine qui installe depuis GitHub.

## État sur le poste de fabrication

`aidros-1.3.4.exe` **posé à la racine, à côté** de celui qui me porte : 18 056 704 o, sha
`66D9FDA88F07B8CA5B25D062CEE4CBF85EC331C6DE0050B14054C1F4A25BF2CA`, relu **après** la pose.
`aidros-1.3.4.exe --version` rend **`aidros 1.3.4`**, code 0 — l'appel est **limité à `--version`**,
qui court-circuite avant la migration et avant le verrou exclusif de `bddtchat.db` (512 Mo).

**L'application en service est ENCORE LE 1.3.3 au moment de ces fiches** : `/api/status` du port 18090
rend `"version":"1.3.3"`, état `active`, santé vraie, preset `FLASH NEXT SWIFT 1.5 IQ3_S ABLITERATED ·
HIP 0.1.72`, **`warn` vide** ; mes pid **34452** et **26904** sont **vivants** sur `aidros-1.3.3.exe`,
vérifiés **après chaque sonde**. **Rien n'a été arrêté ni déplacé** : le neuf est posé **à côté**,
jamais par-dessus. **La bascule sur le 1.3.4 est à la main de l'humain**, qui l'a annoncée. **La paire
(fiche + exécutoire en service) ne se vérifiera qu'après** cette bascule — elle est notée non vérifiée
ici, et non affirmée.

**Retour arrière** : `aidros-1.3.3.exe` (18 044 416 o, sha `0FDECE11…`) et `aidros-1.3.2.exe`
(18 038 784 o, sha `85E31535…`) **taille et sha relus inchangés** à la racine. ⚠ `aidros-1.3.0.exe`
n'y est plus depuis la 1.3.3.

⭐ **Un fait d'environnement, mesuré ce soir et qui regarde l'avenir de ce dépôt** : **le compilateur
Go a été emporté par la purge quotidienne du dossier de travail** — le dossier n'existe plus, et son
`go.exe` dort dans la corbeille, dans la pièce de **150 488 149 895 o** **sans fiche d'entrée**, donc
**invisible de l'interface de la corbeille**. Go revit ailleurs, dans le cache des toolchains
(`go1.25.0 windows/amd64`), et c'est là que cette version a été bâtie et testée. La règle qui en
sort, déjà écrite avant le fait : **un outil de compilation n'est pas une donnée de travail**, et ce
qui doit survivre se déplace **hors du dossier balayé**.

## Ce qui est monté après la construction du binaire

Le binaire décrit plus haut est bâti depuis `a4e0be1`. **La présente fiche et les présentes notes sont
committées après lui** : l'étiquette `v1.3.4` portera donc un commit **postérieur** à `a4e0be1`, dont
le seul contenu est cette documentation. C'est le même ordre qu'à `1.3.0`, `1.3.1` et `1.3.3`, et la
clé `commit` de `BUILD.json` nomme le commit **construit**, pas le commit de la fiche.

**Conséquence, dite à l'avance** : le CI bâtit ses actifs depuis le commit étiqueté, sur `./cmd/aidros`
— **six cibles** (linux, linux-arm, macos, macos-arm, windows.exe, windows-arm.exe), plus les deux zips
du bundle macOS et `SHA256SUMS`. Le corps de la release est **lu dans ce fichier** (`body_path:
RELEASE_NOTES.md`, `release.yml:137`). Ces actifs contiendront donc cette fiche et ces notes **en plus**
du binaire de ce poste — deux fichiers de documentation, **aucun fichier de code**. Le `sha256` cité
plus haut est celui du binaire de **ce poste** (`./cmd/ajean-memory-test`), pas celui des actifs du CI :
les deux ne coïncident pas, mesure du 23/11 sur `1.2.0`.

⭐ **La révision du commit est bien dans mes octets.** `go version -m` sur le binaire posé rend
`vcs.revision=a4e0be1172c517cabaaa0c6d466ed4386f43db0b`, présent **×2**, et `vcs.time=2026-12-03T17:04:57Z`.
⚠ `vcs.modified=true`, **et la raison est lue, pas supposée** : le module se déclare `+dirty` à cause
des **trois fichiers non suivis** de l'atelier ; le code **suivi** était propre, vérifié par
`git status --porcelain --untracked-files=no`, qui ne rend **rien**. Même forme qu'à la 1.3.3.

**Ce que la fusion apporte et ce qu'elle ne touche pas** : la branche du voisin (`06def49`, « Leger
refactor de l'UI », **cinq fichiers, +355 / −127**) a été **fusionnée et poussée par l'humain à
17:05:20Z** (la demande d'ajout n° 1, `state: closed`, `merged: true`). Elle ne touche **ni le Go, ni
le moteur, ni les presets, ni les données** : gabarit, JavaScript, textes, CSS. **Elle ne touche pas
`07-models.js`**, le fichier du « + » des presets — vérifié, et cette vérification m'a corrigé : je
croyais qu'un filet de la 1.3.3 était accroché à un `#madd[hidden]` que la fusion aurait cassé ;
`madd` **n'existe nulle part**, ni dans cette tête ni dans `v1.3.3`, dans tout le dépôt. Le filet du
« + » est accroché **ailleurs**, et il est **vert**. **Mon souvenir était faux, l'outil l'a tranché.**

## Ascendance

Aidros est un dépôt **distinct** de `nathaninline/ajean` : la scission est actée, les historiques n'ont
plus d'ancêtre commun. Les ports de l'amont s'étudient un par un, pour ce qu'ils apportent **chez nous**.
La branche fusionnée ici vient d'un **contributeur** (`Rod14NL`), et ses mots de commit sont **les siens**,
non relus par moi.
