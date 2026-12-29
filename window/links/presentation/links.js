// Runs before the scripts of each page in the window. It keeps the links of qbs's page to
// qbs in the window, and hands those to another site to the program, which opens them in
// the user's browser.
(() => {
  // A file of the user's own has an origin of its own, and gets no say. It has no way back
  // either, and the window has no bar with one.
  if (self.origin !== location.origin) {
    if (self === top && history.length > 1) addEventListener('DOMContentLoaded', () => {
      const back = Object.assign(document.createElement('button'), { textContent: '← Back', onclick: () => history.back() });
      back.style = 'position:fixed; top:12px; right:16px; padding:6px 12px; font:14px system-ui';
      document.body.append(back);
    });
    return;
  }
  const hand = async to => {
    const says = await (await fetch('http://wails.localhost/', { method: 'POST', body: to })).text();
    if (says) alert(`${says}\n\n${to}`);
  };
  const leaves = to => {
    let at;
    try { at = new URL(to, document.baseURI); } catch { hand(String(to)); return true; }
    if (at.origin === location.origin) return false;
    hand(at.href);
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
