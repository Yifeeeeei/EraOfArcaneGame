/* Presentation and input hints only. The engine independently enforces steps. */
(function (root) {
  const message = source => root.ArcaneI18n?.message(source) ?? source;
  function hintText(id, source, args) {
    return root.ArcaneI18n?.t('tutorial.' + id, source, args) ??
      source.replace(/\{(\w+)\}/g, (_, key) => args[key]);
  }
  function courseText(course, field, source) {
    const text = root.ArcaneI18n?.t('tutorial.' + course.id + '.' + field, source);
    // Shared instructions and alternate action orders can use a different step ID.
    return text && text !== source ? text : message(source);
  }
  const lessons = [
    { id: 'fire-wind', numeral: 'I', title: '师父的第一课', art: '4311003',
      topics: '消耗 · 召唤 · 学习 · 攻防', hero: '穆伶',
      intro: '二十多年前，你还是龙卷火的弟子。演武将尽，让师父见识见识你新学习的技能。',
      recap: '龙卷火笑了。「好！我倒要看看，你这阵风能走多远。」后来，他常常向弟子提起那位叛逆的徒弟和那场精彩的演武。' },
    { id: 'fire-union', numeral: 'II', title: '万火归一', art: '4111001',
      topics: '前排 · 威与攻 · 强化', hero: '龙卷火',
      intro: '多年后，你率火焰门派众人攻上地脉山门。地脉掌门六枝召唤出树人守护在山门前。消灭他的防线，再用你引以为傲的万火合一破阵。',
      recap: '地脉山门在火焰中化为灰烬。龙卷火转向他的大弟子：「替我去问问穆伶，她可愿归顺？」到了大气山门，梵天才知道，师父最骄傲的弟子就在眼前。' },
    { id: 'fire-night', numeral: 'III', title: '第九夜', art: '4111003',
      topics: '装备 · 强化防御 · 绝技 · 反击', hero: '梵天',
      intro: '你前往大气山门，这才知道穆伶就是师父当年的第一位弟子，如今已经带她的门人撤走了。等回到宗门，发现王国的军队已围山九日，你独自推开师父的门。',
      recap: '火光熄灭。天快亮时，梵天拾起师父的法杖，走向等候的弟子。「我，梵天，带领全火焰门派，将追随我们唯一的王。」' },
    { id: 'dawn-duel', practice: true, numeral: '✦', title: '破晓', art: '3511010',
      topics: '铺场 · 咒术 · 防御 · 连攻', hero: '蕾曦娅',
      intro: '了解了基本操作之后，可以从破晓开始学习一套完整的战斗流程。破晓是一个特殊的法术，可以通过召唤伙伴来不断提高威力，并且可以攻击对方所有同属性单位。这套卡组就是通过先学习破晓，不断召唤伙伴强化破晓，再通过破晓连放来取得胜利。',
      recap: '先学破晓，再召唤伙伴。咒术可以增加负载或辅助防御。对手准备进攻或我们需要反攻时再学其他法术。准备连攻前，记得为多次释放破晓留足元素。' },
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
    if (action === 'consume' && course.consume_ids?.length) return course.consume_ids.includes(id);
    const data = option.data || {};
    return (action === 'summon' && course.summon_ids?.includes(id)) ||
      (course.alternative?.action === action && course.alternative.data.instance_id === id) || data.instance_id === id || (data.skill_ids || []).includes(id) || (data.overexert_ids || []).includes(id) || (data.selected || []).includes(id);
  }
  function permitsTarget(course, owner, col, row) {
    if (!course) return true;
    const target = course.allowed?.data;
    return permits(course, 'cast_spell') && target?.target_type === 'unit' && target.target_owner === owner &&
      target.target_col === col && target.target_row === row;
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
    // Only resolve text when rendering. Changing language must not restart
    // the step watcher, scroll the defense list, or change the selected IDs.
    function displayName(id) {
      const card = name(id);
      return typeof card === 'object' ? root.ArcaneI18n?.field(card) ?? card?.name : message(card);
    }
    const choose = (title, text, cardId, verb, sourceLabel) => ({
      title, text, cardId, selector: button,
      get choiceLabel() { return hintText(verb, sourceLabel, { card: displayName(cardId) }); },
      get instruction() { return hintText('click', '点击「{action}」。', { action: this.choiceLabel }); },
    });
    let hint;
    if (step === 0) {
      hint = choose('① 防御 · 选择主防法术', '主防法术只能选择一个。选好后再看是否需要强化。', main, 'select', '选择{card}');
    } else if (step === 1 && boost) {
      hint = choose('② 强化 · 补足防御威力', '主防威力还不够。强化这个法术，让总威力达到攻击法术的威力。', boost, 'boost', '强化{card}');
    } else if (step === 1) {
      const next = required.length ? '完成强化' : '跳过强化';
      hint = { title: required.length ? '② 强化 · 威力已足够' : '② 强化：本次跳过',
        text: '防御威力达到攻击威力就能挡下攻击。接下来选择提供元素的卡牌。',
        instruction: '点击「' + next + ' → 透支」。', selector: forward };
    } else if (step === 2 && source) {
      hint = choose('③ 透支 · {chosen} / {total}', '透支提供防御法术所需的元素，然后这些卡牌会横置。', source, 'overexert', '透支{card}');
    } else {
      hint = { title: '③ 透支 · 确认防御',
        get text() {
          const payment = '确认防御时才会透支并支付元素。';
          if (!sources.length) return message(payment);
          const list = sources.map(displayName).join(root.ArcaneI18n?.english() ? ', ' : '、');
          return hintText('selectedPayment', '{list}已选中。' + payment, { list });
        },
        instruction: '检查总威力与费用，点击「确认防御」。', selector: '[data-defense-action="submit"]' };
    }
    // The first lesson coaches each choice inside one defense window. Once
    // all sources are selected, the live payment summary replaces the cue.
    const cue = course.defense_cues?.length
      ? (step === 2 && !source ? hint : course.defense_cues[step])
      : null;
    return {
      step, canAdvance, canReview, cardId: hint.cardId, selector: hint.selector,
      get choiceLabel() { return hint.choiceLabel; },
      get title() {
        return source && step === 2
          ? hintText('progress', hint.title, { chosen: overexert.length, total: sources.length })
          : message(hint.title);
      },
      get text() { return message(hint.text); },
      get cue() {
        return cue && { title: message(cue.title), text: message(cue.text), instruction: message(cue.instruction) };
      },
      get instruction() {
        return message(cue?.instruction || (step === 0 && course.instruction) || hint.instruction);
      },
    };
  }
  function highlight(course, defense, boostID) {
    document.querySelectorAll('.tutorial-focus').forEach((node) => node.classList.remove('tutorial-focus'));
    if (!course || course.waiting || course.completed || course.focus === 'finish') return;
    const selectors = [];
    if (defense?.selector) selectors.push(defense.selector);
    const {action, data = {}} = course.allowed || {};
    const byID = id => `[data-instance-id="${CSS.escape(id)}"]`;
    const cardId = defense ? defense.cardId : boostID || course.card_id;
    if (course.consume_ids?.length) {
      selectors.push('[data-consume-all]', ...course.consume_ids.map(byID));
    } else if (action === 'resolve_action' && data.selected?.length) {
      for (const id of data.selected) selectors.push('.pending-action-panel ' + byID(id));
    } else if (cardId) selectors.push(byID(cardId));
    const focus = {
      board: '.boards-wrapper', elements: '.player-panel.is-active .elem-grid',
      hand: '.hand-dock', skill_tab: '[data-tutorial-skills]', skills: '.skill-pool-panel', hero: '.hero-row',
      opponent: '.opponent-board', end_turn: '.btn-end-turn',
      mulligan: '[data-tutorial-keep]', incoming: '.defense-incoming', pending: '.pending-action-panel', no_defend: '[data-defense-action="no_defend"]',
    };
    if ((!selectors.length || course.focus === 'incoming') && focus[course.focus]) selectors.push(focus[course.focus]);
    if (course.summon_ids) {
      selectors.push(...course.summon_ids.map(byID));
    } else if (action === 'summon') selectors.push(`.my-board .unit-cell[data-col="${data.col}"][data-row="${data.row}"]`);
    if (action === 'use_ability') selectors.push('.action-btn.ultimate:not(:disabled)', '.my-board ' + byID(data.instance_id) + ' [data-command="ultimate"]');
    if (boostID) selectors.push('.tutorial-add-boost');
    if (action === 'cast_spell' && data.target_type === 'unit' && !boostID && (!data.boost_ids?.length || document.querySelector('[data-attack-summary]'))) {
      const board = data.target_owner === 0 ? '.my-board' : '.opponent-board';
      selectors.push(`${board} .unit-cell[data-col="${data.target_col}"][data-row="${data.target_row}"]`);
    }
    for (const selector of selectors) document.querySelectorAll(selector).forEach((node) => node.classList.add('tutorial-focus'));
  }
  // Dramatized scenes sit on a single reading step. Skipping dialogue
  // acknowledges that step only, never a move or a payment.
  const scenes = {
    'fire-wind': [
      ['4111001', '龙卷火', '你这丫头，拜在火焰门下，日日往山口跑。说说，今天又跟风学了什么？'],
      ['4311003', '穆伶', '师父，方才那一招，您也退了半步。'],
      ['4111001', '龙卷火', '半步？再退半步，为师就要跌下演武台了。'],
      ['4111001', '龙卷火', '我只剩一点生命值。接住我这卷火流星，然后再用你的雷击击败我。'],
    ],
    'fire-union': [
      ['4111003', '梵天', '师尊总说，他的第一位弟子，学什么都比我快。'],
      ['4111003', '梵天', '今日攻上地脉山门，只盼师尊也能夸我一句。'],
      ['tutorial-six', '六枝', '龙卷火，你看看脚下。你烧过的地方，连一条下山的路都没给我的弟子留下。'],
      ['4111001', '龙卷火', '让他们放下法杖，归入我的门下。我便给他们一条生路。'],
      ['tutorial-six', '六枝', '那就请你先过我这一关。'],
    ],
    'fire-night': [
      ['4111003', '梵天', '我奉师命前来劝降。临走时，师父还问起他最得意的那位弟子现在如何了。', '数日前 · 大气山门'],
      ['4311003', '穆伶', '二十多年前，我趁夜跑出了师门。没想到这么久了，他还拿我的故事吓唬你们。', '数日前 · 大气山门'],
      ['4311003', '穆伶', '梵天，如今王国的学院年年都能教出成百的法师。你师父自恃练出了万火合一就天下无敌，就算赢了六大门派，接下来又当如何呢？', '数日前 · 大气山门'],
      ['4111003', '梵天', '那晚，师弟们还在庆功，凯尔特王国的军旗就出现在山脚下。'],
      ['4111001', '龙卷火', '明早我的力量就能恢复。梵天，等我施展万火合一术，你还像上次一样，用你的火焰来帮助我。'],
      ['4111003', '梵天', '师尊，山下那样的军队，王国还能再派出十支。明日就算打赢这一仗，我们的弟子还能回来几个？'],
      ['4111001', '龙卷火', '连你也要走？好。接住这一招，你便不再是我的弟子！'],
    ],
  };
  const component = {
    props: { course: Object, connected: Boolean, busy: Boolean, defense: Object, error: String },
    emits: ['continue', 'locate'],
    data: () => ({ page: 0, answer: null }),
    computed: {
      lesson() { return lessons.find(l => l.id === this.course.lesson_id); },
      correct() { return this.answer === this.course.question?.correct; },
      promptText() {
        if (this.defense?.cue) return this.defense.cue.text;
        if (!this.course.question || this.answer === null) return courseText(this.course, 'text', this.course.text);
        return this.correct ? courseText(this.course, 'explanation', this.course.question.explanation)
          : message(this.course.instruction || this.course.text);
      },
      heading() { return courseText(this.course, 'title', this.course.title); },
      lines() { return scenes[this.course.lesson_id] || []; },
      line() {
        if (this.course.index !== 0) return null;
        const line = this.lines[this.page];
        if (!line) return null;
        if (!root.ArcaneI18n?.english()) return line;
        const [art, name, text, place] = line;
        const key = this.course.lesson_id + '.scene' + this.page + '.line';
        return [art, message(name), hintText(key, text), message(place)];
      },
    },
    methods: {
      portrait() { return root.ArcaneUI.artAttrs({ number: this.line[0], type: '人物' }); },
      imageError(event) { root.ArcaneUI.imageError(event); },
      syncScene() {
        this.page = 0;
        this.answer = null;
        this.syncDialog();
      },
      syncDialog() {
        const dialog = this.$refs.scene;
        if (!dialog) return;
        if (!this.connected) dialog.close();
        else if (!dialog.open) dialog.showModal();
      },
    },
    mounted() { this.syncScene(); },
    watch: {
      'course.id': { handler: 'syncScene', flush: 'post' },
      connected: { handler: 'syncDialog', flush: 'post' },
    },
    template: `<section id="tutorial-guide" data-inspect class="tutorial-guide" :aria-label="$m('教学指引')">
      <dialog v-if="course.reading && line" ref="scene" class="tutorial-scene" aria-labelledby="scene-title" @cancel.prevent>
        <div class="tutorial-dialogue">
          <div class="tutorial-portrait"><img :key="line[0]" v-bind="portrait()" alt="" @error="imageError"></div>
          <div class="tutorial-script">
            <small>{{ lesson.numeral }}　{{ $m(lesson.title) }}　/　{{ line[3] || $m(course.chapter) }}</small>
            <div aria-live="polite"><h2 id="scene-title">{{ line[1] }}</h2><p>{{ line[2] }}</p></div>
            <p v-if="course.failure || error" role="alert">{{ $m(course.failure || error) }}</p>
            <footer>
              <button class="mini-btn" :disabled="!page" @click="page--">{{ $m('上一句') }}</button>
              <small>{{ page + 1 }} / {{ lines.length }}</small>
              <button v-if="page+1 < lines.length" class="btn btn-primary" data-story-next @click="page++">{{ $m('下一句 →') }}</button>
              <button class="btn" :class="{'btn-primary':page+1===lines.length}" data-tutorial-continue :disabled="busy || !!course.failure" @click="$emit('continue')">{{ $m(page+1===lines.length ? '进入战斗' : '跳过剧情') }}</button>
            </footer>
          </div>
        </div>
      </dialog>
      <div class="tutorial-cue" aria-live="polite">
        <strong><small v-if="lesson?.practice">{{ $m(course.chapter) }}</small>{{ defense?.cue?.title || heading }}</strong>
        <div><span>{{ promptText }}</span>
        <b v-if="!course.waiting && !course.question">{{ defense?.instruction || $m(course.instruction) }}</b>
        <div v-if="course.question" class="tutorial-options" role="group" :aria-label="heading">
          <button v-for="(option,i) in course.question.options" :key="i" class="mini-btn"
                  :data-tutorial-option="i" :data-tutorial-answer="i" :aria-pressed="answer===i" :disabled="busy" @click="answer=i">{{ $m(option) }}</button>
          <span v-if="answer!==null">{{ $m(correct ? '✓ 答对了' : '再想想') }}</span>
        </div>
        <span v-if="course.failure || error" role="alert">{{ $m(course.failure || error) }}</span></div>
        <button v-if="course.reading && !line && course.focus !== 'skill_tab'" class="btn btn-primary" data-tutorial-continue
                :disabled="busy || !!course.failure || (!!course.question && !correct)" @click="$emit('continue')">{{ $m('继续') }}</button>
        <button v-else-if="!course.waiting && !course.reading && course.focus !== 'finish'" class="mini-btn" data-tutorial-locate @click="$emit('locate')">{{ $m('定位') }}</button>
      </div>
    </section>`,
  };
  const api = { lessons, completed, finish, lessonURL, permits, permitsTarget, defenseHint, highlight, component };
  root.ArcaneTutorial = api;
  if (typeof module !== 'undefined') module.exports = api;
})(typeof window === 'undefined' ? globalThis : window);
