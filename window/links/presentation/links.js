// Runs before the scripts of each page in the window, and hands the links of qbs's page
// that lead to another site to the window, which opens them in the user's browser.
(() => {
  // A page among the user's own files has an origin of its own, and gets no say.
  if (self.origin !== location.origin) return;
  const send = chrome.webview.postMessage.bind(chrome.webview);
  const leaves = to => {
    let at;
    try { at = new URL(to, document.baseURI); } catch { return false; }
    if (at.origin === location.origin) return false;
    send('WORD' + at.href);
    return true;
  };
  for (const kind of ['click', 'auxclick']) addEventListener(kind, e => {
    const a = e.button < 2 && e.target.closest?.('a[href]');
    if (a && leaves(a.href)) e.preventDefault();
  }, true);
  const open = window.open;
  window.open = (to, ...rest) => leaves(to) ? null : open.call(window, to, ...rest);
})();
