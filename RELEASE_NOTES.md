# Aidros `2.1.0` — le cluster place, réserve, loue, et nomme ce qu'il mesure

## Vue d'ensemble

**Neuf commits au-dessus de `v2.0.2`**, 35 fichiers, **+3 668 / −44**, comptes relus sur `v2.0.2..HEAD` au moment de publier (`git rev-list --count`, `git diff --numstat`, champ par champ). Un seul des neuf n'est pas du code : le millésime. **Le code tient 35 fichiers, +3 668 / −44** — 28 de production (**+1 390 / −44**) et 7 de test (**+2 278 / −0**).

**Pourquoi le chiffre du milieu, pas le bout.** Le millésime est `Majeur.fonction.correction`, et `fonction` nomme ce qui a changé en profondeur. La fonction « cluster » a reçu ce qu'elle n'avait pas : un ordonnanceur qui **place et réserve**, un bail qui **expire, se renouvelle et se libère**, un régime de travail qui **commande la durée**, une vue matérielle du nœud et du Hub, un fournisseur **nommé** par voie de mesure. Deux routes HTTP sont neuves, un code d'erreur du protocole est neuf, trois clés d'interface × sept langues s'affichent.

Ce qui n'a **pas** changé de contrat, nommé pour que l'arbitrage se relise : `internal/cluster/contracts.go` n'est touché par **aucun** des neuf commits, `SchemaVersion` vaut toujours `1`, et aucune persistance neuve n'est apparue (compté fichier par fichier : **zéro** indice de base de données dans les six fichiers neufs) — donc **aucune migration au démarrage**.

Les cinq titres disent ce qu'ils font :

- **L'ordonnanceur place, et réserve avant d'exécuter.** Il décidait sur une soustraction ; il décide sur la **mesure**, avec une marge à plat de 1 024 Mio, et le contrat de réservation est enfin **produit** par un geste, pas seulement déclaré.
- **Le bail du cluster existe.** Il a une échéance, il se renouvelle, il se libère — et un moteur en train de tourner **refuse** d'être libéré.
- **Le régime de travail commande la durée du bail.** Quatre régimes nommés ; un régime hors protocole est **refusé à la porte d'entrée**, avec la liste de ce qui est admis, et non ignoré en secret.
- **Le nœud et le Hub rendent une vue matérielle.** Carte par carte, les baux avec leur échéance, les tâches par **état réel**, les moteurs rassemblés **sans doublon**.
- **Chaque fournisseur de métriques est identifiable.** Neuf noms, un par voie, et la voie de repli Windows en nomme **deux**.

## L'ordonnancement : de la soustraction à la mesure

`ResourceReservation` vivait dans les contrats sans que personne le produise. Cette révision écrit le geste : un nœud **vivant** et **mesuré** est choisi sur la place réellement libre, la marge est appliquée **avant** le placement, et un nœud sans mesure est **écarté** — il ne reçoit rien, au lieu de recevoir un zéro volé à une absence. Un nœud aveugle se dit **aveugle**, pas « insuffisant » : les deux se lisaient pareil avant.

**La marge, qui valait 5 % avec un plancher, vaut 1 024 Mio à plat** (ordre de l'humain, 10/12). Conséquence jouée par les filets : un besoin de 4 096 Mio exige 5 120 Mio libres, donc un nœud à 4 000 ou 2 048 se fait **refuser** ; et la marge **ne bride plus** un gros besoin en RAM, ce qu'elle bridait sous la forme en pourcentage.

## Le bail : une échéance qui court, et un moteur qui tient

Le bail se renouvelle en gardant sa durée, ne se **ranime** pas une fois expiré, ne se renouvelle pas sur un job terminé. Le balayage purge un job terminé ou absent, **signale** une échéance qu'il n'arrive pas à lire au lieu de la taire, et **ne touche pas** au moteur en service. La route du bail exige un identifiant, refuse de libérer un moteur qui court, et rend la carte des baux.

**Le régime de travail** (quatre régimes du cahier, nommés) détermine la durée du bail ; le `timeout` du job **gagne** sur le régime ; un job sans régime garde exactement le comportement d'avant. Un régime inconnu sort par un **code nommé** et la liste des régimes admis.

## La vue matérielle : sept champs, et l'absence reste une absence

La carte du nœud et celle du Hub rendent les sept champs que le cahier demande : machines, GPU, VRAM utilisée, VRAM disponible, tâches, réservations, moteurs actifs. Deux règles tenues :

- **Un nœud jamais battu rend l'objet vide et rien d'autre.** Pas de zéro à la place d'une mesure absente.
- **Les tâches d'un nœud viennent de ses baux**, pas du magasin entier : une job en file n'est rattaché à personne.

Deux clés ont été renommées en cours de route pour que le sens ne se marche pas dessus : `cartes` est la **liste**, le nombre est `cartes_total` (idem `baux_total`).

## Le fournisseur : neuf noms, un par voie

**Aucun des cinq producteurs de cartes n'écrivait la clé du fournisseur.** Mesuré avant/après contre le parent du commit : `git show` sur les cinq fichiers rendait la clé **absente**, donc la lecture retombait **toujours** sur son repli générique « carte ». Le contrat était conforme, la donnée n'était jamais remplie.

Neuf noms, un par voie : `nvidia-smi`, `amd-smi`, `rocm-smi`, `ioreg`, `strata-device`, `llama-list-devices`, `compteurs-windows`, `temperature-adl`, et le repli `carte` pour une carte qui ne dit rien.

**La voie de repli Windows nomme deux outils, et c'est le fond du chapitre.** L'énumération du moteur donne l'identité et la mémoire totale ; les **compteurs système Windows** donnent l'usage et la charge ; **l'ADL d'AMD** donne la température. Sans la soudure, la carte aurait porté « llama-list-devices » sur une occupation mesurée par Windows. Elle se lit en réel : **`llama-list-devices+compteurs-windows`**.

## Ce que l'on voit à l'écran

**La carte du cluster affiche la ligne matérielle**, mesuré dans la page servie : la clé d'affichage est présente et ses trois libellés sont traduits dans les sept langues, avec un libellé distinct quand **aucune carte n'a déclaré sa VRAM** — l'absence a sa phrase, elle ne rend pas une ligne vide.

**Le fournisseur, lui, n'est pas affiché, et c'est écrit plutôt que promis.** Compté dans la page servie : le mot est à **zéro** occurrence, dans le fichier de la carte comme dans les clés d'interface. La donnée **arrive** à la carte du Hub (relu par la route en réel) ; l'humain ne la lit pas encore. C'est une unité d'interface, pas un trou du contrat.

Le millésime, lui, se voit : **2.1.0** dans les propriétés Windows des deux cibles.

## Filets

**Soixante-quinze filets neufs**, comptés **par nom de fonction de test** et non additionnés des notes d'avant : ordonnancement 23 (12 + 11), baux 19, vue matérielle 8, battements du magasin 8, régimes 8, fournisseurs 9.

**Onze contre-épreuves sur le fournisseur**, toutes rouges **pour leur motif**, puis rétablies au SHA-256 complet. Deux d'entre elles ont trouvé un trou **dans les filets** :

- Retirer la soudure des compteurs Windows laissait le test **vert** : l'énumération du moteur « nommait une source » toute seule. Le filet a été refait **fonction par fonction**, parce que les compteurs mesurent à **deux** endroits et qu'une lecture du fichier entier est satisfaite par une seule des deux écritures.
- Retirer la clé du fournisseur de la vue du Hub faisait rougir **le nouveau** filet, pas le **filet existant** qui pourtant détaille les cartes : la donnée atteignait la carte **sans être gardée**.

**Joués** : `gofmt -l` muet · `go vet` muet sous **Windows et Linux** · `go build` muet · **suite complète `-count=1` sous Windows : `ok 144,009 s` + `ok 0,280 s`, 0 échec, 0 panic, 0 saut** · **suite complète sous Linux rejouée localement sous Docker : `ok 78,503 s`, 0 échec, 0 panic**, avec `go vet`, `go build` et `staticcheck` **muets** · les **six** gardes du millésime et de l'identité Windows jouées en `-count=1` et **nommées** à la relecture de la liste des exécutions.

⚠ **Un « ok » de `go test` n'est pas une preuve** : mon premier filtre de noms a rendu `ok` en une seconde et demie **sans sélectionner un seul test** (le « aucun test à jouer » était coupé par mon propre filtre de lignes). Six exécutions relues, six réussies, zéro échec — c'est la liste des exécutions qui le dit, pas la ligne `ok`.

## Ce que cette révision coûte et ce qu'elle ne promet pas

**Coût non mesuré pour la voie du fournisseur**, écrit comme tel : les neuf noms sont écrits à la fabrique de la carte, sur des outils **déjà** lancés avant elle. Aucun coût nouveau n'a été chiffré cette fois, et je n'en écris aucun comme mesuré.

**Ce qui n'est pas fait, nommé pour ne pas être promis** :

- **Le fournisseur ne s'affiche pas** (ci-dessus).
- **`Architecture` et `Pilote`** du contrat de la carte restent **non remplis** : le contrat les porte, personne ne les écrit.
- **La priorité n'ordonne pas les tâches attendues** : la fonction de validation est écrite et **jouée par ses filets**, mais elle n'a **aucun appelant** sur la route des jobs.
- **La voie CPU** du cahier ne fabrique aucune carte : rien à nommer pour elle.
- **Aucun emploi Windows dans la CI.** Un vert ne disculperait donc pas les filets du repli Windows — justement ceux que cette révision nomme à deux outils.

**Deux faits tenus séparément, à ne pas fondre l'un dans l'autre** :

1. **L'instance qui me porte est `aidros-fournisseur.exe`, millésime 2.0.2**, et elle **porte déjà** la tranche du fournisseur : ses cinq marqueurs sont à ×1 dans ses octets, relu ce soir. C'est elle qui sert la vue matérielle et le fournisseur en réel.
2. **Le millésime 2.1.0 n'est pas en service** : `2.1.0` est à **×0** dans l'exe qui me répond, ×8 dans les deux binaires neufs. Rien du millésime nouveau ne se verra avant une relance, qui reste à ta main.

Les deux binaires de cette révision sont bâtis depuis HEAD **propre** (`git status --porcelain -- internal cmd` rendu vide avant le build) : la cible portable **19 046 400 o** (`b9689e74…`), l'entrée officielle que publie le CI **19 045 888 o** (`0c83c3ea…`). `-trimpath -s -w`, go1.25.0, `CGO_ENABLED=0`. **Les deux portent leur commit** : `vcs.revision=726f25e…`, `vcs.time=2026-12-10T17:29:20Z`, relu dans leurs octets. ⚠ `--version` **n'a pas été joué** sur eux : cette option exécute `Main()`, qui appelle la bascule du slug du projet — l'identité se relit dans les octets et les champs Windows, pas en ligne de commande. Le portable écrit ses données **à côté de lui** ; son dossier de course a été isolé, et le bac mémoire du poste n'a rien reçu de lui.
