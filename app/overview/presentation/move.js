// Moving a project's notes from its code folder to the notes folder. index.html calls it, and
// it uses what index.html and notes.js have: $, view, data, askQbs, asking, load.

// place is what qbs last said about where the notes of a project are, and what came of the
// last press there.
let place = { project:'', body:'', now:null, said:'', failed:false, busy:'' };

async function loadPlace() {
  const project = view.project;
  if (!project) return;
  if (place.project !== project) place = { project, body:'', now:null, said:'', failed:false, busy:'' };
  if (place.busy) return;
  const now = await askQbs('GET', `/api/notes-place/${enc(project)}`), body = JSON.stringify(now);
  if (place.project !== project || body === place.body) return;
  place.body = body; place.now = now.error ? null : now;
  showPlace();
}
// showPlace changes only what is said here, so that the rest of the page stays under the
// user's hands.
function showPlace() {
  const p = data.projects.find(p => p.name === place.project), focus = document.activeElement?.id;
  if (!p || !$('move-way')) return;
  $('move-way').innerHTML = moveButton(p); $('move-notice').innerHTML = moveNotice(p);
  if (focus && !document.activeElement?.id) $(focus)?.focus({ preventScroll:true });
}

const files = (n, one = '', more = one) => `${n} file${n === 1 ? '' : 's'}${n === 1 ? one : more}`;
const size = bytes => bytes < 1024 ? 'less than 1 KB' : bytes < 1024 ** 2 ? `${(bytes / 1024).toFixed(1)} KB` : bytes < 1024 ** 3 ? `${(bytes / 1024 ** 2).toFixed(1)} MB` : `${(bytes / 1024 ** 3).toFixed(1)} GB`;
const listed = paths => `${paths.slice(0, 3).map(esc).join(', ')}${paths.length > 3 ? ` and ${paths.length - 3} more` : ''}`;
const placeOf = p => place.project === p.name ? place : { now:null };

// moveButton stands beside where the notes are, when they can leave the code folder.
const moveButton = p => placeOf(p).now?.state === 'beside' ? '<button class="more" id="move-notes">Move…</button>' : '';

// moveNotice says what is still to do about the old folder, and what came of the last press.
function moveNotice(p) {
  const { now, said, failed, busy } = placeOf(p), result = `<p id="move-said" role="status" ${said ? '' : 'hidden'} ${failed ? 'class="bad"' : ''}>${esc(said ?? '')}</p>`;
  if (now?.state === 'beside' && now.cutOff && !said) return `<div class="moved"><p class="bad">An earlier move was not finished. The notes are where they were, and you can start it again.</p></div>`;
  if (now?.state !== 'moved') return said ? `<div class="moved">${result}</div>` : '';
  return `<div class="moved">${result}<p><b>The old notes are still with the code.</b> ${files(now.files)}, ${size(now.bytes)}. An agent with an older qbs, or with none, still uses them. What it writes there is added to your notes before you delete them.</p>
    ${now.changed.length ? `<p class="bad">Written there since the move: ${listed(now.changed)}</p>` : ''}
    ${now.refusal ? `<p class="bad">${esc(now.refusal)}</p>` : ''}
    <div><button class="btn" id="move-back" ${busy ? 'disabled' : ''}>${busy === 'back' ? 'Going back…' : 'Go back'}</button><button class="btn" id="delete-old" ${busy ? 'disabled' : ''}>Delete the old notes…</button></div></div>`;
}

// change asks qbs to do what is said there, shows it, and returns why it did not, or ''.
async function changePlace(does, words, body = {}) {
  const at = place;
  at.busy = does; at.said = ''; showPlace();
  const done = await askQbs('POST', `/api/notes-place/${enc(at.project)}/${does}`, body), problem = done.error || done.refusal || '';
  at.busy = ''; at.failed = !!problem;
  if (!problem) at.said = words(done);
  at.body = ''; at.now = null; // what it said is old now
  await load(); await loadPlace();
  return problem;
}

function askMove() {
  const now = place.now;
  if (now.refusal) { place.said = now.refusal; place.failed = true; showPlace(); return; }
  asking('Move the notes out of the code folder?', `<dl class="kv"><dt>From</dt><dd>${now.beside.map(at => esc(at) + (now.links[at] ? `, a link to ${esc(now.links[at])}` : '')).join('<br>')}</dd><span></span><dt>To</dt><dd>${esc(now.home)}</dd><span></span><dt>Copies</dt><dd>${files(now.files)}, ${size(now.bytes)}</dd><span></span></dl>
    ${now.working ? `<p class="bad">A session seems to work in this project now: something was written ${ago(now.last)}. Best wait until it is done.</p>` : ''}
    <p>qbs copies the notes, compares every file, and then uses the new place. The old folder stays until you delete it, and until then you can go back.${Object.keys(now.links).length ? ` Links in the code folder are followed${now.here ? `, and ${files(now.here, ' that is', ' that are')} there already ${now.here === 1 ? 'stays' : 'stay'} as ${now.here === 1 ? 'it is' : 'they are'}` : ''}.` : ''}</p>
    ${now.tracked ? `<p>The project’s Git keeps ${files(now.tracked)} of these. Once you delete the old notes, Git shows them as deleted until that is committed.</p>` : ''}`, 'Move', () => {
    $('ask').querySelector('.primary').textContent = 'Copying and comparing…';
    return changePlace('move', d => `Moved. qbs compared ${files(d.compared)}, dates included, and all are the same${d.relinked ? ` but for links in ${files(d.relinked)}, which lead to the new place now` : ''}.`)
      .then(problem => { if (problem) $('ask').querySelector('.primary').textContent = 'Move'; return problem; });
  });
}

function askDeleteOld() {
  const now = place.now;
  asking('Delete the old notes?', `<p>What is beside the code, ${files(now.files)}, ${size(now.bytes)}, is deleted from this computer. Your notes stay in ${esc(now.home)}. After this you cannot go back.</p>
    <dl class="kv"><dt>Deletes</dt><dd>${now.beside.map(at => esc(at) + (now.links[at] ? ' (only the link)' : '')).join('<br>')}</dd><span></span></dl>
    ${now.changed.length ? `<p>Written there since the move, so your notes get it first, beside what is there: ${listed(now.changed)}</p>` : ''}
    ${now.missing.length ? `<p class="bad">Not in the notes folder any more, so gone for good then: ${listed(now.missing)}</p>` : ''}
    ${now.working ? `<p class="bad">A session seems to work in this project now: something was written ${ago(now.last)}. Best wait until it is done.</p>` : ''}`, 'Delete', () =>
    changePlace('delete-old', d => `The old notes are deleted.${d.brought ? ` ${files(d.brought)} written there since the move came along first.` : ''}`, { missing:now.missing }));
}

// moveClick does what the button b says, and reports whether it was one of these.
function moveClick(b) {
  const does = {
    'move-notes': askMove, 'delete-old': askDeleteOld,
    'move-back': async () => {
      const problem = await changePlace('back', d => `The project uses its old folder again.${d.brought ? ` ${files(d.brought)} written since the move came along.` : ''}${d.left ? ` Still in the notes folder: ${d.left.join(', ')}` : ''}`);
      if (problem) { place.said = problem; showPlace(); }
    },
  }[b?.id];
  if (!does) return false;
  does();
  return true;
}
