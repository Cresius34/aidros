# Aidros `2.0.1` — la mémoire sémantique se relit, et deux rouges ont trouvé leur cause

## Vue d'ensemble

**Onze commits au-dessus de `v2.0.0`**, 36 fichiers, **+2 423 / −346**, comptes
relus sur `v2.0.0..HEAD` au moment de publier. Trois d'entre eux ne sont pas du
code : les fiches de la 2.0.0, le millésime, l'archivage des notes. **Huit
commits font la révision**, et le code seul tient **31 fichiers,
+1 999 / −139** : 21 de production (+785 / −112), 10 de test.

Les deux titres de cette révision disent ce qu'elle répare :

- **La mémoire sémantique refusait de servir un index qu'elle avait presque
  tout classé.** Elle rendait ses mots, affichait « index complet », et
  re-lançait une marche complète à chaque recherche. Deux briques y
  changent le contrat : la recherche **accepte un partiel et nomme sa
  couverture**, et un **veilleur** relance l'indexation quand le poste est au
  calme. C'est la fonction qui a le plus bougé, et c'est celle qui se voit.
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
- **La page servie** pèse 1 629 155 octets, mesurés sur la réponse HTTP du
  binaire 2.0.1 (le fichier embarqué en fait 1 628 967 : le serveur ajoute
  188 octets à la réponse, les notes d'avant appelaient « page servie » la
  taille du fichier) ; l'interface parle 1 654 clés dans sept langues,
  aucune clé ajoutée par cette tranche.

## Filets

**Neuf filets neufs sur la mémoire sémantique** (quatre sur le juge de
couverture, cinq sur le veilleur), **trente et une contre-épreuves** rouges
puis rétablies à l'octet sur l'ensemble de la révision, dont une qui rendait
vert pour un motif sans rapport (une ancre en deux occurrences) et deux qui ne
rougissaient pas parce que leur ancre était périmée après un renommage : le
filet refuse de muer à l'aveugle, l'ancre se re-ankète, la morsure se rejoue.

Le **routage est fileté, pas supposé** : sans l'appel du veilleur dans le
serveur, il est du code mort et ses filets restent verts. La garde l'a attrapé.

Deux filets d'autrui ont été **ré-ancrés, intention intacte, prise changée**
par le nouveau contrat : celui de l'anneau à moitié plein et celui de
l'édition externe (sa garantie se joue désormais sur le **contenu**, puisque
le mode n'est plus le même).

`gofmt` muet. `go vet` muet sous Windows **et** sous Linux. Suite complète
**164,555 s sous Windows** et **76,179 s sous Linux** dans l'image du CI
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
