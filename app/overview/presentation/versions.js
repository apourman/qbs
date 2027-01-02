// What notes were: the versions of a note in the drawer, the deleted notes of a project, and
// bringing either back. index.html calls it, and it uses what index.html and notes.js have.

// past is the note whose versions show:
//   key     project/path
//   list    its versions, the latest first; id '' stands for no note
//   refusal why the note as it is now is not among them, or ''
//   at      the one that shows, and show how: then, now or whole
//   undo    what takes back the last change made here, or null
let past = null;

const clock = iso => `${capital(day(iso))}, ${new Date(iso).toLocaleTimeString(undefined, { hour:'2-digit', minute:'2-digit' })}`;
const versionsButton = d => d.error ? '' : '<button class="more" id="show-versions">Versions</button>';
const bringBackTo = (key, version) => askQbs('POST', `/api/bring-back/${enc(key)}`, { version });
// beside puts a link to its versions after the row of a page, since that opens by itself.
const beside = (d, row) => view.page === 'notes' && isPage(d.path) ? `<div class="pair">${row}<a class="more" href="${esc(url({ open:key(d), versions:'1' }))}" aria-label="Versions of ${esc(d.title)}">Versions</a></div>` : row;

// showVersions shows the versions of the open note, if the address says so.
function showVersions() {
  if (!view.versions || !view.open) { past = null; return false; }
  $('drawer').classList.add('wide');
  if (past?.key !== view.open) startPast(view.open);
  else if (past.seen !== opened?.text) loadPast(past); // somebody changed the note
  return true;
}
function startPast(key) {
  past = { key, list:null, refusal:'', problem:'', undo:null, seen:opened?.text };
  $('drawer').dataset.key = '';
  $('drawer').innerHTML = `<div class="write"><div class="dhead"><div class="row">${square(key.split('/')[0])}<span>${esc(calls(key.split('/')[0]))}</span><span class="num">${esc(pathOf(key))}</span><div class="spacer"></div>
      <button class="btn ghost" id="stop-versions">Back to reading</button><button class="btn ghost" id="close">Close ✕</button></div><h2>Versions of ${esc(opened?.title ?? titled(key))}</h2></div>
    <div class="banner" id="past-note" role="status" hidden></div><div id="past" class="past"></div></div>`;
  $('past').innerHTML = '<p class="blank">Looking…</p>';
  loadPast(past);
}
// loadPast reads the versions, and shows the one that says most: what changed last, or all of a
// note that is gone.
async function loadPast(now) {
  now.seen = opened?.text;
  const said = await askQbs('GET', `/api/versions/${enc(now.key)}`);
  if (past !== now) return;
  if (said.status !== 200) { now.problem = said.status === 404 ? 'This project is not there any more.' : said.error; now.list ??= []; drawPast(); return; }
  const shown = now.list?.[now.at], same = shown && now.at > 0 ? said.versions.findIndex(v => v.at === shown.at && v.id === shown.id) : -1;
  now.list = said.versions; now.refusal = said.refusal; now.part = null;
  if (same < 0) { const gone = now.list[0]?.id === '' && now.list.length > 1; now.at = gone ? 1 : 0; now.show = gone ? 'whole' : 'then'; } else now.at = same;
  drawPast();
  await loadPart(now);
}
async function loadPart(now) {
  const { list, at, show } = now, one = list[at], project = now.key.split('/')[0];
  if (!one) return;
  const between = (from, to) => askQbs('GET', `/api/version-changes/${enc(project)}?${new URLSearchParams({ from, to })}`);
  const said = await (show === 'whole' ? askQbs('GET', `/api/version/${enc(project)}/${one.id}`) : show === 'now' ? between(one.id, list[0].id) : between(list[at + 1]?.id ?? '', one.id));
  if (past !== now || now.list !== list || now.at !== at || now.show !== show) return;
  now.part = said;
  drawPart();
}

const what = (list, i) => list[i].id === '' ? 'Deleted' : i === list.length - 1 ? 'First version' : list[i + 1].id === '' ? 'Back again' : 'Changed';
function drawPast() {
  const now = past, { list, at } = now, name = pathOf(now.key);
  const note = now.problem ? `<span>${esc(now.problem)}</span>`
    : now.undo ? `<span>${esc(now.undo.said)}</span><button class="btn" id="undo-version">Undo</button>`
    : now.refusal ? `<span>${esc(now.refusal)}${list.length ? ' These are the ones from before.' : ''}</span>` : '';
  $('past-note').hidden = !note; $('past-note').classList.toggle('calm', !now.problem && !!now.undo);
  if ($('past-note').shown !== note) $('past-note').innerHTML = $('past-note').shown = note;
  $('past').hidden = !list.length && !!note;
  if (!list.length) { $('past').innerHTML = '<p class="blank">There are no versions of this note yet.</p>'; return; }
  const focus = $('past').contains(document.activeElement) && document.activeElement.dataset, one = list[at], now0 = list[0].id === one.id;
  const ways = [['then', 'What changed then'], !now0 && one.id && list[0].id && ['now', 'What changed since'], one.id && ['whole', 'The whole note']].filter(Boolean);
  if (!ways.some(([way]) => way === now.show)) now.show = 'then';
  $('past').innerHTML = `<ol class="when scroll" aria-label="Versions">${list.map((v, i) => `<li><button data-version="${i}" aria-pressed="${i === at}"><b>${clock(v.at)}</b><small>${what(list, i)}${i === 0 && v.id && !now.refusal ? ', as it is now' : ''}${v.path === name ? '' : `, when it was ${esc(v.path)}`}</small></button></li>`).join('')}</ol>
    <div class="then"><div class="bar"><span class="seg" role="group" aria-label="What to show">${ways.map(([way, label]) => `<button data-way="${way}" class="${way === now.show ? 'on' : ''}" aria-pressed="${way === now.show}">${label}</button>`).join('')}</span><div class="spacer"></div>
      ${!one.id ? '' : now0 && !now.refusal ? '<span class="as">This is the note as it is</span>' : '<button class="btn primary" id="bring-back">Bring this version back</button>'}</div>
    <div class="scroll" id="part" tabindex="0" role="region" aria-label="This version"></div></div>`;
  drawPart();
  if (focus) $('past').querySelector(focus.way ? `[data-way="${focus.way}"]` : `[data-version="${at}"]`)?.focus();
}
function drawPart() {
  const { part, show, key } = past;
  if (!$('part')) return;
  if (!part) { $('part').innerHTML = ''; return; }
  if (part.error) { $('part').innerHTML = `<p class="blank">${esc(part.error)}</p>`; return; }
  if (show === 'whole') {
    $('part').innerHTML = key.endsWith('.md') ? `<div class="md">${md(part.text.replace(/^---\n[\s\S]*?\n---[ \t]*(\n|$)/, ''), resolve)}</div>` : `<div class="diff">${esc(part.text)}</div>`;
    $('part').querySelectorAll('input').forEach(box => { box.disabled = true; });
    return;
  }
  const tag = { added:'ins', removed:'del', same:'span' }, some = part.changes.some(c => c.kind === 'added' || c.kind === 'removed');
  $('part').innerHTML = some ? `<p class="legend"><ins>New</ins> <del>Taken out</del></p><div class="diff">${part.changes.map(c => c.kind === 'skipped' ? '<span class="skipped">Unchanged text is left out here</span>' : `<${tag[c.kind]}>${esc(c.text)}</${tag[c.kind]}>`).join('')}</div>`
    : '<p class="blank">Only its name, spaces or line ends changed.</p>';
}

// bringBack makes the open note what version says, and offers to take that back.
async function bringBack(version, said) {
  const now = past;
  if (now.busy) return;
  now.busy = true;
  const done = await bringBackTo(now.key, version);
  now.busy = false;
  if (done.status === 200) { now.problem = ''; now.undo = { version:done.was, said }; } else now.problem = done.error;
  await load();
  if (past !== now) return;
  now.at = 0;
  await loadPast(now);
  ($('undo-version') ?? $('drawer')).focus();
}

// bin is what is deleted in a project, or of your own, as deletedNotes shows it.
let bin = null;
function deletedNotes(project) {
  if (bin?.project !== project) bin = { project, list:null, large:[], problem:'', undo:null };
  if (!(Date.now() - bin.at < 3000)) loadBin(bin);
  return `<div id="bin">${binRows()}</div>`;
}
async function loadBin(now) {
  now.at = Date.now();
  const said = await askQbs('GET', `/api/deleted-notes/${enc(now.project)}`);
  if (said.status === 200) { now.list = said.deleted; now.large = said.large; now.problem = ''; } else { now.problem = said.error; now.list ??= []; }
  drawBin();
}
function drawBin() { if ($('bin')) $('bin').innerHTML = binRows(); }
const megabytes = size => `${(size / (1 << 20)).toFixed(1)} MB`;
function binRows() {
  if (!bin.list) return '<p class="blank">Looking…</p>';
  const PLENTY = 40, all = more.has('bin'), list = all ? bin.list : bin.list.slice(0, PLENTY), to = path => esc(url({ open:`${bin.project}/${path}`, versions:'1' }));
  // Notes that went in one go can come back in one go.
  const together = at => bin.list.filter(d => d.at === at).length;
  const row = (d, i) => `${together(d.at) > 1 && list[i - 1]?.at !== d.at ? `<div class="r"><span class="b"><span class="t">${together(d.at)} notes went at once</span></span><span class="w">${clock(d.at)}</span><button class="btn" data-back-all="${esc(d.at)}">Bring all ${together(d.at)} back</button></div>` : ''}
    <div class="r ${together(d.at) > 1 ? 'one' : ''}"><a class="b" href="${to(d.path)}"><span class="t">${esc(d.path)}</span></a><span class="w">${clock(d.at)}</span><button class="btn" data-back="${esc(d.path)}" aria-label="Bring back ${esc(d.path)}">Bring back</button></div>`;
  return `${bin.problem ? `<div class="banner flat" role="alert">${esc(bin.problem)}</div>` : ''}${bin.undo ? `<div class="banner flat calm unsaved" role="status"><span>${esc(bin.undo.length === 1 ? `${bin.undo[0]} is back.` : `${bin.undo.length} notes are back.`)}</span>${bin.undo.length === 1 ? `<a class="btn" href="${esc(url({ open:`${bin.project}/${bin.undo[0]}` }))}">Open it</a>` : ''}<button class="btn" id="undo-back">Undo</button></div>` : ''}
    <div class="rows">${list.map(row).join('') || '<div class="none">Nothing was deleted since qbs keeps versions</div>'}</div>${bin.list.length > PLENTY ? `<button class="more" data-more="bin">${all ? 'Show fewer' : `Show ${bin.list.length - PLENTY} more`}</button>` : ''}
    <p class="aside">qbs looks at the notes every minute while it runs, and keeps what they were on this computer.${bin.project === LOOSE ? ' It keeps no versions of the pictures and other files beside them.' : ''}</p>
    ${bin.large.length ? `<h2 class="sec">Too big for versions <span class="c">${bin.large.length}</span></h2><p class="aside">qbs could not bring these back. It keeps text up to 4 MB and other files up to 1 MB. Once the versions of a project take 512 MB, it only adds files up to 100 KB.</p>
      <div class="rows">${bin.large.map(l => `<div class="r"><span class="b"><span class="t">${esc(l.path)}</span></span><span class="w">${megabytes(l.size)}</span></div>`).join('')}</div>` : ''}`;
}
// looseNotes is the page of the notes of no project.
const looseNotes = () => `<div class="title">${square(LOOSE, 'xl')}<div><h1>Your notes</h1><p>They belong to no project.</p></div><button class="btn" id="new-loose">New note</button></div>
  ${section(tabs('notes', view.notes ?? '', [['', `All ${data.loose.length}`], ['deleted', 'Deleted']]), '', view.notes === 'deleted' ? deletedNotes(LOOSE) : rows('loose', data.loose, 40))}`;
// putBack makes each of the notes at paths what version(path) says, and stops at the first that fails.
async function putBack(paths, version, back) {
  const now = bin, done = [];
  if (now.busy) return;
  now.busy = true; now.problem = '';
  let problem = '';
  for (const path of paths) {
    const said = await bringBackTo(`${now.project}/${path}`, version(path));
    if (said.status !== 200) { problem = `${path}: ${said.error}`; break; }
    done.push(path);
  }
  now.busy = false; now.undo = back && done.length ? done : null;
  await load();
  await loadBin(now);
  if (problem) { now.problem = problem; drawBin(); }
  ($('undo-back') ?? $('lists')).focus();
}

// lostRows are lines for the projects whose notes are all gone, until the user wants no more
// of one, which this browser remembers.
const left = () => { try { return JSON.parse(localStorage.getItem('qbs.lost')) ?? []; } catch { return []; } };
const remember = names => { try { localStorage.setItem('qbs.lost', JSON.stringify(names)); } catch {} };
function lostRows() {
  if (view.project || !data.lost) return [];
  // One whose notes came back is told of again when they go again.
  const hidden = left().filter(name => data.lost.includes(name));
  remember(hidden);
  return data.lost.filter(name => !hidden.includes(name)).map(name =>
    `<a class="r" href="${esc(url({ ...HOME, project:name, page:'notes', notes:'deleted' }))}" data-lost="${esc(name)}">${square(name)}<span class="b"><span class="t">The notes of ${esc(name)} are gone</span><span class="s">qbs has versions of them</span></span><span class="w"></span><span class="btn">Look</span></a>`);
}
// hideLost takes that line away.
const hideLost = name => !data.lost?.includes(name) || left().includes(name) ? '' : `<button class="btn" id="leave-lost" data-name="${esc(name)}">Hide this in the workshop</button>`;
const lostProject = name => `<div class="title">${square(name, 'xl')}<div><h1>${esc(name)}</h1><p>Its notes are not there any more. If they are on a disk that is not connected, connect it. Otherwise bring them back here.</p></div>${hideLost(name)}</div>${section('Deleted notes', '', deletedNotes(name))}`;

// willComeBack says in box whether the note could be brought back once it is deleted.
async function willComeBack(key, box) {
  const said = await askQbs('GET', `/api/versions/${enc(key)}`);
  box.textContent = said.status === 200 && !said.refusal && said.versions[0]?.id ? `You can bring it back later, under Deleted in ${key.startsWith(`${LOOSE}/`) ? 'your notes' : 'this project’s notes'}.`
    : `qbs cannot bring it back. ${said.refusal || said.error || ''}`;
}

// pastClick does what the button b says, and reports whether it was one of these.
function pastClick(b) {
  const { version, way, back, backAll } = b?.dataset ?? {};
  if (version || way) {
    if (version) past.at = Number(version); else past.show = way;
    past.part = null; drawPast(); loadPart(past);
  } else if (back) putBack([back], path => bin.list.find(d => d.path === path).id, true);
  else if (backAll) { const went = bin.list.filter(d => d.at === backAll); putBack(went.map(d => d.path), path => went.find(d => d.path === path).id, true); }
  else if (b?.id === 'undo-back') putBack(bin.undo, () => '', false);
  else if (b?.id === 'leave-lost') { remember([...left(), b.dataset.name]); go(HOME); }
  else if (b?.id === 'show-versions') go({ versions:'1' }).then(() => $('drawer').focus());
  else if (b?.id === 'stop-versions') go({ versions:'' }).then(() => ($('show-versions') ?? $('drawer')).focus());
  else if (b?.id === 'bring-back') { const one = past.list[past.at]; bringBack(one.id, `This is again the note of ${clock(one.at)}.`); }
  else if (b?.id === 'undo-version') bringBack(past.undo.version, past.undo.version ? 'The note is what it was before.' : 'The note is deleted again.');
  else return false;
  return true;
}
// pastKey leaves the versions with Escape, and reports whether it did.
function pastKey(e) {
  if (!view.versions || !view.open || e.key !== 'Escape' || e.target === $('q') || !$('results').hidden) return false;
  if (opened?.error) go({ open:'' }); else pastClick({ id:'stop-versions', dataset:{} });
  return true;
}
window.addEventListener('focus', () => { if ($('bin')) loadBin(bin); });
