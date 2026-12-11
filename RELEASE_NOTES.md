# Aidros `2.2.0` — le nœud dit ce qu'il a chargé, et le placeur refuse avant de placer

## Vue d'ensemble

**Sept commits au-dessus de `v2.1.0`**, 43 fichiers, **+3 404 / −54**, comptes relus sur `v2.1.0..HEAD` au moment de publier (`git rev-list --count`, `git diff --numstat`, champ par champ). Un seul des sept n'est pas du code : le millésime Windows. **Le code tient 34 fichiers, +3 358 / −51** — 20 de production (**+1 330 / −43**) et 14 de test (**+2 028 / −8**).

Trois classes séparées à dessein, parce que les fiches d'avant les fondaient : **3 fichiers de documentation** (+46 / −3) ne sont pas du code de production, et **6 binaires** (`.syso` ×4, `.png` ×2) ne portent aucun compteur de lignes — `git diff --numstat` rend un **tiret** pour eux, `[int]` refuse le tiret, et le compte part faux sans le dire.

**Pourquoi le cran du milieu, pas le bout.** Le millésime est `Majeur.fonction.correction`, et `fonction` nomme ce qui a changé en profondeur. La rubrique que le cahier demandait depuis la mission 07 et qui restait **muettes** a été ouverte : le nœud **annonce les modèles qu'il a réellement chargés**. Avec elle, trois autres trous nommés à la séance d'avant se sont refermés : le processeur **entre au contrat et à l'écran**, avec sa **charge mesurée** ; le **pilote** et l'**architecture** d'une carte sortent de l'outil qui les lit ; et la fonction de **validation** du magasin, écrite depuis la 2.1.0 et **sans appelant**, est enfin **branchée au geste qui place**.

Ce qui n'a **pas** changé de contrat, nommément : `internal/cluster/contracts.go` est touché par **deux lignes ajoutées** (deux champs optionnels au battement), `SchemaVersion` vaut toujours `1`, **zéro** constante d'indice de base neuve, **zéro** ligne de migration, **zéro** nouvel enregistrement de route HTTP sur `v2.1.0..HEAD` — donc **aucune migration au démarrage**.

Les cinq titres disent ce qu'ils font :

- **Le nœud nomme ses modèles chargés, et qui le lui a dit.** Deux voies, chacune avec son fournisseur : le moteur **lui-même**, et le preset **quand c'est une API distante**. Un modèle lu dans une configuration ne se prête plus au moteur.
- **Le processeur du nœud est une mesure, pas une étiquette.** Nom, cœurs, fréquence, jeu d'instructions, **charge** — et la charge se **calcule** par soustraction de deux relevés cumulés, sous Windows et sous Linux, dans la **même convention**.
- **Le pilote et l'architecture sortent de l'outil qui les lit.** Cinq voies, cinq fournisseurs nommés. Un outil qui ne sait pas rend **l'absence**, jamais une version inventée.
- **La carte GPU se peint carte par carte**, avec l'outil qui l'a mesurée. Ce qui n'est pas mesuré **ne se peint pas**.
- **Le placeur refuse un job illisible avant de le placer**, par son **code nommé**, au lieu de le placer et de le perdre ailleurs.

## Les modèles chargés : la valeur, et surtout sa source

**Le contrat portait la rubrique, rien ne la remplissait.** `WorkerCapability.Modele` vivait au contrat depuis le départ et **aucune voie ne l'écrivait** : mesurée à la séance du 11/12, la rubrique « modèles chargés » était **la seule des dix du cahier à ne rien rendre**. Cette révision écrit la voie, et sa provenance.

**Deux voies, deux noms, et l'absence reste l'absence** :

- **Le moteur lui-même**, par son `/v1/models`, fournisseur `moteur-v1-modeles`. Le port est **résolu à chaque fois**, donc une bascule de preset est visible **au battement suivant**, pas après redémarrage. Requête bornée à **3 s**, réponse bornée à **1 Mio**, résultat gardé **10 s** pour que l'ouverture d'une carte ne frappe pas le moteur à chaque appareil.
- **Le preset actif, seulement si c'est une API distante** qui nomme son modèle, fournisseur `preset-externe`.

**Le piège que ce choix ferme** : un moteur qui répond **sans rien charger** ne prête **pas** son fournisseur. Contre-épreuve jouée : sans ce garde, une réponse vide sortait avec `moteur-v1-modeles` **et zéro modèle** — un fournisseur fier de trois modèles imaginaires. L'absence se dit sans valeur **et sans fournisseur**, jamais par un nom emprunté à la voie d'à côté.

**La capacité se publie avec son témoignage** : fournisseur, modèle, nœud, date, et un avis qui dit d'où vient le chiffre — « annoncé par le moteur lui-même sur `/v1/models`, jamais deviné du preset qu'il n'a pas chargé » — sous l'assurance **construit, non testé**.

## Le processeur : contrat, mesure, écran

Le processeur **n'avait aucun champ** dans `internal/cluster` (mesuré : `grep` à zéro). Il en a maintenant onze, dont la **charge**.

**La charge se mesure, elle ne se devine pas** : la différence de **deux relevés cumulés**, `GetSystemTimes` sous Windows et la ligne `cpu ` de `/proc/stat` sous Linux. Les deux compteurs sont **rangés dans la même convention** — le noyau **comprend** l'inactivité — pour qu'**un seul calcul** les juge. Sous Linux, `guest`/`guest_nice` ne sont **pas** additionnés (le noyau les compte déjà dans `user`), et la recherche de la ligne porte **une espace** : sans elle, `cpu0` satisfait.

**L'absence reste absence jusqu'au nom de la voie** : premier relevé → `nil`, jamais `0` (un « 0 % » dirait « ne travaille pas ») ; compteur remis à zéro → absence. Et le **nom de la voie ne se soude que si la charge est rendue** : prêter un nom à une mesure absente ferait croire à une mesure.

**Trouvé par mes filets, pas par ma lecture** : le comptage des **cœurs physiques** Windows **n'était jugé par rien** — le test de table joue sa propre entrée, et le test vivant accepte l'absence par contrat. Fermé par un filet vivant `//go:build windows`, qui rend **16 physiques / 32 logiques mesurés**. Et la voie est **`GetLogicalProcessorInformationEx`**, ni WMI ni les couples `CPUS(0)\CPUxxxx` que ma propre note proposait, **sans dépendance neuve**.

## Le pilote et l'architecture : cinq voies, cinq fournisseurs

`Architecture` et `Pilote` étaient au contrat de la carte **et personne ne les écrivait**. Cinq voies les remplissent, chacune nommée par son fournisseur : `nvidia-smi` (sixième colonne, parseur tolérant en **longueur minimale** et non égale) · `rocm-smi` (la clé de sortie s'écrit **avec un espace**) · `amd-smi static` (lus par une fonction pure) · l'énumération du moteur, `arch gfx…`, **seule voie qui connaisse l'architecture d'une carte AMD sous Windows** · WMI `pilote-wmi`, apparié par le **nom exact** de la carte, jamais par sa place d'énumération.

**Le releve d'un outil qui ne sait pas — `n/a`, `not supported`, `unknown` — devient l'absence, pas une version inventée.** Mesuré par la route en réel : `"pilote":"32.0.32029.2010"` rendu, et `"architecture":""`, **et c'est juste** — le moteur en service est `llama-server`, qui ne rend pas de ligne `arch`.

## La validation : le trou nommé à la séance d'avant est fermé

**« La fonction de validation est écrite et jouée par ses filets, mais elle n'a aucun appelant sur la route des jobs »** : c'était écrit noir sur blanc dans la fiche de la 2.1.0, et c'était vrai. C'est **clos**. `validationDuJob` est appelée par un geste de **production** : dans `placeLeJob`, après le contrôle de l'état en file et **avant** la décision d'allocation ; et `placeLeJob` est appelé par la route. Un job du magasin **sans opération** est donc **refusé par son code nommé** (`job_sans_operation`) au lieu d'être placé puis de mourir ailleurs.

**La contre-épreuve joue l'ancien symptôme, dans l'autre sens** : retirer l'appel fait ressortir `aucun_candidat` là où le filet attend `job_sans_operation`. C'est exactement la panne d'avant, rejouée.

**Ce qui n'est pas clos pour autant, nommé** : la **priorité** est **validée** (refusée si négative) et **n'ordonne toujours pas** — relu hors tests, le champ n'apparaît que dans la validation, deux lignes.

## Ce que l'on voit à l'écran

**Douze clés d'affichage × sept langues = 84 citations**, comptées dans le fichier des langues (12 clés distinctes, 7 langues, 84 occurrences, compte recoupé). La ligne du cluster rend maintenant **trois** juges et non un : `cartes_total`, `cpu_nommes`, `modeles_total`. La ligne des modèles **ne se compose que sous sa garde** — un cluster sans modèle n'affiche pas une ligne vide — et la vue **ne lit aucune clé optionnelle hors de sa garde**, ce qu'un filet de couture vérifie en lisant le JS.

**Preuve par la page servie, jouée sur le binaire neuf** (home isolé, port 18097, 2 s) : page **200**, **1 640 499 o**, mes deux clés à **×8**, `cluster.cpu_*` et `cluster.card_*` à ×8, **0 U+FFFD**. Contrôle sur l'exe en service : mes marqueurs y sont à **×0**.

## Filets

**Quarante-huit filets neufs** sur la révision, comptés **par nom de fonction de test** commit par commit et **non** additionnés des notes d'avant : carte GPU 3 · pilote et architecture 12 · CPU au contrat 12 · charge du processeur 11 · modèles et validation 10.

**Sept contre-épreuves jouées ce soir, toutes rouges pour leur motif**, puis rétablies au **SHA-256** : le battement ne reçoit plus les modèles · le moteur qui répond sans modèle prête son fournisseur · le presseur ne valide plus le job · la ligne du nœud ne rend plus ses modèles · la ligne du cluster ne rend plus ses modèles · l'Agent ne publie plus la capacité · l'agrégat du cluster oublie les modèles. **Quatorze** autres sur la charge du processeur et **quatorze** sur le pilote et l'architecture ont été jouées **à leur séance du 11/12** et **ne sont pas rejouées ici** : les deux jeux ont été joués sur un autre binaire, je ne les fonds pas dans un total.

**Deux de ces contre-épreuves ont trouvé un trou dans mes filets, pas dans le code** :

- Retirer la garde de la ligne du cluster par `if(false){` laissait le test **vert** : toutes les formes que je cherchais survivaient, y compris dans le juge de ligne vide. Le filet exige maintenant **la garde elle-même** et **l'ordre** garde-avant-composition.
- Un `sort.Strings` dans la vue rendait ma contre-épreuve **verte** alors que je venais de la casser : mes modèles de test étaient **déjà triés à l'arrivée**. Il a fallu un modèle qui trie **avant** d'être posé en dernier.

**Joués** : `gofmt -l` muet sur `internal` et `cmd` · `go vet` muet sous **Windows/amd64** et **linux/arm64** (contrainte de compilation) · **suite complète `-count=1` sous Windows : `ok 157,415 s` + `ok 0,254 s`, 0 échec, 0 panic, 0 saut** · `node --check` muet sur les deux JS touchés · les six gardes du millésime vertes en `-count=1` et **nommées** à la relecture de la liste des exécutions · `0 commentaire ajouté` dans le code de production (mesuré par fichier).

⚠ **Deux trous de preuve, nommés** : `staticcheck` **non rejoué** cette fois (il exige `GOTOOLCHAIN=auto` sur ce poste) ; `darwin` bloque toujours sur `github.com/getlantern/systray` — **je ne dis pas « testé sous macOS »**.

## Ce que cette révision coûte et ce qu'elle ne promet pas

**Aucun coût de la voie des modèles n'est mesuré en conditions réelles.** Les trois chiffres (3 s, 1 Mio, 10 s de cache) sont **dans le code**, relus ; **aucune latence de `/v1/models`** n'a été jouée sur les moteurs du poste.

**Ce que mes filets ne jugent pas : la valeur d'une mesure.** Forcer une charge à zéro ne rougit rien — ils jugent la **présence**. Écrit par le commit du GPU, vrai pour les miens.

**Ce qui n'est pas fait, nommément** :

- **La priorité n'ordonne pas les tâches attendues** (ci-dessus).
- **Le fournisseur d'un relevé et l'assurance d'une capacité ne s'affichent pas** : ×0 dans le JS, mesuré. La capacité des modèles **publie** son témoignage ; l'humain ne le lit pas.
- **`workers`, la dixième rubrique du cahier, n'a pas de clé dans le battement** : elle vit dans son propre contrat (`WorkerCapability`, `worker_id`). **Neuf des dix rubriques** ont leur clé dans le battement et les cartes, mesuré champ par champ ; la dixième est servie par son contrat à elle, et c'est là que la capacité « modèles » de cette révision se publie.
- ⭐ **Un défaut trouvé en relisant, nommé sans être corrigé** : `handleClusterNode` lit la clé `capacites` **en objet**, alors que `publieCapacitesDuNoeud` écrit `agent_capacites` **en liste** — donc `/api/cluster/node` rend `capacites` **vide même quand l'Agent a publié quatre capacités**. Le JS ne lit pas cette clé (mesuré à zéro) : rien d'affiché ne ment aujourd'hui, le défaut est réel, il est **hors de cette rubrique**, et « une modification à la fois » tient.
- **Aucun emploi Windows dans la CI** : un vert ne disculperait pas les filets du repli Windows.

**Deux faits tenus séparément, à ne pas fondre l'un dans l'autre** :

1. **L'instance qui me porte est `aidros-cpu-du-noeud.exe`, millésime 2.1.0, commit gravé `b351e19`** : elle **porte** la rubrique CPU et sa charge, **pas** les modèles chargés — mes cinq marqueurs sont à **×0** chez elle.
2. **Le millésime 2.2.0 n'est pas en service** : `2.2.0` est à **×0** dans l'exe qui me répond, ×8 dans les deux binaires neufs. Rien de la rubrique « modèles chargés » ne se verra avant une relance, qui reste à ta main.

Les deux binaires de cette révision sont bâtis depuis HEAD **propre** (`git status --porcelain -- internal cmd` rendu vide **dans le script de build lui-même**) : la cible portable **19 487 232 o** (`6BDB208A…`), l'entrée officielle que publie le CI **19 486 720 o** (`D2D65CF2…`). `-trimpath -s -w`, `CGO_ENABLED=0`, go **1.26.11** — ⚠ **pas le 1.25.0 des deux fiches précédentes** : l'atelier a monté d'un cran de chaîne d'outils, nommés parce que le millésime du compilateur se lit dans le binaire. **Les deux portent leur commit** : `vcs.revision=bfe7550…`, `vcs.time=2026-12-11T14:27:48Z`, relus dans leurs octets. ⚠ `--version` **n'a pas été joué** sur eux : cette option exécute `Main()`, qui appelle la bascule du slug du projet. Le portable est **posé à côté** de l'actif en service, sous son propre nom ; l'actif en service a été vérifié vivant avant et après.

**La leçon d'exploitation de la fiche, écrite parce qu'elle a coûté** : la preuve par la page servie a d'abord **échoué**, parce que mon script nommait sa variable d'installation `$home` — `HOME` est une **variable préférée de PowerShell**, déjà remplie par le profil de l'humain. L'affectation a été **acceptée sans plaintes**, l'installation s'est écrite **ailleurs que je ne le croyais**, et la page n'a jamais répondu. Mesuré après coup : **aucune donnée** de l'humain n'a été touchée (aucun `.db`, aucun `.log`, 0 fichier écrit par le geste), les **quatre ports** sont intacts, le processus s'est arrêté proprement. La voie qui a rendu : `AJEAN_HOME` **nommé en toutes lettres**, sans drapeau de ligne de commande (le drapeau est refusé par le build parallèle), page 200 en 2 s, puis arrêt et home isolé **détruit** (0 fichier / 0 Mo).
