// The numbers of a project's lane, as elements that any page of qbs can hold: <qbs-model project>
// says which model the chat runs on, how hard it thinks and how full the conversation is, and
// lets the user choose; <qbs-tokens project> the tokens used today; <qbs-plan project> what is
// left of the plan, which is the same for every project. Each number comes from the agent's own
// command, and what that did not say is left out. They use esc of markdown.js, and modelName,
// tokenCount, tokenTotal and tokenSplit of lanes.js.
{
  // The elements of one project ask once, not each for itself.
  const reads = new Map();
  const read = project => {
    const last = reads.get(project);
    if (last && Date.now() - last.at < 1000) return last.got;
    const got = fetch(`/api/lanes/${encodeURIComponent(project)}/numbers`).then(r => r.ok ? r.json() : null).catch(() => null);
    reads.set(project, { at: Date.now(), got });
    return got;
  };

  class Numbers extends HTMLElement {
    get project() { return this.getAttribute('project'); }
    connectedCallback() { this.load(); }
    disconnectedCallback() { clearTimeout(this.next); this.turn = 0; }
    async load() {
      clearTimeout(this.next);
      const turn = this.turn = (this.turn ?? 0) + 1;
      const got = await read(this.project);
      if (turn !== this.turn || !this.isConnected) return;
      if (got) this.draw(got);
      this.next = setTimeout(() => this.load(), 2000);
    }
    draw(got) {
      this.got = got;
      const html = this.html(got);
      if (html === this.was) return; // so that an open list stays open
      const focus = this.contains(document.activeElement) && document.activeElement.name;
      this.innerHTML = this.was = html;
      if (focus) this.querySelector(`[name="${focus}"]`)?.focus();
    }
  }

  const effort = e => e === 'xhigh' ? 'Extra high effort' : `${e[0].toUpperCase()}${e.slice(1)} effort`;
  const option = (value, label, chosen) => `<option value="${esc(value)}" ${chosen ? 'selected' : ''}>${esc(label)}</option>`;

  class Model extends Numbers {
    connectedCallback() {
      this.onchange = e => this.choose(e.target.name, e.target.value);
      super.connectedCallback();
    }
    offer(got, value) { return got.offers.find(o => value ? o.value === value : o.model === got.model); }
    html(got) {
      if (!got.model && !got.offers.length) return '<span class="quiet">The model shows after the first answer</span>';
      const chosen = got.chosen.model || got.offers.find(o => o.value === 'default' && o.model === got.model)?.value || this.offer(got, '')?.value || '';
      const models = got.offers.map(o => option(o.value, `${modelName(o.model)}${o.value === 'default' ? ' (usual)' : ''}`, o.value === chosen));
      if (!chosen && got.model) models.unshift(option('', modelName(got.model), true));
      const efforts = this.offer(got, got.chosen.model)?.efforts ?? [];
      const thinks = efforts.length ? `<select name="effort" aria-label="How hard ${esc(got.agent)} thinks">${efforts.map(e => option(e, effort(e), e === (got.chosen.effort || got.effort))).join('')}</select>` : '';
      const percent = Math.round(100 * got.context.used / got.context.window);
      const full = got.context.window ? `<span class="quiet" title="${tokenCount(got.context.used)} of ${tokenCount(got.context.window)} tokens">${percent || !got.context.used ? `${percent}%` : 'under 1%'} full</span>` : '';
      const next = got.next.model || got.next.effort ? `<span class="quiet">Still ${esc([modelName(got.model), got.effort && effort(got.effort).toLowerCase()].filter(Boolean).join(', '))}. Your choice holds from the next answer.</span>` : '';
      const problem = this.refusal ? `<span class="quiet" role="alert">${esc(this.refusal)}</span>` : '';
      return `<select name="model" aria-label="Model">${models.join('')}</select>${thinks}${full}${next}${problem}`;
    }
    async choose(name, value) {
      const chosen = { ...this.got.chosen, [name]: value };
      // Another model may not know the effort chosen before.
      if (name === 'model' && !this.offer(this.got, value)?.efforts.includes(chosen.effort)) chosen.effort = '';
      let said;
      try { said = await (await fetch(`/api/lanes/${encodeURIComponent(this.project)}/model`, { method:'POST', headers:{ 'content-type':'application/json' }, body:JSON.stringify(chosen) })).json(); }
      catch { said = { error:'qbs stopped answering. Start it again.' }; }
      this.refusal = said.error || said.refusal || '';
      this.was = ''; // the list goes back to what holds when it was refused
      reads.delete(this.project);
      this.load();
    }
  }

  class Tokens extends Numbers {
    html(got) {
      if (!got.today.length) return '';
      return `<section class="numbers"><h2>Tokens today</h2><div class="kv">${got.today.map(t => `<span>${esc(modelName(t.model))}</span><span>${tokenCount(tokenTotal([t]))}</span><small>${esc(tokenSplit(t))}</small>`).join('')}</div><p class="quiet">This project’s chat and workers</p></section>`;
    }
  }

  const time = at => at.toLocaleTimeString([], { hour:'2-digit', minute:'2-digit' });
  const when = at => at.toDateString() === new Date().toDateString() ? `at ${time(at)}` : `${at.toLocaleDateString('en', { weekday:'short' })} at ${time(at)}`;

  class Plan extends Numbers {
    html(got) {
      const plan = got.plan, head = `<h2>Your ${esc(got.agent)} plan${plan.name ? ` <span>${esc(plan.name[0].toUpperCase() + plan.name.slice(1))}</span>` : ''}</h2>`;
      const say = text => `<section class="numbers">${head}<p class="quiet">${text}</p></section>`;
      if (!plan.state) return say('What is left shows after the first answer.');
      if (plan.state === 'none') return say(`${esc(got.agent)} gives no plan limits for this sign-in.`);
      if (plan.state !== 'known') return say(`The limits are not known: ${esc(got.agent)} did not say them.`);
      const rows = plan.limits.map(l => {
        const name = `${l.window === 'session' ? 'Five hours' : 'This week'}${l.for ? `, ${l.for}` : ''}`, resets = l.resets && new Date(l.resets);
        if (resets && resets < new Date()) return `<div class="kv"><span>${esc(name)}</span><span>not known</span><small>It reset ${when(resets)}, after ${esc(got.agent)} was last asked.</small></div>`;
        const used = Math.round(l.used);
        return `<div class="kv"><span>${esc(name)}</span><span>${used}% used</span></div><div class="bar" role="img" aria-label="${used}% used"><i style="width:${Math.min(Math.max(used, 0), 100)}%"></i></div>${resets ? `<p class="quiet">Resets ${when(resets)}</p>` : ''}`;
      }).join('');
      const at = new Date(plan.at);
      return `<section class="numbers">${head}${rows}${new Date() - at > 600000 ? `<p class="quiet">As ${esc(got.agent)} said ${when(at)}</p>` : ''}</section>`;
    }
  }

  customElements.define('qbs-model', Model);
  customElements.define('qbs-tokens', Tokens);
  customElements.define('qbs-plan', Plan);
}
