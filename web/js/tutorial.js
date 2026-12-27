/* Presentation and input hints only. The engine independently enforces steps. */
(function (root) {
  const lessons = [
    { id: 'fire-wind', numeral: 'I', title: '师父的第一课', art: '4311003',
      topics: '消耗 · 召唤 · 学习 · 攻防', hero: '穆伶',
      intro: '二十多年前，你还是龙卷火的弟子。演武将尽，师父手中却多了一卷法术。接住它，再让他见识你的雷击。',
      recap: '龙卷火笑了。「好！我倒要看看，你这阵风能走多远。」后来，他常向弟子提起这场演武，却再也没提起她的名字。' },
    { id: 'fire-union', numeral: 'II', title: '万火归一', art: '4111001',
      topics: '前排 · 威与攻 · 强化', hero: '龙卷火',
      intro: '多年后，你率火焰门派攻上地脉山门。六枝守在树人身后。引出他的壁垒，再合众人之火破阵。',
      recap: '地脉山门化为灰烬。龙卷火转向大弟子。「替我去问穆伶，她可愿归顺？」到了大气山门，梵天才知道，师父最骄傲的弟子就在眼前。' },
    { id: 'fire-night', numeral: 'III', title: '第九夜', art: '4111003',
      topics: '装备 · 强化防御 · 绝技 · 反击', hero: '梵天',
      intro: '你奉命劝降，才知道穆伶就是师父当年的第一位弟子。她带门人撤走了。如今王国围山九日，你独自推开师父的门。',
      recap: '火光熄灭。天快亮时，梵天拾起师父的法杖，走向等候的弟子。「我，梵天，带领全火焰门派，将追随我们唯一的王。」' },
    { id: 'dawn-duel', practice: true, numeral: '✦', title: '破晓', art: '3511010',
      topics: '铺场 · 咒术 · 防御 · 连攻', hero: '蕾曦娅',
      intro: '用简化的光辉卡组与梵天打一整局。先学破晓，召唤伙伴积累负载。用月之辉挡下进攻，再借日轮法师的绝技连放两次破晓。',
      recap: '先学破晓，再召唤伙伴。手牌接不上时，用光之祝福增加负载。对手准备进攻时再学月之辉，或用光之庇护保护关键伙伴。准备连攻前，记得为第二次破晓留足元素。' },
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
    const choose = (title, text, cardId, choiceLabel) => ({
      title, text, instruction: '点击「' + choiceLabel + '」。', cardId, choiceLabel, selector: button,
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
        instruction: '点击「' + next + ' → 透支」。', selector: forward };
    } else if (step === 2 && source) {
      hint = choose('③ 透支 · ' + overexert.length + ' / ' + sources.length, '透支提供防御所需的元素。提交防御后，这些卡牌会横置。', source, '透支' + name(source));
    } else {
      hint = { title: '③ 透支 · 确认防御', text: (sources.length ? sources.map(name).join('、') + '已选中。' : '') + '确认防御时才会透支并支付元素。',
        instruction: '检查总威力与费用，点击「确认防御」。', selector: '[data-defense-action="submit"]' };
    }
    if (step === 0 && course.instruction && lessons.some(l => l.practice && l.id === course.lesson_id)) {
      hint.instruction = course.instruction;
    }
    return { ...hint, canAdvance, canReview, step };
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
      hand: '.hand-dock', skills: '.skill-pool-panel', hero: '.hero-row',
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
      ['4111001', '龙卷火', '我只剩一点生命。接住这卷火流星，再用你的雷击赢我一次。'],
    ],
    'fire-union': [
      ['4111003', '梵天', '师尊总说，他的第一位弟子，学什么都比我快。我入门时，那个人早已走了。'],
      ['4111003', '梵天', '今日攻上地脉山门，我只盼师尊也能夸我一句。'],
      ['tutorial-six', '六枝', '龙卷火，看看脚下。你烧过的地方，连一条下山的路都没给我的弟子留。'],
      ['4111001', '龙卷火', '让他们放下法杖，归入我的门下。我便给他们一条路。'],
      ['tutorial-six', '六枝', '那就请你先过我这一关。'],
    ],
    'fire-night': [
      ['4111003', '梵天', '我奉师命去大气门派劝降。临走时，穆伶掌门问起师父最得意的那位弟子。', '数日前 · 大气山门'],
      ['4311003', '穆伶', '二十多年前，我趁夜跑出了师门。没想到这么久了，他还拿我的故事吓唬你们。', '数日前 · 大气山门'],
      ['4311003', '穆伶', '梵天，王国的学院年年都能教出成百的法师。你师父赢了六大门派，接下来呢？', '数日前 · 大气山门'],
      ['4111003', '梵天', '师尊率众赶到时，山上已经空了。那晚，师弟们还在庆功，凯尔特的军旗就出现在山脚下。'],
      ['4111001', '龙卷火', '明早我的力量就能恢复。梵天，等我施展万火合一术，你还像上次一样，把火交给我。'],
      ['4111003', '梵天', '师尊，山下那支军队，王国还能再派十支。明日这一仗，我们的弟子能回来几个？'],
      ['4111001', '龙卷火', '连你也要走？好。接住这一招，你便不再是我的弟子！'],
    ],
  };
  const component = {
    props: { course: Object, busy: Boolean, defense: Object, error: String },
    emits: ['continue', 'locate'],
    data: () => ({ page: 0, answer: null }),
    computed: {
      lesson() { return lessons.find(l => l.id === this.course.lesson_id); },
      correct() { return this.answer === this.course.question?.correct; },
      promptText() {
        if (!this.course.question || this.answer === null) return this.course.text;
        return this.correct ? this.course.question.explanation : this.course.instruction || this.course.text;
      },
      lines() { return scenes[this.course.lesson_id] || []; },
      line() { return this.lines[this.page]; },
    },
    methods: {
      portrait() { return root.ArcaneUI.artAttrs({ number: this.line[0], type: '人物' }); },
      imageError(event) { root.ArcaneUI.imageError(event); },
      syncScene() {
        this.page = 0;
        this.answer = null;
        if (this.course.reading && this.line && !this.$refs.scene?.open) this.$refs.scene?.showModal();
      },
    },
    mounted() { this.syncScene(); },
    watch: { 'course.id': { handler: 'syncScene', flush: 'post' } },
    template: `<section id="tutorial-guide" data-inspect class="tutorial-guide" aria-label="教学指引">
      <dialog v-if="course.reading && line" ref="scene" class="tutorial-scene" aria-labelledby="scene-title" @cancel.prevent>
        <div class="tutorial-dialogue">
          <div class="tutorial-portrait"><img :key="line[0]" v-bind="portrait()" alt="" @error="imageError"></div>
          <div class="tutorial-script">
            <small>{{ lesson.numeral }}　{{ lesson.title }}　/　{{ line[3] || course.chapter }}</small>
            <div aria-live="polite"><h2 id="scene-title">{{ line[1] }}</h2><p>{{ line[2] }}</p></div>
            <p v-if="course.failure || error" role="alert">{{ course.failure || error }}</p>
            <footer>
              <button class="mini-btn" :disabled="!page" @click="page--">上一句</button>
              <small>{{ page + 1 }} / {{ lines.length }}</small>
              <button v-if="page+1 < lines.length" class="btn btn-primary" data-story-next @click="page++">下一句 →</button>
              <button class="btn" :class="{'btn-primary':page+1===lines.length}" data-tutorial-continue :disabled="busy || !!course.failure" @click="$emit('continue')">{{ page+1===lines.length ? '进入战斗' : '跳过剧情' }}</button>
            </footer>
          </div>
        </div>
      </dialog>
      <div class="tutorial-cue" aria-live="polite">
        <strong><small v-if="lesson?.practice">{{ course.chapter }}</small>{{ course.title }}</strong>
        <div><span>{{ promptText }}</span>
        <b v-if="!course.waiting && !course.question">{{ defense?.instruction || course.instruction }}</b>
        <div v-if="course.question" class="tutorial-options" role="group" :aria-label="course.title">
          <button v-for="(option,i) in course.question.options" :key="i" class="mini-btn"
                  :data-tutorial-option="i" :data-tutorial-answer="i" :aria-pressed="answer===i" :disabled="busy" @click="answer=i">{{ option }}</button>
          <span v-if="answer!==null">{{ correct ? '✓ 答对了' : '再想想' }}</span>
        </div>
        <span v-if="course.failure || error" role="alert">{{ course.failure || error }}</span></div>
        <button v-if="course.reading && !line" class="btn btn-primary" data-tutorial-continue
                :disabled="busy || !!course.failure || (!!course.question && !correct)" @click="$emit('continue')">继续</button>
        <button v-else-if="!course.waiting && !course.reading && course.focus !== 'finish'" class="mini-btn" data-tutorial-locate @click="$emit('locate')">定位</button>
      </div>
    </section>`,
  };
  const api = { lessons, completed, finish, lessonURL, permits, permitsTarget, defenseHint, highlight, component };
  root.ArcaneTutorial = api;
  if (typeof module !== 'undefined') module.exports = api;
})(typeof window === 'undefined' ? globalThis : window);
