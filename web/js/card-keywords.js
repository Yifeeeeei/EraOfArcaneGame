/* Static printed-card help. This module never derives abilities or reads battle state. */
(function (root) {
  const source = root.ArcaneKeywordIndex || { definitions: [], cards: {} };
  const definitions = new Map(source.definitions.map((entry) => [entry.id, Object.freeze(entry)]));
  function entries(card) {
    if (!card || card.is_hidden || card.hidden) return [];
    return (source.cards[String(card.number)] || []).map((id) => definitions.get(id)).filter(Boolean);
  }
  const component = {
    props: { card: { type: Object, default: null } },
    methods: {
      helpText(id, value) { return root.ArcaneI18n?.t("keywords." + id, value) || value; },
      caption(value) { return root.ArcaneI18n?.message(value) || value; },
    },
    computed: { notes() { return entries(this.card); } },
    template: `<section v-if="notes.length" class="keyword-notes" :aria-label="caption('关键词释义')">
      <header class="keyword-notes-heading"><span aria-hidden="true">✧</span><h4>{{ caption('关键词') }}</h4></header>
      <dl><template v-for="note in notes" :key="note.id"><dt>{{ helpText(note.id, note.name) }}</dt><dd>{{ helpText(note.id+'Help', note.text) }}</dd></template></dl>
    </section>`,
  };
  root.ArcaneCardKeywords = { entries, component };
  if (typeof module !== "undefined") module.exports = root.ArcaneCardKeywords;
})(typeof window === "undefined" ? globalThis : window);
