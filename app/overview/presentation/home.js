// The workshop, which is Home with a lane for each project, and what a project's page has of its
// lane: the chat and the releases. index.html calls it, and it uses what index.html has: $, view,
// data, go, url, rows, section, square, work and waiting. What moves in a lane by itself comes from
// workshop.js: the elements qbs-now and qbs-say, and workshop with all lanes.

// fill gives box its HTML, and leaves it alone when that is the same.
const fill = (box, html) => { if (box && box.shown !== html) box.innerHTML = box.shown = html; };
const laneOf = name => workshop.lanes.get(name) ?? { workers:[], question:null, trouble:'', busy:false };
const TRIANGLE = '<span class="tri" aria-hidden="true"></span>', BOX = '<span class="box" aria-hidden="true"></span>';

// hosts says where the code of p is saved.
function hosts(p) {
  const at = (text, look = 'ok') => `<span class="host ${look}">${esc(text)}</span>`;
  const names = [...new Set(p.places.map(place => place.host))].filter(host => host !== 'This computer').sort((a, b) => (b === 'Forgejo') - (a === 'Forgejo'));
  if (!names.length) return p.onlyHere ? at('Only on this computer', 'bad') : '';
  return names.map((host, i) => at(`${i ? 'Copy on' : 'On'} ${host}`)).join('') + (names[0] === 'Forgejo' && !names.includes('GitHub') ? at('No GitHub copy', 'no') : '');
}

// home is the frame of the workshop. showHome fills it, so that what the user types or scrolls in
// a lane stays when something else on the page changes.
const home = () => '<div class="head" id="home-head"></div><div id="lanes" class="projects" role="group" aria-label="Lanes"></div><div id="home-rest"></div>';
const asRows = () => localStorage.getItem('qbs.lanes') === 'rows';

function showHome(bySize, count) {
  const lanes = $('lanes'), names = bySize.map(p => p.name);
  // Lanes keep the order they had when the page was opened, or one would move while the user is in it.
  const order = [...lanes.children].map(lane => lane.dataset.key).filter(name => names.includes(name));
  order.push(...names.filter(name => !order.includes(name)));
  workshop.keep(lanes, order.map(name => [name, `<section class="lane" data-project="${esc(name)}" aria-label="${esc(name)}"><header>${square(name, 'md')}<h2><a href="${esc(url({ ...HOME, project:name, page:'chat' }))}">${esc(name)}</a></h2><span class="at-work"></span></header>
    <div class="in-lane"><qbs-now project="${esc(name)}"></qbs-now><div class="upnext"></div></div><footer><qbs-served project="${esc(name)}" lane></qbs-served><div class="hosts"></div><qbs-say project="${esc(name)}"></qbs-say></footer></section>`]));
  lanes.classList.toggle('stacked', asRows());
  const ready = work().ready;
  for (const p of bySize) {
    const lane = [...lanes.children].find(lane => lane.dataset.key === p.name), left = count(p.name), next = ready.filter(i => i.project === p.name).slice(0, 3);
    lane.querySelector('h2 a').title = p.about;
    fill(lane.querySelector('.upnext'), !p.board ? '' : `<h3>Next in the backlog <span>${left}</span></h3>${next.map(i => `<a class="t" ${link(i)}>${esc(i.title)}</a>`).join('') || `<p class="none">${left ? 'Nothing is ready to start' : 'Nothing to do'}</p>`}`);
    fill(lane.querySelector('.hosts'), hosts(p));
  }
  if (!names.length) workshop.keep(lanes, [['none', `<div class="empty"><p>Every project gets a lane here, with a chat and its own workers.</p>${isNew() ? '<button class="btn primary" id="open-first">Get qbs ready</button>' : '<button class="btn primary" id="new-first">New project</button>'}</div>`]]);
  const w = work();
  fill($('home-rest'), `${waiting()}
    ${section('In progress', w.doing.length, w.doing.length ? `<div class="strip">${w.doing.map(card).join('')}</div>` : '<div class="rows"><div class="none">Nothing in progress</div></div>')}
    ${homeRest(w)}`);
  showLanes();
}

// showLanes brings what the page itself says of the lanes in line with workshop.lanes.
let heard = null;
function showLanes() {
  const all = data.projects.map(p => ({ name:p.name, ...laneOf(p.name) })), n = (count, one, many = `${one}s`) => `${count} ${count === 1 ? one : many}`;
  const questions = all.filter(l => l.question).length, checks = all.reduce((sum, l) => sum + workshop.checks(l), 0), stopped = all.filter(workshop.stopped).length, interrupted = all.filter(l => l.cutOff).length, busy = all.reduce((sum, l) => sum + workshop.working(l), 0), queued = all.reduce((sum, l) => sum + workshop.queued(l), 0);
  for (const mark of document.querySelectorAll('[data-marks]')) {
    const lane = laneOf(mark.dataset.marks), checks = workshop.checks(lane);
    fill(mark, [lane.question && `<span title="A question waits">${TRIANGLE}<span class="unseen">A question waits.</span></span>`, workshop.stopped(lane) && !lane.question && `<span title="The chat cannot go on">${TRIANGLE}<span class="unseen">The chat cannot go on.</span></span>`,
      lane.cutOff && !lane.question && `<span title="Work was interrupted">${TRIANGLE}<span class="unseen">Work was interrupted.</span></span>`,
      checks && `<span title="${n(checks, 'check waits', 'checks wait')}">${BOX}<span class="unseen">${n(checks, 'check waits', 'checks wait')} for you.</span></span>`].filter(Boolean).join(''));
  }
  for (const lane of $('lanes')?.children ?? []) if (lane.dataset.project) fill(lane.querySelector('.at-work'), workshop.doing(laneOf(lane.dataset.project)));
  fill($('lane-doing'), workshop.doing(laneOf(view.project)));
  const jump = (kind, mark, text) => `<button class="jump" data-jump="${kind}">${mark}${text}</button>`;
  const other = $('home-rest')?.querySelectorAll('.waiting .r').length;
  const waits = [questions && jump('question', TRIANGLE, `${n(questions, 'question waits', 'questions wait')} for you`), checks && jump('check', BOX, `${n(checks, 'check waits', 'checks wait')} for you`), stopped && jump('trouble', TRIANGLE, `${n(stopped, 'chat')} cannot go on`), interrupted && jump('cut-off', TRIANGLE, `Work was interrupted in ${n(interrupted, 'lane')}`)].filter(Boolean);
  const doing = [busy && `${n(busy, 'worker')} busy`, queued && `${n(queued, 'waits its turn', 'wait their turn')}`].filter(Boolean).join(', ') || 'Nobody working';
  const most = `<select id="at-once" aria-label="How many workers work at once">${Array.from({ length:12 }, (_, i) => `<option value="${i + 1}" ${i + 1 === workshop.atOnce ? 'selected' : ''}>${i + 1} at once</option>`).join('')}</select>`;
  const stop = busy || queued || all.some(l => l.busy || ['starting', 'running'].includes(l.served?.state)) ? '<button class="btn" id="stop-all">Stop all</button>' : '';
  // The line changes by itself, and a button in it keeps the keyboard all the same.
  const at = document.activeElement, key = ['jump', 'lanes'].find(k => k in (at?.dataset ?? {}));
  const held = at?.closest('#home-head') && (key ? `[data-${key}="${at.dataset[key]}"]` : at.id ? `#${at.id}` : at.closest('#saved') && '#saved a');
  fill($('home-head'), `<h1>Workshop</h1><p>${waits.join('') || '<span>No question waits for you</span>'}<span>${doing}</span>${workshop.atOnce ? most : ''}${stop}${other ? `<button class="jump other" data-jump="other">${n(other, 'other thing waits', 'other things wait')}</button>` : ''}</p>
    <span class="spacer"></span><span id="saved">${savedLine()}</span>${!all.length ? '' : `<span class="seg" role="group" aria-label="How lanes stand">${[['', 'Side by side'], ['rows', 'One under another']].map(([how, label]) => `<button data-lanes="${how}" aria-pressed="${asRows() === !!how}">${label}</button>`).join('')}</span>`}`);
  if (held && !at.isConnected) $('home-head').querySelector(held)?.focus({ preventScroll:true });
  // A screen reader hears of what is new, not of what waited when the page was opened.
  if (!data.projects.length || !workshop.lanes.size) return;
  if (heard !== null && questions > heard) say(`${n(questions, 'question waits', 'questions wait')} for you`);
  heard = questions;
}

// jumpTo goes to the next lane where something of kind waits, after the one that has the focus.
function jumpTo(kind) {
  const what = { question:'.ask .btn', check:'.card-w.waits', trouble:'.halt a', 'cut-off':'.halt button', other:'.waiting .r' }[kind], all = [...$('lists').querySelectorAll(what)];
  // One stop for each question, whatever the number of its answers.
  const stops = ['question', 'cut-off'].includes(kind) ? all.filter(b => !b.previousElementSibling) : all, last = stops.indexOf(jumpTo.last);
  const to = jumpTo.last = stops[(last + 1) % stops.length];
  // Not all that waits can be pressed, and the keyboard goes there all the same.
  if (to && !to.matches('a, button')) to.tabIndex = -1;
  (to?.closest('.lane') ?? to)?.scrollIntoView({ block:'nearest', inline:'nearest' });
  to?.focus();
}

document.addEventListener('change', async e => {
  if (e.target.id !== 'at-once') return;
  const why = await workshop.post('', 'at-once', { workers:+e.target.value });
  if (why) say(why);
  workshop.load();
});

// homeClick takes a click on something of this file, and says whether it did.
function homeClick(b) {
  if (b?.dataset.jump) jumpTo(b.dataset.jump);
  else if (b?.dataset.lanes !== undefined) { localStorage.setItem('qbs.lanes', b.dataset.lanes); $('lanes').classList.toggle('stacked', asRows()); showLanes(); $('home-head').querySelector(`[data-lanes="${b.dataset.lanes}"]`).focus(); }
  else if (b?.id === 'stop-all') { b.disabled = true; b.textContent = 'Stopping…'; workshop.post('', 'stop').then(why => { if (why) say(why); return workshop.load(); }); }
  else if (b?.id === 'new-first') $('new').click();
  else return false;
  return true;
}

// chatPage holds the chat of p, whose element does the rest. What stands in it goes beside the chat.
const chatPage = p => `<qbs-chat id="chat-of-${esc(p.name)}" project="${esc(p.name)}"><section><h2 class="sec">Code</h2><div class="hosts" id="chat-hosts"></div></section></qbs-chat>`;

const NO_HOST = '<span class="none">qbs found no Git repository</span>';

// releases is what went out of a project, or null until qbs said so.
let releases = null;
async function loadReleases() {
  const project = view.page === 'releases' && view.project;
  if (!project) return;
  let got;
  try { got = { project, list: JSON.parse(await get(`/api/releases/${encodeURIComponent(project)}`)) }; } catch (e) { got = { project, list:[], problem:e.message }; }
  if (view.project !== project) return;
  releases = got;
  const p = data.projects.find(p => p.name === project);
  if (p) fill($('releases'), releasesOf(p));
}
const releasesPage = () => '<div id="releases"></div>';
function releasesOf(p) {
  if (releases?.project !== p.name) return '<p class="none">Looking…</p>';
  const { list, problem } = releases, notes = data.notes.filter(n => n.project === p.name && n.path.startsWith('artifacts/releases/'));
  const row = r => `<div class="r"><span class="b"><span class="t">${esc(r.name)}</span>${r.about && r.about !== r.name ? `<span class="s">${esc(r.about)}</span>` : ''}</span><span class="w">${esc(day(r.at))}</span></div>`;
  return `${section('What went out, and when', '', problem ? `<p class="bad">${esc(problem)}</p>` : `<div class="rows">${list.map(row).join('') || '<div class="none">Nothing went out yet. Each version that has a tag in Git shows here.</div>'}</div>`)}
    ${notes.length ? section('Patch notes', notes.length, rows('patch-notes', notes, 20)) : ''}`;
}
