// All lanes at once, for a page that shows many projects. It asks qbs once for all of them, and
// has two elements that a page puts where it likes: <qbs-now project> shows the question that
// waits, what waits for the user's check, the workers and what was said last, and
// <qbs-say project> is a box to write to the project's chat. They use esc of markdown.js, and
// showWorker, workerCard, cannotBuild, cutOff and what is said of a list of lanes.js.
//
// workshop.lanes has them by project, and workshop.atOnce how many workers work at a time. After each change the page gets a "workshop" event, and a
// "lanes" one when the backlog may have changed too.
const workshop = { lanes: new Map(), atOnce: 0 };
// keep brings the children of box in line with list, a key and HTML of one element for each. What
// stays the same is not touched, so nobody loses their place, or a click, to an answer of qbs's.
workshop.keep = (box, list) => {
  const keys = new Set(list.map(([key]) => key));
  // What goes, goes first, so that nothing that stays has to move.
  for (const child of [...box.children]) if (!keys.has(child.dataset.key)) child.remove();
  const had = new Map([...box.children].map(child => [child.dataset.key, child]));
  let last = null;
  for (const [key, html] of list) {
    let child = had.get(key);
    if (child?.shown !== html) {
      const next = Object.assign(document.createElement('template'), { innerHTML: html }).content.firstElementChild;
      if (child) { child.className = next.className; child.replaceChildren(...next.childNodes); } else child = next;
      child.dataset.key = key; child.shown = html;
    }
    const place = last ? last.nextElementSibling : box.firstElementChild;
    if (place !== child) box.insertBefore(child, place);
    last = child;
  }
};
{
  let next = 0, turn = 0, told = '';
  const working = lane => lane.workers.filter(w => w.state === 'working' && !w.waiting).length, queued = lane => lane.workers.filter(w => w.waiting).length;
  // What of a lane waits for the user: checks, a chat that cannot go on, or work that was
  // interrupted, which lane.cutOff says. Its question is its own.
  const asking = lane => lane.workers.filter(w => w.state === 'asking');
  Object.assign(workshop, {
    working, queued, post,
    checks: lane => lane.workers.filter(w => w.waits && !w.cutOff).length,
    stopped: lane => !!lane.trouble && !lane.cutOff && !lane.busy,
    doing: lane => [working(lane) && `${working(lane)} working`, queued(lane) && `${queued(lane)} waiting`, asking(lane).length && `${asking(lane).length} asking`].filter(Boolean).join(', ') || (lane.busy ? 'Chat is thinking' : 'Nobody working'),
    async load() {
      clearTimeout(next);
      const mine = ++turn;
      let got = null;
      if (!document.hidden) try { const res = await fetch('/api/lanes'); if (res.ok) { const all = await res.json(); got = all.lanes; workshop.atOnce = all.atOnce; } } catch {}
      if (mine !== turn) return;
      if (got) {
        workshop.lanes = new Map(got.map(lane => [lane.project, lane]));
        document.dispatchEvent(new CustomEvent('workshop'));
        const now = JSON.stringify(got.map(l => [l.project, l.busy, l.missing, l.list?.places.map(p => p.state), l.workers.map(w => [w.id, w.state, w.waits, w.checked, w.brought])])), was = told;
        told = now;
        if (was && was !== now) document.dispatchEvent(new CustomEvent('lanes', { detail:'workshop' }));
      }
      const busy = [...workshop.lanes.values()].some(lane => lane.busy || working(lane) || queued(lane) || lane.served?.state === 'starting');
      next = setTimeout(workshop.load, busy && document.querySelector('qbs-now') ? 1000 : 3000);
    },
    // say sends text to the chat of project, as an answer to question when that is not 0, and
    // returns why it was not taken, or ''.
    async say(project, text, question = 0) {
      const why = await post(project, 'chat', { text, question });
      await workshop.load();
      return why;
    },
  });
  // post asks for something in the lane of project, or in all of them without one.
  async function post(project, what, body = {}) {
    try {
      const said = await (await fetch(`/api/lanes/${project ? `${encodeURIComponent(project)}/` : ''}${what}`, { method:'POST', headers:{ 'content-type':'application/json' }, body:JSON.stringify(body) })).json();
      return said.error || said.refusal || '';
    } catch { return 'qbs stopped answering. Start it again.'; }
  }
  document.addEventListener('visibilitychange', () => { if (!document.hidden) workshop.load(); });
  document.addEventListener('lanes', e => { if (e.detail !== 'workshop') workshop.load(); });

  class Part extends HTMLElement {
    get project() { return this.getAttribute('project'); }
    get lane() { return workshop.lanes.get(this.project); }
    connectedCallback() { this.make?.(); this.drawn = () => this.draw?.(); document.addEventListener('workshop', this.drawn); this.drawn(); }
    disconnectedCallback() { document.removeEventListener('workshop', this.drawn); }
  }

  class Now extends Part {
    make() {
      this.className = 'wk';
      this.onclick = async e => {
        const b = e.target.closest('button'); if (!b) return;
        if (b.dataset.id) { showWorker(this.project, b.dataset.id); return; }
        // One answer is sent once, however often it is pressed.
        if (this.sending) return;
        this.sending = true;
        if (b.dataset.answer) { this.said = await workshop.say(this.project, b.dataset.answer, +b.closest('[data-n]').dataset.n); }
        else if (b.dataset.list || ['try-again', 'carry-on', 'leave'].includes(b.dataset.do)) { this.said = await post(this.project, b.dataset.list ? `list/${b.dataset.list}` : b.dataset.do); await workshop.load(); document.dispatchEvent(new CustomEvent('lanes', { detail:'workshop' })); }
        this.sending = false;
        this.draw();
        // It is about something that is over soon.
        if (this.said) setTimeout(() => { this.said = ''; this.draw(); }, 10000);
      };
    }
    draw() {
      const lane = this.lane, chat = `/?project=${encodeURIComponent(this.project)}&page=chat`;
      if (!lane) { workshop.keep(this, []); return; }
      const { question:q, last } = lane, waits = lane.workers.filter(w => w.waits && !w.cutOff);
      // A project that cannot be built offers no worker, only what still waits for a check.
      const asks = asking(lane), others = lane.missing ? [] : lane.workers.filter(w => !waits.includes(w) && !asks.includes(w));
      const list = [];
      if (q) list.push([`question ${q.n}`, `<div class="ask" data-n="${q.n}"><b>${esc(q.text)}</b><div class="acts">${q.list.map((a, i) => `<button class="btn ${i ? '' : 'primary'}" data-answer="${esc(a)}">${esc(a)}</button>`).join('')}</div></div>`]);
      if (this.said) list.push(['said', `<p class="wrong" role="alert">${esc(this.said)}</p>`]);
      if (lane.problem) list.push(['problem', `<p class="wrong">${esc(lane.problem)}</p>`]);
      if (workshop.stopped(lane)) list.push(['trouble', `<div class="halt"><b>The chat cannot go on</b><p>${esc(lane.trouble)}</p><a class="btn" href="${esc(chat)}">See what to do</a></div>`]);
      if (lane.cutOff) list.push(['cut-off', `<div class="halt">${cutOff(lane.cutOff)}</div>`]);
      if (asks.length) list.push(['h-asks', `<h3>Waiting for an answer <span>${asks.length}</span></h3>`], ...asks.map(w => [`worker ${w.id}`, workerCard(w)]));
      if (waits.length) list.push(['h-checks', `<h3>Waiting for your check <span>${waits.length}</span></h3>`], ...waits.map(w => [`worker ${w.id}`, workerCard(w)]));
      if (lane.list?.problem) list.push(['list', `<p class="wrong">${esc(lane.list.problem)}</p>`]);
      else if (lane.list) {
        const next = lane.list.places.find(p => p.state === 'next');
        list.push(['h-list', `<h3>Working through the backlog <span>${esc(listCount(lane.list))}</span></h3>`], ['list', `<div class="onlist">${next ? `<p>Next: ${esc(next.title)}</p>` : ''}<div class="acts">${listButtons(lane.list)}<a href="${esc(chat)}">See the list</a></div></div>`]);
      }
      if (lane.missing) list.push(['h-workers', '<h3>Workers</h3>'], ['missing', `<div class="cannot">${cannotBuild(lane.missing)}</div>`]);
      else if (others.length) list.push(['h-workers', '<h3>Workers</h3>']);
      list.push(...others.map(w => [`worker ${w.id}`, workerCard(w)]));
      if (last && !q) list.push(['last', `<a class="last" href="${esc(chat)}"><b>${last.kind === 'user' ? 'You' : 'Chat'}</b> ${esc(plain(last.text))}</a>`]);
      workshop.keep(this, list);
    }
  }
  // plain is what a chat wrote without the marks of its Markdown, for a few lines of a lane.
  const plain = text => text.replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1').replace(/^\s*(#+|[-*+]|\d+\.|>)\s+/gm, '').replace(/[`*]+/g, '');

  class Say extends Part {
    make() {
      // The box of the chat itself has the same draft.
      const name = this.project, draft = `qbs-chat ${name}`;
      this.innerHTML = `<form class="say"><textarea rows="1" aria-label="Message for ${esc(name)}" placeholder="Message ${esc(name)}"></textarea><button>Send</button></form><p class="wrong" role="alert" hidden></p>`;
      const box = this.querySelector('textarea'), form = this.querySelector('form'), why = this.querySelector('p');
      box.value = localStorage.getItem(draft) ?? '';
      box.oninput = () => box.value ? localStorage.setItem(draft, box.value) : localStorage.removeItem(draft);
      box.onkeydown = e => { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); form.requestSubmit(); } };
      form.onsubmit = async e => {
        e.preventDefault();
        const text = box.value;
        if (!text.trim() || this.sending) return;
        this.sending = true;
        const refusal = await workshop.say(name, text);
        this.sending = false;
        why.textContent = refusal; why.hidden = !refusal;
        if (!refusal && box.value === text) { box.value = ''; localStorage.removeItem(draft); }
      };
    }
  }

  customElements.define('qbs-now', Now);
  customElements.define('qbs-say', Say);
}
