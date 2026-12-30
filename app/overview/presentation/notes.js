// Changing notes: the editor in the drawer, unsaved text, and making, renaming, deleting and
// moving notes. index.html calls it, and it uses what index.html has: $, view, data, opened,
// go, calls and LOOSE.

// writing is the note in the editor:
//   key       project/path
//   version   of the file that its text was made from, '' when that is gone
//   saved     the text of that file, or null when the text is not from this visit
//   box       the editor, or both texts side by side
//   other     the file, when somebody changed it and there is unsaved text
//   comparing whether box shows both
//   kept      the unsaved text this window last kept
//   theirs    the unsaved text it started from, of a window that is still writing
let writing = null;

// Unsaved text is kept by this browser, so that it is there after a window was closed.
const DRAFT = 'qbs.note.';
// What the browser refuses to keep stays here, for as long as the page is open.
const held = new Map();
const stored = () => { try { return Object.keys(localStorage).filter(k => k.startsWith(DRAFT)).map(k => k.slice(DRAFT.length)); } catch { return []; } };
const drafts = {
  get(key) { try { return held.get(key) ?? JSON.parse(localStorage.getItem(DRAFT + key)); } catch { return null; } },
  // set returns whether the browser keeps it.
  set(key, draft) { try { localStorage.setItem(DRAFT + key, JSON.stringify(draft)); held.delete(key); return true; } catch { held.set(key, draft); return false; } },
  // stored is what the browser keeps, which another window of it may have written.
  stored(key) { try { return JSON.parse(localStorage.getItem(DRAFT + key)); } catch { return null; } },
  // drop forgets the text of a note, or with text only what holds that.
  drop(key, text) {
    if (text === undefined || held.get(key)?.text === text) held.delete(key);
    if (text === undefined || this.stored(key)?.text === text) try { localStorage.removeItem(DRAFT + key); } catch {}
  },
  keys() { return [...new Set([...held.keys(), ...stored()])]; },
};
const titled = key => [...data.notes, ...data.loose].find(n => `${n.project}/${n.path}` === key)?.title ?? key.split('/').slice(1).join('/');
const pathOf = key => key.split('/').slice(1).join('/');
const TICK = 300; // ms after a change until the text is kept and shown as it will read

// unsavedRows are lines for the notes in view with unsaved text.
function unsavedRows() {
  return drafts.keys().filter(key => key !== writing?.key && [...data.projects, { name:LOOSE }].some(p => key.startsWith(`${p.name}/`) && (!view.project || view.project === p.name)))
    .map(key => `<a class="r" href="${esc(url({ open:key, edit:'1' }))}" data-open="${esc(key)}">${view.project ? '' : square(key.split('/')[0])}<span class="b"><span class="t">${esc(titled(key))}</span><span class="s">You wrote something here that is not saved yet</span></span><span class="w">${ago(drafts.get(key)?.at)}</span><span class="btn">Go on</span></a>`);
}
const isText = d => !!d.kind && d.path.endsWith('.md');
const noteButtons = d => isText(d) ? '<button class="btn" id="edit-note">Edit</button>' : '';
// A note of your own can also be handed to a project.
const handing = d => d.project !== LOOSE || !data.projects.length ? '' : `<button class="more" id="move-note">Move to a project</button>${data.projects.some(p => p.board) ? '<button class="more" id="item-of-note">Make a backlog item</button>' : ''}`;
const noteChanges = d => isText(d) ? `<div class="spacer"></div>${handing(d)}<button class="more" id="rename-note">Rename</button><button class="more" id="delete-note">Delete</button>` : '';
const unsavedBanner = d => {
  const draft = !d.id && drafts.get(`${d.project}/${d.path}`);
  return draft ? `<div class="banner unsaved"><span>You wrote something here ${ago(draft.at)} that is not saved yet.</span><button class="btn" id="resume-note">Go on writing</button><button class="btn" id="drop-draft">Throw it away</button></div>` : '';
};

// askQbs sends a change, and answers with what qbs said and the status it said it with.
async function askQbs(method, path, body) {
  try {
    const res = await fetch(path, body && { method, headers:{ 'content-type':'application/json' }, body:JSON.stringify(body) });
    return { status:res.status, ...await res.json() };
  } catch { return { status:0, error:'qbs stopped answering. Start it again.' }; }
}
const textAt = key => `/api/text/${enc(key)}`;
const dirty = now => now.saved === null || now.box.text() !== now.saved;

// showWriter shows the note being changed, if the address says so, and leaves the editor as
// it is when it is there already.
function showWriter() {
  const on = !!view.edit && !!view.open;
  $('drawer').classList.toggle('wide', on);
  if (writing && (!on || writing.key !== view.open)) stopWriting();
  if (on && !writing) startWriting(view.open);
  return on;
}
function stopWriting() {
  const now = writing;
  if (now.box) { keep(now); now.box.destroy(); }
  clearTimeout(now.timer);
  now.release?.();
  writing = null;
}

async function startWriting(key) {
  const now = writing = { key, version:'', saved:null, said:'' };
  $('drawer').dataset.key = '';
  $('drawer').innerHTML = `<div class="write"><div class="dhead"><div class="row">${square(key.split('/')[0])}<span>${esc(calls(key.split('/')[0]))}</span><span class="num">${esc(pathOf(key))}</span><div class="spacer"></div>
      <button class="btn ghost" id="stop-writing">Back to reading</button><button class="btn ghost" id="close">Close ✕</button></div></div>
    <div class="banner" id="write-note" role="alert" hidden></div>
    <div id="write-body" style="display:contents"></div>
    <div class="savebar"><span id="write-said" role="status"></span><div class="spacer"></div><span class="keys" id="write-keys"><kbd>Ctrl</kbd> <kbd>S</kbd> save · <kbd>Esc</kbd> back to reading</span><button class="btn primary" id="save-note">Save</button></div></div>`;
  const [file, made, locks] = await Promise.all([askQbs('GET', textAt(key)), import('/codemirror.js').catch(() => null), navigator.locks?.query()]);
  if (writing !== now) return;
  now.made = made;
  const draft = drafts.get(key), there = file.status === 200;
  if (!made || !there && !(file.status === 404 && draft)) {
    now.problem = made ? file.error : 'The editor did not load. Reload this page.';
    showWriting(); $('stop-writing').focus();
    return;
  }
  // A text that somebody else has saved too is no longer unsaved.
  const own = draft && !(there && draft.text === file.text) ? draft : null;
  if (draft && !own) drafts.drop(key, draft.text);
  // Each window holds this while it writes in the note. The text of one that still does is
  // not this one's to replace, though this one starts from it.
  if (locks?.held.some(l => l.name === DRAFT + key)) now.theirs = own?.text;
  hold(now);
  now.kept = now.theirs === undefined ? own?.text : undefined;
  now.version = own ? own.version : file.version;
  now.saved = there && now.version === file.version ? file.text : null;
  if (own && there && now.version !== file.version) now.other = file;
  if (!there) now.version = '';
  plain(now, own ? own.text : file.text);
  if (/^# [^\n]*\n+$/.test(now.box.text())) now.box.toEnd(); // a note that is only a title yet
  now.box.focus();
}

// hold says to the other windows of this browser that this one writes in the note.
function hold(now) {
  const done = new Promise(resolve => { now.release = resolve; });
  navigator.locks?.request(DRAFT + now.key, { mode:'shared' }, () => done);
}

// plain puts text in an editor with how it will read beside it.
function plain(now, text) {
  const had = $('write-body').contains(document.activeElement);
  now.box?.destroy();
  now.comparing = false;
  $('write-body').innerHTML = '<div class="split"><div id="write-text"></div><div class="md scroll" id="look" tabindex="0" role="region" aria-label="How it will read"></div></div>';
  now.box = now.made.edit($('write-text'), text, 'The text of this note, in Markdown', () => wrote(now));
  if (had) now.box.focus();
  settle(now);
}
// both puts the file as somebody else left it beside text.
function both(now, text) {
  now.box?.destroy();
  now.comparing = true;
  $('write-body').innerHTML = '<div class="both"><div class="heads"><span>In the file now</span><span></span><span>Yours, not saved</span></div><div id="write-both" style="display:contents"></div></div>';
  now.box = now.made.compare($('write-both'), now.other.text, text, { theirs:'The text in the file now', mine:'Your text', bring:'Use this part of the file in yours' }, () => wrote(now));
  settle(now);
}

function wrote(now) {
  now.said = now.problem = '';
  clearTimeout(now.timer);
  now.timer = setTimeout(() => settle(now), TICK);
}
// settle keeps the text as it is now and shows how it will read.
function settle(now) {
  keep(now);
  if (writing !== now) return;
  const front = /^\ufeff?---\n[\s\S]*?\n---[ \t]*(\n|$)/;
  if ($('look')) {
    $('look').innerHTML = md(now.box.text().replace(front, ''), resolve) || '<p class="blank">No text yet.</p>';
    $('look').querySelectorAll('input').forEach(box => { box.disabled = true; });
  }
  showWriting();
}
// keep has this browser keep unsaved text, and forget text that is saved. Another window may
// keep its own unsaved text of this note, and that one stays: this window then holds its
// text only for as long as it is open, and says so.
function keep(now) {
  const text = now.box.text(), there = drafts.stored(now.key)?.text;
  const another = there !== undefined && there !== now.kept && (there !== text || there === now.theirs && dirty(now));
  now.beside = another && dirty(now);
  now.lost = false;
  if (!dirty(now)) {
    held.delete(now.key);
    if (!another) drafts.drop(now.key);
    return;
  }
  const draft = { text, version:now.version, at:new Date().toISOString() };
  if (another) held.set(now.key, draft);
  else if (drafts.set(now.key, draft)) now.kept = text;
  else now.lost = true;
}

// showWriting says how the note in the editor stands, and offers what can be done.
function showWriting() {
  const now = writing, unsaved = now.box && dirty(now);
  const problem = now.problem && `<span>${esc(now.problem)}</span>`;
  const beside = now.beside ? '<span>Another window has unsaved text of this note, so this browser does not keep yours. Save it before you close.</span>' : '';
  const note = now.comparing ? `${problem || '<span>An agent or another program changed this note while you wrote. Keep yours, or use the file. An arrow brings one part of the file into yours.</span>'}<button class="btn" id="keep-mine">Save mine</button><button class="btn" id="use-file">Use the file</button><button class="btn ghost" id="stop-comparing">Decide later</button>`
    : problem ? problem
    : now.other ? '<span>An agent or another program changed this note while you wrote. Nothing is overwritten.</span><button class="btn" id="see-both">See both</button>'
    : now.box && !now.version ? '<span>This note was deleted or renamed outside this page. Your text is still here, and Save writes it to a new file.</span>' : beside;
  if ($('write-note').shown !== note) $('write-note').innerHTML = $('write-note').shown = note;
  $('write-note').hidden = !note;
  $('write-said').textContent = now.busy ? 'Saving…' : now.lost ? 'Not saved, and this browser cannot keep it. Save before you close.' : now.beside ? 'Not saved, and not kept. Save before you close.' : unsaved ? 'Not saved yet. Your text is kept if you close this.' : now.said || (now.box ? 'No changes yet' : now.problem ? '' : 'Opening…');
  $('save-note').hidden = $('write-keys').hidden = !now.box || !!now.comparing;
}

async function saveNote() {
  const now = writing;
  if (!now?.box || now.busy) return;
  // The file is known to be another. Overwriting it takes a choice.
  if (now.other && !now.comparing) return both(now, now.box.text());
  if (now.comparing) return;
  await send(now);
}
async function send(now, version = now.version) {
  const text = now.box.text();
  now.busy = true; now.problem = ''; showWriting();
  const said = await askQbs('PUT', textAt(now.key), { text, version });
  now.busy = false;
  if (said.status === 200) {
    now.version = said.version; now.saved = text; now.other = null; now.said = 'Saved';
    if (writing !== now) { drafts.drop(now.key, text); load(); return; }
    if (now.comparing) { plain(now, now.box.text()); now.box.focus(); } else settle(now);
    load();
    return;
  }
  if (writing !== now) return;
  if (said.status === 409) { now.other = { text:said.text, version:said.version }; both(now, now.box.text()); now.box.focus(); return; }
  if (said.status === 404) { now.version = ''; now.saved = null; now.other = null; if (now.comparing) plain(now, now.box.text()); } else now.problem = `${said.error} Your text is not saved yet.`;
  settle(now);
}

// catchUp notices what other programs do to the open note.
async function catchUp() {
  if (document.hidden || !view.open) return;
  if (!view.edit) {
    const was = JSON.stringify(opened);
    await read();
    if (!view.edit && was !== JSON.stringify(opened)) renderReader();
    return;
  }
  const now = writing;
  if (!now?.box || now.busy) return;
  const version = now.version, file = await askQbs('GET', textAt(now.key));
  if (writing !== now || now.busy || now.version !== version) return;
  if (file.status === 404) {
    if (!now.version) return;
    if (!dirty(now)) { await load(); go({ edit:'' }); return; }
    now.version = ''; now.saved = null; now.other = null;
    if (now.comparing) plain(now, now.box.text());
  } else if (file.status !== 200) return;
  else if (file.version === now.version) {
    if (!now.other) return;
    now.other = null; now.saved = file.text; // it is as it was again
    if (now.comparing) plain(now, now.box.text());
  } else if (!dirty(now) || now.box.text() === file.text) {
    now.version = file.version; now.saved = file.text; now.other = null;
    if (now.comparing) plain(now, file.text); else now.box.replace(file.text);
    now.said = 'Changed outside this page just now';
  } else if (now.other?.version !== file.version) {
    now.other = file;
    if (now.comparing) now.box.file(file.text);
  } else return;
  clearTimeout(now.timer);
  settle(now);
}

// asking shows a question in a box of its own. answer does what was asked and returns why
// that did not work, or ''.
function asking(title, body, label, answer) {
  const box = $('ask');
  box.innerHTML = `<form><h2 id="ask-title">${title}</h2>${body}<p class="bad" id="ask-refusal" role="alert" hidden></p><div class="end"><button type="button" class="btn" id="ask-cancel">Cancel</button><button class="btn primary">${label}</button></div></form>`;
  const form = box.firstElementChild;
  form.onsubmit = async e => {
    e.preventDefault();
    const go = form.querySelector('.primary');
    if (go.disabled) return;
    go.disabled = true;
    const refusal = await answer(form.elements);
    go.disabled = false;
    if (!refusal) { box.close(); return; }
    $('ask-refusal').textContent = refusal; $('ask-refusal').hidden = false;
    (form.querySelector('input[type=text]') ?? go).focus();
  };
  box.showModal();
  form.querySelector('input[type=text]')?.select();
}
// words shows the name to expect. qbs has the rule and the last word.
const words = text => text.toLowerCase().split(/[^\p{L}\p{N}\p{M}]+/u).filter(Boolean).join('-').slice(0, 60).replace(/-+$/, '');

function newNote() {
  const project = view.project, areas = [...new Set([...data.notes, ...data.items].filter(d => d.project === project && d.area).map(d => d.area))].sort();
  asking('New note', `<fieldset class="fl"><legend>What is it?</legend><div class="kinds"><label><input type="radio" name="folder" value="research" checked>Research</label><label><input type="radio" name="folder" value="specs">Spec</label></div></fieldset>
    <label class="fl"><b>Title</b><input type="text" name="title" required maxlength="200" autocomplete="off"></label>
    <label class="fl"><b>Area</b><input type="text" name="area" maxlength="80" list="ask-areas" autocomplete="off" placeholder="What it is about, such as checkout"><datalist id="ask-areas">${areas.map(a => `<option value="${esc(a)}">`).join('')}</datalist><small id="ask-path" aria-live="polite"></small></label>`,
  'Make note', async ({ folder, title, area }) => {
    const made = await askQbs('POST', `/api/new-note/${enc(project)}`, { folder:folder.value, title:title.value, area:area.value });
    if (made.error) return made.error;
    await load();
    go({ open:`${project}/${made.path}`, edit:'1' });
  });
  const form = $('ask').firstElementChild, { folder, title, area } = form.elements;
  form.oninput = () => {
    const name = words(title.value), about = words(area.value), spec = folder.value === 'specs';
    $('ask-path').textContent = !name ? 'Its file is named after the title.' : `Its file will be ${spec ? `specs/${about || name}/spec.md` : `research/${about ? `${about}/` : ''}${name}.md`}`;
  };
  form.oninput();
  title.focus();
}
// newLooseNote asks for the title only, so that an idea is written down at once.
function newLooseNote() {
  asking('New note', '<label class="fl"><b>Title</b><input type="text" name="title" required maxlength="200" autocomplete="off"><small id="ask-path" aria-live="polite"></small></label>',
  'Make note', async ({ title }) => {
    const made = await askQbs('POST', `/api/new-note/${enc(LOOSE)}`, { folder:'loose', title:title.value });
    if (made.error) return made.error;
    await load();
    go({ open:`${LOOSE}/${made.path}`, edit:'1' });
  });
  const form = $('ask').firstElementChild, { title } = form.elements;
  form.oninput = () => { const name = words(title.value); $('ask-path').textContent = name ? `Its file will be Loose notes/${name}.md in your notes folder` : 'A note of your own. It belongs to no project.'; };
  form.oninput();
  title.focus();
}
// carry takes the unsaved text of the note at key along to the note at to. Text kept there,
// of a note that is gone, stays.
function carry(key, to) {
  const draft = drafts.get(key);
  if (draft && to !== key && !drafts.get(to)) { drafts.set(to, draft); drafts.drop(key, draft.text); }
}
function renameNote(key) {
  const loose = key.startsWith(`${LOOSE}/`), path = pathOf(key);
  const name = (loose ? path : path.split('/').slice(1).join('/')).replace(/\.md$/, '');
  asking('Rename note', `<label class="fl"><b>Name</b><input type="text" name="name" required value="${esc(name)}" autocomplete="off"><small>What comes before a / is ${loose ? 'its folder in the notes folder' : 'its area'}. Links to this note in others keep the old name.</small></label>`,
  'Rename', async ({ name }) => {
    const renamed = await askQbs('POST', `/api/rename-note/${enc(key)}`, { name:name.value }), to = `${key.split('/')[0]}/${renamed.path}`;
    if (renamed.error) return renamed.error;
    carry(key, to);
    await load();
    go({ open:to });
  });
}
// pick is the list of projects to hand a note to.
const pick = projects => `<label class="fl"><b>Project</b><select name="project">${projects.map(p => `<option>${esc(p.name)}</option>`).join('')}</select></label>`;
function moveNote(key) {
  asking('Move to a project', `${pick(data.projects)}<fieldset class="fl"><legend>As what?</legend><div class="kinds"><label><input type="radio" name="folder" value="research" checked>Research</label><label><input type="radio" name="folder" value="specs">Spec</label></div><small>Pictures and pages that it shows or links to stay where they are.</small></fieldset>`,
  'Move', async ({ project, folder }) => {
    const moved = await askQbs('POST', `/api/move-note/${enc(`${project.value}/${pathOf(key)}`)}`, { folder:folder.value }), to = `${project.value}/${moved.path}`;
    if (moved.error) return moved.error;
    carry(key, to);
    await load();
    go({ open:to });
  });
  $('ask').querySelector('select').focus();
}
function itemOfNote(key) {
  asking('Make a backlog item', `<p>“${esc(titled(key))}” becomes an open item with this title and text, and leaves your notes. Pictures and files beside it stay where they are, so the item’s links to them will not open.</p>${pick(data.projects.filter(p => p.board))}`,
  'Make item', async ({ project }) => {
    if (drafts.get(key)) return 'Save or throw away what you wrote and did not save first.';
    const made = await askQbs('POST', `/api/item-of-note/${enc(`${project.value}/${pathOf(key)}`)}`, {});
    if (made.error) return made.error;
    await load();
    await go({ open:`${project.value}/backlog/items/${made.id}.md` });
    if (made.kept) { $('back').textContent = 'The item is made. The note stays too, since it could not be deleted.'; $('back').hidden = false; }
  });
  $('ask').querySelector('select').focus();
}
function deleteNote(key) {
  const was = JSON.stringify(opened);
  // What is deleted is what the reader shows, so a change the page has not seen yet shows first.
  const version = askQbs('GET', textAt(key)).then(async file => {
    await read();
    if (view.open === key && !view.edit && was !== JSON.stringify(opened)) {
      renderReader();
      $('ask-refusal').textContent = 'This note changed just now. Read it again before you delete it.';
      $('ask-refusal').hidden = false;
    }
    await willComeBack(key, back());
    return file;
  });
  const back = () => $('ask-back') ?? {}; // the question may be closed
  asking('Delete this note?', `<p>“${esc(titled(key))}”${drafts.get(key) ? ', with what you wrote and did not save,' : ''} is deleted from this computer. <span id="ask-back">Looking whether qbs can bring it back…</span></p>`, 'Delete', async () => {
    const seen = await version, said = seen.error ? seen : await askQbs('DELETE', textAt(key), { version:seen.version });
    if (said.error && said.status !== 404) { await catchUp(); return said.status === 409 ? 'This note changed just now. Close this and read it again first.' : said.error; }
    drafts.drop(key);
    await load();
    go({ open:'' });
  });
}
function dropDraft(key) {
  asking('Throw it away?', '<p>What you wrote and did not save is gone then. The note stays as it is in its file.</p>', 'Throw it away', async () => { drafts.drop(key, drafts.get(key)?.text); render(); $('drawer').focus(); });
}

// noteClick does what the button b of a note says, and reports whether it was one.
function noteClick(b) {
  const now = writing, does = {
    'new-note': newNote, 'new-loose': newLooseNote, 'move-note': () => moveNote(view.open), 'item-of-note': () => itemOfNote(view.open), 'edit-note': () => go({ edit:'1', versions:'' }), 'resume-note': () => go({ edit:'1' }), 'rename-note': () => renameNote(view.open), 'delete-note': () => deleteNote(view.open), 'drop-draft': () => dropDraft(view.open),
    'ask-cancel': () => $('ask').close(), 'stop-writing': () => go({ edit:'' }), 'save-note': saveNote,
    'see-both': () => { both(now, now.box.text()); now.box.focus(); },
    'keep-mine': () => { send(now, now.other.version); },
    'use-file': () => { const { text, version } = now.other; now.version = version; now.saved = text; now.other = null; now.said = 'This is the file as it is'; plain(now, text); now.box.focus(); },
    'stop-comparing': () => { plain(now, now.box.text()); now.box.focus(); },
  }[b?.id];
  if (!does) return false;
  does();
  return true;
}
// noteKey does what a key means while a note is changed or a question is open, and reports
// whether nothing else should be done with it.
function noteKey(e) {
  if ($('ask').open || e.defaultPrevented) return true;
  if (!view.edit || !view.open) return false;
  if (e.key.toLowerCase() === 's' && (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey) { e.preventDefault(); saveNote(); return true; }
  if (e.key !== 'Escape' || e.target === $('q') || !$('results').hidden) return false;
  if (writing?.comparing) noteClick({ id:'stop-comparing' }); else go({ edit:'' });
  return true;
}
// What another window keeps or forgets shows at once.
window.addEventListener('storage', e => { if (writing?.box && e.key === DRAFT + writing.key) settle(writing); });
// A page that is left lets go of the note, or one that the browser keeps for Back would
// count as another window.
window.addEventListener('pagehide', () => { if (writing?.box) keep(writing); writing?.release?.(); });
window.addEventListener('pageshow', e => { if (e.persisted && writing) hold(writing); });
// The browser asks only when it could not keep the text itself.
window.addEventListener('beforeunload', e => { if (writing?.box) keep(writing); if (held.size) e.preventDefault(); });
