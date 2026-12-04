# Aidros `1.4.2` — le poseur du moteur déplie le paquet du fabricant, et `get-pip.py` est servi

## Vue d'ensemble

Deux crans du **bas** après `1.4.0`, publiés ensemble : **`v1.4.1` n'a jamais été étiquetée ni
publiée** (relue à l'API : la dernière release est `v1.4.0` de ce jour 11:32:56Z), ces notes
couvrent donc les deux. **Cinq commits, 12 fichiers, +347 / −19**, comptes relus sur
`v1.4.0..HEAD` au moment de publier.

Ce sont des **correctifs**, pas des fonctions : un sha périmé, un refus qui ne nommait rien, et
un poseur qui déroulait le mauvais fichier. Le millésime est monté deux fois de suite
(`ad2ff8f` puis `6f97508`), 7 fichiers et 8+/8− à chaque fois, la routine du 24/11 jouée telle
quelle.

## Corrections

- **Le poseur d'installation du moteur dépliait le zip *source* du dépôt, non le *paquet de
  contrôle* du fabricant.** `moe_portable_install.ps1` : deux arbres de 8 134 fichiers, l'un par
  l'étiquette, l'autre par le commit, tous deux **relus pièce à pièce** — 8 095 empreintes
  identiques, 39 différentes, **toutes dans une seule zone** (`docs/bench-results/…json.gz`), et
  les écarts restants **nommés** : `.gitattributes`, `AGENTS.md`, `LICENSE`, `README.md`,
  `terminal/conftest.py`, soit **les fichiers que GitHub réécrit à l'export d'une archive**, plus
  **deux fichiers de 0 octet** que le zip n'enregistre pas. Le paquet du fabricant, lui, pèse
  **61 510 144 octets pour un seul `strata.exe`** : ce n'est pas le même objet. Le poseur prend
  maintenant **le paquet** (`bab70e0`, 2 fichiers, +188 / −8).
- **Le sha épinglé de `get-pip.py` vieillissait sous une installation neuve, et la panne tombait
  muette** (`f6b699e`, 3 fichiers, +148 / −3). Le garde compare une empreinte à une valeur du
  réseau : elle se date. Le sha est reposé, et **le refus nomme désormais ce qu'il a reçu** —
  « pièce gardée », « sha épinglé », « sha reçu » — au lieu d'échouer sans dire quoi.
- **Un filet relisait l'erreur qu'il ignorait** (`ff975e7`, 1 fichier, +3).

## Évolutions techniques

- ⭐ **Le garde de la release a changé de CAS en passant de `.0` à `.1`.** `version_test.go`
  ligne 145 : `if p := patchDe(etiquette); p > 0` — à correctif **nul**, la branche ne jouait
  pas ; à `1.4.1` et `1.4.2`, **elle joue et rend `−1`** : « la version de correctif précédente
  doit être en dessous ». C'est exactement ce que la routine du 24/11 écrivait, et c'est la
  première fois que ce morceau de la garde est réellement exercé.
- **Le millésime est lisible dans les octets du binaire, et le fichier de test le prouve** :
  `1.4.2` huit fois en ASCII et **deux fois en UTF-16** (les deux champs de `versioninfo`),
  `1.4.1` deux fois — **la version que la garde du point précédent attend en dessous** — et
  `1.4.0` zéro. Les trois messages du refus de `get-pip.py` sont présents **un fois chacun**.
- **Les deux poses portent la même empreinte**, relue de bout en bout :
  `BC14450EE6DC728ACA64680C02FC1777BAF1B9B65C56838EDE0A5C34BA393659`, 18 628 096 octets,
  `vcs.revision = 6f975083e226d170824ca5608d479fce5fd0cd1c` relu **dans le fichier**, posé à la
  racine des deux installations.

## Ce que ça change sur le poste, mesuré

L'installation du moteur Strata `0.1.72` sur un second poste a été jouée après ces correctifs.
**Le poseur est innocent, mesuré** : moteur prêt en ~16 s, `pip` descendu à 18,2 Mo/s. Le temps
long était **les 61,86 Go de poids**, 291,5 minutes à ~3,5 Mo/s.

⭐ **Mesuré le soir même sur la même URL, le même fichier** : **384 Mo en 8,5 s en 16 connexions =
45,36 Mo/s agrégés** (16/16 voies ont reçu), contre **13,3 et 18,31 Mo/s en une seule voie** — et
**0,02 Mo/s** à un premier essai, 60 secondes pour 0,9 Mo. **La ligne sait faire ~12× plus vite
que ce que le CDN donnait l'après-midi : c'est HuggingFace qui bridait, pas Aidros.** Le miroir
`hf-mirror.com` rend **0,35 Mo/s** ici, donc à écarter ; et la vérification SHA-256, souvent
soupçonnée, relit **938 Mo/s** sur ce disque, soit **0,6 minute par shard** — elle n'est pas le
goulot. Leçon pour l'exploitation : **le créneau horaire compte plus que le code**, et entre
postes, **copier les poids** (`--gguf-dir`, déjà câblé) vaut mieux que re-télécharger.

## Ce qui reste ouvert

- **La migration du slug du projet refuse, et c'est voulu.** Les deux bacs coexistent
  (`moe-aidros` 178 pages, `moe-ajean` 2 pages) : `migrate_slug_projet.go` refuse, ne touche à
  rien, et son message dit quoi vider. **Tant que les deux coexistent, aucun `1.4.x` ne migrera.**
- **La cible du CI n'est pas celle du binaire portable** : `release.yml` et `ci.yml` bâtissent
  `./cmd/aidros`, le portable local est `./cmd/ajean-memory-test`. Même millésime, empreintes
  différentes — pratiqué depuis `1.2.0`, rappelé ici car les neuf actifs publiés de `v1.4.0`
  portent l'ancien sha et seront **remplacés** par ceux de cette étiquette.
- **`v1.4.1` n'a jamais eu d'étiquette** : elle vit seulement dans les notes de la `1.4.2`, comme
  `1.3.2` ne vivait que dans celles de la `1.3.3`.

## Le binaire de cette fiche

Bâti depuis **HEAD propre `6f97508`**, jamais depuis l'arbre de travail. `go build -trimpath
-ldflags "-s -w"`, `GOOS=windows`, `CGO_ENABLED=0`, go1.25.0. Les quatre `.syso` régénérés en
chemin complet **avec `-icon=`**. `ui/index.html` **identique octet pour octet**, diff vide.

Filets rejoués : `gofmt -l` muet · `go vet` muet **sous Windows et sous `GOOS=linux`** ·
**staticcheck muet sous les deux OS** · **les dix gardes du millésime : 10 RUN / 10 PASS, liste
relue** · **suite `go test ./...` : ok 155,1 s, 0 FAIL, 0 panic, 0 SKIP** · `node --check` code 0
· cinq langues toujours dans le binaire. **0 commentaire ajouté dans le code de production.**

L'instance en service **n'a pas été touchée par la pose** : pid 29708 et 44432 vivants, moteur
`strata` pid 25956, `/api/status` rend `1.4.2` et un `warn` vide.
