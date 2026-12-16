# Aidros `2.3.3` — le prompt initial s'affiche en pourcentage, le hub repasse la file, et la release ne dépend plus d'un runner fantôme

## Vue d'ensemble

**Sept commits au-dessus de `v2.3.2`**, 28 fichiers, **+1 634 / −44**, comptes relus sur `v2.3.2..HEAD` au moment de publier, champ par champ. **Le code tient 15 fichiers** de production (**+400 / −32**) et **4 fichiers de test entièrement neufs** (**+1 149 / −0**, **27 filets**) ; 7 fichiers pour le millésime, 1 pour le CI, 1 pour l'interface régénérée. **Vingt-sept filets** ajoutés : 13 pour le dispatch, 8 pour le pourcentage, 3 pour le battement, 3 pour la relance.

**Pourquoi le cran du bout, et ce qui m'oblige à le dire.** Le millésime est `Majeur.fonction.correction`. `internal/cluster/contracts.go` est **absent du diff** — il n'est dans aucun des 28 fichiers — donc **zéro** champ retiré, **zéro** renommé, **zéro** migration au démarrage, et `web_server.go` absent du diff pareil : **zéro route HTTP neuve**. J'ai ajouté **une clé** dans une réponse qui existait déjà (`/api/projects`), pas une route. Rien de neuf n'est publié au réseau.

⚠ **Comme à la 2.3.2, le critère « aucune clé d'interface neuve » ne tient pas, mesuré :** **trois clés sont neuves**, écrites dans les **sept** langues (`projects.pct_contexte`, `task.catchup_label`, `task.catchup_sub`), et verify-i18n rend **1 692 clés × 7 langues à 100 %**. Je garde le cran du bout sur ce qui est plus lourd que l'affichage : **le contrat du réseau est inchangé et rien de neuf n'est publié au réseau.**

## Le prompt initial s'affiche en pourcentage du contexte, sans troncature

La description d'un projet est injectée à **chaque nouvelle conversation**. Elle était **coupée** à une limite calculée sur le contexte, **en silence** : l'interface ne disait nulle part qu'il existait une limite, ni où elle passait. Elle est désormais rendue **en totalité**, et l'interface dit à l'humain **quelle fraction du contexte elle occupe** : vert sous 10 %, jaune de 10 à 25 %, orange de 25 à 50 %, rouge au-delà.

**Le texte est averti, pas coupé : l'avertissement se lit, la coupe ne se lit pas.** Le dépôt raisonne en **jetons**, la limite se posait en **caractères** : le facteur de conversion est **celui que le dépôt applique déjà** à `chat_compact.go` pour plafonner une transcription avant de la résumer, pas un chiffre inventé.

La fenêtre de description devient **1,5 fois plus large** (420 → 630, bornée à 92 % de l'affichage), pour **sa seule variante multiligne** : les confirmations et les prompts courts gardent la largeur d'avant. Jaune et orange **n'existent pas** dans le thème (monochrome) : posés en littéral, **un par thème**. **Les huit couleurs ont leur contraste mesuré**, au-dessus du seuil 4,5 sur les deux fonds (clair 4,95 / 5,66 / 5,69 / 5,30 — sombre 8,64 / 9,21 / 7,17 / 7,21).

## Le hub repasse la file de ses jobs — la dernière pièce de la mission 06

Neuf jobs « en file » qui **n'ont jamais bougé** : le magasin les rangeait, personne ne les redemandait. **260 lignes, 13 filets.** Le dispatch **appelle** le placeur qui existait déjà — il n'invente pas l'ordonnancement. **Une place par passe**, réveil **à minima une seconde**, et la carte de la veille nomme **la voie qu'il a prise** (`aucune`, `place`, `rien`, `refuse`) : un dispatch muet serait un dispatch qu'on ne peut pas accuser.

## La relance au démarrage devient un réglage par tâche

Une tâche d'avant-garde dont l'heure est passée **pendant qu'Aidros était éteint** se voyait refusée la relance. Elle redevient **réglable**, en **négation** : une tâche d'avant **garde** la relance. Le nom de la clé l'a décidé — `no_catchup`, calqué sur `no_mem` et `no_web` : **en affirmation, tout le poste l'aurait perdue.**

## Le nœud rappelle la version de SON IMAGE

Le registre du hub annonçait `1.4.2` à un poste qui tourne `2.3.2`, **et le hub lit ce champ pour placer des jobs**. La cause, relue dans le code : `Version` est publié **seulement à l'inscription**, le battement du registre ne touche que `DerniereVue`, et `NodeHeartbeat` n'a **aucun champ Version** — le réparer par le battement **reçu** serait un changement de **protocole**.

**Le remède trouvé sans protocole : le geste est LOCAL.** Le poste qui battement **chez lui** ressaisit sa version depuis la ligne **relue**. La forme n'est pas inventée : le registre se corrige déjà ainsi pour `SchemaVersion` et `ProtocoleMajeur` à l'inscription. Trois filets, dont **un vert d'avance qui ferme la porte du Hub** : le PATCH ne porte pas de version, l'inventée écraserait celle d'un poste qu'il ne peut pas connaître.

⚠ **Ce que ça ne répare pas, à trancher : la ligne de la 2.3.2 établit QUATRE champs gelés à l'inscription** — je ne ressaisis que `Version`. Restent `Systeme`, `Roles`, et **`port_interface: 18293` alors que le poste écoute 18090 et 18190** (mesuré, aucun écouteur à 18293).

## La release ne dépend plus d'un runner fantôme

**La 2.3.2 n'a toujours pas de release** (`releases/tags/v2.3.2` → 404, la dernière publiée reste `v2.3.1`). La cause, lue dans le fichier : le job qui publie portait **`needs: macos` sans réserve**, et le job macOS **n'a jamais reçu de runner** — « cancelled » après 15 min, aucune étape jouée. Le job de publication est né « skipped ». **La course CI du MÊME sha est verte** : elle joue les mêmes builds Linux et Windows et n'a jamais eu à attendre macOS.

Le correctif rend la subordination **conditionnelle** : `if: always() && needs.macos.result != 'failure'`. **Un runner qui n'arrive pas est une panne d'infrastructure, pas une panne du produit** ; une **vraie** panne de build darwin continue de bloquer la publication — **le correctif n'absout rien**. Et le `chmod` de l'artifact macOS absent se tolère, **sans quoi le correctif récolterait plus loin** : l'absence reste **visible**, `SHA256SUMS` ne nommera pas les assets macOS.

## Le poids de l'executable, mesuré au lieu de raconté

| millésime | compilateur | octets (portable) |
|---|---|---|
| 2.3.2 | go1.27.5 | 19 782 144 |
| **2.3.3** | go1.27.5 | **19 800 064 (+17 920)** |

**L'écart entre les deux cibles est de 512 o, remesuré** — il se trouve égal à celui de la 2.3.2, mais il a été **remesuré et non recopié** : la règle de la fiche d'avant est qu'un écart de deux cibles **ne se poursuit pas**.

## Le millésime et les épinglages

Sept écritures, **+8 / −8**, la forme du bump précédent au chiffre près : la constante Go, les deux chaînes lisibles, les **deux versions fixes** des deux cibles, les quatre `.syso` régénérés en chemin complet **avec `-icon=`** (tailles inchangées 28 968 et 29 008 o, relus dans leurs octets UTF-16 : `2.3.3` **deux fois chacun**, `2.3.2` **zéro fois**).

⚠ **La tranche du millésime a été manquée DEUX FOIS avant de réussir**, et les deux causes sont des coquilles que j'avais déjà écrites : un `\"` dans une ligne `-Command` **déplace la frontière des arguments** — le motif n'arrive jamais à la fonction, qui compte `Patch2=2` sur un fichier **qui n'a pas été touché** ; l'atelier s'est retrouvé **incohérent** (chaînes à 2.3.3, `Patch` à 2), état que `goversioninfo` aurait refusé. Puis l'outil d'édition a retrouvé le passage « aux espaces près » et a converti **le fichier entier en CRLF** : 37 lignes retirées / 37 ajoutées pour trois valeurs. **La voie qui a marché : repartir des OCTETS du blob, remplacer sur les octets, réécrire en octets** — aucun encodage en jeu, taille identique au blob, fins de ligne mêlées conservées.

**Aucun épinglage de moteur n'a bougé**, relus AU FICHIER : `strataVersion = 0.1.72`, manifeste `0.2.24 / 0.1.72 / 0.1.72`, `commit 70ac2f24…`, `LLAMA_CPP_VERSION = b12257`. **Seul le millésime du produit monte** ; le compilateur ne bouge pas, la 2.3.2 et la 2.3.3 sont bâties par `go1.27.5`.

## Preuves, jouées et non relues

Sous **go1.27.5 au vrai niveau de langage** : `gofmt` muet · `go vet ./...` muet **Windows et linux/amd64** · **`staticcheck` : zéro avertissement** — et **c'est la commande du CI dans son propre outil** (`go run honnef.co/go/tools/cmd/staticcheck@latest ./...`), pas mon vieil exécutable `go\bin` qui rendait un rouge **accusant son millésime** : **la crainte du 14/12 « le bump rougit la CI » est CLOSE** · **suite complète zéro FAIL, zéro panic** (`ok 162,406 s`) · **suite REJOUÉE sous Linux par Docker** (`golang:1.27.5`, dépôt exporté par `git archive`) : **CODE=0, 0 FAIL, 0 panic** · `verify-i18n` **1 692 clés × 7 langues 100 %** · `node --check` muet sur les trois JS touchés · **douze cibles LF pur sans BOM**, relues à l'octet · **zéro commentaire ajouté dans le code de production** (six ajoutés, trois retirés, solde +3 : la documentation de la fonction neuve, la pratique du dépôt) · **les six gardes du millésime vertes et jouées**, leurs six lignes `=== RUN ===` relues avant de conclure.

**La preuve par les octets, dans le neuf :** `ask-pct` ×12, `projects.pct_contexte` ×8, `no_catchup` ×5, `task.catchup_label` ×8, `la version de ce poste` ×1, et les sept noms de la voie du dispatch ×1 à ×3 — **tous ×0 dans le binaire 2.3.2 en service**. **`limitePromptInitial` ×0 dans le neuf : la troncature est partie, prouvée par l'absence.**

**Douze contre-épreuves, toutes rouges pour leur motif** — mais **deux avaient d'abord rendu VERT sur un geste juste** : `ask-pct` satisfait par `ask-pct-x` (la sous-chaîne nue), et `.ask-pct.jaune{` satisfait par **la variante sombre d'à côté**. Réparées par **l'ancre** et par **le compte** : l'élément du gabarit est **lu dans le gabarit puis compté dans le JS**, attendu **2** (le rendre, le masquer). ⭐ **Un motif qui ne dit pas OÙ il se trouve ne prouve rien ; un nom qui vit à deux endroits se juge en le comptant, jamais en le cherchant une fois.**

⚠ **`darwin` bloque toujours sur `systray` : on ne dit pas « testé macOS ».**

## Ce qui reste ouvert

1. **La bascule du binaire neuf, à ta main — c'est le fait le plus lourd de cette révision.** Mesuré, pas supposé : la **page servie** rend `ask-pct` ×0, `projects.pct_contexte` ×0, `contexte_caracteres` ×0, `ask-box.wide` ×0, parce que le porteur est le 2.3.2 d'hier. **Rien de cette révision n'est à l'écran**, et le correctif du battement ne le sera qu'après la bascule.
2. **La ligne du nœud annonce toujours `1.4.2`**, mesuré ce soir sur les **deux** lignes du registre. Son périmètre est de **quatre champs gelés à l'inscription**, pas un, dont le **port 18293 sans écouteur**. Le réparer par le battement reçu = **protocole**, donc à toi.
3. **La cause du rouge CI #83 n'est pas lue.** L'étape est nommée (`Run go test ./...`), **pas le test** : les annotations ne rendent que « Process completed with exit code 1 », et les journaux bruts exigent les **droits d'administrateur** (403). La suite est **verte ici sous Windows ET sous Linux**, et le candidat nommé — `TestBridgeDeclaresItselfOnlyAcrossTheCanal`, celui qui a paniqué une fois le 14/12 — **passe 20 fois de suite sous Linux**. **La course a été relancée une fois, à la main, pas en boucle** (`201 Created`, `attempt=2`).
4. **La 2.3.2 est toujours sans release.** Le correctif de cette révision rend la relance de la course #23 jouable ; rejouer ou publier à la main, à toi.
5. **Publier les ouvriers au réseau** — changement de protocole, donc à toi. La vue locale est faite, le hub ne voit rien.
6. **La mission 07 se présente à toi pour validation** : une mission terminée n'est pas une mission acceptée.
7. **`staticcheck` peut rougir au prochain bump** : la règle du dépôt est zéro avertissement, et rien ne garantit que 1.28 n'apporte pas de règle neuve.
