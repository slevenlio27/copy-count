// Traducción del panel. El idioma base es el español (los textos del HTML y del JS);
// cada archivo lang/XX.json asigna a cada texto en español su traducción. Los textos con
// variables llevan {} (p. ej. "Terminó: {} encontradas"). Un texto sin traducción se muestra en español.
// Para añadir un idioma: crea lang/XX.json, agrégalo a LANGS y a la lista de idiomas de i18n_test.go.
(function () {
  const LANGS = { es: 'Español', en: 'English', pt: 'Português', fr: 'Français' };
  const KEY = 'cc-lang';
  const esc = s => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  let lang = 'es', dict = new Map(), pats = [];
  const origText = new WeakMap(), lastText = new WeakMap(), origAttr = new WeakMap();
  const ATTRS = ['placeholder', 'aria-label', 'title'];
  let obs = null;

  function detect() {
    try { const s = localStorage.getItem(KEY); if (s && LANGS[s]) return s; } catch (e) {}
    for (const l of navigator.languages || [navigator.language || 'es']) {
      const p = String(l).toLowerCase().split('-')[0];
      if (LANGS[p]) return p;
    }
    return 'es';
  }

  function tr(s) {
    if (lang === 'es') return s;
    const m = s.match(/^(\s*)([\s\S]*?)(\s*)$/);
    const core = m[2];
    if (!core) return s;
    let out = dict.get(core);
    if (out === undefined) {
      for (const [re, to] of pats) {
        const r = core.match(re);
        if (r) { let i = 0; out = to.replace(/\{\}/g, () => r[++i] === undefined ? '' : tr(r[i])); break; }
      }
    }
    return out === undefined ? s : m[1] + out + m[3];
  }

  function doText(n) {
    const v = n.data;
    if (lastText.get(n) !== v) origText.set(n, v); // texto nuevo (no escrito por nosotros)
    const o = origText.get(n);
    const t = tr(o);
    if (t !== v) { n.data = t; }
    lastText.set(n, t);
  }
  function doAttrs(el) {
    for (const a of ATTRS) {
      if (!el.hasAttribute || !el.hasAttribute(a)) continue;
      let o = origAttr.get(el); if (!o) { o = {}; origAttr.set(el, o); }
      const cur = el.getAttribute(a);
      if (o[a] === undefined || o['t' + a] !== cur) o[a] = cur; // valor nuevo
      const t = tr(o[a]);
      o['t' + a] = t;
      if (t !== cur) el.setAttribute(a, t);
    }
  }
  const skip = el => el && (el.tagName === 'SCRIPT' || el.tagName === 'STYLE');
  const skipTxt = el => el && (el.tagName === 'SCRIPT' || el.tagName === 'STYLE' || el.tagName === 'TEXTAREA');
  function walk(root) {
    if (root.nodeType === 3) { if (!skipTxt(root.parentNode)) doText(root); return; }
    if (root.nodeType !== 1 || skip(root)) return;
    doAttrs(root);
    const tw = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
    let n;
    while ((n = tw.nextNode())) {
      if (n.nodeType === 3) { if (!skipTxt(n.parentNode)) doText(n); } else if (!skip(n)) doAttrs(n);
    }
  }
  function start() {
    if (obs) obs.disconnect();
    document.documentElement.lang = lang;
    walk(document.body);
    document.title = tr('Copy Count');
    obs = obs || new MutationObserver(ms => {
      for (const m of ms) {
        if (m.type === 'childList') m.addedNodes.forEach(walk);
        else if (m.type === 'characterData') { if (!skipTxt(m.target.parentNode)) doText(m.target); }
        else if (m.type === 'attributes') doAttrs(m.target);
      }
    });
    obs.observe(document.body, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ATTRS });
  }

  async function setLang(l, save) {
    if (!LANGS[l]) l = 'es';
    dict = new Map(); pats = [];
    if (l !== 'es') {
      try {
        const j = await (await fetch('/lang/' + l + '.json')).json();
        for (const [k, v] of Object.entries(j)) {
          if (!v) continue;
          if (k.includes('{}')) pats.push([new RegExp('^' + k.split('{}').map(esc).join('(.*?)') + '$'), v]);
          else dict.set(k, v);
        }
      } catch (e) { l = 'es'; }
    }
    lang = l;
    if (save) { try { localStorage.setItem(KEY, l); } catch (e) {} }
    if (obs) obs.disconnect();
    start();
    const sel = document.getElementById('lang'); if (sel) sel.value = l;
    window.dispatchEvent(new Event('langchange'));
  }

  window.I18N = {
    LANGS, tr, setLang,
    get lang() { return lang; },
    get locale() { return lang; },
  };
  window.t = tr;
  window.addEventListener('DOMContentLoaded', () => {
    const sel = document.getElementById('lang');
    if (sel) {
      sel.innerHTML = Object.entries(LANGS).map(([k, v]) => `<option value="${k}">${v}</option>`).join('');
      sel.onchange = () => setLang(sel.value, true);
    }
    setLang(detect(), false);
  });
})();
