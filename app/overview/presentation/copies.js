// Where a project's code is saved, and its copy on GitHub. index.html calls it, and it uses
// what index.html, move.js and sandboxes.js have.

// copied is what qbs last said about the copies of a project, what runs now, and why the last
// press did not work.
let copied = { project:'', now:null, doing:'', failed:'', said:'' };
let asksCopies = 0, followingCopies = 0;

// loadCopies asks when a project is opened and after a press, and not at every look: for a
// project whose copy is on, qbs asks GitHub each time.
async function loadCopies() {
  const project = view.project;
  if (!project || project === LOOSE || view.page) return;
  if (copied.project !== project) copied = { project, now:null, doing:'', failed:'', said:'' };
  const at = copied, ask = ++asksCopies, now = await askQbs('GET', `/api/copies/${enc(project)}`);
  if (copied !== at || ask !== asksCopies) return;
  at.now = now.error ? null : now;
  showCopies();
  // qbs is sending by itself, or for another window.
  if (now.doing && !at.doing) setTimeout(() => { if (copied === at && ask === asksCopies) loadCopies(); }, 1000);
}
function showCopies() {
  const box = $('copies'), focus = document.activeElement?.id;
  if (!box) return;
  box.innerHTML = copiesNotice(copied.project);
  if (focus && !document.activeElement?.id) $(focus)?.focus({ preventScroll:true });
}

const changes = n => n === 1 ? '1 change on this computer is not there yet.' : `${n} changes on this computer are not there yet.`;
// said is why, ending in a full stop.
const sentenceOf = why => /[.!?]$/.test(why.trim()) ? why.trim() : `${why.trim()}.`;

function copiesNotice(name) {
  const { now, doing, failed, said } = copied.project === name ? copied : {};
  if (!now || !['here', 'forgejo', 'off'].includes(now.in)) return '';
  const busy = !!(doing || now.doing), press = (id, label, look = '') => `<button class="btn ${look}" id="${id}" ${busy ? 'disabled' : ''}>${label}</button>`;
  const row = (state, title, text, end = '', toggle = '') => `<div class="con"><div>${mark(state)}<span><b>${title}</b>${[text].flat().filter(Boolean).map(t => `<small>${esc(t)}</small>`).join('')}</span>${toggle}</div>${end ? `<div class="ways">${end}</div>` : ''}</div>`;
  const rows = [];
  const waiting = what => `<div class="wait" role="status"><span class="spin"></span>${esc(what)}…</div>`;
  if (now.in === 'here') rows.push(row('no', 'Only on this computer', 'If this computer breaks, the code is gone.', busy ? waiting(doing || now.doing) : press('save-code', 'Save it in Forgejo', 'primary')));
  if (now.in === 'off') rows.push(row('bad', 'Forgejo', 'Its code is saved in the Forgejo that comes with qbs, which is turned off now. Turn it on in Setup.', '<button type="button" class="more" data-to="setup">Open Setup</button>'));
  if (now.in === 'forgejo') {
    const where = now.qbs ? 'In the Forgejo that comes with qbs, on this computer.' : 'On your Forgejo.';
    const saves = !!now.doing || copied.what === 'save' && !!doing, save = saves ? waiting(doing || now.doing) : press('save-code', 'Save now');
    // left is what of its large files is not there, which no other line may hide.
    const left = now.left && `${now.left}${now.send ? ' Press Save now to send what is here.' : ''}`;
    rows.push(now.doing ? row('no', 'Forgejo', where, save)
      : now.unreachable ? row('bad', 'Forgejo', [where, `qbs cannot ask it about the copy: ${sentenceOf(now.unreachable)}`, now.problem && `Not saved: ${sentenceOf(now.problem)}`, now.unsent && changes(now.unsent), now.qbs && 'It starts with qbs. Setup says why when it does not run.'], press('check-copies', 'Check again'))
      : now.problem ? row('bad', 'Forgejo', [where, `Not saved: ${sentenceOf(now.problem)}`, now.unsent && changes(now.unsent), left], save)
      : now.unsent ? row(left ? 'bad' : 'no', 'Forgejo', [where, `${changes(now.unsent)} qbs sends what a worker brought in by itself. Press Save now to send your own.`, left], save)
      : left ? row('bad', 'Forgejo', [where, `The history is saved. ${left}`], save)
      : row('ok', 'Forgejo', [where, 'Saved. Work that is brought in goes there by itself.']));
    const c = now.copy, noLarge = c.noLarge && `Forgejo does not send ${c.noLarge === 1 ? 'the large file' : `the ${c.noLarge} large files`} of this project there`, at = c.to ? ` ${c.to}` : '';
    const open = c.url ? `<a class="more" href="${esc(c.url)}" target="_blank" rel="noopener">Open</a>` : '';
    const text = !c.on ? ['Off. Switch it on to keep a private copy on GitHub, which Forgejo keeps up to date.', !setup?.github.account && 'Connect GitHub in Setup first.']
      : c.failed ? [`GitHub did not get the last copy: ${sentenceOf(c.failed)}`, 'Check that this computer is online, then press Send now. If GitHub refuses the key, switch the copy off and on again.', noLarge && `${noLarge}, and GitHub can refuse a copy without them.`]
      : c.unchecked ? [`qbs cannot check the copy: ${sentenceOf(c.unchecked)}`, 'Forgejo goes on sending it. Check again once GitHub answers.']
      : c.public ? [`Anyone can see this copy:${at} is public on GitHub.`, 'Make it private there if you did not mean that.']
      : c.behind ? ['Behind: GitHub does not have the latest work yet.', 'Forgejo sends it by itself. Press Send now if it stays so.']
      : noLarge ? [`The history is up to date, in the private repository${at}. ${noLarge}.`]
      : [`Up to date, in the private repository${at}.`];
    const state = !c.on ? 'none' : c.failed || c.unchecked || c.public ? 'bad' : c.behind || noLarge ? 'no' : 'ok';
    const toggle = `<input class="sw" id="github-copy" type="checkbox" role="switch" aria-label="Copy on GitHub" ${c.on || copied.what === 'copy' && busy ? 'checked' : ''} ${busy || !c.on && !setup?.github.account ? 'disabled' : ''}>`;
    const buttons = [doing && copied.what !== 'save' && waiting(doing), !busy && c.on && (c.failed || c.behind) && press('send-copy', 'Send now'), !busy && c.on && c.unchecked && press('check-copies', 'Check again'), c.on && open].filter(Boolean).join('');
    if (!now.unreachable && !now.doing) rows.push(row(state, 'Copy on GitHub', text, buttons, toggle));
  }
  const why = failed ? `<p class="bad" role="alert">${esc(sentenceOf(failed))}</p>` : said ? `<p role="status">${esc(said)}</p>` : '';
  return section('Where the code is saved', '', `<div class="cons">${rows.join('')}</div>${why}`);
}

// changeCopies does what is pressed, shows what runs meanwhile, and what came of it.
async function changeCopies(what, does, doing, said = '') {
  const at = copied;
  if (at.doing) return;
  Object.assign(at, { what, doing, failed:'', said:'' });
  showCopies();
  // A save may set Forgejo up first, and can take long with large files. Each says how far it is.
  const follow = async () => {
    const now = (await askQbs('GET', `/api/copies/${enc(at.project)}`)).doing || (await askQbs('GET', '/api/forgejo')).doing;
    if (copied !== at || !at.doing) return;
    if (now) { at.doing = now; showCopies(); }
    followingCopies = setTimeout(follow, 500);
  };
  if (does === 'save') followingCopies = setTimeout(follow, 500);
  const done = await askQbs('POST', `/api/copies/${enc(at.project)}/${does}`, {});
  clearTimeout(followingCopies);
  at.failed = done.error || done.refusal || '';
  at.said = at.failed ? '' : said;
  await load(); await loadCopies();
  at.doing = '';
  showCopies();
  if (at.failed) say(at.failed); else if (said) say(said);
}

function copyClick(b) {
  if (b?.id === 'save-code') changeCopies('save', 'save', 'Saving it');
  else if (b?.id === 'send-copy') changeCopies('copy', 'copy', 'Sending the code');
  else if (b?.id === 'check-copies') loadCopies();
  else return false;
  return true;
}
// copySwitch switches the copy on or off.
function copySwitch(input) {
  if (input.checked) changeCopies('copy', 'copy', 'Making the copy. This can take a minute');
  else changeCopies('stop', 'stop', 'Switching it off', 'The copy is off. GitHub keeps what it has.');
}
