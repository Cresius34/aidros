# Aidros `2.3.4` — la carte du nœud reçoit son architecture et son pilote, le placeur déduit la mémoire déjà retenue, et le poste redit son identité à chaque battement

## Vue d'ensemble

**Neuf commits au-dessus de `v2.3.3`**, 21 fichiers, **+1 249 / −126**, comptes relus sur `v2.3.3..HEAD` au moment de publier, champ par champ. **Le code tient 6 fichiers** de production (**+288 / −39**) et **7 fichiers de test** (**+952 / −78**, **25 fonctions de test ajoutées**) ; 7 fichiers pour le millésime, 1 pour `BUILD.json`, 4 `.syso` régénérés.

**Pourquoi le cran du bout, mesuré et non déclaré.** `internal/cluster/contracts.go` est **absent du diff** : zéro champ de contrat ajouté, renommé ou retiré, zéro migration au démarrage. `internal/aidros/web_server.go` est **absent** : zéro route HTTP neuve. `internal/aidros/ui/index.html` et `ui/src/i18n.json` sont **absents** : **zéro clé d'affichage neuve**, dans les sept langues — contrairement à la 2.3.3, où ce critère ne tenait pas (trois clés neuves). `go.mod` est **absent** : la 2.3.4 est bâtie par `go1.27.5` comme la 2.3.3, même compilateur, même outilchain.

**Ce que cette révision change pour celui qui regarde l'écran** : la carte matérielle du nœud nomme enfin **l'architecture de sa carte graphique** (`gfx1201`) et ses **cinq fournisseurs de mesures** sur la même ligne, et le registre du hub ne garde plus la version, le port et les rôles d'un poste **figés au jour de son appairage**.

## La carte reçoit son architecture par son nom, lue chez `strata-device`

**La découverte est dans mon propre filet.** La voie `strata-device` — celle qui lit la ligne `arch gfx…` rendue par l'outil d'énumération d'un moteur MoE posé sur le poste — **était au dépôt depuis le 11/12 et son fichier de test la jouait déjà** (`arch gfx1201` PASS). **Ce qui manquait, c'est que le câblage ne la demandait pas.** Ma page du 11/12 portait deux lignes qui se contredisaient depuis cinq jours : « seule voie qui connaisse l'architecture d'une AMD sous Windows » et, plus bas, « `"architecture":""` et c'est juste ». Le filet d'ensemble écrivait « aucune carte ne nomme son architecture (voie d'énumération hors service) » **et passait au vert**.

⭐ **Un vert qui annonce son propre trou dans un `t.Logf` est un TODO déguisé en succès** : il comptait dans mes « filets verts ». Garde : relire les `t.Logf` des filets qui passent.

**Ce qui est écrit** : `donneSonArchitecture` et `architecturesWindowsParNom` dans `web_devices.go`, **calque exact** de `donneSonPilote` posé le 11/12 pour le pilote, cache nommé `dureeCacheDesArches` comme `devCacheTTL` du même fichier. **Trois décisions, chacune gardée** :

- **l'appariement se fait par le NOM de la carte, jamais par l'ordre** — sinon le hub poserait un job `gfx1030` sur une `gfx1201` ;
- **une mesure directe ne cède devant une table plus vieille** — une architecture lue chez le moteur passe devant une table statique ;
- **une absence se garde** — sans quoi chaque énumération relancerait le moteur toutes les trois secondes.

⭐ **Le banc a trouvé ce que ma relecture ne voyait pas** : mon filet de cache comparait des **longueurs**, donc la casse « le cache ne tient jamais » restait **verte** — une table relue à l'identique a la même taille. Réparé par **une clé que le moteur ne peut pas rendre** : elle survit si le cache tient, disparaît s'il expire. Et **le dépôt avait déjà écrit cette recette le 11/12 pour le pilote** : je n'avais pas relu le filet jumeau.

## Le placeur du hub déduit la mémoire déjà retenue, et nomme ce qu'il ne comprend pas

Deux tranches du placeur, lisible l'une et l'autre :

- **`9bd5e0b` — la mémoire déjà retenue par les baux en cours est déduite de la capacité disponible.** Un placeur qui regardait la VRAM libre brute voyait une carte libre alors que le hub y avait déjà posé des réservations.
- **`d30f0de` — le nom court de l'exigence se tolère, une exigence inconnue se refuse.** `requirements.vram_mib` et `target.carte` se lisent sous leur nom court comme sous leur nom long ; une exigence que le placeur ne sait pas interpréter **fait un refus nommé**, elle ne devient pas un zéro silencieux. **Une donnée matérielle indisponible ne se transforme pas en zéro** : un job dont l'exigence est illisible qui serait placé « faute de contrainte » serait placé n'importe où.

## Le répasseur ne compte plus une réservation sans démarrage comme une tentative

Neuf jobs « en file » qui n'avaient jamais bougé. **Le compteur des tentatives comptait les réservations bien posées**, y compris celles qui n'avaient jamais démarré : trois jobs sur neuf avaient brûlé leur seul essai autorisé **en réservation expirée, sans exécution**, et se voyaient refuser toute nouvelle passe. Un job qui n'a jamais tourné n'a pas échoué.

La passe ne regarde qu'**une place par passe** et s'arrête à la tête de file : les six jobs jamais réservés restent derrière un job qui ne peut plus être placé. La carte de la veille nomme la voie prise (`aucune`, `place`, `rien`, `refuse`) — un dispatch muet serait un dispatch qu'on ne peut pas accuser.

## Le poste redit son identité à chaque battement, pas seulement sa version

Le registre du hub annonçait `1.4.2` à un poste qui tourne `2.3.2`, **et le hub lit ces champs pour placer le travail** : un poste qui a perdu son GPU se voyait encore prêter du travail de GPU. Cause relue : `Version`, `Systeme`, `Roles` et `PortInterface` étaient écrits **une seule fois, à l'inscription**, et le battement ne touchait que `DerniereVue`.

**Le remède est local, pas protocole** : le poste qui battement **chez lui** ressaisit ces champs depuis les mêmes voies que l'inscription, relus à l'heure du battement. La forme n'est pas inventée — le registre se corrige déjà ainsi pour `SchemaVersion` et `ProtocoleMajeur`. **La ligne du hub reçoit sa PROPRE ligne, jamais celle d'un nœud distant** : le battement reçu (`NodeHeartbeat`) ne porte aucun de ces champs, et les inventiver écraserait ce qu'un poste distant a déclaré. ⚠ **Ce que ça ne répare pas : les quatre champs gelés sont quatre, `084c8e7` en ressaisit un** ; les trois autres restent à trancher, et c'est du protocole.

## Deux corrections de tenue

- **Le garde d'arrêt attend que le job du moteur soit rangé, pas juste annulé** — l'annulation laissait le fils en vie pendant l'arrêt.
- **Le CI rouge, c'étaient mes filets** : quatre tests écrivaient dans **la racine machine** et non dans le répertoire de l'essai. Le rouge #83/#84 de la 2.3.3, jamais attribué, n'a pas repassé.

## Preuves, jouées et non relues

Sur la tête `4699591`, **rejouées avant d'écrire cette fiche** : `gofmt` muet · `go vet ./...` muet **windows/amd64 ET GOOS=linux/amd64** · `go build` muet **GOOS=linux/arm64** · **`staticcheck` MUET par la commande du CI elle-même** (`go run honnef.co/go/tools/cmd/staticcheck@latest ./...`) — la règle « zéro avertissement » de `ci.yml` est vérifiée, pas supposée · **verify-i18n : toutes les langues ont exactement les clés du français** (aucune clé d'interface n'est ajoutée ici) · **suite complète `ok 198,037 s`, 0 FAIL, 0 panic** · **la course CI #90 sur `4699591` est VERTE**, relue dans le JSON de l'API par son `head_sha` et non d'après le numéro de course.

**La preuve par les octets, dans le neuf :** `strata-device` ×3, `donneSonArchitecture` ×1, `memoireRetenu` ×5, `tentatives_courues` ×1, `ask-pct` ×12, `go1.27.5` ×2, **`vcs.revision=4699591…` ×2 et `vcs.modified=false`**. Deux contrôles négatifs nommés : `arch gfx` ×0 dans le binaire et `go1.26` ×1 (une dépendance, pas le compilateur) — **un `×0` sur une chaîne de voie ne mesure pas son existence** ; la preuve d'une fonctionnalité est la donnée qu'elle rend, pas sa chaîne.

**Les 25 filets ajoutés, comptés par le motif `func Test` dans les seules lignes AJOUTÉES du diff**, fichier par fichier : `cluster_allocation_test.go` 15, `cluster_pilote_et_architecture_test.go` 7, `cluster_repasseur_test.go` 2, `cluster_version_battement_test.go` 1. Trois fichiers nomment des ajouts **sans fonction neuve** (des cas dans des fonctions existantes) : les compter comme filets neufs serait un compte inventé.

**Commentaires de code, mesurées par commit et non en moyenne** : mes quatre commits de la séance ajoutent **4 lignes de commentaire dans le code de production** — la documentation de la fonction neuve `cheminDuMoteurMoEAvecOutil`, déplacée depuis son test ; **0** pour le placeur et pour le nom court. **19 lignes viennent de `084c8e7` et 4 de `d9c5654`**, les tranches du 15/12 : elles sont nommées ici au lieu de m'être attribuées ou d'être effacées. Dans les tests, 226 lignes — la pratique du dépôt.

## Ce que le poste fait vraiment tourner, relu à l'écran

**L'exécutable du poste, relu dans ses octets** : `aidros-2.3.4.exe`, 19 813 376 o, sha `E3FF57A81597…`, FileVer et ProdVer `2.3.4`, **`vcs.revision=4699591…` ×2 et `vcs.modified=false`**.

⚠ **La règle de l'étiquette, relue avant d'écrire et non appliquée de mémoire — et ma première phrase dessus était fausse.** L'étiquette va sur le **commit de cette fiche**, pas sur la tête du millésime : `v2.3.3` désigne `aea9136` « Fiche de la 2.3.3 » et non `1874dc5` « Monter le millésime à 2.3.3 », relu au `git show v2.3.3`. **L'exécutable posé nommera donc `4699591`, un cran derrière l'étiquette, exactement comme aux 2.3.0, 2.3.1, 2.3.2 et 2.3.3** — j'avais écrit « la première fois sur cinq releases » : **faux, retiré.**

⭐ **Ce qui tient, et qui est plus utile que ma phrase annulée** : le commit de fiche n'ajoute **aucun fichier `.go`** — `BUILD.json`, `RELEASE_NOTES.md`, `docs/notes-de-version-2.3.3.md` — donc **le code Go du commit étiqueté est octet pour octet celui de `4699591`**, la tête que la suite complète a jouée en `ok 198,037 s` et que le poste fait tourner. **La chaîne est relue chez le dépôt, pas supposée** : `572dd0d` « Fiche de la 2.3.2 » a archivé `docs/notes-de-version-2.3.1.md`, `aea9136` a archivé `docs/notes-de-version-2.3.2.md` — relus au `git log --diff-filter=A`. **Cette fiche fait de même : `docs/notes-de-version-2.3.3.md`**, reposé par les octets du blob `4699591:RELEASE_NOTES.md` (sha de blob `dc51922…`, 11 923 o, 0 CR) et non recopié à la main. **Le sha de l'actif publié se lira après la publication, à la clé `sha256_de_l_actif_publie`.**

**Relu à l'écran, et pas seulement à la route** : `/api/status` rend `2.3.4`, `warn` vide ; la ligne du nœud rend `architecture: "gfx1201"`, `version: 2.3.4`, `port_interface: 18090` — **le faux `18293` est parti à la ré-inscription : « gelé à l'inscription » ne voulait pas dire « figé pour toujours »**. La carte du nœud rend, mot pour mot :

> `gpu-0 · AMD Radeon AI PRO R9700 · 30313/32624 Mio · fournisseur : llama-list-devices+compteurs-windows+pilote-wmi+strata-device · architecture gfx1201 · pilote 32.0.32029.2010 · charge 89 %`

**Les cinq fournisseurs de la tranche du 11/12 sont nommés sur la même ligne.** Aucun geste de code n'a été nécessaire après le commit du millésime : **la bascule de l'exécutable était le seul interrupteur.**

## Ce qui reste ouvert

1. **La capacité du placeur, à trancher — la boucle des neuf jobs a changé de cause, pas de sort.** Le motif du refus est passé de « la tentative 2 dépasse le plafond de 1 essais » (**politique**) à « `vram_insuffisante` : la VRAM libre, moins la réservation et la marge de sécurité, ne suffit » (**capacité**). L'arithmétique mesurée : **2 224 Mio libres − 0 retenu − 1 024 de marge = 1 200 < 2 048** demandés par le job de tête. La carte est tenue par le moteur en service (30 400 Mio des 32 624) : **la garde fait son travail.** Six jobs à 1 024 Mio attendent **derrière** ce job de tête et ne sont jamais regardés, la passe s'arrêtant à `plaçables[0]`. Les trois voies — la marge de 1 024 Mio (ordre du 10/12), le moteur qui libère la carte, ou une passe qui regarde au-delà de la tête de file — appartiennent à l'humain.
2. **La réconciliation est un POST explicite, pas la veille** : neuf jobs séquestrés sept heures à `réservé` sur des baux expirés ont été rendus à la file par `POST /api/cluster/leases?reconcilier=1` (9 baux → 0).
3. **`v2.3.2` est toujours sans release** ; l'étiquette `v2.3.2` est en ligne, la publication non.
4. **Publier les ouvriers au réseau** est un changement de protocole, donc à l'humain. La vue locale est faite, le hub ne voit rien.
5. **La mission 07 se présente pour validation** : une mission terminée n'est pas une mission acceptée.
6. **`darwin` bloque toujours sur `systray` : on ne dit pas « testé macOS ».**
