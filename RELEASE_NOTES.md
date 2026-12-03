# Aidros `1.3.3` — ROCm sous Windows, et le « + » des presets demande son moteur

## Vue d'ensemble

Cran de **correction** après `1.3.1`. **Sept commits, 25 fichiers, +1046 / −77**, comptes relus
sur `v1.3.1..HEAD` au moment de publier.

⭐ **Cette release couvre deux millésimes, dit tel quel.** `1.3.2` n'a **jamais été étiqueté ni
publié** (`ls-remote` ne porte que `v1.3.0` et `v1.3.1`, l'API `releases/tags/v1.3.2` rend 404) :
sa livraison s'est arrêtée au binaire posé. Ces notes integrent donc la 1.3.2, jamais documentée.

Quatre voies **s'ouvrent**, une **se corrige**, un moteur **monte** :

| | avant | après |
|---|---|---|
| ROCm sous Windows à l'installation du moteur | **jamais proposé**, même avec ROCm installé | **proposé**, dans l'ordre CUDA → **ROCm** → Vulkan → CPU |
| carte AMD compatible, ROCm absent | rien n'était dit | l'avis **propose** d'installer ROCm, sobrement |
| ROCm plus ancien que le paquet du moteur | on télécharge 268 Mo avant de comprendre | **l'avis le dit avant**, il informe et ne refuse pas |
| « + » des presets | ouvrait **toujours** Strata | **demande pour quel moteur**, et ouvre les réglages de celui-là |
| moteur MoE épinglé | 0.1.67 (source 0.2.21) | **0.1.72** (source **0.2.24**, par **étiquette**) |
| taille du binaire de ce poste | 18 038 784 o (`1.3.2`) | 18 044 416 o (**+5 632 o**, +0,03 %) |
| identité Windows du binaire | `1.3.2` | **`1.3.3`**, en version lisible **et** en version fixe |

## Nouveautés

- **ROCm sous Windows, dans la détection du moteur.** La table des variantes (`engineVariantIDs`,
  `engine.go:212`) connaissait bien `rocm`, et le commentaire du fichier décrivait l'ordre voulu
  (`engine.go:228` : « Windows x64 : CUDA (carte NVIDIA) → ROCm (si installé) → Vulkan → CPU ») ;
  la détection Windows, elle, ne le proposait jamais. Cinq fonctions dans un fichier neuf,
  `engine_rocm.go` (124 lignes de code vivant). **La carte AMD se lisait déjà**
  (`strataWindowsCards` / `strataParseAMDCards`, registre + `Win32_VideoController`, **sans
  `amd-smi`** qui peut demander l'élévation) : la voie a été reliée, pas détectée.
- **La carte AMD compatible mais ROCm absent est proposée.** La ligne « compatible » est **lue chez
  AMD** dans le nom de son paquet : `gfx110X-gfx115X-gfx120X` → **RDNA3 et RDNA4 couvertes**, et
  **RDNA2 (`gfx1030`) hors paquet** — donc pas de proposition sur une RX 6900 XT, et c'est juste.
  Les trois conditions réunies seules parlent, et la phrase **dit ce qu'elle ne fait pas**
  (« installeur AMD ROCm, hors Aidros »). L'interface affiche déjà le champ `warn` de `/api/status` :
  **zéro retouche d'interface**.
- **Un ROCm plus ancien que le paquet du moteur s'annonce avant de peser 268 Mo.** Mesuré chez le
  fabricant : le paquet s'appelle `llama-b12257-bin-win-rocm-10.0-x64.zip` (`llama_cpp_assets.json:110`)
  sur **quatre** millésimes (b12257 → b12939) ; la référence est donc **ROCm 10.0**, plus le HIP
  SDK 7.2. **L'avis informe et ne refuse pas** : la sonde `engineProbe` garde le dernier mot.
- **Le « + » des presets demande pour quel moteur créer le preset**, et les réglages proposés
  dépendent du choix : Strata mène à la fenêtre d'installation, llama.cpp à l'éditeur
  `BIN`/`MODEL`/`EXTRA_ARGS`. La question est posée par `askConfirm` avec `opts.choices` — **une
  liste de choix déjà prévue dans `03-ui-kit.js` et que personne n'utilisait** ; `askChoice()` en
  rend la valeur. Six clés i18n, trois en français, trois en anglais.
- **Le poseur du moteur MoE gagne une voie pour le moteur seul** (`moe_portable_install.ps1`,
  9 lignes) : réparer le moteur sans retoucher le reste.
- **Le moteur épinglé passe à 0.1.72 par la voie des releases.** ⭐ La découverte qui a changé la
  façon d'épingler : le dépôt amont a **déménagé `setup.py` et `serve/` sous `terminal/` à partir de
  0.2.22**. La liste blanche de l'installeur (`moe_portable_install.ps1:118`) filtre le **1ᵉʳ niveau**
  de l'archive : 0.2.8 et 0.2.11 en retenaient 12 entrées sur 57, **0.2.21 et 0.2.24 n'en retiennent
  plus que 2** (`LICENSE`, `tools/`). **Un arbre source épinglé par commit ne vaut donc plus rien
  depuis quatre millésimes**, sans que rien le signale. Le paquet Control apporte à sa racine les
  neuf pièces que le préflight exige (relues dans son zip de 3 488 entrées) et embarque son Python
  3.12. **L'étiquette est ce qui se lit ; le nommage par commit était une habitude.**

## Corrections

- **La détection du moteur ignorait ROCm sous Windows** — voir Nouveautés. C'est la seule
  correction du comportement d'installation de cette version.
- **Le « + » créait un preset Strata sans l'avoir choisi.** Cause lue dans une ligne,
  `07-models.js:1340` avant la tranche : `const addPreset = async ()=>{ try{ if (await openMoe()
  !== false) return; }catch(_){} openItem('preset', ''); };`. Le « + » appelait **toujours**
  `openMoe()` en premier ; l'éditeur llama.cpp n'était qu'un **repli**, atteint seulement si
  `openMoe()` rendait `false` (état MoE illisible, ou puce non couverte). `moeDisponible()` (neuf,
  `10b-moe.js`) décide si la question vaut la peine d'être posée, **sur la même condition que
  `openMoe`** : quand Strata ne peut pas s'ouvrir, l'ancien chemin survit, son refus dit pourquoi,
  et le « + » ne meurt pas sur un poste sans moteur installé.
- **Deux `0.1.67` / `0.1.48` restants dans `backend_moe_strata.go` sont gardés exprès** (lignes 67
  et 455) : ce sont des **mesures datées** (27/11, 17/11) sur la forme des chemins, pas des
  promesses de millésime.

## Évolutions techniques

- **`engine_rocm.go`, nom neuf** (124 lignes) — la voie ROCm Windows : lecture des installations,
  lecture de la version du paquet, la proposition, l'avis de divergence. ⚠ **Le nom est un contrat,
  pas une étiquette** : le fichier s'appelait `engine_rocm_windows.go`, et **le suffixe `_windows`
  est une contrainte de compilation** — `web_api.go` est compilé partout, `go vet` sous `GOOS=linux`
  rendait `undefined: rocmWindowsAProposer` (+6). Renommé : muet sous les deux OS.
- **`assembleAvis`** (fonction pure, 7 cas) remplace **trois fois le même `if/else`** sans filet.
- **Quatre fichiers de test neufs, 726 lignes, vingt-quatre tests** comptés fichier par fichier :
  `engine_rocm_windows_test.go` (139 l., 5), `engine_rocm_proposition_test.go` (162 l., 7),
  `engine_rocm_divergence_test.go` (226 l., 8), `preset_choix_moteur_test.go` (199 l., 4).
- **`strataWindowsCards` lance PowerShell (12 s mesurées)** → **cache de 10 minutes** et test léger
  en tête (moteur installé = réponse vide sans lancer PowerShell). L'avis de divergence passe
  **avant** cet appel et derrière le cache : **zéro surcoût mesuré sur `/api/status`**.
- **L'interface générée** (`ui/index.html`) est reproduite par `go generate`, pas éditée à la main :
  **1 095 395 o**, 24 lignes ajoutées / 1 retirée (relues dans le diff). Le générateur **dépouille
  les commentaires de développement du JS publié** : un retrait de commentaire laisse le généré
  identique, et ce n'est pas un oubli.

## Compatibilité matérielle

**La carte AMD n'était pas le trou ; c'est la voie ROCm qui manquait.** La détection des puces AMD
fonctionnait (registre + `Win32_VideoController`) ; seule l'absence de ROCm dans les variantes
proposées sous Windows bloquait.

**La ligne « compatible » est lue chez AMD**, dans le nom de son paquet, et elle a un périmètre :

| famille | puces | paquet ROCm AMD | proposition chez nous |
|---|---|---|---|
| RDNA3 / RDNA4 | `gfx110X`, `gfx115X`, `gfx120X` | **dans le paquet** | **proposée** |
| RDNA2 (RX 6800 → 6900 XT) | `gfx1030` | **hors paquet** | **pas proposée** — et c'est juste |

**Le trou qui reste, nommé** : la voie ROCm de llama.cpp dépend des bibliothèques livrées par le
paquet. Sur ce poste, la sonde a refusé : `hipblas.dll` doit être **dans le dossier du binaire** et
le `bin` ROCm **au PATH**. La détection ouvre la voie ; elle ne garantit pas qu'un paquet donné la
parcourt.

## Compatibilité logicielle

**Ce qui a changé, relu dans HEAD** : `strataVersion` **0.1.67 → 0.1.72**, `strataControlVersion`
**0.1.67 → 0.1.72**, `strataSourceVersion` **0.2.21 → 0.2.24**, `strataSourceCommit`
**`d46f5f2…` → `70ac2f24647cbd6c645de9e8916ea30435aa9f86`** — la révision relue **chez le fabricant**
par l'API (objet d'étiquette `6eda7ef…` → commit `70ac2f2…`), pas recopiée d'une fiche.

**Inchangé, relu** : `moeVersion` **1.1**, llama.cpp **b12257**, encodeur d'embeddings
**EmbeddingGemma-2 (GGUF Q8_0, servi par llama.cpp)**. La version de moteur est **par machine**, et
**avertit au lieu de refuser**.

`Version` passe de `1.3.2` à `1.3.3` (`run.go:40`) ; les **neuf** gardes du millésime sont passées
au vert **avant** la construction du binaire. ⭐ **Le millésime d'un exécutable est écrit six fois,
pas trois** : la chaîne constante, et dans chacun des deux `versioninfo.json` la chaîne lisible
**et** la version fixe (deux clés `Patch` par fichier). Poser seulement la chaîne laisse un exe qui
déclare **deux versions différentes selon l'endroit où Windows la lit**.

## Installer le moteur après cette version

1. **Bouton « Installer le moteur »**, ou section **Moteur → « installer maintenant »**, ou
   `POST /api/engine/repair`. La voie est **choisie selon la carte** : CUDA si Nvidia, **ROCm si
   ROCm est installé**, Vulkan si Vulkan, CPU sinon (`engine.go:212`, ordre décrit `:228-231`).
2. **Puis écrire `MODEL=`** dans le preset. Le garde du modèle parle **avant** la vérification du
   moteur (`backend_serve.go:254` contre `:286`) : « MODEL non défini — lance « aidros edit » ».
   Un test (`TestServeStillNeedsModelForLocalPreset`) interdit d'inverser cet ordre.
3. **Si l'avis « ROCm plus ancien » s'affiche** : il dit ce que le paquet du moteur attend
   (ROCm 10.0 ici) et ce que le poste déclare. **Il n'empêche pas l'installation** — la sonde garde
   le dernier mot, et une sonde qui refuse nomme ce qui manque.

## Validation

Ce qui a été **exécuté** sur la tête publiée, et ce qui ne l'a pas été :

- `gofmt -l` sur les fichiers touchés : **muet**. `go vet` : **muet sous Windows** et **muet en
  `GOOS=linux`**. `go build` sous linux : **muet**.
- **`node --check` sur les trois fichiers JavaScript touchés** (`07-models.js`, `00a-i18n-data.js`,
  `10b-moe.js`) : **code 0, sortie muette aux trois**.
- **La suite complète du paquet, rejouée en verbeux sur la tête publiée** : `ok … 127,560 s`,
  **944 `=== RUN`, 917 PASS, 0 FAIL, 27 SKIP, 0 panic, 0 « not empty »**. Les lignes `=== RUN ===`
  ont été relues : les tests de cette tranche y figurent. Les 27 SKIP demandent un binaire ou un
  moteur absent de ce contexte ; ils sont comptés sautés. ⚠ **Un compte de `=== RUN` ne se joue que
  en mode verbeux** : la suite silencieuse rend `ok` et **zéro** ligne de test — un compte qui tombe
  à zéro est un artefact du drapeau, pas une mesure.
- **Les neuf gardes du millésime, en `-count=1`** : `TestMoeNeutralVersion`,
  `TestBinaryVersionReadsResource`, `TestBinaryVersionWithoutResource`, `TestVersionFlavorWindowsSuit`,
  `TestVersionFlavorPlainEntry`, `TestPublicationNeSeProposePasEnBoucle`,
  `TestPresetsMoERendentLeMillesime`, `TestManifestePorteRocmWindows`,
  `TestEngineManifestCouvreChaqueMachine` : **PASS**. **Aucune ne nomme le millésime en dur, elle
  le dérive.**
- **Contre-épreuves, dans les deux sens** : **huit** pour l'avis de divergence, **six** pour le « + »
  des presets, **rougies puis rétablies au SHA-256**. Un défaut de mon filet a été corrigé en route :
  sans borne, le bloc `fr` de `00a-i18n-data.js` court jusqu'à la fin du fichier et **lit les valeurs
  anglaises** — une clé absente du français passait, et le message accusait « pas traduit » au lieu
  de « absente du bloc `fr` ».
- **L'arbre était propre** au moment du build : `git status --porcelain -- internal cmd ui tools`
  **rien**, avec arrêt du script sinon.
- **CI GitHub** : la dernière release publiée (`v1.3.1`) a son `ci` **#37** et son `release` **#6**
  **success** sur `1253ecd`. ⚠ **Le CI de cette version n'est pas encore joué** : il tourne sur la
  poussée et sur l'étiquette, donc après la publication de ces fiches.
- **Le garde-fou du préambule** (`TestSystemPromptStaysLean`) : **PASS**, 12 361 caractères contre
  la borne 12 500, **marge 139**. Marge mince, nommée : l'index mémoire du projet en fait la part
  variable.

## Performances

**Aucun chemin de calcul n'est touché par cette version** : pas de prompt, pas de réglage de
calcul. Les voies ajoutées sont lues à l'affichage et à l'installation, pas dans le chargement d'un
modèle. Ce qui se mesure ici :

- **Taille du binaire** : 18 044 416 o contre 18 038 784 o = **+5 632 o (+0,03 %)**.
- **Surcoût de la détection ROCm** : `strataWindowsCards` lance PowerShell, **12 s mesurées**. Elle
  est **cachée 10 minutes** et court derrière un test léger : **moteur installé = réponse vide sans
  lancer PowerShell**. L'avis de divergence, lui, passe **avant** cet appel : **zéro surcoût mesuré
  sur `/api/status`**.
- **Le « + » des presets** ajoute **une question** à un geste de création, pas un appel réseau.
- **La table des variantes** est lue à l'installation, pas au chargement d'un modèle.

**Les chiffres de débit ci-dessous concernent le moteur Strata 0.1.72, que cette version épingle,
pas le code de cette version.** Configuration de la mesure, pour qu'elle se relise : **Radeon AI PRO
R9700 (gfx1201), 32 624 Mio**, modèle **FLASH NEXT SWIFT 1.5 IQ3_S ABLITERATED** (pack
`swift-iq3_s`), moteur **Strata 0.1.72 HIP**, réserve `MOE_VRAM_RESERVE=1024`, leviers
`STRATA_HIP_WMMA=1` + `STRATA_ROUTE_TAIL_SKIP=7`, **passe froide prouvée par le `prompt_n` complet à
chaque requête** (4 093 / 16 387 / 43 130 / 87 284 / 131 438 / 205 161 / 239 505 jetons, jamais 5),
3 décembre. **Les deux bras ont joué les mêmes requêtes gelées**, bundle vérifié identique au
sha-256 sur les deux moteurs (`build.json` `BC6C1F81…`, `MANIFEST` `E75EFF8B…`, 34/34 fichiers de
requêtes, 0 divergent), mêmes leviers, même réserve.

**Les médianes du 0.1.72, mesurées sur ses 19 passes froides** : préfill **1 439,0 tok/s**,
décodage **86,2 tok/s**. L'aiguille de passe froide est vraie sur les cinq requêtes longues.

| scénario (jetons lus) | préfill, 0.1.72 contre 0.1.67 | décodage, 0.1.72 contre 0.1.67 | mural 0.1.72 | mural 0.1.67 |
|---|---|---|---|---|
| 4k (4 093) | **+10,6 %** | **−7,0 %** | *non retenu* | 9,7 s |
| 16k (16 387) | **+17,6 %** | **−6,0 %** | *non retenu* | 17,4 s |
| 32k (43 130) | **+29,6 %** | — | *non retenu* | 36,3 s |
| 64k (87 284) | **+30,4 %** | — | **51,2 s** | 65,8 s (**−22,2 %**) |
| 98k (131 438) | — | **+10,2 %** | *non retenu* | 96,8 s |
| 75 % (205 161) | — | **+21,8 %** | *non retenu* | 147,5 s |
| 87 % (239 505) | — | **+7,4 %** | **168,6 s** | 171,7 s |

*Non retenu* = le mural de ce scénario n'a pas été retenu au 0.1.72 par le comparateur du banc ;
**je ne calcule pas à sa place un nombre que je n'ai pas mesuré.** Les taux du 0.1.67, eux, sont les
absolus mesurés et publiés à `1.3.1`.

**Ce que la mesure dit, avec ses limites, toutes nommées** : le 0.1.72 gagne le **préfill**
(+10,6 % à 4k, +17,6 % à 16k, +29,6 % à 32k, **+30,4 % à 64k**) et le **décodage** sur les requêtes
longues (+21,8 % à 75 %, +10,2 % à 98k, +7,4 % à 87 %) ; il **perd du décodage sur les requêtes
courtes et moyennes** (−7,0 % à 4k, −6,0 % à 16k). Le **mural** raccourcit où il a été retenu :
**51,2 s contre 65,8 s à 64k (−22,2 %)**, 168,6 s contre 171,7 s à 87 %. **Ce qui affaiblit le
chiffre** : le levier `TAIL_SKIP` change les réponses, donc **le nombre de jetons générés diffère
entre les deux bras sur sept requêtes sur huit** ; seule la requête à 64k a le même `n` des deux
côtés, et son **+28,5 % de taux effectif est le seul chiffre propre**. **Biais non neutralisé** : un
navigateur (33 processus, 10,2 Go) et Discord (6 processus, 1,5 Go) tournaient pendant le banc du
0.1.72, et le moteur déclare **3 673 Mio libres** au 0.1.72 contre **4 193** au 0.1.67 — **le 0.1.72
a donc joué sur un poste plus chargé, à son désavantage**. Apparié sur le cache d'experts, mesuré
dans les deux bannières : **12 713 slots / 25,42 GiB** des deux côtés (le 0.1.59 était à 9 746).

**Un levier écarté avec preuve** : `--fast-kernels` (annoncé +23 à 55 % de décodage) est **refusé par
le moteur qui sert** — `unknown argument: --fast-kernels` — et **0 occurrence** de ce nom dans
`strata.exe` (61 510 144 o), `serve/server.py` et `setup.py`. Le fichier qui le définit le nomme
lui-même : `Switch("inkling_fast_kernels", "Inkling: this card's fast kernel set" …)`. **Voie
Inkling, pas la nôtre.**

## Ce qui n'est pas là, dit franchement

- **La voie ROCm de llama.cpp n'a pas abouti sur ce poste** : le paquet ne livre pas ses
  bibliothèques, la sonde refuse. La détection **ouvre la porte**, elle ne fait pas marcher un
  paquet dont les bibliothèques manquent (`hipblas.dll` dans le dossier du binaire **et** le `bin`
  ROCm au PATH).
- **L'avis de divergence nomme une version, pas une installation** : il lit ce que le poste déclare
  et ce que le paquet attend. Il ne vérifie pas que l'installeur AMD ROCm fera tourner ce paquet sur
  **cette** puce, et il ne promet rien — un filet le lui interdit.
- **La table des puces AMD du poseur reste incomplète** : son `default` envoie `hip-rdna3` à toute
  puce AMD absente de sa table `DEV_`, sans signaler l'absence de correspondance (trou nommé à
  `1.3.1`, non corrigé ici).
- **Le mode « compilé » n'installe toujours rien** : `buildLlamacpp` n'a aucun appelant, et
  `aidros engine` n'offre que `status | install | repair`.
- **`aidros update` reste court-circuité sur ce poste** (`parallel_profile.go:274`, `:282`) : la
  release vaut pour une machine qui installe depuis GitHub.
- **Le « + » ne connaît pas le moteur du preset qu'il crée** : il **demande**, il ne se souvient pas.
  La liste des presets sait déjà à quel moteur appartient un preset existant (`06-settings.js:163`,
  `x.moe ? openMoe(x.id) : openPreset(x.id)`), le « + », lui, repart de zéro à chaque fois.
- **La liste blanche de `moe_portable_install.ps1:118` est morte depuis 0.2.22** : le manifeste
  n'a plus besoin de la source, mais le code la télécharge et la déplie toujours.

## État sur le poste de fabrication

`aidros-1.3.3.exe` **en service** : pid 26904 et 34452, `/api/status` rend `"version":"1.3.3"`,
état `active`, santé vraie, port moteur **18080**, `load_error` **vide**, **`warn` vide**, preset
`FLASH NEXT SWIFT 1.5 IQ3_S ABLITERATED · HIP 0.1.72`. **L'application en service reconnaît donc le
moteur épinglé 0.1.72** : l'avertissement de l'épingle, qui venait de l'exécutable précédent, est
**éteint**.

**Rien n'a été arrêté ni déplacé pendant la pose** : le binaire neuf est posé **à côté** de celui
qui me portait, jamais par-dessus ; les points de retour ont été relus **avant et après**, tailles
et sha **complets** comparés au relevé du haut. `aidros-1.3.2.exe` (18 038 784 o, sha `85E31535…`)
**taille et sha inchangés** ; `data\bin\aidros.exe` 1.2.0 (sha `DB0C06F5…`) inchangé. **La relance
sur le 1.3.3 s'est jouée à la main de l'humain**, dans la minute.

⚠ **Un exécutoire neuf n'est pas passif sur les données partagées** : `version` joue la migration au
lancement, et `bddtchat.db` (512 Mo) est du bbolt à verrou exclusif. Cette fois l'identité a été
relue **dans le fichier**, et l'appel s'est limité à `--version`, qui court-circuite :
`aidros-1.3.3.exe --version` rend `aidros 1.3.3`.

⚠ **`aidros-1.3.0.exe` n'est plus à la racine** : il y était encore **verrouillé** (en service) lors
de la pose du 1.3.2 le 3 au matin, il a disparu depuis. Un retour arrière au 1.3.0 demande donc de
le rebâtir ou de le reprendre à la release publique `v1.3.0`.

## Ce qui est monté après la construction du binaire

Le binaire décrit plus haut est bâti depuis `a337730`. **La présente fiche et les présentes notes
sont committées après lui** : l'étiquette `v1.3.3` portera donc un commit **postérieur** à
`a337730`, dont le seul contenu est cette documentation. C'est le même ordre qu'à `1.3.0` et à
`1.3.1`, et la clé `commit` de `BUILD.json` nomme le commit **construit**, pas le commit de la fiche.

**Conséquence, dite à l'avance** : le CI bâtit ses actifs depuis le commit étiqueté, sur
`./cmd/aidros` — **six cibles** (linux, linux-arm, macos, macos-arm, windows.exe, windows-arm.exe),
plus les deux zips du bundle macOS et `SHA256SUMS`. Ces actifs contiendront donc `BUILD.json` et
`RELEASE_NOTES.md` de plus que le binaire de ce poste — deux fichiers de documentation, **aucun
fichier de code**. Le `sha256` cité plus haut est celui du binaire de **ce poste** (`./cmd/ajean-memory-test`),
pas celui des actifs du CI : les deux ne coïncident pas, mesure du 23/11 sur `1.2.0`.

⭐ **La révision du commit est bien dans mes octets, et la mesure contredit deux fois ma mémoire.**
`vcs.revision=` présent **×2**, valeur relue `a33773063be1210eb392f4b800d3c6e17625949f` ; le 1.3.2
porte la sienne (`e94d0571fc3b…`) ×2 aussi. Les formes longues sont absentes (`git.build.vcs.revision`
×0, `git.commit` ×0) : **c'était le motif qui ne mordait pas**, pas l'absence de la révision. Le
binaire rebâti sur `e398f00` avait le même sha256 que celui bâti sur `4eab2ea` (mesure du 2/12) : la
leçon « déplacer l'étiquette change le binaire » vaut **pour les actifs du CI**, pas pour mes exes.
⚠ `vcs.modified=true` : les trois fichiers **non suivis** de l'atelier rendent l'arbre « dirty » ;
le code suivi, lui, était propre (garde nommée sur `internal`, `cmd`, `ui`, `tools`).

## Ascendance

Aidros est un dépôt **distinct** de `nathaninline/ajean` : la scission est actée, les historiques n'ont
plus d'ancêtre commun. Les ports de l'amont s'étudient un par un, pour ce qu'ils apportent chez nous.
