# Aidros `2.3.2` — le nœud compte ses tâches, nomme ses ouvriers, et le dépôt passe à Go 1.27

## Vue d'ensemble

**Sept commits au-dessus de `v2.3.1`**, 21 fichiers, **+1 093 / −53**, comptes relus sur `v2.3.1..HEAD` au moment de publier, champ par champ. **Le code tient 12 fichiers** — 7 de production (**+178 / −35**) et 5 de test (**+903 / −6**, dont **872 lignes entièrement neuves**) ; 9 fichiers pour le millésime et le registre. **Vingt-quatre filets** ajoutés : 12 pour les ouvriers, 10 pour le compte de tâches, 2 pour le mandataire.

**Pourquoi le cran du bout, et ce qui m'oblige à le dire.** Le millésime est `Majeur.fonction.correction`. `internal/cluster/contracts.go` est **identique octet pour octet** entre `v2.3.1` et la tête — **306 lignes**, il n'est dans aucun diff — `SchemaVersion` vaut toujours `1`, **zéro** champ retiré, **zéro** renommé, **zéro** migration au démarrage, et **zéro** enregistrement de route HTTP neuf (`web_server.go` absent du diff). Ce qui est publié au réseau n'a pas bougé.

⚠ **La fiche de la 2.3.1 écartait le cran du milieu en partie sur « aucune clé d'interface neuve ». Ce critère ne tient pas ici, mesuré :** `cluster.workers_summary` est **neuve**, écrite dans les **sept** langues, et la vue matérielle passe de **4 à 9 clés** (`workers`, `workers_total`, `workers_noeuds`, `workers_operations`, `taches_du_battement`), **sans qu'aucune des quatre anciennes soit déplacée**. Je garde le cran du bout sur ce qui est plus lourd que l'affichage : **le contrat du réseau est inchangé et rien de neuf n'est publié au réseau.** Une rubrique de plus à l'écran d'une donnée que le contrat attendait depuis le dépôt du cluster est une correction, pas une fonction nouvelle. La divergence est nommée ici plutôt que rangée sous le tapis.

## Le nœud compte les tâches de son magasin

Le battement que l'agent publie ne disait pas **ce que le nœud a sur les bras**. `CompteJobs` est maintenant rempli depuis le magasin du nœud, à chaque battement : `len(listeDesJobsDuMagasin())`. La clé traverse jusqu'au registre, relue par la route et non par l'intention. **Dix filets**, dont un qui joue le battement **par bbolt** — sans lui, la route était jugée par un appel direct.

## Le nœud nomme ses ouvriers

Dernière absence assumée de la liste des ressources du cahier. **Le critère, lu avant d'écrire : un ouvrier est une exécution ouverte.** Ni le rôle déclaré à l'inscription, ni la capacité, ni le bail. La vue **calcule** depuis le magasin — sixième fois de la même forme : le contrat était conforme, la donnée jamais fabriquée.

**Ce que je n'ai pas construit, et pourquoi :** je ne publie **rien** au réseau. `ClusterWorker.WorkerID` n'a aucune matière première (rien n'identifie un exécutant au-delà de l'`execution_id`, qui change à chaque tentative) et `Moteur` non plus (le bail porte un `GpuID`, pas un moteur). `NodeHeartbeat` n'a **aucune place** pour des ouvriers : les publier serait un **changement de protocole**, donc une décision de l'humain, pas la mienne. La liste vide est un **ensemble vide** `[]`, jamais `null`.

⚠ **Ce que ça paie chez l'humain : un ouvrier visible ici ne se voit pas depuis le hub.** La vue locale est faite ; la publication attend ton arbitrage.

## Go 1.27.5 : le compilateur, et un défaut qu'il a révélé

`go.mod` passe de 1.25.0 à 1.26.12, puis à **1.27.5**. **La politique du fabricant accuse : « chaque version majeure est supportée jusqu'à ce qu'il y ait deux versions majeures plus récentes. »** 1.25 n'est plus supportée **depuis le 19/08/2026**. Or les cinq workflows lisent `go-version-file: go.mod` : **nos binaires publiés étaient bâtis avec un compilateur hors correctifs de sécurité depuis quatre mois.** Un seul `go.mod` suivi au dépôt : un seul changement monte CI, portable et publié.

⭐ **Go 1.27 a changé le client `net/http` : il réutilise une connexion en veille là où 1.26 la rejetait.** Mesuré par une sonde à deux binaires, quatre combinaisons serveur/client : le changement est **entièrement du côté du client**, et disparaît après `CloseIdleConnections()`.

**Ça a révélé un défaut de notre produit, pas de nos tests : couper le pont fermait son écouteur, pas son serveur.** Le serveur restait, et ses connexions en veille **répondaient encore** sur un port censé être fermé. Le filet du pont échouait **3 fois sur 3** sous 1.27.5 et passait sous 1.26.12 — reproductible, pas instable. **Le pont ferme désormais son `http.Server`.** Nos filets *supposaient* qu'après fermeture d'un écouteur plus rien ne répond : une hypothèse de comportement qui n'est pas dans le code n'est pas dans le test.

**Le mandataire de la surface OpenAI passe de `Director` à `Rewrite`** (`Director` est déprécié, et ses deux avertissements bloquaient la règle « zéro avertissement » de la CI). Deux nuances lues chez le fabricant, qui en font autre chose qu'un renommage : **`SetURL` réécrit l'en-tête `Host` par défaut** — notre besoin, la protection DNS rebinding de novembre, est satisfait par le défaut, et la ligne reste explicite pour rester lisible — mais **`SetXForwarded` n'est pas appelé par défaut** avec `Rewrite`, là où `Director` posait `X-Forwarded-For` implicitement : ne pas l'écrire serait un changement silencieux. **Le certificat quitte `cle.D` et `X.Cmp` pour `Bytes()`** : `PublicKey.Equal()` **ne suffisait pas**, mesuré, un test a rougi.

## Le poids de l'executable, mesuré au lieu de raconté

Question posée : pourquoi l'executable maigrit. **Réponse : le compilateur, pas le drapeau de build.** Trois builds du **même** code, seuls les drapeaux diffèrent :

| compilateur | `CGO_ENABLED` | octets |
|---|---|---|
| go1.25.0 | 0 | 19 206 144 |
| go1.25.0 | **1** | **19 206 144 — identique** |
| **go1.26.12** | 0 | **19 615 744 (+409 600)** |

**Le CGO pèse 0 octet.** La chaîne `runtime/cgo` survivait à `CGO_ENABLED=0` et ne prouvait rien. Sous 1.27.5 : 19 782 144 o (portable) et 19 781 632 o (entrée officielle), **écart 512 o** entre les deux cibles, mesuré et non recopié des « 1 024 o » des fiches précédentes.

## Le millésime et les épinglages

Sept écritures, la forme du bump précédent au chiffre près : la constante Go, les chaînes lisibles des deux `versioninfo.json`, les **deux versions fixes** des deux cibles, les quatre `.syso` régénérés en chemin complet **avec `-icon=`** (tailles inchangées 28 968 et 29 008 o, relus dans leurs octets : `2.3.2` deux fois chacun, `2.3.1` zéro fois).

**Aucun épinglage de moteur n'a bougé**, relus AU FICHIER : `strataVersion = 0.1.72`, manifeste `0.2.24 / 0.1.72 / 0.1.72`, `commit 70ac2f24…`. **Seul le millésime du compilateur monte.**

## Preuves, jouées et non relues

Sous **go1.27.5 au vrai niveau de langage** : `go mod tidy -diff` muet · `gofmt` **du 1.27** muet · `go vet ./...` muet **Windows et linux/amd64** · `go build` muet **linux/amd64 et linux/arm64** · **`staticcheck` : zéro avertissement** (la règle de la CI tient, les neuf `SA1019` sont partis) · **suite complète zéro FAIL, zéro panic** (`ok 175,076 s`). **Les six gardes du millésime sont vertes et jouées** — leurs six lignes `=== RUN ===` relues avant de conclure, pas un `[no tests to run]` pris pour un succès. **Quatre mutations du mandataire, quatre rouges pour leur motif**, fichiers retablis **au SHA-256**. Les deux exes portent `go1.27.5` gravé, `vcs.revision=616785c…`, `vcs.modified=false`, FileVer/ProdVer `2.3.2`. `darwin` bloque toujours sur `systray` : **on ne dit pas « testé macOS ».**

## Ce qui reste ouvert

1. **Publier les ouvriers au réseau** — changement de protocole, donc à toi. La vue locale est faite, le hub ne voit rien.
2. **La page de supervision n'a jamais été regardée par un œil humain**, et **le dispatch et la relance** restent les deux pièces manquantes de la mission 06.
3. **`staticcheck` peut rougir au prochain bump** : la règle du dépôt est zéro avertissement, et 1.27 n'a rien ajouté cette fois — rien ne garantit que 1.28 ne le fera pas.
4. **La cause exacte** du changement du client `net/http` n'est pas lue : l'effet est mesuré, son mécanisme non.

## Veille

Une tâche court le **15 de chaque mois à 04:00** : elle lit les branches maintenues chez le fabricant, monte `go.mod`, **vérifie sous ce compilateur** (`tidy`, `vet` Windows et Linux, builds croisés, suite, `staticcheck`), et **ne garde le changement que si tout est vert** — sinon elle retablit `go.mod` au SHA-256 et le dit. Elle **ne pousse jamais**, ne touche **aucune instance, aucun port**, et **ne télécharge aucun compilateur en silence** : absent du disque, elle le nomme.
