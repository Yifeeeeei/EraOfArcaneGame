const { test } = require("node:test");
const assert = require("node:assert/strict");
const L = require("./adventure-loadout.js");
const { nodes, packs, relics } = require("../../server/adventure/content/book.json");
const { places, packArt, relicArt } = require("./adventure-story.js");
const rows = require("../../data/supported_card_infos.json");
const cards = Object.fromEntries(rows.map(card => [card.number, card]));

test("each encounter has separate story, tactics and playable card references", () => {
  assert.deepEqual(Object.keys(places).sort(), Object.keys(nodes).sort());
  for (const [id, place] of Object.entries(places)) {
    assert.ok(place.story.trim() && place.threat.trim() && place.story !== place.threat, id);
    assert.ok(place.cards.length, id);
    for (const number of place.cards) assert.ok(cards[number]?.name, id + " " + number);
  }
  for (const id of Object.keys(packs)) assert.ok(packs[id].cards.includes(packArt[id]), id);
  for (const id of Object.keys(relics)) assert.ok(cards[relicArt[id]], id);
});

function inventory(deck) {
  return [...deck.main, ...deck.skills, ...deck.bag].sort();
}

test("a partial swap preserves both physical copies, the saved deck and undo snapshots", () => {
  const knight = "1521107", guard = "1521003", healer = "1521001";
  const saved = { main: [guard, guard, healer], skills: ["3521006"], bag: [knight, knight, "3521106"] };
  const old = L.draft(saved);
  const one = L.swap(old, cards, knight, guard);
  assert.deepEqual(old, saved);
  assert.deepEqual(inventory(one), inventory(old));
  assert.deepEqual(L.difference(old.bag, one.bag), [guard]);
  assert.deepEqual(L.difference(one.bag, old.bag), [knight]);
  assert.equal(L.swap(one, cards, knight, knight), null);
  const two = L.swap(one, cards, knight, healer);
  assert.deepEqual(L.difference(old.bag, two.bag), [guard, healer]);
  assert.deepEqual(L.difference(one.bag, two.bag), [healer]);
  const reverted = L.swap(one, cards, guard, knight);
  assert.deepEqual(reverted, old);
  assert.deepEqual(old, saved);
});

test("camp prevents wrong zones, absent cards, duplicate cards and second legendary skills", () => {
  const sun = "3511010", star = "3511102";
  const knight = "1521107", pegasus = "1511003";
  const skill = "3521007", companion = "1521001";
  const deck = {
    main: [knight, knight, companion, pegasus], skills: [sun, skill],
    bag: [knight, pegasus, skill, star],
  };
  for (const id of [knight, pegasus, skill]) {
    assert.equal(L.unavailable(deck, cards, id), "已达同名上限");
  }
  assert.equal(L.unavailable(deck, cards, star), "");
  assert.equal(L.problem(deck, cards, star, skill), "传奇上限");
  assert.equal(L.swap(deck, cards, "1521113", companion), null);
  assert.equal(L.swap(deck, cards, star, companion), null);
  assert.equal(L.swap(deck, cards, knight, companion), null);
  assert.equal(L.swap(deck, cards, pegasus, companion), null);
  assert.equal(L.swap(deck, cards, skill, sun), null);
  assert.equal(L.swap(deck, cards, star, skill), null);
  assert.deepEqual(L.swap(deck, cards, star, sun).skills, [star, skill]);
});

test("every reward can be exchanged one card at a time without prescribed removals", () => {
  for (const [id, pack] of Object.entries(packs)) {
    assert.equal(pack.out, undefined, id);
    const main = pack.cards.filter(n => L.zone(cards[n]) === "main");
    const skills = pack.cards.filter(n => L.zone(cards[n]) === "skills");
    assert.equal(main.length, 4, id);
    assert.equal(skills.length, 2, id);
    const saved = { main: ["1521001", "1521003"], skills: ["3521001", "3521003"], bag: pack.cards };
    for (const n of pack.cards) {
      const zone = L.zone(cards[n]);
      const possible = saved[zone].filter(out => !L.problem(saved, cards, n, out));
      if (L.unavailable(saved, cards, n)) {
        assert.equal(possible.length, 0);
        continue;
      }
      assert.ok(possible.length);
      for (const out of possible) {
        const swapped = L.swap(saved, cards, n, out);
        assert.deepEqual(inventory(swapped), inventory(saved));
        assert.deepEqual(L.difference(saved.bag, swapped.bag), [out]);
        assert.deepEqual(L.difference(swapped.bag, saved.bag), [n]);
      }
    }
  }
});
