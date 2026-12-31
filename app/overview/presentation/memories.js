// Where Claude keeps what it remembers about a project, and having it do so with the project's
// notes. index.html calls it, and it uses what index.html, notes.js and move.js have.

// recalled is what qbs last said about the memories of a project, and what came of the last press.
let recalled = { project:'', body:'', now:null, said:'', failed:false };

async function loadMemories() {
  const project = view.project;
  if (!project) return;
  if (recalled.project !== project) recalled = { project, body:'', now:null, said:'', failed:false };
  const at = recalled, now = await askQbs('GET', `/api/memories/${enc(project)}`), body = JSON.stringify(now);
  if (recalled !== at || body === at.body) return;
  at.body = body; at.now = now.error ? null : now;
  showMemories();
}
// showMemories changes only what is said here, as showPlace does.
function showMemories() {
  const p = data.projects.find(p => p.name === recalled.project), focus = document.activeElement?.id;
  if (!p || !$('memory-notice')) return;
  $('memory-notice').innerHTML = memoryNotice(p);
  if (focus && !document.activeElement?.id) $(focus)?.focus({ preventScroll:true });
}

function memoryNotice(p) {
  const { now, said, failed } = recalled.project === p.name ? recalled : {};
  if (!now || now.state === 'none' && !said) return '';
  const press = (id, label) => `<button class="btn" id="${id}">${label}</button>`, all = now.state === 'notes';
  const words = [
    said && `<p id="memory-said" role="status" ${failed ? 'class="bad"' : ''}>${esc(said)}</p>`,
    now.state === 'own' && !now.unseen && (now.linked ? '<p>Claude reaches these through a link. It reads them that way, but may refuse to write.</p>'
      : `<p>Claude keeps these in ${now.forAll ? 'one folder for all your projects' : 'a folder of its own'}, not with the notes: ${esc(now.now)}</p>`),
    now.others.length && (now.state === 'own' || now.old) && `<p class="bad">${sharedFolder(now)}</p>`,
    all && `<p>Claude keeps these with the notes.${now.old ? ` The old ones are still there too, ${files(now.files)}: ${esc(now.old)}` : ''}</p>`,
    now.changed.length && `<p class="bad">Written in the old folder since: ${listed(now.changed)}</p>`,
    all && now.settings.length && '<p class="bad">Claude does not use them in every worktree yet.</p>',
    (all || now.unseen) && now.refusal && `<p class="bad">${esc(now.refusal)}</p>`,
  ].filter(Boolean).join('');
  const buttons = [
    now.state === 'own' && !now.unseen && press('keep-memories', now.linked ? 'Let Claude write them…' : 'Keep them with the notes…'),
    all && now.changed.length && press('bring-memories', 'Add those to the notes'),
    all && now.settings.length && press('keep-memories', 'Use them there too…'),
    now.back && press('old-memories', 'Go back…'),
    now.old && !now.others.length && press('delete-memories', 'Delete the old ones…'),
  ].filter(Boolean).join('');
  return `<div class="moved">${words}${buttons && `<div>${buttons}</div>`}</div>`;
}

// sharedFolder says who else Claude has the folder for that the memories are or were in.
const sharedFolder = now => `Claude has ${now.state === 'own' ? 'that' : 'the old'} folder for ${esc(now.others.join(', '))} too, so what is in it can be theirs. qbs ${now.state === 'own' ? 'copies all of it, and never deletes it' : 'never deletes it'}.`;

// changeMemories asks qbs to do what is said there, shows it, and returns why it did not, or ''.
async function changeMemories(does, words, body = {}) {
  const at = recalled, done = await askQbs('POST', `/api/memories/${enc(at.project)}/${does}`, body), problem = done.error || done.refusal || '';
  at.failed = !!problem; at.said = problem ? '' : words(done); at.body = '';
  await load(); await loadMemories();
  return problem;
}

const settingLines = now => now.settings.map(s => `<p class="setting">${esc(s.file)}${s.new ? ', a new file' : ''}${s.git ? ', so that Git leaves that file out of the project' : ''}<code>${esc(s.line)}</code>${s.was ? `in the place of ${esc(s.was)}` : ''}</p>`).join('');

function askKeepMemories() {
  const { now } = recalled, moves = now.state === 'own' && !now.linked;
  if (now.refusal) { recalled.said = now.refusal; recalled.failed = true; showMemories(); return; }
  asking(now.state === 'notes' ? 'Have Claude use them in every worktree?' : 'Keep what Claude remembers with the notes?', `${moves ? `<dl class="kv"><dt>From</dt><dd>${esc(now.now)}</dd><span></span><dt>To</dt><dd>${esc(now.home)}</dd><span></span><dt>Copies</dt><dd>${files(now.files)}, ${size(now.bytes)}</dd><span></span></dl>` : ''}
    ${moves && now.forAll ? '<p class="bad">That is one folder for all your projects, so this copies all of it, and qbs then saves it with the notes of this project. qbs never deletes it.</p>' : ''}
    ${now.others.length ? `<p class="bad">${sharedFolder(now)}</p>` : ''}
    <p><b>What changes, for this project alone</b></p>${settingLines(now)}
    ${moves ? '<p>qbs copies and compares every file first. The old folder stays until you delete it.</p>' : ''}<p>You can go back, and then the settings are as they were.</p>
    ${moves && now.working ? '<p class="bad">A session seems to work in this project now. It goes on using the old folder until it ends.</p>' : ''}`, 'Change', () =>
    changeMemories('keep', d => `Done.${d.compared ? ` qbs compared ${files(d.compared)}, and all are the same.` : ''} A session that runs now goes on as before until it ends.`));
}

function askOldMemories() {
  const { now } = recalled;
  asking('Put Claude’s settings back?', `<p>They will be as they were before qbs changed them. What Claude remembers is copied back first, with what it wrote since, and leaves the notes.</p>
    ${now.working ? '<p class="bad">A session seems to work in this project now. It goes on using the notes until it ends.</p>' : ''}`, 'Go back', () =>
    changeMemories('back', d => `Claude’s settings are as they were.${d.brought ? ` ${files(d.brought)} written since came along.` : ''}${d.left ? ` Still with the notes: ${d.left.join(', ')}` : ''}${d.others ? ` Left as they are, since they name another folder by now: ${d.others.join(', ')}` : ''}`));
}

function askDeleteMemories() {
  const { now } = recalled;
  asking('Delete the old ones?', `<p>What is in ${esc(now.old)}, ${files(now.files)}, is deleted from this computer. What is with the notes stays, and you can still go back.</p>
    ${now.changed.length ? `<p>Written there since, so your notes get it first: ${listed(now.changed)}</p>` : ''}
    ${now.missing.length ? `<p class="bad">Not with the notes any more, so gone for good then: ${listed(now.missing)}</p>` : ''}
    ${now.working ? '<p class="bad">A session seems to work in this project now, and may still use them. Best wait until it is done.</p>' : ''}`, 'Delete', () =>
    changeMemories('delete-old', d => `The old ones are deleted.${d.brought ? ` ${files(d.brought)} written there since came along first.` : ''}`, { missing:now.missing }));
}

// memoryClick does what the button b says, and reports whether it was one of these.
function memoryClick(b) {
  const does = {
    'keep-memories': askKeepMemories, 'old-memories': askOldMemories, 'delete-memories': askDeleteMemories,
    'bring-memories': async () => {
      // Lines that settings still lack are shown first, and wait for a yes.
      if (recalled.now.settings.length) return askKeepMemories();
      const problem = await changeMemories('keep', () => 'Added. Where both places had changed one, both are kept.');
      if (problem) { recalled.said = problem; showMemories(); }
    },
  }[b?.id];
  if (!does) return false;
  does();
  return true;
}
