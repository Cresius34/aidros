# Aidros `1.3.4` — l'interface s'allume en sombre, le filtre du menu et les filets ROCm portables

## Vue d'ensemble

Cran de **correction** après `1.3.3`. **Six commits, 23 fichiers, +1 061 / −543**, comptes relus
sur `v1.3.3..HEAD` au moment de publier.

⭐ **Cette fiche réécrit celle publiée à 18h37 sous le même millésime.** `v1.3.4` était **déjà posée**
(étiquette annotée sur `9bec65f`, release publiée avec ses actifs). Les deux tranches ajoutées depuis —
le thème sombre par défaut et les captures — ne sont pas un nouveau millésime, elles **complètent**
celui-ci. L'étiquette est donc **re-écrite** sur le commit de la présente fiche, et le CI rebâtit ses
six cibles depuis cette tête. Ce que ça coûte, nommé : **les compteurs de téléchargements des actifs
remplacés** (1 et 2, relus à l'API). Ce que ça rapporte : une release qui contient ce qu'elle annonce.

| | avant | après |
|---|---|---|
| **thème par défaut** | **clair** | **sombre** — sans écraser le choix de qui a déjà réglé |
| anti-flash au premier chargement | écrivait `light` avant toute feuille de style | écrit `dark` |
| captures des README | 1 440×960, thème clair, millésime d'avant | **2 880×1 920**, **thème sombre**, `1.3.4` |
| réglages du menu latéral | onze sections à parcourir à l'œil | **un filtre**, qui ne laisse vivre que ce qui correspond |
| sections | une liste à plat | **rangées en groupes séparés**, chacune avec son **icône** et sa **couleur** |
| jauges GPU et RAM | une couleur, la même pour toutes | **ambre dès 75 %, rouge dès 90 %** |
| filets ROCm sous Windows | **rouges sous Linux et macOS** | **portables** : les mêmes cas se jouent sous les trois systèmes |
| taille du binaire de ce poste | 18 056 704 o (`1.3.4` du 3 18:47) | **18 056 704 o — identique** |
| identité Windows du binaire | `1.3.4` | `1.3.4`, en version lisible **et** en version fixe |
| moteur MoE épinglé | 0.1.72 (source 0.2.24) | **inchangé** : 0.1.72, source 0.2.24 |

⭐ **Le millésime du moteur ne bouge pas dans cette version** : `moteur_epingle`, `control_epingle`
valent toujours **0.1.72**, `source_epinglee` toujours **0.2.24** (`moe_windows_manifest.json:2-5`,
relu). Cette release ne change **rien au moteur**, seulement à l'application qui le pilote.

⭐ **Taille identique, et c'est normal, dit au lieu d'être tu.** Deux tranches d'interface et un fichier
de test de 147 lignes **ne changent pas** la taille de l'exécutable de ce poste : **le Go ajouté est du
code de test, il n'entre pas dans le binaire**. Le `sha256` change en revanche (`2747A930…` contre
`66D9FDA8…`) : le commit incrusté change.

## Nouveautés

- ⭐ **L'application s'allume en sombre.** Trois endroits portaient le clair comme défaut, et **un seul
  oublié fait clignoter l'autre variante au premier chargement** :
  - `index.tmpl.html:1044` — le script anti-flash, joué **avant toute feuille de style** ;
  - `01-theme.js:19` — `initTheme()` à la lecture du `localStorage` ;
  - `02-prefs.js:104` — `savePrefs()`, qui écrivait `'light'` **quand aucune préférence n'est encore
    enregistrée**.
  **La valeur enregistrée passe toujours avant le défaut** : un poste qui avait choisi le clair le
  garde, et c'est tenu par un filet (`TestThemeSombreNeReniePasLaPrecedenteFaveur`). `applyTheme`
  continue de compter le suffixe `-dark` comme sombre, pour les identifiants des versions d'avant.
  **Le CSS n'avait rien à suivre** : il suit déjà l'attribut posé par le JS. Le fichier embarqué est
  **regénéré** par `go generate`, pas édité à la main.
- **Un filtre des réglages du menu latéral.** Un champ de recherche en tête de colonne. La saisie ne
  garde que les lignes dont le texte correspond, et **ouvre leurs sections** ; un titre de section ou
  une étiquette de groupe qui correspond **garde toute sa carte**. Le texte est **normalisé : sans
  accents et sans casse** (`sideNorm`, NFD puis suppression des diacritiques), donc « voix » trouve
  « VOIX » et « Voix ». **Les infobulles d'aide sont exclues de la recherche** — le fichier le dit
  lui-même : « elles sont longues et feraient correspondre presque tout ».
- **« Tout replier »**, le bouton qui remet toutes les sections en position fermée.
- **Les sections rangées en groupes, avec leur icône et leur couleur.** Onze sections portent désormais
  un attribut `data-sec` (device, config, presets, engine, tools, voice, tasks, api, bridge, look,
  settings) ; des séparateurs marquent les passages d'un groupe à l'autre ; chaque section a sa
  **pastille d'état colorée**.
- **Les jauges GPU et RAM disent le danger.** `barLvl` (dans `05-status.js`) rend **ambre à partir de
  75 %, rouge à partir de 90 %**, aux **deux** jauges — la VRAM et la RAM. Avant, une jauge à 97 % et
  une jauge à 5 % se ressemblaient.
- **Les captures des deux README refaites** : `docs/ui-fr.png` 142 035 → **179 597 o**, `docs/ui-en.png`
  139 624 → **175 138 o**, en **2 880×1 920** (le 2× de l'affichage 1 440×960, donc net sur un écran à
  haute densité), en **thème sombre**, sur le millésime **1.3.4**. Les deux README ne portent qu'**une
  ligne** de changement chacun : **la légende**. Le chemin et le nom sont inchangés, donc l'image
  s'affichait pendant que son texte mentait ; la légende est le seul endroit qui disait quelque chose.

Le filtre tient dans **un fichier JavaScript neuf de 121 lignes** (`03g-side-sections.js`), plus 10
lignes de textes, 87 lignes de CSS et 258 lignes de gabarit. **Aucune ligne de Go de production n'est
touchée par cette partie** : c'est de l'interface, rien du serveur.

## Corrections

- ⭐ **Les cas ROCm Windows étaient importables sous Linux et macOS.** Le filet
  `TestROCmWindowsVersionsLisentLesDossiers` posait **sept racines Windows écrites en dur**
  (`C:\\Program Files\\AMD\\ROCm\\7.1\\bin`). La fonction testée lit le millésime dans **le nom du
  dossier parent**, par `filepath.Dir` et `filepath.Base`, qui suivent **le séparateur du système qui
  exécute**. Sous Linux et macOS, le anti-slash n'est pas un séparateur : le dossier parent se lit
  « . », la regex de millésime ne mord pas, la fonction rend **une liste vide**. Résultat mesuré :
  **les quatre cas à résultat non vide échouaient, les trois cas à résultat vide passaient.** Corrigé
  par `racineRocm`, qui **joint** la racine à partir de ses segments ; **les valeurs attendues sont
  inchangées** (`6.4,7.1` / `7.1,10.0` / `7.2.1` / `6.4`, et vide pour « dossier sans millésime »,
  « rien », « liste vide ») — c'est le chemin qui change, pas le verdict.
- **Le garde-fou du garde-fou**, posé dans le même fichier : une **garde sur la table elle-même**, avant
  les assertions. Une racine qui porterait un anti-slash sous un système à barre oblique, ou qui ne
  porterait **aucun** séparateur, fait **rougir** le test au lieu de lui faire rendre une liste vide.
  Sans elle, la même table cassée plus tard se croirait vérifiée **sur des zéros**.

## Évolutions techniques

- ⭐ **Le filtre masque par une classe (`.flt-hide`), jamais par l'attribut `hidden`**, et le fichier en
  dit la raison : « celui-ci appartient à l'application (`#bridge-details` se montre seul quand
  `/api/bridge` répond), le filtre ne doit pas le défaire ». La section que l'application n'affiche pas
  est **sautée**, pas masquée.
- **L'état ouvert / fermé de chaque section est rangé dans `localStorage`** (`aidros-side-open`) à chaque
  bascule et **relu au chargement**. Les attributs `open` du gabarit ne sont que l'état par défaut.
  **Pendant un filtrage, rien n'est mémorisé** : à l'effacement du champ, chaque section retrouve
  **l'état d'avant** (le mécanisme `SIDE_FILTER_SNAPSHOT`).
- **Les groupes de réglages devenus vides se masquent** : une carte qui ne contient plus aucune liste
  vivante disparaît avec elle, et le contenu hors carte (avis, notes) suit le même sort.
- **Un fichier de test neuf : `theme_defaut_sombre_test.go`, 147 lignes, deux tests.** Il lit les
  **fichiers source** (le gabarit, les deux JavaScript, la feuille de style avec ses deux formes de
  sélecteurs et son `color-scheme`). **Il a d'abord mordu ses propres défauts, trois, avant de mordre le
  code** : un index de balise pris comme position absolue dans le fichier (découpage qui panique), un
  motif qui ne collait pas au `dark?` du code, et **une garde qui interdisait `[data-theme="light"]`
  alors que le JS le pose bel et bien** (pour les versions d'avant dont l'identifiant finit par `-light`).
  **Sept contre-épreuves, sept rouges**, puis les quatre fichiers rétablis au SHA-256.

## Fait neuf, mesuré, qui regarde la pratique du millésime

⭐ **Le module Go se déclare `1.3.5` alors que l'application est `1.3.4`.** `go version -m` sur le binaire
de cette fiche rend :

```
mod  github.com/cresius34/aidros  v1.3.5-0.20261203203222-7ba5cfbcbf50+dirty
```

Le module invente **le millésime du dessus, en pseudo-version, parce que l'étiquette `v1.3.4` est déjà
posée plus bas dans l'histoire** : dès que HEAD la dépasse, Go compose
`v<étiquette+1>-0.<horodatage>-<commit>`. Le millésime **qui se lit dans l'application** reste `1.3.4`
(`const Version` de `run.go`, relu par `aidros-1.3.4-7ba5cfb.exe --version` → « aidros 1.3.4 », code 0).
**Les deux chiffres coexistent et ne se contredisent pas** : l'un est l'étiquette Go du module, l'autre
l'identité de l'application. **Ça n'était jamais arrivé, parce que l'étiquette n'avait jamais été
déplacée sous un HEAD plus haut.**

## Compatibilité matérielle

**Aucune table de puces n'est touchée** par cette version. La détection ROCm ouverte à `1.3.2` et
l'avis de divergence ajouté à la `1.3.3` restent tels quels, inchangés. Les deux tranches ajoutées sont
du JavaScript, du CSS, un gabarit, deux PNG et un fichier de test : **elles ne lisent aucune carte**.

## Compatibilité logicielle

- **Go 1.25.0** pour ce binaire (relu dans les octets par `go version -m`).
- **Le build portable refuse `--port`** et le dit : « commande désactivée dans cette version parallèle :
  --port ». Son port se règle **par l'environnement** — `AJEAN_UI_PORT` pour l'interface,
  `AJEAN_ENGINE_PORT` pour le moteur. Utile à qui veut en démarrer **une seconde copie à côté** de celle
  qui tourne : c'est exactement comme cela que cette version a été testée.
- **Le dossier de données se déduit de la position de l'exécutable**, pas d'une variable
  d'environnement : une copie posée dans un dossier à elle écrit ses données à côté d'elle. C'est ce qui
  permet d'essayer une version **sans toucher** à l'instance et à la mémoire de la vraie.

## Validation

Ce qui a été **exécuté** sur la tête publiée `7ba5cfb`, et ce qui ne l'a pas été :

- `gofmt -l` : **muet sur les deux fichiers Go touchés** et **muet sur tout le paquet `internal\\aidros`**
  (zéro fichier cité). `go vet ./...` : **muet**.
- **`node --check` sur les trois fichiers JavaScript touchés** (`01-theme.js`, `02-prefs.js`,
  `00a-i18n-data.js`) : **code 0, sortie muette aux trois**.
- ⭐ **La suite complète, rejouée en `-count=1`, DEUX FOIS** : `ok 138,151 s` en mode silencieux, puis
  **`ok 137,603 s` en mode verbeux, avec le comptage relu ligne à ligne : 948 `=== RUN`, 921 PASS,
  0 FAIL, 27 SKIP, 0 panic, 0 « not empty »**. Les deux tests du thème y sont **nommés et verts** :
  `TestThemeSombreParDefautAuxTroisEndroits` PASS, `TestThemeSombreNeReniePasLaPrecedenteFaveur` PASS.
  Le garde-fou du préambule `TestSystemPromptStaysLean` : **PASS**.
- ⭐ **CI GitHub joué SUR CETTE TÊTE**, relu à l'API : exécution `ci` **n° 43** sur `7ba5cfb`,
  `completed` / `success`, de **20:59:12Z à 21:03:47Z**, deux emplois relus **étape par étape** —
  `test` (ubuntu) avec gofmt, go vet, go build, `go test ./...`, staticcheck et la **cross-compile des
  cibles de release** ; `macos` (macos-latest) avec go vet et `go test ./...`. **Aucune annotation rouge.**
- ⭐ **CE QUE CE CI RÉPOND, À UNE QUESTION QUE JE ME POSAIS** : mon filet du thème lit les fichiers
  **source par leur nom** (`index.tmpl.html`, `js/01-theme.js`, `js/02-prefs.js`, `styles.css`). Un filet
  qui dépend d'un nom de fichier peut casser selon le système. **Il ne casse pas : il est vert sous Linux
  et sous macOS, sur le vrai CI** — sa portabilité est répondue, pas supposée.
- **La preuve que le thème est bien dans le binaire, appariée et peu coûteuse** : l'identité du fichier
  embarqué, lue des quatre côtés.

  | | identité de `ui/index.html` |
  |---|---|
  | `git show a4e0be1:…` (le binaire **en service**) | `F6719F8C1F5C…`, 1 107 932 o — **exactement** l'identifiant rendu par `/api/status` |
  | `git show af36591:…` (le thème) | `584813FC7F8C…`, 1 107 942 o |
  | HEAD `7ba5cfb` (le binaire de cette fiche) | `584813FC7F8C…` |

  **Donc : ce qui est servi aujourd'hui est l'UI d'avant le thème sombre ; le binaire de cette fiche
  porte l'UI du thème sombre.**
- **La consigne du 28/11 (pas de commentaires dans le code de production) est tenue, mesurée** : mes deux
  commits ajoutent leurs lignes de commentaire **dans le fichier de test**, **zéro dans le code de
  production**.
- **Les fichiers sont propres à la forme** : **LF pur** sur les JavaScript, le CSS, le gabarit, le fichier
  généré et les présentes notes ; `BUILD.json` en **CRLF 36/36** (c'est le fichier, pas mes lignes) ;
  **pas de BOM** ; **0 caractère corrompu** ; relu **comme du JSON** (34 clés).

## Performances

**Aucun chemin de calcul n'est touché** : pas de prompt, pas de réglage de calcul, pas de moteur. Ce qui
se mesure ici :

- **Taille du binaire : inchangée**, 18 056 704 o (voir plus haut pourquoi c'est normal).
- **Le thème et le filtre sont entièrement du côté du navigateur** : **aucun appel réseau** ajouté,
  aucune route d'API touchée.
- **Coût mesuré du filtre, côté interface** : de **44 à 22 éléments** interactifs sur « bridge », de 44 à
  16 sur un mot qui ne trouve rien. C'est le geste voulu, pas une perte.
- ⚠ **Ce nombre d'éléments n'est pas une horloge** : il **monte tout seul** pendant que l'application
  charge ses données (44 à l'ouverture, 72, puis 90 plus tard, sans qu'on y touche). Mes quatre essais de
  « tout replier » ont été lus sur ce chiffre, **ils ne prouvent donc rien**.

## Ce qui n'est pas là, dit franchement

- ⭐ **LE FAIT QUE J'ÉCRIVAIS FAUX, ET QUE LA MESURE A CORRIGÉ.** La version précédente de ce fichier
  affirmait : « *un filet lit `RELEASE_NOTES.md`, donc la version d'avant ne suffisait pas* ». **C'est
  faux.** `git grep -ni RELEASE_NOTES` sur tous les fichiers de test rend **deux lignes, et aucune n'est
  une lecture** : `marque_os_test.go:165` ne fait que **nommer** le fichier dans sa **chaîne d'erreur**
  (pour dire où le changelog doit vivre) et `donnees_pas_consignes_test.go:57` le cite dans un
  **commentaire**. **Aucun test n'ouvre ce fichier.** J'avais écrit ça à 19h25 sans vérifier. La phrase
  était vraie dans mon **intention** (je voulais que la seconde suite soit jouée **après** les fiches) et
  **fausse dans son fait**. Elle est corrigée ici au lieu d'être resservie.
- ⭐ **UN PANIC DANS LA SUITE VERBEUSE, NON REPRODUIT, INSTRUIT PLUTÔT QU'EFFACÉ.** Le premier jeu verbeux
  s'est arrêté sur `panic: interface conversion: interface {} is nil, not []interface {}` à
  `parallel_peer_test.go:399`, dans `TestBridgeDeclaresItselfOnlyAcrossTheCanal` — qui faisait **passer**
  la suite silencieuse. J'ai compté **692 exécutions et 0 PASS** : le fichier s'était arrêté au panic, et
  j'ai pu croire à un rouge. Instruit en quatre temps : **(a)** rejoué **seul**, il passe en 0,11 s ;
  **(b)** rejoué seul **dix fois** (`-count=10`), `ok 1,040 s`, dix fois vert ; **(c)** son origine est
  **lue** : `git log -S` sur son nom le fait remonter à `e956522` (21/11) et `git diff --name-only
  af36591^..7ba5cfb` ne cite **aucun** fichier du pont — **mes deux commits ne le touchent pas** ;
  **(d)** la suite verbeuse **rejouée intégralement ne rend plus aucun panic** : 948 exécutions, 921
  réussies, 0 échec. **Verdict, prudent et nommé : course**, dans la famille des accidents de ce poste
  (`os.Rename` sur dossier temporaire le 3/12, même registre), sur un test qui ne m'appartient pas. Les
  lignes 388 et 399 lisent `vus[0]["messages"]` / `vus[1]["messages"]` en supposant **la clé présente** ;
  si la requête n'a pas été captée, le type est `nil` et la conversion panique. **Ce n'est pas corrigé
  ici** (aucun ordre reçu), **c'est nommé.** Deux leçons qui en sortent : **un compte qui tombe à 0 PASS
  n'est pas une mesure, c'est le signe que le jeu s'est arrêté** ; et un panic dans un jeu verbeux ne
  contredit pas un `ok` silencieux — il faut rejouer avant de conclure dans un sens ou dans l'autre.
- ⭐ **« Tout replier » n'est pas prouvé.** Quatre clics, quatre mesures, **aucune ne tranche**, pour la
  raison nommée plus haut : le compteur dont je me servais bougeait tout seul. Ce qui est établi, c'est le
  **terrain** (les onze sections sont bien des enfants directs de `#side-main`, le bouton appelle bien la
  fonction, la fonction écrit bien `open = false`) ; **le résultat à l'œil reste à juger**. Ce n'est pas
  un défaut constaté, c'est **une absence de preuve**, et elle est dite au lieu d'être comptée comme un
  succès.
- **Le dépôt n'a aucun banc pour son interface.** `node --check` prouve la **syntaxe**, pas le
  comportement. Tout ce qui, dans cette version, est JavaScript, CSS et gabarit s'est jugé **à la main
  dans le navigateur** — le filtre oui, le repli non, **et le thème ne sera jugé à l'œil qu'après la
  bascule**, puisqu'il n'est pas encore en service.
- **Une installation neuve du build portable refuse de démarrer tant que l'encodeur n'est pas dans son
  dossier.** ⚠ **Ce n'est pas une régression de cette version, et la preuve est appariée** : le **1.3.3
  en service mourait de la même garde, au même octet** (132 o d'erreur) dans le même dossier isolé. Le
  défaut est **antérieur** ; il est nommé ici parce que je l'ai rencontré, pas parce qu'il est neuf.
- **La voie ROCm de llama.cpp n'a toujours pas abouti sur ce poste** : le paquet ne livre pas ses
  bibliothèques, la sonde refuse (`hipblas.dll` dans le dossier du binaire **et** le `bin` ROCm au PATH).
- **Le mode « compilé » n'installe toujours rien**, et **`aidros update` reste court-circuité** sur ce
  poste : la release vaut pour une machine qui installe depuis GitHub.

## État sur le poste de fabrication

**L'application en service est un `1.3.4`, mais celui d'AVANT le thème sombre**, et c'est mesuré des deux
côtés : `/api/status` du port 18090 rend `"version":"1.3.4"`, **`"ui":"f6719f8c1f5c"`**, état `active`,
santé vraie, preset `FLASH NEXT SWIFT 1.5 IQ3_S ABLITERATED · HIP 0.1.72`, **`warn` vide**. Le pid qui
écoute 18090 est le **42784**, lancé le 3 décembre **19:49:39** sur `aidros-1.3.4.exe`, le binaire bâti
depuis `a4e0be1`. **La preuve est appariée** : cet identifiant `f6719f8c1f5c` est le sha256 de
`git show a4e0be1:internal/aidros/ui/index.html`, **pas** celui de HEAD (`584813fc7f8c`). **Le thème
sombre par défaut n'est donc pas en service sur ce poste tant que la bascule n'est pas faite** — elle est
**à la main de l'humain**.

**Le neuf est posé À CÔTÉ, jamais par-dessus, et son nom porte son commit** :
`aidros-1.3.4-7ba5cfb.exe`, 18 056 704 o, sha256 relu **identique de bout en bout**
(`2747A930…` à l'atelier et à la racine). ⭐ **Deux exécutables du même millésime coexistent sur ce poste,
avec la même taille et un sha différent** : sans le commit dans le nom, les distinguer demandait de hacher
les deux à chaque fois.

`aidros-1.3.4-7ba5cfb.exe --version` rend **`aidros 1.3.4`**, code 0 — l'appel est **limité à
`--version`**, qui court-circuite avant la migration et avant le verrou exclusif de `bddtchat.db` (512 Mo).
**Le neuf n'a pas été lancé : il attend.** ⭐ **Rien n'a été arrêté** : le pid 42784 est resté en vie
pendant toute la séance, et `/api/status` a rendu le même pid et le même `version` à chaque vérification,
après la pose comme avant. **La paire (fiche + exécutoire en service) n'est PAS vérifiée pour le binaire
de cette fiche** ; elle ne le sera qu'après la bascule.

**Retour arrière** : à la racine, `aidros-1.3.4.exe` (18 056 704 o, sha `66D9FDA8…`, **en service**) et
le neuf de cette fiche. ⚠ **La racine de ce poste se fait purger sans journal, et elle a encore bougé
pendant cette séance** : `aidros-1.3.3.exe` y était à 19:40, il n'y était plus à 23h. Sa fiche de corbeille,
**lue au format et non supposée**, date l'effacement : **3 décembre 18:53:45 UTC, soit 19:53:45 ici** (le
`FILETIME` d'une fiche `$I` est **en UTC, il se convertit** — ma première phrase opposait 17:49 et 18:49 comme
si l'un mentait, c'étaient **les deux écritures du même instant**). ⭐ **Et ce chiffre colle avec ma propre
mesure, ce qui me corrige : je l'ai vu présent à 19:40, parti à 23h — l'intervalle est bon.**
⭐ **Rejoué et réparé — la garde écrite la veille est appliquée le lendemain** : les deux pièces sont
désormais **relues au sha** dans un dossier qui ne se fait pas purger, `data\retours-arriere\` —
`aidros-1.3.3.exe` 18 044 416 o sha `0FDECE11…`, `aidros-1.3.2.exe` 18 038 784 o sha `85E31535…`, **les deux
sha identiques à ceux que nommait la fiche `1.3.3`**. Mêmes départs relus par les mêmes fiches, en heure
locale : `aidros-1.3.0.exe` parti ce matin à **07:39**, `aidros-1.3.1.exe` le 2 décembre à **22:40**.
**La leçon, en une ligne : mesurer la racine ET la dater, et garder un retour arrière avec sha relu dans un
dossier de son nom.**

## Ce qui est monté après la construction du binaire, et ce que déplacer l'étiquette veut dire

Le binaire décrit plus haut est bâti depuis **`7ba5cfb`**, la tête publiée. **La présente fiche et les
présentes notes sont committées après lui** : l'étiquette portera donc un commit **postérieur**, dont le
seul contenu est cette documentation. C'est le même ordre qu'à `1.3.0`, `1.3.1` et `1.3.3`, et la clé
`commit` de `BUILD.json` nomme le commit **construit**, pas le commit de la fiche.

⭐ **L'étiquette `v1.3.4` était déjà posée, et elle se DÉPLACE.** Relu avant d'agir : c'est un **objet
annoté** (`git cat-file -t 9a04e11` → « tag », pas « commit ») qui visait `9bec65f`, le commit des fiches
du 1.3.4 publié à 18h37. La release **468181384** était publiée avec ses actifs, construits depuis cette
tête (relus à l'API : six cibles plus deux zips, uploadés par `github-actions[bot]` à 18:37:37Z).
**Donc cette fiche ne crée pas une nouvelle release, elle republie la même** : l'étiquette est réécrite
sur le commit de ces fiches, le CI déclenché par un tag `v*` bâtit ses **six cibles** (linux, linux-arm,
macos, macos-arm, windows.exe, windows-arm.exe) plus les deux zips du bundle macOS et `SHA256SUMS`, et
**remplace les actifs**. Le corps de la release est **lu dans ce fichier** (`body_path: RELEASE_NOTES.md`,
`release.yml:137`). **Ce qui est perdu dans l'opération, nommé : les compteurs de téléchargements des
actifs remplacés** (1 et 2, relus).

Le `sha256` cité plus haut est celui du binaire de **ce poste** (`./cmd/ajean-memory-test`), pas celui des
actifs du CI (`./cmd/aidros`) : les deux ne coïncident pas, mesure du 23/11 sur `1.2.0`. **Le SHA publié
se date : il vaut pour le commit étiqueté, pas pour le millésime.**

**⭐ La révision du commit est bien dans mes octets.** `go version -m` sur le binaire posé rend
`vcs.revision=7ba5cfbcbf50422b391e84d089944c2b94b92988` et `vcs.time=2026-12-03T20:32:22Z`.
⚠ `vcs.modified=true`, **et la raison est lue, pas supposée** : le module se déclare `+dirty` à cause des
entrées **non suivies** de l'atelier ; le code **suivi** était propre, vérifié par
`git status --porcelain --untracked-files=no`, qui ne rend **rien**.

**Ce que la fusion du canal apporte et ce qu'elle ne touche pas** : la branche du voisin (`06def49`,
« Leger refactor de l'UI », **cinq fichiers, +355 / −127**) a été **fusionnée et poussée par l'humain à
17:05:20Z** (la demande d'ajout n° 1, `state: closed`, `merged: true`). Elle ne touche **ni le Go, ni le
moteur, ni les presets, ni les données** : gabarit, JavaScript, textes, CSS. **Elle ne touche pas
`07-models.js`**, le fichier du « + » des presets — vérifié, et cette vérification m'a corrigé : je
croyais qu'un filet de la 1.3.3 était accroché à un `#madd[hidden]` que la fusion aurait cassé ; `madd`
**n'existe nulle part**, ni dans cette tête ni dans `v1.3.3`, dans tout le dépôt. **Mon souvenir était
faux, l'outil l'a tranché.**

## Ascendance

Aidros est un dépôt **distinct** de `nathaninline/ajean` : la scission est actée, les historiques n'ont
plus d'ancêtre commun. Les ports de l'amont s'étudient un par un, pour ce qu'ils apportent **chez nous**.
La branche fusionnée ici vient d'un **contributeur** (`Rod14NL`), et ses mots de commit sont **les siens**,
non relus par moi.
