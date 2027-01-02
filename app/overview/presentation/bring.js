// Bringing in a project that exists already, from another folder, from WSL or from its code
// server. index.html calls it, and it uses what index.html, notes.js and move.js have: $, esc,
// view, data, setup, askQbs, lines, load, go, files, size, CHECK, HOME.

// bringing is what the user wrote, what qbs found there, and how far it is. It outlives the page,
// so looking at another one loses nothing.
const NOTHING = { from:'', name:'', found:null, picked:new Set(), taken:new Set(), busy:'', problem:'', steps:{}, failed:false, done:null };
let bringing = { ...NOTHING };
// empty is a new start, with nothing ticked.
const empty = more => ({ ...NOTHING, picked:new Set(), taken:new Set(), ...more });

const some = (n, one) => `${n} ${n === 1 ? one : /(s|h)$/.test(one) ? `${one}es` : `${one}s`}`;
const newer = b => b.newer ? 'newer commits' : some(b.behind, 'commit');
// few lists the first of names, and says how many more there are.
const few = (names, most = 5) => `${names.slice(0, most).map(esc).join('<br>')}${names.length > most ? `<br>and ${names.length - most} more` : ''}`;

function bringTitle() {
  const { done, found } = bringing;
  if (done) return `<div class="title"><div><h1>${esc(done.project)} is here</h1><p>Its original is as it was. Work goes on here from now on.</p></div><button class="btn primary" id="open-brought">Open ${esc(done.project)}</button></div>`;
  return `<div class="title"><div><h1>Bring in a project</h1><p>${found?.name ? esc(found.from) : 'One that you already have, in a folder, in WSL or on a code server.'}</p></div>${found?.name ? '<button class="btn" id="other-original">Choose another</button>' : ''}</div>`;
}

// askWhere is the first step: where the project is now.
function askWhere() {
  const { from, busy, problem } = bringing;
  return `<form id="bring-where" autocomplete="off"><label class="fl" for="bring-from"><b>Where is it now?</b></label>
    <div class="fl"><input name="from" id="bring-from" required spellcheck="false" aria-describedby="bring-hint bring-problem" value="${esc(from)}" ${busy ? 'disabled' : ''}>
      <small id="bring-hint" style="margin:7px 0 0">The whole path of its folder, or the address of its repository. With qbs on Windows, a folder in WSL starts with \\\\wsl.localhost.</small>
      <span id="bring-problem" role="alert">${problem ? `<span class="bad" style="display:block">${esc(problem)}</span>` : ''}</span></div>
    <button class="btn primary" id="look-there" ${busy ? 'disabled' : ''}>${busy ? 'Looking…' : 'Look at it'}</button>
    <p class="hint">qbs only reads there. It shows what it would copy and what would stay behind before anything starts.</p>
    <p class="hint">On a new computer? <button type="button" class="more" style="padding:0" data-page="back">Get everything back</button> brings all projects and notes that have a copy online.</p></form>`;
}

// comesAlong and staysBehind are the two halves of what qbs found.
function comesAlong(f) {
  const n = Object.entries(f.notes ?? {}).reduce((all, [kind, count]) => all + (kind === 'memory' ? 0 : count), 0);
  const rows = [['Code', f.onServer ? 'All of it, with its whole history' : `${some(f.branches, 'branch')} with the whole history${f.branch ? `, on ${esc(f.branch)}` : ''}`]];
  if (!f.onServer) rows.push(['Notes', n ? `${files(n)}, ${size(f.notesBytes)}` : f.pointed.some(p => p.kinds.some(k => k !== 'memory')) ? 'None in the project itself. See the folders below' : 'It has none'], ['Claude', f.notes?.memory ? `${files(f.notes.memory)} that it remembers` : f.pointed.some(p => p.kinds.includes('memory')) ? 'What it remembers is in a folder below' : 'It remembers nothing here']);
  if (f.server) rows.push(['Code server', esc(f.server)]);
  const theirs = f.notes?.memory && f.sharedWith?.length ? `<p class="bad">Claude has its folder for ${esc(f.sharedWith.join(', '))} too, so some of what it remembers can be theirs.</p>` : '';
  return section('Comes along', '', `<dl class="kv">${rows.map(([k, v]) => `<dt>${k}</dt><dd>${v}</dd><span></span>`).join('')}</dl>${theirs}`);
}
function staysBehind(f) {
  if (f.onServer) return '';
  const rows = [], add = (title, text, list = '') => rows.push(`<div class="r"><span class="b"><span class="t">${title}</span>${text ? `<span class="s">${text}</span>` : ''}${list ? `<span class="s">${list}</span>` : ''}</span></div>`);
  if (f.unsaved.length) add(`Unsaved work, ${files(f.unsaved.length)}`, 'Changed and in no commit. Commit it there first if you want it here.', few(f.unsaved));
  if (f.stashes) add(some(f.stashes, 'stash'), 'Work that was put aside with Git.');
  if (f.loose) add(`${some(f.loose, 'commit')} on no branch`, 'Make a branch of them there first if you want them here.');
  for (const t of f.trees) add(`Worktree ${esc(t.folder)}`, [t.branch ? `Its branch ${esc(t.branch)} comes along` : 'It is on no branch', t.unsaved && `${files(t.unsaved)} of unsaved work ${t.unsaved === 1 ? 'does' : 'do'} not`, t.loose && `${some(t.loose, 'commit')} on no branch ${t.loose === 1 ? 'does' : 'do'} not`].filter(Boolean).join(', but '));
  if (f.leadOut.length) add('Links among the notes that lead elsewhere', '', few(f.leadOut));
  if (f.noMemories) add('What Claude remembers', 'It is in a folder that is not only this project’s.');
  if (f.modules.length) add('Other repositories in it', 'Get them here with git submodule update --init.', few(f.modules));
  if (f.hooks.length || f.settings.length) add('Its own Git programs and settings', 'They may start programs, so qbs runs and copies none.', few([...f.hooks, ...f.settings], 4));
  return section('Stays where it is', rows.length || '', rows.length ? `<div class="rows">${rows.join('')}</div>` : '<div class="rows"><div class="none">Nothing but what Git leaves out</div></div>');
}

const LEFT_OUT = [
  ['settings', 'Settings', 'The project may not run without them, and they can hold a password.'],
  ['other', 'Other files', 'qbs cannot tell whether the project needs these, such as a game’s data. Have a look.'],
  ['made', 'What a build or tool makes again', 'Best left behind.'],
];
// leftOut has the user pick what comes along of what Git leaves out.
function leftOut(f, busy) {
  if (!f.ignored.length) return '';
  const row = i => `<label class="r pick ${i.refusal ? 'no' : ''}"><input type="checkbox" name="pick" value="${esc(i.path)}" ${bringing.picked.has(i.path) ? 'checked' : ''} ${busy || i.refusal ? 'disabled' : ''}><span class="b"><span class="t">${esc(i.path)}</span>${i.refusal ? `<span class="s">${esc(i.refusal)}</span>` : ''}</span><span class="w">${i.path.endsWith('/') ? `${files(i.files)}, ` : ''}${size(i.bytes)}</span></label>`;
  const group = ([kind, title, about]) => {
    const list = f.ignored.filter(i => i.kind === kind), rows = `<div class="rows">${list.map(row).join('')}</div>`;
    if (!list.length) return '';
    return kind === 'made' ? `<details class="picks" ${bringing.made ? 'open' : ''}><summary class="more">${title}, ${size(list.reduce((all, i) => all + i.bytes, 0))}</summary>${rows}</details>` : `<div class="picks"><b>${title}</b><small>${about}</small>${rows}</div>`;
  };
  return section('Git leaves these out. Take what the project needs', '', LEFT_OUT.map(group).join(''));
}

// pointed has the user say yes to each folder outside the project that its own files lead to.
function pointed(f, busy) {
  if (!f.pointed.length) return '';
  const what = kinds => kinds.map(k => k === 'memory' ? 'what Claude remembers' : k || 'other notes').join(', ');
  const row = p => `<label class="r pick"><input type="checkbox" name="folder" value="${esc(p.folder)}" ${bringing.taken.has(p.folder) ? 'checked' : ''} ${busy ? 'disabled' : ''}><span class="b"><span class="t">${esc(p.shown)}</span><span class="s">Would be taken as ${esc(what(p.kinds))}</span></span></label>`;
  return section('Folders outside the project', f.pointed.length, `<div class="picks"><small>The project’s own files lead to these. Tick one only if it holds this project’s notes. All that is in it is then copied to your notes.</small><div class="rows">${f.pointed.map(row).join('')}</div></div>`);
}

// warnings are what to know before it starts.
function warnings(f) {
  const say = (title, text, calm = 'calm') => `<div class="banner ${calm}"><b>${title}</b> ${text}</div>`, list = [];
  if (f.working) list.push(say('A session seems to work in this project now.', 'Best wait until it is done, and look again.', ''));
  if (f.problem) list.push(say('This folder may be behind.', `Its code server could not be asked, so qbs takes the folder as it is. ${esc(f.problem)}`, ''));
  for (const b of f.behind) list.push(say(`The folder is behind on ${esc(b.name)}.`, `The code server has ${newer(b)} that it lacks. Your project starts from the newer one.`));
  for (const b of f.apart) list.push(say(`${esc(b.name)} went two ways.`, `The folder has ${some(b.ahead, 'commit')} that the code server lacks, and the server has ${newer(b)} that the folder lacks. qbs takes the folder’s, and keeps the server’s as origin/${esc(b.name)}.`));
  if (f.largeFiles) list.push(say('It keeps large files with Git LFS.', 'They come along. To use them, Git LFS has to be installed here too.'));
  return list.join('');
}

function bringPlan(f) {
  const { steps, picked } = bringing, n = picked.size;
  const list = [['code', 'Copies its code and history', f.folder], n && ['files', 'Copies what you picked', some(n, 'item')],
    ['notes', 'Copies its notes', `${setup?.notes || '…'}/${bringing.name || f.name}`], ['memories', 'Has Claude remember here', 'Its settings for this project name the new place']].filter(Boolean);
  return list.map(([key, title, text], i) => {
    const { state, text:said } = steps[key] ?? {}, mark = { doing:'<span class="spin"></span>', done:CHECK, failed:'<span class="bad"></span>' }[state] ?? `<span>${i + 1}</span>`;
    const line = state === 'doing' ? said || (key === 'code' ? 'Copying. A long history can take minutes.' : 'Working on it…') : state === 'failed' ? `This did not work. ${said}` : said || text;
    return `<li class="${state ?? ''}">${mark}<span>${title}<small>${esc(line)}</small></span></li>`;
  }).join('');
}

function foundIt(f) {
  const { busy, failed, problem } = bringing, stuck = !!f.refusal;
  return `<form class="form" id="bring-form" autocomplete="off"><div class="found-it">${warnings(f)}
      <label class="fl"><b>Name</b><input name="name" id="bring-name" maxlength="100" spellcheck="false" value="${esc(bringing.name)}" ${busy ? 'disabled' : ''}><span id="bring-refusal" role="alert">${f.refusal || problem ? `<span class="bad" style="display:block">${esc(problem || f.refusal)}</span>` : ''}</span></label>
      ${comesAlong(f)}${pointed(f, busy)}${staysBehind(f)}${leftOut(f, busy)}
    </div><div class="do"><h2 class="sec">What Bring in does</h2><ol id="bring-plan" aria-live="polite">${bringPlan(f)}</ol>
      <button class="btn primary" id="bring-in" ${busy || stuck ? 'disabled' : ''}>${busy === 'bring' ? 'Bringing it in…' : busy ? 'Looking…' : failed || f.carriesOn ? 'Go on' : 'Bring in'}</button>
      <p>${failed ? 'What is ticked off stays. Going on starts from there.' : f.carriesOn ? 'An earlier try was not finished. It goes on from there.' : 'Nothing changes in the original. It stays where it is until you delete it yourself.'}</p></div></form>`;
}

// broughtIn says what came of it, and what is still to do.
function broughtIn(d) {
  const rows = [], add = (title, text) => rows.push(`<div class="r"><span class="b"><span class="t">${title}</span><span class="s">${text}</span></span></div>`);
  for (const b of d.behind) add(`${esc(b.name)} is the code server’s`, `It has ${newer(b)} that the folder did not have.`);
  for (const b of d.apart) add(`${esc(b.name)} went two ways`, `It is as in the folder, with ${some(b.ahead, 'commit')} that the code server lacks. The server’s ${newer(b)} are in origin/${esc(b.name)}. Have an agent bring them together.`);
  if (d.problem) add('Git cannot reach its code server from here yet', `${esc(d.problem)} Connect it in Setup, or have an agent look at it.`);
  else if (d.server) add('Connected', `Git reaches it on ${esc(d.server)} from here.`);
  if (d.texts) add(`${some(d.texts, 'link')} in the code ${d.texts === 1 ? 'is a small text file' : 'are small text files'} here`, 'Windows lets only some users make links. Git keeps them as links, so nothing is lost. If the project needs them, turn on Developer Mode in Windows and bring it in again under another name.');
  if (d.small) add('Large files that are not here yet', esc(d.small));
  if (d.left.length) add('Links that were not made here', few(d.left));
  if (d.stayed.length) add('Folders outside the project that were not taken as its notes', few(d.stayed));
  return section('What came of it', '', `<div class="rows">${rows.join('') || '<div class="none">All of it is here</div>'}</div>`);
}

// showBring draws the page, and keeps what the user is typing.
function showBring() {
  const box = $('bring-page');
  if (!box) return;
  const { found, done } = bringing, at = document.activeElement, id = box.contains(at) && at.id, caret = at?.selectionStart;
  const pick = box.contains(at) && (at.name === 'pick' || at.name === 'folder') && at.value;
  const html = bringTitle() + (done ? broughtIn(done) : found?.name ? foundIt(found) : askWhere());
  if (box.shown === html) return;
  box.innerHTML = box.shown = html;
  if (id && $(id)) { $(id).focus({ preventScroll:true }); if (caret != null && $(id).type === 'text') $(id).setSelectionRange(caret, caret); }
  else if (pick) box.querySelector(`[value="${CSS.escape(pick)}"]`)?.focus({ preventScroll:true });
}

let looks = 0;
// lookThere asks what there is at bringing.from.
async function lookThere() {
  const look = ++looks, now = bringing;
  now.busy = 'look'; now.problem = ''; now.taken = new Set(); showBring();
  const found = await askQbs('POST', '/api/bring/look', { from:now.from, name:'' });
  if (look !== looks || now !== bringing) return;
  now.busy = '';
  if (found.error || !found.name) { now.problem = found.error || found.refusal; showBring(); $('bring-from')?.focus(); return; }
  now.found = found; now.name = found.name;
  now.picked = new Set(found.ignored.filter(i => i.kind === 'settings' && !i.refusal).map(i => i.path));
  showBring();
  $('scroll').scrollTop = 0; $('bring-name')?.focus({ preventScroll:true });
}

async function bringIn() {
  const now = bringing;
  if (now.busy) return;
  Object.assign(now, { busy:'bring', steps:{}, failed:false, problem:'' }); showBring();
  let last = null;
  try {
    const res = await fetch('/api/bring', { method:'POST', headers:{ 'content-type':'application/json' }, body:JSON.stringify({ from:now.from, name:now.name, paths:[...now.picked], folders:[...now.taken] }) });
    if (!res.ok) throw new Error((await res.json()).error);
    for await (const line of lines(res)) {
      if (line.step) { now.steps[line.step] = line; now.failed = line.state === 'failed'; } else last = line;
      showBring();
    }
    if (!last && !now.failed) throw new Error('qbs stopped before it was done.');
  } catch (e) { now.failed = true; now.problem = e instanceof TypeError ? 'qbs stopped answering. Start it again.' : e.message; }
  now.busy = '';
  if (last?.refusal) { now.steps = {}; now.problem = last.refusal; }
  if (last?.project) { now.done = last; await load(); }
  showBring();
  if (now.done) { $('scroll').scrollTop = 0; $('open-brought')?.focus(); }
}

// bringClick does what the button b says, and reports whether it was one of these.
function bringClick(b) {
  const does = {
    bring:() => { if (bringing.done) bringing = empty(); go({ ...HOME, page:'bring' }).then(() => ($('bring-from') ?? $('bring-name'))?.focus()); $('scroll').scrollTop = 0; },
    'other-original':() => { looks++; bringing = empty({ from:bringing.from }); showBring(); $('bring-from').focus(); },
    'open-brought':() => { const { project } = bringing.done; bringing = empty(); go({ ...HOME, project }); $('scroll').scrollTop = 0; },
  }[b?.id];
  if (!does || b.id === 'other-original' && bringing.busy === 'bring') return false;
  does();
  return true;
}
let renamed = 0;
// bringInput takes what the user typed or ticked, and reports whether it was on this page.
function bringInput({ target }) {
  if (view.page !== 'bring') return false;
  if (target.name === 'from') bringing.from = target.value;
  else if (target.name === 'folder') bringing.taken[target.checked ? 'add' : 'delete'](target.value);
  else if (target.name === 'pick') { bringing.picked[target.checked ? 'add' : 'delete'](target.value); bringing.made = !!target.closest('details')?.open || bringing.made; showBring(); }
  else if (target.name === 'name') {
    bringing.name = target.value; bringing.steps = {}; bringing.failed = false; bringing.problem = '';
    clearTimeout(renamed);
    renamed = setTimeout(() => { if (bringing.name.trim() && !bringing.busy) lookAtName(); }, 500);
  }
  return true;
}
// lookAtName finds out whether the name is free, while the user may go on typing.
async function lookAtName() {
  const look = ++looks, now = bringing, name = now.name;
  const found = await askQbs('POST', '/api/bring/look', { from:now.from, name });
  if (look !== looks || now !== bringing || now.name !== name || now.busy || found.error || !found.name) return;
  now.found = found; showBring();
}
// bringSubmit starts what the form that was sent is for, and reports whether it was one of these.
function bringSubmit(form) {
  if (form.id === 'bring-where') { if (!bringing.busy) lookThere(); return true; }
  if (form.id === 'bring-form') { bringIn(); return true; }
  return false;
}
