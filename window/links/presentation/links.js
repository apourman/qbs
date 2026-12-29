// Runs before the scripts of each page in the window. It keeps the links of qbs's page to
// qbs in the window, and hands those to another site to the program, which opens them in
// the user's browser.
(() => {
  const own = self.origin === location.origin; // a file of the user's own has another
  // Such a file, or a line such as "not found", has no way back, and the window has no bar with one.
  if (self === top && history.length > 1 && !(own && document.contentType === 'text/html')) addEventListener('DOMContentLoaded', () => {
    const make = (name, ...inside) => { const made = document.createElementNS('http://www.w3.org/1999/xhtml', name); made.append(...inside); return made; };
    const back = make('button', '← Back');
    back.onclick = () => history.back();
    back.style = 'position:fixed; top:52px; right:16px; padding:6px 12px; font:14px system-ui';
    const root = document.documentElement;
    if (document.body) document.body.append(back);
    else { root.replaceWith(make('html')); document.documentElement.append(make('body', root, back)); } // a drawing
  });
  if (!own) return; // it gets no say
  const hand = async to => {
    const says = await (await fetch('http://wails.localhost/', { method: 'POST', body: to })).text();
    if (says) alert(`${says}\n\n${to}`);
  };
  const leaves = to => {
    let at;
    try { at = new URL(to, document.baseURI); } catch { hand(String(to)); return true; }
    if (at.origin === location.origin) return false;
    hand(at.href.replace(/%(?![0-9a-f]{2})/gi, '%25')); // Windows opens no address with a stray %
    return true;
  };
  for (const kind of ['click', 'auxclick']) addEventListener(kind, e => {
    const a = e.button < 2 && e.target.closest?.('a[href]');
    if (!a) return;
    if (leaves(a.href)) e.preventDefault();
    else if (!a.pathname.endsWith('.html')) a.target = ''; // an artifact page keeps its own window
  }, true);
  const open = window.open;
  window.open = (to, ...rest) => leaves(to) ? null : open.call(window, to, ...rest);
  // A script or a form that leads away. What a form sends as its body no browser could be handed.
  navigation.addEventListener('navigate', e => {
    if (e.cancelable && !e.formData && leaves(e.destination.url)) e.preventDefault();
  });
})();
