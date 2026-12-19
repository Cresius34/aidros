var TAB_MOBIUS_URL = '/orchestrateur';
var TAB_MEMOIRE_URL = '/semantic-memory';
var tabActif = 'chat';
var tabUrlCourante = TAB_MOBIUS_URL;
var tabCalquePret = false;
var tabCalqueInterdit = false;

function setTabsVisible() {
	var barre = document.getElementById('tabs');
	if (!barre) return;
	if (barre.hidden) barre.hidden = false;
	updateTabButtons();
}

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
	etre(mobius, dansCalque && tabUrlCourante === TAB_MOBIUS_URL);
	var rel = document.getElementById('tab-reload');
	var pop = document.getElementById('tab-pop');
	if (rel && rel.hidden !== !dansCalque) rel.hidden = !dansCalque;
	if (pop && pop.hidden !== !dansCalque) pop.hidden = !dansCalque;
}

var tabEnCadreRelu = {};

async function tabEnCadrePermis(url) {
	if (Object.prototype.hasOwnProperty.call(tabEnCadreRelu, url)) return tabEnCadreRelu[url];
	var permis = true;
	try {
		var ctrl = new AbortController();
		var delai = setTimeout(function () { try { ctrl.abort(); } catch (e) {} }, 4000);
		var res = await fetch(url, { method: 'HEAD', cache: 'no-store', signal: ctrl.signal });
		clearTimeout(delai);
		if (res.status === 405 || res.status === 501) {
		} else if (res.status >= 400) {
			permis = false;
		}
		var xfo = (res.headers.get('x-frame-options') || '').trim().toUpperCase();
		if (xfo && xfo !== 'SAMEORIGIN') permis = false;
		var csp = res.headers.get('content-security-policy') || '';
		if (permis && /frame-ancestors/i.test(csp)) {
			var clause = csp.split(/;\s*/).filter(function (c) { return /^frame-ancestors/i.test(c.trim()); })[0] || '';
			permis = /'self'|~\/|\bhttps?:\/\/|file:|\*/i.test(clause.replace(/frame-ancestors/i, ''));
		}
	} catch (e) {
		permis = true;
	}
	tabEnCadreRelu[url] = permis;
	return permis;
}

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
	cadre.setAttribute('data-charge', url);
	cadre.title = url === TAB_MOBIUS_URL ? 'Orchestrateur Mobius' : 'Mémoire sémantique';
	cadre.src = url;
}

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

function reloadTab() {
	var cadre = cadreDuCalque();
	if (!cadre) return;
	tabCalquePret = false;
	cadre.removeAttribute('data-charge');
	cadre.src = 'about:blank';
	setTimeout(function () { tabInstaller(tabUrlCourante); }, 60);
}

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

function tabRaccourcis(ev) {
	if (!ev.altKey || ev.ctrlKey || ev.metaKey || ev.shiftKey) return;
	if (ev.key === '1') { ev.preventDefault(); goTab('chat'); }
	else if (ev.key === '2') { ev.preventDefault(); goTab('mobius'); }
}

function initOnglets() {
	tabVeilleLeLien();
	document.addEventListener('keydown', tabRaccourcis);
}

if (document.readyState === 'loading') {
	document.addEventListener('DOMContentLoaded', initOnglets);
} else {
	initOnglets();
}

initialiserLePontDuCalque();
