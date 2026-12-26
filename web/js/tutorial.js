/* Presentation and input hints only. The engine independently enforces steps. */
(function (root) {
  const lessons = [
    { id: 'fire-wind', numeral: 'I', title: '师父的第一课', art: '4311003',
      topics: '消耗 · 召唤 · 学习 · 攻防', hero: '穆伶', speaker: '4111001',
      intro: '二十多年前，你还是龙卷火的弟子。演武将尽，师父手中却多了一卷法术。接住它，再让他见识你的雷击。',
      recap: '龙卷火笑了。「好！我倒要看看，你这阵风能走多远。」后来，他常向弟子提起这场演武，却再也没提起她的名字。' },
    { id: 'fire-union', numeral: 'II', title: '万火归一', art: '4111001',
      topics: '前排 · 威与攻 · 强化', hero: '龙卷火', speaker: '4111003',
      intro: '多年后，你率火焰门派攻上地脉山门。六枝守在树人身后。引出他的壁垒，再合众人之火破阵。',
      recap: '地脉山门化为灰烬。龙卷火转向大弟子。「替我去问穆伶，她可愿归顺？」到了大气山门，梵天才知道，师父最骄傲的弟子就在眼前。' },
    { id: 'fire-night', numeral: 'III', title: '第九夜', art: '4111003',
      topics: '装备 · 强化防御 · 绝技 · 反击', hero: '梵天', speaker: '4111003',
      intro: '你奉命劝降，才知道穆伶就是师父当年的第一位弟子。她带门人撤走了。如今王国围山九日，你独自推开师父的门。',
      recap: '火光熄灭。天快亮时，梵天拾起师父的法杖，走向等候的弟子。「我，梵天，带领全火焰门派，将追随我们唯一的王。」' },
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
    if (course.failure || course.waiting || (course.reading && action !== 'tutorial_continue')) return false;
    const option = [course.allowed, course.alternative].find(a => a?.action === action);
    if (!option) return false;
    if (!id) return true;
    const data = option.data || {};
    return (action === 'summon' && course.summon_ids?.includes(id)) ||
      (course.alternative?.action === action && course.alternative.data.instance_id === id) || data.instance_id === id || (data.skill_ids || []).includes(id) || (data.overexert_ids || []).includes(id) || (data.selected || []).includes(id);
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
    } else {
      hint = { title: '③ 透支 · 确认防御', text: (sources.length ? sources.map(name).join('、') + '已选中。' : '') + '确认防御时才会透支并支付元素。',
        instruction: '检查总威力与费用，点击「确认防御」。', selector: '[data-defense-action="submit"]' };
    }
    return { ...hint, canAdvance, canReview, step };
  }
  function highlight(course, defense, boostID) {
    document.querySelectorAll('.tutorial-focus').forEach((node) => node.classList.remove('tutorial-focus'));
    if (!course || course.waiting || course.completed || course.focus === 'finish') return;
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
    if (course.summon_ids) {
      for (const id of course.summon_ids) selectors.push(`[data-instance-id="${CSS.escape(id)}"]`);
    } else if (course.allowed?.action === 'summon') selectors.push(`.my-board .unit-cell[data-col="${data.col}"][data-row="${data.row}"]`);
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
    methods: {
      portrait() { return root.ArcaneUI.artAttrs({ number: this.lesson.speaker, type: '人物' }); },
      imageError(event) { root.ArcaneUI.imageError(event); },
    },
    watch: { 'course.id'() { this.answer = null; } },
    props: { course: Object, busy: Boolean, defense: Object, error: String }, emits: ['continue', 'locate', 'restart', 'exit'],
    template: `<section id="tutorial-guide" class="tutorial-guide" aria-label="新手教程指引" aria-live="polite">
      <div class="tutorial-eyebrow">{{ lesson.numeral }}　{{ lesson.title }}</div>
      <div class="tutorial-progress"><span :style="{width:(100*(course.index+1)/course.total)+'%'}"></span></div>
      <small>{{ course.chapter }} · {{ course.index+1 }} / {{ course.total }}</small>
      <div v-if="course.reading && lesson.speaker" class="tutorial-dialogue">
        <span class="tutorial-portrait"><img v-bind="portrait()" alt="" @error="imageError"></span>
        <h2>{{ course.title }}</h2>
      </div>
      <h2 v-else-if="!course.waiting">{{ course.title }}</h2>
      <p v-if="course.text">{{ course.text }}</p>
      <fieldset v-if="course.question" class="tutorial-question" :disabled="busy" aria-label="实战判断">
        <button v-for="(label,i) in course.question.options" :key="i" :data-tutorial-answer="i" :aria-pressed="answer===i"
          :disabled="answered" :class="{'is-right':answer===i&&answered, 'is-wrong':answer===i&&!answered}" @click="answer=i">{{ label }}</button>
        <p v-if="answer!==null" role="status">{{ answered ? course.question.explanation : '再看看场上的牌，换一个答案试试。' }}</p>
      </fieldset>
      <p v-if="defense || course.instruction" class="tutorial-instruction">{{ defense ? defense.instruction : course.instruction }}</p>
      <p v-if="course.failure || error" class="notice-error" role="alert">{{ course.failure || error }}</p>
      <button v-if="course.reading && !course.failure" data-tutorial-continue class="btn btn-primary" :disabled="busy || !answered" @click="$emit('continue')">继续</button>
      <button v-else-if="!course.waiting && !course.failure && course.focus !== 'finish'" data-tutorial-locate data-inspect class="btn" @click="$emit('locate')">定位当前操作</button>
      <p v-else-if="course.waiting" class="tutorial-wait">{{ course.title }}…</p>
      <div class="tutorial-tools"><button class="mini-btn" data-inspect @click="$emit('restart')">从头开始</button><button class="mini-btn" data-inspect @click="$emit('exit')">退出教程</button></div>
    </section>`,
  };
  const api = { lessons, completed, finish, lessonURL, permits, defenseHint, highlight, component };
  root.ArcaneTutorial = api;
  if (typeof module !== 'undefined') module.exports = api;
})(typeof window === 'undefined' ? globalThis : window);
