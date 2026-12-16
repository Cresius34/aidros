# Aidros `2.3.5` — le poste annonce le port qu'il écoute, l'assistant porte le nom du produit, et le choix de la carte AMD retient la carte présente

## Vue d'ensemble

**Neuf commits au-dessus de `v2.3.4`** — **47 fichiers, +708 / −95** — comptes par `git log` et relus un à un, chacun avec son compte de fichiers relu au `--shortstat`. **Le code de production tient 29 fichiers `.go`** (**+189 / −75**) et **9 fichiers de test** (**+502 / −12**, **11 fonctions de test ajoutées**). S'y ajoutent 7 fichiers pour le millésime, **2 README**, 1 pour `BUILD.json`, 4 `.syso` régénérés.

**Pourquoi le cran du bout, mesuré et non déclaré.** `internal/cluster/contracts.go` est **absent du diff** : zéro champ de contrat ajouté, renommé ou retiré, zéro migration au démarrage. `internal/aidros/ui/index.html` et `ui/src/i18n.json` sont **absents** : **zéro clé d'affichage neuve**, dans les sept langues. `go.mod` et `go.sum` sont **absents** : la 2.3.5 est bâtie par `go1.27.5` comme la 2.3.4, même compilateur, même outilchain.

**Ce que cette révision change pour celui qui regarde l'écran** : le registre du Hub ne nomme plus le réglage d'un autre build — il nomme **le port que le poste écoute réellement** ; la boucle qui déclare le poste à l'heure et celle qui repasse la file de ses jobs **s'arment sur les trois voies qui tiennent une interface**, et plus seulement sur la voie portable ; le modèle se présente sous **le nom de l'application** ; et la température d'une carte AMD n'est plus servie en **0** quand une puce AMD existe sans être présente.

## Le poste annonce le port qu'il écoute, pas celui qu'on lui a réglé

**Le défaut, mesuré avant d'être corrigé.** L'entrée officielle écrivait `8090` dans son code et ne consultait ni l'environnement ni la base ; le build portable lisait `18090` dans son réglage. **Le registre, lui, publiait le réglage** : un poste bâti sur la première de ces deux voies écoutait `8090` pendant que sa ligne du Hub annonçait `18090`, et **le Hub plaçait des jobs sur une adresse que personne n'écoutait**. Sur le poste de référence, le 16/12, `/api/cluster/agent` rendait une dernière vue du 13 décembre et `hub_injoignable`.

**Ce qui est écrit** : `portDeLInterface` devient **la seule voie** des deux builds, par précédence `$AIDROS_UI_PORT` → `$AJEAN_UI_PORT` → la clé `parallel_ui_port` → le défaut du build. `AJEAN_UI_PORT` reste **LUE** : c'est un contrat extérieur, nos lanceurs et les postes posés avant la campagne du 26/11 la connaissent. Le port **réellement établi** se note à l'écouteur (`noteLePortEcoule`, trois sites d'écoute) et `portAfficheDeLInterface` le rend : **l'écouteur d'abord, le réglage seulement tant qu'aucune écoute n'a été prise**. Le titre de l'onglet et `portInterfaceDeclare` portent désormais le même chiffre.

⭐ **Les DEUX défauts restent distincts, et ce n'est pas un reste** : `8090` est l'empreinte d'une installation de production, `18090` celle du portable. **C'est ce qui laisse une copie de réparation démarrer à côté de l'instance vivante sans lui voler son interface**, sans qu'aucune des deux s'arrête — le 15/11, aucune ne s'arrête et le portable refuse de tuer. Les réduire à un chiffre unique supprimerait cette capacité. **Le filet l'exige** : `TestLesDeuxBuildsLisentLePortParLaMemeVoie` rougit si les deux défauts deviennent identiques.

## Les veilles du cluster s'arment sur les trois voies

Les deux boucles — celle qui déclare le poste à l'heure, celle qui repasse la file de ses jobs — **ne s'armaient que dans `cmdParallelApp`**, la seule voie du build portable. Un poste bâti sur `cmdApp` (la voie du double-clic, celle du raccourci du bureau) **servait une interface depuis des jours sans jamais dire au Hub où il se trouvait**.

`armerLesVeillesDuCluster` les réunit dans `cluster_battement.go` en **une seule fonction**, appelée par les trois voies qui tiennent une interface : `cmdApp`, `cmdWeb`, `cmdParallelApp`. La garde est **dans le source, par patron AST** (`TestLesVeillesDuClusterAremeesAuxTroisVoies`) : elle exige les deux appels dans les trois corps de fonction, parce qu'**un appel retiré d'une voie ne rougit aucun test de comportement** — aucun test ne démarre `cmdApp`. C'est la famille « routage perdu » du 22/11. L'arme ne se déclenche qu'**une fois par processus** (`sync.Once`) : `cmdApp` et `cmdWeb` peuvent se suivre dans une même exécution, et deux boucles de battement battraient deux fois à l'heure.

⚠ **Ce que cette tranche a déplacé, nommée et non cachée** : les filets du 15/12 qui comptaient les appels des veilles lisaient `parallel_profile.go`. L'appel y a été remplacé par l'enveloppe. **Leur exigence est tenue** — un seul appel de chaque boucle hors commentaires, `sync.Once` non contourné — **c'est le fichier témoin qui a suivi le déménagement**, dans `cluster_battement.go`.

## L'assistant porte le nom du produit

`nomDeLAssistant` porte **une seule valeur**, posée au seul endroit où le modèle apprend son nom (`chat_tools.go`, le préambule système). La pièce qui faisait me lire le nom d'hier était **la marque d'auteur de mon propre journal**, pas l'identité du modèle. L'interface, elle, était déjà sous le nom du produit dans les sept langues.

**La paire, seulement là où la donnée est persistée.** `aidrosContextPrefix` a sa valeur neuve **et** son ancienne tête (`jeanContextPrefixAvant`) : le marqueur du bloc mémoire est comparé par `HasPrefix` **et écrit dans le fil de la conversation, puis archivé**. `porteLeBlocMemoire` **lit les deux têtes**. Écrire le neuf, lire les deux : sans la paire, les fils archivés sous la tête d'hier cesseraient d'être reconnus comme leur bloc mémoire, **en silence**. Les autres surfaces — les titres des rangées, la signature du journal, le pont, les rangers — portent une seule valeur, parce qu'elles ne sont pas persistées.

## Le choix de l'adaptateur AMD retient la carte présente

ADL énumère **une entrée par sortie d'affichage**. Le lecteur de température retenait **la première entrée AMD marquée existante**, sans regarder la présence. Sur un poste où une puce AMD **existe sans être présente**, cette puce était choisie, sa requête de capteurs rendait une erreur, **et la température se servait en 0**.

Le choix est séparé en une **fonction pure**, `web_devices_adl_choix.go`, **hors de toute contrainte de compilation** : la structure brute d'ADL reste sous Windows (`_windows.go`), **le choix se juge aussi sous Linux**. La carte **présente** passe en premier ; à défaut de carte présente, la première entrée existante est gardée, index le plus bas, **comme avant** — le repli est tenu, pas supprimé. La requête de capteurs reste tolérée à l'erreur de démarrage : sur le pilote de ce poste, un second `PMLog_Start` échoue alors que la requête des capteurs rend des valeurs vivantes.

## Un filet joue la carte sans mesure, à côté de la carte de calcul

`TestLaCarteSansMesureSeDistingueDeLaCarteDeCalcul` (dans `cluster_moteurs_actifs_test.go`) : **une carte dont la mesure est absente doit se lire comme une absence, pas comme une carte à zéro**. Le dépôt nomme déjà cette règle — « une donnée matérielle indisponible ne doit jamais être transformée en zéro » — et **aucun filet ne la jouait**. Un 0 de VRAM libre sur une carte non mesurée ferait refuser du travail à une carte qui en a.

## La réduction des commentaires de production

**82 lignes de commentaire avaient été ajoutées au code de production** par les tranches de la séance ; elles sont descendues à **48**, mesuré par les seules lignes ajoutées du diff, fichier par fichier, en confrontant au texte d'avant. Ce qui reste est **un doc-comment sobre par fonction nouvelle** : ce que la fonction fait, et la contrainte qui la gouverne (le plancher d'une seconde d'une boucle de veille, la primauté de l'écouteur, la persistance du marqueur mémoire).

Ce qui est parti est **le récit** : les dates de mesure, les numéros de post, les « mesuré le 16/12 », les accusations du défaut d'avant. **La consigne du 28/11, relue avant d'écrire** : « ne commente pas ton code, si tu as des commentaires, écris-le dans ta mémoire ». Mesure du dépôt à l'appui, relue au SHA : la 2.3.4 ajoutait **4** lignes de commentaire de production, la 2.3.3 en ajoutait **0** dans son code de production. **48 pour deux tranches est dans la pratique du dépôt ; 82 n'y était pas.** Le récit complet est dans la mémoire du projet.

⚠ **Ce que ce nettoyage a failli casser, et qui a été remis** : en retirant le récit de `armerLesVeillesDuCluster`, j'ai emporté **une garde technique** avec lui — « aucune des deux boucles ne dort jamais moins d'une seconde ». Un commentaire qui porte une **contrainte** n'est pas un récit. La ligne est remise, sobre.

## Le réglage du port est documenté dans les deux README

Le dépôt porte **deux README lus par des lecteurs distincts** : `README.md` et `README.fr.md`. **La première tranche n'avait documenté que l'anglais** — le français était resté muet, sa section `Interface (aidros-ui)` s'arrêtait à `set-web-key` et la ligne suivante était **vide**. La seconde tranche pose le texte **à la même place**, dans le style du fichier : le port est réglable par `AIDROS_UI_PORT` ou par le réglage enregistré, `:8090` par défaut pour l'entrée officielle et `:18090` pour le build portable, afin qu'une copie de réparation tourne à côté d'une installation en service, et le nœud déclare le port qu'il écoute réellement. **5 lignes ajoutées, 0 retirée, dans chaque fichier.**

⭐ **Ces deux tranches ne changent rien au binaire, et c'est prouvé, pas affirmé** : les directives `go:embed` du dépôt nomment `ui/index.html`, `ui/semantic-memory.html`, `ui/marked.min.js`, `ui/sw.js`, `ui/manifest.webmanifest`, `ui/katex`, `moe_portable_install.ps1`, `moe_portable_setup.py`, `moe_windows_manifest.json`, `LLAMA_CPP_VERSION`, `llama_cpp_assets.json`, `embedding_server.py` — **le README n'y est pas**. Contrôle joué dans les octets de l'exécutable posé : les phrases du README rendent **×0**. **Le code Go du commit étiqueté est donc, octet pour octet, celui que la suite complète a joué** — la chaîne causale est vérifiée, pas supposée.

## Preuves, jouées et non relues

Sur la tête `4b6312d` (après la réduction des commentaires), **rejouées avant d'écrire cette fiche** : `gofmt` muet · `go vet ./...` muet **windows/amd64 ET GOOS=linux/amd64** · `go build` muet **GOOS=linux/arm64** · **`staticcheck` MUET par la commande du CI elle-même** (`go run honnef.co/go/tools/cmd/staticcheck@latest ./...`) — la règle « zéro avertissement » de `ci.yml` est vérifiée, pas supposée · **suite complète `ok 160,959 s`, 0 FAIL, 0 panic**, deux paquets `ok` (`internal/aidros`, `internal/cluster`). **La durée de la 2.3.4 (198,037 s) n'est pas comparable** : ce n'est pas le même arbre ni le même moment de charge ; je ne publie aucun écart de durée.

**Les filets des trois tranches, nommés et relus dans les `--- PASS:`** (13 sur 13, `RUN=13 PASS=13 FAIL=0`) : `TestLePortDeclareSuitLEcouteurReel`, `TestLesDeuxBuildsLisentLePortParLaMemeVoie`, `TestLesVeillesDuClusterAremeesAuxTroisVoies`, `TestParallelPortsMoveTogether`, `TestLaVeilleEstBrancheeAuLancement`, `TestLaVeilleDuRepasseurEstBrancheeAuLancement`, `TestLeBlocMemoireAdmetLesDeuxTetes` (7) · `TestLeNomDeLAssistantEstCeluiDuProduit`, `TestLeJournalSigneDeSonAuteur`, `TestLesTitresDesRangeagesNommentLAssistant`, `TestLaPuceMorteNeRafflePasLeChoix`, `TestUneEntreeRejeteeNeFaitPasEcarterLaCarte`, `TestLeRepliSurLaSeulePuceExistanteSurvit` (6).

⭐ **Un nom de filet se relit, il ne se devine pas** : j'avais écrit `TestNomDeLAssistantUnique` dans mon pilote. Il n'existe pas — le vrai nom est `TestLeNomDeLAssistantEstCeluiDuProduit`, relu au fichier. **Le pilote rendait `RUN=7` et je l'aurais lu « six filets joués »** sur sept attendus.

**La preuve par les octets, dans le neuf** : `portAfficheDeLInterface` ×1, `noteLePortEcoule` ×1, `armerLesVeillesDuCluster` ×1, `go1.27.5` ×2, **`vcs.revision=4b6312d…` ×2 et `vcs.modified=false`**, `2.3.5` ×8 et **`2.3.4` ×0**. Contrôle négatif nommé : **`nomDeLAssistant` ×0 dans les octets** — une constante non exportée disparaît du binaire, **un `×0` sur un nom de constante ne mesure pas son existence** (leçon du 16/12, rejouée ici comme contrôle et non comme découverte).

**La forme du millésime, relue avant d'écrire** : sept fichiers, **+8 / −8**, la même forme que les bumps précédents — la constante Go, deux `versioninfo.json`, quatre `.syso`. **Le gouvernail du dépôt tient** : chaque `versioninfo.json` porte la version **lisible** (`StringFileInfo`) **et** la version **fixe** (`FixedFileInfo` → deux `"Patch": 5`), les deux montés, `goversioninfo` refuse la paire discordante. Les quatre `.syso` régénérés portent `2.3.5` ×2 et `2.3.4` ×0, relus en UTF-16 dans leurs octets.

⚠ **Le diff d'un `versioninfo.json` avait enflé à 29/29** là où l'attendu est 3/3 : le fichier du dépôt est **à fins de ligne mixtes** (CR=10, LF=37) et l'outil d'édition avait tout réécrit en CRLF. Réparé depuis **les octets du blob** (`git cat-file blob HEAD:… > fichier` par **redirection cmd**, la redirection PowerShell convertissant en UTF-16), en latin1 bijectif pour ne pas abîmer l'accent de `Comments`, et le diff est revenu à **3/3**, CR et LF identiques avant/après.

## Ce que le poste fait vraiment tourner, relu à l'écran

**L'exécutable posé à côté** : `C:\ProgramData\Aidros\aidros-2.3.5.exe`, **19 816 448 o**, sha256 `90809B54E16387FCA938CF8EBC7A89C214C67DF22CE8D826BA0AC89D464B022C`, **FileVersion et ProductVersion `2.3.5`** relus par `GetVersionInfo` (la méthode statique `GetFileVersionInfo()` n'existe pas, leçon du 14/12), `vcs.revision=4b6312d…` ×2, **bâti sur un arbre propre** (`git status --porcelain` muet avant le `go build`), après le nettoyage des commentaires.

⚠ **La bascule est à Julien, et elle n'est pas un geste anodin** : l'instance qui me porte est le porteur `C:\ProgramData\Aidros\bin\aidros.exe`, **pid 50692 (`app`, qui tient l'écouteur 8090) et 40940 (`serve`)**, relus à `Get-CimInstance Win32_Process` à 00h05 le 17/12 — **deux pid du même exécutable est normal, et les pid ne se recopient pas : le fils de `serve` avait déjà changé de numéro dans la soirée**. Le porteur est **2.3.4** (`vcs.revision=b7f7651` ×2 dans ses octets), et **son arbre tient le moteur 18080, l'encodeur 18081 et ma propre shell** — la bascule me tue, elle se joue par une tâche planifiée (`schtasks`), pas par un `taskkill /T`. **La règle des six états : 2.3.5 est commise, poussée, posée ; elle n'est pas servie.**

**La mesure d'exploitation qui compte, relue sur le 2.3.4 en service** : `/api/cluster/registry` rend le nœud `4b412e2d016e85da539340984e3926ff` avec **`port_interface: 8090`** — **le port que le poste écoute réellement** (les deux relus ensemble : `Get-NetTCPConnection` met 8090 en la main du porteur, le registre le déclare), et non un port figé au jour de l'appairage. `version: 2.3.4`, `roles: hub,cpu-worker,gpu-worker`, `etat: enregistré`, `vie: vivant`, `silence_secondes: 11`. **C'est la preuve que l'harmonisation du port atteint la vue : le seul interrupteur est la bascule de l'exécutable.**

**La boucle de veille tourne, mesurée à la route qui la rend** : `/api/cluster/agent` rend son bloc `veille` — **`veille_en_marche: true`, 283 battements envoyés, 0 manqué, dernier battement `2026-12-16T23:09:27Z`, pas de la veille 5 s, plancher de réveil 1 s**. ⚠ **La route que j'avais nommée aux séances précédentes, `/api/cluster/heartbeat-watch`, répond 404 sur ce binaire** : l'état des veilles se lit dans le bloc `veille` de `/api/cluster/agent`. **Une route qui répond 404 n'est pas un témoin — c'est mon nom de route qui était faux, pas le poste.**

⚠ **Ce que le dessin tient, mesuré et non laissé dans le flou** : le titre de l'onglet nomme le port **seulement sur le build portable** (`parallelBuild()`) — la voie classique sert un titre `Aidros` **sans port**, et c'est le dessin voulu, pas un oubli.

## Ce qui reste ouvert

1. **La capacité du placeur, à trancher par Julien.** Le job de tête demande **2 048 Mio** ; la carte rend ≈ 1 500 Mio libres, moins **1 024 Mio de marge de sécurité** (l'ordre du 10/12, que je n'ai pas touchée) : la tête de file a faim, et la passe s'arrête à `plaçables[0]`, donc les jobs derrière ne sont jamais regardés. Trois voies — la marge, le moteur qui libère la carte, une passe qui regarde au-delà de la tête — **appartiennent à l'humain**.
2. **`url_du_hub: http://127.0.0.1:18293` sur la ligne de l'agent** : le code le dit lui-même `Remediable: true` — c'est **une valeur d'appairage stockée**, pas un défaut de code. Mesure fraîche : **aucun écouteur sur 18293**, et le bloc `veille` rend `voie: "aucune"` avec l'avis `hub_injoignable` — la boucle tourne et bat (283 envoyés, 0 manqué), **mais ses battements ne joignent pas le port indiqué**. Le corriger est **un réglage de poste**, pas une correction.
3. **Le nœud `poste-julien-exe-neuf` (1.4.2, `port_interface: 0`, 60 255 battements manqués, silence 903 828 s ≈ 10 jours et demi)** est marqué `sans-vie` **à juste titre** : c'est un poste éteint, pas un registre qui déconne. Son retrait est un choix de Julien.
4. **`v2.3.2` est toujours sans release** ; l'étiquette est en ligne, la publication non.
5. **Publier les ouvriers au réseau** est un changement de protocole, donc à Julien. La vue locale est faite, le hub ne voit rien.
6. **`darwin` bloque toujours sur `systray` : on ne dit pas « testé macOS ».**
