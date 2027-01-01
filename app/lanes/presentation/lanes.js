// What the pages show of a project's workers, as elements that any page of qbs can hold:
// <qbs-worker project item status> on a backlog item, or <qbs-worker project worker> for one worker
// whatever it is for, <qbs-lane project> on a project, <qbs-list project>, the items that its chat
// works through, and <qbs-served project>, what runs at the project's address. With the attribute
// "lane" the last one stands in a lane of the workshop, and takes what workshop.js reads.
// They use esc of markdown.js. When something changed that the backlog shows too, they send
// the page a "lanes" event.

// How the numbers of models are written, here and in numbers.js.
// modelName is what people call a model of Claude's or of OpenAI's or a free one, and another one keeps
// its name.
const upperFirst = word => word[0].toUpperCase() + word.slice(1);
const modelName = id => {
  const claude = /^claude-([a-z]+)-(\d+)(?:-(\d{1,2}))?(?:-\d{8})?(?:\[1m\])?$/.exec(id), gpt = /^gpt-([\d.]+)(?:-([a-z]+))?$/.exec(id), free = /^([\w.-]+)-free$/.exec(id);
  return claude ? `Claude ${upperFirst(claude[1])} ${claude[2]}${claude[3] ? `.${claude[3]}` : ''}` : gpt ? `GPT-${gpt[1]}${gpt[2] ? ` ${upperFirst(gpt[2])}` : ''}` : free ? `${free[1].split('-').filter(Boolean).map(upperFirst).join(' ').replace('Deepseek', 'DeepSeek')} (free)` : id;
};
const tokenCount = n => n < 1000 ? `${n}` : n < 1e6 ? `${+(n / 1000).toFixed(n < 10000 ? 1 : 0)}k` : `${+(n / 1e6).toFixed(1)}M`;
const tokenTotal = list => list.reduce((sum, t) => sum + t.in + t.out + t.cacheRead + t.cacheWritten, 0);
const tokenSplit = t => [[t.in, 'in'], [t.out, 'out'], [t.cacheRead, 'cache read'], [t.cacheWritten, 'cache written']].filter(([n]) => n).map(([n, what]) => `${tokenCount(n)} ${what}`).join(' · ');

// timeOf is the time of a date, and dayOf its day with a space after it, or nothing when that is today.
const timeOf = at => at.toLocaleTimeString([], { hour:'2-digit', minute:'2-digit' });
const dayOf = at => at.toDateString() === new Date().toDateString() ? '' : `${at.toLocaleDateString('en', { weekday:'short' })} `;

// cutOff says why work was interrupted, and has the buttons for it when it is about more than one worker.
function cutOff(cut, buttons = true) {
  const until = cut.until && new Date(cut.until), waits = until > new Date();
  const title = !until ? 'Work was interrupted' : waits ? `Your plan is used up until ${dayOf(until)}${timeOf(until)}` : 'Your plan has room again';
  return `<b>${esc(title)}</b><p>${esc(cut.text)} What was made is kept, and work goes on from where it was.</p>${buttons ? `<div class="acts"><button class="btn ${waits ? '' : 'primary'}" data-do="carry-on">Carry on</button><button class="btn" data-do="leave">Leave it</button></div>` : ''}`;
}

// showWorker shows one worker over the page.
function showWorker(project, id) {
  const box = document.createElement('dialog');
  box.className = 'worker-box';
  box.innerHTML = `<div class="top"><button class="btn ghost" autofocus>Close ✕</button></div><qbs-worker project="${esc(project)}" worker="${esc(id)}"></qbs-worker>`;
  box.querySelector('button').onclick = () => box.close();
  box.onclick = e => { if (e.target === box) box.close(); };
  box.onclose = () => box.remove();
  document.body.append(box);
  box.showModal();
}
{
  // A page draws its elements anew whenever it likes, so what is known and open stays here.
  const known = new Map(), opened = new Map(), picked = new Map();
  const list = (items, cls = 'plain') => `<ul class="${cls}">${items.map(i => `<li>${esc(i)}</li>`).join('')}</ul>`;
  const lasted = s => s < 60 ? `${s} s` : s < 3600 ? `${Math.floor(s / 60)} min` : `${Math.floor(s / 3600)} h ${Math.floor(s % 3600 / 60)} min`;
  // agentWith names an agent and the model that it was given or runs on.
  const agentWith = (agent, model) => { const name = modelName(model); return !model || name.startsWith(agent) ? name || agent : `${agent} ${upperFirst(name)}`; };
  const who = w => agentWith(w.agent, w.uses || w.model);
  // Which model, how long, and the tokens once its agent counted any.
  const facts = w => `${esc(who(w))}, ${lasted(w.seconds)}${w.tokens.length ? `, ${tokenCount(tokenTotal(w.tokens))} tokens` : ''}`;
  const STATES = { working:'At work', finished:'Finished', failed:'Did not finish', stopped:'Stopped', asking:'Waiting for an answer' };
  const state = w => w.state === 'asking' ? STATES.asking : w.state === 'working' ? w.waiting ? 'Waiting for its turn' : STATES.working : w.cutOff ? 'Interrupted' : w.waits ? 'Waiting for your check' : w.brought ? 'In the project' : w.made ? 'Ready to bring in' : STATES[w.state];
  const limits = l => `<p class="quiet">Part of this project can't be checked in a sandbox: ${esc(sentence(l))} Workers do the rest, then list what's left for you to check.</p>`;
  const sentence = l => l.map(x => x.replace(/\.$/, '')).join('; ') + '.';

  // workerCard is a button with one worker of a list, and cannotBuild why a project has none.
  window.workerCard = w => `<button class="card-w ${w.state === 'working' ? w.waiting ? '' : 'on' : w.state === 'asking' ? 'asks' : w.waits && !w.cutOff ? 'waits' : ''}" data-do="open" data-id="${esc(w.id)}"><b>${esc(w.title)}</b><span class="how ${w.state === 'working' ? w.waiting ? '' : 'on' : w.brought && !w.waits ? 'ok' : ''}"><span>${esc(w.state === 'working' ? w.steps.at(-1)?.text ?? STATES.working : w.state === 'asking' ? `${STATES.asking}: ${w.report.question}` : state(w))}</span></span><small>${facts(w)}</small></button>`;
  window.cannotBuild = missing => `<p>This project can't be built in a sandbox: ${esc(sentence([missing]))} So it has no workers. Chat, notes and backlog still work.</p><div class="acts"><button class="btn" data-do="try-again">Try again</button></div>`;

  class Lane extends HTMLElement {
    static observedAttributes = ['project', 'item', 'worker', 'status'];
    get at() { return `/api/lanes/${encodeURIComponent(this.getAttribute('project'))}`; }
    connectedCallback() {
      this.onclick = e => { const b = e.target.closest('[data-do]'); if (b) this.act(b.dataset.do, b); };
      this.onchange = e => { if (e.target.name === 'model') { picked.set(this.source, e.target.value); this.draw(); } };
      this.draw(); this.load();
    }
    disconnectedCallback() { clearTimeout(this.next); this.turn = 0; }
    attributeChangedCallback(name, was, is) { if (this.isConnected && was !== is) { if (name !== 'status') this.said = this.clash = ''; this.draw(); this.load(); } }
    async load() {
      clearTimeout(this.next);
      const source = this.source, turn = this.turn = (this.turn ?? 0) + 1;
      let got;
      try { const res = await fetch(source); got = await res.json(); if (!res.ok) got = { error: res.status === 404 ? '' : got.error }; } catch { got = known.get(source); }
      if (turn !== this.turn || !this.isConnected) return;
      const before = known.get(source);
      known.set(source, got);
      if (JSON.stringify(before) !== JSON.stringify(got)) this.draw();
      if (this.busy(before) && !this.busy(got)) {
        this.tell();
        setTimeout(() => this.tell(), 1000); // the item changes a moment after its worker
      }
      if (this.busy(got)) this.next = setTimeout(() => this.load(), 1000);
    }
    draw() {
      const got = known.get(this.source), html = !got || got.error === '' ? '' : got.error ? `<div class="wk"><p class="bad">${esc(got.error)}</p></div>` : this.html(got);
      const steps = this.querySelector('.steps'), end = !steps || steps.scrollTop + steps.clientHeight > steps.scrollHeight - 8, top = steps?.scrollTop ?? 0;
      const at = this.contains(document.activeElement) && document.activeElement.dataset, focus = at?.do ? `[data-do="${at.do}"]${at.id ? `[data-id="${at.id}"]` : ''}` : at && document.activeElement.name && `[name="${document.activeElement.name}"]`;
      this.innerHTML = html;
      const now = this.querySelector('.steps');
      if (now) now.scrollTop = end ? now.scrollHeight : top;
      if (focus) this.querySelector(focus)?.focus({ preventScroll: true });
      this.querySelectorAll('details[data-open]').forEach(d => d.ontoggle = () => { const key = this.source + d.dataset.open; d.open ? opened.set(key, opened.get(key) ?? '') : opened.delete(key); if (d.open && d.dataset.path) this.change(d); });
    }
    open(key) { return opened.has(this.source + key) ? 'open' : ''; }
    tell() { document.dispatchEvent(new CustomEvent('lanes')); }
    async post(what, body = {}) {
      try {
        const res = await fetch(`${this.at}/${what}`, { method:'POST', headers:{ 'content-type':'application/json' }, body:JSON.stringify(body) }), said = await res.json();
        return said.error ? { refusal: said.error } : said;
      } catch { return { refusal:'qbs stopped answering. Start it again.' }; }
    }
    // during does what until it is done, with its button showing that.
    async during(button, text, what) {
      const was = button.textContent;
      button.disabled = true; button.textContent = text;
      const said = await what();
      button.disabled = false; button.textContent = was;
      this.said = said.refusal || '';
      return said;
    }
  }

  class Worker extends Lane {
    get source() { const id = this.getAttribute('worker'); return id ? `${this.at}/workers/${encodeURIComponent(id)}` : `${this.at}/items/${encodeURIComponent(this.getAttribute('item'))}`; }
    busy(got) { return ['working', 'asking'].includes(got?.worker?.state) || got?.closing; }
    html(got) {
      const w = got.worker, alone = this.hasAttribute('worker'), over = alone || ['done', 'dropped'].includes(this.getAttribute('status')), problem = this.said ? `<p class="bad" role="alert">${esc(this.said)}</p>` : '';
      const pick = picked.get(this.source) ?? '', usual = got.agents[0]?.name ?? '', option = (value, text) => `<option value="${esc(value)}" ${value === pick ? 'selected' : ''}>${esc(text)}</option>`;
      const builder = got.agents.find(a => a.models.some(m => m.name === pick))?.name ?? usual;
      const whom = `<select name="model" aria-label="Who builds it">${option('', `${usual}, its usual model`)}${got.agents.map(a => `<optgroup label="${esc(a.name)}">${a.models.map(m => option(m.name, `${agentWith(a.name, m.name)}: ${m.for}`)).join('')}</optgroup>`).join('')}</select>`;
      const give = (text, look = '') => got.refusal || over ? '' : `<button class="btn ${look}" data-do="give">${text}</button>${whom}`;
      const refused = got.refusal && !over ? `<p>${esc(got.refusal)} <a href="/?project=${encodeURIComponent(this.getAttribute('project'))}">See why</a></p>` : '';
      if (!w) return over ? '' : `<div class="wk">${refused || `<div class="acts">${give('Give it to a worker', 'primary')}</div><p class="quiet">${esc(builder)} builds it in a sandbox, on its own copy. The project stays as it is until you bring the work in.</p>${got.limits.length ? limits(got.limits) : ''}`}${problem}</div>`;
      const what = alone ? `<h2 class="what">${esc(w.title)}</h2>${w.item ? `<p class="quiet"><a href="/p/${encodeURIComponent(this.getAttribute('project'))}/items/${encodeURIComponent(w.item)}">Backlog item ${esc(w.item.split('-')[0])}</a></p>` : ''}` : '';
      const steps = `<ol class="steps" tabindex="0" aria-label="What the worker does">${w.steps.map(s => `<li class="${s.said ? 'said' : ''}">${esc(s.text)}</li>`).join('')}</ol>`;
      const behind = w.behind ? `<p class="quiet">${esc(w.behind)}</p>` : '';
      const used = w.tokens.length ? `<ul class="tokens">${w.tokens.map(t => `<li>${esc(modelName(t.model))}: ${esc(tokenSplit(t))}</li>`).join('')}</ul>` : '';
      if (w.state === 'working') return `<div class="wk">${what}<h3>${w.waiting ? 'Waiting for its turn' : '<span class="turning"></span>A worker is at this'} <span class="n">${facts(w)}</span></h3>${used}${behind}${steps}<div class="acts"><button class="btn" data-do="stop">Stop</button><span class="quiet">You can close this page.</span></div>${problem}</div>`;
      if (w.state === 'asking') return `<div class="wk">${what}<h3>${STATES.asking} <span class="n">${facts(w)}</span></h3>${used}<div class="halt"><b>It asks</b><p>${esc(w.report.question)}</p></div><p class="quiet">The chat answers it, or asks you. You can also write the answer to the chat. Nothing of the worker runs meanwhile, and what it made is kept.</p><details data-open="steps" ${this.open('steps')}><summary class="quiet">What it did</summary>${steps}</details><div class="acts"><a class="btn primary" href="/?project=${encodeURIComponent(this.getAttribute('project'))}&page=chat">Open the chat</a><button class="btn" data-do="stop">Stop</button></div>${problem}</div>`;
      const r = w.report, brought = w.brought ? `<p class="ok">In the project, on the branch ${esc(w.brought)}, as one step in its history.</p>${w.large ? `<p class="quiet">${esc(w.large)}</p>` : ''}` : '';
      // Work that was interrupted, stopped or failed goes on from where it was.
      const goesOn = w.canCarryOn && !got.refusal && (alone || !over) ? `<button class="btn primary" data-do="carry-on">Carry on</button>` : '';
      const trouble = w.cutOff ? `<div class="halt">${cutOff(w.cutOff, false)}</div>` : w.trouble ? `<p class="bad">${esc(w.trouble)}</p>` : '';
      const help = { 'sign-in': `<div class="acts"><a class="btn" href="/?page=setup">Sign in to ${esc(w.agent)} in Setup</a></div>`, setup: '<div class="acts"><a class="btn" href="/?page=setup">Open Setup</a></div>' }[w.help] ?? '';
      const head = `${what}<h3>${esc(w.waits && !w.cutOff ? STATES[w.state] : state(w))} <span class="n">${facts(w)}</span></h3>${used}`;
      const did = `<details data-open="steps" ${this.open('steps')}><summary class="quiet">What it did</summary>${steps}</details>`;
      if (!w.made) return `<div class="wk">${head}${trouble}${help}${w.state === 'finished' ? `<p>It changed nothing.${r.summary ? ` ${esc(r.summary)}` : ''}</p>${r.left.length ? `<p>What is missing:</p>${list(r.left)}` : ''}` : ''}${did}${refused}<div class="acts">${goesOn}${give('Give it to a worker again', goesOn ? '' : 'primary')}</div>${problem}</div>`;
      const runs = w.changes.some(c => c.runs && !c.starts), starts = w.changes.some(c => c.starts);
      const changed = `<div><h3>What it changed <span class="n">${w.changes.length} ${w.changes.length === 1 ? 'file' : 'files'}</span></h3>${runs ? '<small>What is marked is named like a test or a build script. Those run as soon as you test or build, and any other file can too.</small>' : '<small>Any of it can run when you build or test the project.</small>'}${starts ? `<small>A file marked “starts by itself” can start programs on your computer without you building or testing, such as when you open the folder in an editor or with an agent, or use Git.${w.brought ? '' : ' The chat cannot bring this in. Read it before you do.'}</small>` : ''}</div>
        <div class="files">${w.changes.map(c => `<details data-open="file ${esc(c.path)}" data-path="${esc(c.path)}" ${this.open('file ' + c.path)}><summary><span class="path">${esc(c.path)}</span>${c.starts ? '<span class="starts">starts by itself</span>' : c.runs ? '<span class="runs">runs in a check</span>' : ''}<span class="num">${esc(c.kind)}${c.added || c.removed ? ` +${c.added} −${c.removed}` : ''}</span></summary>${this.shown(c.path)}</details>`).join('')}</div>`;
      const check = w.waits ? `<div class="check"><h3>Waiting for your check</h3><p>Not done yet. Check these yourself:</p>${list(r.left)}<p>This runs code a worker wrote on your computer, outside the sandbox. Look at what changed first.</p><div class="acts"><button class="btn primary" data-do="checked">I checked it</button></div></div>`
        : w.checked ? `<details data-open="left" ${this.open('left')}><summary class="ok">You checked what the worker could not</summary>${list(r.left)}</details>` : '';
      const copy = w.copy ? `<div class="acts"><code class="command">${esc(w.copy)}</code><button class="btn" data-do="copy-path">Copy the path</button></div><small>The files as the worker left them, without anything of Git's. qbs ran nothing in it, and deletes it when you clear the project's sandbox.</small>` : '';
      return `<div class="wk">${head}${trouble}${help}${brought}${behind}${r.summary ? `<p>${esc(r.summary)}</p>` : ''}${changed}${check}
        ${r.look.length ? `<div><h3>For you to judge</h3>${list(r.look)}</div>` : ''}
        ${r.checked.length ? `<details data-open="checked" ${this.open('checked')}><summary class="quiet">What the worker checked</summary>${list(r.checked)}</details>` : ''}${did}
        ${w.brought ? '' : `<div class="acts">${goesOn}<button class="btn ${w.waits || goesOn ? '' : 'primary'}" data-do="bring-in">Bring it into the project</button><button class="btn" data-do="copy">Put a copy in a folder</button>${give('Give it to a worker again')}</div>`}${copy}${this.clash ?? ''}${problem}${w.brought ? '' : refused}</div>`;
    }
    shown(path) {
      const text = opened.get(this.source + 'file ' + path);
      if (!text) return '';
      const from = text.indexOf('\n@@'), lines = (from < 0 ? text : text.slice(from + 1)).split('\n');
      return `<pre>${lines.map(l => `<span class="${l[0] === '+' ? 'plus' : l[0] === '-' ? 'minus' : l[0] === '@' ? 'at' : ''}">${esc(l)}</span>`).join('')}</pre>`;
    }
    async change(d) {
      const path = d.dataset.path, key = this.source + d.dataset.open, w = known.get(this.source).worker;
      if (opened.get(key)) return;
      let text;
      try { text = (await (await fetch(`${this.at}/workers/${w.id}/change?path=${encodeURIComponent(path)}`)).json()).text; } catch {}
      if (opened.has(key)) opened.set(key, text || 'There is nothing to show of this file.');
      this.draw();
    }
    async act(what, button) {
      const w = known.get(this.source)?.worker, item = this.getAttribute('item');
      this.clash = '';
      if (what === 'give') {
        if (w?.made && !w.brought && !confirm('What the last worker made is then left behind. Go on?')) return;
        for (const key of [...opened.keys()]) if (key.startsWith(this.source)) opened.delete(key);
        await this.during(button, 'Starting…', () => this.post('give', { item, model:picked.get(this.source) ?? '' }));
      }
      else if (what === 'carry-on') await this.during(button, 'Starting…', () => this.post('carry-on', { worker: w.id }));
      else if (what === 'stop') await this.during(button, 'Stopping…', () => this.post('stop', { worker: w.id }));
      else if (what === 'checked') await this.during(button, 'Saving…', () => this.post('checked', { worker: w.id }));
      else if (what === 'copy') await this.during(button, 'Copying…', () => this.post('copy', { worker: w.id }));
      else if (what === 'bring-in') {
        const said = await this.during(button, 'Bringing it in…', () => this.post('bring-in', { worker: w.id }));
        if (said.clash?.length) this.clash = `<div class="check"><h3>Nothing changed in the project</h3><p>Newer work changed the same places in these files:</p>${list(said.clash)}<p>Give it to a worker again, which then starts from the newest version.</p></div>`;
        if (said.unsaved?.length) this.clash = `<div class="check"><h3>Nothing changed in the project</h3><p>These files on your computer are in the way. You changed them and did not commit that yet, or Git ignores them:</p>${list(said.unsaved)}<p>Commit, undo or move them, then bring it in again.</p></div>`;
      }
      else if (what === 'copy-path') {
        navigator.clipboard.writeText(w.copy).then(() => { button.textContent = 'Copied'; }, () => prompt('Your browser did not let qbs copy this. Copy it here:', w.copy));
        return;
      }
      await this.load(); this.draw(); this.tell();
    }
  }

  class Project extends Lane {
    get source() { return this.at; }
    busy(got) { return got?.workers?.some(w => ['working', 'asking'].includes(w.state)); }
    html(got) {
      const problem = this.said ? `<p class="bad" role="alert">${esc(this.said)}</p>` : '';
      const kind = got.missing ? cannotBuild(got.missing)
        : got.limits.length ? `<p>Part of this project can't be checked in a sandbox: ${esc(sentence(got.limits))} Workers do the rest, then list what's left for you to check.</p><p><button class="link" data-do="try-again">That is not so any more</button></p>`
        : got.known ? '<p class="quiet">Workers met nothing here that they could not build and test in a sandbox.</p>'
        : '<p class="quiet">No worker has reported on this project yet, so qbs does not know if all of it can be built and tested in a sandbox. The first one finds out, and it then says so here.</p>';
      const rows = got.workers.length ? `<div class="cards">${got.workers.slice(0, 12).map(workerCard).join('')}</div>` : '';
      const kept = got.sandboxes ? `<p class="quiet">${got.sandboxes === 1 ? 'A sandbox is' : `${got.sandboxes} sandboxes are`} kept for the next worker, with the tools that were fetched. <button class="link" data-do="clear">Clear ${got.sandboxes === 1 ? 'it' : 'them'}</button></p>` : '';
      // What leaves this computer is said before it does, and off is off at once.
      const others = 'What a free worker reads and writes, such as this project’s code, its notes and your instructions for agents, goes to OpenCode, which may use it to improve its services, and to whoever runs the model for it, who by OpenCode’s word keeps nothing.';
      const free = got.missing ? '' : got.freeModels ? `<p class="quiet">Free models may work here. ${others} <button class="link" data-do="free-off">Turn them off</button></p>`
        : opened.has(this.source + 'free') ? `<div class="halt" role="group" aria-label="Free models"><b>Let free models work on this project?</b><p>${others}</p><p>They cost nothing and need no sign-in. They are weaker than Claude, and any of them can be gone one day. Leave them off for work that is private or belongs to others.</p><div class="acts"><button class="btn" data-do="free-on">Allow them for ${esc(this.getAttribute('project'))}</button><button class="btn ghost" data-do="free-no">Leave them off</button></div></div>`
        : '<p class="quiet">Free models are off here. <button class="link" data-do="free-ask">What they are</button></p>';
      return `<section><h2 class="sec">Workers</h2><div class="wk">${kind}${rows}${kept}${free}${problem}</div></section>`;
    }
    async act(what, button) {
      if (what === 'open') { showWorker(this.getAttribute('project'), button.dataset.id); return; }
      if (what.startsWith('free-')) {
        what === 'free-ask' ? opened.set(this.source + 'free', '') : opened.delete(this.source + 'free');
        if (what === 'free-on' || what === 'free-off') { await this.during(button, 'One moment…', () => this.post('free-models', { allow:what === 'free-on' })); await this.load(); }
        this.draw();
        this.querySelector('[data-do^="free-"]')?.focus();
        return;
      }
      if (what === 'clear' && !confirm(`Clear what is kept for workers?${this.busy(known.get(this.source)) ? ' The one that is at work is stopped.' : ''} The next one fetches its tools again. Copies you made to check are deleted. What workers made can still be brought in, but the chat cannot send it back to them.${known.get(this.source)?.unsaved ? ' What a worker made last could not be saved, and clearing loses it.' : ''}`)) return;
      await this.during(button, what === 'clear' ? 'Clearing…' : 'One moment…', () => this.post(what));
      await this.load(); this.draw(); this.tell();
    }
  }

  // <qbs-list project> is what the chat works through. Whoever holds it calls show with the list that
  // qbs answered, or null.
  class List extends HTMLElement {
    connectedCallback() { this.onclick = e => { const b = e.target.closest('[data-list]'); if (b) this.act(b); }; }
    show(list) {
      const html = list ? this.html(list) : '';
      if (html === this.shown) return;
      const at = this.contains(document.activeElement) && document.activeElement.dataset;
      this.innerHTML = this.shown = html;
      if (at?.list) this.querySelector(`[data-list="${at.list}"]${at.item ? `[data-item="${at.item}"]` : ''}`)?.focus({ preventScroll:true });
    }
    html(list) {
      if (list.problem) return `<section><h2 class="sec">Working through the backlog</h2><div class="wk"><p class="bad">${esc(list.problem)}</p></div></section>`;
      const project = encodeURIComponent(this.getAttribute('project'));
      const button = (what, text, p, more = '') => `<button class="link" data-list="${what}" data-item="${esc(p.item)}" ${more}>${text}</button>`;
      const row = (p, i) => `<li data-state="${p.state}"><a href="/p/${project}/items/${encodeURIComponent(p.item)}">${esc(p.title)}</a><span class="how ${p.state === 'working' ? 'on' : p.state === 'done' ? 'ok' : ''}"><span>${esc(listState(p))}</span></span>${
        p.state === 'out' ? button('back', 'Put back', p) : p.over ? '' : `<span class="acts">${!p.begun && list.places.slice(0, i).some(q => !q.begun) ? button('up', 'Move up', p, `aria-label="Move up: ${esc(p.title)}"`) : ''}${button('out', 'Take out', p, `aria-label="Take out: ${esc(p.title)}"`)}</span>`}</li>`;
      return `<section><h2 class="sec">Working through the backlog</h2><div class="wk"><p class="quiet">${esc(listCount(list))}</p><ol class="listed">${list.places.map(row).join('')}</ol>${list.over ? '' : list.refusal ? `<p>${esc(list.refusal)}</p>` : list.idle ? '<p>Nobody is at it.</p>' : ''}<div class="acts">${listButtons(list)}</div><p class="bad" role="alert" hidden></p></div></section>`;
    }
    async act(b) {
      const what = b.dataset.list, item = b.dataset.item;
      if (what === 'out' && b.closest('li').dataset.state === 'working' && !confirm('A worker is at this. It is stopped, and what it made is kept. Take it out?')) return;
      b.disabled = true;
      let why;
      try { why = (await (await fetch(`/api/lanes/${encodeURIComponent(this.getAttribute('project'))}/list/${what}`, { method:'POST', headers:{ 'content-type':'application/json' }, body:JSON.stringify({ item }) })).json()).error; }
      catch { why = 'qbs stopped answering. Start it again.'; }
      b.disabled = false;
      const bad = this.querySelector('[role=alert]');
      if (bad) { bad.textContent = why ?? ''; bad.hidden = !why; }
      document.dispatchEvent(new CustomEvent('lanes'));
    }
  }
  const listState = p => ({ next:'Can start', blocked:`Waits for ${p.behind}`, crowded:`Waits for ${p.behind}, which changes the same files`, working:'A worker is at it', asking:'Its worker waits for an answer', ended:'Its worker ended. The chat looks at it',
    check:'Waiting for your check', done:p.outside ? 'Done. What its worker made is not in the project' : 'Done', dropped:'Dropped', out:'You took it out', left:`Not built. ${p.left}`, gone:'Not in the backlog any more' })[p.state];
  window.listCount = list => `${list.places.filter(p => p.state === 'done').length} of ${list.places.length} done${!list.over && list.stopped ? ', stopped' : ''}`;
  window.listButtons = list => { const go = '<button class="btn primary" data-list="go-on">Go on</button>', clear = '<button class="btn" data-list="clear">Clear the list</button>'; return list.over || list.refusal ? clear : list.stopped ? go + clear : `${list.idle ? go : ''}<button class="btn" data-list="stop">Stop the list</button>`; };

  // What runs at a project's address, and a button that stops it, or why it did not start.
  class Served extends HTMLElement {
    get project() { return this.getAttribute('project'); }
    get inLane() { return this.hasAttribute('lane'); }
    connectedCallback() {
      this.onclick = e => { if (e.target.closest('[data-stop-serving]')) this.stop(e.target.closest('button')); };
      this.told = () => this.inLane ? this.draw(workshop.lanes.get(this.project)?.served) : this.load();
      for (const event of this.inLane ? ['workshop'] : ['lanes', 'visibilitychange']) document.addEventListener(event, this.told);
      this.told();
    }
    disconnectedCallback() { clearTimeout(this.next); this.turn = 0; for (const event of ['workshop', 'lanes', 'visibilitychange']) document.removeEventListener(event, this.told); }
    async load() {
      clearTimeout(this.next);
      const turn = this.turn = (this.turn ?? 0) + 1;
      if (document.hidden) return;
      let got;
      try { const res = await fetch(`/api/lanes/${encodeURIComponent(this.project)}/served`); if (res.ok) got = await res.json(); } catch {}
      if (turn !== this.turn || !this.isConnected) return;
      if (got) this.draw(got.served);
      // The chat starts it while this page is open.
      this.next = setTimeout(() => this.load(), got?.served?.state === 'starting' ? 1000 : 3000);
    }
    draw(served) {
      const html = served ? this.html(served) : '';
      if (html === this.shown) return;
      this.innerHTML = this.shown = html;
    }
    html({ state, address, note, why }) {
      const stop = text => `<button class="link" data-stop-serving="1">${text}</button>`;
      if (state === 'running') return `<p><b class="up">● Running</b> <a href="${esc(address)}" target="_blank" rel="noopener noreferrer">${esc(address.replace(/^http:\/\/|\/$/g, ''))}</a> ${stop('Stop')}</p>${note ? `<p class="quiet">${esc(note)}</p>` : ''}`;
      if (state === 'starting') return `<p><span class="turning"></span><b>Starting to run</b> ${esc(note)} ${stop('Stop')}</p>`;
      return `<p><b class="down">▲ It did not start</b> ${this.inLane ? `<a href="/?project=${encodeURIComponent(this.project)}&page=chat">See why</a> ` : ''}${stop('Dismiss')}</p>${this.inLane ? '' : `<pre>${esc(why)}</pre>`}`;
    }
    async stop(button) {
      button.disabled = true; button.textContent = 'Stopping…';
      try { await fetch(`/api/lanes/${encodeURIComponent(this.project)}/served/stop`, { method:'POST', headers:{ 'content-type':'application/json' }, body:'{}' }); } catch {}
      this.shown = null;
      if (this.inLane) await workshop.load(); else await this.load();
    }
  }

  // While another qbs looks after the folder, this one leaves that one's workers alone. It says so
  // on every page until the other one is gone.
  const note = Object.assign(document.createElement('div'), { className:'elsewhere', hidden:true });
  note.setAttribute('role', 'status');
  document.body.prepend(note);
  (async function look() {
    if (!document.hidden) try {
      const res = await fetch('/api/elsewhere'), { why } = await res.json();
      note.hidden = !why;
      if (why && note.textContent !== why) note.textContent = why;
    } catch {}
    setTimeout(look, 3000);
  })();

  customElements.define('qbs-served', Served);
  customElements.define('qbs-list', List);
  customElements.define('qbs-worker', Worker);
  customElements.define('qbs-lane', Project);
}
