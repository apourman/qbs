// The part of CodeMirror that qbs's page uses, behind two functions, so the page knows
// nothing of CodeMirror. tools/build-editor.sh bundles it.
import { EditorState } from '@codemirror/state';
import { EditorView, drawSelection, highlightSpecialChars, keymap } from '@codemirror/view';
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands';
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language';
import { markdown, markdownKeymap, markdownLanguage } from '@codemirror/lang-markdown';
import { highlightSelectionMatches, search, searchKeymap } from '@codemirror/search';
import { MergeView } from '@codemirror/merge';
import { tags } from '@lezer/highlight';

// Every colour is one of ui.css, so light and dark follow the page. What differs between two
// texts is amber on the left and blue on the right, never red and green.
const look = EditorView.theme({
  '&': { color: 'var(--ink)', backgroundColor: 'var(--panel)', fontSize: '14px' },
  '&.cm-focused': { outline: 'none' },
  '.cm-scroller': { fontFamily: 'ui-monospace, "Cascadia Mono", SFMono-Regular, Menlo, monospace', lineHeight: '1.65' },
  '.cm-content': { padding: '18px 0 40vh', caretColor: 'var(--ink)' },
  '.cm-line': { padding: '0 22px' },
  '.cm-cursor, .cm-dropCursor': { borderLeftColor: 'var(--ink)', borderLeftWidth: '2px' },
  '.cm-selectionBackground, &.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground': { background: 'var(--selected)' },
  '.cm-selectionMatch': { backgroundColor: 'var(--accent-soft)' },
  '.cm-searchMatch': { backgroundColor: 'var(--bug-soft)', outline: '1px solid var(--bug)' },
  '.cm-searchMatch-selected': { backgroundColor: 'var(--selected)' },
  '.cm-panels': { backgroundColor: 'var(--sunk)', color: 'var(--ink)' },
  '.cm-panels.cm-panels-top': { borderBottom: '1px solid var(--line)' },
  '.cm-panel.cm-search': { padding: '8px 30px 8px 16px', fontFamily: 'var(--sans)' },
  '.cm-textfield': { backgroundColor: 'var(--panel)', border: '1px solid var(--line-strong)', borderRadius: '6px', padding: '3px 8px', fontSize: '13px' },
  '.cm-button': { backgroundImage: 'none', backgroundColor: 'var(--panel)', border: '1px solid var(--line-strong)', borderRadius: '6px', padding: '3px 10px', fontSize: '13px' },
  '.cm-gutters': { background: 'none', border: '0' },
  '.cm-collapsedLines': { background: 'var(--sunk)', color: 'var(--muted)' },
  '&.cm-merge-a .cm-changedLine': { backgroundColor: 'var(--bug-soft)' },
  '&.cm-merge-b .cm-changedLine': { backgroundColor: 'var(--doing-soft)' },
  '&.cm-merge-a .cm-changedText': { background: 'none', borderBottom: '2px solid var(--bug)' },
  '&.cm-merge-b .cm-changedText': { background: 'none', borderBottom: '2px solid var(--doing)' },
  '&.cm-merge-a .cm-changedLineGutter': { background: 'var(--bug)' },
  '&.cm-merge-b .cm-changedLineGutter': { background: 'var(--doing)' },
});

const words = HighlightStyle.define([
  { tag: tags.heading, fontWeight: '700' },
  { tag: tags.strong, fontWeight: '700' },
  { tag: tags.emphasis, fontStyle: 'italic' },
  { tag: tags.strikethrough, textDecoration: 'line-through' },
  { tag: [tags.link, tags.url], color: 'var(--link)' },
  { tag: [tags.processingInstruction, tags.contentSeparator, tags.quote, tags.comment], color: 'var(--muted)' },
]);

// The properties a note may begin with, between two lines of dashes. As plain Markdown they
// would look like a heading.
const properties = {
  defineNodes: [{ name: 'Properties', block: true, style: tags.comment }],
  parseBlock: [{
    name: 'Properties', before: 'HorizontalRule',
    parse(at, line) {
      if (at.lineStart !== 0 || !/^---[ \t]*$/.test(line.text)) return false;
      while (at.nextLine() && !/^---[ \t]*$/.test(line.text));
      const to = at.lineStart + line.text.length;
      at.nextLine();
      at.addElement(at.elt('Properties', 0, to));
      return true;
    },
  }],
};

// Tab is left to the browser, so that the keyboard alone can leave the text.
const parts = (label, changed) => [
  history(), drawSelection(), highlightSpecialChars(), highlightSelectionMatches(), search({ top: true }),
  markdown({ base: markdownLanguage, extensions: properties, addKeymap: false }), syntaxHighlighting(words), look, EditorView.lineWrapping,
  keymap.of([...markdownKeymap, ...searchKeymap, ...historyKeymap, ...defaultKeymap]),
  EditorView.contentAttributes.of({ 'aria-label': label, spellcheck: 'true' }),
  EditorView.updateListener.of(update => { if (update.docChanged) changed(); }),
];

// edit shows text in parent for the user to change, and calls changed after each change.
export function edit(parent, text, label, changed) {
  const view = new EditorView({ parent, doc: text, extensions: parts(label, changed) });
  return {
    text: () => view.state.doc.toString(),
    // replace leaves what both texts begin and end with, and so the user's place in it.
    replace(now) {
      const was = view.state.doc.toString(), least = Math.min(was.length, now.length);
      let from = 0, end = 0;
      while (from < least && was[from] === now[from]) from++;
      while (end < least - from && was[was.length - 1 - end] === now[now.length - 1 - end]) end++;
      view.dispatch({ changes: { from, to: was.length - end, insert: now.slice(from, now.length - end) } });
    },
    focus: () => view.focus(),
    toEnd: () => view.dispatch({ selection: { anchor: view.state.doc.length } }),
    destroy: () => view.destroy(),
  };
}

// compare shows theirs, which cannot be changed, beside mine, which can. An arrow at each
// difference brings theirs over.
export function compare(parent, theirs, mine, labels, changed) {
  const view = new MergeView({
    parent,
    a: { doc: theirs, extensions: [...parts(labels.theirs, () => {}), EditorState.readOnly.of(true)] },
    b: { doc: mine, extensions: parts(labels.mine, changed) },
    revertControls: 'a-to-b',
    renderRevertControl: () => Object.assign(document.createElement('button'), { type: 'button', textContent: '→', title: labels.bring, ariaLabel: labels.bring }),
    collapseUnchanged: { margin: 3, minSize: 8 },
  });
  // MergeView's arrows listen to the mouse only. A click without one comes from the keyboard.
  view.dom.addEventListener('click', e => { if (!e.detail && e.target.closest('.cm-merge-revert')) e.target.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true })); });
  // file shows the file as it is now, and leaves the user's text, place and undo as they are.
  const file = now => view.a.dispatch({ changes: { from: 0, to: view.a.state.doc.length, insert: now } });
  return { text: () => view.b.state.doc.toString(), file, focus: () => view.b.focus(), destroy: () => view.destroy() };
}
