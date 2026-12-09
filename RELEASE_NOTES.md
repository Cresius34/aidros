# Aidros `2.0.2` — le nœud dit d'où vient son chiffre de VRAM, et les contrats du cluster ont un sol à eux

## Vue d'ensemble

**Quatre commits au-dessus de `v2.0.1`**, 15 fichiers, **+911 / −83**, comptes
relus sur `v2.0.1..HEAD` au moment de publier (`git rev-list --count`,
`git diff --shortstat`). Un seul des quatre n'est pas du code : le millésime.
**Le code tient 7 fichiers, +901 / −73** : 5 de production (+368 / −73),
2 de test (+533 / −0).

Les deux titres disent ce qu'ils font :

- **Le battement du nœud dit d'où vient son chiffre de mémoire vidéo.**
  Il la *dérivait* d'une soustraction qui ignore la réservation du moteur. Il
  lit maintenant le moteur **en propre**, dans son journal, et garde les deux
  chiffres séparés, chacun avec sa source nommée et son âge.
- **Les contrats du cluster ont un paquet qui n'importe personne.** Ils
  vivaient dans le paquet de tout le monde ; ils forment désormais un sol que
  la frontière surveille, et l'ancien chemin se relit par des réexports.

## La VRAM du moteur : une mesure à côté, pas une soustraction

**Ce que l'on mesurait sur le poste** : `cluster_agent.go` remplissait la
mémoire vidéo libre en **soustrayant** l'usage au total (`totalG − utilG`). La
valeur est donc **dérivée**, et elle ignore la réserve que le moteur Strata
pose à son démarrage — 1 024 Mio ici. Un ordonnanceur qui décide sur ce chiffre
décide sur une soustraction.

Cette révision ajoute la **seconde** mesure, celle du moteur, et ne remplace
pas la première :

- Le moteur écrit dans son journal une estimation de ce qui resterait libre
  **une fois tout chargé** : `VRAM free with everything loaded`. Elle est lue
  là où elle est écrite, en **fenêtre de 4 Mio** en bout de fichier, pendant
  que le moteur tient son verrou d'écriture.
- **Une erreur ne rend jamais zéro.** Cinq causes sont nommées et distinctes :
  moteur sans journal, journal absent, journal illisible, annonce absente,
  annonce illisible. Un zéro silencieux aurait ressemblé à « plus de place ».
- **Le chemin du journal a une seule formule**, partagée avec le moteur. La clé
  `"log"` du fichier de configuration servi était **absente**, mesurée : on ne
  pouvait pas s'y fier. Un filet attache les deux bouts de la chaîne.
- **Les deux chiffres gardent leur nom.** La provenance dit explicitement
  qu'elle **n'est pas** une mesure de la carte, et l'âge de l'annonce est
  porté avec elle.

**La leçon de la fiche, et elle vaut au-delà du cluster** : l'annonce **varie**.
Mesurée trois fois le même soir : 2 387, puis 1 061, puis 5 278 Mio. C'est une
**estimation**, pas un état. Le cahier des missions l'écrit : une VRAM estimée
par un modèle ne vaut jamais garantie de disponibilité. Le texte le dit, et le
champ d'âge avec lui.

## Les contrats du cluster, posés sur leur propre sol

Treize types de contrat vivaient dans le paquet de tout le monde. Ils sont
**déplacés** (git les suit en renomination, pas recopiés : 52 lignes pour,
48 contre) dans un paquet qui **n'importe personne** du sol. Deux filets
gardent la frontière : aucun paquet interne n'importe le sol, et le plafond de
réservation suit celui du moteur. L'ancien chemin reste lisible par des
**réexports**, pour que rien de ce qui les lisait ne casse.

## Ce que l'on voit à l'écran

**Rien, mesuré — et c'est écrit plutôt que promis.** Aucun fichier d'interface
n'est touché par la révision, et la carte du cluster ne lit ni le champ `gpu`
ni le champ `vram` (compté dans son fichier). Le chiffre neuf part par le
battement, vers le registre du Hub : il est **lu par la route**, pas encore
par une page.

La seule chose que l'on voie d'une version à l'autre est le millésime :
**2.0.2** dans les propriétés Windows et dans `--version`, sur les deux cibles.

## Filets

**Dix-huit filets neufs, comptés par nom de fonction de test** (16 sur la VRAM
du moteur, 2 sur la frontière), et non par addition des notes précédentes.
Cinq d'entre eux ont été **rougis exprès** puis rétablis au SHA-256 complet :
annonce fabriquée, fournisseur retiré, fenêtre de lecture élargie, chemin du
moteur rendu en dur, phrase de provenance effacée.

**Deux trous étaient dans les filets, trouvés par la contre-épreuve et non par
la lecture :**

- La fenêtre de 4 Mio était un **budget sans garde** : le test *suit* la
  constante, l'élargir à 64 Mio le laissait vert. Elle a maintenant un plafond
  chiffré sur la mesure et un plancher, et le coût de lecture est relu.
- Cinq filets exigeaient une phrase de provenance qui se lisait **aussi**
  dans la phrase d'âge : effacer la première laissait les cinq verts. L'une des
  assertions porte depuis une sous-chaîne qui n'appartient qu'à la provenance.

**Joués** : `gofmt -l` muet · `go build ./...` muet · `go vet ./...` muet sous
**Windows et Linux** · **suite complète `-count=1` : `ok 150,874 s` et
`ok 0,281 s`, 0 échec, 0 panic, 0 saut** · les quatre gardes-fous du millésime
joués en `-count=1` et **nommés** à la relecture de la liste des exécutions.

## Ce que cette révision coûte et ce qu'elle ne promet pas

**Coût mesuré de la nouvelle lecture** : **9 ms** au chaud pour la fenêtre de
4 Mio (156 à 250 ms à froid), sur un battement de 15 secondes. Les lignes du
journal du moteur **ne sont pas horodatées** : la fraîcheur vient de la date du
fichier, avec un seuil de vétusté de 15 minutes.

**Ce qui n'est pas fait, nommé pour ne pas être promis** :

- **Aucune allocation, aucun bail, aucune marge.** L'ordonnanceur décide encore
  sur la soustraction. Le contrat de réservation existe, le geste qui le
  produit n'existe pas.
- **Les cinq fournisseurs de la carte ne sont pas nommés exactement sous
  Windows.** La voie de correction Windows ajuste les chiffres sans changer le
  nom de la source : le nom précis reste à écrire, pour une autre fois.
- **Aucune vue matérielle du cluster.**

**Deux faits tenus séparément, à ne pas fondre l'un dans l'autre** :

1. Le binaire qui me porte est à jour pour la **2.0.1** (relu à ses octets :
   `aidros-2.0.1-carte.exe`, pid 52256, ports 18090 et 18190).
2. **La 2.0.2 n'est pas en service** : rien de cette révision ne se verra ni ne
   se mesurera en direct avant une relance, qui reste à ta main.

Les deux binaires de cette révision sont bâtis depuis HEAD (18 947 584 o pour
l'entrée officielle, 18 948 096 o pour la cible portable, sha256
`ae24715f…` et `9ec4f1b9…`), `--version` relu sur les deux. Le portable écrit
ses données **à côté de lui** : sa course a été isolée sur un dossier à lui, et
les ports relus libres après.
