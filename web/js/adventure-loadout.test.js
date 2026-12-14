const { test } = require("node:test");
const assert = require("node:assert/strict");
const L = require("./adventure-loadout.js");
const { packs } = require("../../server/adventure/content/book.json");
const rows = require("../../data/supported_card_infos.json");
const cards = Object.fromEntries(rows.map(card => [card.number, card]));

test("study order follows equipped rewards across new packs and legacy saves", () => {
  const window = {};
  require("node:vm").runInNewContext(
    require("node:fs").readFileSync(require.resolve("./adventure-client.js"), "utf8"), { window }
  );
  const client = window.ArcaneAdventure;
  Object.assign(client.packs, packs);
  const [heal, dawn, tome] = [packs.heal, packs.dawn, packs.tome].map(p => p.cards[2]);
  const run = { packs: ["heal", "dawn", "tome"], skills: [tome, dawn, heal] };
  assert.deepEqual([...client.lessons(run)], [heal, dawn, tome]);
  run.order = [dawn, heal];
  assert.deepEqual([...client.lessons(run)], [dawn, heal, tome]);
  run.skills = [tome, heal];
  assert.deepEqual([...client.lessons(run)], [heal, tome]);
  assert.deepEqual(run.order, [dawn, heal]);
});

function inventory(deck) {
  return [...deck.main, ...deck.skills, ...deck.bag].sort();
}

test("a partial swap preserves both physical copies, the saved deck and undo snapshots", () => {
  const pack = packs.march;
  const saved = { main: pack.out.slice(0, 2), skills: pack.out.slice(2), bag: pack.cards };
  const old = L.draft(saved);
  const one = L.swap(old, cards, pack.cards[0], pack.out[0]);
  assert.deepEqual(old, saved);
  assert.deepEqual(inventory(one), inventory(old));
  assert.deepEqual(L.difference(old.bag, one.bag), [pack.out[0]]);
  assert.deepEqual(L.difference(one.bag, old.bag), [pack.cards[0]]);
  const remaining = L.suggestions(one, cards, pack);
  assert.equal(remaining.length, 2);
  const two = L.swap(one, cards, remaining[0].add, remaining[0].remove);
  assert.deepEqual(L.difference(old.bag, two.bag), pack.out.slice(0, 2));
  assert.deepEqual(L.difference(one.bag, two.bag), [pack.out[0]]);
  const reverted = L.swap(one, cards, pack.out[0], pack.cards[0]);
  assert.deepEqual(reverted, old);
  assert.deepEqual(old, saved);
});

test("camp prevents wrong zones, absent cards, duplicate cards and second legendary skills", () => {
  const sun = packs.dawn.cards[2], star = packs.star.cards[2];
  const knight = packs.march.cards[0], pegasus = packs.pegasus.cards[0];
  const skill = "3521007", companion = "1521001";
  const deck = {
    main: [knight, knight, companion, pegasus], skills: [sun, skill],
    bag: [knight, pegasus, skill, star],
  };
  assert.equal(L.swap(deck, cards, "1521113", companion), null);
  assert.equal(L.swap(deck, cards, star, companion), null);
  assert.equal(L.swap(deck, cards, knight, companion), null);
  assert.equal(L.swap(deck, cards, pegasus, companion), null);
  assert.equal(L.swap(deck, cards, skill, sun), null);
  assert.equal(L.swap(deck, cards, star, skill), null);
  assert.deepEqual(L.swap(deck, cards, star, sun).skills, [star, skill]);
});

test("each possible pack order still offers legal recommendations after any single manual choice", () => {
  // The server separately checks the complete starter deck. Here use just the
  // affected slots, so a repeated ID consumes one copy, not every copy.
  const middle = ["dawn", "star", "pegasus"];
  const side = Object.keys(packs).filter(id => !middle.includes(id));
  for (const first of side) for (const last of side) {
    if (first === last) continue;
    for (const rare of middle) {
      const order = [first, rare, last].map(id => packs[id]);
      const old = { main: [], skills: [], bag: [] };
      for (const pack of order) {
        for (const id of pack.out) old[L.zone(cards[id])].push(id);
        old.bag.push(...pack.cards);
      }
      for (let i = 0; i < old.bag.length; i++) {
        const manual = order[Math.floor(i / 3)];
        let draft = L.swap(old, cards, old.bag[i], manual.out[i % 3]);
        assert.ok(draft);
        let suggested = 0;
        for (const pack of order) {
          for (const { add, remove } of L.suggestions(draft, cards, pack, order)) {
            draft = L.swap(draft, cards, add, remove);
            suggested++;
          }
          assert.deepEqual(L.suggestions(draft, cards, pack, order), []);
        }
        assert.equal(suggested, old.bag.length - 1, [first, rare, last, i, draft.bag].join(" "));
        assert.deepEqual(inventory(draft), inventory(old));
        assert.deepEqual(draft.bag.sort(), [...old.main, ...old.skills].sort());
      }
    }
  }
});

test("mixed pack swaps preserve the remaining healer when a guard has already been traded", () => {
  const order = [packs.pursuit, packs.cleanse];
  const deck = {
    main: ["1521001", "1521001", "1521016", "1521016"],
    skills: [],
    bag: [packs.cleanse.cards[0], ...packs.pursuit.cards.slice(0, 2)],
  };
  const first = L.swap(deck, cards, packs.cleanse.cards[0], "1521016");
  const second = L.swap(first, cards, packs.pursuit.cards[0], "1521001");
  assert.deepEqual(L.suggestions(second, cards, packs.pursuit, order), [
    { add: packs.pursuit.cards[1], remove: "1521016" },
  ]);
});
