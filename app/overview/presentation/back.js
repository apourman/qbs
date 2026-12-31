// Getting projects and notes back from their copies, on a new computer or after something was
// lost, and what no copy has. index.html calls it, and it uses what index.html, notes.js, move.js,
// bring.js and saving.js have.

// backing is what qbs found online, what the user ticked, and how far it is. It outlives the page.
let backing = { repository:'', found:null, picked:new Set(), busy:'', problem:'', steps:{} };

const backKey = p => p.name || LOOSE;
// comes says what there is to bring back of p: its code, and the latest notes in a place where this
// computer does not save them itself.
const comes = p => ({ code: !p.here && !!p.address, notes: p.notes.find(n => !n.here && !p.notes.some(own => own.here && own.place === n.place)) });
const toBring = () => backing.found.projects.filter(p => { const c = comes(p); return c.code || c.notes; });

const STEPS = { code:'Getting its code', notes:'Making a place for its notes', memories:'Having Claude remember here', saved:'Getting its notes', server:'Saving its code in Forgejo' };
// howFar is what a row says once it began.
function howFar(p) {
  const at = backing.steps[backKey(p)];
  if (!at) return '';
  if (at.state === 'waits') return '<span class="s">Waits for its turn</span>';
  if (at.state === 'done') return `<span class="s">${at.kept.length ? `${files(at.kept.length)} here had something else in ${at.kept.length === 1 ? 'it' : 'them'} and stayed as ${at.kept.length === 1 ? 'it is' : 'they are'}: ${esc(at.kept.slice(0, 3).join(', '))}${at.kept.length > 3 ? ' and more' : ''}` : 'It is here'}${at.later ? '. The earlier versions of its notes are only online' : ''}${at.unfit.length ? `. Names that this computer cannot have, so they are only online: ${esc(at.unfit.slice(0, 3).join(', '))}` : ''}${at.large.map(said => `. ${esc(said).replace(/\.$/, '')}`).join('')}</span>`;
  if (at.state === 'failed') return `<span class="s" role="alert">${esc(at.step ? `${STEPS[at.step]} did not work. ` : '')}${esc(at.text)}</span>`;
  return `<span class="s" role="status">${STEPS[at.step] ?? 'Beginning'}${at.text && at.step === 'server' ? `. ${esc(at.text)}` : ''}…</span>`;
}

function backRow(p) {
  const { code, notes } = comes(p), at = backing.steps[backKey(p)]?.state;
  const text = [code && `Code on ${p.server}`, notes ? `${p.name ? 'notes' : 'Notes'} saved ${ago(notes.saved)}` : p.name && (p.notes.length ? 'its notes are here already' : 'no notes there'),
    !code && p.here && p.name && 'its code is here already', !code && !p.here && 'qbs found no copy of its code, so it gets an empty code folder'].filter(Boolean).join(', ');
  const start = { doing:'<span class="spin"></span>', waits:'<span class="ring"></span>', done:CHECK, failed:'<span class="tri"></span>' }[at] ?? `<input type="checkbox" name="back" value="${esc(backKey(p))}" ${backing.picked.has(backKey(p)) ? 'checked' : ''} ${backing.busy ? 'disabled' : ''}>`;
  const end = at === 'done' && p.name ? `<a class="btn" href="${esc(`/?project=${encodeURIComponent(backing.steps[backKey(p)].project)}`)}">Open</a>` : '';
  return `<label class="r pick">${start}<span class="b"><span class="t">${esc(calls(backKey(p)))}</span>${howFar(p) || `<span class="s">${esc(capital(text))}</span>`}</span><span class="w"></span>${end}</label>`;
}

// whereItLooks are the servers, and what is wrong with them.
function whereItLooks() {
  const { servers } = backing.found;
  return servers.filter(s => s.problem && s.connected).map(s => `<div class="banner flat" role="alert"><b>${esc(s.name)}</b> ${esc(s.problem)}</div>`).join('') +
    (servers.some(s => s.connected) ? '' : `<div class="banner flat">qbs is connected to no server here. Connect GitHub, or a Forgejo of your own on another computer, in Setup first. <button type="button" class="more" style="padding:0;font-size:inherit" data-to="setup">Open Setup</button></div>`);
}

function whatIsThere() {
  if (!backing.found) return `<p class="hint">qbs asks GitHub, and your Forgejo if you connected one, what they have. Nothing changes there.</p><button class="btn primary" id="back-look" ${backing.busy ? 'disabled' : ''}>${backing.busy ? 'Looking…' : 'Look for copies'}</button>${backing.problem ? `<p class="bad" role="alert">${esc(backing.problem)}</p>` : ''}`;
  const all = toBring(), first = all.filter(p => p.notes.length), others = all.filter(p => !p.notes.length), n = backing.picked.size, began = Object.keys(backing.steps).length;
  const had = backing.found.servers.some(s => s.notes);
  const from = `<form id="back-where" class="fl" autocomplete="off"><label for="back-repository"><b>Repository with your notes</b></label><div class="with"><input id="back-repository" name="repository" maxlength="100" spellcheck="false" autocomplete="off" value="${esc(backing.repository)}" placeholder="qbs-notes" ${backing.busy ? 'disabled' : ''}><button class="btn" id="back-look" ${backing.busy ? 'disabled' : ''}>${backing.busy === 'look' ? 'Looking…' : 'Look again'}</button></div><small>${had ? `Found ${esc([...new Set(backing.found.servers.map(s => s.notes).filter(Boolean))].join(' and '))}.` : backing.found.servers.some(s => s.connected) && !backing.found.servers.some(s => s.connected && s.problem) ? 'There is none of this name. Write the name that you gave it on the other computer.' : ''}</small></form>`;
  const list = rows => `<div class="rows">${rows.map(backRow).join('')}</div>`;
  return `${whereItLooks()}${from}<form id="back-form" autocomplete="off">
    ${first.length ? list(first) : `<p class="blank">${backing.found.servers.some(s => s.connected && s.problem) ? 'qbs could not read all that is there.' : had ? 'All notes that are saved there are here already.' : 'No saved notes were found.'}</p>`}
    ${others.length ? `<details class="picks" ${backing.others || !first.length ? 'open' : ''} id="back-others"><summary class="more">Your other repositories, ${others.length}</summary><p class="aside">They have no notes there, so qbs cannot tell whether they were projects.</p>${list(others)}</details>` : ''}
    ${all.length ? `<p><button class="btn primary" id="back-go" ${backing.busy || !n ? 'disabled' : ''}>${backing.busy === 'go' ? 'Bringing back…' : n ? `Bring back ${n === 1 ? 'one' : n}` : 'Bring back'}</button></p>` : ''}
    ${began && !backing.busy ? `<div class="banner flat calm"><b>Let only one computer save on GitHub.</b> Two that both do would undo each other’s work. Once qbs no longer runs on the other one, turn on your notes in <button type="button" class="more" style="padding:0;font-size:inherit" data-to="setup">Setup</button> and the copy of the code on each project’s page.</div>` : ''}
    ${backing.problem ? `<p class="bad" role="alert">${esc(backing.problem)}</p>` : ''}</form>`;
}

// onlyOnThis lists what would be gone with this computer, as far as qbs knows without asking.
function onlyOnThis() {
  if (!saving || !setup || saving.problem) return section('Only on this computer', '', saving?.problem ? `<div class="banner flat" role="alert">${esc(saving.problem)}</div>` : '<p class="blank">Looking…</p>');
  // A script of the user's own saves what is in the folder that it reports in.
  const script = currentSave(), byScript = name => script && !failing(script) && (name === LOOSE || data.projects.find(p => p.name === name)?.notesDir.startsWith(`${script.folder}/`));
  const online = c => c.sent.some(s => !savingAt(s.place)?.here) || c.online !== 'no' && byScript(c.project);
  const near = ['This computer', savingAt('forgejo')?.here || setup.bundled.connected ? 'Forgejo' : ''];
  const names = [...new Set([...data.projects.map(p => p.name), ...saving.projects.map(c => c.project)])];
  const rows = names.map(name => {
    const p = data.projects.find(p => p.name === name), c = saving.projects.find(c => c.project === name);
    const code = p && !p.places.some(at => !near.includes(at.host)), notes = c && !online(c), n = c && !notes ? c.leftOut.length + c.large.length : 0;
    const what = [code && 'its code', notes && (name === LOOSE ? 'all of them' : 'its notes'), n && `${files(n)} of its notes`].filter(Boolean).join(' and ');
    return what && `<a class="r" href="${name === LOOSE || !code ? lookAt : `/?project=${encodeURIComponent(name)}`}">${square(name)}<span class="b"><span class="t">${esc(calls(name))}</span><span class="s">${esc(capital(what))}</span></span></a>`;
  }).filter(Boolean);
  return section('Only on this computer', rows.length || '', `<p class="aside">If this computer broke today, nothing would bring these back. Open one to give it a copy.</p><div class="rows">${rows.join('') || `<div class="none">${names.length ? 'All projects and notes have a copy elsewhere' : 'There is nothing here yet'}</div>`}</div>
    <p class="aside"><b>No copy ever has</b> work that is in no commit, commits, branches and large files that you did not send, files that Git leaves out such as .env, chats and workers, what you wrote in Forgejo itself such as issues, and your sign-ins and Setup.</p>`);
}

// showBack draws the page, and keeps what the user is typing.
function showBack() {
  const box = $('back-page');
  if (!box) return;
  const html = `<div class="title"><div><h1>Get everything back</h1><p>On a new computer, or after something was lost: what has a copy online comes back from there.</p></div></div>${section('What has a copy', '', whatIsThere())}${onlyOnThis()}`;
  if (box.shown === html) return;
  const at = document.activeElement, id = box.contains(at) && at.id, pick = box.contains(at) && at.name === 'back' && at.value, caret = at?.selectionStart;
  box.innerHTML = box.shown = html;
  if (id && $(id)) { $(id).focus({ preventScroll:true }); if (caret != null && $(id).type === 'text') $(id).setSelectionRange(caret, caret); }
  else if (pick) box.querySelector(`[value="${CSS.escape(pick)}"]`)?.focus({ preventScroll:true });
}

async function lookForCopies() {
  if (backing.busy) return;
  Object.assign(backing, { busy:'look', problem:'' }); showBack();
  const found = await askQbs('POST', '/api/back/look', { repository:backing.repository.trim() });
  backing.busy = '';
  if (found.error) backing.problem = found.error;
  else {
    Object.assign(backing, { found, steps:{} });
    backing.picked = new Set(toBring().filter(p => p.notes.length && (!p.here || !p.name) && (p.address || !p.name)).map(backKey));
  }
  showBack();
  say(backing.problem || `${toBring().length} to bring back`);
}

// getBack brings back what is ticked, one after the other.
async function getBack() {
  if (backing.busy) return;
  const list = toBring().filter(p => backing.picked.has(backKey(p)));
  backing.busy = 'go'; backing.steps = Object.fromEntries(list.map(p => [backKey(p), { state:'waits' }])); showBack();
  const home = !!SERVERS[usual()] && (usual() !== 'qbs' || setup.bundled.possible || setup.bundled.connected);
  for (const p of list) {
    const { code, notes } = comes(p), set = at => { backing.steps[backKey(p)] = { ...backing.steps[backKey(p)], ...at }; showBack(); };
    set({ state:'doing' });
    let last = null;
    try {
      const res = await fetch('/api/back', { method:'POST', headers:{ 'content-type':'application/json' }, body:JSON.stringify({ name:p.name, address:code ? p.address : '', here:p.here, place:notes?.place ?? '', repository:notes?.repository ?? '', branch:notes?.branch ?? '', home:home && code && p.server === 'GitHub' }) });
      if (!res.ok) throw new Error((await res.json()).error);
      for await (const line of lines(res)) { if (line.step) set({ step:line.step, text:line.text, state: line.state === 'failed' ? 'failed' : 'doing' }); else last = line; }
      if (!last) throw new Error('qbs stopped before it was done.');
      if (last.refusal) set({ state:'failed', step:'', text:last.refusal });
      else if (last.done) { set({ state:'done', project:last.project, kept:last.kept, unfit:last.unfit, later:last.later, large:last.large }); backing.picked.delete(backKey(p)); }
    } catch (e) { set({ state:'failed', step:'', text:e instanceof TypeError ? 'qbs stopped answering. Start it again.' : e.message }); }
    await load();
  }
  backing.busy = ''; showBack();
  const all = Object.values(backing.steps);
  say(all.some(s => s.state === 'failed') ? 'Some did not come back.' : all.some(s => s.large?.length) ? 'It is here, but not all large files.' : 'All of it is here.');
  followSaving();
}

// backClick does what the button b says, and reports whether it was one of these.
function backClick(b) {
  if (b?.id === 'back-look' && !b.form) { lookForCopies(); return true; }
  if (b?.dataset?.page === 'back') { go({ ...HOME, page:'back' }); $('scroll').scrollTop = 0; return true; }
  return false;
}
// backInput takes what the user typed or ticked, and reports whether it was on this page.
function backInput({ target }) {
  if (view.page !== 'back') return false;
  if (target.name === 'repository') backing.repository = target.value;
  else if (target.name === 'back') { backing.picked[target.checked ? 'add' : 'delete'](target.value); backing.others = !!target.closest('details')?.open || backing.others; showBack(); }
  return true;
}
function backSubmit(form) {
  if (form.id === 'back-where') lookForCopies();
  else if (form.id === 'back-form') getBack();
  else return false;
  return true;
}
