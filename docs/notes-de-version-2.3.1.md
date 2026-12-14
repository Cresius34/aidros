# Aidros `2.3.1` — le nœud nomme enfin les moteurs qui tournent sur lui

## Vue d'ensemble

**Six commits au-dessus de `v2.3.0`**, 14 fichiers, **+953 / −19**, comptes relus sur `v2.3.0..HEAD` au moment de publier, champ par champ. Quatre d'entre eux ne sont pas du code de production : sept pour le millésime, un pour cette fiche. **Le code tient 6 fichiers** — 4 de production (**+206 / −4**) et 2 de test (**+736 / −4**).

**Pourquoi le cran du bout, pas celui du milieu.** Le millésime est `Majeur.fonction.correction`. Cette fois, **rien n'a changé de contrat** : `internal/cluster/contracts.go` est **identique octet pour octet** entre `v2.3.0` et la tête — **306 lignes** relues des deux côtés —, `SchemaVersion` vaut toujours `1`, **zéro** champ retiré, **zéro** renommé, **zéro** migration. Et les cinq critères qui avaient fait monter le cran du milieu à la 2.3.0 sont tous absents, mesurés : **aucune route d'entrée neuve** (`web_server.go` n'est pas dans le diff), **aucune clé d'interface neuve** (aucun fichier JavaScript, aucun fichier de langues), **aucune persistance neuve**, **aucun code d'erreur nouveau** au protocole. La taille non plus ne parle pas pour le milieu : 953 lignes ajoutées, dont **736 de test**, contre 4 532 pour la 2.3.0 et 3 636 pour la 2.2.0. Un `2.4.0` dirait « une fonction nouvelle » sur une rubrique que le contrat attendait depuis le dépôt du cluster.

Ce que la révision répare est donc un **trou de voie**, pas une fonction nouvelle : la rubrique était au contrat, la vue la lisait, le registre la publiait, l'écran l'affichait — **et personne ne la remplissait.**

## Le nœud nomme ses moteurs

`MoteursActifs` est au contrat depuis le dépôt du cluster, et `GET /api/cluster/registry` rendait `moteurs: []`, `moteurs_total: 0`, `moteurs_actifs` **absent de la ligne du nœud**, *pendant que* le même corps affichait `modeles_total: 1`, `cartes_total: 1`, `vram_totale_mib: 32 624` — et que trois ports répondaient sur la machine : le moteur, l'encodeur de mémoire, l'instance.

**La règle posée : on ne nomme que ce qui répond.** Un moteur installé et muet ne compte pas ; une API de service en service compte, un moteur local installé compte **seulement s'il rend sa santé** ; un preset qui pointe une API distante ne prête aucun moteur local. Le nom du moteur local se **lit** chez lui — son `BUILD.json` pour Strata, son nom de programme pour llama.cpp — il ne se devine pas depuis la table de l'application, qui peut être fausse. La liste rend `[]` et non `null`, et s'efface de la ligne du registre quand elle est vide.

Le nom est posé aux deux endroits où la matière du nœud se fabrique : le battement que l'agent publie, et les capacités que le hub relit. **Ce qui tourne est à l'écran** ; ce qui est seulement installé reste hors du champ, nommé comme tel.

## Le rangement du fichier, et ce qu'il a coûté

`aidrosUnitNamesAvant` était signalée inutilisée sous Windows par `staticcheck` (U1000), et **morte seulement sous Windows** : elle est appelée par les installations macOS et Linux, et la constante qu'elle rend sert au renommage sous les trois systèmes. Elle a rejoint `sys_install_unix.go`, qui porte `//go:build !windows` — exactement ses appelants. Le fichier d'où elle sortait, `ui_service.go`, **n'est nommé par aucun filet** (le seul endroit qui l'écrit est une liste de fichiers de `doc.go`) : la déplacer y serait passée inaperçue.

## Le millésime

Sept fichiers, la forme du bump précédent au chiffre près : la constante Go, les deux chaînes lisibles, les **deux versions fixes** des deux `versioninfo.json`, les quatre `.syso` régénérés en chemin complet **avec `-icon=`**. Le diff monte **3 lignes** à `cmd/aidros` et **4** à la cible portable, là où le bump précédent en montait 5 et 6 : ici **seul le correctif bouge**, le mineur reste.

Les six gardes du millésime du dépôt sont **vertes**, jouées et non relues, leurs lignes `=== RUN ===` relues avant de conclure : `TestVersionInfoWindowsSuitLaVersion`, `TestVersionFlavorWindowsSuit`, `TestVersionFlavorPlainEntry`, `TestPublicationNeSeProposePasEnBoucle`, `TestBinaryVersionReadsResource`, `TestBinaryVersionWithoutResource`. `gofmt` muet, `go vet` muet, `staticcheck` muet sur les quatre paquets. Suite complète **code 0, zéro FAIL, zéro panic** : `ok 165,039 s` et `ok 0,129 s`. Les quatre `.syso` relus disent `2.3.1` en UTF-16 et `2.3.0` **zéro fois**.

## Ce que la révision n'a pas touché, mesuré

- **L'ordonnancement** : la marge de sécurité de 1 024 Mio reste plate, la priorité reste validée et **n'ordonne toujours rien**.
- **Les épinglages du moteur** : llama.cpp `b12257`, Strata `0.1.72` — aucun n'a bougé.
- **La rubrique « backend de calcul »** du cahier : elle attend un nom de moteur au niveau du bail, pas du nœud ; `internal/cluster` ne porte toujours aucun champ pour elle.

## Ce qui reste ouvert, nommé

⚠ **La ligne du nœud rend sa version d'inscription, pas sa version courante.** `GET /api/cluster/registry` affiche `"version":"1.4.2"` sur un poste qui tourne en `2.3.0` : le champ n'est rempli qu'à l'enregistrement, et le battement ne le rapporte pas. Ce n'est pas un défaut de cette révision — le champ est là depuis le dépôt du cluster — mais **la carte du réseau affichera un millésime faux jusqu'à ce que le battement le rapporte.**

⚠ **Le moteur en service peut être exposé sur le réseau local sans le dire.** Basculer l'interrupteur « joignable depuis le réseau local » appelle le pare-feu Windows et ouvre le port du moteur sur le réseau local ; le pare-feu de ce poste est fermé et ne s'ouvre pas tout seul. C'est une décision de sécurité, pas une finition.
