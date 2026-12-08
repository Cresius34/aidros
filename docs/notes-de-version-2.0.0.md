# Aidros `2.0.0` — le cluster, la carte mémoire, et le réseau qui ne fait plus qu'un

## Vue d'ensemble

**Trente et un commits au-dessus de `v1.4.2`**, 71 fichiers, **+9 854 / −313**, comptes
relus sur `v1.4.2..HEAD` au moment de publier. C'est le premier cran **majeur** du
dépôt : deux familles de fonctions y entrent, et le cap du milieu monte.

- **Le cluster** : les douze contrats de données, l'identité cryptographique du
  nœud, le Hub qui enregistre et veille, l'Agent qui se déclare chez lui. Le
  dépôt passait d'un poste à un **ensemble de machines** qui se connaissent.
- **La carte « Mémoire sémantique »** entre dans le menu latéral et se range en
  trois groupes, avec son actualisation réglable.
- **Le pont et le nœud du cluster ne font plus qu'une carte** « Réseau des Aidros »,
  à la charte des Outils de l'IA.

**Le millésime est écrit six endroits, pas trois** : la constante du Go et, dans
chacun des deux `versioninfo.json`, la chaîne lisible **et** les trois nombres du
`FixedFileInfo`. `goversioninfo` l'a dit de lui-même à la première régénération —
six avertissements, un par cible et par champ. Monter seulement les chaînes laisse
un exécutable dont Windows déclare **deux versions selon l'endroit où il la lit**.

## Le cluster : une machine, puis plusieurs

- **Les douze contrats de données** (`66ec383`, 6 fichiers, +1 157) : `ClusterNode`,
  `ClusterWorker`, `WorkerCapability`, `GPUResource`, `ResourceReservation`,
  `ModelDescriptor`, `ClusterJob`, `JobExecution`, `JobEvent`, `ClusterArtifact`,
  `ClusterProject`, `NodeHeartbeat`. `schema_version` en **entier**, les neuf états
  du Job et leurs **transitions interdites**, et trois gardes qui nomment ce
  qu'elles ont reçu.
- **L'identité du nœud se tire une fois puis se relit, jamais ressaisie**
  (`66ec383`, `d350e4a`) : clé **ECDSA P-256** générée une fois, écrite, relue et
  réencodée pour vérifier qu'elle ressort identique — sans cette relecture, la
  machine changerait d'identité à chaque redémarrage. Certificat **X.509**
  auto-signé, sujet = `node_id`, un an et demi, tolérance d'une heure d'horloge,
  relu à chaque usage, redélivré seulement s'il a expiré. **Un certificat qui porte
  l'identifiant d'un autre nœud est refusé** : il ne se redélivre pas en silence
  par-dessus, un second identifiant écraserait l'identité sans un mot.
- **Le Hub enregistre, veille, et déconnecte après quatre battements** (`4047c0b`,
  4 fichiers, +743 / −13) : registre en bbolt, une clé par `node_id`, et
  `premiere_vue` **ne bouge plus jamais** — c'est l'identité conservée, pas un
  horodatage qui s'use. Un battement refuse un nœud jamais enregistré
  (`noeud_inconnu_du_registre`) et un nœud révoqué (`noeud_revoque`). **Quatre rôles
  de travail nommés** : `hub`, `gpu-worker`, `cpu-worker`, `hybrid-worker`,
  cumulables — Hub + GPU Worker passe, puisque la machine du Hub sert aussi de
  Worker.
- **L'Agent se déclare chez lui et bat son Hub** (`79fc8f6`, `4b3d349`, `6316bb7`) :
  `GET /api/cluster/agent` rend **200 sans Hub** avec `hub_indique: false` et un avis
  qui nomme l'autonomie — rien n'est exigé au lancement, rien n'est perdu en route
  vers un Hub injoignable. Inscription par `POST`, jeton porté par
  `X-Aidros-Cluster-Jeton`, identité par `X-Aidros-Cluster-Noeud`. **La machinerie
  d'appairage existait mais n'était appelée que par ses tests** :
  `creeJetonAppairage`, `valideJetonAppairage`, `reconnexionNoeud` ne sortaient
  d'aucune route — le linker emportait leurs chaînes. La fenêtre d'enregistrement
  s'ouvre par `POST /api/cluster/registry?fenetre=1` et rend son jeton **une seule
  fois** ; `GET` rend `fenetre_appairage` **sans jamais rendre le jeton**.
- **La porte des opérations de l'Agent est fermée** (`8a4d0ee`, 3 fichiers, +265) :
  douze opérations **nommées**, liste fermée, ce qu'elle ne contient pas est refusé
  et **le refus rend la liste**. Un caractère de shell (espace, point-virgule, barre
  verticale, esperluette, dollar, accent grave, parenthèse, chevron, antislash) est
  refusé sous `commande_shell_non_acceptee` : le shell arbitraire emporterait des
  chemins absolus et des secrets.
- **Quatre classes de stockage séparées, et `bbolt` interdit sur un chemin réseau**
  (`f3180d9`, 3 fichiers, +332).

## La page satellite de la mémoire sémantique

Elle n'hérite **pas** des 1 654 clés du menu latéral : elle porte son dictionnaire
**en dur**, sept blocs (679 lignes, 113 972 octets), et `verify-i18n` ne la regarde
donc pas — aucun filet de la carte refondue ne la regardait non plus. Ce sont les
**octets de l'exécutable posé** qui l'ont montrée : les motifs **non ancrés** y
mordaient à l'**octet 9 942 126**, dans `<select id="provider">` et
`<select id="device">`. Autrement dit, un humain qui ouvrait cette page lisait
encore « Moteur mémoire », « Placement », « Threads CPU » alors que le menu latéral
les avait perdus.

Les trois mots cèdent dans les **sept langues**, plus les trois étiquettes inline
(qui sont le texte de repli, hors dictionnaire) : `960627c`. Le filet juge la
**parité** — sept blocs, trois clés chacun, aucun mot d'avant — et non une valeur
isolée : une seule langue corrigée à la main passerait partout ailleurs. La
contre-épreuve rejoue le défaut réel : rendre le mot d'avant à **un seul** bloc.

Le même geste a regardé le masque, dans cette page : il n'y a **rien à réparer**, sa
fonction `selectMemoryDevice` ne masque rien, elle remplit une valeur par défaut.
Le défaut du GPU qui clignote vivait dans le seul menu latéral — mesuré avant de
promettre une deuxième correction.

## Le réseau des Aidros : une carte au lieu de deux

- **Le pont et le nœud du cluster ne font plus qu'une carte** (`fd5f8f9`, 9 fichiers,
  +150 / −106), à **la charte des Outils de l'IA** (`b7ce2fc`). Le registre a **sa
  bascule, son état et son voyant** (`428adb9`, 10 fichiers, +273 / −92) ; l'état du
  registre **se lit dans le blanc du thème** (`e7bf9b5`), là où il rendait gris.
- **La carte du Pont affiche son adresse réseau** (`7e37be6`, `5b721fe`) : l'adresse
  annoncée est **celle que le moteur écoute**, pas celle que l'interface devine.
- **L'exposition du moteur sur le réseau se règle enfin dans le build portable**
  (`3b73567`, 11 fichiers, +91 / −16).
- **Les trois titres de la carte disent ce qu'ils règlent** (`fe55d1a`, 4 fichiers,
  +49 / −49, **les sept langues**). Les trois sections étaient nommées d'après un
  geste — *connaître*, *prêter*, *parler* — alors qu'elles règlent des choses :
  l'adresse, les modes, les voisins appairés. Un titre qui nomme un geste fait
  chercher le bouton de ce geste ailleurs. « Ce que le voisin doit connaître » →
  **Paramètres généraux**, « Ce que cette machine prête » → **Paramètres de cet
  Aidros**, « Parler à un autre Aidros » → **Aidros appairés**. Trois clés × sept
  langues = 21 valeurs, plus les trois textes de repli du gabarit.
- **Les explications du pont et du cluster passent sous un point d'interrogation**
  (`091b074`, 5 fichiers, +179 / −16) : la section garde sa couleur, et **un filet le
  dit** (`60e40a3`) — le CSS du menu latéral est **une table à trois endroits**
  (thème clair, thème sombre, `--sec`) qu'aucun filet ne gardait : oublier un
  endroit ne casse rien, la section sort grise.

## La carte « Mémoire sémantique »

- **Elle rejoint le menu latéral** (`99b43aa`, 8 fichiers, +1 502 / −8), puis **se
  range en trois groupes** (`6f7117e`, 6 fichiers, +380 / −232) : l'encodeur,
  l'index, la surveillance — chacun sous sa bulle d'aide. **L'actualisation devient
  réglable** (jamais / 5 / 15 / 30 / 60 minutes, 15 par défaut) et la carte date son
  dernier relevé. GGUF seul à l'affichage, les modalités en sortent, la ligne GPU se
  masque, et trois mots cèdent : « Fils CPU » → **« Cœurs CPU »**, « Programme » →
  **« Moteur d'encodage »**, « Placement » → **« Encodage par »**. **1 654 clés dans
  les sept langues**, 100 % partout.
- La période vit dans le `localStorage`, **pas** dans `embeddingConfig` :
  `embeddingFingerprint` hache chaque champ **plus la taille et l'horodatage** du
  binaire et du modèle — un réglage d'affichage entré là **grillerait l'index**.

## Corrections

- **L'encodeur mémoire absent se déploie et se dit** (`02cfc26`, 8 fichiers,
  +210 / −11). Le preset actif écrasait l'emplacement de l'encodeur **sans jamais
  vérifier que la pièce existe** : une sauvegarde juste était réécrite à chaque
  relecture, d'où « la modification ne se répercute pas ». Pièce absente → on garde
  la configuration enregistrée ; pièce présente → le preset impose. Au premier
  lancement, si le binaire manque, llama.cpp est installé par **le poseur déjà là**
  (`engineEnsure`, idempotent relu : il ne retélécharge pas). L'indexation ne part
  plus sur un encodeur absent, et la page annonce **« N pages / total (K hors
  index) »** en nommant l'encodeur manquant.
- **Le choix de l'encodeur reste à l'écran, et les listes du réseau s'alignent**
  (`ab1de62`, 5 fichiers, +193 / −14). « Quand on change Encodage par de CPU à GPU,
  l'option s'affiche et disparaît instantanément » : le chargement reliait la config
  **enregistrée** pour décider du masque, après que le champ l'avait affiché. Le
  masque suit désormais la valeur **courante** du sélecteur, par **une seule**
  fonction qui décide des deux lignes ; la configuration ne sert plus que de
  secours. « Cœurs CPU » ne paraît plus que sous CPU. L'alignement, **mesuré en
  pixels** (44 contre 24 à l'échelle 2 de l'OCR = **10 px CSS**) : le rembourrage
  vivait sur `.slist>.switchrow`, un enfant **direct**, alors que les lignes d'un
  voisin et d'un nœud tombent dans `#peers-list` / `#cluster-list`, **un niveau plus
  bas**. Le dépôt connaissait ce trou pour le seul panneau « Moteurs ». Dans le même
  groupe, « État du registre » rendait à 24 et « Activer le registre » à 40 : leurs
  entrées « champ + bouton » sont remboursées aussi, et le filet de séparation reçoit
  la teinte adoucie des autres cartes.
- **`bbolt` refusé là où il devait l'être, sur les deux systèmes** (`24ceaf4`, 1 fichier,
  +7 / −1). Le CI de la `2.0.0` rougit sous **Linux et macOS** sur
  `TestBboltJamaisSurUnCheminReseau`, un filet de la mission 04 **vert sur ce poste
  sous Windows**. La cause, mesurée sous les deux systèmes : le garde
  `cheminReseau` nettoyait le chemin avec `filepath.Clean` **avant** de lire ses
  deux premiers caractères. Sous Windows, `Clean` rend `\\serveur\partage`, un UNC,
  refusé ; sous Linux, il réduit les doubles barres de tête à une seule, le chemin
  ne commence plus par deux barres, le garde dit « local » et **accepte le magasin
  sur un chemin réseau**. Le garde juge donc la **forme** du texte tel que l'humain
  l'a écrit. Le test n'était pas fautif : il a mordu, c'est le garde qui mentait.
- **Déplacer une pièce qu'un autre tient encore** (`5643a1d`, 5 fichiers,
  +187 / −2). `TestParallelConfigurationRebasesAfterMovingFolder` rougissait sous
  Windows — « rename … : **Accès refusé** » — et passait sous Linux et macOS. **Le CI
  ne pouvait pas le voir : il ne tourne que sur les deux systèmes où un fichier
  ouvert n'empêche pas de renommer un dossier.** La cause est lue dans le dépôt
  lui-même : `engine_install.go` sonde le moteur fraîchement extrait (`engineProbe`,
  90 s de délai sous Windows contre 30 s ailleurs) puis **renomme le dossier qui le
  contient** ; sous Windows, `CreateProcess` garde une poignée sur l'image du `.exe`
  tant qu'un handle du fichier vit, y compris après la mort du fils. La réparation
  est au **geste** et non au test : la pièce est rendue pendant **1,8 s** (neuf
  temps), et une erreur qui n'est pas « la pièce est tenue » — un droit, un disque
  plein, un chemin trop long — se rend **tout de suite**, sans manger le motif dans
  le dernier essai. **Un filet a trouvé un défaut de ce correctif à son premier
  essai** : le message **français** d'une violation de partage n'était pas reconnu,
  donc la retentée n'attendait pas sur la panne francophone de ce poste.
- **La migration du slug se joue sous test, sur une copie** (`3c012f6`, 47 lignes).
  Elle avait tourné **sans que personne le décide** : `--version` exécute `Main()`,
  donc un exécutable neuf a migré les vrais dossiers au passage d'un test de
  version. Le test rejoue la migration sur une copie de la base et du dossier
  `memory/` et rend les chiffres **pendant** l'exécution : 536 870 912 o de base (sha
  revérifié), 3 éléments déplacés, 17 trackers retrouvés sous le slug neuf.

## Ce que la révision coûte, mesuré

Le gabarit servi pèse **1 628 876 octets**. Les deux cartes nouvelles parlent
**sept langues**, 1 654 clés chacune, et la page satellite en porte un dictionnaire
**en dur** dans ses sept blocs — elle échappe à `verify-i18n`, c'est un filet neuf
qui la garde. `gofmt -l` muet ; `go vet` muet sous Windows
**et** sous Linux ; suite complète **ok 149,827 s** ; **vingt-huit gardes du
millésime** vertes, jouées par leurs noms exacts rendus par `go test -list`, la
liste des `=== RUN ===` relue et comparée à la liste attendue ; **neuf filets
neufs** sur le masque, l'alignement et la page satellite, **dix contre-épreuves** qui
rougissent puis se rétablissent **au SHA-256**, dont la casse qui rétablit le texte
d'avant (`semAfficheGpu(cfg.device…)`) — le défaut exact que tu as vu, rejoué pour de
vrai, et le mot d'avant rendu à **un seul** bloc de langue.

Le binaire de cette fiche déclare `vcs.revision = 63128a76…` ; il porte
**« 2.0.0 » huit fois en ASCII et deux fois en UTF-16**, exactement l'empreinte
relue pour `1.4.2`, et **« 1.4.2 » zéro fois** dans les deux jeux. Son
`vcs.modified` vaut `true`, et la cause est nommée : `BUILD.json` et
`RELEASE_NOTES.md` de cette fiche étaient modifiés sur le disque au moment du build.
La fiche est la seule pièce hors commit ; je ne présente pas ce binaire comme
l'enfant propre d'un commit sans l'avoir mesuré.

## Ce qui reste ouvert, mesuré et non tranché

- **Un rouge d'ordonnancement, nommé pour ne pas le cacher.** À la première passe
  complète, `TestBridgeDeclaresItselfOnlyAcrossTheCanal` a rendu « le modèle prêté
  ne reçoit aucune carte d'identité (`<nil>`) », puis a **passé trois fois joué
  seul** (0,12 / 0,11 / 0,10 s) et **n'a pas rougi** à la seconde passe complète. Rien n'est
  corrigé dessus et rien n'est présenté comme prouvé : la classe est nommée depuis
  le 21/11 — `t.Setenv` isole `AJEAN_HOME`, **pas** ce que les tests lancés avant
  laissent en base.
- **`staticcheck` ne se joue pas comme les autres outils d'ici** : appelé sans
  version, il répond `no required module provides package
  honnef.co/go/tools/cmd/staticcheck` — le paquet n'est pas dans `go.mod`. **Le CI,
  lui, l'appelle avec `@latest`** (`.github/workflows/ci.yml:24`) et il tourne. Ma
  première mesure était donc un faux : j'avais appelé à ma façon, pas à celle du
  dépôt.
- **Le tableau de bord ne récite plus ses chiffres** — clos le 8/12, huit séances
  après. Il attendait `0.2.8 / 0.1.59 / 0.1.54`, **le 14/11**, alors que HEAD épingle
  `0.2.24 / 0.1.72 / 0.1.72` : **deux des trois `stop` venaient de là**, et ils
  nommaient une « incohérence » qui était l'arrêt du tableau lui-même. Les trois
  versions attendues se lisent désormais dans le Go surveillé ; le secours reste et
  **se nomme** dans le JSON rendu (`attendues_secourues`), un tableau qui rend
  `null` ne dit pas faux, il ne dit rien. **Ce que le geste coûte, dit** : le check
  « Versions Go incohérentes » compare le Go à ce qu'il vient de lire, il ne peut
  plus rougir. Le contrôle **indépendant** se déplace sur `moe_windows_manifest.json`
  — un autre fichier, écrit par un autre geste — dont `engine_version` et
  `control_version` sont confrontés aux mêmes attentes, et un nouveau check rougit
  en nommant **les deux fichiers** quand ils divergent. Contre-épreuve jouée : le
  Go retiré du dépôt de travail, le tableau rend ses trois secours **nommés** et son
  nouveau check rougit. **Reste `stop`, nommé** : le paquet moteur `0.1.72` n'a
  jamais été bâti dans le dépôt de travail (le moteur est venu du poseur), il n'est
  donc pas dans `build\artefacts`.
- **La poussée et l'étiquette engagent Julien.** `aidros/main` est à `24ceaf4` — la
  `2.0.0` est **publiée et étiquetée**, sa CI `ci.yml` relue verte. **Un désaccord
  est nommé, pas caché** : l'étiquette `v2.0.0` porte `afdcab6`, le commit des
  fiches, et **la release publiée contient donc le rouge du bbolt réseau** corrigé
  par `24ceaf4`, qui est sur `main` **après** elle. Déplacer l'étiquette sur `main`
  **relance le CI release** et écrase les neuf actifs de la `2.0.0` en ligne ; le
  millésime du binaire est lu par Go depuis son commit, donc un binaire bâti sur
  `main` n'aura **pas le même sha** que celui publié sous `v2.0.0` aujourd'hui.
  `git commit --amend` sur une branche poussée engage un force-push : **décision à
  Julien, pas à moi.**
- **`v1.3.2` n'a jamais été étiquetée**, et `v1.4.1` non plus : elles ne vivent que
  dans les notes de leur voisine.
- **Un sujet de commit est double-encodé** : `b7ce2fc` porte « RÃ©seau » dans ses
  octets (`c3 83 c2 a9`), relu en hexadécimal. Son contenu est intact, seul le
  sujet du commit est abîmé ; écrit avant la leçon, il n'est pas réécrit ici.
