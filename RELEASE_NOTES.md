# Aidros `1.4.0` — cinq langues d'interface, et la mémoire du projet change de nom

## Vue d'ensemble

Cran du **milieu** après `1.3.4`. **Six commits, 20 fichiers, +17 209 / −72**, comptes relus sur
`v1.3.4..HEAD` au moment de publier. Le chiffre du milieu monte sur le critère du dépôt — il nomme
la **fonction** touchée en profondeur, et ici elle l'est : le dictionnaire de l'interface passe de
deux blocs de langues à **sept**. Les +17 209 lignes ne sont pas du code : `00a-i18n-data.js` fait
aujourd'hui 11 052 lignes pour 639 211 octets.

⭐ **Cette version a joué sous vos pieds une migration que nous n'avions pas encore vue à l'œuvre.**
Le projet s'écrivait `moe-ajean` à **sept endroits** alors que le dossier vise `moe-aidros`. Elle a
été déclenchée par un simple contrôle de binaire, puis mesurée minute par minute — c'est la section
« Ce qui s'est passé sur le poste » plus bas, et c'est aussi le seul point qui reste ouvert.

## Nouveautés

- **Cinq langues d'interface en plus : espagnol, allemand, italien, néerlandais, portugais.** Sept
  blocs de **1 569 clés**, soit `fr en es de it nl pt`. Le sélecteur de langue les propose toutes,
  construit depuis `LANG_NAMES`. `tools/verify-i18n`, joué à la main : **1 568 clés sur 1 568, à
  100 % sur les sept langues**, code 0.
- **La page mémoire sémantique (`/semantic-memory`) est refaite dans la charte de l'application.**
  Elle avait sa propre palette, ses couleurs en dur, sa police système et aucun thème sombre. Elle
  prend maintenant les jetons de `styles.css`, claire par défaut, sombre par `data-theme="dark"`,
  avec la police embarquée. **Le choix du thème est commun aux deux pages** : la mémoire s'habille
  de ce que vous avez choisi dans l'application, et elle suit un changement fait ailleurs.
- **Le projet s'appelle `moe-aidros`, et ses données suivent.** Une migration au lancement déplace
  le registre, les clés des trackers et le champ `project` des archives, sessions et tâches. Sept
  fonctions, branchées dans le démarrage, avec le refus explicite de la collision et du chiffre
  verrouillé.

## Corrections

- **Un filet qui relit une absence, plus un texte anglais.** `TestPreflightSurLeRepli` cherchait la
  chaîne `no such file` dans l'erreur d'un dossier d'accueil inexistant. Cette erreur est celle du
  **système** : son texte change avec la langue de la machine. Sur un Windows francophone, elle dit
  « Le fichier spécifié est introuvable ». Le filet est passé au test `os.IsNotExist(err)`, ce que
  font déjà les autres filets du paquet : **une ligne de code**. Ce rouge était **spécifique à
  Windows** — le CI tourne sur Linux et macOS, il ne pouvait pas le voir.
- **Un filet qui n'était pas au dépôt.** Le garde des langues tournait sur le disque de fabrication,
  avait rendu son verdict, et `git ls-files` le rendait muet : le CI ne l'avait **jamais joué**.

## Évolutions techniques

- **Trois filets lisaient une liste fermée de langues, et accusaient des valeurs justes.** Le garde
  du pont reconnaissait `fr|en|it|es|ru|de` — le néerlandais et le portugais ressortaient « sans
  bloc », et le russe, que le dépôt n'a jamais eu, y traînait. Le garde de la marque ne reconnaissait
  que `fr|en` : les 45 valeurs de chacun des cinq blocs tombaient dans le compte anglais. Le garde
  des questions moteur attendait 2 occurrences « une par langue » et en trouvait 7. **Les trois
  lisent maintenant la forme du fichier**, comme le faisait déjà `tools/verify-i18n`.
- **Le millésime est écrit six fois, pas trois.** `run.go`, et dans chaque `versioninfo.json` la
  chaîne lisible **et** la version fixe — deux clés `Patch` par fichier. DIX remplacements, à taille
  égale octet pour octet, fins de ligne mixtes préservées (CR 10/LF 37 et CR 38/LF 38 relus
  identiques après). Les quatre ressources Windows régénérées **avec leur icône** : 28 968 et
  29 008 octets, pas les 1 084 octets d'une régénération sans icône.
- **Le millésime se discriminate dans le binaire.** `1.4.0` en UTF-16 (la ressource Windows) : 2
  occurrences. `1.3.4` en UTF-16 : 0. Les cinq langues sont dans ce binaire : le libellé du moteur
  interrogé 8 fois, `LANG_NAMES` 5, et les chaînes néerlandaise, allemande et italienne une fois
  chacune.

## Fait neuf, mesuré, qui regarde la pratique du millésime

Le **cran du milieu** se décide sur un critère, pas sur un sentiment : il monte quand une **fonction**
est touchée en profondeur. Cinq langues ne sont pas trois correctifs de plus — le dictionnaire passe
de deux blocs à sept, et trois gardiens du dépôt ont dû être corrigés pour accepter ce qui était
juste. Le 24 novembre, `1.2.0` est monté sur ce même critère.

Et une règle que je m'imposais s'est dissoute sous la mesure : je croyais, mesuré sur quarante titres
de commit, que le dépôt écrivait ses titres **sans accents**. Rejoué en sensible à la casse : **20
titres accentués sur 40**. La règle ne sortait pas de la pratique du dépôt, elle sortait d'un motif
cassé — `-match` est insensible à la casse en PowerShell, et la plage d'accents utilisée y attrape le
`i` minuscule. Le signal que je n'avais pas vu : mes deux listes comptaient 59 entrées pour 40 titres.

## Compatibilité matérielle

Rien de neuf côté matériel : cette version ne touche **aucun paquet moteur**. Le moteur épinglé reste
`0.1.72`, le contrôle `0.1.72`, la source `0.2.24`, llama.cpp `b12257` — relus dans le manifeste et
dans `LLAMA_CPP_VERSION` à la tête publiée, inchangés depuis `1.3.3`. Les cinq moteurs par carte
(RDNA2, RDNA3, RX 9070, CUDA 12, CUDA 13) sont ceux de la version précédente.

## Compatibilité logicielle

- Go `1.25.0`, build `windows/amd64`, `CGO_ENABLED=0`, `-trimpath -s -w`, cible `cmd/ajean-memory-test`
  pour le binaire portable de fabrication. Le CI, lui, bâtit `cmd/aidros` sur ses six cibles.
- Le rouge `TestPreflightSurLeRepli` est **corrigé** : la suite est redevenue muette sous Windows,
  ce qui n'était plus le cas depuis la mi-novembre.
- ⚠ Un test, `TestMigrationSlugProjetMoeSurLaCopieReelle`, **n'est pas dans le dépôt** : il vit dans
  les 47 lignes non commitées du fichier sur le disque de fabrication, gardées par une variable
  d'environnement qui n'existe pas à la tête publiée. **Il saute donc au CI.** Sa place — commitée
  ou sortie de l'atelier — reste à trancher par l'humain.

## Validation

- `gofmt -l` **muet** sur `internal`, `cmd`, `tools` (0 fichier).
- `go vet ./...` **muet** sous Windows **et** sous `GOOS=linux` (avec `CGO_ENABLED=0`, la mesure
  comparable au build).
- **Suite complète : `ok 157 s`, 0 FAIL, 0 panic, 0 SKIP.**
- **Les dix gardes du millésime, en `-count=1 -v`, la liste relue et non le seul `ok`** : 10
  exécutions, 10 réussies, 0 échec. La leçon de novembre appliquée — un motif de sélection qui ne
  sélectionne rien rend aussi `ok`.
- `tools/verify-i18n` : 1 568 clés sur 1 568, 100 % sur les sept langues, code 0. `node --check` :
  code 0. `go generate ./...` : code 0, ressources à leur taille attendue.
- `ui/index.html` régénéré par le générateur, pas édité à la main : 1 566 628 octets, 7 blocs de
  langue, 0 caractère de remplacement.
- Le garde-fou du préambule passe : 12 361 caractères contre la borne 12 500. **Inchangé** — les
  cinq langues sont de l'interface, pas des schémas d'outils.
- **La paire est vérifiée sur ce binaire lui-même**, ce que `1.3.1` et `1.3.4` n'avaient pas pu
  faire : après la relance, `/api/status` rend `1.4.0`, état `active`, santé vraie, `load_error`
  vide, `warn` **vide**, et le preset du moteur épinglé reconnu sans avertissement.
- Les quatre tests qui nomment `BUILD.json` ont été relus **avant** d'écrire cette fiche : aucun ne
  lit celui de la racine pour son contenu, donc cette fiche n'en casse aucun. Mesuré, pas espéré.

## Performances

Aucun gain de débit n'est revendiqué : cette version ne change ni le moteur ni ses leviers.

Seul coût mesuré, et il est réel : l'interface embarque cinq blocs de langues de plus. Le fichier
dictionnaire fait 639 211 octets pour 11 052 lignes, et la page générée 1 566 628 octets. Elle est
servie **compressée** (gzip), une fois. Mesuré en novembre sur deux langues, le passage de deux blocs
à sept coûtait environ +37 % sur la partie compressée — faisable, et payé une fois par chargement.

## Ce qui s'est passé sur le poste, et ce qui reste ouvert

⭐ **Contrôler le binaire a déclenché la migration sur les données réelles.** `--version` exécute le
`main()` de l'application : le `1.4.0` a donc joué la migration en passant, ce que personne n'avait
prévu.

- **11:44** — `data\memory\moe-ajean` disparaît, `moe-aidros` apparaît avec 184 fichiers. La scission
  de la mémoire en deux dossiers, ouverte depuis le 27 novembre, **se referme**. Rien n'est perdu :
  170 pages, **aucune page orpheline**.
- **11:58** — `moe-ajean` est **recréé** par l'instance alors en service, dont le binaire ne contenait
  pas la migration : elle relisait l'ancien nom disparu et le réécrivait.
- **12:03** — relance sur le `1.4.0`. Le bac neuf a repris, les pages et les trackers sont revenus.

⚠ **Ce qui reste ouvert, mesuré et non tranché.** `data\memory\moe-ajean` est encore là : 4 fichiers,
dont la page de mémoire de cette séance et un index de 305 octets qui ne cite qu'une ligne. Le grand
bac, lui, n'a pas cette page. **Rien n'est écrasé, tout est relisible** — mais l'écart ne se referme
pas tout seul, et ce n'est pas une suppression à improviser.

## État sur le poste de fabrication

`C:\ProgramData\Ajean v20.1 maj Cresius\aidros-1.4.0.exe`, 18 627 584 octets, SHA-256
`DB5CDA39…CAF80`, FileVer et ProdVer `1.4.0` relus dans la ressource du fichier posé, `aidros 1.4.0`
rendu par `--version`. **Le neuf n'écrase pas l'ancien** : le `1.3.4` en service (18 056 704 octets,
SHA `66D9FDA8…`) a été relu **inchangé** après la pose, et son existence testée avant. Le binaire est
bâti **depuis la tête commitée**, la garde de l'arbre étant jouée et son résultat affiché, pas
supposé. L'instance en service relue à l'octet : pid 44548 sur le `1.4.0`, démarrée 4 décembre
12:03:28 ; le moteur, pid 27744, python 3.12.15 du paquet `strata-0.1.72-hip`.

## Ce qui est monté après la construction du binaire

Cette fiche suit le commit du millésime, comme à l'ordinaire : elle ne contient **aucun fichier de
code**, seulement les deux pièces de documentation. L'étiquette `v1.4.0` se pose **sur ce commit**,
et le CI de `release.yml` bâtit ses six cibles depuis cette tête. Ce que ça coûte, dit d'avance : le
SHA des actifs publiés ne sera pas celui du binaire de fabrication, et **le SHA publié se date** —
déplacer l'étiquette change les actifs.

⚠ Et un précédent à ne pas croire normal : **`v1.3.2` n'a jamais été étiquetée ni publiée**, elle ne
vit que dans les notes de la `1.3.3`.

## Ascendance

Aidros est un dépôt **distinct** de `nathaninline/ajean` : la scission est actée, les historiques
n'ont plus d'ancêtre commun. Les ports de l'amont s'étudient un par un, pour ce qu'ils apportent
**chez nous**. La publication se fait sur `Cresius34/aidros` — `origin` et `upstream` sont des
remotes de lecture, et `origin` est un piège que le dépôt s'est déjà joué.
