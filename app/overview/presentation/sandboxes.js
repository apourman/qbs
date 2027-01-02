// The part of Setup about sandboxes, the small virtual machines that agents work in.
// index.html calls it, and it uses what index.html has: $, esc, post, showSetup, say, edit.

// sandboxes is how they are. It is null until qbs said so.
let sandboxes = null, asksSandboxes = 0, followingSandboxes = 0;
async function loadSandboxes() {
  const ask = ++asksSandboxes, before = sandboxes?.doing;
  clearTimeout(followingSandboxes);
  let got = null;
  try { got = JSON.parse(await get('/api/sandboxes')); } catch {}
  if (ask !== asksSandboxes) return;
  sandboxes = got ?? sandboxes;
  if (sandboxes?.doing) {
    followingSandboxes = setTimeout(loadSandboxes, 500);
    // Each percent would be read aloud otherwise.
    if (step(sandboxes.doing) !== step(before)) say(`${step(sandboxes.doing)}…`);
  } else if (before) say(sandboxes?.failed || (sandboxes?.ready ? 'Sandboxes are ready.' : 'Sandboxes are removed.'));
  showSetup();
}
const step = doing => (doing ?? '').split(',')[0];

async function setUpSandboxes() {
  if (!sandboxes || sandboxes.doing) return;
  asksSandboxes++;
  sandboxes = { ...sandboxes, doing:'Starting', failed:'' }; showSetup(); say('Starting…');
  followingSandboxes = setTimeout(loadSandboxes, 300);
  const stopped = await post('/api/sandboxes/setup', {}); // it answers when all is done
  await loadSandboxes();
  if (stopped && sandboxes && !sandboxes.failed && !sandboxes.doing) { sandboxes.failed = stopped; showSetup(); }
  if (view.page === 'setup' && (document.activeElement === document.body || document.activeElement?.id === 'set-up-sandboxes')) ($('set-up-sandboxes') ?? $('change-remove-sandboxes'))?.focus();
}

const gigabytes = bytes => `${(bytes / 2 ** 30).toFixed(1)} GB`;
const sandboxValues = what => what === 'sandbox-size' && sandboxes ? { ...sandboxes.size } : null;

// sandboxRows are the rows of that part. It gets what the page builds rows from.
function sandboxRows(con, button, form) {
  const at = sandboxes;
  if (!at) return [];
  const setUp = (text, look = 'primary') => `<button class="btn ${look}" id="set-up-sandboxes">${text}</button>`;
  const remove = () => form('remove-sandboxes', () => `<p><b>Remove sandboxes?</b><br><small>${at.kept ? `${at.kept === 1 ? 'The one there is' : `All ${at.kept}`} will be ended and deleted, with any work in ${at.kept === 1 ? 'it' : 'them'} that was not brought into a project. ` : ''}Your projects and notes stay${bundled?.running ? ', and so does everything in Forgejo, which stops until you start it again' : ''}. You can make sandboxes ready again later, which downloads everything anew.</small></p>`, 'Remove', 'Removing…');
  if (at.doing) return [`<div class="con"><div><span class="mark"><span class="spin"></span></span><span><b>${at.doing.startsWith('Removing') ? 'Being removed' : 'Being made ready'}</b><small id="sandboxes-doing">${esc(at.doing)}…</small><small>You can close this page or go on with something else.</small></span></div></div>`];
  const left = at.left ? [at.left] : [];
  if (at.problem) return [con('bad', 'Unknown', [at.problem, ...left], button('remove-sandboxes', 'Remove'), remove())];
  const takes = at.disk ? [`What is there takes ${gigabytes(at.disk)} on this computer.`] : [];
  if (at.lacks) return [con('bad', 'Not possible yet', [at.lacks.what, ...takes, ...left], at.disk ? button('remove-sandboxes', 'Remove') : '', (at.lacks.steps.length ? `<div class="edit lacks">${at.lacks.command ? `<div class="codeline"><code class="command">${esc(at.lacks.command)}</code><button class="btn" data-copy="${esc(at.lacks.command)}">Copy</button></div>` : ''}<ol>${at.lacks.steps.map(s => `<li>${esc(s)}</li>`).join('')}</ol></div>` : '') + remove())];
  const failed = at.failed ? `<div class="edit" role="alert"><span class="bad">${esc(capital(at.failed))}</span></div>` : '';
  if (!at.ready) return [con(failed ? 'bad' : 'no', 'Not ready yet', ['Small virtual machines that agents work in, apart from your files and your home network.', 'Making them ready downloads about 0.9 GB, takes a few minutes, and then about 2 GB of disk.', ...takes, ...left], (at.disk ? button('remove-sandboxes', 'Remove') : '') + setUp(failed ? 'Try again' : 'Make ready'), failed + remove())];
  const running = at.running ? `${at.running} running, with ${+(at.memoryMB / 1024).toFixed(1)} GB of memory` : 'None running';
  const older = at.ready === 'older', { memory, mostMemory, disk } = at.size;
  const number = (key, label, note, min) => `<label class="fl"><b>${label}</b><input id="edit-${key}" name="${key}" type="number" inputmode="numeric" required min="${min}" step="1" value="${esc(edit.values[key])}"><small>${note}</small></label>`;
  return [
    con(older || failed ? 'bad' : 'ok', 'Ready', [...older ? ['This qbs brings a newer starting image.'] : [], `${running}. Everything takes ${gigabytes(at.disk)} on this computer.`], button('remove-sandboxes', 'Remove') + (older || failed ? setUp(failed ? 'Try again' : 'Get it') : ''), failed + remove()),
    con('ok', 'What each new one gets', `${memory} GB of memory, up to ${mostMemory} GB while it runs, and at most ${disk} GB of disk.`, button('sandbox-size', 'Change'),
      form('sandbox-size', () => number('memory', 'Memory at the start, in GB', 'Taken from this computer while a sandbox runs. qbs starts none that it has no room for.', 1) + number('mostMemory', 'Most memory, in GB', 'It can grow to this while it runs, if there is room.', 1) + number('disk', 'Most disk, in GB', 'Only what is written takes space.', 8))),
  ];
}
