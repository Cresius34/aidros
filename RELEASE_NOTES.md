# Aidros `2.4.3` — correctifs de sécurité et de robustesse

## Patch note concise

- Les routes de mutation exigent `POST` et refusent les corps JSON invalides ou ambigus.
- La mémoire Aidros v2, les copies du coffre et les suppressions de projets sont validées avant toute écriture ou destruction.
- Les trames et le cluster refusent les identifiants sans hasard, les nombres invalides et les annulations ou placements dangereux.
- Le jeton Hugging Face est limité à `huggingface.co` et les libellés visibles portent la marque Aidros.

Validation locale : tests Go, `go vet` Windows/Linux et staticcheck. Publication par le workflow `release` sur `v2.4.3`.

---

# Aidros `2.4.2` — lecture du moteur actif, sorties d'outils adaptées au contexte et installation MoE plus lisible

## 2.4.2 — correctifs et ajouts depuis la 2.4.0

La release `v2.4.1` n'est pas publiée : les changements intermédiaires sont regroupés dans cette 2.4.2.

- **Moteur réellement en fonctionnement** : `/api/status` lit le port du preset, suit le processus jusqu'à l'exécutable Strata et relit son `BUILD.json`. Le statut expose `moteur_en_fonction` et son chemin, puis signale un écart avec le moteur posé. Le lecteur `strata-vision-hip.exe` est exclu de cette lecture pour éviter une ambiguïté.
- **Sélecteur et panneau MoE** : le moteur posé est résolu par son dossier et son exécutable, plutôt que par le millésime seul. Les réglages affichés viennent de la donnée lue et en indiquent la source.
- **Installation et leviers** : le poseur replie le control sur l'arbre existant, le millésime nommé par le feed est accepté, et les variables `STRATA_*` du preset sont appliquées à son moteur. Le poste commande le moteur choisi au lieu de refuser sur la seule divergence de version.
- **Veille et catalogue** : la comparaison du millésime du moteur publié n'est plus figée sur une valeur du poste ; les paquets proposés suivent le fabricant et la carte du poste.
- **Sorties d'outils** : la limite suit le contexte réel, avec un minimum de 8 000 caractères ; les sorties `bash` conservent leur tête et leur queue.
- **CI et dépendances** : les filets de la course CI jugent la plateforme, pas la machine du coureur ; `transformers` passe à 5.25.0 pour l'alerte Dependabot #57.
- **Ressources Windows et documentation** : les quatre `.syso` annoncent la version 2.4.2 ; NemoChonk entre dans les notes de version et les deux README.

Périmètre de code relu : `6c763d9..d2dbfb7`, soit 25 commits. La fiche et les notes sont dans le commit de documentation suivant ; aucune étiquette `v2.4.1` n'est créée.

---

# Aidros `2.4.0` — l'orchestrateur Mobius entre dans la barre d'onglets, le preset choisit son moteur posé, et le dépôt se défait de ses commentaires

## Vue d'ensemble

**Quarante-deux commits au-dessus de `v2.3.5`** — **334 fichiers, +14 714 / −19 822**, comptés par `git diff --shortstat` sur la plage `5c88a5a..b7e7fca`. **Les deux passes qui retirent les commentaires du dépôt tiennent à elles seules 292 fichiers et −19 821 lignes** (`9422552` + `e477e03`) : le chiffre d'en bas est celui d'un ménage, pas d'une régression. **Le travail de code, hors ces deux passes : 35 fichiers +8 667 / −354 avant elles, 39 fichiers +5 095 / −98 après.** **170 fonctions de test ajoutées, aucune retirée.**

**Pourquoi le cran du milieu, mesuré et non déclaré.** Un paquet Go neuf apparaît au dépôt — `internal/trame`, **8 fichiers, 99 284 o** (1 485 lignes de production, 1 230 de test) — et une page neuve de **1 582 lignes** (`ui/orchestrateur.html`, 76 780 o) entre dans la barre d'onglets. Côté moteur, le preset choisit désormais **le moteur que son modèle peut réellement faire tourner**, et l'installateur **pose le moteur que le catalogue du fabricant nomme pour la carte**, plus celui que son manifeste embarqué imposait. Un cran du milieu, pas du bout.

**Ce que cette révision change pour celui qui regarde l'écran** : un deuxième onglet, **Orchestrateur Mobius**, qui tisse des procédures sur un canevas et se déclare **ALPHA** ; la carte du moteur MoE **nomme le moteur choisi**, et son sélecteur ne propose plus un moteur que l'installateur refuserait ; le réglage du modèle d'un nœud se choisit **dans les presets du poste** ; un nœud **éteint** laisse passer ses messages et se range avec sa note, au lieu de figer le clic.

## L'orchestrateur Mobius — vingt-deux commits, et un état qui se lit

**Ce qui est écrit, du registre à l'écran.** Le paquet `internal/trame` tient le registre des nœuds, le moteur qui tisse, le magasin des passes et les voies d'exécution ; `internal/aidros` y ajoute ses trois fichiers de branchement (**1 047 lignes** : le magasin, les routes, les voies) et **cinq routes** branchées au serveur (`/api/trames`, `/api/trame/types`, `/api/trame/tisser`, `/api/trame/passes`, `/api/trame/reglages`). L'onglet s'ouvre, la page se sert et se relit, le bouton `+` crée son nœud, les boutons du nœud se posent au-dessus de lui et répondent au clic (`setPointerCapture` jouait sur le parent et le troisième argument ne disait rien), les câbles se colorent par famille, **une entrée ne reçoit qu'un seul lien**, et la courbure d'un lien ne dépasse plus la moitié de l'écart entre ses ports. La trame non rangée survit au changement d'onglet. Les mentions de n8n sortent du dépôt : la trame se nomme elle-même.

⭐ **Mobius dit lui-même ce qu'il garantit.** `GET /api/trame/types` rend chaque brique avec son degré d'assurance, **mesuré le 22/12 sur le poste qui tourne : 21 briques — 15 `assure`, 5 `construit_non_teste`, 1 `annonce_sans_executeur`** ; les cinq déclencheurs déclarés sont `manuel`, `planifie`, `sur_mail`, `sur_webhook`, `sur_evenement_aidros`. **L'alpha n'est donc pas une étiquette de pudeur : c'est une colonne du registre.** Un poste qui n'a rien tissé rend `trames_total: 0`, et l'absence est affichée comme une absence.

⚠ **Ce qui n'est pas joué, nommé pour ne pas être lu comme un succès** : faire **tourner** une procédure bout en bout sur un poste qui ne l'a pas tissée, et la reprendre où elle s'est arrêtée. Les cinq briques `construit_non_teste` sont le nœud du voisin, l'encodeur d'images ComfyUI (deux voies) et la boîte mail (deux voies) : **la voie est écrite, mesurée seulement si le voisin répond sur ce réseau.**

## Le preset choisit le moteur de son modèle, et l'installateur pose ce que le fabricant nomme

**Le défaut, mesuré avant d'être corrigé.** Le sélecteur proposait les moteurs **posés**, quel que soit le modèle choisi ; l'installateur, lui, garde le garde-fou de son manifeste. Résultat mesuré sur le 0.1.88 posé : **le garde-fou refuse treize familles sur quatorze** — le feed du fabricant ne nomme le moteur général `windows-x86_64/hip` **qu'en 0.1.84**, et `qwen4-35b-a3b` n'existe qu'en 0.1.89. Et la phrase qui l'expliquait **était jetée par l'appelant** : l'avis arrivait en `error`, l'appelant rendait sa propre conclusion.

**Ce qui est écrit, en quatre temps.** `2385f73` lit le catalogue du fabricant (**plateforme, variante de la carte, sha du paquet**) et choisit le paquet de la carte ; `1e6779b` pose **ce que ce catalogue nomme**, plus le seul du manifeste embarqué ; `313f820` refuse un moteur que l'installateur ne peut pas poser ; `ab6c374` et `64b64cc` font consulter **le catalogue du moteur choisi**, non celui de l'épinglée. En amont, `50f7161` relit **le dossier du moteur posé**, `9cac9a7` et `d06381e` font descendre le mode « moteur seul » jusqu'à l'installateur et y déclarent les arbres posés à la main, `12bdb59` **résout la référence du composant par python**, `b6031cc` arrête le moteur en place avant de lancer l'installation, `eb4ff8c` joint **la famille du catalogue au moteur de sa forme** (une règle, pas une table). `2e31c9e` rend le preset **choisissez son moteur posé** et **veille le control du dossier** en arrière-plan (cache à mutex, TTL de trente minutes, rendu dans l'avis du statut — le statut est frappé toutes les quelques secondes, jamais de réseau synchrone).

⭐ **La liste des moteurs ne promet que ce qui est posable.** `millésimesStrataDuFeed` écarte **tout paquet sans url ni sha256**, comme le font déjà `choisirFormeStrata` et `choisirPaquetMoteur` : un millésime nommé sans empreinte ne peut pas être vérifié, donc il ne se propose pas. `millésimesCompatibles` joint ensuite **les deux sources qui disent vrai** — le catalogue du fabricant pour les moteurs à poser, **et le catalogue déjà lu du moteur posé** pour un moteur qui est sur le disque. Le panneau rend la liste triée sous `moteurs_compatibles` et `moteur_recent`.

⭐ **La vision se choisit où l'encodeur d'images est là.** Le catalogue du 0.1.88 annonce `images: 1` sur les **14 familles** et `images_reader` sur les **82 tailles** ; le JS verrouillait « HIP = texte », alors que le `setup.py` du fabricant construit bien `strata-vision-hip.exe` (`hip_vision`, `hip_reader`, `build_vision_hip`). La case suit `vision_available` — **un contrôle par fichiers (l'exécutable et son mmproj), pas une étiquette de backend** — et `moe.vision_absente` en nomme la raison. **Deux clés d'interface, sept langues**, relues par `verify-i18n`.

⚠ **Le contrôle du moteur résout le composant en lançant python.** `12bdb59` demande à l'interpréteur du poste où vit le composant. C'est **une exécution de plus sur la voie du contrôle**, pas une lecture de fichier : à relire si un poste n'a pas python sous la main.

⭐ **NemoChonk entre dans Aidros, avec la mise à jour du moteur.** NemoChonk n'est pas un modèle que Strata publie dans sa ligne `engine` commune : le fabricant le tient dans `shape_engines`, en variante taillée pour la carte (`strata-nemochonk-0.1.88-windows-x86_64-hip.tar.gz`, 610 634 182 o, **gfx1201 couverte**, ROCm 10.2.0). Aidros ne la nommait pas — `nemochonk` et `shape_engines` à **zéro occurrence** dans le code — et l'installateur refusait le modèle **parce qu'il consultait le catalogue du moteur épinglé**, là où la modale consultait déjà celui du moteur choisi (`ab6c374`). Depuis cette révision, **le feed du fabricant se lit, le paquet de la carte se choisit par sa table (plateforme, variante, empreinte), et le preset peut pointer le millésime qui porte le modèle.** **Quatre commits le portent : `2385f73` (le feed se lit), `1c85848`, `eb4ff8c` (la famille joint le moteur de sa forme), `12bdb59`.** ⚠ **Cette fiche est relue après coup sur l'ordre de Julien : la version publiée de la 2.4.0 ne nommait NemoChonk qu'une fois, et pour un point ouvert (`MOE_TOOLKIT`).** Le support était donc **annoncé par le code et absent du récit** ; les deux README, eux, ne le nommaient **pas du tout** (×0 dans les deux). Le paragraphe ci-dessous est ce qui manque.

**Joué sur le poste, mesuré au poste.** Le preset `FLASH NEXT CLASSIQUE NEMOCHONK Ultra · HIP` démarre `strata-nemochonk.exe` sur `NemoChonk-Nano-95B-A7B-Ultra.strata` avec son draft `DMTP5`, `--spec 3`, contexte 262 144 ; `/v1/models` rend `id=nemochonk-ultra`. **À froid, une requête de 3 028 jetons sans cache : 400,6 jetons/s de préfill, 49,3 jetons/s de décodage sur 64 jetons, brouillon accepté 26 fois sur 38 (68,4 %).** ⚠ **Non mesuré** : aucune comparaison appariée contre le modèle de référence — le moteur n'a pas été basculé, aucune instance n'a été redémarrée. ⚠ **Le dossier posé porte `BUILD.json` 0.1.88 sous un CONTROL 0.1.90** : deux champs distincts, mesurés sur les trois dossiers du disque. Comme le manifeste épinglé de l'application reste 0.1.84, **l'avertissement du millésime s'affiche et le moteur démarre** — c'est l'assouplissement du 21/11 qui joue, pas une anomalie. `MOE_TOOLKIT=13`, porté par ce preset en HIP, reste **non instruit**.

## Le poste, son port, son appairage, ses commentaires

`e5b94b7` **monte le moteur épinglé à Strata 0.1.84** et le paquet Control à l'avenant : `strataSourceVersion` 0.2.34, `strataVersion` 0.1.84, `strataControlVersion` 0.1.84, `strataSourceCommit` `eb6613fa`, **sept URL et sept empreintes** du manifeste relues au fichier. `8b5e0f6` fait reconnaître au poseur **la racine de données du build portable par son contenu** (les deux arborescences existent sur le poste, la présence ne suffisait pas) ; `ccc47ba` sert le lien du dépôt **par les deux entrées du serveur**. `234da4c` fait choisir le réglage modèle du nœud **dans les presets du poste** ; `3fe50b9` donne au nœud du moteur la voie du poste. `7d14b37` range un nœud **éteint** avec sa note et laisse passer ses messages ; `234efc0` **sort l'identifiant du nœud de sa boucle** — une boucle sans fin dans la page satellite gelait le clic ; `1d080ad` et `2319742` font relire aux filets **la racine réelle** au lieu de nommer un dossier mort, et jouent l'appairage qu'ils promettent. `9422552` et `e477e03` retirent les commentaires de code du dépôt (voir la fiche `retire-commentaires-depot-2026-12-19`).

## Preuves, jouées et non relues

**Les juges du dépôt, sur l'arbre de la fiche** : `gofmt -l` **muet** (après son `-w` sur `backend_moe_strata.go`, qui réalignait deux champs de struct) · `go build ./...` **muet** · `go vet` **muet sous windows/amd64 et sous linux/amd64** · **`staticcheck` muet** — il avait d'abord nommé **un `U1000` que j'avais ajouté aujourd'hui** (`moteurCompatibleStrata`, aucune voie ne l'appelait) : retiré, la règle du dépôt est zéro avertissement, et `staticcheck.conf` écarte une règle de nommage, pas les fonctions mortes · **suite complète `ok 176,668 s`, 0 FAIL, 0 panic** · `node --check` muet sur les deux JS touchés · `verify-i18n` : « **every language has exactly the same keys as fr** », aucun ⚠ ne nomme mes deux clés · **0 commentaire ajouté dans le code de production** (onze lignes que j'avais écrites sont sorties avant le commit, la consigne du 28/11).

⭐ **Le banc de contre-épreuves, rejoué sur l'état committé : 27 rougissements sur 29 filets, 0 rétablissement faux** (les sept fichiers relus au SHA-256). **Deux non-jugées nommées**, qui ne sont pas des réussites : C14 cherche `if !d.vision_available` et C16 une forme de `moeRemplir` que l'écriture a refactorée — l'état jugé est atteint par un autre chemin, **la mutation ne peut pas l'atteindre**.

**L'exécutable posé à côté** : `C:\ProgramData\Aidros\aidros-2.4.0.exe`, **20 176 896 o**, sha256 `B141FE66FAAA0634821DDF44EAD50FBC93DB2DBDAD937190DBA295B956C273EA`, **FileVersion et ProductVersion `2.4.0`** relus par `GetVersionInfo` (la méthode statique `GetFileVersionInfo()` n'existe pas, leçon du 14/12), bâti depuis `b7e7fca` sur **un arbre propre** (`git status --porcelain` muet avant le `go build`). **Dans ses octets** : `vcs.revision=b7e7fca` **×2**, `vcs.modified=false` **×2**, `vcs.modified=true` **×0**, `go1.27.5` ×2, `2.4.0` **×8**, `2.3.5` **×0**, `moteurs_compatibles` **×4**, `moteur_recent` ×3, `moe.moteur_absent` **×8**, `moe.vision_absente` **×8**, `moeMoteursCompat` ×3, `moeChoisirFamille` ×2, `familleDansLeCatalogue` ×1, `lireFeedStrataEnCache` ×1, `rafraichirFeedStrata` ×2. **Contrôle négatif nommé** : `moteurCompatibleStrata` **×0** — la fonction que `staticcheck` a fait retirer aujourd'hui, **preuve que l'exe est bâti après le retrait**.

⚠ **Test instable nommé, non attribué** : `TestCorpsEcritureDiffuseParLigne` (`llm_stream_body_test.go:180`, « le corps n'a été diffusé que 0 fois ») a rougi **au premier jeu de la suite**, puis **5/5 vert seul**, puis **0 rouge au second jeu complet**. Cause non lue : ni la tranche, ni le millésime ne nomment ce chemin ; je ne l'attribue à rien.

## Sécurité, et les deux coureurs qui rougeaient

**Les deux alertes Dependabot ouvertes, lues à l'API, sont tranchées.**

- **#57 — `transformers` `< 5.25.0`, high** (GHSA `p9cj-vqc4-6qf6`, CVE-2026-145808 : le serveur `serve` du fabricant n'applique pas son épingle `force_model` sur `/load_model` et `/v1/audio/transcriptions`, un client non authentifié peut charger un modèle choisi, et `trust_remote_code` exécute son code). **Le bump est de trois lignes, pas d'une** : 5.25.0 exige `huggingface-hub>=2.4.0,<3.0`, et `sentence-transformers` 6.1.0 refuse le hub 2.x. Donc `sentence-transformers` 6.1.0→**6.3.0**, `transformers` 5.20.0→**5.25.0**, `huggingface-hub` 1.33.0→**2.8.0** dans `tools/embedding-test/embedding-requirements.txt`, la **seule** place du dépôt où ces versions sont écrites. ⚠ **L'exposition chez nous est nulle, mesurée le 22/12** : `force_model`, `trust_remote_code`, `transformers serve` à **zéro occurrence** dans le dépôt, et le serveur de nos tests est le nôtre (`embedding_server.py`, un `ThreadingHTTPServer`). Le bump est dû à la ligne du fichier, pas à une urgence de bascule. ⚠ **Non mesuré** : les tests python (`smoke_multimodal.py`, `test_embedding_server.py`) n'ont pas été joués sous 5.25.0. Ce qui est mesuré, c'est la **résolution** : `pip install --dry-run` sur le jeu monté, **code 0**.
- **#58 — `Pillow` `<= 13.0.0`, medium** (GHSA `rr9w-vmjp-9cg9`, CVE-2026-137940 : une division entière et un modulo d'`ImageMath` peuvent déclencher une exception matérielle), publiée le 22/12. **Aucun correctif n'existe à ce jour, mesuré chez le fabricant** : `first_patched_version` vide, et `pillow` **13.0.0 est la dernière version publiée** (rien en 13.1, 14, 15). Rien à bump — l'alerte reste ouverte jusqu'à la prochaine publication de Pillow.

**⭐ Les deux voyants rouges de la course CI `#100` n'étaient pas des régressions de la 2.4.0, mais des filets qui ne jugeaient que mon poste.** Établi en appariant avec la course `#98` (la 2.3.5) : son job `test` était **vert**, donc les trois rouges sont neufs et viennent de la plage poussée.

- `TestHomeDependDeLArchive` et sa garde d'à côté (`home_preflight_cresius_test.go:187` et `:200`) exigeaient **l'installation réelle du poste** — la base sous l'un de ses deux noms, et un exécutable à côté. Un coureur Linux ou macOS ne la porte pas, `defaultAidrosHome()` y rend `/etc/aidros` : **rouge sur une machine qui n'a rien à juger**. Devenues `t.Skip`, le message dit ce qui manque ; **la garde joue toujours sur le poste**, où elle passe.
- `TestLeSecoursNommeCeQuiEstPose` et `TestLaFamilleDeLaRouteTraverseJusquauManifeste` (`moteur_feed_strata_test.go`) appelaient `manifesteSelonLeFeed`, qui lisait `runtime.GOOS` **de la machine** sur une fixture figée sur la matière d'un feed **Windows** (`windows-x86_64` seul) : rouge sur Linux (« le feed nomme 0.1.89 pour hip-rx9070 ») et sur macOS (« aucun paquet engine hip sur macos-arm64 »). **La plateforme devient un paramètre de la fonction** — sa sœur `millésimesStrataDuFeed` le fait déjà, la voie est écrite — et les cinq points d'appel du filet nomment la plateforme de leur matière. **La production ne change pas de comportement** : son appelant unique résout toujours `plateformeStrata(runtime.GOOS, runtime.GOARCH)`.

**Jouées sous Linux, la machine du coureur, avec Docker** (`golang:1.27.5`, `GOTOOLCHAIN=local`, `CGO_ENABLED=0`) : `gofmt -l`, `go vet ./...`, `go build ./...` **muets**, et les trois filets **PASS / SKIP**. Sous Windows : `gofmt -l` muet, `go build`, `go vet` windows **et** linux **muets**, `go build` linux/arm64 muet, **`staticcheck` muet**, **suite complète `ok 179,739 s`, 0 FAIL**.


## Ce que le poste fait vraiment tourner, relu à l'écran

**Le poste servi est le 2.3.5**, pas le 2.4.0 : `/api/status` rend `version: 2.3.5`, preset `FLASH NEXT SWIFT 1.5 IQ3_S ABLITERATED · HIP 0.1.72`, et un `warn` **non vide qui porte aujourd'hui DEUX phrases** — « moteur 0.1.72, cette application épinglée 0.1.84 » **et** « control Strata 0.1.90 publié, le poste pose le 0.1.72 ». **La seconde vient de la veille ajoutée par `2e31c9e`** : chacune dit vrai, l'ensemble est verbeux tant que le preset ne concorde pas avec l'épinglé, et l'arbitrage de la formulation appartient à Julien. `/api/trames` répond **200** et `trames_total: 0`, `/api/trame/types` **200** et 13 246 o, `/api/trame/reglages` **200** : **les routes de Mobius sont servies dès aujourd'hui**, seule la donnée manque.

**La forme du millésime, relue avant d'écrire** : sept fichiers, **+12 / −12** — la constante Go, deux `versioninfo.json`, quatre `.syso` régénérés **en chemin complet avec leur icône** et relus en UTF-16 : **`2.4.0` deux fois chacun, `2.3.5` zéro fois**, tailles identiques au bump d'avant (28 968 / 29 008 o). Chaque `versioninfo.json` porte la version **lisible** (`StringFileInfo`) **et** la version **fixe** (`FixedFileInfo`, deux `"Patch": 0`, `"Minor": 4`) : `goversioninfo` refuse la paire discordante, leçon du 3/12 rejouée comme garde.

## Ce qui reste ouvert

1. **La bascule de l'exécutable, qui appartient à Julien et n'est pas un geste anodin** : le porteur qui me porte tient dans son arbre le moteur 18080, l'encodeur 18081 et ma propre shell — la bascule me tue, elle se joue par une tâche planifiée, pas par un `taskkill /T`.
2. **La relance du sélecteur sur un vrai poste** : ouvrir la carte du moteur, changer de modèle, **relire les trois chemins du `.env`** après un changement de moteur — c'est le contrat de la tranche, et il n'est pas encore joué à l'écran.
3. **`MOE_TOOLKIT=13`**, porté par le preset NemoChonk en HIP : son sens en HIP reste non instruit.
4. **La faim du dispatch** : le job de tête demande 2 048 Mio de VRAM, l'arithmétique du placeur rend 1 200 disponibles (2 224 libres − 0 retenu − 1 024 de marge). Le motif du refus a changé de cause le 16/12, **la faim reste**.
5. **La ligne du nœud gèle quatre champs à l'inscription** (`Version`, `Systeme`, `PortInterface`, `Roles`) : un seul est ressaisi au battement, le port **`18293`** reste faux (le poste écoute 18090/18190, aucun écouteur à 18293) et le hub lit ce chiffre pour placer des jobs.
6. **`transformers` et le nœud `huggingface-hub`** (alerte Dependabot #57) : non tranchés.

**La règle des six états, à la fiche** : 2.4.0 est **jouée** (suite, filets, banc, cross), **commise**, **posée à côté** ; elle n'est pas **servie**. La **poussée** et la **publication** se relisent dans `BUILD.json`, clé `git_a_pousse`.
