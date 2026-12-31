// The chat of a project, as an element that any page of qbs can hold: <qbs-chat project>. It
// uses md and esc of markdown.js, <qbs-lane>, <qbs-list>, <qbs-served> and showWorker and cutOff of lanes.js, and the
// elements of numbers.js. What a page puts inside it stands beside the chat, below the workers.
{
  // An AI writes this, which may have read what somebody else wrote. A picture would be fetched
  // from wherever that says as soon as it shows, so each one that md made becomes a link.
  const words = text => md(text).replace(/<img src="([^"]*)" alt="([^"]*)">/g, '<a href="$1" target="_blank" rel="noopener">$2</a>');
  const list = items => `<ul>${items.map(i => `<li>${esc(i)}</li>`).join('')}</ul>`;

  class Chat extends HTMLElement {
    get name() { return this.getAttribute('project'); }
    get at() { return `/api/lanes/${encodeURIComponent(this.name)}/chat`; }
    get draft() { return `qbs-chat ${this.name}`; }
    connectedCallback() {
      this.last = 0; this.question = 0;
      const beside = [...this.children].filter(child => !child.matches('.ct'));
      this.innerHTML = `<div class="ct"><section class="talk" aria-label="Chat"><div class="log" tabindex="0" role="log" aria-label="Conversation"></div><div class="now"></div>
        <form><textarea aria-label="Message for ${esc(this.name)}" placeholder="Tell ${esc(this.name)} what to do"></textarea><div><qbs-model project="${esc(this.name)}"></qbs-model><span class="said" role="status">Enter sends, Shift and Enter starts a line</span><button type="button" class="btn" data-stop="1" hidden>Stop</button><button class="btn primary">Send</button></div></form></section>
        <aside><qbs-served project="${esc(this.name)}"></qbs-served><qbs-list project="${esc(this.name)}"></qbs-list><qbs-lane project="${esc(this.name)}"></qbs-lane><qbs-plan project="${esc(this.name)}"></qbs-plan><qbs-tokens project="${esc(this.name)}"></qbs-tokens></aside></div>`;
      this.querySelector('qbs-lane').after(...beside);
      this.log = this.querySelector('.log'); this.box = this.querySelector('textarea');
      // What was typed and not sent is there again when the page is.
      this.box.value = localStorage.getItem(this.draft) ?? '';
      this.box.oninput = () => this.box.value ? localStorage.setItem(this.draft, this.box.value) : localStorage.removeItem(this.draft);
      this.box.onkeydown = e => { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); this.send(); } };
      this.querySelector('form').onsubmit = e => { e.preventDefault(); this.send(); };
      this.onclick = e => {
        const b = e.target.closest('button'); if (!b) return;
        if (b.dataset.answer) this.say(b.dataset.answer, +b.closest('[data-n]').dataset.n);
        else if (b.dataset.look) showWorker(this.name, b.dataset.look);
        else if (['carry-on', 'leave'].includes(b.dataset.do)) this.post(`/../${b.dataset.do}`, {}).then(() => document.dispatchEvent(new CustomEvent('lanes')));
        else if (b.dataset.stop) { b.disabled = true; b.textContent = 'Stopping…'; this.post('/stop', {}); }
        else if (b.dataset.again) this.post('/try-again', {});
        else if (b.dataset.copy) navigator.clipboard.writeText(b.dataset.copy).then(() => { b.textContent = 'Copied'; }, () => prompt('Your browser did not let qbs copy this. Copy it here:', b.dataset.copy));
      };
      this.told = () => this.load();
      document.addEventListener('lanes', this.told);
      this.load();
    }
    disconnectedCallback() { clearTimeout(this.next); this.turn = 0; document.removeEventListener('lanes', this.told); }
    async load() {
      clearTimeout(this.next);
      const turn = this.turn = (this.turn ?? 0) + 1;
      let got;
      try { const res = await fetch(`${this.at}?after=${this.last}`); got = await res.json(); if (!res.ok) throw new Error(got.error); }
      catch (e) { got = { error: e instanceof TypeError ? 'qbs stopped answering. Start it again.' : e.message }; }
      if (turn !== this.turn || !this.isConnected) return;
      this.draw(got);
      this.next = setTimeout(() => this.load(), got.busy ? 500 : 2500);
    }
    draw(got) {
      const log = this.log, end = log.scrollTop + log.clientHeight > log.scrollHeight - 40, now = this.querySelector('.now');
      if (got.error) { now.innerHTML = `<p class="wrong" role="alert">${esc(got.error)}</p>`; return; }
      this.question = got.question; this.waits = got.waits;
      this.querySelector('qbs-list').show(got.list);
      if (got.entries.length) {
        log.querySelector('.hello')?.remove();
        log.insertAdjacentHTML('beforeend', got.entries.map(e => this.entry(e)).join(''));
        this.last = got.entries.at(-1).n;
        this.querySelector('qbs-lane').load(); // it may be about a worker
      } else if (!this.last && !log.firstChild) log.innerHTML = `<p class="hello">Say in plain words what you want built or changed. The chat plans it, gives it to workers in sandboxes, checks what they made and brings it into the project. You can close this page meanwhile.</p>`;
      // Only the question that waits has answers to press, and only what waits is marked so.
      for (const ask of log.querySelectorAll('.ask')) { const open = +ask.dataset.n === got.question; ask.classList.toggle('waits', open); ask.classList.toggle('over', !open); ask.querySelector('.acts').hidden = !open; }
      for (const left of log.querySelectorAll('.left')) { const waits = got.waits.includes(left.dataset.worker); left.classList.toggle('waits', waits); left.querySelector('b').textContent = waits ? 'Waiting for your check' : 'This does not wait for your check any more'; }
      const help = { 'sign-in':'<p>Run this in a terminal. Claude’s own command then lets you sign in, once for every project, and qbs sees nothing of it.</p><div class="acts"><code class="command">qbs workers sign-in</code><button class="btn" data-copy="qbs workers sign-in">Copy</button></div>', setup:'<div class="acts"><a class="btn" href="/?page=setup">Open Setup</a></div>' }[got.help] ?? '';
      const stop = this.querySelector('[data-stop]');
      if (stop.hidden === got.busy) { stop.hidden = !got.busy; stop.disabled = false; stop.textContent = 'Stop'; }
      const html = got.cutOff && !got.busy ? `<div class="halt">${cutOff(got.cutOff)}</div>` : got.trouble && !got.busy ? `<div class="trouble"><p class="wrong">${esc(got.trouble)}</p>${help}<div class="acts"><button class="btn primary" data-again="1">Try again</button><span class="note">Nothing you said is lost.</span></div></div>`
        : got.typing ? `<div class="md">${words(got.typing)}</div>` : got.busy ? '<p class="note at">Thinking</p>' : '';
      // While it types, that stands in the conversation, where all of it follows.
      const typed = log.querySelector('.typed') ?? Object.assign(document.createElement('div'), { className:'typed', ariaHidden:'true' });
      log.append(typed);
      typed.innerHTML = got.trouble && !got.busy ? '' : html; now.innerHTML = got.trouble && !got.busy ? html : '';
      if (end || got.entries.some(e => e.kind === 'user')) log.scrollTop = log.scrollHeight;
    }
    entry(e) {
      switch (e.kind) {
        case 'user': return `<p class="me">${esc(e.text)}</p>`;
        case 'chat': return `<div class="md">${words(e.text)}</div>`;
        case 'question': return `<div class="ask" data-n="${e.n}"><b>${esc(e.text)}</b><div class="acts">${e.list.map((a, i) => `<button class="btn ${i ? '' : 'primary'}" data-answer="${esc(a)}">${esc(a)}</button>`).join('')}</div></div>`;
        case 'check': return `<div class="left" data-worker="${esc(e.worker)}"><b></b><p>“${esc(e.text)}” is in the project. No worker could check this, so it is for you:</p>${list(e.list)}<div class="acts"><button class="btn" data-look="${esc(e.worker)}">See what changed</button></div></div>`;
        case 'trouble': return `<p class="wrong">${esc(e.text)}</p>`;
      }
      return `<p class="note">${esc(e.text)}</p>`;
    }
    async post(path, body) {
      let said;
      try { said = await (await fetch(this.at + path, { method:'POST', headers:{ 'content-type':'application/json' }, body:JSON.stringify(body) })).json(); }
      catch { said = { error:'qbs stopped answering. Start it again.' }; }
      this.querySelector('.said').textContent = said.error || said.refusal || '';
      this.load();
      return !said.error && !said.refusal;
    }
    say(text, question = 0) { return this.post('', { text, question }); }
    async send() {
      const text = this.box.value;
      if (!text.trim() || this.sending) return;
      this.sending = true;
      const taken = await this.say(text);
      this.sending = false;
      if (taken && this.box.value === text) { this.box.value = ''; localStorage.removeItem(this.draft); }
    }
  }
  customElements.define('qbs-chat', Chat);
}
