// Where the notes are saved besides this computer: the rows of it on Setup and Home, and the
// page of what is saved and what is not. index.html calls it, and it uses what index.html,
// notes.js and versions.js have.

// saving is how it goes, as /api/saving has it. It is null until qbs said so. After a change
// qbs saves at once, so the page looks a few times: looksSaving more.
let saving = null, asksSaving = 0, looksSaving = 0, lookingSaving = 0;
const followSaving = () => { looksSaving = 8; return loadSaving(); };
async function loadSaving() {
  const ask = ++asksSaving;
  clearTimeout(lookingSaving);
  if (looksSaving > 0) { looksSaving--; lookingSaving = setTimeout(loadSaving, 1000); }
  let got = null;
  try { got = JSON.parse(await get('/api/saving')); } catch {}
  if (ask !== asksSaving || !got || JSON.stringify(got) === JSON.stringify(saving)) return;
  const was = JSON.stringify(savingHome());
  saving = got;
  if (view.page === 'setup') showSetup();
  if (view.page === 'new') showPlan();
  if (view.page === 'back') showBack();
  // Drawing the lists anew would take a button from under somebody, so only where they differ.
  if (view.page === 'saving' || !view.page && !view.project && JSON.stringify(savingHome()) !== was) render();
  else showSaved();
}
const SAVED = { forgejo:['in Forgejo', 'Forgejo'], github:['on GitHub', 'GitHub'] };
const savingAt = name => saving?.places.find(p => p.place === name);
const savedIn = () => saving?.places.filter(p => p.on) ?? [];
// offers reports whether a place is on that has only the projects that the user said yes to.
const offers = () => savedIn().some(p => !p.here);
// onlyHere says that no part of the notes is on another computer, as far as qbs knows.
const onlyHere = () => !currentSave() && !offers() ? `${data.saved.length ? `The notes in ${setup.notes}` : 'Your notes'} are on this computer only.` : '';
const lookAt = '/?page=saving';
const lastSaved = p => p.saved ? `Last saved ${ago(p.saved)}.` : 'Nothing was saved there yet.';
// newestSave is when anything was last saved, by qbs or by a script of the user's.
const newestSave = () => [currentSave()?.at, ...savedIn().map(p => p.saved)].filter(Boolean).sort((a, b) => new Date(b) - new Date(a))[0];
const savedLine = () => data.saved.some(failing) || savedIn().some(p => p.attention) ? `<a class="more" style="padding:0" href="${lookAt}">Saving needs attention</a>` : newestSave() ? `<a class="more" style="padding:0" href="${lookAt}">Notes saved ${ago(newestSave())}</a>` : '';
// showSaved brings the line in the header up to date, on a page that stays as it is.
function showSaved() {
  const box = $('saved'), line = savedLine();
  if (!box || box.innerHTML === line) return;
  const held = box.contains(document.activeElement);
  box.innerHTML = line;
  if (held) box.querySelector('a')?.focus({ preventScroll:true });
}
// folded has one line for a folder that is not the project's own, whose answer counts for all in it.
const folded = list => list.filter((l, i) => !l.away || list.findIndex(o => o.away && o.path.split('/')[0] === l.path.split('/')[0]) === i)
  .map(l => l.away ? { ...l, files:list.filter(o => o.away && o.path.split('/')[0] === l.path.split('/')[0]).length } : l);
const seemKeys = c => folded(c.leftOut.filter(l => !l.chosen));

// savingHome are the lines about it that wait for the user on Home.
function savingHome() {
  if (!saving) return { first:[], last:[] };
  const line = (title, text, end) => `<div class="r">${square('')}<span class="b"><span class="t">${esc(title)}</span><span class="s">${esc(text)}</span></span><span class="w"></span>${end}</div>`;
  const look = `<a class="btn" href="${lookAt}">Look</a>`;
  const first = savedIn().filter(p => p.attention).map(p => line(`Your notes are not saved ${SAVED[p.place][0]}`, `${p.problem} ${lastSaved(p)}`, look));
  if (saving.problem) first.unshift(line('qbs does not know whether your notes are saved', saving.problem, look));
  const n = savedIn().length ? saving.projects.reduce((sum, c) => sum + seemKeys(c).reduce((n, l) => n + (l.files ?? 1), 0), 0) : 0;
  const last = n ? [n === 1 ? line('A file is only on this computer', `qbs did not save it, since it may hold a key or a password, or is not in the project's own folder`, look) : line(`${n} files are only on this computer`, `qbs did not save them, since they may hold a key or a password, or are not in the project's own folder`, look)] : [];
  if (offers()) for (const c of saving.projects.filter(c => !c.online)) last.push(line(`Save ${c.project === LOOSE ? 'your own notes' : `the notes of ${c.project}`} online?`, 'Until you say so, they stay on this computer',
    `<button class="btn" data-online="yes" data-of="${esc(c.project)}">Save them</button><button class="btn" data-online="no" data-of="${esc(c.project)}">Keep them here</button><span class="bad" role="alert" hidden></span>`));
  return { first, last };
}

// placeRow is how saving in a place that is on goes.
function placeRow(con, p, end, open = '') {
  const [there, name] = SAVED[p.place];
  const text = p.problem ? [`${p.problem}`, `${lastSaved(p)}${p.saved ? ' What changed since is only on this computer.' : ''}`]
    : [`${p.repository ? `In ${p.repository}, which is private.` : 'It begins in a moment.'} ${p.saved ? lastSaved(p) : ''}`];
  return con(p.attention || p.problem ? 'bad' : 'ok', `Your notes ${there}`, text, `${p.url && !p.problem ? `<a class="btn" href="${esc(p.url)}" target="_blank" rel="noopener" aria-label="Open them in ${name}">Open</a>` : ''}${end}`, open);
}

// savingRows are the rows on Setup. They get what the page builds rows from, and connectGitHub,
// which makes the row for who has no GitHub connected.
function savingRows(con, button, form, connectGitHub) {
  if (!saving) return [];
  if (saving.problem) return [con('bad', 'Saving your notes', saving.problem)];
  const forgejo = savingAt('forgejo'), github = savingAt('github'), list = [];
  const off = p => form(`stop-${p.place}`, () => `<p><b>Stop saving your notes ${SAVED[p.place][0]}?</b><br><small>What was saved there stays there. You can turn it on again.</small></p>`, 'Stop saving', 'Stopping…');
  for (const p of [forgejo, github]) {
    const [there, name] = SAVED[p.place], turnOn = button(`save-${p.place}`, 'Turn on', p.place === 'github' ? 'primary' : '');
    if (p.on) list.push(placeRow(con, p, button(`stop-${p.place}`, 'Turn off'), off(p)));
    else if (p.connected) list.push(con('no', p.place === 'github' && onlyHere() ? 'Online backup' : `Your notes ${there}`, p.place === 'github' && onlyHere() ? `${onlyHere()} qbs can save them in a private repository on GitHub.` : `They are not saved ${there}.`, turnOn, savingForm(p, name, form)));
  }
  // Without settings qbs does not know which folder that would be about.
  if (!github.connected && !github.on && !setup.settingsProblem) list.push(connectGitHub(onlyHere() ? 'Online backup' : 'Your notes on GitHub', `${onlyHere() || 'They are not saved on GitHub.'} qbs can save them in a private repository on GitHub.`));
  list.push(`<div class="con"><div><span class="mark"></span><span>${savedIn().length ? `<a class="more" style="padding:0" href="${lookAt}">What is saved, and what is not</a><br>` : ''}<button type="button" class="more" style="padding:0" data-page="back">Get everything back, and what no copy has</button></span></div></div>`);
  return list;
}

// foreign is who the code of a project belongs to when that is not the user, or ''.
function foreign(name) {
  const at = data.projects.find(p => p.name === name)?.places.find(at => at.host === 'GitHub'), owner = at?.name.split('/')[0] ?? '';
  return owner && setup?.github.account && owner.toLowerCase() !== setup.github.account.toLowerCase() ? owner : '';
}
const savingValues = what => {
  if (!what.startsWith('save-') || !saving) return null;
  const values = { repository: 'qbs-notes' };
  for (const c of saving.projects) values[`of ${c.project}`] = c.online ? c.online === 'yes' : !foreign(c.project);
  return values;
};
function savingForm(p, name, form) {
  const tick = c => `<label><input type="checkbox" name="of ${esc(c.project)}" id="edit-of-${esc(c.project)}" ${edit.values[`of ${c.project}`] ? 'checked' : ''}><span>${esc(calls(c.project))}${foreign(c.project) ? `<small>Its code belongs to ${esc(foreign(c.project))}</small>` : c.online === 'no' ? '<small>You kept it on this computer before</small>' : ''}</span></label>`;
  return form(`save-${p.place}`, () => p.here ? '<p><small>qbs saves the notes of every project there, in a private repository. Nothing leaves this computer.</small></p>'
    : `<fieldset class="fl"><legend>Which notes may leave this computer?</legend><small>Untick what belongs to someone else. Nothing of it is sent, not even its name.</small><div class="ticks">${saving.projects.map(tick).join('')}</div></fieldset>
      <label class="fl"><b>Repository</b><input id="edit-repository" name="repository" required maxlength="100" autocomplete="off" spellcheck="false" value="${esc(edit.values.repository)}"><small>qbs makes it, for you alone. If you have one with this name, it is used if it is private, and what is in it stays.</small></label>
      <p><small>Before each time, qbs asks ${name} whether the repository is still private, and sends nothing if not. Files that seem to hold a key or a password stay here.</small></p>`, 'Turn on', 'Turning on…');
}
// saveSaving sends such a form, and returns why it was refused, or ''.
function saveSaving({ what, values }) {
  const [does, place] = what.split('-');
  if (does === 'stop') return post('/api/saving/off', { place });
  const online = savingAt(place).here ? {} : Object.fromEntries(Object.entries(values).filter(([k]) => k.startsWith('of ')).map(([k, v]) => [k.slice(3), v]));
  return post('/api/saving/on', { place, repository: values.repository, online });
}
const isSaving = what => /^(save|stop)-(forgejo|github)$/.test(what);

// savingPage says what is saved and what is not.
function savingPage() {
  const top = '<div class="title"><div><h1>Saved notes</h1><p>Where your notes are besides this computer, and what is only here.</p></div></div>';
  if (!saving) return `${top}<p class="blank">Looking…</p>`;
  const con = (state, name, text, end = '') => `<div class="con"><div>${mark(state)}<span><b>${name}</b>${[text].flat().map(t => `<small>${esc(t)}</small>`).join('')}</span>${end}</div></div>`;
  const places = saving.places.map(p => p.on ? placeRow(con, p, p.again ? `<button class="btn primary" data-saving="again" data-place="${p.place}">Begin again there</button>` : p.problem ? `<button class="btn" data-saving="now">Try again</button>` : '')
    : con('no', `Your notes ${SAVED[p.place][0]}`, `They are not saved ${SAVED[p.place][0]}.`, '<button class="btn" data-to="setup">Open Setup</button>'));
  const of = pick => saving.projects.flatMap(c => pick(c).map(l => ({ ...l, project:c.project })));
  const keys = of(seemKeys), chosen = of(c => folded(c.leftOut.filter(l => l.chosen))), large = of(c => c.large);
  const said = l => finding(l) + (l.files > 1 ? `, and ${l.files - 1} more in this folder` : ''), finding = l => l.closed ? 'qbs cannot look into this kind of file' : l.found.map(f => `${capital(f.what)}${f.line ? `, line ${f.line}` : ''}`).slice(0, 3).join('; ') + (l.found.length > 3 ? `, and ${l.found.length - 3} more` : '');
  const file = (l, text, end) => `<div class="r">${square(l.project)}<a class="b" ${link({ project:l.project, path:l.path })}><span class="t">${esc(l.path)}</span><span class="s">${esc(text)}</span></a><span class="w"></span>${end}</div>`;
  const settle = (l, save, label) => `<button class="btn" data-settle="${save}" data-away="${save && l.away ? 'yes' : ''}" data-of="${esc(l.project)}" data-path="${esc(l.path)}" data-id="${esc(l.id)}">${label}</button>`;
  const project = c => {
    const sent = c.sent.map(s => `<a class="more" href="${esc(s.url)}" target="_blank" rel="noopener">${SAVED[s.place][1]}</a>`).join(''), off = c.online === 'no';
    return `<div class="tg">${square(c.project)}<span><b>${esc(calls(c.project))}</b><small>${off ? c.sent.some(s => !savingAt(s.place).here) ? 'Stays on this computer from now on. What was saved before is still there, and you can delete it there.' : 'Stays on this computer' : c.online ? 'May be saved online' : 'Stays on this computer until you choose'}</small></span><span class="where">${sent}</span><input class="sw" type="checkbox" role="switch" aria-label="Save the notes of ${esc(calls(c.project))} online" name="online" data-of="${esc(c.project)}" ${c.online === 'yes' ? 'checked' : ''}></div>`;
  };
  return `${top}${saving.problem ? `<div class="banner flat" role="alert">${esc(saving.problem)}</div>` : ''}<div class="banner flat" id="saving-refusal" role="alert" hidden></div>
    ${section('Where they are saved', '', `<div class="cons">${places.join('')}</div>`)}
    ${keys.length ? section('May hold a key or a password', keys.length, `<p class="aside">qbs did not save these, so they are only on this computer. Take the key out, and the file is saved from then on. The versions that had it never leave this computer.</p>
      <div class="rows">${keys.map(l => file(l, said(l), settle(l, true, l.away ? 'Save the folder' : l.closed ? 'Save it' : 'No key in it') + settle(l, false, l.away ? 'Keep them here' : 'Keep it here'))).join('')}</div>`) : ''}
    ${section('Which projects may be saved online', '', `<p class="aside">${offers() ? 'Of a project that stays here, qbs sends nothing, not even its name.' : 'Nothing is saved online now. This counts once you turn it on in Setup.'}</p><div class="cons">${saving.projects.map(project).join('')}</div>`)}
    ${large.length ? section('Too large to be saved', large.length, `<p class="aside">qbs does not save these as they are now, which is only in your notes folders on this computer. It saves text up to 4 MB and other files up to 1 MB, so what one held while it was smaller may still be saved.</p><div class="rows">${(more.has('large') ? large : large.slice(0, 40)).map(l => `<div class="r">${square(l.project)}<span class="b"><span class="t">${esc(l.path)}</span><span class="s">Only in ${esc(l.folder)}</span></span><span class="w">${megabytes(l.size)}</span></div>`).join('')}</div>${large.length > 40 ? `<button class="more" data-more="large">${more.has('large') ? 'Show fewer' : `Show ${large.length - 40} more`}</button>` : ''}`) : ''}
    ${chosen.length ? section('Kept here because you said so', chosen.length, `<div class="rows">${chosen.map(l => file(l, l.found.length ? said(l) : '', settle(l, true, 'Save it after all'))).join('')}</div>`) : ''}
    <p class="aside">Pictures and other files beside your own notes, which belong to no project, are not saved either. qbs saves notes and pages there.</p>`;
}

// savingClick does what the button b says about saving, and reports whether it was one.
function savingClick(b) {
  const { online, settle, away:shared, of, path, id, saving:does, place } = b?.dataset ?? {};
  if (!online && !settle && !does) return false;
  const send = async (to, body) => {
    b.disabled = true;
    const refusal = await post(`/api/saving/${to}`, body);
    b.disabled = false;
    if (!refusal) await followSaving();
    const said = $('saving-refusal') ?? b.parentElement.querySelector('[role=alert]');
    if (said) { said.hidden = !refusal; said.textContent = refusal ?? ''; }
    return refusal;
  };
  if (online) send('project', { project:of, online: online === 'yes' });
  else if (settle === 'false') send('file', { project:of, path, id, save:false });
  else if (shared) asking('Save every file in this folder?', `<p>${esc(path)} is in a folder that is not the project's own, by a link or by Claude's settings. qbs then saves all files in that folder, those that come later too, wherever the notes of ${esc(of === LOOSE ? 'your own' : of)} are. Files that seem to hold a key or a password still stay here. What was once sent cannot be taken back.</p>`, 'Save them', () => send('file', { project:of, path, id, save:true }));
  else if (settle) asking('Is there no key or password in it?', `<p>${esc(path)} is then saved wherever the notes of ${esc(of === LOOSE ? 'your own' : of)} are, as it is now. What was once sent cannot be taken back.</p>`, 'There is none, save it', () => send('file', { project:of, path, id, save:true }));
  else if (does === 'again') asking(`Begin again ${SAVED[place][0]}?`, '<p>qbs makes what is missing there anew, private as before, and saves all notes that may go there. If somebody changed what was saved, that stays as it is, and your notes go beside it.</p>', 'Begin again', async () => { const refusal = await send('again', { place }); if (!refusal) await send('now', {}); return refusal; });
  else send(does, {});
  return true;
}
// savingSwitch does what the switch of a project on the page says.
async function savingSwitch(box) {
  const refusal = await post('/api/saving/project', { project:box.dataset.of, online:box.checked });
  $('saving-refusal').hidden = !refusal; $('saving-refusal').textContent = refusal ?? '';
  if (refusal) box.checked = !box.checked;
  await followSaving();
  document.querySelector(`.sw[data-of="${CSS.escape(box.dataset.of)}"]`)?.focus();
}
setInterval(() => { if (!document.hidden) loadSaving(); }, 15000);
