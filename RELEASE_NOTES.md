# Aidros `1.3.0` — le nom du produit entre partout, celui d'hier reste lu

Un cran de **fonction** après `1.2.0`, sur l'ordre de l'humain : « **1.3.0** ». La campagne
qui l'justifie n'a pas ajouté une feature, elle a changé **le nom que la machine emploie
pour elle-même**, du chemin du module Go jusqu'aux clés du navigateur : **41 commits**,
**232 fichiers touchés**, +10 932 / −4 602. Comptes **relus sur `aidros/main` au moment de
publier** : la première mouture de ces notes disait 34 commits, 215 fichiers, +10 181 / −4 216,
prises sept commits plus bas. Un chiffre de changelog se re-mesure, il ne se recopie pas.

## Les gains, chiffrés

| | avant | après |
|---|---|---|
| chemin du module Go | `github.com/Cresius34/ajean` | `github.com/cresius34/aidros` |
| dossiers du paquet | `internal/ajean` | `internal/aidros` |
| fichiers du mode, renommés | `jean_*.go`, `20-jean-avatar.js`… | `aidros_*.go`, `20-aidros-avatar.js`… — **41 fichiers renommés**, dont 4 JS |
| clés d'i18n de la marque | `jean.*`, `chat.mode_jean` | **154 clés** montées, **0** restée sous `jean.` |
| clés du navigateur | `ajean-*` | **14 clés, 10 sous le nom neuf, 0 sous le nom d'avant** |
| variable d'environnement | `AJEAN_HOME` | `AIDROS_HOME`, et **l'ancienne est lue** |
| fichier de l'interface | `internal/aidros/ui/index.html` | régénéré, **1 094 293 octets**, `go generate` muet, `git status` muet |
| identité Windows du binaire | `1.2.0` | **`1.3.0` ×2** dans la ressource, `1.2.0` ×0 |
| moteur, encodeur, llama.cpp | 0.1.67 / EG2 / b12257 | **inchangés**, relus identiques sur `aidros/main` et `HEAD` |

## 1. Le nom neuf sert, le nom d'hier est lu — et c'est le nom d'hier qui est la donnée

Une campagne de nom a un piège qui ne se voit pas dans le diff : **la donnée de l'humain
porte l'ancien nom**. Trois ans de messages, un mode, des clés de stockage, des journaux.
Cette version ne déplace pas cette donnée pour la jeter, elle **la lit sous les deux noms**
et écrit sous le neuf.

**La tolérance est mesurée, pas déclarée** : **221 fichiers** de `internal/aidros` citent
encore `ajean`, **1 114 occurrences**. Ce ne sont pas des oublis, ce sont **les deux bouts
du contrat** — là où un nom d'avant entre, il est admis. Un renommage qui aurait rendu ces
1 114 occurrences muettes aurait rendu l'application **amnésique sur son propre passé**.

**La clé bbolt du mode a son filet, et il a mordu.** Poser la paire de valeurs dans les
trois portes de lecture (l'archive, la méta d'index, la clé `last_chat_mode`) ne se prouvait
pas : mon premier test posait `conv.Mode = aidrosModeVal`, or `prewarmTarget` **ne lit la clé
que si `Mode` est vide** (`llm_prewarm.go:187`) — la clé n'était jamais lue, et la casse
ressortait **VERTE**. Réparé par l'état réel : `conv.Mode = ""`, la conversation du mode
ouverte, seule la base parle. **Trois gardes muettes sur dix au premier banc** ; au second,
**11 gardes sur 11 rougissent**, chacune avec son motif relu, rétablissement vérifié au
SHA-256.

**Les clés du navigateur se migrent, et le nom neuf n'écrase pas l'ancien.** Les 14 clés
`localStorage` sont écrites sous le nom du produit ; celles d'hier sont lues puis reprises.
Le nom neuf **peut être l'ancien d'à côté** : deux collisions trouvées par mon compte, pas
par ma lecture — ici **`point` = i18n, `tiret` = navigateur**. Un espace de noms se lit avant
d'y écrire.

## 2. Ce qui a été renommé, et ce qui a été gardé exprès

**Renommé** : le chemin du module, `internal/ajean` → `internal/aidros`, **348 identifiants**
sur 112 fichiers, **103 identifiants du mode**, les quatre classes de style, les routes du mode
(les deux bouts), le contrat du poseur (wrapper, manifeste, réglages), les six marqueurs d'état
du moteur, `AJEAN_WORKSPACE` → `AIDROS_WORKSPACE`, le pseudo-projet des tâches (`_jean` →
`_aidros`, l'ancien reste admis), le pont des apps (`window.aidros`, `window.ajean` rendu
identique), le jeton `${AJEAN_HOME}` gravé dans les JSON du moteur, les fichiers temporaires.

**Gardé, nommément** : `AJEAN_HOME` **reste lu** (une machine d'hier doit démarrer) ; le nom
d'hier reste **le nom de l'amont** quand on parle de lui — l'amont s'appelle Ajean, et le
renommer chez nous ferait mentir la phrase qui explique d'où on vient.

**Le poseur du moteur admet les deux noms de ses six marqueurs.** Sans ça, un moteur posé par
une machine d'hier **ne se reconnaît plus** : le poseur ne lirait plus ce qu'il a écrit.

## Preuves

**Le binaire se reproduit à l'identique.** Rebâti depuis `HEAD` propre (`96c1317`), cible
portable `cmd/ajean-memory-test` : **18 018 304 octets**, SHA-256 `9F7857856B73…`, **0 octet
différent** sur les 18 018 304 contre l'exécutable posé. `FileVersion` et `ProductVersion`
**1.3.0**, `ProductName` `Aidros`, relus dans le fichier. Les quatre `.syso` régénérés au
**chemin complet** de `goversioninfo` — il n'est **pas au `PATH`**, et `go generate ./...`
**saute ce maillon sans se plaindre**.

**Le filet m'a repris, et il avait raison.** J'avais monté la ressource Windows **sans monter
la constante `Version`**. Six assertions, trois plus trois : `TestVersionInfoWindowsSuitLaVersion`
→ « FixedFileInfo.FileVersion = 1.3.0, attendu 1.2.0 ». **Le filet a parlé avant moi.** Le
garde du 24/11 (`TestPublicationNeSeProposePasEnBoucle`) **n'a pas bougé** : ses cas sont
**en dur**, la leçon du 24/11 tient sur un montage suivant.

**Fins de ligne préservées** — le piège du 24/11 (retoucher `versioninfo.json` et réécrire le
fichier entier en CRLF) n'a pas mordu : mixte 10 CRLF / 27 LF relu à l'identique, CRLF pur
38/38, tailles **872 o** et **952 o** au bit près.

⚠ **Le « trailing whitespace » de `git diff --check` sur les `versioninfo.json` n'est pas de
cette tranche** : ce sont les **CR des lignes CRLF**, sur le même ensemble de lignes qu'à
`HEAD`, écart **0 octet**. `git log --check` sur les commits d'avant du même fichier grogne
pareil — **10 fois** sur `1.2.0`, **6 fois** sur `1.1.4`, **2 fois** sur `1.1.3`. Écrit dans
le message de commit pour que le prochain qui le voit ne le re-cherche pas.

**Filets de la chaîne, joués sur l'arbre de cette campagne** : `gofmt -l` muet · `go vet ./...`
muet · `go build ./...` muet · **suite complète ok en 148,267 s, 0 FAIL** · le générateur
d'UI rejoué depuis `internal/aidros` (1 094 293 o, `git status` muet = déjà à jour) · le
garde-fou du préambule **PASS** (budget 12 500 caractères, posé le 21/11).

**26 fichiers de test ajoutés, dont 23 fichiers `_test.go`** — la campagne ne se contente pas
de renommer, elle **écrit les gardes qui l'empêchent de régresser** : paires de noms, classes
de style, routes du mode, outils, poseur, temporaires, marqueurs du moteur, slug de la marque.

## Ce qui est monté après la construction du binaire

Quatre commits sont arrivés **après** le binaire posé, et la release les publie :

- **la configuration du moteur dans un preset** : `/api/backends` avait disparu de la table de
  routage, et `/api/engine` ne rendait pas les clés que l'éditeur lit. L'éditeur de preset
  restait **vide**, sans un mot. `817d885` : la route revient, `/api/engine` s'élargit (la
  version du moteur, ses chemins, ses choix), **deux avertissements** quand un chemin est mort
  ou quand la voie est binaire **sans llama-server à côté** — le « je ne vois rien » devient
  nommable. Son filet, `engine_detected_test.go` (288 lignes), **lit le JS de l'interface par
  son nom** et vérifie que chaque clé que le JS envoie est bien lue côté Go : 22 assertions.
- **les deux README et les deux captures d'écran** passent au nom du produit (`2662ad8`).
- **un de mes filets était écrit pour Windows** : la CI ubuntu l'a refusé, il teste les deux
  sens maintenant (`cc2774b`).

⚠ **Le binaire reproduit ci-dessus n'est PAS l'asset publié.** La release du CI bâtit
`./cmd/aidros` (l'entrée officielle) ; le binaire de ce poste est bâti sur `cmd/ajean-memory-test`
(la cible portable). **Même millésime, même taille, SHA différents** — mesuré le 23/11 sur
`1.2.0`. Et le `96c1317` cité plus haut est le commit de **cette** construction : les actifs de
cette release sont bâtis sur le commit étiqueté, sept commits plus haut.

## Ce qui n'est pas là, dit franchement

- **`aidros update` n'apporte rien sur ce poste** : `parallel_profile.go:282-284`
  court-circuite la route sans contacter GitHub. La release vaut pour une machine qui installe
  depuis GitHub.
- **Un exécutoire neuf n'est pas passif sur les données partagées.** `aidros-1.3.0.exe version`
  **joue la migration au lancement** : « 1 clé(s) de la base ont quitté le nom d'avant ». Sondé
  en lecture seule (bbolt) : la clé du fil vif a été **déplacée sous le nom neuf pendant que
  l'instance de service écrivait sous l'ancien**. Le fil est **intact** (relu à l'API :
  `seq 2 112 824`, 34 tours, `ctx_used 192 383`, génération en cours), 6 archives, aucun
  message perdu. ➜ **Ne pas appeler un exécutoire neuf sur les données d'une instance en
  service pour lire un numéro de version.** C'est la leçon de cette livraison, et elle engage
  la pose.
- **La secours n'est pas un miroir** : l'instantané du 25/11 date, et **personne ne le relit**
  hors test.
- **La génération d'images** n'est toujours pas codée. **Le coffre à secrets** non plus (clé
  d'API en clair dans un profil). La **sauvegarde** est écrite (`backup_bundle.go`, 220 lignes,
  magic `AJBK1`, chiffrée côté agent) mais **n'est routée par rien** : appelée seulement par
  ses tests.
- **Les contrats laissés exprès** : `ajean-svc-*` et `AJEAN_*` vivent encore, ce sont des noms
  de service et d'environnement d'hier, lus au lancement.

## État sur le poste de fabrication

**La bascule est faite, et jouée sur le poste.** `aidros-1.3.0.exe` est **en service** à la
racine d'installation : pid **35360**, en écoute sur **18090** et **18190**, `/api/status`
rend `"version":"1.3.0"`, preset `FLASH NEXT SWIFT 1.5 IQ3_S ABLITERATED · HIP 0.1.67`,
`state: active`, `health: true`, **aucun avertissement**. Le binaire posé pèse
**18 018 304 octets**, `FileVer` **1.3.0**, écrit le 1er décembre 00:47 — **posé par
l'humain**, qui a aussi fait la bascule. **Le point de retour est l'ancien lui-même**, resté
en place : `aidros.exe`, 17 981 952 o, `DB0C06F58F53…`, `FileVer` **1.2.0**, plus aucun
processus dessus.

**Le moteur n'a pas bougé pendant la bascule** : port **18080** tenu par
`data\moe\strata-0.1.67-hip\python\python.exe`. La campagne de nom **ne touche aucun moteur**,
c'est vérifié sur le poste qui tourne, pas seulement dans le code.

**L'étiquette `v1.3.0` est posée sur le commit de ces notes**, et c'est ce commit que le CI
publie. La leçon du 29/10 veut l'étiquette sur une **livraison posable** : elle a été posée ici,
après relecture de `git ls-remote --tags` (libre des deux côtés) et après que les filets ont
parlé. ⚠ **Le SHA publié se date, il ne se poursuit pas** : Go incruste
`git.build.vcs.revision` dans le binaire, donc **déplacer l'étiquette après coup change les
actifs de la release** (mesuré le 24/11 : 141 octets d'écart entre deux builds du même code).

**`BUILD.json` porte la fiche de cette livraison** (version, commit, cible, taille, SHA,
épinglages, ce que les filets ont trouvé, ce que la séance a coûté). Le `BUILD.json` **du
moteur** est une autre pièce, et c'est lui que le préflight lit.

## Ce que cette version épingle

**Rien n'a bougé, relu dans le code des deux bouts** : `strataVersion` **0.1.67**,
`strataControlVersion` **0.1.67**, `strataSourceVersion` **0.2.21** — **identiques sur
`aidros/main` et sur `HEAD`**. llama.cpp **b12257** (`internal/aidros/LLAMA_CPP_VERSION`).
Encodeur d'embeddings **EmbeddingGemma-2**, 768 dimensions natives, **512 sur ce poste**
(réglage, pas caractéristique de la version). La version de moteur est **par machine**, et
**avertit au lieu de refuser**. Cette campagne **ne touche aucun moteur** : les épinglages sont
reportés tels quels.

## Ascendance

- Descend de [**nathaninline/ajean**](https://github.com/nathaninline/ajean) (MIT), créé et
  maintenu par **nathaninline**. Les deux lignes se sont séparées en **`v0.18.17`** : Aidros
  ne suit plus la base amont, il la lit et y puise quand un changement vaut la peine d'être
  repris chez lui.
- Moteur MoE : [**Niko1221/Strata**](https://github.com/Niko1221/Strata).
- Embeddings : [**google/embeddinggemma-2**](https://huggingface.co/google/embeddinggemma-2).
- Notes du cran précédent (`1.2.0`) : ci-dessous, dans ce fichier. Notes de `1.1.3` :
  [docs/notes-de-version-1.1.3.md](docs/notes-de-version-1.1.3.md).
