var LANG_NAMES = {
	en: 'English', fr: 'Français', es: 'Español', de: 'Deutsch', it: 'Italiano', nl: 'Nederlands', pt: 'Português'
};

function currentLang() {
	try {
		var l = localStorage.getItem('aidros-lang');
		if (l && LANG_NAMES[l] && I18N[l]) return l;
	} catch (e) {}
	return 'en';
}

function t(key) {
	var lang = currentLang();
	var dict = I18N[lang];
	if (dict && Object.prototype.hasOwnProperty.call(dict, key)) return dict[key];
	if (I18N.fr && Object.prototype.hasOwnProperty.call(I18N.fr, key)) return I18N.fr[key];
	return key;
}

function applyI18n(root) {
	root = root || document;
	var nodes = root.querySelectorAll('[data-i18n]');
	for (var i = 0; i < nodes.length; i++) {
		var el = nodes[i];
		var key = el.getAttribute('data-i18n');
		var val = t(key);
		var attr = el.getAttribute('data-i18n-attr');
		if (attr) {
			el.setAttribute(attr, val);
		} else if (el.hasAttribute('data-i18n-html')) {
			el.innerHTML = val;
		} else {
			el.textContent = val;
		}
	}
	try { document.documentElement.setAttribute('lang', currentLang()); } catch (e) {}
}

function setLang(lang) {
	if (!I18N[lang]) return;
	try { localStorage.setItem('aidros-lang', lang); } catch (e) {}
	applyI18n();
	if (typeof savePrefs === 'function') savePrefs();
	if (typeof loadAll === 'function') loadAll();
	if (typeof setProjectBtnName === 'function' && typeof PROJECTS !== 'undefined'
		&& typeof ACTIVE_PROJECT !== 'undefined') {
		var act = (PROJECTS || []).find(function (p) { return p.slug === ACTIVE_PROJECT; });
		if (typeof projLabel === 'function') setProjectBtnName(projLabel(act));
	}
	if (typeof histHeadLabel === 'function') histHeadLabel();
	if (typeof refreshProjMenu === 'function') refreshProjMenu();
}

document.addEventListener('DOMContentLoaded', function () {
	var sel = document.getElementById('lang-select');
	if (sel) {
		for (var code in LANG_NAMES) {
			if (!Object.prototype.hasOwnProperty.call(LANG_NAMES, code)) continue;
			var opt = document.createElement('option');
			opt.value = code;
			opt.textContent = LANG_NAMES[code];
			sel.appendChild(opt);
		}
		sel.value = currentLang();
	}
	applyI18n();
});
function tf(key, fr){ const v = t(key); return v === key ? fr : v; }

function tp(key) {
	var v = t(key);
	for (var i = 1; i < arguments.length; i++) {
		v = v.split('{' + (i - 1) + '}').join(String(arguments[i] == null ? '' : arguments[i]));
	}
	return v;
}
