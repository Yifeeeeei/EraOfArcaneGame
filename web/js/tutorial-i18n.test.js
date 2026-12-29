const assert = require("node:assert/strict");
const {readFileSync} = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

function loadTutorial() {
  const browser = vm.createContext({});
  browser.window = browser;
  for (const script of ["js/i18n", "i18n/common", "i18n/skills", "i18n/companions", "i18n/tutorial", "js/tutorial"]) {
    const file = path.join(__dirname, "..", script + ".js");
    vm.runInContext(readFileSync(file, "utf8"), browser, {filename:file});
  }
  return {i18n:browser.ArcaneI18n, tutorial:browser.ArcaneTutorial};
}

test("all lesson descriptions and dialogue pages localize without changing the story position", () => {
  const {tutorial, i18n} = loadTutorial();
  const {lines, line} = tutorial.component.computed;
  for (const lesson of tutorial.lessons) {
    i18n.setLanguage("en");
    for (const key of ["title", "topics", "hero", "intro", "recap"]) {
      assert.doesNotMatch(i18n.message(lesson[key]), /[\u3400-\u9fff]/);
    }
    const course = {lesson_id:lesson.id, index:0};
    const script = lines.call({course});
    for (const [page, original] of script.entries()) {
      const state = {course, lines:script, page};
      const english = line.call(state);
      assert.equal(english[0], original[0]);
      assert.doesNotMatch(english.slice(1).join(" "), /[\u3400-\u9fff]/);
      i18n.setLanguage("zh-CN");
      assert.deepEqual(line.call(state), original);
      i18n.setLanguage("en");
      assert.deepEqual(line.call(state), english);
    }
  }
});

test("defense hints translate the same selected source and keep action IDs untouched", () => {
  const {tutorial, i18n} = loadTutorial();
  const data = {skill_ids:["spell"], overexert_ids:["unit"]};
  const course = {allowed:{action:"defend", data}};
  const cards = {spell:{number:"3521013", name:"月之辉"}, unit:{number:"1521012", name:"独角天马"}};
  const hint = step => tutorial.defenseHint(course, step, ["spell"], [], [], id => cards[id]);
  const spell = hint(0), source = hint(2);
  assert.equal(spell.choiceLabel, "选择月之辉");
  assert.equal(source.choiceLabel, "透支独角天马");
  i18n.setLanguage("en");
  assert.equal(spell.choiceLabel, "Select Moonlight");
  assert.equal(source.choiceLabel, "Overexert Winged Unicorn");
  assert.equal(source.title, "③ Overexert · 0 / 1");
  assert.equal(source.cardId, "unit");
  assert.equal(source.canReview, false);
  assert(tutorial.permits(course, "defend", source.cardId));
  assert(!tutorial.permits(course, "defend", "Winged Unicorn"));
  i18n.setLanguage("zh-CN");
  assert.equal(source.title, "③ 透支 · 0 / 1");
  assert.equal(source.choiceLabel, "透支独角天马");
});

test("authored quiz answers, nested errors and historical fallback use the supplied wording", () => {
  const {tutorial, i18n} = loadTutorial();
  const {heading, promptText} = tutorial.component.computed;
  const course = {
    id:"dawn-duel-036", title:"保住天马",
    instruction:"能挡住，但还有更省费用的办法。把月之辉用于防御时的额外 2 威也算进去。",
    question:{correct:1, explanation:"旧版本的解答"},
  };
  i18n.setLanguage("en");
  assert.equal(heading.call({course}), "Save the Unicorn");
  assert.match(promptText.call({course, answer:0, correct:false}), /extra 2 Power/);
  assert.equal(promptText.call({course, answer:1, correct:true}), course.question.explanation);
  assert.equal(i18n.message("教学暂停，请重新开始：教学已结束"), "Tutorial paused. Please restart. The tutorial has ended.");
  assert.equal(i18n.message("请按当前教学提示操作：保住天马"), "Follow the current tutorial prompt — Save the Unicorn.");
  assert.equal(i18n.field({number:"tutorial-six", name:"地脉掌门 六枝"}), "Six Branches, Master of Earth");
  assert.equal(i18n.field({number:"tutorial-six", description:"旧卡文"}, "description"), "旧卡文");
  i18n.setLanguage("zh-CN");
  assert.equal(promptText.call({course, answer:0, correct:false}), course.instruction);
});
