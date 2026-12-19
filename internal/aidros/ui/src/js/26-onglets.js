// 26-onglets.js — la barre d'onglets : Conversation / Orchestrateur Mobius.
//
// L'ordre de l'humain (23/11) : « une barre horizontale qui fasse office d'onglet
// pour basculer d'une interface à l'autre SANS OUVRIR DE NOUVELLE PAGE du
// navigateur ». Le lien de la mémoire sémantique portait `target="_blank"` : chaque
// clic ouvrait un onglet de navigateur, et au deuxième on se retrouvait avec deux
// Aidros ouverts, l'un à jour de la clé d'accès, l'autre pas.
//
// L'ordre du 17/12 : l'orchestrateur prend LA PLACE de « Mémoire sémantique »
// dans cette barre, sous le nom d'« Orchestrateur Mobius ». La mémoire ne disparaît
// pas : son lien du menu latéral ouvre la MÊME page dans le MÊME calque, sans
// fenêtre du navigateur. Le calque n'est donc plus « le calque de la mémoire »,
// c'est un calque de PAGE SATELLITE, et l'URL qu'il montre est un paramètre.
//
// ⚠️ CE QUE LE MOT « ONGLET » NE VEUT PAS DIRE ICI. Ces boutons ne basculent pas
// deux <div> qu'on montre et cache : la page affichée est une AUTRE PAGE, servie par
// une autre route (`/orchestrateur`, `/semantic-memory`), avec son propre <style>
// qui redéfinit body, h1 et button, et ses propres fonctions GLOBALES — la page de
// mémoire définit `load`, `api`, `search`, `saveConfig`, `pickers` ; l'orchestrateur
// définit `api`, `tr`, `dessinerScene`, `etat`. Les recopier dans cette page, c'est
// les faire se marcher dessus, et repeindre le fil avec le CSS de l'autre. L'iframe
// est ce qui garde la séparation SANS dupliquer le code : la page servie reste la
// seule copie, ici comme ailleurs. C'est aussi pour ça qu'UN SEUL calque suffit à
// deux pages : la frontière est l'iframe, pas le nombre de calques.
//
// ⚠️ L'IFRAME NE SE DÉCIDE PAS TOUJOURS. Le voile de repli ci-dessous n'est pas un
// ornement : une iframe refuse de se peindre si la réponse nommée porte
// `X-Frame-Options` ou une CSP `frame-ancestors` qui l'interdit, et ce refus est
// SILENCIEUX — aucune erreur, aucun événement, un rectangle vide. Un calque vide a
// l'air d'un bug de l'app, pas d'une règle du serveur. Alors on relit les en-têtes
// AVANT de poser l'iframe, et ce qu'on apprend là décide du calque ou de la fenêtre.

var TAB_MOBIUS_URL = '/orchestrateur';
var TAB_MEMOIRE_URL = '/semantic-memory';
var tabActif = 'chat';
var tabUrlCourante = TAB_MOBIUS_URL; // la page que le calque montre, ou doit montrer
var tabCalquePret = false;    // l'iframe est posée et acceptée par le serveur
var tabCalqueInterdit = false; // le serveur refuse d'être encadré : on l'a mesuré

// setTabsVisible : la barre ne se montre que si elle a quelque chose à offrir.
//
// Jusqu'au 17/12 sa source était l'EXISTENCE de la mémoire : le lien de `#mem-block`
// dans le DOM, ou `config.enabled` lu dans `/api/embeddings`. Un seul onglet, c'était
// un bouton mort offert à l'humain sur un poste sans mémoire.
//
// Depuis, l'onglet est Mobius, et Mobius ne se verrouille pas avec la mémoire : sa
// route est enregistrée au même titre que `/semantic-memory`. Garder la condition
// d'avant aurait fait pire qu'inutile : sur un poste sans mémoire, AUCUNE barre, donc
// plus aucun moyen d'atteindre l'orchestrateur depuis l'app. La barre est donc là
// dès qu'une conversation existe. Le lien de la mémoire reste écouté (tabVeilleLeLien)
// pour une autre raison : il n'arrive dans le DOM qu'avec la modale Mémoire.
function setTabsVisible() {
	var barre = document.getElementById('tabs');
	if (!barre) return;
	if (barre.hidden) barre.hidden = false;
	updateTabButtons();
}

// goTab est le seul chemin qui change l'onglet affiché. Appelé par les deux
// boutons, par le lien de la modale Mémoire, et par les raccourcis clavier.
function goTab(onglet) {
	if (onglet === 'mobius') {
		ouvrirCalque(TAB_MOBIUS_URL);
	} else if (onglet === 'memoire') {
		ouvrirCalque(TAB_MEMOIRE_URL);
	} else {
		closeTab();
	}
	updateTabButtons();
}

function updateTabButtons() {
	var chat = document.getElementById('tab-chat');
	var mobius = document.getElementById('tab-mobius');
	var etre = function (el, actif) {
		if (!el) return;
		if (el.classList.contains('is-on') !== actif) el.classList.toggle('is-on', actif);
		var courant = actif ? 'page' : 'false';
		if (el.getAttribute('aria-current') !== courant) el.setAttribute('aria-current', courant);
	};
	var dansCalque = tabActif === 'calque';
	etre(chat, !dansCalque);
	// Le bouton de la barre ne s'allume que pour SA page : la mémoire ouverte dans
	// le calque ne doit pas se faire passer pour Mobius.
	etre(mobius, dansCalque && tabUrlCourante === TAB_MOBIUS_URL);
	// Recharger et « ouvrir ailleurs » ne se conçoivent que sur un calque.
	var rel = document.getElementById('tab-reload');
	var pop = document.getElementById('tab-pop');
	if (rel && rel.hidden !== !dansCalque) rel.hidden = !dansCalque;
	if (pop && pop.hidden !== !dansCalque) pop.hidden = !dansCalque;
}

// tabEnCadreRelu : ce que le serveur permet, lu dans ses en-têtes. Résolu UNE fois
// PAR URL et gardé — c'est une question au serveur, pas un état qui change seul.
// La clé est l'URL parce que deux pages satellites n'ont aucune raison de partager
// un avis : une route peut être protégée là où l'autre ne l'est pas.
var tabEnCadreRelu = {};

async function tabEnCadrePermis(url) {
	if (Object.prototype.hasOwnProperty.call(tabEnCadreRelu, url)) return tabEnCadreRelu[url];
	var permis = true;
	try {
		var ctrl = new AbortController();
		var delai = setTimeout(function () { try { ctrl.abort(); } catch (e) {} }, 4000);
		var res = await fetch(url, { method: 'HEAD', cache: 'no-store', signal: ctrl.signal });
		clearTimeout(delai);
		// ⚠️ Le CODE, pas seulement les en-tetes. Defaut trouve en montant
		// l'eprouvette : l'iframe pointait une route que le petit serveur ne
		// connait pas — reponse 404, aucun X-Frame-Options, donc la regle disait
		// « permis », l'iframe se chargeait sur la page d'erreur, son onload se
		// declenchait, et l'humain voyait un `404: Not Found` tout nu dans un
		// calque que l'app croyait READY. Un calque qui affiche une erreur et que
		// le code tient pour reussi est le pire des deux : le repli, lui, aurait
		// propose la fenetre du navigateur.
		//
		// 405 (et 501) EXCEPTES : c'est la METHODE qui plait pas au serveur, pas
		// la page. Refuser la, ce serait condamner l'onglet sur un serveur qui
		// sert tres bien la page en GET.
		if (res.status === 405 || res.status === 501) {
			// on ignore le statut, on ne regarde que les en-tetes
		} else if (res.status >= 400) {
			permis = false;
		}
		var xfo = (res.headers.get('x-frame-options') || '').trim().toUpperCase();
		// Règle FERMÉE, et dans le sens prudent : on n'accepte que SAMEORIGIN, et
		// on refuse tout le reste — DENY, ALLOW-FROM, et surtout une valeur qu'on
		// ne connaît pas. Ma première version cherchait « ALLOW-FORM » : j'avais
		// écrit FORM au lieu de FROM, et le garde passait sur la valeur réelle du
		// serveur en la croyant inconnue. C'est la sonde qui l'a trouvée, pas la
		// lecture. Enumérer des mots, c'est s'exposer à ce genre de faute ;
		// n'admettre qu'une seule valeur, non.
		if (xfo && xfo !== 'SAMEORIGIN') permis = false;
		// CSP : on ne cherche que `frame-ancestors`, et on ne l'interprète pas
		// clause par clause. Une CSP qui en nomme un est une intention de
		// l'auteur ; sans certitude lisible, on ne pose pas un calque vide.
		var csp = res.headers.get('content-security-policy') || '';
		if (permis && /frame-ancestors/i.test(csp)) {
			var clause = csp.split(/;\s*/).filter(function (c) { return /^frame-ancestors/i.test(c.trim()); })[0] || '';
			permis = /'self'|~\/|\bhttps?:\/\/|file:|\*/i.test(clause.replace(/frame-ancestors/i, ''));
		}
	} catch (e) {
		// Un échec de lecture n'est pas une interdiction : le HEAD peut échouer
		// (méthode non permise, réseau court) là où l'iframe irait très bien.
		// On tente, et le voile de repli reste sous l'iframe pour l'échec réel.
		permis = true;
	}
	tabEnCadreRelu[url] = permis;
	return permis;
}

// ouvrirCalque montre la page satellite demandée. `tabUrlCourante` se pose AVANT
// toute sortie : si le serveur refuse l'encadrement, le bouton « ouvrir ailleurs »
// du repli doit proposer LA page que l'humain demandait, pas celle du clic d'avant.
async function ouvrirCalque(url) {
	tabActif = 'calque';
	tabUrlCourante = url;
	var calque = document.getElementById('satellite-tab');
	var repli = document.getElementById('mem-tab-off');
	if (calque) calque.hidden = false;
	if (repli) repli.hidden = true;
	if (tabCalquePret && cadreDuCalque() && cadreDuCalque().getAttribute('data-charge') === url) return;
	if (!(await tabEnCadrePermis(url))) {
		tabCalqueInterdit = true;
		tabCalquePret = false;
		if (repli) repli.hidden = false;
		var cadre = cadreDuCalque();
		if (cadre) {
			cadre.onload = null;
			cadre.onerror = null;
			cadre.src = 'about:blank';
		}
		return;
	}
	tabInstaller(url);
}

function cadreDuCalque() {
	return document.getElementById('satellite-frame');
}

// tabInstaller pose l'iframe et sa charge. La charge ne se fait qu'ici, jamais à
// l'ouverture de la barre : la page de mémoire appelle /api/embeddings et relance
// un sondage de deux secondes (son `setInterval(load, 2000)`), plus les sélecteurs
// de chemins ; l'orchestrateur interroge son registre de nœuds et la liste des
// trames. Les charger d'office, ce serait payer un aller-retour par ouverture
// d'Aidros, y compris pour l'humain qui ne regarde jamais cette page.
//
// ⚠️ Le DELAI de garde ci-dessous n'est pas un ornement de plus : le refus d'un
// `X-Frame-Options` est SILENCIEUX. Ni `onload`, ni `onerror`, ni exception — le
// cadre reste vide. J'ai bien lu les en-têtes avant de poser l'iframe, mais un
// en-tête peut n'être posé que sur la réponse de la page (le HEAD peut suivre une
// autre route, un autre middleware). Sans ce delai, un tel refus laisserait un
// rectangle vide sans issue ; avec, l'humain voit le bouton qui l'en sort.
// 8 s : la page de mémoire charge 1,11 Mo d'interface avant d'appeler son API, sur
// une machine chargée ce n'est pas instantané, et un faux repli serait pire que le
// vide qu'il remplace.
var tabGardeDelaiMs = 8000;
var tabGarde = null;

function tabInstaller(url) {
	var cadre = cadreDuCalque();
	var repli = document.getElementById('mem-tab-off');
	if (!cadre) return;
	cadre.onload = function () {
		tabCalquePret = true;
		tabCalqueInterdit = false;
		if (tabGarde) { clearTimeout(tabGarde); tabGarde = null; }
		if (repli) repli.hidden = true;
	};
	cadre.onerror = function () {
		if (repli) repli.hidden = false;
	};
	if (tabGarde) clearTimeout(tabGarde);
	tabGarde = setTimeout(function () {
		tabGarde = null;
		if (!tabCalquePret && repli) repli.hidden = false;
	}, tabGardeDelaiMs);
	// `data-charge` n'est pas un ornement : ouvrirCalque doit pouvoir dire si le
	// cadre montre DÉJÀ l'URL demandée. Sans ça, ressortir de la conversation pour
	// revenir à Mobius rechargerait la page et perdrait le canevas en cours.
	cadre.setAttribute('data-charge', url);
	cadre.title = url === TAB_MOBIUS_URL ? 'Orchestrateur Mobius' : 'Mémoire sémantique';
	cadre.src = url;
}

// closeTab rend la main ET décharge l'iframe.
//
// ⚠️ `hidden = true` seul ne rend RIEN. Le calque est caché à l'œil, l'iframe est
// toujours dans le DOM : son document vit, ses promesses aussi, et surtout sa
// minuterie. Relue à l'instant, la page encadrée (`/semantic-memory`, 12 944 o)
// porte `setInterval(load, 2000)` et AUCUN garde `visibilitychange` — mesuré :
// 0 occurrence. Un `setInterval` dans l'iframe d'un onglet VISIBLE n'est pas
// bridé par le navigateur. Résultat : une seule ouverture de l'onglet = un
// sondeur de 2 secondes à perpétuité, fetch derrière fetch, jusqu'à la fermeture
// de l'onglet du navigateur. Sur une machine à 1-4 Go libres, chaque battement
// re-faute des pages : ça ne consomme pas des giga-octets, ça empêche de dormir.
// C'est le défaut que Julien a nommé d'abord, en demandant des onglets « sans
// ouvrir de nouvelle fenêtre ni d'instance en dehors ».
//
// ⚠️ `about:blank` est le geste, pas le retrait de l'élément. Naviguer l'iframe
// détruit son document, sa fenêtre globale et donc sa minuterie ; l'élément vide
// ne pèse rien. RETIRER l'élément aurait été un piège : `tabInstaller()` fait
// `getElementById('satellite-frame')` et `return` s'il est absent — il aurait
// fallu le recréer, et un oubli ici ouvrait un calque vide. `reloadTab` (au bas de
// ce fichier) fait déjà exactement ce déchargement, pour la même raison.
//
// ⚠️ `tabCalquePret` TOMBE À FAUX, il faut le remettre à faux ici. Sans ça,
// `ouvrirCalque()` retombe sur son `if (tabCalquePret …) return` et rouvre un
// calque que le code tient pour prêt alors qu'il vient d'être vidé — le pire des
// deux. `tabEnCadreRelu`, lui, est GARDÉ : c'est une question au serveur, pas un
// état qui change tout seul (voir son commentaire plus haut).
//
// ⚠️ Le `onload` posé par `tabInstaller` se déclenche AUSSI sur `about:blank` :
// il écrirait `tabCalquePret = true` sur la décharge, et effacerait juste après
// la remise à faux du paragraphe ci-dessus. D'où les deux handlers coupés
// AVANT de changer la source.
function closeTab() {
	tabActif = 'chat';
	var calque = document.getElementById('satellite-tab');
	if (calque) calque.hidden = true;
	tabCalquePret = false;
	var cadre = cadreDuCalque();
	if (cadre) {
		cadre.onload = null;
		cadre.onerror = null;
		cadre.removeAttribute('data-charge');
		cadre.src = 'about:blank';
	}
}

// reloadTab rejoue la charge du calque. ⚠ On ne remet PAS la même valeur : poser
// `cadre.src = cadre.src` est tenu pour une source INCHANGÉE par le navigateur, qui
// ne recharge rien du tout. D'où about:blank d'abord, qui est bien un changement.
function reloadTab() {
	var cadre = cadreDuCalque();
	if (!cadre) return;
	tabCalquePret = false;
	cadre.removeAttribute('data-charge');
	cadre.src = 'about:blank';
	setTimeout(function () { tabInstaller(tabUrlCourante); }, 60);
}

// popTab : la sortie de secours, et le chemin d'origine.
function popTab() {
	window.open(tabUrlCourante, '_blank', 'noopener');
}

function ouvrirLaPorteDesPresets() {
	var cadre = cadreDuCalque();
	if (cadre && cadre.parentElement) cadre.parentElement.hidden = true;
	updateTabButtons();
	var section = document.getElementById('presets-details');
	if (section) section.open = true;
	if (typeof addPreset === 'function') {
		addPreset();
		return true;
	}
	if (section && section.querySelector('.preset-add')) {
		section.querySelector('.preset-add').click();
		return true;
	}
	return false;
}

function initialiserLePontDuCalque() {
	window.addEventListener('message', function (ev) {
		if (ev.origin !== window.location.origin) return;
		if (!ev.data || ev.data.aide !== 'mobius') return;
		if (ev.data.geste !== 'presets') return;
		ouvrirLaPorteDesPresets();
	});
}

// Le lien de la modale Mémoire devient un bouton d'onglet.
//
// ⚠ On ne REMPLACE PAS le lien, on lui prend son clic : le HTML de la modale reste
// la source de la vérité sur « est-ce que la mémoire sémantique existe pour ce
// projet », et un seul endroit du gabarit en parle. Ne pas dupliquer le libellé,
// c'est ne pas avoir à le maintenir deux fois.
//
// ⚠️ `href` RESTE, `target` S'EN VA. Le lien garde son adresse : un clic du milieu
// ou Ctrl+clic ouvre toujours une vraie fenêtre du navigateur, ce que l'humain
// attend d'un lien, et le clic normal va au calque. Un `href="javascript:void(0)"`
// aurait volé ce geste et rendu l'élément méconnaissable pour un lecteur d'écran.
//
// ⚠️ `target="_blank"` DOIT PARTIR, sinon le preventDefault ne sert à rien sur les
// autres chemins (clic du milieu, « ouvrir dans un nouvel onglet » du menu). Le
// `rel="noopener"` d'origine est inutile une fois le target parti — il ne protège
// plus rien, il n'y a plus de fenêtre liée.
function tabRaccorderLeLien() {
	var lien = document.querySelector('#mem-block a[href="/semantic-memory"]');
	if (!lien || lien.dataset.onglet === '1') return;
	lien.dataset.onglet = '1';
	lien.removeAttribute('target');
	lien.addEventListener('click', function (ev) {
		if (ev.ctrlKey || ev.metaKey || ev.shiftKey || ev.button !== 0) return;
		ev.preventDefault();
		goTab('memoire');
	});
}

// tabVeilleLeLien : le lien n'est pas là au premier tour de script. #mem-block vit
// dans une modale, et les groupes `gated-group` sont masqués/rendus par
// 05-status.js selon l'état de la mémoire. On regarde donc le DOM, une fois, sans
// en faire une boucle : MutationObserver ne sonde pas, il est prévenu.
var tabObserveur = null;

function tabVeilleLeLien() {
	if (typeof MutationObserver === 'undefined') {
		setTabsVisible();
		return;
	}
	if (tabObserveur) return;
	tabObserveur = new MutationObserver(function () {
		var lien = document.querySelector('#mem-block a[href="/semantic-memory"]');
		if (lien && lien.dataset.onglet !== '1') tabRaccorderLeLien();
	});
	tabObserveur.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['class', 'hidden'] });
	tabRaccorderLeLien();
	setTabsVisible();
}

// Raccourcis clavier : Alt+1 la conversation, Alt+2 l'orchestrateur. ⚠ Alt et non
// Ctrl/Command : sur macOS, Command+1…9 sont pris par les onglets du NAVIGATEUR
// (Ctrl sur Windows/Chrome, même effet). Un raccourci qui lutte contre le
// navigateur n'est jamais tenu par l'humain. Alt est libre ici, et Alt+1/2 sont
// dans le registre des touches qu'aucun champ de saisie n'utilise.
function tabRaccourcis(ev) {
	if (!ev.altKey || ev.ctrlKey || ev.metaKey || ev.shiftKey) return;
	if (ev.key === '1') { ev.preventDefault(); goTab('chat'); }
	else if (ev.key === '2') { ev.preventDefault(); goTab('mobius'); }
}

function initOnglets() {
	tabVeilleLeLien();
	document.addEventListener('keydown', tabRaccourcis);
	// La langue peut changer sans recharger (setLang réapplique applyI18n) : les
	// libellés des onglets portent data-i18n, donc applyI18n les relit seul.
}

if (document.readyState === 'loading') {
	document.addEventListener('DOMContentLoaded', initOnglets);
} else {
	initOnglets();
}

initialiserLePontDuCalque();
