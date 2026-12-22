/* Presentation and input hints only. The engine independently enforces steps. */
(function (root) {
  const lessons = [
    { id: 'first-duel-v1', numeral: 'I', title: '第一场对局', art: '4111003',
      topics: '元素 · 召唤 · 施法', hero: '梵天',
      intro: '从手里的第一名学徒开始，消耗人物取得元素。让伙伴与装备提供负载，学会用法术攻破对手的防线。',
      recap: '你已经完成召唤、装备、学习、攻防和弃牌。下一战，试着让两道法术合力迎击。' },
    { id: 'power-v1', numeral: 'II', title: '突破防线', art: '3121002',
      topics: '威与攻 · 强化 · 透支', hero: '梵天',
      intro: '巴特尔竖起了寒冰屏障。把火球术叠在焚烧上，还是留着再打一次？先看对手能挡住多少威。',
      recap: '强化提高威力，伤害通常取决于主攻。威力相同时主防成功。两次攻击都能命中时，分开施放可以分别造成伤害。' },
    { id: 'lines-v1', numeral: 'III', title: '穿越前排', art: '3221005',
      topics: '法力范围 · 溅射 · 穿透', hero: '贝莉',
      intro: '两名守卫分立前排，芙雅夫人藏在阵后。观察九宫格里的空位，找到能同时命中三人的落点。',
      recap: '溅射可以落在空格上，波及上下左右的单位，包括隐蔽单位。穿透能越过前排，单凭穿透仍不能指定隐蔽单位。' },
    { id: 'timing-v1', numeral: 'IV', title: '回合之间', art: '4211102',
      topics: '祈咒 · 冻结 · 人物绝技', hero: '索菲娅',
      intro: '一朵莲花正在积攒水纹。让它在祈咒中成长，再抓住巴特尔被冻结的时机，发动索菲娅的绝技。',
      recap: '祈咒在抽牌阶段结束时触发。回合末先尝试重置，再清算冻结。留住一次绝技，能把下一层冻结变成致胜伤害。' },
  ];
  function completed(id) {
    try { return localStorage.getItem('eraofarcane.tutorial.' + id) === 'complete'; }
    catch { return false; }
  }
  function finish(id) {
    if (!lessons.some(l => l.id === id)) return;
    try { localStorage.setItem('eraofarcane.tutorial.' + id, 'complete'); } catch {}
  }
  function lessonURL(id) {
    return '/api/tutorial/create?lesson_id=' + encodeURIComponent(id);
  }
  function permits(course, action, id) {
    if (!course) return true;
    if (course.failure || course.waiting || (course.reading && action !== 'tutorial_continue') || course.allowed?.action !== action) return false;
    if (!id) return true;
    const data = course.allowed.data || {};
    return data.instance_id === id || (data.skill_ids || []).includes(id) || (data.overexert_ids || []).includes(id) || (data.selected || []).includes(id);
  }
  function defenseHint(course, step, selected = [], overexert = [], boosts = [], name = () => '') {
    if (course?.allowed?.action !== 'defend' || course.reading || course.waiting) return null;
    const { skill_ids: mains = [], boost_ids: required = [], overexert_ids: sources = [] } = course.allowed.data;
    const main = mains[0];
    const boost = required.find(id => !boosts.includes(id));
    const source = sources.find(id => !overexert.includes(id));
    const canAdvance = selected.includes(main) && !boost;
    const canReview = canAdvance && !source;
    const button = '.tutorial-defense-choice', forward = '.defense-step-actions .step-advance';
    const choose = (title, text, cardId, choiceLabel) => ({
      title, text, instruction: '点击右侧「' + choiceLabel + '」。', cardId, choiceLabel, selector: button,
    });
    let hint;
    if (step === 0) {
      hint = choose('① 防御 · 选择主防法术', '主防只能选一道。选好后再看是否需要强化。', main, '选择' + name(main));
    } else if (step === 1 && boost) {
      hint = choose('② 强化 · 补足防御威力', '主防威力还不够。加入这道法术，让总威力追平来袭法术。', boost, '强化' + name(boost));
    } else if (step === 1) {
      const next = required.length ? '完成强化' : '跳过强化';
      hint = { title: required.length ? '② 强化 · 威力已足够' : '② 强化：本次跳过',
        text: '防御威力达到来袭威力就能挡下攻击。接下来选择提供元素的卡牌。',
        instruction: '点击右侧「' + next + ' → 透支」。', selector: forward };
    } else if (step === 2 && source) {
      hint = choose('③ 透支 · ' + overexert.length + ' / ' + sources.length, '透支提供防御所需的元素。提交防御后，这些卡牌会横置。', source, '透支' + name(source));
    } else if (step === 2) {
      hint = { title: '③ 透支 · 已选好', text: sources.map(name).join('、') + '已选中。请核对元素和费用。',
        instruction: '点击右侧「核对付款 →」。', selector: forward };
    } else {
      hint = { title: '④ 付款 · 核对后提交', text: '确认主防、强化和透支来源。提交时才会支付费用并结算。',
        instruction: '检查总威力与费用，点击「确认防御」。', selector: '[data-defense-action="submit"]' };
    }
    return { ...hint, canAdvance, canReview, step };
  }
  function highlight(course, defense, boostID) {
    document.querySelectorAll('.tutorial-focus').forEach((node) => node.classList.remove('tutorial-focus'));
    if (!course || course.waiting || course.completed) return;
    const selectors = [];
    if (defense?.selector) selectors.push(defense.selector);
    const cardId = defense ? defense.cardId : boostID || course.card_id;
    if (cardId) selectors.push(`[data-instance-id="${CSS.escape(cardId)}"]`);
    const focus = {
      board: '.boards-wrapper', elements: '.player-panel.is-active .elem-grid',
      hand: '.hand-dock', skills: '.skill-pool-panel', hero: '.hero-row',
      opponent: '.opponent-board', end_turn: '.btn-end-turn',
      mulligan: '[data-tutorial-keep]', incoming: '.defense-incoming', pending: '.pending-action-panel', no_defend: '[data-defense-action="no_defend"]',
    };
    if (!course.card_id && focus[course.focus]) selectors.push(focus[course.focus]);
    const data = course.allowed?.data || {};
    if (course.allowed?.action === 'summon') selectors.push(`.my-board .unit-cell[data-col="${data.col}"][data-row="${data.row}"]`);
    if (course.allowed?.action === 'use_ability') selectors.push('.action-btn.ultimate');
    if (boostID) selectors.push('.tutorial-add-boost');
    if (course.allowed?.action === 'cast_spell' && !boostID && (!data.boost_ids?.length || document.querySelector('[data-attack-summary]'))) selectors.push(`.opponent-board .unit-cell[data-col="${data.target_col}"][data-row="${data.target_row}"]`);
    for (const selector of selectors) document.querySelectorAll(selector).forEach((node) => node.classList.add('tutorial-focus'));
  }
  const component = {
    data: () => ({ answer: null }),
    computed: {
      lesson() { return lessons.find(l => l.id === this.course.lesson_id) || lessons[0]; },
      answered() { return !this.course.question || this.answer === this.course.question.correct; },
    },
    watch: { 'course.id'() { this.answer = null; } },
    props: { course: Object, busy: Boolean, defense: Object, error: String }, emits: ['continue', 'locate', 'restart', 'exit'],
    template: `<section id="tutorial-guide" class="tutorial-guide" aria-label="新手教程指引" aria-live="polite">
      <div class="tutorial-eyebrow">{{ lesson.numeral }}　{{ lesson.title }}</div>
      <div class="tutorial-progress"><span :style="{width:(100*(course.index+1)/course.total)+'%'}"></span></div>
      <small>{{ course.chapter }} · {{ course.index+1 }} / {{ course.total }}</small>
      <h2>{{ course.title }}</h2><p v-if="course.text">{{ course.text }}</p>
      <fieldset v-if="course.question" class="tutorial-question" :disabled="busy" aria-label="实战判断">
        <button v-for="(label,i) in course.question.options" :key="i" :data-tutorial-answer="i" :aria-pressed="answer===i"
          :disabled="answered" :class="{'is-right':answer===i&&answered, 'is-wrong':answer===i&&!answered}" @click="answer=i">{{ label }}</button>
        <p v-if="answer!==null" role="status">{{ answered ? course.question.explanation : '再看看场上的牌，换一个答案试试。' }}</p>
      </fieldset>
      <p v-if="defense || course.instruction" class="tutorial-instruction">{{ defense ? defense.instruction : course.instruction }}</p>
      <p v-if="course.failure || error" class="notice-error" role="alert">{{ course.failure || error }}</p>
      <button v-if="course.reading && !course.failure" data-tutorial-continue class="btn btn-primary" :disabled="busy || !answered" @click="$emit('continue')">继续</button>
      <button v-else-if="!course.waiting && !course.failure" data-tutorial-locate data-inspect class="btn" @click="$emit('locate')">定位当前操作</button>
      <p v-else-if="course.waiting" class="tutorial-wait">对手正在按规则行动…</p>
      <div class="tutorial-tools"><button class="mini-btn" data-inspect @click="$emit('restart')">从头开始</button><button class="mini-btn" data-inspect @click="$emit('exit')">退出教程</button></div>
    </section>`,
  };
  const api = { lessons, completed, finish, lessonURL, permits, defenseHint, highlight, component };
  root.ArcaneTutorial = api;
  if (typeof module !== 'undefined') module.exports = api;
})(typeof window === 'undefined' ? globalThis : window);
