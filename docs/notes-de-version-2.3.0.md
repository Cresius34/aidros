# Aidros `2.3.0` — le magasin de travail tient, suit, annule, range, et se regarde

## Vue d'ensemble

**Dix commits au-dessus de `v2.2.0`**, 33 fichiers, **+4 285 / −29**, comptes relus sur `v2.2.0..HEAD` au moment de publier (`git rev-list --count`, `git diff --numstat`, champ par champ et **comptés par un script**, plus à la main : mes comptes à la main ont menti trop souvent). Deux d'entre eux ne sont pas du code : le millésime et la relecture de la publication d'avant. **Le code tient 31 fichiers, +4 271 / −23** — 18 de production (**+1 562 / −23**) et 9 de test (**+2 709 / −0**).

Les quatre classes se referment d'elles-mêmes, comme à la révision précédente : 18 + 9 + 2 + 4 = **33** fichiers ; 1 562 + 2 709 + 14 = **+4 285** ; 23 + 0 + 6 = **29**. Les quatre `.syso` portent **aucun compteur de lignes** — `git diff --numstat` rend un **tiret** pour eux, `[int]` refuse le tiret, et le compte part faux sans le dire.

**Pourquoi le cran du milieu, pas le bout.** Le millésime est `Majeur.fonction.correction`, et `fonction` nomme ce qui a changé en profondeur. Cette fois, c'est le **travail** qui change de statut : depuis la 2.1.0, le cluster **savait** promettre une machine (bail, échéance, renouvellement). Il ne savait pas **recevoir une demande, la tenir, la suivre, l'annuler, ni la montrer**. Le cahier avait une page pour ça, la mission 06 : elle est jouée. La rubrique « capacité de stockage », attendue depuis la mission 07, a sa voie de mesure. Quatre trous du contrat nommés aux séances d'avant se sont refermés, et **deux routes d'entrée sont nées**.

Ce qui n'a **pas** changé de contrat, et c'est mesuré comme un fait, pas comme une intention : `internal/cluster/contracts.go` est **identique octet pour octet** entre `v2.2.0` et la tête — **306 lignes** relues des deux côtés, comparaison à `True`. `SchemaVersion` vaut toujours `1`. Donc **zéro** champ retiré, **zéro** renommé, **zéro** migration au démarrage, et **deux** nouveaux enregistrements de route HTTP, les seuls de la révision.

Les cinq titres disent ce qu'ils font :

- **Une demande entre au magasin par une route, et y reste.** Elle est validée, rangée, et une deuxième demande identique ne devient pas un deuxième job.
- **Un compte rendu fait avancer l'état — ou le refuse.** Cinq voies de production appellent la même transition, et la table des interdits a le dernier mot.
- **Annuler un job, c'est rendre la machine.** L'arrêt, le bail levé, l'exécution fermée.
- **Les cinq paniers appellent la table qui existait déjà.** Ils n'inventent aucun état.
- **La page de supervision est jouée**, et son panier vient du Go, pas d'une table recopiée en JavaScript.

## Le magasin : la porte d'entrée, et ce qu'elle refuse

**`POST /api/cluster/jobs` n'existait pas.** `jobNeuf` vivait depuis la 2.1.0 et **aucune voie de production ne l'appelait** : le magasin était un magasin sans porte. La route est née avec sa validation, son historique, ses exécutions, et **l'empreinte de la demande** — deux demandes sans clé d'idempotence restent deux jobs, deux demandes avec la même clé n'en font qu'un (`deja_connu`). Le tri des événements a coûté son défaut : il départageait sur `EventID`, **qui porte six octets de hasard**, donc deux événements de la même seconde **se tiraient** l'ordre. Mon filet passait une fois, rougissait deux. Le rang vient des neuf événements du cahier. *Un départage par un identifiant aléatoire est un ordre tiré qui a l'air d'un tri.*

**Le compte rendu suit l'état par cinq voies** — l'allocation, l'annulation, le bail (trois endroits), le rapport, la route — et **la table du contrat refuse ce qui ne se peut pas** : un résultat reçu deux fois est refusé par `TransitionsInterdites` `{JobReussi, "*"}`, une transition interdite ne s'écrit pas. Le résultat **incertain** a sa relance autorisée, distincte de l'échec.

**Annuler est un geste, pas un mot.** L'arrêt du job, **son bail levé** (la machine rendue, pas oubliée), **son exécution fermée**. Un moteur qui tourne refuse d'être libéré : le registre ne coupe pas ce qui tourne, et ce refus est un état rendu, pas une exception.

## La capacité de stockage : le lecteur vivait à côté

`StockageLibreOctets` était **au contrat depuis le dépôt du cluster** et **aucune voie ne le remplissait** : `git grep` ne rendait que la ligne du contrat. **Le lecteur, lui, vivait déjà** sous les deux systèmes (`GetDiskFreeSpaceExW` / `statfs(2)`) et le dépôt s'en sert déjà ailleurs, pour la place du téléchargement d'un modèle. Trois lignes de production ont suffi : une fabrique qui rend **l'absence** quand le disque ne sait pas (vide → `nil`, sentinelle négative → `nil`), le battement qui l'appelle, la ligne du registre qui ne pose la clé que si elle existe.

⚠ **Leçon, payée sous Linux : le filet qui impose une liste de chemins « absents » contredit le système qui joue.** J'imposais `Z:\` et l'arbre réseau comme absences ; sous Linux ce sont des chemins **relatifs**, le lecteur remonte au dossier courant et **mesure** — 366 227 030 016 octets. Le rouge du banc sous Docker disait juste. Le filet confronte désormais la fabrique à **ce que le disque rend sur le système qui joue**, avec une tolérance d'un Gio, parce que **deux lectures du même volume ne tombent jamais sur le même octet** (32 768 octets d'écart mesurés sur la R9700).

## Les cinq paniers appellent la table qui existait déjà

**La table qui range les neuf états du travail existait déjà au dépôt** : `estUnJobTermine` et `moteurEnService` vivaient dans la garde du bail depuis la mission 04. Le tri des paniers **les appelle**, il n'invente pas un état de plus, il ne redéfinit pas « terminé ». C'est le même geste que « la valeur se relit, elle ne se recopie pas », appliqué à une table d'états.

## La page de supervision : le panier vient du Go

La page est jouée sur ses six rubriques au gabarit (résumé, rangée de pastilles, liste, détail, aide), et **dix-sept clés `cluster.jobs*` à sept occurrences chacune — cent dix-neuf en tout**, seize nées de la page, une des paniers.

Deux choix qui résistent à la relecture :

- **Le panier vient du Go** (`panierDuJob(j.Etat)`) : **la table des neuf états n'est pas dupliquée en JavaScript**. Une table d'états recopiée dans deux langages est deux tables qui se désaccordent.
- **La liste vient de la carte du réseau, pas du chargeur** : elle est appelée deux fois dans `loadCluster` (registre allumé **et** éteint), donc la page rend aussi bien qu'un registre éteint. Aucun identifiant dans un `onclick` en chaîne : `data-detail` et liaison après insertion.

## Ce que la carte rend, et ce qu'elle ne rend pas — mesuré

La carte du réseau rend la matière du cluster : cartes GPU une par une, processeur, modèles, baux, travaux par état réel. Cette révision **assure l'affichage** de ce qui était mesuré et **écrit** la capacité de stockage. Mais deux rubriques du cahier restent **sans écriture**, mesuré champ par champ, et c'est écrit ici plutôt que laissé dans une fiche qui dit « tout est câblé » :

- **« backend de calcul »** : `MoteursActifs` est **lu** par la vue et par le registre, et n'a **aucune écriture hors test**. Le JavaScript le lit (`moteurs_total`, la ligne « moteurs actifs ») : il rend donc **zéro** et un tiret, ce qui est **l'absence honnête**, pas une valeur fausse. ⚠ Le vert qui couvrait ce champ était un **vert de fixture** : la fixture d'hier posait `MoteursActifs: ["strata-0.1.72-hip"]` — une valeur inventée par le test, pas une voie du produit.
- **« workers actifs »** : `git grep` rend **zéro** ligne hors test. Le type `ClusterWorker` existe au contrat, mais le battement n'a **pas ce champ**. Il faut d'abord écrire le contrat.
- **`LatenceMs`** : pareil, lu par le placeur qui s'en sert pour préférer une machine, **jamais écrit**. C'est une mesure de **trajet**, pas une propriété du nœud : elle demande un arbitrage, pas trois lignes.

➜ **la rubrique « capacité de stockage » passe de « au contrat, jamais remplie » à « mesurée et rendue »**. Ce qui reste ouvert est nommé ci-dessus, avec son grep.

## Filets

**Soixante-quinze fonctions de test ajoutées**, dans **sept fichiers neufs**, et le contrat en tête : la route est jugée par son enregistrement (`api("/api/cluster/jobs", handleClusterJobs)` relue dans le fichier qui déclare les routes), pas par l'intention. Le magasin, la route, le rapport, l'annulation, les paniers, la supervision et la stockage ont chacun leur fichier.

Le banc des contre-épreuves a rendu ses rouges **pour leur motif propre**, et m'a rendu mes faux :

- **un pilote qui empile les casses sans rétablir rend un rouge qui n'est pas le sien** — le filet C02 rougissait sur la casse de C01 ; rejoué seul, il rougit pour son motif ;
- **une marque de contre-épreuve a un sens** : chercher l'ANCIEN texte sur une casse qui le **retire** rend « casse non écrite » sur un geste qui a mordu (cinq cas sur huit accusés à tort) ;
- **le garde de couverture part du JavaScript, pas de mes listes** : 34 noms lus par la carte, 25 confrontés à la route, 9 nommés hors payload ;
- **la confrontation accepte la chaîne littérale OU la constante qui la porte** — la carte écrit `etat`, `priorite`, `timeout_s`, `erreur` par leurs **constantes** ; un filet qui ne lit que les littéraux rougit sur un code juste ;
- ⚠ **une fixture qui fait un aller-retour JSON fait rougir un code juste** : mes `int` reviennent en `float64`. Le JSON ne se joue que là où la route le joue.

## Les preuves, jouées

- **gofmt muet** ; **`go vet` muet sous Windows ET sous Linux** (`GOOS=linux` en variable d'environnement, pas en drapeau — `go vet -GOOS=linux` est un drapeau que j'ai inventé et que le binaire a refusé).
- **Suite complète : `ok 157,855 s` et `ok 0,262 s`, zéro FAIL, zéro panic, zéro SKIP.**
- **Les deux gardes du millésime sont vertes**, leurs lignes `=== RUN ===` relues avant de conclure : `TestVersionInfoWindowsSuitLaVersion` (la ressource Windows suit la constante) et le test de la mise à jour qui ne se propose pas en boucle.
- **Les quatre `.syso` régénérés en chemin complet, avec `-icon=`** : 28 968 et 29 008 octets, et **leurs octets relus disent `2.3.0`** — la version est gravée en **dur** dans la ressource, pas seulement dans le `.json`.
- **Le millésime est écrit six fois, pas trois** : la constante Go, deux chaînes lisibles, **et deux versions FIXES** (`Major`/`Minor`/`Patch`) dans chacun des deux `versioninfo.json`. Le bump monte **mineur et correctif** : 5 et 6 lignes, là où un bump de correctif seul en monte 3.
- **Le message de commit est relu dans l'objet entier** (`git cat-file commit HEAD`, la voie sans `%`) : **zéro octet non-ASCII, zéro U+FFFD, pas de BOM** — la consigne du 8/12. Et ses fautes de français aussi : « Le capacite » et un compte faux (« trois trous » là où la mesure en rend quatre) ont été corrigés **avant** la poussée, par un amend.
- ⚠ **Un `go build` qui rend 0 ne dit pas si le commit est gravé.** Mes deux premiers binaires ne portaient **aucun** `vcs.revision`, **silencieusement** : mon PATH réduit pour isoler la chaîne d'outils avait **coupé `git`** de l'atelier, donc Go n'a rien incrusté et ne s'en est pas plain. Rebâtis avec `git` au PATH, ils portent le sha complet (×2). **La preuve d'un exe n'est pas son code de retour.**

## Ce que cette révision coûte et ce qu'elle ne promet pas

1. **Le millésime 2.2.1 a vécu dans le code sans jamais être étiqueté ni publié.** `ls-remote --tags aidros` ne rend **aucune** étiquette `v2.2.1` ; les étiquettes s'arrêtent à `v2.2.0`. Le bump du 12/12 a monté la constante, rien de publié. Cette révision monte donc à `2.3.0` **par-dessus** un cran de correction jamais publié : l'étiquette `v2.3.0` emporte les deux. C'est nommé, pas caché.
2. **La capacité de stockage n'est pas à l'écran.** Sa clé traverse jusqu'au registre, mesurée par la route ; le JavaScript ne la lit pas. Le chemin est fait, l'affichage reste à faire.
3. **`/api/cluster/jobs` rend la liste, pas un écran rempli** : le magasin rendait zéro job sur ce poste. **La page pleine n'a jamais été regardée** — la voir remplie suppose une demande réelle.
4. **`go 1.25.0` reste la version déclarée de `go.mod`**, donc le binaire que publiera Actions sera bâti en `go1.25.0` là où les miens portent `go1.26.11`. Ce désaccord de la 2.2.0 n'a pas bougé, il est relu à la ligne 3 du fichier.
5. **La marge de 1 024 Mio est plate**, et la **priorité** ne commande toujours pas l'ordre des tâches qui attendent.
6. **darwin bloque toujours sur `systray`** en `CGO_ENABLED=0` : trou de preuve nommé, non comblé. **Aucun emploi Windows dans la CI.**

## Le poste, relu

**L'instance qui me porte est `aidros-supervision-des-jobs.exe`, millésime 2.2.1, posée à 00:10** (sha `E59E0BAE6247…`, 19 574 784 octets, pid relus). **La bascule de la 2.2.1 est FAITE et mesurée par la page servie**, pas par l'intention : `/` rend `cluster-jobs-list` ×2, `cluster-job-detail` ×3, `chargeLesJobsDuMagasin` ×3, `cluster.jobs_summary` ×9, et `/api/cluster/jobs` répond **200** avec ses cinq paniers à zéro. **La page de supervision est donc à l'écran.**

⚠ **Le 2.3.0 n'y est pas encore** : `/api/cluster/registry` du service rend la matière du cluster et **zéro** occurrence de `stockage_libre_octets`. Le binaire de cette révision est bâti, posé à côté, **non repris** — poser l'exécutable et le faire tourner sont deux gestes, et la relance est à la main de l'humain.
