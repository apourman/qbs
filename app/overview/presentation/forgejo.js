// The part of Setup about the Forgejo that comes with qbs, for those who chose it.
// index.html calls it, and it uses what index.html and sandboxes.js have: $, esc, get, post,
// setup, sandboxes, showSetup, say, edit, megabytes, gigabytes, step.

// bundled is how it is. It is null until qbs said so.
let bundled = null, asksBundled = 0, followingBundled = 0;
async function loadForgejo() {
  const ask = ++asksBundled, before = bundled?.doing;
  clearTimeout(followingBundled);
  let got = null;
  try { got = JSON.parse(await get('/api/forgejo')); } catch {}
  if (ask !== asksBundled) return;
  bundled = got ?? bundled;
  if (bundled?.doing) {
    followingBundled = setTimeout(loadForgejo, 500);
    // Each percent would be read aloud otherwise.
    if (step(bundled.doing) !== step(before)) say(`${step(bundled.doing)}…`);
  } else if (before) { say(bundled?.failed || (bundled?.running ? 'Forgejo is running.' : 'Forgejo did not start.')); loadSetup(); loadSandboxes(); }
  showSetup();
}

async function startForgejo() {
  if (!bundled || bundled.doing) return;
  asksBundled++;
  bundled = { ...bundled, doing:'Starting', failed:'' }; showSetup(); say('Starting…');
  followingBundled = setTimeout(() => { loadForgejo(); loadSandboxes(); }, 300);
  const stopped = await post('/api/forgejo/start', {}); // it answers when all is done
  await Promise.all([loadForgejo(), loadSetup(), loadSandboxes()]);
  if (stopped && bundled && !bundled.failed && !bundled.doing) { bundled.failed = stopped; showSetup(); }
  if (view.page === 'setup' && (document.activeElement === document.body || document.activeElement?.id === 'start-forgejo')) ($('start-forgejo') ?? $('open-forgejo'))?.focus();
}

// showPassword gets what the form of the account shows, only when somebody opens it.
async function showPassword(now) {
  try { now.account = JSON.parse(await get('/api/forgejo/password')); } catch { now.refusal = 'Forgejo does not answer. Wait a moment, then open this again.'; }
  if (edit === now) showSetup();
}

const diskSpace = bytes => bytes < 2 ** 30 ? megabytes(bytes) : gigabytes(bytes);

// forgejoRow is its row. It gets what the page builds rows from.
function forgejoRow(con, button, form) {
  const at = bundled;
  if (!at) return '';
  const start = (text, look = 'primary') => `<button class="btn ${look}" id="start-forgejo">${text}</button>`;
  const failed = at.failed ? `<div class="edit" role="alert"><span class="bad">${esc(capital(at.failed))}</span></div>` : '';
  if (at.doing) return `<div class="con"><div><span class="mark"><span class="spin"></span></span><span><b>Forgejo</b><small id="forgejo-doing">${esc(at.doing)}…</small><small>You can close this page or go on with something else.</small></span></div></div>`;
  if (at.own) return con('no', 'Forgejo', [`You have connected a Forgejo of your own, at ${at.own}, so qbs starts no second one.`, 'To use the one that comes with qbs, disconnect yours first.'], button('disconnect-forgejo', 'Disconnect'),
    form('disconnect-forgejo', () => `<p><b>Disconnect your own Forgejo?</b><br><small>This deletes the saved token from this computer. Nothing on your Forgejo changes, and you can connect it again.</small></p>`, 'Disconnect', 'Disconnecting…'));
  const takes = at.address ? [`What is saved in it takes ${diskSpace(at.disk)} on this computer.`] : [];
  if (!at.connected) {
    const text = at.problem ? [at.problem] : at.address ? ['Turned off. Everything that was saved in it is still there.', ...takes]
      : ['A code server for you alone, in a sandbox on this computer. No other computer can reach it. qbs also sets it up by itself with your first new project.', !sandboxes || sandboxes.ready ? 'Starting it downloads about 80 MB and makes your account. It takes about a minute.' : 'It needs sandboxes, so starting it makes those ready too. That downloads about 1 GB and takes a few minutes.'];
    if (sandboxes?.lacks) return con('bad', 'Forgejo', ['It runs in a sandbox, and this computer cannot run one yet. Below, under Sandboxes, is what to do.', ...takes]);
    return con(failed || at.problem ? 'bad' : 'no', 'Forgejo', text, at.problem ? '' : start(failed ? 'Try again' : at.address ? 'Turn on' : 'Start it'), failed);
  }
  const off = form('disconnect-forgejo', () => `<p><b>Turn off Forgejo?</b><br><small>It stops, and no longer starts with qbs. Everything that is saved in it stays on this computer. New projects, and agents that send your work there, cannot use it until you turn it on again.</small></p>`, 'Turn off', 'Turning off…');
  if (!at.running) return con('bad', 'Forgejo', [at.problem ? `It does not run. ${capital(at.problem)}` : 'It does not run.', ...takes], button('disconnect-forgejo', 'Turn off') + start('Start it'), failed + off);
  const line = (label, value, id) => `<div class="fl"><b>${label}</b><div class="codeline"><code class="command" id="${id}">${esc(value)}</code><button type="button" class="btn" data-copy="${esc(value)}" aria-label="Copy the ${label.toLowerCase()}">Copy</button></div></div>`;
  const account = () => { const now = edit.account; return !now ? edit.refusal ? '' : '<div class="wait" role="status"><span class="spin"></span>Asking Forgejo…</div>'
    : `<small>Forgejo asks for these when you open it. Tick “Remember this device” there, and it asks once.</small>${line('Name', now.user, 'forgejo-user')}${now.changed ? '<p><span class="bad">You changed the password in Forgejo, so qbs does not know it.</span><br><small>Forgotten? Choose a new one here.</small></p>' : line('Password', now.password, 'forgejo-password')}<label class="fl"><b>A new password</b><input id="edit-password" name="password" required minlength="8" maxlength="200" autocomplete="off" spellcheck="false" value="${esc(edit.values.password)}"><small>At least 8 characters. qbs stays connected.</small></label>`; };
  const held = at.held ? [`The update to version ${at.held.version} did not work, so it goes on with ${at.version}, with everything that was saved. qbs tries again when it starts, from tomorrow on. ${sentenceOf(capital(at.held.why))}`] : [];
  return con('ok', 'Forgejo', [`Running at ${at.address}, for this computer only. It starts and stops with qbs.`, `${at.version ? `Version ${at.version}. ` : ''}It uses ${at.memoryMB} MB of memory, and can take ${gigabytes(at.mostMemoryMB * 2 ** 20)}. ${takes[0]}`, ...held],
    `<a class="btn primary" id="open-forgejo" href="${esc(at.address)}/" target="_blank" rel="noopener">Open</a>`,
    `<div class="ways">${button('forgejo-password', 'Name and password')}${button('disconnect-forgejo', 'Turn off')}</div>` + failed + form('forgejo-password', account, 'Change the password', 'Changing…') + off);
}
