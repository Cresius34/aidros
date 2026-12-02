# Aidros `1.3.1` — le bouton d'installation du moteur refonctionne

## Vue d'ensemble

Cran de **correction** après `1.3.0` : **4 correctifs**, aucun changement de moteur, de modèle ni de
prompt. **5 commits, 16 fichiers, +271 / −21**, comptes relus sur `v1.3.0..HEAD` au moment de publier.

Deux symptômes signalés disparaissent : **le bouton « Installer le moteur » de l'encart ne faisait
rien** (signalé « Précompilé n'affiche plus rien » sur Linux), et **les puces AMD étaient nommées
sous la génération d'après** — une RX 6900 XT (`gfx1030`, RDNA2) s'affichait « Radeon RX 7000 ».
Le troisième symptôme est interne : **le CI `macos` rougissait** sur une course, il est vert.

| | avant | après |
|---|---|---|
| bouton « Installer le moteur » | **ne faisait rien** | lance l'installation, suit la progression |
| `gfx1030` (RX 6800 → 6900 XT) | « Radeon RX 7000 » | « **Radeon RX 6800 / 6900** » |
| CI `macos` | **rouge**, `directory not empty` | **vert** (run #36, `success`) |
| taille du binaire de ce poste | 18 018 304 o | 18 031 104 o (**+12 800 o**, +0,07 %) |
| identité Windows du binaire | `1.3.0` ×2 | `1.3.1` ×2, `1.3.0` ×0 |
| moteur, modèle, encodeur épingle | — | **inchangés**, relus aux deux bouts |

## Nouveautés

- **Un garde contre les appels orphelins de l'interface** (`ui_appels_orphelins_test.go`) : le dépôt
  contenait des gardes `typeof X === 'function'` qui avalaient en silence la suppression de la
  fonction appelée. Le test recense les gardes **suivis d'un appel** au même nom et échoue si l'un
  n'est plus défini ; sur le dépôt il trouve **24 noms gardés et un seul orphelin** — celui-ci.
  Il **se condamne lui-même** : s'il compte moins de dix appels à surveiller, il rend fatal, parce
  qu'un motif qui ne mord plus rend un vert qui ne garde rien.
- **Un garde sur les noms de puces** (`web_devices_noms_puces_test.go`) : chaque entrée de la table
  est relue **contre l'architecture qu'elle nomme**, RDNA2 et RDNA3 tenues séparées. Une entrée qui
  range une RDNA2 sous un nom de RDNA3 fait rougir le test.
- **Un interrupteur de test pour le job d'installation du moteur** (`engineAutoInstallOff`, défaut
  `false`) : il permet à un test d'annuler le job et d'attendre sa fin au lieu de le laisser écrire
  après la fin du test.

## Corrections

- **Le bouton « Installer le moteur » ne faisait rien.** Une régression de ma part, lue dans
  l'historique : `4ecd150` (14/11, « fix(fusion 0.20.1) ») a supprimé la fonction `lcPick` — sa
  définition et ses trois cartes `onclick` — **en laissant survivre l'appel**
  `if(typeof lcPick === 'function') lcPick(mode);`. L'encart s'affichait, son bouton unique
  n'appelait plus rien. Le bouton appelle maintenant `engRepair()`, **le nom que cette même fusion
  avait donné à la fonction** ; la voie serveur est identique : `POST /api/engine/repair` →
  `startLcJob("repair", lcRunEngine)` → `lcStartPolling`, avec confirmation demandée.
- **La table des noms de puces AMD mentait sur la génération** (`web_devices.go`). **Douze entrées
  touchées : dix renommées, deux ajoutées.**

  | puce | avant | après |
  |---|---|---|
  | `gfx1030` | Radeon RX 7000 | **Radeon RX 6800 / 6900** |
  | `gfx1031` | Radeon RX 7000 | **Radeon RX 6700 XT** |
  | `gfx1032` / `gfx1034` | Radeon RX 7000 | **Radeon RX 6000** |
  | `gfx1035` | Radeon RX 7000 | **Radeon Graphics (RDNA2)** |
  | `gfx1033` / `gfx1036` | *absentes de la table* | **Radeon Graphics (RDNA2)** |
  | `gfx1103` | Radeon RX 7000 | **Radeon Graphics (RDNA3)** |
  | `gfx1150` / `gfx1151` / `gfx1152` | Radeon RX 9000 | **Radeon 890M / 8060S / 860M** |
  | `gfx1200` | Radeon RX 9000 | **Radeon RX 9060** |

  `gfx1201` garde « Radeon RX 9000 » (R9700 : c'est le nom de la famille).
- **Le CI `macos` rougissait d'une course, pas d'une assertion.**
  `TestParallelProfileBlocksProductionControls` échouait sur `TempDir RemoveAll cleanup: directory
  not empty` : aucune vérification ne tombait, c'est le ménage du dossier temporaire qui échouait
  pendant qu'une goroutine y écrivait. Le job lancé en tâche de fond par `engineAutoInstall` vivait
  **4 s après** la fin du test (entête relue `phase=téléchargement de llama-b12257-… (38 Mo)`), et
  `withDB` recrée le dossier mère à chaque écriture (`store.go:99`), ce qui le ressuscitait sous la
  suppression. Les tests annulent désormais le job et attendent sa fin.
- **Le commentaire de développement sort du code de production** (`beWarnInstall`) : 5 lignes retirées.

## Évolutions techniques

Rien d'architecture. Trois ajouts de **surveillance**, tous dans les tests :

- `ui_appels_orphelins_test.go` (78 lignes) — nom **neuf**, ses deux tests.
- `web_devices_noms_puces_test.go` (69 lignes) — nom **neuf**, ses deux tests.
- `job_moteur_course_test.go` (81 lignes) — nom **neuf**, ses deux tests ; le second refuse que
  l'interrupteur devienne du code mort (si `engineAutoInstallOff` disparaît du code vivant, lui seul
  rougit).

L'interface générée (`ui/index.html`) est **reproduite par `go generate`**, pas éditée à la main :
**1 094 324 o**, et le diff du généré relu hun par hun ne contient que les lignes de la tranche.

## Compatibilité matérielle

**Aucune voie d'installation n'a changé.** Ce que cette version corrige est **l'affichage des noms**,
et c'est à savoir, parce que le contraire aurait été conclu : **le poseur (`moe_portable_install.ps1`,
lignes 53-54) envoie `hip-rdna2` à `gfx1030` et `gfx1031` depuis avant cette version.** C'est
l'étiquette lue dans l'interface qui mentait, pas le profil retenu. Une RX 6900 XT installait donc
déjà le bon paquet ; elle le voyait juste sous un mauvais nom.

**Le trou qui reste, nommé et non corrigé** : la ligne `default` du poseur (ligne 55) envoie
`hip-rdna3` à **toute puce AMD absente de sa table `DEV_`** (lignes 42-44). Une puce AMD récente ou
peu courante reçoit donc le profil RDNA3 **sans que l'absence de correspondance soit signalée**.
C'est la table qui est incomplète, pas la logique.

Les circuits graphiques intégrés et les APU gagnent des noms exacts (`gfx1150` Radeon 890M,
`gfx1151` Radeon 8060S, `gfx1152` Radeon 860M, `gfx1103` Radeon Graphics RDNA3) : ils étaient tous
rangés sous « Radeon RX 9000 », une famille de cartes dédiées.

## Compatibilité logicielle

**Rien n'a bougé, relu aux deux bouts** (`v1.3.0` et `HEAD`) : `strataVersion` **0.1.67**,
`strataControlVersion` **0.1.67**, `strataSourceVersion` **0.2.21**, `moeVersion` **1.1**, llama.cpp
**b12257**. Encodeur d'embeddings **EmbeddingGemma-2 (GGUF Q8_0, servi par llama.cpp)**. La version
de moteur est **par machine**, et **avertit au lieu de refuser**.

`Version` passe de `1.3.0` à `1.3.1` (`run.go:40`) ; les six gardes du millésime sont passées au vert
**avant** la construction du binaire.

## Installer le moteur après cette version

1. **Bouton « Installer le moteur »**, ou section **Moteur → « installer maintenant »**, ou
   `POST /api/engine/repair`. La voie est **choisie selon la carte** : CUDA si Nvidia, **Vulkan si
   Vulkan**, ROCm sous Linux, CPU sinon (`engine.go:311-338`).
2. **Puis écrire `MODEL=`** dans le preset. Le garde du modèle parle **avant** la vérification du
   moteur (`backend_serve.go:252-254` contre `:286`) : « MODEL non défini — lance « aidros edit » ».
   Un test (`TestServeStillNeedsModelForLocalPreset`) interdit d'inverser cet ordre.

## Validation

Ce qui a été **exécuté** sur la tête publiée, et ce qui ne l'a pas été :

- `gofmt -l` sur les huit fichiers touchés : **muet**.
- `go vet` : **muet sous Windows** et **muet en `GOOS=linux`**. `go build` sous linux : **muet**.
- `node --check` sur le JavaScript touché (`07-models.js`) : **code 0**.
- **Les filets de la tranche, joués en verbeux** : `TestChaqueFonctionGardéeParTypofEstDéfinie`,
  `TestLeGardeDuBoutonInstallerLeMoteurParle`, `TestStrataArchNamesSontDesNomsSources`,
  `TestParseStrataDevicesNommeLaPuceRDNA2`, `TestParseStrataDevices` (et ses variantes Multi/Vide),
  `TestStrataDeviceTool`, `TestStrataDeviceToolIgnoresLlama`, `TestDevicesRouteOnMux`,
  `TestAucunJobMoteurNeSurvitAuMux`, `TestInterrupteurMoteurAutoNestPasDuCodeMort`,
  `TestParallelProfileBlocksProductionControls`, `TestServeStillNeedsModelForLocalPreset` :
  **12 PASS**, `ok … 4,755 s`. La liste des `=== RUN ===` a été relue avant de conclure.
- `TestStrataDeviceToolRealEngine` : **SKIP** (il demande le moteur MoE installé, qu'il ne trouve
  pas dans ce contexte de test) — compté comme sauté, **pas comme réussi**.
- **Contre-épreuves, dans les deux sens** : `lcPick` rétabli → les deux filets de la chaîne
  rougissent ; `engRepair` retiré → **un seul** filet parle (le recensement ne doit pas le
  connaître). Le test du poseur de commutateur rougit quand l'interrupteur est retiré du code
  vivant. Rétablissement vérifié **au SHA-256** du fichier.
- **L'arbre était propre** (`git status --porcelain` sur `internal` et `cmd` : rien) au moment du build.
- **CI GitHub** : run **#36 = `success`** sur les quatre emplois (`test`, `macos`, `staticcheck`,
  `cross-compile`). ⚠ **Il a porté sur `e4cbb1d`**, l'ancien SHA de la tranche macOS : la réécriture
  des messages de commit a changé les SHA **sans changer les fichiers** (`git diff` entre l'avant et
  l'après : **vide**), et la suite a été **rejouée localement sur la tête publiée**.
- **Le binaire de cette version** : bâti depuis la tête propre, cible `cmd/ajean-memory-test`,
  **18 031 104 o**, `FileVer` et `ProdVer` **1.3.1** (ressource Windows relue **dans le fichier**,
  `1.3.0` ×0), SHA-256 `5EFFAC9040F971FD931FB4DD7B2FC36B56A6A63D2404C1CE103F17055DCD4372`.

## Performances

**Aucun chemin de calcul n'est touché par cette version**, et je ne publie aucun gain : pas de moteur,
pas de modèle, pas de prompt, pas de réglage. Ce qui se mesure ici :

- **Taille du binaire** : 18 031 104 o contre 18 018 304 o = **+12 800 o (+0,07 %)**.
- **Le commutateur du job vaut `false` par défaut** : le produit suit exactement le même chemin
  qu'avant ; le test l'éteint, pas l'utilisateur.
- **La table des puces est lue à l'affichage** (`/api/devices`), pas dans le chargement d'un modèle.
- **La suite complète du paquet, rejouée sur la tête publiée** : `ok … 158,790 s`,
  **920 `=== RUN`, 767 PASS, 0 FAIL, 25 SKIP, 0 panic**. Les lignes `=== RUN ===` ont été relues :
  les tests de cette tranche y figurent. Les 25 SKIP sont des tests qui demandent un binaire ou un
  moteur absent de ce contexte (dont `TestStrataDeviceToolRealEngine`) ; ils sont comptés sautés.
- **Durée de cette suite** : 158,8 s (146,3 s sur la tête d'avant la réécriture des messages).

**Les chiffres de débit ci-dessous concernent le moteur Strata et ses leviers, pas cette version.**
Ils sont déjà en service avec `1.3.0` : les attribuer à `1.3.1` serait un gain inventé. Configuration
de la mesure, pour qu'elle se relise : **Radeon AI PRO R9700 (gfx1201), 32 624 Mio**, modèle
**FLASH NEXT SWIFT 1.5 IQ3_S ABLITERATED** (pack `swift-iq3_s`), moteur **Strata 0.1.67 HIP**, réserve
`MOE_VRAM_RESERVE=1024`, leviers `STRATA_HIP_WMMA=1` + `STRATA_ROUTE_TAIL_SKIP=7`, **passe froide
prouvée par le `prompt_n` complet à chaque requête**, banc apparié bras contre bras, 30 novembre.

| scénario (jetons lus) | préfill | décodage | mural |
|---|---|---|---|
| court (77) | 102,0 tok/s | **87,8** tok/s | **4,4 s** (5,1 s sans le levier) |
| 4k (4 093) | 982,1 | **87,1** | **9,7 s** (10,3 s) |
| 16k (16 387) | 1 336,5 | **86,4** | **17,4 s** (18,4 s) |
| 32k (43 130) | 1 301,5 | **81,5** | 36,3 s (34,7 s) |
| 64k (87 284) | 1 366,4 | **94,7** | 65,8 s (63,0 s) |
| 98k (131 438) | 1 397,0 | 82,2 | 96,8 s (91,7 s) |
| 75 % (205 161) | 1 414,7 | 74,4 | 147,5 s (142,1 s) |
| 87 % (239 505) | 1 414,4 | **82,1** | 171,7 s (163,8 s) |

**Ce que la mesure dit, avec ses limites** : le levier `TAIL_SKIP` monte le **décodage de +10 à
+16 %** sur la plupart des scénarios et **raccourcit les requêtes courtes de 5 à 14 %** ; il **coûte
4 à 6 % sur mes tours à 75-87 % du contexte**, où le préfill domine. **Les scénarios longs n'ont
qu'une passe chacun** : leurs +4,4 / +4,8 % sont une mesure unique, pas une médiane, et un navigateur
tournait pendant le banc. À comparer, **0.1.67 avec levier contre 0.1.59 sans levier** au mural :
**171,7 s contre 196,7 s à 87 % du contexte (−13 %)**, 96,8 s contre 109,3 s à 98k.

**La VRAM, mesurée** : le moteur déclare **3 881 Mio libres après dimensionnement** à son démarrage
(3 784 Mio sans le levier — le levier ne change pas le dimensionnement) ; l'occupation de la carte
pendant le banc varie de 30 591 à 31 190 Mio sur 32 624. **Elle est occupée dès le départ par le
dimensionnement du cache d'experts, pas par la charge des requêtes.**

## Ce qui n'est pas là, dit franchement

- **Le mode « compilé » n'installe rien** : `buildLlamacpp` (`backend_build.go:473`, ~1 300 lignes de
  compilation) **n'a aucun appelant** dans `internal/`, `cmd/` ni `tools/`, et `aidros engine` n'offre
  que `status | install | repair`. Dans ce mode, le bouton **ouvre seul le panneau Moteur** : je
  n'affiche pas une installation que le serveur ne sait pas faire.
- **`eng-modal` est absent du gabarit.** 13 identifiants recensés, 12 présents, une seule absente, et
  `showModal` fait `if(!el) return;` : `openEngine()` ne peut pas ouvrir la fenêtre du moteur, et
  `lcChipOpen` passe par elle. Le panneau Moteur vit dans le tiroir latéral, que le remède ouvre —
  **le symptôme signalé est réparé, ce trou n'était pas celui signalé**, et je ne l'ai pas bricolé :
  restaurer une fenêtre disparue demande de savoir ce qu'elle contenait.
- **La cause profonde de la course n'est pas réparée** : c'est `store.go:99` qui recrée le dossier
  mère à chaque écriture. Le changer déborde largement d'un test.
- **La table `DEV_` du poseur reste incomplète** (voir Compatibilité matérielle) : le `default` envoie
  `hip-rdna3` à toute puce AMD inconnue.
- **`aidros update` reste court-circuité sur ce poste** (`parallel_profile.go:282-284`) : la release
  vaut pour une machine qui installe depuis GitHub.

## État sur le poste de fabrication

`aidros-1.3.0.exe` **en service** (pid 35360, ports 18090 et 18190, `/api/status` rend
`"version":"1.3.0"`, preset `FLASH NEXT SWIFT 1.5 IQ3_S ABLITERATED · HIP 0.1.67`, **aucun
avertissement**), moteur **0.1.67** sur 18080, encodeur d'embeddings vivant : **rien n'a été arrêté,
déplacé ni redémarré** pendant cette livraison. Le binaire de `1.3.1` est bâti ; **il n'est pas posé** :
l'instance qui tient `aidros.exe` est celle de l'humain, la bascule se joue à sa main, et le point de
retour `aidros-1.3.0.exe` reste en place.

⚠ **Un exécutoire neuf n'est pas passif sur les données partagées** : `version` joue la migration au
lancement, et `bddtchat.db` (512 Mo) est du bbolt à verrou exclusif. Cette fois l'identité a été relue
**dans le fichier**, sans appeler le binaire.

## Ce qui est monté après la construction du binaire

Le binaire décrit plus haut est bâti depuis `e398f00`. **La présente fiche et les présentes notes
sont committées après lui** : l'étiquette `v1.3.1` portera donc un commit **postérieur** à `e398f00`,
dont le seul contenu est cette documentation. C'est le même ordre qu'à `1.3.0`, et la clé `commit` de
`BUILD.json` nomme le commit **construit**, pas le commit de la fiche.

**Conséquence, dite à l'avance** : le CI bâtit ses six actifs depuis le commit étiqueté. Ces actifs
contiendront donc `BUILD.json` et `RELEASE_NOTES.md` de plus que le binaire de ce poste — deux fichiers
de documentation, **aucun fichier de code** (relus dans la portée : `BUILD.json` et `RELEASE_NOTES.md`
seulement). Le `sha256` cité plus haut est celui du binaire de **ce poste**, pas celui des actifs du CI :
les deux ne coïncident pas, mesure du 23/11 sur `1.2.0`.

## Ascendance

Aidros est un dépôt **distinct** de `nathaninline/ajean` : la scission est actée, les historiques n'ont
plus d'ancêtre commun. Les ports de l'amont s'étudient un par un, pour ce qu'ils apportent chez nous.
