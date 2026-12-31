// The first start, for somebody who has never seen qbs: what it gets at one press, their sign-in and
// their first project. Setup shows the sign-in too. index.html calls it, and it uses what
// index.html, sandboxes.js and forgejo.js have.

// isNew says that nobody has used this qbs yet, or that the first start is not over.
const isNew = () => !!setup && setup.firstStart !== 'over' && !!loaded && !data.projects.length && !data.removed.length;
const begun = () => setup.firstStart === 'begun';
// picked is where the user wants their code before they press, and changing says that they want
// another place after that.
let picked = '', changing = false;

// signIns are how the sign-in to each agent stands, Claude first, who is in every chat. There are none
// until qbs said so.
let signIns = [], asksSignIn = 0, followingSignIn = 0;
const claude = () => signIns[0];
async function loadSignIn() {
  const ask = ++asksSignIn, before = signIns;
  clearTimeout(followingSignIn);
  let got = null;
  try { got = JSON.parse(await get('/api/sign-in')); } catch {}
  if (ask !== asksSignIn) return;
  signIns = got ?? signIns;
  if (signIns.some(s => s.doing)) followingSignIn = setTimeout(loadSignIn, 700);
  const focused = document.activeElement;
  let opened = '';
  signIns.forEach((now, i) => {
    const was = before[i];
    if (now.link && !was?.link) { say(`Open ${AGENTS[now.agent].page} to sign in.`); if (focused === document.body || focused?.dataset.signIn === now.agent) opened = now.agent; }
    else if (was?.doing && !now.doing) say(now.failed || (now.at !== was.at ? `You are signed in to ${now.agent}.` : ''));
  });
  showSetup();
  if (opened) document.querySelector(`[data-open-sign-in="${opened}"]`)?.focus();
}
// askSignIn starts one to agent, or stops it when what is /stop.
async function askSignIn(agent, what) {
  asksSignIn++; clearTimeout(followingSignIn);
  signIns = signIns.map(s => s.agent === agent ? { ...s, doing:true, ending:!!what, link:'', failed:'' } : s); showSetup();
  const problem = await post(`/api/sign-in${what}`, { agent });
  await loadSignIn();
  const now = signIns.find(s => s.agent === agent);
  if (problem && now) { now.failed = problem; showSetup(); }
}

// AGENTS is what the user has to know of each before they sign in, and page whose that is.
const AGENTS = {
  Claude: { page:'Claude’s page', needs:'You need a Claude plan with Claude Code, such as Pro or Max, or a Console account. With a plan you sign in on Claude’s own page, and qbs never sees your password or a code.',
    kept:'Claude’s own command keeps the sign-in on this computer. Every chat and worker can use it, so once is enough.', again:'A chat or a worker says when you have to do it again.', command:'qbs workers sign-in', does:'It does the same:' },
  Codex: { page:'OpenAI’s page', needs:'Not needed: it only gives you more workers to choose from, with a plan of their own. You need a ChatGPT plan with Codex, such as Plus or Pro. You sign in on OpenAI’s own page, and qbs never sees your password or a code.',
    kept:'Codex’s own command keeps the sign-in on this computer, for every worker that is Codex. OpenAI may learn from what they send, until you turn that off in ChatGPT’s settings.', again:'A worker says when you have to do it again.',
    command:'qbs workers sign-in codex', does:'It shows a code to type on OpenAI’s page, which you first have to allow in ChatGPT’s security settings:' },
};
const signedIn = () => !!claude()?.at && !claude().doing;
// Claude's own command takes a Console account only at its prompt in a terminal, so under the
// sign-in to Claude this page says how.
const consoleWay = ({ agent, doing }) => agent !== 'Claude' || doing ? '' : `<details><summary class="more">Use a Console account instead</summary><small>A Console account pays for what you use. Run this command in a terminal and follow its steps. It takes the place of a sign-in with a plan. An API key does not work, since it would not reach your workers.</small><div class="codeline"><code class="command">qbs workers sign-in --console</code><button type="button" class="btn" data-copy="qbs workers sign-in --console">Copy</button></div></details>`;
// signInWith is what the user presses to sign in, and how it goes.
function signInWith({ agent, doing, ending, link, failed, at }, look = 'primary') {
  const { page, command, does } = AGENTS[agent], id = name => agent === 'Claude' ? name : `${name}-${agent.toLowerCase()}`;
  if (doing && !link) return `<div class="wait"><span class="spin"></span>${ending ? 'Ending it…' : `Starting ${agent}’s own sign-in. This takes some seconds.`}</div>`;
  if (doing) return `<div class="codeline"><a class="btn primary" id="${id('open-sign-in')}" data-open-sign-in="${agent}" href="${esc(link)}" target="_blank" rel="noopener">Open ${page}</a><button type="button" class="btn ghost" id="${id('stop-sign-in')}" data-stop-sign-in="${agent}">Cancel</button></div>
    <div class="wait"><span class="spin"></span>Waiting for you to sign in there. This page then goes on by itself.</div>
    <details><summary class="more">It does not go on?</summary><small>Then your browser cannot reach the sandbox. Copy this command, press Cancel above, and run it in a terminal. ${does}</small><div class="codeline"><code class="command">${command}</code><button type="button" class="btn" data-copy="${command}">Copy</button></div></details>`;
  const wait = sandboxes?.lacks ? `${agent} works in sandboxes, and this computer cannot run one yet.` : !sandboxes?.ready ? 'You can sign in once the sandboxes are ready.' : '';
  return `${failed ? `<div role="alert"><span class="bad">${esc(failed)}</span></div>` : ''}<div class="codeline"><button type="button" class="btn ${look}" id="${id('sign-in')}" data-sign-in="${agent}" ${wait ? 'disabled' : ''}>${failed ? 'Try again' : at ? 'Sign in again' : `Sign in to ${agent}`}</button>${wait ? `<small>${wait}</small>` : ''}</div>`;
}
// freeRow is Setup's row of those whom nobody signs in to.
const freeRow = con => con('ok', 'Free models', ['No sign-in needed, through OpenCode. They are off until you allow them for a project, under Workers on its page, since what they work on goes to others.']);
// signInRow is Setup's row of one. It gets what the page builds rows from.
function signInRow(con, now) {
  const { agent, at, failed } = now, { needs, kept, again } = AGENTS[agent], box = now.doing || failed;
  return con(failed ? 'bad' : at ? 'ok' : 'no', agent, at ? [`You signed in ${ago(at)}. ${again}`, kept] : [needs, kept],
    box ? '' : signInWith(now, at || agent !== 'Claude' ? '' : 'primary'), (box ? `<div class="edit">${signInWith(now)}</div>` : '') + consoleWay(now));
}

// lacks are the parts that qbs still has to get, each with what it is for and how many bytes it is.
function lacks() {
  const { git } = setup;
  return [git.missing && git.download && ['Git', 'Keeps the history of your code.', git.download],
    sandboxes && !sandboxes.ready && !sandboxes.lacks && ['Sandboxes', 'The small virtual machines that Claude works in.', 9e8],
    usual() === 'qbs' && bundled && !bundled.connected && !sandboxes?.lacks && ['Forgejo', 'A code server for you alone, on this computer.', bundled.address ? 0 : 8e7]].filter(Boolean);
}
const amount = bytes => bytes >= 1e9 ? `${(bytes / 1e9).toFixed(1).replace('.0', '')} GB` : `${Math.round(bytes / 1e6)} MB`;
const amountOf = list => amount(list.reduce((sum, [, , bytes]) => sum + bytes, 0));

// PARTS says how much of all is done, in percent, when each step begins and ends, as measured.
const PARTS = { 'Step 1':[0, 5], 'Step 2':[5, 88], 'Step 3':[88, 92], 'Starting Forgejo':[92, 100] };
const nowDoing = () => sandboxes?.doing || bundled?.doing || '';
function doneSoFar() {
  const doing = nowDoing(), [from, to] = Object.entries(PARTS).find(([start]) => doing.startsWith(start))?.[1] ?? [0, 0];
  return from + (to - from) * (doing.match(/(\d+)%/)?.[1] ?? 0) / 100;
}
function timeLeft() {
  const done = doneSoFar(), seconds = sandboxes?.seconds ?? 0;
  if (nowDoing().startsWith('Starting Forgejo')) return 'About a minute left';
  if (done < 20 || seconds < 15) return 'This takes 3 to 10 minutes, mostly by your connection';
  const minutes = Math.round(seconds * (100 - done) / done / 60);
  return minutes < 1 ? 'Less than a minute left' : `About ${minutes} minute${minutes === 1 ? '' : 's'} left`;
}

// getReady gets what is lacking, one after the other. The largest part goes on when the page is
// closed. Nothing depends on the order: Setup has each of them alone.
let getting = false, refusedFirst = '';
async function getReady() {
  if (getting) return;
  getting = true; refusedFirst = ''; showSetup();
  if (!begun()) {
    const { code } = setup;
    refusedFirst = await change('first-start', { state:'begun' }) || await change('code', { code });
    if (!refusedFirst) { picked = ''; Object.assign(setup, { firstStart:'begun', chosen:true }); }
  }
  if (!refusedFirst) {
    if (setup.git.missing && setup.git.download) await getGit();
    if (!noGit && lacks().some(([part]) => part === 'Forgejo')) await startForgejo();
    else if (!noGit && lacks().length) await setUpSandboxes();
  }
  getting = false; showSetup();
}

// without says what qbs does without sandboxes, and with no internet to get Git from either.
const without = online => { const git = online || !setup.gitProblem; return `<dl class="kv"><dt>Works</dt><dd>${git ? 'Making projects, with their backlog and notes, and keeping their code on this computer' : 'Writing notes'}</dd><dt>Waits</dt><dd>${git ? '' : 'Making projects, which needs Git, '}Claude’s chats and workers, and the Forgejo that comes with qbs</dd></dl>`; };

// gets is the part about what qbs gets: before the press, while it does, and what went wrong.
function gets() {
  if (!sandboxes || !bundled) return '<p class="none">Checking this computer…</p>';
  const list = lacks(), failed = refusedFirst || noGit || sandboxes.failed || (usual() === 'qbs' && bundled.failed), doing = nowDoing();
  if (getting || gettingGit || doing) return `<div class="moved"><b>Getting ready</b><progress max="100" value="${doing ? Math.max(1, Math.round(doneSoFar())) : 0}" aria-label="How far it is"></progress>
    <p><b>${doing ? timeLeft() : gettingGit ? 'Getting Git, which takes a moment' : 'Beginning'}</b></p><p class="hint">${doing ? `${esc(doing)}. You can close this page: it goes on while qbs runs.` : gettingGit ? 'It comes from GitHub, for qbs alone.' : ''}</p></div>`;
  const cannot = sandboxes.lacks ? `<div class="moved"><b class="bad">This computer cannot run sandboxes yet</b><p>${esc(sandboxes.lacks.what)}</p>
    ${sandboxes.lacks.command ? `<div class="codeline"><code class="command">${esc(sandboxes.lacks.command)}</code><button type="button" class="btn" data-copy="${esc(sandboxes.lacks.command)}">Copy</button></div>` : ''}
    ${sandboxes.lacks.steps.length ? `<ol>${sandboxes.lacks.steps.map(s => `<li>${esc(s)}</li>`).join('')}</ol>` : ''}<div><button type="button" class="btn primary" id="check">Check again</button></div>${without(true)}</div>` : '';
  if (failed) return `${cannot}<div class="moved" role="alert"><b class="bad">qbs is not ready yet</b><p>${esc(sentenceOf(capital(failed)))}</p>${list.length || refusedFirst ? '<div><button type="button" class="btn primary" id="get-ready">Try again</button></div>' : ''}${cannot ? '' : `<p class="hint">What is here already stays. Until it works:</p>${without()}`}</div>`;
  if (begun()) return cannot + (list.length ? `<div class="moved"><b>Not everything is here yet</b><p>Still to come: ${list.map(([part]) => part).join(' and ')}, ${amountOf(list)} to download. What is here already stays.</p><div><button type="button" class="btn primary" id="get-ready">Carry on</button></div></div>` : '');
  const offline = navigator.onLine === false && list.length ? `<div class="moved"><b class="bad">This computer is not connected to the internet</b><p>qbs needs it to get ready. Connect it first, or skip for now.</p>${without()}</div>` : '';
  const what = list.length ? `<p class="aside">When you press the button, qbs downloads ${amountOf(list)}${list.some(([part]) => part === 'Sandboxes') ? ' and takes about 2 GB of your disk. That takes 3 to 10 minutes, mostly by your connection' : ''}. Nothing is downloaded before.</p>` : '';
  return `${cannot}${offline}${what}<div class="codeline"><button type="button" class="btn ${cannot ? '' : 'primary'} big" id="get-ready">${cannot ? 'Go on without them' : list.length ? 'Get qbs ready' : 'Go on'}</button><button type="button" class="btn ghost" id="skip-first">Skip, I know my way</button></div>
    <p class="aside">Had qbs before, here or on another computer? <button type="button" class="more" style="padding:0" data-page="back">Get everything back</button></p>`;
}

// toConnect are the hosts that the user has to connect for the place they chose.
const toConnect = () => ({ github:['github'], server:['forgejo'] })[usual()] ?? [];

// steps lists what is done and what is to come.
function steps() {
  const doing = nowDoing(), left = lacks(), forgejo = doing.startsWith('Starting Forgejo'), cannot = sandboxes?.lacks ? 'Not possible on this computer yet' : '';
  const row = (state, title, text) => `<li class="${state === 'no' ? 'no' : ''}">${state === 'doing' ? '<span class="spin"></span>' : mark(state)}<span>${title}<small>${esc(text)}</small></span></li>`;
  const part = (name, busy, wrong) => { const it = left.find(([part]) => part === name); return wrong ? row('bad', name, wrong) : busy ? row('doing', name, 'qbs is getting it') : it ? row('no', name, `${it[1]}${it[2] ? ` ${amount(it[2])}` : ''}`) : row('ok', name, 'Ready'); };
  return [(setup.git.missing || setup.git.brought) && part('Git', gettingGit, setup.git.missing && !setup.git.download ? 'Install it first' : ''),
    part('Sandboxes', !!doing && !forgejo, cannot), usual() === 'qbs' && part('Forgejo', forgejo, cannot),
    ...toConnect().map(host => { const { account } = setup[host]; return row(account ? 'ok' : 'no', HOSTS[host], account ? `Connected as ${account}` : 'You connect it'); }),
    signedIn() ? row('ok', 'Your sign-in to Claude', 'You are signed in') : row(claude()?.doing ? 'doing' : 'no', 'Your sign-in to Claude', 'On Claude’s own page'),
    row(run?.busy ? 'doing' : 'no', 'Your first project', 'You name it, and its lane opens')].filter(Boolean).join('');
}

// needs says what a first project waits for, or is ''.
const needs = () => setup.gitProblem ? 'Git' : setup.settingsProblem ? 'a notes folder' : usual() === 'qbs' && !setup.bundled.connected ? 'Forgejo' : away(usual()) ? `you to connect ${HOSTS[away(usual())]}` : '';
const MAKING = { server:'Starting Forgejo', home:'Making a home for its notes', code:'Making its code folder', memories:'Keeping what Claude remembers with its notes', forgejo:'Creating its repository', github:'Sending it to GitHub', work:'Adding the first work' };
// author is who the user says they are, until Git knows.
let author = null;

const firstPage = () => `<div id="first-page"><a class="logo" href="/">qbs</a><div class="title"><div><h1>Welcome to qbs</h1><p>Your projects live here, and Claude works on them for you, in small virtual machines apart from your files. Getting ready takes some minutes, most of them without you.</p></div></div>
  <div class="form"><div class="left"><div id="first-code"></div><div id="first-gets"></div><div id="first-sign-in"></div>
    <form id="first-project" autocomplete="off" hidden><h2 class="sec">Your first project</h2>
      <label class="fl"><b>What is it called?</b><input name="name" required maxlength="80" value="${esc(draft.name)}"><span id="first-refusal" role="alert"></span></label>
      <label class="fl"><b>What is it?</b><textarea name="about" required maxlength="2000" placeholder="A sentence or two">${esc(draft.about)}</textarea></label>
      <div id="first-author" hidden><label class="fl"><b>Your name</b><input name="author-name" maxlength="200" autocomplete="name"></label><label class="fl"><b>Your email</b><input name="author-email" maxlength="200" autocomplete="email"><small style="margin:6px 0 0">Git writes both on every change. Whoever can see the code can see them.</small></label></div>
      <p class="hint">What Claude remembers about it is kept with its notes: qbs writes one line in Claude’s settings for the project, on this computer only.</p>
      <div class="codeline"><button class="btn primary big" id="make-first">Create it and open its lane</button><small id="first-making" class="hint" role="status"></small></div></form>
    <div id="first-end"></div></div>
  <div class="do"><h2 class="sec">How far it is</h2><ol id="first-steps"></ol></div></div></div>`;

function showFirst() {
  if (!$('first-page')) return;
  if (!setup) { fill($('first-gets'), `<p class="none">${checked ? 'qbs could not check this computer. Start it again.' : 'Checking this computer…'}</p>`); return; }
  const { con, host } = builders(), on = begun();
  $('first-page').classList.toggle('begun', on);
  const connect = toConnect().length ? `<div class="cons">${toConnect().map(host).join('')}</div>` : '';
  redraw($('first-code'), on && !changing ? `<div class="cons">${con('ok', 'Where your code lives', CODE[setup.code][0], '<button type="button" class="btn" id="change-place">Change</button>')}</div>${connect}` : codeChoices(setup.bundled.possible ? undefined : Object.entries(CODE).filter(([k]) => k !== 'qbs')) + connect);
  redraw($('first-gets'), gets());
  redraw($('first-sign-in'), !on || !claude() ? '' : `<h2 class="sec">Sign in to Claude</h2>${signedIn() && !claude().failed ? `<div class="cons">${con('ok', 'You are signed in', AGENTS.Claude.kept, signInWith(claude(), ''), consoleWay(claude()))}</div>` : `<p class="aside">${AGENTS.Claude.needs} ${AGENTS.Claude.kept}</p><div class="signing">${signInWith(claude())}${consoleWay(claude())}</div>`}`);
  fill($('first-end'), on ? '<p class="aside">What you leave out here is in Setup. With a ChatGPT plan you can sign in to Codex there too, and have more workers to choose from. <button type="button" class="more" style="padding:0" id="skip-first">Skip the rest</button></p>' : '');
  fill($('first-steps'), steps());
  const form = $('first-project'), busy = !!run?.busy, wait = needs(), at = run && Object.entries(run.steps).findLast(([, s]) => s.state !== 'done');
  form.hidden = !on;
  // What is typed there stays when Git gets a name from elsewhere.
  if (!named()) author ??= { ...setup.author };
  $('first-author').hidden = !author;
  for (const key of ['name', 'email']) { const box = form.elements[`author-${key}`]; box.required = !!author; if (author && box.value !== author[key]) box.value = author[key]; }
  for (const el of form.elements) el.disabled = busy;
  $('make-first').disabled = busy || !!wait;
  $('make-first').textContent = busy ? 'Creating…' : run?.failed ? 'Try again' : 'Create it and open its lane';
  fill($('first-refusal'), run?.refusal ? `<span class="bad" style="display:block">${esc(run.refusal)}</span>` : '');
  fill($('first-making'), busy ? `${esc(MAKING[at?.[0]] ?? 'Beginning')}…` : run?.failed ? `<span class="bad">${esc(`${MAKING[at?.[0]] ?? 'This'} did not work. ${at?.[1].text ?? ''}`)}</span>` : wait ? `This waits for ${esc(wait)}. You can fill it in already.` : '');
}

// makeFirst makes the project, and before it says who the user is, since Git needs that.
async function makeFirst() {
  if (run?.busy) return;
  if (author) {
    const refusal = await change('author', author);
    if (refusal) { run = { refusal, steps:{}, slug:slug(draft.name) }; showFirst(); return; }
    author = null; await loadSetup();
  }
  await create();
}

// leaveFirst ends the first start, and says whether that worked.
async function leaveFirst() {
  stopEdit();
  refusedFirst = await change('first-start', { state:'over' });
  if (refusedFirst) { showFirst(); return false; }
  setup.firstStart = 'over';
  return true;
}

// firstClick does what the button b says, and reports whether it was one of these.
function firstClick(b) {
  if (b?.id === 'get-ready') getReady();
  else if (b?.id === 'skip-first') leaveFirst().then(left => { if (left) { go(HOME); $('scroll').scrollTop = 0; } });
  else if (b?.id === 'open-first') { go({ ...HOME, page:'first' }); $('scroll').scrollTop = 0; }
  else if (b?.id === 'change-place') { changing = true; showFirst(); $(`code-${setup.code}`)?.focus(); }
  else if (b?.dataset.signIn) askSignIn(b.dataset.signIn, '');
  else if (b?.dataset.stopSignIn) { const agent = b.dataset.stopSignIn; askSignIn(agent, '/stop').then(() => document.querySelector(`[data-sign-in="${agent}"]`)?.focus()); }
  else return false;
  return true;
}
// firstInput takes what the user typed or chose, and reports whether it was on this page.
function firstInput({ target }) {
  const { name, value } = target;
  if (view.page !== 'first') return false;
  if (name === 'code') { if (begun()) { changing = false; choose(value); } else { picked = setup.code = value; showSetup(); } return true; }
  if (!target.closest('#first-project')) return false;
  if (name.startsWith('author-')) author[name.slice(7)] = value; else draft[name] = value;
  if (run?.refusal) { run = null; showFirst(); }
  return true;
}
