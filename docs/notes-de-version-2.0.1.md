# Aidros `2.0.1` — la mémoire sémantique se relit, et sa carte muette a une cause lue

## Vue d'ensemble

**Quinze commits au-dessus de `v2.0.0`**, 37 fichiers, **+2 707 / −368**, comptes
relus sur `v2.0.0..HEAD` au moment de publier. Quatre d'entre eux ne sont pas du
code : les fiches de la 2.0.0 sous `docs/`, les notes de la 2.0.1 et leur
reprise, la fiche du binaire. **Onze commits font la révision**, et le code seul
tient **32 fichiers,
+2 250 / −147** : 21 de production (+816 / −127), 11 de test (+1 434 / −20).
Quatorze commits sont hors poussée avant celle-ci (`aidros/main` relu au
`ls-remote`).

Les trois titres de cette révision disent ce qu'elle répare :

- **La mémoire sémantique refusait de servir un index qu'elle avait presque
  tout classé.** Elle rendait ses mots, affichait « index complet », et
  re-lançait une marche complète à chaque recherche. Deux briques y
  changent le contrat : la recherche **accepte un partiel et nomme sa
  couverture**, et un **veilleur** relance l'indexation quand le poste est au
  calme. C'est la fonction qui a le plus bougé, et c'est celle qui se voit.
- **La carte « Mémoire sémantique » a disparu de l'interface sans un mot à
  l'écran, et sans un test rouge.** Ni erreur, ni bandeau, ni requête : ses huit
  filets, joués en `-count=1`, restaient verts pendant qu'elle était morte. La
  cause n'était ni l'appel, ni la route, ni le masque : c'était l'**ordre des
  fichiers** dans le script assemblé, et une variable lue en **zone morte**.
  Le correctif tient par le mécanisme, et un filet nomme désormais les deux
  lignes qui font le risque — l'existence des gardes ne gardait pas leur place.
- **Deux rouges de test avaient une cause, et elle était dans le dépôt.** Le
  premier faisait rougir le CI sous Linux et macOS ; le second ne rougissait
  que sous Windows, là où le CI ne joue pas. Les deux sont corrigés **au
  geste, pas au test**.

Le reste : une brique de la mission 06 (le magasin des jobs du cluster), une
pastille de statut sur la carte Mémoire sémantique, trois titres d'interface
qui disent ce qu'ils règlent.

## La mémoire sémantique : deux juges au lieu d'un

**Ce que l'on mesurait sur le poste** : 195 pages, 194 pages classées,
2 620 fragments sur 2 620, encodeur vivant — et la recherche rendait ses mots,
avec une marche de 2 620 fragments à **7 minutes 36** à chaque requête, et la
note « index complet » à l'écran.

Le juge de fraîcheur compare des **nombres** : 194 contre 195, il refuse sans
appel. Or une séance de travail écrit une page. **Le poste est écrit par
construction** : la sémantique ne tombait pas en panne, elle tombait en
silence, et ce n'était pas l'encodeur qui la fermait.

- **`indexFresh` reste strict** et ne préside plus la recherche. À côté,
  **`indexUtilisable`** : l'empreinte du moteur, plus au moins un fragment
  classable. Le refus qui ne se négocie pas reste **l'empreinte du moteur** —
  deux moteurs ne rendent pas des vecteurs comparables, et aucune couverture
  ne rattrape un classement faux.
- **La couverture se lit sur ce que la recherche utilise déjà**, pas sur un
  champ de plus : aucun nouveau champ au cache disque, aucun millésime, aucune
  migration. Une page dont le texte a bougé sort de la couverture, même si
  l'un de ses fragments est identique octet pour octet.
- **La note voyage avec l'index** et se reconstitue à la relecture : « 194
  pages sur 195 classées par le sens ; les autres par les mots ». Le chiffre
  et sa portée se lisent ensemble.
- **Un partiel ne peut pas mentir dans le sens qui compte** : une clé absente
  donne un fragment **sans** vecteur, jamais un vecteur périmé. Un index
  partiel classe **moins** de pages, jamais mal.
- **Un veilleur** (`mem_embedding_veille_indexation.go`) relance l'indexation
  quand tout le reste a dit « il y a du travail » : encodeur prêt, aucun job
  en cours, index non frais, **dossier au calme depuis deux minutes**. Il met
  en file par le même appel que la recherche, avec les mêmes juges, et note le
  dernier plancher servi pour ne pas repartir. Une minute entre deux regards,
  et le hachage du dossier — qui est ce que coûtait le veilleur avant même
  d'exister — ne se paie qu'après le triage léger : au plus une fois par page
  écrite, pas soixante fois l'heure.

## La carte muette : l'ordre des fichiers, pas l'appel

**Ce que l'on voyait** : la carte « Mémoire sémantique » n'était plus dans la
barre latérale. Pas de message d'erreur, pas de bandeau, pas de requête dans le
journal. Et **ses huit filets, joués en `-count=1`, étaient verts** — l'appel,
la route, le masque, la cadence, les deux lignes de placement, les clés : tout
passait.

**La cause, mesurée.** `tools/assemble-ui` concatène `ui/src/js/NN-*.js` dans
l'ordre des numéros et en fait **un seul script**. `loadAll` est défini dans
`06-settings.js` et **appelé tout nu, au premier niveau**, ligne 19 735 du
généré ; `11-memory.js` commence ligne 20 601. Or un `let` de premier niveau
n'est initialisé qu'**à sa ligne** : le lire avant, c'est la **zone morte de
temporalité**, une `ReferenceError`. `loadSemantic` lisait `SEM_EN_COURS` dans
sa partie **synchrone**, avant son premier `await`. La fonction est `async` :
l'erreur devient un rejet, et `loadAll` enveloppe ses chargeurs dans
`Promise.allSettled`, qui **avale les rejets sans les montrer**. La carte
restait `display:none`, muette, et rien à l'écran ni dans un test ne le disait.

**La mesure, pas la déduction.** Rejouée en Node, avec la forme exacte du
généré : avec `let`, `loadSemantic` n'entrait **jamais** (0 entrée effective, la
carte cachée) ; avec `var`, **1 entrée** et la carte se montre. Bissection jouée
sur deux binaires, même dossier de données, même projet, même port moteur : la
variante qui ne lit rien en synchrone montre la carte, la version complète la
cache. Le correctif est relu dans le navigateur sur une URL neuve — le
navigateur ressert sa page en cache, l'observation initiale l'avait payé une
fois.

**Le remède tient par le mécanisme, pas par l'ordre des fichiers.** `var` est
hoisté et initialisé à `undefined` : la lecture réussit, la garde ne mord pas au
premier appel, le chargeur travaille. Déplacer les fichiers changerait les lignes
sans changer le risque ; c'est la **nature de la déclaration** qui ferme le trou.

**Le filet neuf nomme les deux lignes qui font le risque.** `TestLesVariablesLuesAuPremierAppelSontHoistables`
relit **le généré** (`ui/index.html`, ce qui est embarqué et servi), et non la
source : c'est l'assemblage qui crée l'ordre, un test sur la seule source ne
verrait pas le désordre. Il refuse tout `let`/`const` de premier niveau lu avant
le premier `await` de `loadSemantic`, et il exige que l'appel nu de `loadAll()`
soit toujours au premier niveau — sans lui la carte ne se chargerait plus qu'au
battement du minuteur. Son message cite **la ligne de l'amorce et celle de la
déclaration**. Contre-épreuve jouée : le `let` fautif remis, le filet rougit sur
les deux variables avec leurs lignes ; rétabli, le généré ressort au SHA-256
identique (`6B7C50EB…`).

**Ce que la leçon a de désagréable, écrit ici** : la carte est morte **une
demi-journée** avec ses huit filets joués tous verts, et son défaut est né d'une
tranche que ces mêmes filets avaient validée. Un filet qui vérifie
l'**existence** d'une
garde ne garde pas sa **position** ni sa **portée** — la leçon du 8/12 sur
l'ordre des lignes se rejouait, une couche plus bas.

## Les deux rouges, nommés

**Le rouge du CI** (`24ceaf4`, 1 fichier, +7 / −1) : `bbolt` sur un chemin
réseau. Le garde faisait `filepath.Clean` **puis** lisait les deux premiers
caractères. `//serveur/partage` devient `\\serveur\partage` sous Windows (donc
refusé) et `/serveur/partage` sous Linux (donc « local », donc accepté). **Le
garde jugeait la forme que l'OS préfère, pas ce que l'humain a écrit** ; le
test passait chez lui en mentant ailleurs. Les deux barres se lisent
désormais sur la chaîne brute.

**Le rouge Windows** (`5643a1d`, 5 fichiers, +187 / −2) : un dossier qu'on
déplace refuse de bouger. La cause est lue dans le dépôt — l'installeur du
moteur **sonde le moteur fraîchement extrait** (il le lance dans un processus
jetable) puis renomme le dossier qui le contient ; sous Windows, une handle
sur l'image du `.exe` survit à la mort du fils et rend le dossier
indéplaçable. Le CI ne pouvait pas le voir : il ne tourne que sur les deux
systèmes où un fichier ouvert n'empêche pas de renommer un dossier.
Réparation au geste : on retente, et on rend **tout de suite** ce que la
retentée ne répare pas — un droit, un disque plein, un chemin trop long — pour
ne pas manger le motif dans le dernier essai. Un filet ouvre vraiment une
poignée sur le `.exe` et joue les trois temps ; la contre-épreuve met le geste
d'avant en place et rougit. Un vrai trou trouvé au passage : le message
**français** d'une violation de partage n'était pas reconnu, donc la retentée
n'attendait pas sur la panne francophone de ce poste.

## Le magasin des jobs du cluster

`23aad15`, 2 fichiers, +836 : le Job Manager de la mission 03 rend son contrat
avant de dispatcher. Les neuf états et les neuf événements sont fermés, les
transitions interdites sont relues depuis les contrats, et l'événement annoncé
ne peut pas contredire l'état visé. **La relance se décide sur la nature du
travail, pas sur le nombre d'essais** : un travail à effets ou coûteux ne se
relance pas quand le résultat de la tentative est incertain, pour ne pas
rejouer un effet peut-être déjà produit. Plafonds d'office : idempotente 3,
effets 1, coûteuse 0. Le magasin bbolt garde les jobs, l'historique des
transitions et les exécutions, relus **dans l'ordre des dates**, pas dans
celui des clés.

**Cette brique n'est appelée par aucune route de production** : elle est posée
avant son câblage. Elle ne change rien à l'instance en service.

## Ce que l'on voit à l'écran

- **La carte « Mémoire sémantique »** affiche le statut de l'encodeur en
  pastille, au-dessus du nombre de pages (`8c70e32`). Le mot collé que
  montraient les captures n'était pas dans le texte : la mise en page en
  flexbox jette les espaces entre deux éléments. Un filet sur le texte seul
  serait resté vert sur le défaut — celui-ci joue la position.
- **Les trois titres du « Réseau des Aidros »** disent ce qu'ils règlent
  (`fe55d1a`) : « Paramètres généraux », « Paramètres de cet Aidros », « Aidros
  appariés ». Trois clés × sept langues, plus les textes de repli du gabarit.
  Un titre qui nomme un geste fait chercher le bouton de ce geste ailleurs.
- **Les deux lignes que le sélecteur « Encodage par » gouverne se lisent côte à
  côte** (`7f67423`) : « Cœurs CPU » est remonté auprès de « Périphérique GPU »,
  au-dessus de « Dimensions ». Ce n'est pas une question de goût : les deux ne
  montrent jamais la même chose, l'une en CPU, l'autre en GPU. Un réglage
  permanent les séparait du sélecteur qui les commande — en CPU l'écran lisait
  « Encodage par / Dimensions / Cœurs CPU », en GPU « Encodage par / Dimensions
  / Périphérique GPU ». **L'ordre n'était gardé par personne** : redescendre la
  ligne laisse verts les cinq filets d'à côté, un sixième juge désormais les
  positions, pas seulement les identifiants.
- **La carte est de retour, et sa place est gardée** (`fd19d13`) : la carte
  « Mémoire sémantique » réapparaît dans la barre latérale, là où elle était
  avant de mourir en silence. Voir « La carte muette » ci-dessus : le défaut
  était l'ordre des fichiers assemblés, pas la carte.
- **La page servie** pèse 1 629 490 octets, mesurés sur la réponse HTTP du
  binaire 2.0.1 (le fichier embarqué en fait 1 629 302 : le serveur ajoute
  188 octets à la réponse, les notes d'avant appelaient « page servie » la
  taille du fichier) ; l'interface parle 1 654 clés dans sept langues,
  **aucune clé ajoutée** par cette révision (52 clés sémantiques dans chacune
  des sept langues, relu par le filet).

## Filets

**Vingt-huit filets neufs sur la révision**, comptés par nom de fonction de test
entre `v2.0.0` et `v2.0.1` (les fichiers ajoutés, plus les tests ajoutés dans un
fichier déjà là) : **douze sur la mémoire sémantique** — quatre sur le juge de
couverture, cinq sur le veilleur, un sur la zone morte, deux sur la carte (la
pastille, la cadence) — **douze sur le magasin des jobs**, **trois sur le
renommage Windows**, **un sur l'ordre des lignes de placement**. ⚠ Le compte
d'avant disait « dix » : il datait d'avant la carte muette et n'avait pas été
relu. **Chaque note additionnait la précédente au lieu de recompter** — le même
défaut que les tailles, une séance plus tôt.

Les **contre-épreuves se comptent par tranche, pas par révision** : dix pour la
cadence de la carte, quatorze pour les deux briques sémantiques, une pour l'ordre
des lignes, une pour la zone morte. Chacune rouge POUR SON MOTIF, rétablie à
l'octet ; deux d'entre elles rendaient vert pour une ancre en deux occurrences
ou une ancre périmée après un renommage — le filet refuse de muer à l'aveugle,
l'ancre se re-ankète, la morsure se rejoue.

**Un filet vert ne prouve pas que l'écran marche** : la carte est morte une
demi-journée avec quinze de ses filets verts. Celui qui l'a trouvée ne vérifie
plus ce que vérifiaient les autres — il lit le **généré** et nomme des **lignes**
(l'amorce, la déclaration), parce que le défaut est une **position**, pas une
absence.

Le **routage est fileté, pas supposé** : sans l'appel du veilleur dans le
serveur, il est du code mort et ses filets restent verts. La garde l'a attrapé.

Deux filets d'autrui ont été **ré-ancrés, intention intacte, prise changée**
par le nouveau contrat : celui de l'anneau à moitié plein et celui de
l'édition externe (sa garantie se joue désormais sur le **contenu**, puisque
le mode n'est plus le même).

`gofmt` muet. `go vet` muet sous Windows **et** sous Linux. Suite complète
**144,028 s sous Windows** et **74,945 s sous Linux** dans l'image du CI
(`golang:1.25`), 0 échec, 0 panique. `staticcheck` appelé comme le CI
(`@latest`) : une seule alerte, préexistante et nommée.

## Ce que cette révision coûte et ce qu'elle ne promet pas

- **Le chemin complet du veilleur n'a pas été observé en action.** Ses juges,
  sa fiche anti-rebond, son balayage et son branchement sont joués par les
  filets. La mesure qui manque — écrire une page, attendre le calme, voir le
  job partir et finir complet — attend le binaire en service.
- **La couverture partielle est un choix, pas une dégradation masquée** : la
  note dit combien de pages le sens a classées. Personne ne lit plus « index
  complet » là où il manque une page.
- **Le rouge d'ordonnancement** que cette révision nommait n'est pas clos sur
  ses gardes voisins : `TestParallelConfigurationRebasesAfterMovingFolder` a
  passé 25 fois de suite après le correctif, d'autres gardes de la même classe
  (un test qui isole une variable d'environnement mais pas ce que les tests
  lancés avant lui laissent en base) restent nommés sans correctif.
