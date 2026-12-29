    /* ACTION_COST_PLAN_START */
    window.ArcaneActionCostPlan = (function () {
        const NEXT_SKILL_ZERO = 'next_skill_cost_zero';
        const NEXT_SKILL_MINUS = 'next_skill_use_cost_minus';
        const NEXT_ITEM_OR_SKILL_MINUS = 'next_item_or_skill_cost_minus';
        const NEXT_FIRE_CARD_MINUS = 'next_fire_card_play_cost_minus';

        function copyCost(cost) {
            const result = {};
            for (const [element, amount] of Object.entries(cost || {})) {
                const value = Number(amount || 0);
                if (value > 0) result[element] = value;
            }
            return result;
        }

        function copyModifiers(modifiers) {
            return (modifiers || []).map(modifier => ({ ...modifier }));
        }

        function modifierCanApply(modifier, card) {
            if (!modifier || Number(modifier.remaining_uses || 0) === 0) return false;
            return !modifier.target_instance_id || modifier.target_instance_id === card?.instance_id;
        }

        // Keep a single quote as an element map. Alternatives are equally
        // priced maps, never a sum and never a wildcard on the entire action.
        function options(cost) {
            return Array.isArray(cost) ? cost : [cost];
        }

        function distinct(costs) {
            if (costs.length === 1) return costs[0];
            const unique = new Map();
            for (const c of costs) {
                const key = Object.keys(c).sort().map(k => [k, c[k]]);
                unique.set(JSON.stringify(key), c);
            }
            return unique.size === 1 ? unique.values().next().value : [...unique.values()];
        }

        function reduceCost(base, reductions) {
            let costs = options(base).map(copyCost);
            let flexible = 0;
            for (const modifier of reductions) {
                const amount = Number(modifier.amount) > 0 ? Number(modifier.amount) : 1;
                const elem = modifier.element;
                if (!elem) {
                    flexible += amount;
                    continue;
                }
                for (const cost of costs) {
                    if (cost[elem] > amount) cost[elem] -= amount;
                    else delete cost[elem];
                }
            }
            // A server quote may have already allocated a general discount.
            // Keep only splits that still allow the full element-specific one.
            if (costs.length > 1 && reductions.length) {
                const sum = c => Object.values(c).reduce((n, v) => n + v, 0);
                const min = Math.min(...costs.map(sum));
                costs = costs.filter(c => sum(c) === min);
            }
            while (flexible-- > 0) {
                const next = [];
                for (const cost of costs) {
                    for (const elem of Object.keys(cost)) {
                        const option = {...cost};
                        if (--option[elem] === 0) delete option[elem];
                        next.push(option);
                    }
                }
                if (!next.length) return {};
                costs = options(distinct(next));
            }
            return distinct(costs);
        }

        // Only the discounted, constrained card reserves exact elements. A
        // boost attached to it can still be paid with ordinary substitutions.
        function constrain(cost, card) {
            if (!card?.strict_cost) return cost;
            return distinct(options(cost).map(c => {
                if (card.strict_cost === 'single_element') {
                    const amount = Object.values(c).reduce((n, v) => n + v, 0);
                    return amount ? {无: amount, sameElement: [amount]} : {};
                }
                const earth = card.strict_cost === 'earth_arcane' ? c.地 || 0 : 0;
                const arcane = Object.values(c).reduce((n, amount) => n + amount, 0) - earth;
                return earth || arcane ? {地:earth, 无:arcane, required:{地:earth, 无:arcane}} : {};
            }));
        }

        function consumeMatching(modifiers, card, allowedTypes) {
            for (const modifier of modifiers) {
                if (!allowedTypes.has(modifier.type) || !modifierCanApply(modifier, card)) continue;
                modifier.remaining_uses = Number(modifier.remaining_uses || 0) - 1;
            }
        }

        function skillBaseCost(card, purpose) {
            const fields = {
                attack: 'action_base_attack_cost',
                attack_boost: 'action_base_attack_boost_cost',
                defend: 'action_base_defense_cost',
                defense_boost: 'action_base_defense_boost_cost',
                reaction: 'action_base_reaction_cost',
            };
            const key = fields[purpose];
            return card?.[key + '_options'] || card?.[key] || card?.elements_expense || {};
        }

        function planSkillCost(card, purpose, modifiers, baseCost, lightMarkers) {
            const base = baseCost === undefined ? skillBaseCost(card, purpose) : baseCost;
            const isBoost = purpose === 'attack_boost' || purpose === 'defense_boost' || purpose === 'boost';
            const free = !isBoost && modifiers.some(m => m.type === NEXT_SKILL_ZERO && modifierCanApply(m, card));
            const reductions = modifiers.filter(m =>
                (m.type === NEXT_SKILL_MINUS || m.type === NEXT_ITEM_OR_SKILL_MINUS) && modifierCanApply(m, card));
            if (purpose === 'attack' && lightMarkers > 0) reductions.push({amount: lightMarkers * 2});
            const cost = free ? {} : reduceCost(base, reductions);
            consumeMatching(
                modifiers,
                card,
                isBoost
                    ? new Set([NEXT_SKILL_MINUS, NEXT_ITEM_OR_SKILL_MINUS])
                    : new Set([NEXT_SKILL_ZERO, NEXT_SKILL_MINUS, NEXT_ITEM_OR_SKILL_MINUS])
            );
            return cost;
        }

        function planCardPlayCost(card, modifiers) {
            const base = card?.action_base_play_cost_options || card?.action_base_play_cost || card?.elements_cost || {};
            const isConsumableOrSkill = !!card?.is_consumable || card?.type === '技能';
            const allowed = new Set();
            if (isConsumableOrSkill) allowed.add(NEXT_ITEM_OR_SKILL_MINUS);
            if (card?.category === '火') allowed.add(NEXT_FIRE_CARD_MINUS);
            const cost = reduceCost(base, modifiers.filter(m => allowed.has(m.type) && modifierCanApply(m, card)));
            consumeMatching(modifiers, card, allowed);
            return cost;
        }

        function mergeCost(total, cost) {
            for (const [element, amount] of Object.entries(cost || {})) {
                if (element === 'required') mergeCost(total.required ||= {}, amount);
                else if (element === 'sameElement') (total.sameElement ||= []).push(...amount);
                else total[element] = Number(total[element] || 0) + Number(amount || 0);
            }
        }

        function planActionCost(entries, sourceModifiers, quoteID) {
            const modifiers = copyModifiers(sourceModifiers);
            let total = {};
            for (const entry of entries || []) {
                if (!entry?.card) continue;
                const base = entry.kind === 'card'
                    ? planCardPlayCost(entry.card, modifiers)
                    : planSkillCost(entry.card, entry.purpose, modifiers, entry.baseCost, entry.lightMarkers);
                const cost = constrain(base, entry.card);
                if (quoteID && entry.card.instance_id === quoteID) return cost;
                total = distinct(options(total).flatMap(a => options(cost).map(b => {
                    const sum = {};
                    mergeCost(sum, a);
                    mergeCost(sum, b);
                    return sum;
                })));
            }
            return quoteID ? {} : total;
        }

        function targetCostKey(target) {
            return target?.target_type === 'unit' ? `${target.target_owner}:${target.target_col}:${target.target_row}` : null;
        }

        // The protocol has two lists, but a draft has a single main card.
        function defenseSelection(main, boostIDs) {
            if (!main?.id || !['skill', 'scroll'].includes(main.kind)) return null;
            if (boostIDs.includes(main.id) || new Set(boostIDs).size !== boostIDs.length) return null;
            return {
                skill_ids: main.kind === 'skill' ? [main.id] : [],
                scroll_ids: main.kind === 'scroll' ? [main.id] : [],
                boost_ids: [...boostIDs],
            };
        }

        // Entry effects supply effective contributions, including damage and
        // temporary modifiers. Do not infer them from printed card values.
        function entryDevourQuote(action, selected) {
            if (action?.type !== 'entry_devour') return null;
            const requirement = action.context?.devour_requirement || {};
            const ids = new Set(selected);
            const cards = (action.candidates || []).filter(card => ids.has(card.instance_id) && card.can_select !== false);
            const total = {};
            for (const card of cards) mergeCost(total, card.devour_contribution || {});
            const needsPosition = !!action.context?.entry_needs_position;
            const missingPosition = needsPosition && !cards.some(card => card.entry_opens_position);
            const valid = !missingPosition && ids.size === selected.length && cards.length === ids.size &&
                cards.length >= action.min_select && cards.length <= action.max_select &&
                Object.entries(requirement).every(([key, amount]) => (total[key] || 0) >= amount);
            return { requirement, total, needsPosition, missingPosition, valid };
        }

        return { planActionCost, targetCostKey, defenseSelection, entryDevourQuote, constrain };
    }());
    /* ACTION_COST_PLAN_END */

    const { createApp, ref, computed, watch, onMounted, onUnmounted, nextTick } = Vue;

    const ELEM_FULL = { '火':'火焰','水':'水纹','地':'地脉','气':'大气','光':'光辉','暗':'暗影','无':'奥术','血':'生命' };
    const ELEMENT_ORDER = ['火','水','气','地','光','暗','无'];
    const I = window.ArcaneI18n;
    const tr = I.message;
    const cardTitle = card => I.field(card);
    const listNames = list => list.join(I.english() ? ', ' : '、');
    function elemFull(k) { return tr(ELEM_FULL[k] || k); }
    function choiceName(candidate) {
        if (!candidate) return '';
        // Option names can be actions even when the server supplies a card number.
        if (candidate.hidden || candidate.is_hidden) return tr('盖牌');
        if (!candidate.number && ['choice', 'skill'].includes(candidate.zone)) {
            const label = tr(candidate.name);
            return label === candidate.name ? I.cardReference(candidate.name) : label;
        }
        return candidate.zone === 'choice' || !candidate.number
            ? tr(candidate.name) : cardTitle(candidate) === candidate.name ? tr(candidate.name) : cardTitle(candidate);
    }
    const getElementIcon = ArcaneUI.elementIcon;
    const CostIcons = {
        props: { cost: [Object, Array], empty: { type: String, default: '免费' } },
        computed: {
            options() {
                const quotes = Array.isArray(this.cost) && this.cost.length ? this.cost : [this.cost];
                return quotes.map(quote => ELEMENT_ORDER.filter(k => quote?.[k] > 0).map(k => ({
                    key: k, name: elemFull(k), icon: getElementIcon(k), amount: quote[k],
                    required: quote.required?.[k] || 0,
                    same: k === '无' ? quote.sameElement : null,
                })));
            },
        },
        template: `<span class="cost-icons">
            <template v-for="(items,index) in options" :key="index">
                <span v-if="index" class="cost-or">{{ $m('或') }}</span>
                <span v-if="items.length" class="cost-option">
                    <span v-for="i in items" :key="i.key" class="cost-pip"
                          :title="i.name+i.amount+(i.required ? $m('，其中 {n} 点不可替代',{n:i.required}) : '')">
                        <img :src="i.icon" alt=""><span class="cost-name">{{i.name}}</span>{{i.amount}}<sup v-if="i.required">{{ $en() ? "!" : "限" }}<span class="cost-name">{{ $m("{n} 点不可替代",{n:i.required}) }}</span></sup>
                        <sup v-for="(amount,j) in i.same" :key="j">{{ amount === i.amount ? $t('battle.oneElement','同种') : $m('{n} 点同种',{n:amount}) }}</sup>
                    </span>
                </span>
                <span v-else>{{$m(empty)}}</span>
            </template>
        </span>`,
    };

    const SlotHeading = {
        props: { pages: Array, page: Object, label: String },
        emits: ['select'],
        computed: {
            bound() { return this.pages[this.pages[0].total]; },
            current() { return this.pages.indexOf(this.page); },
        },
        template: `<div class="slot-heading">
            <div class="slot-label">
                <span v-if="bound" class="slot-switch" data-inspect @click.stop>
                    <button type="button" :aria-pressed="page.kind === 'normal'" @click="$emit('select', 'normal')">{{ $en() ? "Skills" : "技能" }}</button>
                    <button type="button" :aria-pressed="page.kind === 'bound'" @click="$emit('select', 'bound')">{{ $en() ? "Bound" : "绑定技能" }} <span>{{ bound.count }}</span></button>
                </span>
                <strong v-else>{{ $m(page.label) }}</strong>
                <small v-if="page.kind === 'normal'">{{ page.count }}</small>
            </div>
            <nav v-if="page.total > 1" class="slot-pager" data-inspect :aria-label="label" @click.stop>
                <button type="button" :aria-label="$m('上一页')" :disabled="page.number === 1" @click="$emit('select', current - 1)">‹</button>
                <span>{{ page.number }}/{{ page.total }}</span>
                <button type="button" :aria-label="$m('下一页')" :disabled="page.number === page.total" @click="$emit('select', current + 1)">›</button>
            </nav>
        </div>`,
    };
    createApp({
        components: { SlotHeading, BoardActions: ArcaneBoardActions.component, FieldPicks: {
            props: ['items'], emits:['pick','expand'],
            setup(props,{emit}){
                return ()=>{
                    const items=props.items;
                    if (!items?.length) return null;
                    const h=Vue.h;
                    const item=items[0], multi=items.length>1;
                    const choose=()=>multi ? emit('expand',items) : emit('pick',item);
                    const chosen=items.some(i=>i.selected);
                    // The whole card is one hit area. Keep the action name for
                    // keyboard and screen-reader users without covering the art.
                    return h('span',{class:'field-picks'},[h('span',{
                        role:'button',tabindex:0,[multi?'data-expand':'data-pick']:'',
                        'aria-label':multi ? I.cardReference(item.title)+tr(' · 选择用法') : item.square ? tr(item.title) : I.cardReference(item.title)+' · '+tr(item.label),
                        'aria-pressed':chosen, class:{chosen,react:!!item.reaction},
                        onFocus:item.preview, onMouseenter:item.preview,
                        onBlur:item.clearPreview, onMouseleave:item.clearPreview,
                        onClick:e=>{e.stopPropagation();e.preventDefault();choose();},
                        onKeydown:e=>{e.stopPropagation();if(e.key==='Enter'||e.key===' '){e.preventDefault();choose();}}
                    })]);
                };
            }
        }, CostIcons, CardKeywordNotes: ArcaneCardKeywords.component, TutorialGuide: ArcaneTutorial.component },
        setup() {
            const params = ArcaneMatchSessions.readEntry(window.location);
            const replayID = params.get('replay');
            const replayMode = params.has('replay');
            const connected = ref(false);
            const connectionStatus = ref('连接中...');
            const error = ref('');
            let ws = null;

            const gameState = ref(null);
            const restoreWaiting = computed(() => !replayMode && !!gameState.value?.restore_waiting);
            const adventure = computed(() => replayMode ? null : gameState.value?.adventure || null);
            const riverBook = ref(null);
            const riverPlace = computed(() => riverBook.value?.nodes[adventure.value?.node] || {});
            const riverTitle = computed(() => riverPlace.value.name || riverBook.value?.journey.title || '旅程');
            const powerReady = computed(() => adventure.value?.can_power && !actionBusy.value &&
                !actionDraft.value && !paymentRequest.value && !consumeSequence.value);
            const journeyForecast = computed(() => {
                const a = adventure.value;
                if (!a) return '';
                if (a.tide) return tr('轮末双方 −{n}',{n:a.tide});
                if (a.next === a.enemy_turn + 1) {
                    if (a.node === 'm_cup') return !a.hard ? '月蚀将至' : a.power_used ? '月蚀 −2 生命' : '月蚀 · 借月加罚';
                    if (a.node === 'c_throne') return '焚城令 · 6 威 2 攻';
                }
                return tr('敌方第 {n} 回合',{n:a.next});
            });
            function relicState(id) {
                const a = adventure.value;
                if (['rations','m_ink'].includes(id)) return '开局生效';
                if (id === 'c_flag') return '擂鼓时生效';
                if (id === 'c_coal') return a.coal_spent ? '净化已用' : '净化可用';
                if (id === 'm_dew') return a.casts >= 2 ? '已用尽' : tr('剩余 {n} 次',{n:2 - a.casts});
                return a.used.includes(id) ? '本轮已触发' : '本轮可用';
            }
            function invokePower() {
                if (powerReady.value) sendAction('adventure_power', {}, null, true);
            }
            const riverReturn = computed(() => {
                if (resultKind.value === 'draw') return '返回整备';
                if (resultKind.value !== 'win') return '查看旅程';
                if (adventure.value?.node === 'altar') return '走出暗河';
                return riverPlace.value.step === 6 ? '查看结局' : '领取战利品';
            });
            function toggleRiverAid() {
                if (adventure.value?.can_aid && !paymentRequest.value && !consumeSequence.value) {
                    sendAction('adventure_aid', {enabled: !adventure.value.aid_enabled}, null, true);
                }
            }
            const tutorial = computed(() => replayMode ? null : gameState.value?.tutorial || null);
            function tutorialAllows(action, card = null) { return ArcaneTutorial.permits(tutorial.value, action, card?.instance_id); }
            const currentLesson = computed(() => ArcaneTutorial.lessons.find(l => l.id === tutorial.value?.lesson_id));
            const nextLesson = computed(() => currentLesson.value &&
                ArcaneTutorial.lessons[ArcaneTutorial.lessons.indexOf(currentLesson.value) + 1]);
            const openingLesson = ref(false);
            const lessonError = ref('');
            const tutorialSeatTaken = ref(false);
            let tutorialLeaveToken = '';
            let closeTutorialExit = null;
            async function releaseTutorial() {
                // A reload can rejoin using the tab's private entry. Only an
                // explicit departure or restart should retire that entry.
                transport.stop();
                ArcaneMatchSessions.remove(roomID, playerID);
                if (gameState.value?.phase === 'game_over' || tutorialSeatTaken.value || !tutorialLeaveToken) return;
                const leave = fetch('/api/tutorial/leave', {
                    method: 'POST', keepalive: true, headers: {'Content-Type': 'application/json'},
                    body: JSON.stringify({room_id: roomID, player_id: playerID, tutorial_leave_token: tutorialLeaveToken}),
                }).catch(() => {}); // Offline rooms expire on the server.
                // Let a slow request finish in the background during navigation.
                await Promise.race([leave, new Promise(resolve => setTimeout(resolve, 1500))]);
            }
            function confirmTutorialExit() {
                if (tutorialSeatTaken.value || openingLesson.value || closeTutorialExit) return;
                closeTutorialExit = ArcaneUI.dialog('离开教程？', '<p>' + tr('本次练习不会保存。下次进入时将从本课开头重新开始。') + '</p><div class="dialog-footer"><button class="btn btn-primary" data-stay>' + tr('继续练习') + '</button><button class="btn" data-leave>' + tr('离开教程') + '</button></div>', (host, close) => {
                    const stay = host.querySelector('[data-stay]');
                    stay.onclick = close;
                    stay.focus();
                    host.querySelector('[data-leave]').onclick = async () => {
                        if (tutorialSeatTaken.value || closeTutorialExit !== close) return;
                        openingLesson.value = true;
                        close();
                        await releaseTutorial();
                        location.replace('/');
                    };
                }, () => { closeTutorialExit = null; });
            }
            function restartTutorial() { return openLesson(tutorial.value.lesson_id); }
            async function openLesson(id) {
                if (openingLesson.value || actionBusy.value || tutorialSeatTaken.value) return;
                openingLesson.value = true;
                lessonError.value = '';
                try {
                    const room = await ArcaneUI.request(ArcaneTutorial.lessonURL(id), {method:'POST'});
                    await releaseTutorial();
                    location.replace(ArcaneMatchSessions.url({room:room.room_id,player_id:room.player_id,player_name:playerName || '新旅法师',default_name:!playerName || params.has('default_name'),deck_code:room.deck_code}));
                } catch (error) {
                    lessonError.value = error.message;
                    openingLesson.value = false;
                }
            }
            function continueTutorial() { sendAction('tutorial_continue', {}, null, true); }
            function openSkillPool(mobile = false) {
                if (mobile) openMobileSection('match-dock', 'skills');
                else railTab.value = 'skills';
                if (tutorial.value?.focus === 'skill_tab' && !actionBusy.value && tutorialAllows('tutorial_continue')) {
                    continueTutorial();
                }
            }
            async function locateTutorial(scroll = true) {
                const course = tutorial.value;
                if (!course) return;
                if (course.focus === 'skills' || course.allowed?.action === 'learn_skill') railTab.value = 'skills';
                else if (['hand','skill_tab'].includes(course.focus) || ['summon','equip'].includes(course.allowed?.action)) railTab.value = 'hand';
                const id = tutorialDefenseHint.value?.cardId || tutorialBoost.value?.instance_id || course.card_id;
                const card = findVisibleCard(id);
                const inHand = myHand.value.findIndex(c => c.instance_id === id);
                const inPool = skillPool.value.findIndex(c => c.instance_id === id);
                if (inHand >= 0) {
                    railTab.value = 'hand';
                    fanPage.value = Math.floor(inHand / fanSize.value);
                } else if (inPool >= 0) {
                    railTab.value = 'skills';
                    poolPage.value = Math.floor(inPool / poolSize.value);
                }
                if (card) previewCard(card);
                await nextTick();
                ArcaneTutorial.highlight(course, tutorialDefenseHint.value, tutorialBoost.value?.instance_id);
                // Hand, skill and equipment rows scroll horizontally on phones.
                const source = document.querySelector(':is(.my-board .slot,.hand-card,.sp-card).tutorial-focus');
                if (source && (mobileViewport.matches || source.parentElement.scrollWidth > source.parentElement.clientWidth)) {
                    source.scrollIntoView({block:'nearest',inline:'center'});
                }
                const preferred = tutorialDefenseHint.value?.selector || (course.consume_ids?.length && '[data-consume-all]') ||
                    (selectedHandCard.value && '.my-board :is([data-placing-equipment],.summon-target)') ||
                    (selectedMainSpell.value && !tutorialBoost.value && '.unit-cell.spell-target');
                const focus = (preferred && document.querySelector(preferred)) || source ||
                    [...document.querySelectorAll('.tutorial-focus')].find(node => node.getClientRects().length);
                if (scroll) focus?.scrollIntoView({block:'nearest',inline:'nearest'});
            }
            const mySlot = ref(-1);
            const roomInfo = ref(null);
            const isTeamMatch = computed(() => gameState.value?.mode === '2v2' || roomInfo.value?.mode === '2v2');
            const teamSelectedSeat = ref(null);
            const seatPresence = ref([]);
            const teamDefensePreview = ref(false);
            const roomSeats = computed(() => Array.from({length:roomInfo.value?.capacity ?? 2}, (_, slot) =>
                ({slot, ...(roomInfo.value?.players || []).find(player => player.slot === slot)})));
            const roomGroups = computed(() => isTeamMatch.value
                ? [roomSeats.value.slice(0, 2), roomSeats.value.slice(2, 4)]
                : roomSeats.value.map(seat => [seat]));
            const roomRequiresReady = computed(() => !!roomInfo.value?.requires_ready);
            const teamBoards = computed(() => {
                const boards = gameState.value?.players || [];
                const ownTeam = gameState.value?.your_team ?? 0;
                const own = mySlot.value;
                return [...boards].sort((a,b) => Number(a.team === ownTeam) - Number(b.team === ownTeam) ||
                    Number(b.player_id === own) - Number(a.player_id === own) || a.player_id - b.player_id)
                    .map(publicBoard => {
                        const board = publicBoard.player_id === own && !publicOnly.value
                            ? {...publicBoard, ...myState.value} : publicBoard;
                        const bound = ArcaneBattlePresentation.boundSkillEntries(board);
                        const online = seatPresence.value[board.player_id] ?? roomSeats.value[board.player_id]?.is_connected;
                        const offline = online === false && !board.defeated && gameState.value.phase !== 'game_over';
                        return {...board, offline, bound: bound.map(entry => entry.card), boundHosts: bound.map(entry => entry.host.name)};
                    });
            });
            function teamPlayer(seat) {
                return teamBoards.value.find(board => board.player_id === Number(seat));
            }
            function displayPlayer(player) {
                const name = player?.player_name;
                if (riverSeat) return tr(name);
                if (tutorial.value && name === '新旅法师' && params.get('default_name') === '1') return tr(name);
                if (tutorial.value && player === opponent.value) return tr(name);
                const seat = roomSeats.value[player?.player_id];
                if (player?.is_bot || seat?.is_bot || (player === opponent.value && gameState.value?.bot_opponent)) {
                    return I.botName(name, seat?.bot_profile || gameState.value?.bot_profile);
                }
                return name;
            }
            function teamName(seat) { return displayPlayer(teamPlayer(seat)) || tr('玩家{seat}', {seat:Number(seat)+1}); }
            function roomLobbyAction(action, data) {
                if (ws?.readyState === WebSocket.OPEN) {
                    decisionError.value = '';
                    ws.send(JSON.stringify({action, data}));
                }
            }
            async function chooseRoomBot(seat) {
                let profiles;
                try { profiles = await ArcaneBotGuide.profiles(baseOnly.value); }
                catch { return ArcaneUI.toast('无法读取 AI 对手，请稍后重试'); }
                if (!profiles.length) return ArcaneUI.toast(baseOnly.value ? '暂无适用基础包的 AI 对手' : '服务器暂无可用的 AI 对手');
                ArcaneUI.dialog('添加 AI',
                    '<form><label class="setting-row">' + tr('AI 卡组') + '<select name="profile" required></select></label><p class="setting-order-help" aria-live="polite"></p><div class="dialog-footer"><button type="submit" class="btn btn-primary">' + tr('添加') + '</button></div></form>',
                    (host, close) => {
                        const select = host.querySelector('select');
                        for (const profile of profiles) {
                            const stars = profile.stars ? '　' + '★'.repeat(profile.stars) : '';
                            select.add(new Option(I.bot(profile) + stars, profile.id));
                        }
                        const details = host.querySelector('.setting-order-help');
                        const describe = () => {
                            const profile = profiles[select.selectedIndex];
                            details.textContent = ['title','description','enhancement'].map(prop => I.bot(profile, prop)).filter(Boolean).join(' ');
                        };
                        select.addEventListener('change', describe);
                        describe();
                        host.querySelector('form').addEventListener('submit', event => {
                            event.preventDefault();
                            roomLobbyAction('room_add_bot', {seat, profile: select.value});
                            close();
                        });
                        select.focus();
                    });
            }
            const mulliganSubmitted = ref(false);
            const resultDismissed = ref(false);
            const resultRevealTimer = ref(null);
            let endedByHeroDefeat = false;
            function revealResult() {
                clearTimeout(resultRevealTimer.value);
                resultRevealTimer.value = null;
            }
            const resultKind = computed(() => {
                if (gameState.value?.winner === -2) return 'draw';
                if (isSpectator) return 'spectator';
                const seatOrTeam = isTeamMatch.value ? gameState.value?.your_team : mySlot.value;
                return gameState.value?.winner === seatOrTeam ? 'win' : 'lose';
            });
            const resultTitle = computed(() => ({ win: '胜利', lose: '战败', draw: '平局', spectator: '对局结束' })[resultKind.value]);
            const resultMotto = computed(() => ({ win: 'YOUR OATH ENDURES', lose: 'THE EMBERS REMAIN', draw: 'A BALANCE OF FATES', spectator: 'THE CHRONICLE IS SEALED' })[resultKind.value]);
            const resultHero = computed(() => {
                const s = gameState.value;
                if (!s) return null;
                if (!isSpectator) return s.you?.hero;
                return (s.winner === 1 ? s.opponent : s.you)?.hero;
            });
            const resultSummary = computed(() => {
                const s = gameState.value;
                if (!s) return '';
                if (s.winner === -2) return '双方以和局结束了这场对决。';
                if (isTeamMatch.value) return tr('{winner}赢得了这场对决。', {winner:tr(s.winner === 0 ? '甲队' : '乙队')});
                const winner = s.winner === (publicOnly.value ? 0 : mySlot.value) ? s.you : s.opponent;
                return tr('{winner}赢得了这场对决。', {winner:displayPlayer(winner) || tr('玩家{seat}', {seat:s.winner+1})});
            });
            async function copyRoomLink() {
                const origin = window.ArcaneDesktop?.socket.replace('wss:', 'https:') || location.origin;
                const invite = origin + '/?room=' + encodeURIComponent(roomID);
                try { await navigator.clipboard.writeText(invite); ArcaneUI.toast('邀请链接已复制'); }
                catch { ArcaneUI.toast(tr('请手动发送房间号：{room}',{room:roomID})); }
            }
            const detailCard = ref(null);
            const hoverCard = ref(null);
            const recentDiscardCard = ref(null);
            const graveyardFlash = ref({ me: null, opponent: null });
            let recentDiscardTimer = null;
            let graveyardFlashTimer = null;
            const selectedHandCard = ref(null);
            const selectedAttacker = ref(null);
            const selectedSkill = ref(null);
            const armedAction = ref(null);
            const actionVerbs = {cast:'释放', use:'使用', set:'盖放', learn:'学习'};
            const rainbowMarkers = ref({});
            const lightMarkers = computed(() => rainbowMarkers.value.光 || 0);
            const markerChoices = computed(() => {
                const rainbow = selectedSkill.value?.rainbow;
                if (!rainbow) return [];
                const effects = {火:'+' + rainbow.fire_attack + ' ' + tr('攻'), 水:'追加目标', 地:'+' + rainbow.earth_power + ' ' + tr('威'), 气:'穿透', 光:'减 2 费'};
                return Object.entries(effects).filter(([elem]) => rainbow.markers[elem] > 0).map(([elem, effect]) =>
                    ({elem, effect, available:rainbow.markers[elem], selected:rainbowMarkers.value[elem] || 0}));
            });
            function changeMarker(choice, delta) {
                if (pendingExtraTargetCast.value) return;
                const count = Math.min(choice.available, Math.max(0, choice.selected + delta));
                if (count) rainbowMarkers.value[choice.elem] = count;
                else delete rainbowMarkers.value[choice.elem];
            }
            const selectedItemSpellScroll = ref(null);
            const selectedMainSpell = computed(() => selectedSkill.value || selectedItemSpellScroll.value);
            const selectedSpellScrollConsumeId = ref('');
            const selectedSpellScrollSupportId = ref('');
            const selectedSpellPowerConsumeId = ref('');
            const defensePowerConsumeId = ref('');
            const hoveredSpellCell = ref(null);
            const skillReplaceRequest = ref(null);
            const equipmentReplaceRequest = ref(null);
            const squareAreaRequest = ref(null);
            const pileSelection = ref(null);
            const actionLog = ref([]);
            const publicEventLog = ref([]);
            const searchNotice = ref([]);
            let searchTimer;
            function showSearchNotice(rows) {
                clearTimeout(searchTimer);
                searchNotice.value=rows;
                if (rows.length) searchTimer=setTimeout(()=>{ searchNotice.value=[]; },4500);
            }
            const localLogOpen = ref(false);
            const isTestRoom = ref(false);
            const testCardNumber = ref('');
            const testElement = ref('无');
            const testElementAmount = ref(10);

            const session = new ArcaneDecisions.DecisionSession();
            const actionDraft = ref(null);
            const actionBusy = ref(false);
            const consumeSequence = ref(null);
            const decisionError = ref('');
            const railTab = ref('hand');
            const mobileSection = ref('arena');
            const mobileViewport = matchMedia('(max-width: 820px), (max-width: 1099px) and (pointer: coarse)');
            async function openMobileSection(section, tab) {
                if (tab) railTab.value = tab;
                mobileSection.value = section;
                await nextTick();
                let target = document.getElementById(section);
                if (section === 'decision' && !target?.getClientRects().length) {
                    target = document.getElementById('turn-actions');
                }
                const aiming = section === 'tutorial-guide' && tutorial.value?.allowed?.action === 'cast_spell';
                target?.scrollIntoView({ block: aiming ? 'center' : 'start', inline: 'nearest' });
            }
            const fanPage = ref(0);
            const poolPage = ref(0);
            const handPreferences = ref(ArcaneUI.preferences());
            const fanSpread = computed(() => handPreferences.value.fanSpread);
            const fanLayout = computed(() => handPreferences.value.fanLayout);
            function syncHandSettings(event) {
                if (event?.audioOnly) return;
                handPreferences.value = ArcaneUI.preferences();
            }
            // Measure the shared column, even when the hand is hidden behind the skill pool.
            const arenaElement = ref(null);
            const rackWidth = ref(0);
            const compactDock = computed(() => rackWidth.value > 0);
            watch(arenaElement, (arena, previous, cleanup) => {
                if (!arena) return;
                const measure = () => {
                    const stacked = mobileViewport.matches || (isTeamMatch.value && innerWidth < 1100);
                    rackWidth.value = stacked ? 0 : arena.clientWidth;
                };
                const observer = new ResizeObserver(measure);
                observer.observe(arena);
                window.addEventListener('resize', measure);
                measure();
                cleanup(() => {
                    observer.disconnect();
                    window.removeEventListener('resize', measure);
                });
            }, { flush: 'post' });
            const fanPreviewID = ref('');
            function reloadMatch() {
                // Keep the dialogue page in the mounted guide while the socket reconnects.
                if (tutorial.value && !connected.value && !tutorialSeatTaken.value) {
                    transport.connect();
                    return;
                }
                window.location.reload();
            }
            // Pasting the private link over the same room's public address only
            // changes the fragment. Re-run entry handling to claim the seat.
            function onSeatFragment() {
                const fields = new URLSearchParams(location.hash.slice(1));
                if (fields.get('resume') === '1' && fields.get('player_id')) window.location.reload();
            }
            const loadDistribution = ref({});
            const allocationAmounts = ref({});
            const resourceModes = ref({});
            const { abilityLabel, consumeActionLabel } = ArcaneBattlePresentation;
            const actionLabels = { mulligan:'起手换牌', summon:'召唤伙伴', cast_spell:'声明法术', react_spell:'响应法术', defend:'防御', no_defend:'不防御', delegate_defense:'交给队友防御', attack:'单位攻击', equip:'装备 / 盖反制', learn_skill:'学习技能', use_item:'使用道具', place_terrain:'放置地形', resolve_action:'确认选择', end_turn:'结束回合', resume_turn:'继续出牌', surrender:'投降', surrender_team:'队伍认输', offer_draw:'请求和局', respond_draw_offer:'回应和局' };
            const draftTitle = computed(() => {
                const draft = actionDraft.value;
                if (draft?.action === 'consume') return consumeActionLabel(findVisibleCard(draft.data.instance_id));
                if (draft?.action === 'use_ability') return abilityLabel(findVisibleCard(draft.data.instance_id), draft.data.ability_type);
                return actionLabels[draft?.action] || '确认行动';
            });
            const decisionOwnerLabel = computed(() => {
                const s = gameState.value;
                if (restoreWaiting.value) return '等待双方入席';
                if (!s) {
                    if (!connected.value) return '正在连接';
                    const room = roomInfo.value;
                    if (!room || room.player_count < room.capacity) return '等待玩家入席';
                    if (!roomRequiresReady.value || roomSeats.value.every(seat => seat.ready)) return '即将开始';
                    return !isSpectator && !roomSeats.value[mySlot.value]?.ready ? '请确认准备' : '等待其他玩家准备';
                }
                if (s.phase === 'game_over') return '对局结束';
                if (isTeamMatch.value) {
                    if (s.you?.defeated && !isSpectator) return '你已败阵 · 观战';
                    if (s.phase === 'mulligan') return '全员起手';
                    if (s.phase === 'main') return s.can_act ? '你可以行动' : s.you?.turn_ready ? '等待队友结束' : tr('{team}行动中', {team:tr(s.active_team === 0 ? '甲队' : '乙队')});
                    if (s.decision_player >= 0) return s.decision_player === mySlot.value ? '由你决定' : tr('等待{who}', {who:teamName(s.decision_player)});
                }
                if (s.phase === 'mulligan') return '双方起手';
                if (isSpectator) return waitingNotice.value || '观战中';
                if (s.decision_player === mySlot.value) return '轮到你了';
                return s.bot_opponent ? 'AI 思考中' : '等待对手';
            });
            const workspaceMode = computed(() => {
                if (tutorial.value && (tutorial.value.reading || tutorial.value.waiting)) return 'idle';
                if (actionDraft.value && !consumeSequence.value) return 'review';
                if (incomingDrawOffer.value) return 'draw';
                if (paymentRequest.value) return 'payment';
                if (gameState.value?.phase === 'mulligan' && !mulliganSubmitted.value && !isSpectator) return 'mulligan';
                if (showPendingAction.value) return 'pending';
                if (showDefenseWindow.value) return 'defense';
                if (devourRequest.value) return 'devour';
                if (consumeGainRequest.value) return 'consume';
                if (skillReplaceRequest.value) return 'skill';
                if (equipmentReplaceRequest.value) return 'equipment';
                if (squareAreaRequest.value) return 'square';
                if (selectedItemSpellScroll.value?.preparation === 'fire_consume') return 'scroll_consume';
                return 'idle';
            });
            function findVisibleCard(id) {
                if (!id) return null;
                const s = gameState.value;
                const cards = [...myHand.value, ...allMySkills.value, ...allMyFieldCards(), ...(s?.you?.skill_pool || [])];
                for (const player of [s?.you, s?.opponent, ...(s?.players || [])]) {
                    if (!player) continue;
                    cards.push(player.hero, ...(player.skills || []), ...(player.equipment || []), ...(player.graveyard || []), ...(player.exile || []), ...(player.revealed_hand || []));
                    for (const col of player.units || []) cards.push(...(col || []));
                    for (const col of player.terrain || []) cards.push(...(col || []));
                }
                const seen = new Set();
                while (cards.length) {
                    const c = cards.shift();
                    if (!c || seen.has(c)) continue;
                    if (c.instance_id === id) return c;
                    seen.add(c);
                    cards.push(...(c.bound_skills || []), ...(c.under_cards || []));
                }
                return pendingAction.value?.candidates?.find(card => card.instance_id === id) || null;
            }
            const draftSummary = computed(() => {
                const d = actionDraft.value?.data || {};
                const names = { instance_id:'卡牌', skill_id:'法术', attacker_id:'攻击者', selected:'选择', skill_ids:'防御', scroll_ids:'卷轴', boost_ids:'强化', overexert_ids:'透支', sacrifice_id:'祭献', support_id:'支援', replace_id:'替换', devour_ids:'吞噬', top_order:'牌顶顺序', bottom_order:'牌底顺序' };
                const lines = [];
                const separator = I.english() ? ': ' : '：';
                for (const [key, label] of Object.entries(names)) {
                    if (!d[key]) continue;
                    const ids = Array.isArray(d[key]) ? d[key] : [d[key]];
                    if (ids.length) {
                        const labels = ids.map(id => {
                            const card = findVisibleCard(id);
                            if (!card) return id;
                            if (!card.number && isPendingPositionCandidate(card)) return pendingPositionLabel(card);
                            return card.position ? tr('{name}（{coord}）', {name:choiceName(card),coord:boardCoordinate(card.position.col,card.position.row)}) : choiceName(card);
                        });
                        lines.push(`${tr(label)}${separator}${labels.join(' → ')}`);
                    }
                }
                for (const target of [d.target, ...(d.extra_targets || []), d.position && {position:d.position}].filter(Boolean)) {
                    lines.push(`${tr('目标')}${separator}${target.type === 'hero' ? tr('人物') : target.position ? boardCoordinate(target.position.col, target.position.row) : target.instance_id ? choiceName(findVisibleCard(target.instance_id)) || target.instance_id : tr('区域')}`);
                }
                if (d.target_col !== undefined) lines.push(`${tr('目标位置')}${separator}${boardCoordinate(d.target_col, d.target_row)}${d.target_owner !== undefined ? ` · ${displayBoard(d.target_owner)}` : ''}`);
                if (d.extra_target_col !== undefined) lines.push(`${tr('追加目标')}${separator}${boardCoordinate(d.extra_target_col, d.extra_target_row)}`);
                if (d.area_col !== undefined) lines.push(`${tr('范围')}${separator}${ArcaneBoardView.squareLabel({col:d.area_col, row:d.area_row})}`);
                else if (spellAreaLabels[d.area]) lines.push(`${tr('范围')}${separator}${tr(spellAreaLabels[d.area])}`);
                if (d.col !== undefined) lines.push(`${tr('放置位置')}${separator}${boardCoordinate(d.col, d.row)}`);
                if (d.consume_id || d.consume_ids) {
                    const ids = d.consume_id ? [d.consume_id] : Object.values(d.consume_ids).filter(Boolean);
                    if (ids.length) lines.push(`${tr('消耗')}${separator}${ids.map(id => choiceName(findVisibleCard(id)) || id).join(I.english() ? ', ' : '、')}`);
                }
                if (d.payments) for (const p of d.payments) {
                    const source = choiceName(findVisibleCard(p.instance_id)) || tr('所选单位');
                    lines.push(p.mode === 'life' ? `${source} ${tr('生命')} −${p.amount}` : {label:source+' '+tr('负载')+' −', cost:{[p.element]:p.amount}});
                }
                if (d.allocations) for (const [id,n] of Object.entries(d.allocations)) lines.push(`${choiceName(findVisibleCard(id)) || id}${separator}${tr('分配')} ${n}`);
                if (d.keep !== undefined) lines.push(d.keep ? '保留当前全部手牌' : '重抽全部手牌');
                if (d.accept !== undefined) lines.push(d.accept ? '接受和局，结束对局' : '拒绝和局');
                if (d.payment) lines.push({label:'支付', cost:d.payment, note:d.overexert_ids?.length ? '（多余负载不保留）' : ''});
                if (d.gain) lines.push({label:'获得', cost:d.gain, empty:'无'});
                if (d.load_distribution) for (const [id, load] of Object.entries(d.load_distribution)) lines.push({label:choiceName(findVisibleCard(id)) || '负载', cost:load, empty:'无'});
                if (actionDraft.value?.action === 'no_defend') lines.push('放弃本次防御，继续结算法术。');
                if (actionDraft.value?.action === 'resolve_action' && !d.selected?.length) lines.push('跳过这次选择。');
                if (actionDraft.value?.action === 'surrender') lines.push(riverSeat ? '投降将记为战败。暂离可点左上角「返回旅程」，战斗自动保存。' : isTeamMatch.value ? '你的席位会败阵，存活队友可继续。' : '本局立即结束，对手获胜。');
                if (actionDraft.value?.action === 'surrender_team') lines.push('全体存活队员确认后，队伍认输。');
                return lines;
            });
            function setLoadDistribution(id, elem, raw) {
                loadDistribution.value = {...loadDistribution.value, [id]: {...loadDistribution.value[id], [elem]: Math.max(0, Math.floor(Number(raw) || 0))}};
            }
            function guardInteraction(event) {
                if (event.target.closest('.field-picks,.choice-guide')) return;
                const inWorkspace = !!event.target.closest('#decision');
                if (!inWorkspace && ['pending','square','skill','equipment','scroll_consume'].includes(workspaceMode.value) && !event.target.closest('[data-inspect]')) {
                    const host=event.target.closest('.unit-cell,.slot,.hand-card,.sp-card,.team-cell');
                    if (host && workspaceMode.value==='square' && !host.querySelector('.field-picks')) {
                        event.preventDefault(); event.stopImmediatePropagation(); return;
                    }
                    const picks=host?.querySelector('.field-picks');
                    if (picks) {
                        event.preventDefault(); event.stopImmediatePropagation();
                        const buttons=picks.querySelectorAll('[data-pick]');
                        if (buttons.length===1) buttons[0].click();
                        else picks.querySelector('[data-expand]')?.click();
                        return;
                    }
                }
                const material = event.target.closest('[data-devour-card]') ||
                    event.target.closest('.unit-cell')?.querySelector('[data-devour-card]');
                if (material && !event.target.closest('[data-inspect]')) {
                    event.stopImmediatePropagation();
                    event.preventDefault();
                    const candidate = pendingCandidateByID(material.dataset.devourCard);
                    if (candidate && !actionBusy.value && workspaceMode.value === 'pending' && entryDevour.value) togglePendingSelect(candidate);
                    return;
                }
                const defenseCard = event.target.closest('[data-defense-card]') ||
                    event.target.closest('.unit-cell')?.querySelector('[data-defense-card]');
                if (defenseCard && workspaceMode.value==='defense' && !event.target.closest('[data-inspect]')) {
                    event.stopImmediatePropagation(); event.preventDefault(); pickDefenseCard(defenseCard.dataset.defenseCard); return;
                }
                if (!consumeSequence.value && !actionBusy.value && (!actionDraft.value && !paymentRequest.value || inWorkspace)) return;
                if (event.target.closest('.card-inspect, .interaction-detail-link, .detail-close, .close-btn, [data-inspect], [data-reconnect], a')) return;
                event.stopImmediatePropagation(); event.preventDefault();
            }
            function commitDraft() {
                const draft = actionDraft.value;
                if (!draft || !ws || ws.readyState !== WebSocket.OPEN) { decisionError.value = '连接未就绪，操作未发送'; return; }
                const id = `${Date.now()}-${nextRequestID++}`;
                if (!session.begin(id, draft.revision, isTeamMatch.value)) { decisionError.value = '战场已变化，请刷新后重新选择。'; return; }
                actionBusy.value = true;
                decisionError.value = '';
                try {
                    ws.send(JSON.stringify({action:draft.action, data:draft.data, request_id:id, expected_revision:draft.revision}));
                    return id;
                }
                catch (error) { session.disconnect(); actionBusy.value = false; decisionError.value = '发送中断，结果未知，请重新连接核对'; }
            }
            function cancelDraft() {
                if (actionBusy.value) return;
                actionDraft.value = null;
                decisionError.value = '';
            }
            function acceptSnapshot(state) {
                const incomingSpell = state.pending_spell;
                const previousSpell = gameState.value?.pending_spell;
                const tookPreparedDefense = state.mode === '2v2' && state.phase === 'defense_window' && teamDefensePreview.value &&
                    incomingSpell?.battle_id != null && incomingSpell.battle_id === previousSpell?.battle_id &&
                    incomingSpell.defender === mySlot.value && previousSpell.defender !== mySlot.value;
                const changed = session.snapshot(state.revision);
                if (changed || !connected.value) {
                    // A bot can finish its mulligan while the player is reading
                    // the surrender warning. Keep only an unsent, untargeted
                    // confirmation. Never replay a submitted or interrupted action.
                    const reviewingLoss = riverSeat && connected.value && !actionBusy.value &&
                        state.phase !== 'game_over' && actionDraft.value?.action === 'surrender';
                    actionDraft.value = reviewingLoss ? {...actionDraft.value, revision: state.revision} : null;
                    decisionError.value = session.failureMessage();
                    contextMenu.value.show = false;
                    paymentRequest.value = null;
                    consumeGainRequest.value = null;
                    devourRequest.value = null;
                    skillReplaceRequest.value = null;
                    equipmentReplaceRequest.value = null;
                    clearSelection();
                    pendingSummonDevour.value = {};
                    devourSelection.value = [];
                    resetPendingSelectionState();
                    if (!tookPreparedDefense) resetDefenseDraft();
                    loadDistribution.value = {};
                    allocationAmounts.value = {};
                    resourceModes.value = {};
                }
                actionBusy.value = session.busy;
                if (state.mulligan_done) mulliganSubmitted.value = !!state.mulligan_done[mySlot.value];
            }

            const CLIENT_BUILD = 'arcane-journeys-20261214.1';
            const ELEMENT_ICON_BASE = '/assets/elements/';

            function imageFallback(event) { ArcaneUI.imageError(event); }
            const getCardImage = ArcaneUI.image;

            const DESCRIPTION_PLACEHOLDER_ICONS = {
                '\\光': 'light.png',
                '\\暗': 'dark.png',
                '\\水': 'water.png',
                '\\火': 'fire.png',
                '\\地': 'earth.png',
                '\\气': 'air.png',
                '\\无': 'none.png',
                '\\攻': 'attack.png',
                '\\持': 'duration.png',
                '\\血': 'life.png',
                '\\威': 'power.png',
            };
            function escapeHTML(value) {
                return String(value ?? '').replace(/[&<>"']/g, ch => ({
                    '&': '&amp;',
                    '<': '&lt;',
                    '>': '&gt;',
                    '"': '&quot;',
                    "'": '&#39;'
                }[ch]));
            }
            function descriptionHTML(description) {
                let html = escapeHTML(description);
                for (const [placeholder, filename] of Object.entries(DESCRIPTION_PLACEHOLDER_ICONS)) {
                    const escapedPlaceholder = escapeHTML(placeholder);
                    const src = `${ELEMENT_ICON_BASE}${filename}`;
                    html = html.replaceAll(
                        escapedPlaceholder,
                        `<img src="${src}" alt="${escapeHTML(I.element(placeholder.slice(1)))}" class="description-placeholder-icon inline-image">`
                    );
                }
                return html;
            }
            function costHTML(cost) {
                if (Array.isArray(cost)) return `<span class="element-token" title="${escapeHTML(costLabel(cost))}">${tr('自选')} ${totalCost(cost)}</span>`;
                const entries = Object.entries(cost || {}).filter(([, v]) => typeof v === 'number' && v > 0);
                if (!entries.length) return '<span class="element-free">' + tr('免费') + '</span>';
                return entries.map(([k, v]) => {
                    const icon = getElementIcon(k);
                    const label = escapeHTML(elemFull(k));
                    return `<span class="element-token" title="${label}${Number(v)}"><img src="${icon}" alt="${label}"><b>${Number(v)}</b></span>`;
                }).join('');
            }
            function hasCost(c) { return c && c.elements_cost && Object.keys(c.elements_cost).length > 0; }
            function hasUseCost(c) { return c && c.elements_expense && Object.keys(c.elements_expense).length > 0; }
            function hasGain(c) { return c && c.elements_gain && Object.keys(c.elements_gain).length > 0; }
            function playCost(card) {
                return ArcaneActionCostPlan.constrain(card?.effective_elements_cost_options || card?.effective_elements_cost || card?.elements_cost || {}, card);
            }
            function learnCost(card) {
                return ArcaneActionCostPlan.constrain(card?.effective_learn_cost_options || card?.effective_learn_cost || card?.elements_cost || {}, card);
            }
            function entryCost(card) { return card?.type === '技能' ? learnCost(card) : playCost(card); }
            function entryCostLabel(card) {
                if (!card) return '费用';
                if (card.type === '技能') return '学习费用';
                if (card.type === '伙伴') return '入场费用';
                return '费用';
            }
            function costLabel(cost) {
                if (Array.isArray(cost)) return cost.map(costLabel).join(I.english() ? ' or ' : ' 或 ');
                const entries = Object.entries(cost || {}).filter(([, v]) => typeof v === 'number' && v > 0);
                if (!entries.length) return tr('免费');
                return [...entries.map(([k, v]) => `${elemFull(k)}${v}`),
                    ...(cost.sameElement || []).map(n => tr('{n} 点同种',{n}))].join(' ');
            }

            const roomID = params.get('room');
            const playerID = params.get('player_id');
            const playerName = params.get('player_name');
            const deckCode = params.get('deck_code');
            const isSpectator = replayMode || params.get('role') === 'spectator';
            const resumeOnly = params.get('resume') === '1';
            const canConnect = roomID && playerID && (isSpectator || deckCode || resumeOnly);
            const publicOnly = computed(() => isSpectator && (!replayMode || mySlot.value < 0));
            const timers = ArcaneRoomUI.useTimers(mySlot, isSpectator);
            const waitingRules = computed(() => ArcaneRoomUI.rules(roomInfo.value));
            const baseOnly = computed(() => roomInfo.value?.version === '基础包');
            let capture = replayMode ? null : ArcaneReplays.recorder(new URLSearchParams(location.search).get('entry'));
            const recording = ref('ask');
            const savedReplay = ref('');
            const playback = ArcanePlayback.controls(renderPlayback);
            const playbackTurn = computed(() => playback.view.checkpoints.filter(c => c.i <= playback.view.index).at(-1)?.i || 0);
            const timeoutReason = ref('');
            function suspendReplay() {
                capture?.suspend(mySlot.value);
            }
            async function saveReplay() {
                if (!capture || recording.value === 'busy' || savedReplay.value) return;
                recording.value = 'busy';
                try {
                    savedReplay.value = await ArcaneReplays.save(capture.finish({
                        room:roomID, slot:mySlot.value, result:resultTitle.value,
                        version:roomInfo.value?.version || '',
                        type:adventure.value ? '冒险' :
                            gameState.value?.bot_opponent ? '单人' : isTeamMatch.value ? '2v2' : '1v1',
                    }));
                    recording.value = 'done';
                } catch {
                    recording.value = 'error';
                }
            }
            async function openPlayback() {
                connectionStatus.value = '正在读取战斗记录';
                try {
                    const replay = await ArcaneReplays.load(replayID);
                    resultDismissed.value = true;
                    ArcaneUI.useReplayArt(replay.meta.art_version);
                    mySlot.value = replay.meta.slot;
                    playback.init(replay);
                    connected.value = true;
                } catch {
                    connectionStatus.value = '无法读取战斗记录';
                    error.value = replayID.startsWith('cloud-') ? '请使用参战账号登录，并确认客户端版本支持该回放。' : '记录可能已删除，或保存在其他浏览器中。';
                }
            }
            function renderPlayback(frames, index, animate) {
                const frame = frames[index];
                const previous = animate ? gameState.value : null;
                if (!animate) {
                    window.ArcaneEffects?.clear();
                    window.ArcaneBattleAudio?.reset();
                }
                detailCard.value = hoverCard.value = pileSelection.value = null;
                const observer = mySlot.value < 0;
                if (animate) {
                    for (const evt of frame.events) {
                        window.ArcaneEffects?.event(evt,previous,mySlot.value,observer);
                        window.ArcaneBattleAudio?.event(evt,previous,mySlot.value,observer);
                    }
                }
                gameState.value = frame.state;
                if (animate) {
                    window.ArcaneEffects?.snapshot(frame.state,previous,mySlot.value,observer);
                    window.ArcaneBattleAudio?.snapshot(frame.state,previous,mySlot.value,observer);
                }
                const log = [], reveals = [];
                for (let i=index; i>=0 && log.length<180; --i) {
                    const f = frames[i];
                    for (let j=f.events.length-1; j>=0 && log.length<180; --j) {
                        const event = f.events[j];
                        const row = ArcaneBattlePresentation.publicEvent(event,logSide,{
                            coordinate:boardCoordinate, team:isTeamMatch.value, spectator:isSpectator,
                        });
                        if (row) log.push(Object.assign(row, {turn:event.data.turn_number ?? f.state.turn_number}));
                        if (i===index && row?.revealed) reveals.unshift(row);
                    }
                }
                publicEventLog.value = log;
                showSearchNotice(reveals.slice(-4));
            }
            const riverSeat = !replayMode && !!playerID?.startsWith('adv_');
            const homeURL = replayMode ? (replayID.startsWith('cloud-') ? '/replays.html' : '/replays.html?local') : riverSeat ? '/adventure.html?journey=' + encodeURIComponent(params.get('journey') || 'river') : '/';
            if (riverSeat) {
                document.body.classList.add('river-battle');
                window.ArcaneAdventure.catalog().then(book => { riverBook.value = book; }).catch(err => ArcaneUI.toast(err.message));
                watch(adventure, battle => {
                    if (!battle) return;
                    document.body.dataset.river = battle.node;
                    document.body.dataset.journey = battle.journey;
                    if (gameState.value?.phase === 'game_over') document.querySelector('.river-notes[open]')?.close();
                });
            }
            function rememberMatch() {
                if (riverSeat) return false;
                if (isSpectator || replayMode || !canConnect) return false;
                if (gameState.value?.phase === 'game_over') {
                    ArcaneBotGuide.recordLocalWin(playerName || gameState.value.you?.player_name, gameState.value, mySlot.value);
                    ArcaneMatchSessions.remove(roomID, playerID);
                    return true;
                }
                if (tutorial.value) return false;
                return ArcaneMatchSessions.save({room:roomID, player_id:playerID, resume:resumeOnly,
                    player_name:playerName || gameState.value?.you?.player_name, deck_code:deckCode});
            }
            function returnToLobby() {
                if (riverSeat) { location.href = homeURL; return; }
                if (isSpectator || !gameState.value || gameState.value.phase === 'game_over') { location.href = '/'; return; }
                if (tutorial.value) { confirmTutorialExit(); return; }
                const message = rememberMatch() ? '对局仍在继续。可在本浏览器的大厅使用原身份返回。' : '当前浏览器无法保存身份。请保留本页，离开后可能无法返回。';
                ArcaneUI.dialog('暂离对局', '<p>'+tr(message)+'</p><div class="dialog-footer"><button class="btn btn-primary" data-stay>' + tr('继续对局') + '</button><button class="btn" data-leave>' + tr('暂离到大厅') + '</button></div>', (host, close) => {
                    host.querySelector('[data-stay]').onclick = close;
                    host.querySelector('[data-stay]').focus();
                    host.querySelector('[data-leave]').onclick = () => { rememberMatch(); location.href = '/'; };
                });
            }

            if (replayMode) {
                document.body.classList.add('playback-mode');
            } else if (!canConnect) {
                error.value = '缺少参数，请从大厅进入';
                connectionStatus.value = '连接失败';
            }

            const myState = computed(() => gameState.value ? (gameState.value.you || {}) : {});
            const opponent = computed(() => gameState.value ? (gameState.value.opponent || {}) : {});
            const myHand = computed(() => myState.value.hand || []);
            const fanRack = computed(() => ArcaneBoardView.rack(rackWidth.value, fanCards.value.length, fanLayout.value, fanSpread.value));
            const fanSize = computed(() => compactDock.value
                ? ArcaneBoardView.rack(rackWidth.value, myHand.value.length, fanLayout.value, fanSpread.value).size : 7);
            const fanPageCount = computed(() => Math.max(1, Math.ceil(myHand.value.length / fanSize.value)));
            const currentFanPage = computed(() => Math.min(fanPage.value, fanPageCount.value - 1));
            const fanCards = computed(() => myHand.value.slice(currentFanPage.value * fanSize.value, (currentFanPage.value + 1) * fanSize.value));
            const skillPool = computed(() => myState.value.skill_pool || []);
            const poolSize = computed(() => compactDock.value ? ArcaneBoardView.rack(rackWidth.value, skillPool.value.length, 'pool').size
                : Math.max(1, skillPool.value.length));
            const poolPages = computed(() => Math.max(1, Math.ceil(skillPool.value.length / poolSize.value)));
            const poolCards = computed(() => skillPool.value.slice(poolPage.value * poolSize.value, (poolPage.value + 1) * poolSize.value));
            const poolRack = computed(() => ArcaneBoardView.rack(rackWidth.value, poolCards.value.length, 'pool'));
            watch(poolPages, count => { poolPage.value = Math.min(poolPage.value, count - 1); });
            watch(fanSize, (size, previous) => {
                const anchor = myHand.value.findIndex(c => c.instance_id === (locatedDefenseID.value || fanPreviewID.value));
                const index = anchor >= 0 && Math.floor(anchor / previous) === fanPage.value ? anchor : fanPage.value * previous;
                fanPage.value = Math.min(fanPageCount.value - 1, Math.floor(index / size));
            });
            watch(fanPageCount, count => { fanPage.value = Math.min(fanPage.value, count - 1); });
            function fanPosition(index) {
                const offset = index - (fanCards.value.length - 1) / 2;
                const tilt = fanLayout.value === 'flat' ? 0 : offset / Math.max(2, (fanCards.value.length - 1) / 2);
                return { '--fan-index': index, '--fan-angle': tilt * (fanRack.value.dense ? 5 : 8) + 'deg', '--fan-rise': tilt * tilt * 8 + 'px' };
            }
            const fanPreviewCard = computed(() => myHand.value.find(c => c.instance_id === fanPreviewID.value) || null);
            const showFanPreview = computed(() => workspaceMode.value === 'idle' && !!fanPreviewCard.value && !hasActiveTargeting.value && !selectedHandCard.value && !selectedSkill.value && !selectedAttacker.value);
            function previewHand(card) { fanPreviewID.value = card.instance_id; previewCard(card); }
            function changeFanPage(delta) { fanPage.value = Math.max(0, Math.min(fanPageCount.value - 1, currentFanPage.value + delta)); }
            function activateFanCard(card, event, pool = false) {
                if (!canOpenCardActions.value || replayMode || restoreWaiting.value) return;
                if (selectedMainSpell.value || selectedAttacker.value) {
                    if (!pool && selectedItemSpellScroll.value?.instance_id === card.instance_id) return clearSelection();
                    if (!pool && canBoostWith(card)) return toggleBoostSkill(card);
                    return;
                }
                if (armedAction.value && armedAction.value.id !== card.instance_id) armedAction.value = null;
                if (pool) {
                    if (canLearnSkill(card)) {
                        if (confirmCardClick(card, 'learn')) learnSkill(card);
                        return;
                    }
                    if (tutorial.value) return;
                    const cost = learnCost(card);
                    return ArcaneUI.toast(canPayCost(cost) ? '没有可替代的技能' : missingCostText(cost));
                }
                if (card.type === '技能' || (tutorial.value && !canPlayHandCard(card))) return;
                if (selectedHandCard.value?.instance_id === card.instance_id) return clearSelection();
                if (card.can_normal_counter_use && canSetCounterCard(card) && canPayCost(playCost(card))) {
                    clearSelection();
                    return showCardContextMenu(event, card, 'hand_modes');
                }
                selectHandCard(card);
            }
            async function navigateFan(event, card) {
                if (event.key === 'Escape') { fanPreviewID.value = ''; return; }
                if (!['ArrowLeft','ArrowRight','Home','End'].includes(event.key)) return;
                event.preventDefault();
                const index = myHand.value.findIndex(c => c.instance_id === card.instance_id);
                const target = event.key === 'Home' ? 0 : event.key === 'End' ? myHand.value.length - 1 : Math.max(0, Math.min(myHand.value.length - 1, index + (event.key === 'ArrowRight' ? 1 : -1)));
                fanPage.value = Math.floor(target / fanSize.value);
                const id = myHand.value[target]?.instance_id;
                await nextTick();
                if (id) document.querySelector('.hand-card[data-instance-id="' + CSS.escape(id) + '"]')?.focus();
            }

            const opponentHandCards = computed(() => {
                const revealed = opponent.value.revealed_hand || [];
                const hiddenCount = Math.min(256, Math.max(0, Number(opponent.value.hand_count || 0) - revealed.length));
                const hidden = Array.from({ length: hiddenCount }, (_, i) => ({
                    key: `hidden-${i}`,
                    name: '未知手牌',
                    hidden: true,
                }));
                return [
                    ...hidden,
                    ...revealed.map(card => ({ ...card, key: card.instance_id, hidden: false })),
                ];
            });
            function slotCount(state, field) {
                return Math.min(99, Math.max(Number(state?.[field]) || 5, 5));
            }
            function paddedSlots(cards, count) {
                const result = Array.isArray(cards) ? [...cards] : [];
                while (result.length < count) result.push(null);
                return result;
            }
            function slotStyle(count) {
                return { '--slot-columns': 5, '--slot-count': 5 };
            }
            const mySkillSlotCount = computed(() => slotCount(myState.value, 'skill_slot_capacity'));
            const myEquipmentSlotCount = computed(() => slotCount(myState.value, 'equipment_slot_capacity'));
            const opponentSkillSlotCount = computed(() => slotCount(opponent.value, 'skill_slot_capacity'));
            const opponentEquipmentSlotCount = computed(() => slotCount(opponent.value, 'equipment_slot_capacity'));
            const mySkills = computed(() => paddedSlots(myState.value.skills, mySkillSlotCount.value));
            const myEquipment = computed(() => paddedSlots(myState.value.equipment, myEquipmentSlotCount.value));
            const opponentSkills = computed(() => paddedSlots(opponent.value.skills, opponentSkillSlotCount.value));
            const ownBindings = computed(() => ArcaneBattlePresentation.boundSkillEntries(myState.value));
            const allMyBoundSkills = computed(() => ownBindings.value.map(entry => entry.card));
            const allMySkills = computed(() => [...mySkills.value.filter(Boolean), ...allMyBoundSkills.value]);
            const canOpenCardActions = computed(() => !isSpectator && connected.value && isMyTurn.value &&
                gameState.value?.phase === 'main' && !actionBusy.value && !consumeSequence.value && workspaceMode.value === 'idle');
            const canActWithDetail = computed(() => {
                const id = detailCard.value?.instance_id;
                if (!id || !canOpenCardActions.value || selectedMainSpell.value || armedAction.value || selectedHandCard.value || selectedAttacker.value || pileView.value) return false;
                return [...allMyFieldCards(), ...allMySkills.value, ...(myState.value.terrain || []).flat()]
                    .some(card => card?.instance_id === id);
            });
            const detailFieldCard = computed(() => canActWithDetail.value &&
                allMyFieldCards().find(card => card.instance_id === detailCard.value.instance_id));
            function useDetailFieldAction(action) {
                const card = detailFieldCard.value;
                if (!card || commandReason(card,action)) return;
                detailCard.value = null;
                if (action === 'consume') consumeCard(card);
                else if (action === 'attack') selectAttacker(card);
            }
            const opponentBoundSkills = computed(() => ArcaneBattlePresentation.boundSkillEntries(opponent.value).map(entry => entry.card));
            const mySkillPages = computed(() => ArcaneBattlePresentation.slotPages(mySkills.value, mySkillSlotCount.value, allMyBoundSkills.value));
            const opponentSkillPages = computed(() => ArcaneBattlePresentation.slotPages(opponentSkills.value, opponentSkillSlotCount.value, opponentBoundSkills.value));
            const myEquipmentPages = computed(() => ArcaneBattlePresentation.slotPages(myEquipment.value, myEquipmentSlotCount.value, [], '装备'));
            const opponentEquipmentPages = computed(() => ArcaneBattlePresentation.slotPages(opponent.value.equipment, opponentEquipmentSlotCount.value, [], '装备'));
            function slotSelection(pages) {
                // Remember each section's page even if the number of normal slots changes.
                const kind = ref('normal'), normal = ref(0), bound = ref(0);
                watch(pages, next => {
                    const boundPages = next.length - next[0].total;
                    normal.value = Math.min(normal.value, next[0].total - 1);
                    bound.value = Math.min(bound.value, Math.max(0, boundPages - 1));
                    if (!boundPages) kind.value = 'normal';
                });
                const page = computed(() => {
                    const index = kind.value === 'bound' ? pages.value[0].total + bound.value : normal.value;
                    return pages.value[index] || pages.value[0];
                });
                function select(target) {
                    if (target === 'normal' || target === 'bound') {
                        kind.value = target;
                        return;
                    }
                    const entry = pages.value[target];
                    if (!entry) return;
                    kind.value = entry.kind;
                    const position = entry.kind === 'bound' ? bound : normal;
                    position.value = entry.number - 1;
                }
                return [page, select];
            }
            const [mySkillPage, selectMySkillPage] = slotSelection(mySkillPages);
            const [opponentSkillPage, selectOpponentSkillPage] = slotSelection(opponentSkillPages);
            const [myEquipmentPage, selectMyEquipmentPage] = slotSelection(myEquipmentPages);
            const [opponentEquipmentPage, selectOpponentEquipmentPage] = slotSelection(opponentEquipmentPages);
            const replaceableSkills = computed(() => mySkills.value.filter(skill => skill && !skill.is_horizontal && !(skill.statuses?.['冷却'] > 0)));
            const replaceableEquipment = computed(() => {
                const card = equipmentReplaceRequest.value?.card || selectedHandCard.value;
                return replaceableEquipmentForCard(card);
            });
            const isMyTurn = computed(() => !isSpectator && gameState.value &&
                (isTeamMatch.value ? gameState.value.can_act : Number(gameState.value.current_turn) === currentPlayerSlot()));
            const drawOfferBy = computed(() => {
                const value = Number(gameState.value?.draw_offer_by ?? -1);
                return Number.isFinite(value) ? value : -1;
            });
            const incomingDrawOffer = computed(() => !isSpectator && gameState.value?.phase !== 'game_over' &&
                (isTeamMatch.value ? !myState.value.defeated && drawOfferBy.value >= 0 && !gameState.value?.you_voted_draw && drawOfferBy.value !== currentPlayerSlot()
                : drawOfferBy.value === 1 - currentPlayerSlot()));
            const outgoingDrawOffer = computed(() => !isSpectator && gameState.value?.phase !== 'game_over' && drawOfferBy.value === currentPlayerSlot());
            const canUseMatchActions = computed(() => !tutorial.value && !isSpectator && gameState.value && gameState.value.phase !== 'game_over' && !gameState.value.you?.defeated);

            function getMyTerrain(col, row) { return myState.value.terrain?.[col]?.[row] || null; }
            function getOpponentTerrain(col, row) { return opponent.value.terrain?.[col]?.[row] || null; }

            const pendingSpellView = computed(() => normalizePendingSpell(gameState.value?.pending_spell));
            const spellLineup = computed(() => ArcaneBoardChoices.spellLineup(pendingSpellView.value));
            const spellBrief = computed(() => gameState.value?.phase === 'defense_window' &&
                spellLineup.value.length > 0 && ['idle','defense'].includes(workspaceMode.value));
            const ownsDefenseWindow = computed(() => {
                const spell = pendingSpellView.value;
                return !isSpectator &&
                    gameState.value?.phase === 'defense_window' &&
                    !!spell &&
                    spell.defender_id === currentPlayerSlot();
            });
            const mayPrepareTeamDefense = computed(() => {
                const spell = pendingSpellView.value;
                return !isSpectator && isTeamMatch.value && !myState.value.defeated &&
                    gameState.value?.phase === 'defense_window' && spell?.raw.can_delegate &&
                    spell.defender_id !== currentPlayerSlot() &&
                    teamPlayer(spell.target_player)?.team === gameState.value.your_team;
            });
            const showDefenseWindow = computed(() => ownsDefenseWindow.value || teamDefensePreview.value && mayPrepareTeamDefense.value);

            function currentPlayerSlot() {
                const slot = Number(mySlot.value);
                return Number.isFinite(slot) ? slot : -1;
            }

            function normalizePendingSpell(spell) {
                if (!spell) return null;
                const attackerRaw = spell.attacker_id ?? spell.attacker ?? spell.cast_player;
                const attackerID = Number(attackerRaw);
                if (!Number.isFinite(attackerID)) return null;
                const powerRaw = spell.power ?? spell.total_power ?? spell.TotalPower ?? 0;
                const power = Number(powerRaw);
                return {
                    raw: spell,
                    attacker_id: attackerID,
                    defender_id: Number(spell.defender ?? 1 - attackerID),
                    target_player: Number(spell.target_player ?? spell.target?.owner_id ?? 1 - attackerID),
                    skill: spell.skill || null,
                    target: spell.target || null,
                    extra_targets: Array.isArray(spell.extra_targets) ? spell.extra_targets : [],
                    affected_positions: Array.isArray(spell.affected_positions) ? spell.affected_positions : [],
                    boost_skills: Array.isArray(spell.boost_skills) ? spell.boost_skills : [],
                    power_sources: Array.isArray(spell.power_sources) ? spell.power_sources : [],
                    power: Number.isFinite(power) ? power : 0,
                    attack: Number.isFinite(spell.attack) ? spell.attack : null,
                };
            }

            function pendingSpellAttackerID() {
                const spell = pendingSpellView.value;
                if (!spell) return -1;
                return spell.attacker_id;
            }

            const decisionLabels = {
                mulligan: '选择起手', review: '确认行动', draw: '回应求和', payment: '支付费用',
                devour: '选择吞噬', consume: '选择元素', skill: '替换技能', equipment: '替换装备',
                square: '选择范围', scroll_consume: '选择消耗',
            };
            // Only draw attention to input needed in the panel. Choosing a board
            // target, viewing a teammate's defense and waiting for receipts are quiet.
            const decisionCue = computed(() => {
                if (isSpectator || !connected.value || !gameState.value || gameState.value.phase === 'game_over' ||
                    actionBusy.value || consumeSequence.value || tutorial.value?.reading || tutorial.value?.waiting) return '';
                const mode = workspaceMode.value;
                if (mode === 'defense') return ownsDefenseWindow.value ? '选择防御' : '';
                if (mode === 'scroll_consume' && selectedSpellScrollConsumeId.value) return '';
                if (mode === 'pending') {
                    if (optionDecision.value && pendingAction.value.max_select === 1) return '选择一项';
                    if (fieldDecision.value) return '选择目标';
                    return pendingAction.value?.ui?.kind === 'trigger_order' ? '排列顺序' : '请做选择';
                }
                if (mode === 'idle') {
                    if (teamReactions.value.length) return '可响应';
                    if (selectedMainSpell.value && !skillNeedsTarget(selectedMainSpell.value)) return '准备施放';
                    return '';
                }
                return decisionLabels[mode] || '';
            });
            const showInspector = computed(() => workspaceMode.value === 'idle' && !spellBrief.value && !decisionCue.value && !armedAction.value && !selectedHandCard.value && !selectedItemSpellScroll.value && !selectedSkill.value && !selectedAttacker.value && !decisionError.value);
            const activePreviewCard = computed(() =>
                recentDiscardCard.value ||
                hoverCard.value ||
                selectedHandCard.value ||
                selectedSkill.value ||
                selectedAttacker.value ||
                myState.value.hero ||
                null
            );

            const teamFrontRow = ArcaneBoardView.frontRow;
            const myFrontRow = computed(() => teamFrontRow(myState.value));
            const opponentFrontRow = computed(() => teamFrontRow(opponent.value));
            const activeStatus = ArcaneBattlePresentation.activeStatus;
            function getMyUnit(col, row) { return myState.value.units?.[col]?.[row] || null; }
            function getOpponentUnit(col, row) { return opponent.value.units?.[col]?.[row] || null; }
            function myBoardOwnerID() {
                return publicOnly.value ? 0 : currentPlayerSlot();
            }
            function opponentBoardOwnerID() {
                if (isTeamMatch.value) return Number(opponent.value.player_id ?? -1);
                const ownerID = myBoardOwnerID();
                return ownerID >= 0 ? 1 - ownerID : -1;
            }
            const boardCoordinate = ArcaneBoardView.coordinate;
            function boardName(owner) {
                if (isTeamMatch.value) return teamName(owner);
                if (isSpectator) {
                    const seat = Number(owner);
                    if (owner == null || ![0, 1].includes(seat)) return '玩家';
                    const player = seat === myBoardOwnerID() ? myState.value : opponent.value;
                    return displayPlayer(player) || tr('玩家{seat}', {seat:seat+1});
                }
                return Number(owner) === myBoardOwnerID() ? '己方' : '敌方';
            }
            function displayBoard(owner) {
                return isTeamMatch.value || isSpectator ? boardName(owner) : tr(boardName(owner));
            }
            function boardSide(owner) {
                if (isTeamMatch.value) return teamPlayer(owner)?.team === (gameState.value.your_team ?? 0) ? 'own' : 'enemy';
                return Number(owner) === myBoardOwnerID() ? 'own' : 'enemy';
            }
            function boardCells(side, positions, center = null) {
                return ArcaneBoardView.cells(side, positions, center, !isTeamMatch.value);
            }
            function spellTargetPosition(target) {
                if (!target || target.type !== 'unit') return null;
                const pos = target.position || target.Position || {};
                const col = Number(pos.col ?? pos.Col);
                const row = Number(pos.row ?? pos.Row);
                return Number.isInteger(col) && Number.isInteger(row) ? { col, row } : null;
            }
            function spellTargetOwnerID(target, spell = pendingSpellView.value) {
                if (!spell) return -1;
                const ownerID = Number(target?.owner_id ?? target?.OwnerID);
                return Number.isInteger(ownerID) ? ownerID : spell.target_player;
            }
            function isPendingSpellCenter(ownerID, col, row) {
                const spell = pendingSpellView.value;
                if (!spell || ownerID < 0) return false;
                return [spell.target, ...spell.extra_targets].some(target => {
                    const pos = spellTargetPosition(target);
                    return pos && spellTargetOwnerID(target, spell) === ownerID && pos.col === col && pos.row === row;
                });
            }
            function isPendingSpellAffected(ownerID, col, row) {
                const spell = pendingSpellView.value;
                if (!spell || ownerID < 0) return false;
                return spell.affected_positions.some(pos =>
                    Number(pos?.owner_id) === ownerID && Number(pos?.col) === col && Number(pos?.row) === row
                );
            }
            const pendingSpellAreas = computed(() => {
                const affected = pendingSpellView.value?.affected_positions || [];
                if (affected.length < 2) return [];
                const boards = isTeamMatch.value ? teamBoards.value.map(board => ({
                    owner: board.player_id, side: board.team === (gameState.value.your_team ?? 0) ? 'own' : 'enemy',
                    label: board.player_name,
                })) : [
                    { owner: myBoardOwnerID(), side: 'own', label: '己方' },
                    { owner: opponentBoardOwnerID(), side: 'enemy', label: '对方' },
                ];
                const areas = [];
                for (const board of boards) {
                    const positions = affected.filter(pos => Number(pos?.owner_id) === board.owner)
                        .map(pos => ({ col: Number(pos.col), row: Number(pos.row) }));
                    if (positions.length === 0) continue;
                    const cells = boardCells(board.side, positions).map(cell => ({
                        ...cell, center: isPendingSpellCenter(board.owner, cell.col, cell.row),
                    }));
                    const coordinates = positions.map(({ col, row }) => boardCoordinate(col, row));
                    areas.push({
                        ...board, cells, count: positions.length, hasCenter: cells.some(cell => cell.center),
                        accessibleLabel: tr('{board}受击范围 {squares}', {board:isTeamMatch.value ? board.label : tr(board.label), squares:listNames(coordinates)}),
                    });
                }
                return areas;
            });
            function pendingSpellTargetOwnerState(target) {
                const spell = pendingSpellView.value;
                if (!spell) return myState.value;
                if (isTeamMatch.value) return teamPlayer(spellTargetOwnerID(target, spell)) || {};
                return spellTargetOwnerID(target, spell) === myBoardOwnerID() ? myState.value : opponent.value;
            }
            function cardAtSpellTarget(target) {
                if (!target || target.type !== 'unit') return null;
                const pos = target.position || target.Position || {};
                const col = Number(pos.col ?? pos.Col);
                const row = Number(pos.row ?? pos.Row);
                if (!Number.isFinite(col) || !Number.isFinite(row)) return null;
                const board = pendingSpellTargetOwnerState(target);
                const terrain = board.terrain?.[col]?.[row];
                return board.units?.[col]?.[row] || (terrain?.can_be_destroyed ? terrain : null);
            }
            function spellTargetLabel(target) {
                if (!target || target.type === 'none') return '无目标';
                if (target.type !== 'unit') return tr(target.type || '未知目标');
                const pos = target.position || target.Position || {};
                const col = Number(pos.col ?? pos.Col);
                const row = Number(pos.row ?? pos.Row);
                const card = cardAtSpellTarget(target);
                const coord = Number.isFinite(col) && Number.isFinite(row) ? boardCoordinate(col, row) : '未知位置';
                const board = isTeamMatch.value ? `${teamName(spellTargetOwnerID(target))} · ` : '';
                return board + tr('{name}（{coord}）',{name:card ? cardTitle(card) : tr('落点'), coord});
            }
            function pendingSpellTargetLabel() {
                const spell = pendingSpellView.value;
                const area = spell?.target?.area || spell?.skill?.spell_area;
                if (area === 'front_row') {
                    const row = spell.affected_positions[0]?.row;
                    const board = isTeamMatch.value ? teamName(spell.target_player) + ' · ' : '';
                    return board + (Number.isInteger(row) ? tr('前排（第{row}排）', {row:row + 1}) : '前排');
                }
                return spellTargetLabel(spell?.target);
            }
            function pendingSpellExtraTargetLabels() {
                return (pendingSpellView.value?.extra_targets || []).map(spellTargetLabel);
            }
            function pendingSpellSources() {
                const spell = pendingSpellView.value;
                if (!spell) return [];
                const fullCards = [spell.skill, ...spell.boost_skills].filter(Boolean);
                if (spell.power_sources.length) {
                    return spell.power_sources.map((source, idx) => {
                        const card = fullCards.find(c => c.instance_id === source.instance_id) || null;
                        return {
                            key: `${source.instance_id || 'source'}-${idx}`,
                            name: source.card_name || card?.name || '未知来源',
                            power: Number(source.power || 0),
                            is_main: !!source.is_main,
                            card,
                        };
                    });
                }
                return fullCards.map((card, idx) => ({
                    key: `${card.instance_id || 'card'}-${idx}`,
                    name: card.name,
                    power: Math.max(Number(card.power || 0), 0),
                    is_main: idx === 0,
                    card,
                }));
            }
            function allMyFieldCards() {
                const cards = [];
                const hero = myState.value.hero;
                if (hero) cards.push(hero);
                for (let col = 0; col < 3; col++) {
                    for (let row = 0; row < 3; row++) {
                        const unit = getMyUnit(col, row);
                        if (unit && unit.instance_id !== hero?.instance_id) cards.push(unit);
                    }
                }
                for (const equipment of myEquipment.value) {
                    if (equipment) cards.push(equipment);
                }
                return cards;
            }
            function hasLightWildcardPayment() {
                return !!myState.value.light_wildcard;
            }
            function showCardDetail(card) {
                if (!card || card.is_hidden || card.hidden) return;
                if (replayMode) playback.stop();
                const current = findVisibleCard(card.instance_id);
                const visible = !card.copy_source && card.number === current?.number ? current : card;
                previewCard(visible);
                detailCard.value = visible;
            }
            function previewCard(card) {
                if (card && !card.is_hidden && !card.hidden) {
                    recentDiscardCard.value = null;
                    hoverCard.value = card;
                }
            }

            function calculatePayment(cost) {
                const quote = ArcanePayments.context(myState.value.elements || {}, calculatePaymentWithAvailable, Number(myState.value.strict_arcane || 0));
                return quote.solve(quote.available, cost);
            }

            function calculatePaymentWithAvailable(availableSource, cost, lightWildcard = hasLightWildcardPayment(), lightCostWildcard = !!myState.value.light_cost_wildcard) {
                return ArcanePayments.allocate(availableSource, cost, lightWildcard, lightCostWildcard).payment;
            }

            function totalCost(cost) {
                if (Array.isArray(cost)) return totalCost(cost[0]);
                return Object.values(cost || {}).reduce((sum, value) => sum + (typeof value === 'number' ? value : 0), 0);
            }

            function isFireCompanion(card) {
                return !!card && card.type === '伙伴' && card.category === '火';
            }

            function cardLoadValue(card) {
                return totalCost(card?.elements_gain || {});
            }

            function myUnitCards() {
                const units = [];
                if (!myState.value?.units) return units;
                for (let col = 0; col < 3; col++) {
                    for (let row = 0; row < 3; row++) {
                        const unit = getMyUnit(col, row);
                        if (unit) units.push(unit);
                    }
                }
                return units;
            }

            function isExactPaymentForCost(payment, cost, solve = calculatePaymentWithAvailable) {
                const spent = solve(payment, cost);
                if (!spent) return false;
                for (const elem of ELEMENT_ORDER) {
                    if (Number(spent[elem] || 0) !== Number(payment[elem] || 0)) return false;
                }
                return true;
            }

            function canPayCost(cost) {
                return calculatePayment(cost) !== null;
            }

            function missingCostParts(cost) {
                if (!cost) return [];
                const reduced = {...cost, 无:Math.max(0,(cost.无 || 0) - (myState.value.strict_arcane || 0))};
                const {missing} = ArcanePayments.allocate(myState.value.elements, reduced, hasLightWildcardPayment(), myState.value.light_cost_wildcard);
                return ELEMENT_ORDER.filter(elem => missing[elem] > 0).map(elem => elemFull(elem) + missing[elem]);
            }

            function missingCostText(cost) {
                if (!cost || !Object.keys(cost).length) return tr('免费');
                if (canPayCost(cost)) return tr('可支付');
                if (Array.isArray(cost) || cost.required || cost.sameElement) return tr('需要') + costLabel(cost);
                const missing = missingCostParts(cost);
                return missing.length ? tr('缺{cost}', {cost:missing.join(' ')}) : tr('元素不足');
            }

            function cardAvailabilityText(card) {
                if (!card) return '';
                if (isArmed(card)) return armedAction.value.label;
                const role = tr(spellRole(card));
                if (role) return role;
                if (canSetCounterCard(card)) return '可盖放';
                if (!hasCost(card)) return '';
                const cost = playCost(card);
                return canPayCost(cost) ? '可用' : missingCostText(cost);
            }

            function clearSelection() {
                armedAction.value = null;
                squareAreaRequest.value = null;
                fanPreviewID.value = '';
                rainbowMarkers.value = {};
                selectedHandCard.value = null;
                selectedAttacker.value = null;
                selectedSkill.value = null;
                selectedItemSpellScroll.value = null;
                selectedSpellScrollConsumeId.value = '';
                selectedSpellScrollSupportId.value = '';
                selectedSpellPowerConsumeId.value = '';
                selectedBoostSkills.value = [];
                pendingExtraTargetCast.value = null;
                hoveredSpellCell.value = null;
                spellAreaChoice.value = '';
            }

            function statusEntries(card, limit = 4) {
                return ArcaneBattlePresentation.statuses(card, limit === 0, limit);
            }

            function effectLabels(card) {
                if (!card) return [];
                return [...new Set([
                    ...(card.effect_categories || []),
                    ...(card.effect_optionality || []),
                ].filter(Boolean))];
            }

            function groupedCards(cards) {
                const groups = new Map();
                for (const raw of cards || []) {
                    if (!raw) continue;
                    const key = raw.number || raw.instance_id || raw.name;
                    const current = groups.get(key);
                    if (current) {
                        current.count += Number(raw.count || 1);
                    } else {
                        groups.set(key, { ...raw, count: Number(raw.count || 1) });
                    }
                }
                return [...groups.values()].sort((a, b) => String(a.number || a.name).localeCompare(String(b.number || b.name)));
            }

            // Keep a seat reference instead of a copy of a pile. The other three
            // players can change its contents while this viewer stays open.
            function visiblePile(owner, zone) {
                if (zone !== 'deck' && zone !== 'graveyard') return null;
                const own = owner === 'me' || (isTeamMatch.value && owner === mySlot.value);
                if (zone === 'deck' && (isSpectator || !own)) return null;
                const player = own ? myState.value : isTeamMatch.value ? teamPlayer(owner) : opponent.value;
                if (!player) return null;
                return {
                    zone, ownerName: displayPlayer(player) || tr(own ? '己方' : '对方'),
                    title: zone === 'deck' ? tr('剩余卡组 ({n})', {n:player.deck_count || 0}) : tr('弃牌堆 ({n})', {n:player.graveyard?.length || 0}),
                    cards: groupedCards(zone === 'deck' ? player.deck_summary : player.graveyard),
                };
            }
            const pileView = computed(() => {
                const current = pileSelection.value;
                return current ? visiblePile(current.owner, current.zone) : null;
            });
            let pileAnchor;
            function openPileView(owner, zone) {
                if (replayMode) playback.stop();
                pileAnchor = document.activeElement;
                pileSelection.value = {owner, zone};
                nextTick(() => document.querySelector('.pile-modal .close-btn')?.focus({preventScroll:true}));
            }

            function closePileView() {
                pileSelection.value = null;
                pileAnchor?.focus?.({preventScroll:true});
                pileAnchor = null;
            }

            const paymentRequest = ref(null);
            const paymentSelection = ref({});
            const consumeGainRequest = ref(null);
            const consumeGainSelection = ref({});
            const devourRequest = ref(null);
            const devourSelection = ref([]);
            const pendingSummonDevour = ref({});

            function sendPaidAction(action, data, cost, title, afterSend, prepared = null) {
                const quote = prepared || ArcanePayments.context(myState.value.elements || {}, calculatePaymentWithAvailable, Number(myState.value.strict_arcane || 0));
                const choice = ArcanePayments.analyze(quote.available, cost, quote.solve);
                if (choice.kind === 'unique') {
                    const payload = totalCost(cost) > 0 ? { ...data, payment: choice.payment } : data;
                    const confirmAbility = action === 'use_ability';
                    return sendAction(action, payload, { onSuccess: afterSend }, !confirmAbility);
                }
                paymentSelection.value = {};
                paymentRequest.value = { action, data, cost, title, afterSend, available: quote.available, solve: quote.solve };
            }
            function paymentAvailable() { return paymentRequest.value?.available || myState.value.elements || {}; }
            function removePayment(elem) { paymentSelection.value = { ...paymentSelection.value, [elem]: Math.max(0, (paymentSelection.value[elem] || 0) - 1) }; }

            const discountPayments = computed(() => {
                const req = paymentRequest.value;
                if (!req || tutorial.value) return [];
                const costs = Array.isArray(req.cost) ? req.cost : [req.cost];
                const single = costs.some(option => option?.sameElement);
                if (!single && costs.length < 2) return [];
                return costs.flatMap(ArcanePayments.paymentOptions).map(option => ({
                    label: costLabel(option), cost: option,
                    payment: req.solve(req.available, option),
                    selected: isExactPaymentForCost(paymentSelection.value, option, req.solve),
                })).filter(option => !single || option.payment);
            });

            function paymentElements() {
                return ELEMENT_ORDER.filter(elem => Number(paymentAvailable()[elem] || 0) > 0);
            }

            function selectedPaymentTotal() {
                return Object.values(paymentSelection.value).reduce((sum, value) => sum + Number(value || 0), 0);
            }

            function canAddPayment(elem) {
                if (tutorial.value && !tutorial.value.alternative && Number(paymentSelection.value[elem] || 0) >= Number(tutorial.value.allowed?.data?.payment?.[elem] || 0)) return false;
                if (!paymentRequest.value) return false;
                if (selectedPaymentTotal() >= totalCost(paymentRequest.value.cost)) return false;
                return Number(paymentSelection.value[elem] || 0) < Number(paymentAvailable()[elem] || 0);
            }

            function addPayment(elem) {
                if (!canAddPayment(elem)) return;
                paymentSelection.value = {
                    ...paymentSelection.value,
                    [elem]: Number(paymentSelection.value[elem] || 0) + 1,
                };
            }

            function isPaymentSelectionValid() {
                if (!paymentRequest.value) return false;
                if (selectedPaymentTotal() !== totalCost(paymentRequest.value.cost)) return false;
                return isExactPaymentForCost(paymentSelection.value, paymentRequest.value.cost, paymentRequest.value.solve);
            }

            function paymentRemainingText() {
                if (!paymentRequest.value) return '';
                if (isPaymentSelectionValid()) return '费用已凑齐';
                const need = totalCost(paymentRequest.value.cost) - selectedPaymentTotal();
                if (need > 0) return tr('还差 {need} 点元素', {need});
                return '元素种类不符，请调整';
            }

            function confirmPayment() {
                if (!isPaymentSelectionValid()) return;
                const req = paymentRequest.value;
                sendAction(req.action, { ...req.data, payment: { ...paymentSelection.value } }, {
                    onSuccess: () => {
                        if (req.afterSend) req.afterSend();
                        paymentRequest.value = null;
                        paymentSelection.value = {};
                    },
                }, true);
            }

            function cancelPayment() {
                paymentRequest.value = null;
                paymentSelection.value = {};
            }

            function positiveLoadEntries(card) {
                return Object.entries(card?.elements_gain || {})
                    .map(([elem, amount]) => [elem, Number(amount) || 0])
                    .filter(([, amount]) => amount > 0);
            }

            function totalPositiveLoad(card) {
                return positiveLoadEntries(card).reduce((sum, [, amount]) => sum + amount, 0);
            }

            function isFirstTurnHeroConsumeChoice(unit) {
                return !!unit && gameState.value?.hero_consume_limited &&
                    unit.instance_id === myState.value?.hero?.instance_id &&
                    positiveLoadEntries(unit).length > 1;
            }

            function openConsumeGainChoice(unit) {
                const available = {};
                positiveLoadEntries(unit).forEach(([elem, amount]) => {
                    available[elem] = amount;
                });
                consumeGainSelection.value = {};
                consumeGainRequest.value = {
                    card: unit,
                    available,
                    limit: Math.ceil(totalPositiveLoad(unit) / 2),
                };
            }

            function consumeGainElements() {
                return ELEMENT_ORDER.filter(elem => Number(consumeGainRequest.value?.available?.[elem] || 0) > 0);
            }

            function selectedConsumeGainTotal() {
                return Object.values(consumeGainSelection.value || {}).reduce((sum, amount) => sum + (Number(amount) || 0), 0);
            }

            function canAddConsumeGain(elem) {
                if (!consumeGainRequest.value) return false;
                if (selectedConsumeGainTotal() >= consumeGainRequest.value.limit) return false;
                return Number(consumeGainSelection.value[elem] || 0) < Number(consumeGainRequest.value.available?.[elem] || 0);
            }

            function addConsumeGain(elem) {
                if (!canAddConsumeGain(elem)) return;
                consumeGainSelection.value = {
                    ...consumeGainSelection.value,
                    [elem]: Number(consumeGainSelection.value[elem] || 0) + 1,
                };
            }

            function isConsumeGainValid() {
                const req = consumeGainRequest.value;
                if (!req) return false;
                if (selectedConsumeGainTotal() !== req.limit) return false;
                return Object.entries(consumeGainSelection.value || {}).every(([elem, amount]) => {
                    const selected = Number(amount) || 0;
                    return selected >= 0 && selected <= Number(req.available?.[elem] || 0);
                });
            }

            function consumeGainRemainingText() {
                if (!consumeGainRequest.value) return '';
                if (isConsumeGainValid()) return '已选好元素';
                const need = consumeGainRequest.value.limit - selectedConsumeGainTotal();
                if (need > 0) return tr('还差 {need} 点元素', {need});
                return '所选元素超过可用负载';
            }

            function confirmConsumeGain() {
                if (!isConsumeGainValid()) return;
                const req = consumeGainRequest.value;
                sendAction('consume', {
                    instance_id: req.card.instance_id,
                    gain: { ...consumeGainSelection.value },
                });
                consumeGainRequest.value = null;
                consumeGainSelection.value = {};
            }

            function cancelConsumeGain() {
                consumeGainRequest.value = null;
                consumeGainSelection.value = {};
            }

            // Context menu for cards
            const contextMenu = ref({ show: false, x: 0, y: 0, card: null, source: '' });

            const menuItems = computed(() => {
                const {card, source} = contextMenu.value;
                if (source !== 'hand_modes' || !canOpenCardActions.value || !card?.can_normal_counter_use || !canPlayHandCard(card)) return [];
                const items = [];
                if (canPayCost(playCost(card))) items.push({id:'normal', label:'立即使用', cost:playCost(card)});
                if (canSetCounterCard(card)) items.push({id:'set', label:'免费盖放'});
                return items;
            });
            let menuAnchor = null;
            async function showCardContextMenu(event, card, source) {
                if (!card || card.is_hidden || card.hidden || replayMode) return;
                previewCard(card);
                menuAnchor = event?.currentTarget || document.activeElement;
                const rect = menuAnchor?.getBoundingClientRect?.();
                const x = event?.clientX || rect?.right || 20, y = event?.clientY || rect?.top || 20;
                contextMenu.value = {show:true, x:Math.min(x+8,innerWidth-230), y:Math.max(8,y-180), card, source};
                await nextTick();
                const menu = document.querySelector('.context-menu');
                if (!menu) return;
                const bounds=menu.getBoundingClientRect();
                contextMenu.value.x=Math.max(8,Math.min(x+8,innerWidth-bounds.width-8));
                contextMenu.value.y=Math.max(8,Math.min(y-bounds.height-8,innerHeight-bounds.height-8));
                menu.querySelector('button')?.focus({preventScroll:true});
            }
            function menuKeydown(event) {
                if (event.key === 'Escape') { event.preventDefault(); hideContextMenu(); menuAnchor?.focus?.({preventScroll:true}); return; }
                if (!['ArrowDown','ArrowUp','Home','End','Tab'].includes(event.key)) return;
                event.preventDefault();
                const buttons=[...event.currentTarget.querySelectorAll('button')], index=buttons.indexOf(document.activeElement);
                const n=event.key==='Home'?0:event.key==='End'?buttons.length-1:(index+(event.key==='ArrowUp'||event.shiftKey?-1:1)+buttons.length)%buttons.length;
                buttons[n]?.focus();
            }
            function previewMetadata(card) {
                if (!card || card.is_hidden || card.hidden) return [];
                const labels=statusEntries(card,0).map(s=>s.label);
                const board = isTeamMatch.value && teamPlayer(card.owner);
                const front = board ? teamFrontRow(board) : card.owner === myBoardOwnerID() ? myFrontRow.value : opponentFrontRow.value;
                if (card.position && !card.is_terrain && !card.can_be_destroyed && card.position.row === front) labels.push('前排');
                if (card.can_be_destroyed && !card.statuses?.['可摧毁']) labels.push('可摧毁');
                if (card.is_defense_only) labels.push('仅防御');
                if (card.is_sorcery) labels.push('咒术');
                if (card.is_set_counter) labels.push('己方盖放牌');
                return labels;
            }

            function inspectDefenseCard(event) {
                const cardEl = event.target.closest('[data-instance-id]');
                if (!cardEl || !event.currentTarget.contains(cardEl)) return;
                const card = defenseCardById(cardEl.dataset.instanceId || '');
                if (!card) return;
                showCardDetail(card);
            }

            function hideContextMenu() {
                contextMenu.value.show = false;
            }

            function contextMenuAction(action) {
                if (!menuItems.value.some(item => item.id === action)) return;
                const {card} = contextMenu.value;
                hideContextMenu();
                selectHandCard(card, action);
            }

            let nextRequestID = 1;

            // Explicit simple controls finalize immediately; target-based and destructive actions retain one review.
            // All writes still pass through the same revision/in-flight gate in commitDraft.
            function sendAction(action, data = {}, callbacks = null, finalize = ['consume','mulligan','resolve_action','no_defend','end_turn','use_ability','learn_skill'].includes(action) && !(action === 'use_ability' && data.ability_type === 'ultimate')) {
                if (!tutorialAllows(action)) { decisionError.value = '请按当前教学提示完成指定操作。'; return false; }
                if (isSpectator || restoreWaiting.value || actionBusy.value || actionDraft.value) return false;
                if (isTeamMatch.value && ['defend','no_defend','delegate_defense','react_spell'].includes(action)) {
                    data = {...data, window_id: pendingSpellView.value?.raw.window_id};
                }
                actionDraft.value = { action, data: JSON.parse(JSON.stringify(data)), callbacks, revision: gameState.value?.revision };
                decisionError.value = '';
                if (finalize) commitDraft();
                return true;
            }

            function sendClientLog(level, message, data = {}) {
                if (!ws || ws.readyState !== WebSocket.OPEN) return;
                ws.send(JSON.stringify({
                    action: 'client_log',
                    data: {
                        level,
                        message,
                        client_build: CLIENT_BUILD,
                        url: location.pathname,
                        user_agent: navigator.userAgent,
                        ...data
                    }
                }));
            }

            function mulligan(keep) {
                sendAction('mulligan', { keep });

            }

            function surrender() {
                if (!canUseMatchActions.value) return;

                sendAction('surrender', {});
            }
            function voteTeamSurrender() {
                if (canUseMatchActions.value && !myState.value.defeated) sendAction('surrender_team', {});
            }

            function offerDraw() {
                if (!canUseMatchActions.value || outgoingDrawOffer.value) return;
                sendAction('offer_draw', {});
            }

            function respondDrawOffer(accept) {
                if (!incomingDrawOffer.value) return;
                sendAction('respond_draw_offer', { accept: !!accept });
            }

            function isConsumable(card) {
                if (!card || card.type !== '道具') return false;
                return !!card.is_consumable;
            }
            function isSpellScrollItem(card) {
                return !!card && card.type === '道具' && !!card.is_consumable &&
                    !!card.is_spell_scroll;
            }
            function isEquippableItem(card) {
                return !!card && card.type === '道具' && card.is_equipment !== false && !card.is_terrain && !isConsumable(card);
            }
            function hasEmptyEquipmentSlot() {
                return myEquipment.value.some(equipment => !equipment);
            }
            function equipmentSubtype(card) { return card?.equipment_subtype || ''; }

            function replaceableEquipmentForCard(card) {
                if (Array.isArray(card?.equipment_replacement_ids)) return myEquipment.value.filter(equipment => equipment && card.equipment_replacement_ids.includes(equipment.instance_id));
                if (!card) return myEquipment.value.filter(equipment => equipment && !equipment.is_horizontal && !(equipment.statuses?.['冷却'] > 0));
                const subtype = equipmentSubtype(card);
                return myEquipment.value.filter(equipment => {
                    if (!equipment || equipment.is_horizontal || equipment.statuses?.['冷却'] > 0) return false;
                    return !subtype || equipmentSubtype(equipment) === subtype;
                });
            }
            function sameSubtypeEquipment(card) {
                const subtype = equipmentSubtype(card);
                if (!subtype) return [];
                return myEquipment.value.filter(equipment => equipment && equipmentSubtype(equipment) === subtype);
            }
            function canSetCounterCard(card) {
                return !!card?.is_counter_trap && isMyTurn.value && gameState.value.phase === 'main' &&
                    (card.can_place_without_replacement || replaceableEquipmentForCard(card).length > 0);
            }
            function setCounterCard(card) {
                if (!canSetCounterCard(card)) return;
                selectedHandCard.value = null;
                if (!card.can_place_without_replacement) {
                    equipmentReplaceRequest.value = {card, replaceId:''};
                    return;
                }
                sendEquipCard(card, '');
            }
            function canEquipCard(card) {
                if (!tutorialAllows('equip', card)) return false;
                if (!isEquippableItem(card) || !isMyTurn.value || gameState.value.phase !== 'main') return false;
                if (!canPayCost(playCost(card))) return false;
                if (card.can_place_without_replacement !== undefined) return card.can_place_without_replacement || replaceableEquipmentForCard(card).length > 0;
                const sameSubtype = sameSubtypeEquipment(card);
                if (sameSubtype.length > 0) {
                    return sameSubtype.some(equipment => !equipment.is_horizontal);
                }
                return hasEmptyEquipmentSlot() || replaceableEquipmentForCard(card).length > 0;
            }
            function equipCard(card) {
                if (!canEquipCard(card)) {
                    addLog('{card} 无法装备', {card:logCard(card)});
                    return;
                }
                selectedHandCard.value = null;
                if (card.can_place_without_replacement === false || (card.can_place_without_replacement === undefined && (sameSubtypeEquipment(card).length > 0 || !hasEmptyEquipmentSlot()))) {
                    equipmentReplaceRequest.value = { card, replaceId: '' };
                    return;
                }
                sendEquipCard(card, '');
            }
            function sendEquipCard(card, replaceId) {
                const data = { instance_id: card.instance_id, replace_id: replaceId || '' };
                if (card.can_normal_counter_use) data.set_counter = true;
                const title = (card.is_counter_trap ? '盖放' : '装备') + ' ' + card.name;
                sendPaidAction(card.is_counter_trap ? 'use_item' : 'equip', data, card.is_counter_trap ? {} : playCost(card), title, () => {
                    addLog(replaceId ? '{action} {card}，替换旧装备' : '{action} {card}', {
                        action:() => tr(card.is_counter_trap ? '盖放' : '装备'), card:logCard(card),
                    });
                    equipmentReplaceRequest.value = null;
                });
            }
            function confirmEquipmentReplacement() {
                if (!equipmentReplaceRequest.value?.card || !equipmentReplaceRequest.value.replaceId) return;
                sendEquipCard(equipmentReplaceRequest.value.card, equipmentReplaceRequest.value.replaceId);
            }

            // A highlighted counter can also be placed by clicking its destination.
            const armedCounter = computed(() => armedAction.value?.kind === 'set'
                ? myHand.value.find(card => card.instance_id === armedAction.value.id) : null);
            const equipmentTarget = computed(() => canOpenCardActions.value &&
                (isEquippableItem(selectedHandCard.value) || canSetCounterCard(armedCounter.value)));
            function placeSelectedEquipment(event, owner) {
                if (owner !== mySlot.value || !equipmentTarget.value || event.target.closest('.slot-pager, [data-inspect]')) return;
                event.preventDefault();
                event.stopPropagation();
                const card = armedCounter.value || selectedHandCard.value;
                if (armedCounter.value) {
                    clearSelection();
                    setCounterCard(card);
                } else equipCard(card);
                suggestReplacement(event.target, false);
            }

            function selectHandCard(card, mode = '') {
                if (!canOpenCardActions.value || replayMode || restoreWaiting.value) return;
                if (!canPlayHandCard(card)) return ArcaneUI.toast(handCardUnavailableText(card));
                const set = card.is_counter_trap && mode !== 'normal' && canSetCounterCard(card);
                if (mode === 'set' && !set) return;
                // A mode menu selection is itself the second click. A targeted
                // scroll already has its own cancellable attack/boost selection.
                const prepareScroll = canPrepareHandScroll(card);
                if (!mode && (set || (isConsumable(card) && !prepareScroll))) {
                    if (!confirmCardClick(card, set ? 'set' : 'use')) {
                        if (set && isTeamMatch.value) teamSelectedSeat.value = mySlot.value;
                        return;
                    }
                }
                clearSelection();
                pendingSummonDevour.value = {};
                if (set) return setCounterCard(card);
                if (prepareScroll) {
                    selectedItemSpellScroll.value = card;
                    return;
                }
                if (isConsumable(card)) {
                    const data = {instance_id:card.instance_id};
                    if (card.can_normal_counter_use) data.normal_use = true;
                    const title = '使用 ' + card.name;
                    return sendPaidAction('use_item', data, playCost(card), title, () => addLog('使用 {card}', {card:logCard(card)}));
                }
                selectedHandCard.value = card;
                if (isTeamMatch.value) teamSelectedSeat.value = mySlot.value;
                if (summonDevourRequirement(card)) beginSummonDevour(card);
            }

            function canPrepareHandScroll(card) {
                return isSpellScrollItem(card) && !card.copies_spell && (card.needs_target || card.can_be_boosted);
            }

            function isHandCompanionCard(card) {
                return !!card && !!card.is_companion;
            }

            function canSummonAt(col, row, card = selectedHandCard.value) {
                if (!tutorialAllows('summon', card)) return false;
                if (tutorial.value && !tutorial.value.summon_ids) {
                    const cell = tutorial.value.allowed?.data;
                    if (col !== cell?.col || row !== cell?.row) return false;
                }
                if (!isHandCompanionCard(card)) return false;
                const unit = getMyUnit(col, row);
                if (!unit) return true;
                return selectedHandCard.value?.instance_id === card.instance_id &&
                    pendingSummonDevour.value[card.instance_id]?.includes(unit.instance_id);
            }

            // Narrow screens show the rack and battlefield on separate pages.
            // Keep scrolling and the ordinary tap menu there.
            function dragAction(card, pool = false) {
                if (!compactDock.value || replayMode || !connected.value || restoreWaiting.value ||
                    actionBusy.value || consumeSequence.value || workspaceMode.value !== 'idle' ||
                    pendingExtraTargetCast.value || !isMyTurn.value || gameState.value.phase !== 'main') return;
                // Picking a card up and paying for it are separate. Show the
                // reason at the pointer even when a slot or element is missing.
                if (tutorial.value && !(pool ? canLearnSkill(card) : canPlayHandCard(card))) return;
                if (pool) return 'learn';
                if (isHandCompanionCard(card)) return 'summon';
                if (card.is_counter_trap) return 'set';
                if (isEquippableItem(card)) return 'equip';
            }
            function dragAttrs(card, pool = false) {
                const action = dragAction(card, pool);
                if (!action) return {};
                const title = pool ? '选中后再点学习，或拖到己方技能区' :
                    action === 'summon' ? '点击选择位置，或拖到己方空位' :
                    action === 'set' && card.can_normal_counter_use ? '点击选择用法，或拖到己方装备区盖放' :
                    action === 'set' ? '选中后再点盖放，或拖到己方装备区' :
                    '点击后选择装备区，或直接拖到装备区';
                return {'data-drag-action':action, title:tr(title)};
            }
            function startCardDrag(event, card, pool = false) {
                const action = dragAction(card, pool);
                if (!action) return;
                const revision = gameState.value.revision;
                const valid = () => gameState.value?.revision === revision && dragAction(card, pool) === action;
                const allowed = zone => action !== 'summon' || canSummonAt(+zone.dataset.col, +zone.dataset.row, card);
                const playable = pool ? canLearnSkill(card) : canPlayHandCard(card) && (action !== 'set' || canSetCounterCard(card));
                const cost = pool ? learnCost(card) : playCost(card);
                let blocked = '', blockedText;
                if (!playable) {
                    if (!pool && card.unavailable_reason) blocked = card.unavailable_reason;
                    else if (action !== 'set' && !canPayCost(cost)) {
                        blockedText = () => missingCostText(cost);
                        blocked = blockedText();
                    }
                    else blocked = pool ? '没有可替代的技能' : '没有可替换的装备';
                }
                const replacing = pool ? !mySkills.value.some(skill => !skill) :
                    card.can_place_without_replacement === false;
                const replacements = replacing && playable ?
                    (pool ? replaceableSkills.value : replaceableEquipmentForCard(card)).map(c => c.instance_id) : [];
                ArcaneBoardDrag.start(event, {action, name:card.name, number:card.number, valid, allowed, blocked, blockedText, replacements}, node => {
                    if (blocked) return ArcaneUI.toast(`${cardTitle(card)} · ${blockedText ? blockedText() : tr(blocked)}`);
                    hideContextMenu();
                    // A cancelled play must not silently reuse its old sacrifices.
                    if (selectedHandCard.value?.instance_id !== card.instance_id) pendingSummonDevour.value = {};
                    clearSelection();
                    if (action === 'summon') {
                        const cell = node.closest('.unit-cell');
                        summonCard(card, +cell.dataset.col, +cell.dataset.row);
                        return;
                    }
                    // Slots are assigned by the engine. If replacement is
                    // required, suggest the hovered card but never retire it
                    // without the player's usual confirmation.
                    if (action === 'learn') learnSkill(card);
                    else if (action === 'set') setCounterCard(card);
                    else equipCard(card);
                    suggestReplacement(node, pool);
                });
            }
            function suggestReplacement(node, pool) {
                const request = pool ? skillReplaceRequest.value : equipmentReplaceRequest.value;
                const id = node.closest('.slot[data-slot-index]')?.dataset.instanceId;
                if (request && id && (pool ? replaceableSkills : replaceableEquipment).value.some(c => c.instance_id === id)) {
                    request.replaceId = id;
                }
            }

            function canUseMyCell(col, row) {
                if (!selectedHandCard.value) return false;
                if (isHandCompanionCard(selectedHandCard.value)) return canSummonAt(col, row);
                if (selectedHandCard.value.is_terrain) return !getMyTerrain(col, row);
                if (selectedHandCard.value.type === '伙伴') return !getMyUnit(col, row);
                return false;
            }

            function handleCellClick(ownerSlot, col, row) {
                if (isTeamMatch.value && ownerSlot !== currentPlayerSlot()) {
                    const board = teamPlayer(ownerSlot);
                    if (!board || !teamCellIsTarget(board, col, row)) return;
                    if (selectedAttacker.value) attackTarget(col, row, ownerSlot);
                    else if (selectedItemSpellScroll.value) useSpellScrollAt(col, row, ownerSlot);
                    else if (selectedSkill.value) castSpellAt(col, row, ownerSlot);
                    return;
                }
                if (ownerSlot === mySlot.value && isHandCompanionCard(selectedHandCard.value)) {
                    if (canSummonAt(col, row)) summonCard(selectedHandCard.value, col, row);
                    return;
                }
                if (ownerSlot === mySlot.value && selectedHandCard.value && selectedHandCard.value.is_terrain) {
                    if (!getMyTerrain(col, row)) { placeTerrainCard(selectedHandCard.value, col, row); return; }
                }
                if (ownerSlot === mySlot.value && selectedHandCard.value && selectedHandCard.value.type === '伙伴') {
                    if (!getMyUnit(col, row)) { summonCard(selectedHandCard.value, col, row); return; }
                }
                if (ownerSlot === mySlot.value && selectedItemSpellScroll.value?.preparation === 'companion_support' && canSupportOracleGlory(getMyUnit(col, row))) {
                    selectedSpellScrollSupportId.value = getMyUnit(col, row).instance_id;
                    addLog('神谕卷轴 荣耀：支援 {card}，再点击敌方目标。', {card:logCard(getMyUnit(col, row))});
                    return;
                }
                if (ownerSlot === mySlot.value && selectedSkill.value && selectedSkillPowerConsumeSource() && canConsumeForHellRoar(getMyUnit(col, row))) {
                    const unit = getMyUnit(col, row);
                    selectedSpellPowerConsumeId.value = selectedSpellPowerConsumeId.value === unit.instance_id ? '' : unit.instance_id;
                    addLog(selectedSpellPowerConsumeId.value ? '炎狱怒吼：已选中 {card} 支付消耗费用。' : '炎狱怒吼：已取消额外消耗。', {card:logCard(unit)});
                    return;
                }
                if (ownerSlot === mySlot.value && selectedItemSpellScroll.value && isFriendlySpellTarget(col, row)) { useSpellScrollAt(col, row, ownerSlot); return; }
                if (ownerSlot === mySlot.value && selectedSkill.value && isFriendlySpellTarget(col, row)) { castSpellAt(col, row, ownerSlot); return; }
                if (ownerSlot !== mySlot.value && selectedAttacker.value && isValidOpponentTarget(col, row)) { attackTarget(col, row); return; }
                if (ownerSlot !== mySlot.value && selectedItemSpellScroll.value && isValidOpponentTarget(col, row)) { useSpellScrollAt(col, row, ownerSlot); return; }
                if (ownerSlot !== mySlot.value && selectedSkill.value && isValidOpponentTarget(col, row)) { castSpellAt(col, row, ownerSlot); return; }
            }

            function teamCellIsTarget(board, col, row) {
                if (!isMyTurn.value || board.defeated) return false;
                const owner = board.player_id;
                if (owner === currentPlayerSlot()) {
                    return isFriendlySpellTarget(col, row) || (selectedHandCard.value && canUseMyCell(col,row));
                }
                if (selectedAttacker.value) {
                    return board.team !== gameState.value.your_team && ArcaneBoardView.attackTarget(board, col, row);
                }
                return boardSpellTarget(board, owner, col, row);
            }
            function teamUnitClick(board, col, row) {
                const unit = board.units?.[col]?.[row];
                if (teamCellIsTarget(board,col,row)) handleCellClick(board.player_id,col,row);
                else if (unit && board.player_id === currentPlayerSlot()) handleUnitImageClick(board.player_id,col,row,unit);
            }

            function teamRackClick(board, kind, card) {
                if (board.player_id !== mySlot.value) return;
                if (kind === 'equipment') clickLoadCard(card);
                else clickSkill(card);
            }

            function canTapFromBoard(card) {
                return card && canOpenCardActions.value && !card.is_hidden && !card.hidden && !card.is_set_counter &&
                    !armedAction.value && !selectedHandCard.value && !selectedAttacker.value && !selectedMainSpell.value &&
                    canConsumeUnit(card);
            }
            function clickLoadCard(card) {
                if (canTapFromBoard(card)) return consumeCard(card);
            }
            function loadClickHint(card) {
                if (!canTapFromBoard(card)) return '';
                return tr('左键{action} · 右键查看', {action:tr(consumeActionLabel(card))});
            }

            function skillClickHint(card) {
                if (!card || !canOpenCardActions.value || selectedHandCard.value || selectedAttacker.value) return '';
                if (canBoostWith(card)) return selectedBoostSkills.value.includes(card.instance_id) ? '点击取消强化' : '点击强化';
                if (selectedMainSpell.value) return '';
                if (canCastSkill(card)) {
                    if (!card.is_sorcery) return '点击施放';
                    return isArmed(card) ? '释放' : '点击选择咒术';
                }
                return (card.can_attack || card.supports_attack || card.copies_spell) ? commandReason(card,'cast') : '';
            }
            function clickSkill(card) {
                if (!card || !canOpenCardActions.value || selectedHandCard.value || selectedAttacker.value) return;
                if (selectedMainSpell.value) {
                    if (canBoostWith(card)) toggleBoostSkill(card);
                    return;
                }
                if (!canCastSkill(card)) return;
                hideContextMenu();
                if (!card.is_sorcery || confirmCardClick(card, 'cast')) selectSkillToCast(card);
            }

            function handleTerrainClick(owner, col, row) {
                if (!isSpectator && (hasActiveTargeting.value || selectedHandCard.value)) {
                    handleCellClick(owner, col, row);
                }
            }
            function handleUnitImageClick(ownerSlot, col, row, unit) {
                if (ownerSlot === mySlot.value && selectedHandCard.value?.is_terrain && canUseMyCell(col, row)) {
                    handleCellClick(ownerSlot, col, row);
                    return;
                }
                if (activeTargetSpell() && ((ownerSlot === mySlot.value && isFriendlySpellTarget(col, row)) || ownerSlot !== mySlot.value)) {
                    handleCellClick(ownerSlot, col, row);
                    return;
                }
                if (ownerSlot !== mySlot.value && selectedAttacker.value) {
                    handleCellClick(ownerSlot, col, row);
                    return;
                }
                if (ownerSlot === mySlot.value && isHandCompanionCard(selectedHandCard.value) && canSummonAt(col, row)) {
                    summonCard(selectedHandCard.value, col, row);
                    return;
                }
                if (ownerSlot === mySlot.value) clickLoadCard(unit);
            }

            function placeTerrainCard(card, col, row) {
                sendPaidAction('place_terrain', { instance_id: card.instance_id, col, row }, playCost(card), `放置 ${card.name}`, () => {
                    selectedHandCard.value = null;
                    addLog('放置地形 {card} → ({col},{row})', {card:logCard(card), col, row});
                });
            }

            function summonDevourRequirement(card) {
                if (card?.devour_requirement || card?.devour_card_requirement) return card.devour_requirement || {};
                return null;
            }

            function loadContribution(card, requirement) {
                const total = {};
                for (const key of Object.keys(requirement)) {
                    const amount = key === '血' ? card.current_life : card.elements_gain?.[key];
                    if (Number(amount) > 0) total[key] = Number(amount);
                }
                return total;
            }

            function addLoadMaps(cards, requirement) {
                const total = {};
                for (const card of cards) {
                    for (const [elem, amount] of Object.entries(loadContribution(card, requirement))) {
                        total[elem] = Number(total[elem] || 0) + Math.max(0, Number(amount || 0));
                    }
                }
                return total;
            }

            const devourSelectedLoad = computed(() => {
                if (!devourRequest.value) return {};
                const selected = new Set(devourSelection.value);
                return addLoadMaps(devourCandidates(devourRequest.value.card).filter(card => selected.has(card.instance_id)), devourRequest.value.requirement);
            });

            const devourSelectionMeetsRequirement = computed(() => {
                if (!devourRequest.value || !devourSelection.value.length) return false;
                const {card, requirement} = devourRequest.value;
                const count = card.devour_card_requirement?.count;
                if (count && devourSelection.value.length !== count) return false;
                return Object.entries(requirement).every(([key, amount]) => (devourSelectedLoad.value[key] || 0) >= amount);
            });

            function devourCandidates(card) {
                const requirement = summonDevourRequirement(card);
                if (!requirement) return [];
                const cardRequirement = card?.devour_card_requirement || null;
                const own = myState.value;
                const field = [
                    ...(own.units || []).flat().filter(unit => unit?.type === '伙伴'),
                    ...(own.equipment || []).filter(item => item?.is_equipment && !item.is_set_counter),
                    ...(own.skills || []).filter(skill => skill?.type === '技能'),
                ];
                return field.filter(candidate => {
                    if (cardRequirement?.companion_only && candidate.type !== '伙伴') return false;
                    if (cardRequirement?.category && candidate.category !== cardRequirement.category) return false;
                    if (!Object.keys(requirement).length) return cardRequirement?.count > 0;
                    return Object.keys(loadContribution(candidate, requirement)).length > 0;
                });
            }

            function devourValueName(key) {
                return key === '血' ? tr('当前生命') : elemFull(key) + (I.english() ? ' Yield' : '负载');
            }

            function devourLabel(candidate = null) {
                const {card, requirement} = devourRequest.value;
                const rule = card.devour_card_requirement;
                if (rule?.count) {
                    const kind = (rule.category ? elemFull(rule.category) + (I.english() ? ' ' : '') : '') + tr(rule.companion_only ? '伙伴' : '卡牌');
                    return candidate ? kind : tr('选择 {n} 个{kind}', {n:rule.count, kind});
                }
                const contribution = candidate && loadContribution(candidate, requirement);
                return Object.entries(requirement).map(([key, amount]) => {
                    const kind = devourValueName(key);
                    return candidate ? `${kind} ${contribution[key] || 0}` : tr('{kind}合计至少 {n}', {kind, n:amount});
                }).join(' · ');
            }

            function devourProgressText(requirement, total, selectedCount, count) {
                if (!Object.keys(requirement).length) return tr('已选 {selected} / {max}', {selected:selectedCount, max:count});
                return Object.entries(requirement).map(([key, amount]) =>
                    `${devourValueName(key)} ${total[key] || 0} / ${amount}`
                ).join(' · ');
            }

            const devourProgress = computed(() => {
                if (!devourRequest.value) return '';
                const {card, requirement} = devourRequest.value;
                return devourProgressText(requirement, devourSelectedLoad.value, devourSelection.value.length, card.devour_card_requirement?.count);
            });

            function beginSummonDevour(card, col = null, row = null) {
                const candidates = devourCandidates(card);
                const requirement = summonDevourRequirement(card) || {};
                const cardRequirement = card?.devour_card_requirement || null;
                const available = addLoadMaps(candidates, requirement);
                const loadSatisfied = Object.entries(requirement).every(([elem, amount]) => (available[elem] || 0) >= amount);
                const cardSatisfied = candidates.length >= (cardRequirement?.count || 0);
                if (!candidates.length || !loadSatisfied || !cardSatisfied) {
                    const message = '{card} 没有满足吞噬要求的友方卡牌';
                    addLog(message, {card:logCard(card)});
                    ArcaneUI.toast(tr(message, {card:cardTitle(card)}));
                    selectedHandCard.value = null;
                    return;
                }
                devourSelection.value = [];
                devourRequest.value = { card, col, row, requirement };
            }

            function toggleDevourSelection(candidate) {
                const id = candidate?.instance_id;
                if (!id || !devourRequest.value) return;
                const count = devourRequest.value.card.devour_card_requirement?.count;
                if (devourSelection.value.includes(id)) {
                    devourSelection.value = devourSelection.value.filter(existing => existing !== id);
                } else if (count === 1) {
                    devourSelection.value = [id];
                } else if (!count || devourSelection.value.length < count) {
                    devourSelection.value = [...devourSelection.value, id];
                }
            }

            function confirmDevourSelection() {
                if (!devourRequest.value || !devourSelectionMeetsRequirement.value) return;
                const { card, col, row } = devourRequest.value;
                pendingSummonDevour.value = {
                    ...pendingSummonDevour.value,
                    [card.instance_id]: [...devourSelection.value],
                };
                devourRequest.value = null;
                if (col !== null && row !== null) summonCard(card, col, row);
                else addLog('已选吞噬对象，请选择{card}的入场位置', {card:logCard(card)});
            }

            function cancelDevourSelection() {
                devourRequest.value = null;
                devourSelection.value = [];
                selectedHandCard.value = null;
            }

            function summonCard(card, col, row) {
                const requirement = summonDevourRequirement(card);
                const devourIDs = pendingSummonDevour.value[card.instance_id] || [];
                if (requirement && !devourIDs.length) {
                    beginSummonDevour(card, col, row);
                    return;
                }
                const data = { instance_id: card.instance_id, col, row };
                if (devourIDs.length) data.devour_ids = devourIDs;
                sendPaidAction('summon', data, playCost(card), `召唤 ${card.name}`, () => {
                    const next = { ...pendingSummonDevour.value };
                    delete next[card.instance_id];
                    pendingSummonDevour.value = next;
                    selectedHandCard.value = null;
                    devourSelection.value = [];
                    addLog('召唤 {card} → ({col},{row})', {card:logCard(card), col, row});
                });
            }

            function canConsumeUnit(unit) {
                if (!tutorialAllows('consume', unit)) return false;
                if (!unit || unit.is_horizontal) return false;
                if (activeStatus(unit, '眩晕') || unit.statuses?.['冷却'] > 0) return false;
                return isMyTurn.value && gameState.value.phase === 'main';
            }
            function consumeCard(unit, finalize = true) {
                if (isFirstTurnHeroConsumeChoice(unit)) {
                    openConsumeGainChoice(unit);
                    return false;
                }
                return sendAction('consume', { instance_id: unit.instance_id }, null, finalize);
            }

            function consumeAllCandidates() {
                // A manual consume can tap a card for its effect even when it yields no elements.
                const terrain = (myState.value.terrain || []).flat().filter(Boolean);
                return [...allMyFieldCards(), ...terrain].filter(card =>
                    (!tutorial.value || tutorial.value.consume_ids?.includes(card.instance_id)) &&
                    !card.is_hidden && !card.hidden && !card.is_set_counter &&
                    canConsumeUnit(card) && totalPositiveLoad(card) > 0
                );
            }

            function canContinueConsumeAll() {
                const state = gameState.value;
                return connected.value && isMyTurn.value && state.phase === 'main' &&
                    !state.pending_action && !state.pending_spell && !incomingDrawOffer.value;
            }

            const canStartConsumeAll = computed(() => (!tutorial.value || tutorial.value.consume_ids?.length) && !consumeSequence.value &&
                canContinueConsumeAll() && !actionBusy.value && !session.unknown &&
                workspaceMode.value === 'idle' && !armedAction.value && !selectedHandCard.value && !selectedAttacker.value &&
                !selectedMainSpell.value && consumeAllCandidates().length > 0);

            function stopConsumeAll(message = '已停止后续消耗') {
                if (!consumeSequence.value) return;
                consumeSequence.value = null;
                ArcaneUI.toast(message);
            }

            function toggleConsumeAll() {
                if (consumeSequence.value) {
                    stopConsumeAll();
                    return;
                }
                if (!canStartConsumeAll.value) return;
                consumeSequence.value = {
                    remaining: consumeAllCandidates().map(card => card.instance_id),
                    request: null,
                };
                advanceConsumeAll();
            }

            function advanceConsumeAll() {
                const run = consumeSequence.value;
                if (!run) return;
                if (!canContinueConsumeAll()) {
                    stopConsumeAll('一键消耗已停止 · 请处理当前事项');
                    return;
                }
                const pending = run.request;
                // A teammate's snapshot can arrive before our own receipt in 2v2.
                if (pending && (pending.revision === null || gameState.value.revision < pending.revision)) return;
                if (actionBusy.value || actionDraft.value) return;

                const candidates = new Map(consumeAllCandidates().map(card => [card.instance_id, card]));
                let card;
                while (run.remaining.length && !card) card = candidates.get(run.remaining.shift());
                if (!card) {
                    stopConsumeAll('一键消耗完成');
                    return;
                }
                if (isFirstTurnHeroConsumeChoice(card)) {
                    stopConsumeAll('一键消耗已停止 · 请选择首回合获得的元素');
                    consumeCard(card);
                    return;
                }
                const requestID = consumeCard(card, false) && commitDraft();
                if (requestID) run.request = { id: requestID, revision: null };
                else stopConsumeAll('一键消耗已停止 · 请核对战场');
            }

            function canAttackWith(unit) {
                if (tutorial.value) return false;
                if (!isMyTurn.value || gameState.value.phase !== 'main') return false;
                if (!unit || unit.is_horizontal || activeStatus(unit, '眩晕')) return false;
                if ((unit.current_attack ?? unit.attack) <= 0) return false;
                if (unit.position && unit.position.row !== myFrontRow.value &&
                    (!unit.can_attack_from_non_front || activeStatus(unit, '石化'))) return false;
                return true;
            }
            function selectAttacker(unit) {
                const deselect = selectedAttacker.value === unit;
                clearSelection();
                selectedAttacker.value = deselect ? null : unit;
                if (selectedAttacker.value) addLog('选择 {card} 攻击，点击敌方目标', {card:logCard(unit)});
            }
            function isAttackTarget(col, row) {
                return !!selectedAttacker.value && ArcaneBoardView.attackTarget(opponent.value, col, row);
            }
            const hasActiveTargeting = computed(() => !!selectedAttacker.value || !!activeTargetSpell());
            function activeTargetSpell() {
                const spell = selectedMainSpell.value;
                return skillNeedsTarget(spell) ? spell : null;
            }
            const spellAreaChoice = ref('');
            const spellAreaLabels = { front_row: '前排', column: '纵列', square: '方阵', splash_cross: '溅射', all: '全场' };
            const pickingExtraSplash = computed(() => pendingExtraTargetCast.value &&
                (pendingExtraTargetCast.value.extra_targets?.length || 0) < (activeTargetSpell()?.extra_splash_limit || 0));
            const activeSpellArea = computed(() => pendingExtraTargetCast.value ? (pickingExtraSplash.value ? 'splash_cross' : 'single') :
                ArcaneBoardView.spellArea(activeTargetSpell(), spellAreaChoice.value));
            function targetBoard(owner) {
                if (isTeamMatch.value) return teamPlayer(owner);
                return owner === myBoardOwnerID() ? myState.value : opponent.value;
            }
            function boardSpellTarget(board, owner, col, row) {
                const spell = activeTargetSpell();
                if (!spell || !board) return false;
                if (tutorial.value && (tutorialBoost.value || !ArcaneTutorial.permitsTarget(tutorial.value, owner, col, row))) return false;
                if (spell.preparation === 'fire_consume' && !flameArrayConsumeCandidates.value.some(c => c.instance_id === selectedSpellScrollConsumeId.value)) return false;
                if (spell.preparation === 'companion_support' && !selectedSpellScrollSupportId.value) return false;
                const side = owner === myBoardOwnerID() ? 'own' : boardSide(owner) === 'own' ? 'ally' : 'enemy';
                const extra = pendingExtraTargetCast.value;
                if (extra) {
                    if (extra.target_owner !== owner) return false;
                    if (!spell.rainbow && extra.extra_targets?.some(t => t.col === col && t.row === row)) return false;
                    const repeat = extra.target_col === col && extra.target_row === row;
                    if (repeat ? pickingExtraSplash.value || !extraTargetCanRepeatMain(spell) : side !== 'enemy') return false;
                }
                return ArcaneBoardView.spellTarget(board, col, row, spell, {
                    side, caster: myState.value, choice: spellAreaChoice.value, extra: !!extra, extraSplash: !!pickingExtraSplash.value,
                    boostPierce: (spell.rainbow && rainbowMarkers.value.气 > 0) || attackBoostCards.value.some(card => card.boost_grants_pierce),
                });
            }
            function isValidOpponentTarget(col, row) {
                if (selectedAttacker.value) return isAttackTarget(col, row);
                return boardSpellTarget(opponent.value, opponentBoardOwnerID(), col, row);
            }
            function isSpellTarget(col, row) {
                return !!activeTargetSpell() && isValidOpponentTarget(col, row);
            }
            function hoverSpellCell(col, row, owner = opponentBoardOwnerID()) {
                hoveredSpellCell.value = { col, row, owner };
                const sq = squareAreaRequest.value;
                if (sq?.owner === owner) {
                    const option = squareOptionAt(sq,col,row);
                    if (option) sq.preview=option;
                }
            }
            function clearHoverSpellCell(col, row, owner = opponentBoardOwnerID()) {
                const cell = hoveredSpellCell.value;
                if (cell?.owner === owner && cell.col === col && cell.row === row) hoveredSpellCell.value = null;
            }
            const pendingAreaHover = ref(null);
            const spellPreview = computed(() => {
                if (workspaceMode.value==='pending') {
                    const action=pendingAction.value;
                    const c=pendingAreaHover.value || action.candidates?.find(c=>c.area_origin && pendingSelected.value.includes(c.instance_id));
                    if (!c?.area_origin) return null;
                    return {owner:pendingPositionOwner(c),cells:ArcaneBoardView.square(c.area_origin)};
                }
                const cell = squareAreaRequest.value || hoveredSpellCell.value;
                const spell = activeTargetSpell();
                if (!cell || !spell) return null;
                const { owner, col, row } = cell;
                const board = targetBoard(owner);
                if (!boardSpellTarget(board, owner, col, row)) return null;
                const area = activeSpellArea.value;
                const origin = area === 'square' && (squareAreaRequest.value?.preview ||
                    ArcaneBoardView.squareOptions(board.units, col, row, spell.is_sorcery ? null : board.terrain)[0]);
                return { owner, cells: ArcaneBoardView.areaCells(board, area, col, row, origin) };
            });
            function isSpellAreaPreview(col, row, owner = opponentBoardOwnerID()) {
                const preview = spellPreview.value;
                return preview?.owner === owner && preview.cells.some(p => p.col === col && p.row === row);
            }
            function isFriendlySpellTarget(col, row) {
                const unit = getMyUnit(col, row);
                if (workspaceMode.value === 'scroll_consume') return canConsumeForFlameArray(unit);
                if (selectedItemSpellScroll.value?.preparation === 'companion_support' && !selectedSpellScrollSupportId.value) {
                    return canSupportOracleGlory(unit);
                }
                if (selectedSkill.value && selectedSkillPowerConsumeSource() && canConsumeForHellRoar(unit)) return true;
                return boardSpellTarget(myState.value, myBoardOwnerID(), col, row);
            }
            function isFriendlyHeroSpellTarget() {
                const skill = selectedSkill.value;
                const hero = myState.value?.hero;
                return !!skill?.allows_friendly_target && !skill.companion_target_only && !!hero &&
                    !pendingExtraTargetCast.value && activeSpellArea.value === 'single' &&
                    !(skill.requires_unstealthed_target && hero.has_stealth);
            }
            function attackTarget(col, row, owner = opponentBoardOwnerID()) {
                if (!selectedAttacker.value) return;
                sendAction('attack', { attacker_id: selectedAttacker.value.instance_id, target_col: col, target_row: row, ...(isTeamMatch.value ? {target_owner:owner} : {}) });
                addLog('{card} 攻击 → ({col},{row})', {card:logCard(selectedAttacker.value), col, row});
                selectedAttacker.value = null;
            }

            function canCastSkill(skill) {
                if (!tutorialAllows('cast_spell', skill)) return false;
                if (!isMyTurn.value || gameState.value.phase !== 'main' || !skill || skill.is_horizontal) return false;
                if (skill.statuses?.['冷却'] > 0 || activeStatus(skill, '石化')) return false;
                if (!skill.can_attack) return false;
                if (!canPayAttackAction(skill, [])) return false;
                return true;
            }
            // Keep only the identity and intended use. The next click checks
            // the current card's availability again before it can spend anything.
            function isArmed(card) {
                return !!armedAction.value && armedAction.value.id === card?.instance_id;
            }
            function confirmCardClick(card, kind) {
                if (!card?.instance_id) return false;
                const confirmed = isArmed(card) && armedAction.value.kind === kind;
                if (confirmed) {
                    armedAction.value = null;
                    return true;
                }
                clearSelection();
                armedAction.value = {id:card.instance_id, kind, label:actionVerbs[kind]};
                previewCard(card);
                return false;
            }
            watch(canOpenCardActions, ready => { if (!ready) armedAction.value = null; });
            watch([() => mySkillPage.value.kind, () => mySkillPage.value.start], () => {
                if (armedAction.value?.kind === 'cast') armedAction.value = null;
            });
            watch([railTab, fanCards, poolCards], () => {
                const action = armedAction.value;
                if (!action || action.kind === 'cast') return;
                const pool = action.kind === 'learn';
                if (railTab.value !== (pool ? 'skills' : 'hand') ||
                    !(pool ? poolCards : fanCards).value.some(card => card.instance_id === action.id)) armedAction.value = null;
            });
            function selectSkillToCast(skill) {
                if (!canCastSkill(skill)) return;
                const deselect = selectedSkill.value === skill;
                clearSelection();
                if (deselect) return;
                // A targetless sorcery has no attack/boost draft. Go straight to
                // payment so cancelling an ambiguous cost returns to the board.
                if (skill.is_sorcery && !skillNeedsTarget(skill) && !skill.can_be_boosted &&
                    !skill.preparation && !skill.copies_spell && !skill.spell_area_choices?.length) {
                    return castSpellWithoutTarget(skill);
                }
                selectedSkill.value = skill;
                if (!skillNeedsTarget(skill)) return;
                addLog('选择 {card}，点击法力范围内{target}', {card:logCard(skill), target:() => tr(skill.companion_target_only ? '伙伴' : '目标')});
            }

            // Boost skill selection for attack casting
            const selectedBoostSkills = ref([]);
            const attackBoostCards = computed(() => selectedBoostSkills.value.map(defensePaymentCardById).filter(Boolean));
            function attackPreviewTarget(main, data) {
                const locked = data || pendingExtraTargetCast.value;
                const preview = spellPreview.value;
                const hovered = squareAreaRequest.value || hoveredSpellCell.value;
                const key = ArcaneActionCostPlan.targetCostKey(locked);
                if (!key && (!preview || !hovered)) return null;
                const {owner, col, row} = key
                    ? {owner:locked.target_owner, col:locked.target_col, row:locked.target_row}
                    : hovered;
                const board = targetBoard(owner);
                if (!board) return null;
                const area = ArcaneBoardView.spellArea(main, locked?.area || spellAreaChoice.value);
                const origin = locked?.area_col == null ? null : {col:locked.area_col, row:locked.area_row};
                const cells = key ? ArcaneBoardView.areaCells(board, area, col, row, origin) : preview.cells;
                const hits = cells.filter(p => board.units?.[p.col]?.[p.row]);
                for (const point of locked?.extra_targets || []) {
                    if (main.extra_splash_limit > 0) {
                        hits.push(...ArcaneBoardView.areaCells(board, 'splash_cross', point.col, point.row).filter(p => board.units?.[p.col]?.[p.row]));
                    } else hits.push(point);
                }
                if (locked?.extra_target_row != null) hits.push({row:locked.extra_target_row});
                else if (pendingExtraTargetCast.value && preview) hits.push(...preview.cells.filter(p => board.units?.[p.col]?.[p.row]));
                const front = teamFrontRow(board);
                return {key: key || [owner, col, row].join(':'), owner,
                    outsideFront: hits.some(p => p.row !== front),
                    terrainOnly: !hits.length && cells.some(p => board.terrain?.[p.col]?.[p.row]?.can_be_destroyed)};
            }
            const attackPowerPreview = computed(() => {
                const main = selectedMainSpell.value;
                if (!main || gameState.value?.phase !== 'main') return null;
                const request = actionDraft.value || paymentRequest.value;
                if (request && request.data.instance_id !== main.instance_id) return null;
                const preparation = {};
                const unit = findVisibleCard(selectedSpellScrollConsumeId.value || selectedSpellPowerConsumeId.value);
                if (unit) {
                    const source = selectedSpellScrollConsumeId.value ? main : selectedSkillPowerConsumeSource();
                    if (source) preparation[source.instance_id] = totalCost(unit.elements_cost);
                }
                const support = findVisibleCard(selectedSpellScrollSupportId.value);
                if (support) preparation[main.instance_id] = Math.max(0, support.current_life) + cardLoadValue(support);
                const { skills, cards } = splitActionCostCards(selectedBoostSkills.value);
                return ArcaneBattlePresentation.attackPower(main, [...skills, ...cards], myState.value.temp_modifiers, preparation, adventure.value, attackPreviewTarget(main, request?.data), rainbowMarkers.value);
            });
            const pendingExtraTargetCast = ref(null);

            const tutorialBoost = computed(() => {
                if (!tutorial.value || !selectedMainSpell.value) return null;
                const ids = tutorial.value.allowed?.data?.boost_ids || [];
                return findVisibleCard(ids.find(id => !selectedBoostSkills.value.includes(id)));
            });
            watch(tutorialBoost, async () => {
                await nextTick();
                ArcaneTutorial.highlight(tutorial.value, tutorialDefenseHint.value, tutorialBoost.value?.instance_id);
            });
            function canBoostWith(skill) {
                if (tutorial.value && !tutorial.value.allowed?.data?.boost_ids?.includes(skill?.instance_id)) return false;
                const main = selectedMainSpell.value;
                if (!main || !skill || !isMyTurn.value || gameState.value?.phase !== 'main') return false;
                if (main.can_be_boosted === false || skill.instance_id === main.instance_id) return false;
                // A target-dependent price may change. Keep the undo control available.
                if (selectedBoostSkills.value.includes(skill.instance_id)) return true;
                const requiredElement = main.defense_only_boost_element;
                if (requiredElement) {
                    if (!isMatchingDefenseOnlyBoost(skill, requiredElement)) return false;
                    if (skill.type === '道具' ? !canUseScrollAsDefenseBoost(skill) : !canUseSkillAsDefenseBoost(skill)) return false;
                } else if (skill.type === '道具') {
                    if (!isSpellScrollItem(skill) || activeStatus(skill, '石化') || !skill.can_attack_boost) return false;
                } else if (!canUseSkillAsAttackBoost(skill)) {
                    return false;
                }
                return canPayAttackAction(main, [...selectedBoostSkills.value, skill.instance_id]);
            }
            function matchingExtraTargetModifier(skill) {
                if (!skill) return null;
                return (myState.value.temp_modifiers || []).find(m => {
                    if (!m || (m.remaining_uses || 0) === 0) return false;
                    if (m.type === 'next_spell_extra_target') {
                        return !m.target_instance_id || m.target_instance_id === skill.instance_id;
                    }
                    if (m.type === 'next_drive_spell_extra_target') {
                        return !!skill.is_drive;
                    }
                    return false;
                }) || null;
            }
            function selectedSkillNeedsExtraTarget(skill) {
                if (!skill) return false;
                if (skill.rainbow && rainbowMarkers.value.水 > 0) return true;
                if (skill.requires_extra_target || skill.extra_splash_limit > 0) return true;
                return !!matchingExtraTargetModifier(skill);
            }
            function undoExtraTarget() {
                const draft = pendingExtraTargetCast.value;
                if (!draft?.extra_targets?.length) return;
                pendingExtraTargetCast.value = {...draft, extra_targets:draft.extra_targets.slice(0,-1)};
            }
            function extraTargetCanRepeatMain(skill) {
                if (!skill) return false;
                if (skill.extra_target_can_repeat) return true;
                return !!matchingExtraTargetModifier(skill)?.allow_same_target;
            }
            function toggleBoostSkill(skill) {
                const idx = selectedBoostSkills.value.indexOf(skill.instance_id);
                if (idx >= 0) selectedBoostSkills.value.splice(idx, 1);
                else if (canBoostWith(skill)) selectedBoostSkills.value.push(skill.instance_id);
                else return;
                if (!selectedSkillPowerConsumeSource()) {
                    selectedSpellPowerConsumeId.value = '';
                }
            }

            function requestSquareArea(card, col, row, submit, owner = opponentBoardOwnerID()) {
                const board = targetBoard(owner);
                const options = ArcaneBoardView.squareOptions(board?.units, col, row, card.is_sorcery ? null : board?.terrain);
                if (!options.length) return;
                if (options.length === 1) {
                    submit(options[0]);
                    return;
                }
                squareAreaRequest.value = { card, col, row, options, preview: options[0], submit, owner };
            }
            function squareOptionAt(request, col, row) {
                return request.options.find(origin=>{
                    const corner=ArcaneBoardChoices.squareCorner(origin,request);
                    return corner?.col===col && corner?.row===row;
                });
            }
            function chooseSquareArea(origin) {
                const request = squareAreaRequest.value;
                if (!request?.options.includes(origin) || workspaceMode.value!=='square') return;
                squareAreaRequest.value = null;
                request.submit(origin);
            }
            function useSpellScrollAt(col, row, targetOwner = 1 - mySlot.value, areaOrigin = null) {
                if (!selectedItemSpellScroll.value) return;
                const card = selectedItemSpellScroll.value;
                if (card.preparation === 'fire_consume' && !selectedSpellScrollConsumeId.value) {
                    addLog('魔焰阵卷轴 · 选择要消耗的火焰伙伴');
                    return;
                }
                if (card.preparation === 'companion_support' && !selectedSpellScrollSupportId.value) {
                    addLog('神谕卷轴 荣耀：先选择一个生命值+负载大于5的友方伙伴作为支援。');
                    return;
                }
                if (activeSpellArea.value === 'square' && !areaOrigin) {
                    requestSquareArea(card, col, row, origin => useSpellScrollAt(col, row, targetOwner, origin), targetOwner);
                    return;
                }
                const boostIds = [...selectedBoostSkills.value];
                const data = { instance_id: card.instance_id, target_type: 'none', boost_ids: boostIds };
                if (card.spell_area_choices?.length) data.area = activeSpellArea.value;
                if (col != null) {
                    Object.assign(data, { target_type: 'unit', target_col: col, target_row: row, target_owner: targetOwner });
                }
                if (selectedSpellScrollConsumeId.value) {
                    data.consume_id = selectedSpellScrollConsumeId.value;
                }
                if (areaOrigin) {
                    data.area_col = areaOrigin.col;
                    data.area_row = areaOrigin.row;
                }
                if (selectedSpellScrollSupportId.value) {
                    data.support_id = selectedSpellScrollSupportId.value;
                }
                sendPaidAction('use_item', data, attackActionCost(card, boostIds), `使用 ${card.name}`, () => {
                    addLog('使用 {card}', {card:logCard(card)});
                    clearSelection();
                });
            }
            function castSpellAt(col, row, targetOwner = 1 - mySlot.value, areaOrigin = null) {
                if (!selectedSkill.value) return;
                if (selectedSkill.value.rainbow_light_markers && !canPayAttackAction(selectedSkill.value, selectedBoostSkills.value)) {
                    ArcaneUI.toast('费用不足，可在右侧选择消耗光标记减费。');
                    return;
                }
                if (activeSpellArea.value === 'square' && !areaOrigin) {
                    requestSquareArea(selectedSkill.value, col, row, origin => castSpellAt(col, row, targetOwner, origin), targetOwner);
                    return;
                }
                if (pendingExtraTargetCast.value && selectedSkillNeedsExtraTarget(selectedSkill.value)) {
                    const data = { ...pendingExtraTargetCast.value, boost_ids: [...selectedBoostSkills.value] };
                    setOptionalSpellConsume(data, selectedSkillPowerConsumeSource(), selectedSpellPowerConsumeId.value);
                    if (col != null && row != null && (extraTargetCanRepeatMain(selectedSkill.value) || data.target_col !== col || data.target_row !== row)) {
                        const limit = selectedSkill.value.extra_splash_limit || data.rainbow_markers?.水 || 0;
                        if ((data.extra_targets?.length || 0) < limit) {
                            data.extra_targets = [...(data.extra_targets || []), {col, row}];
                            if (data.extra_targets.length < limit || matchingExtraTargetModifier(selectedSkill.value)) {
                                pendingExtraTargetCast.value = data;
                                return;
                            }
                        } else {
                            data.extra_target_col = col;
                            data.extra_target_row = row;
                        }
                    }
                    const skillName = selectedSkill.value.name, spell = logCard(selectedSkill.value);
                    const boostCount = selectedBoostSkills.value.length;
                    const cost = attackActionCost(selectedSkill.value, selectedBoostSkills.value, ArcaneActionCostPlan.targetCostKey(data));
                    sendPaidAction('cast_spell', data, cost, `施放 ${skillName}`, () => {
                        addLog('施放 {card} → ({col},{row}){extra}{boost}', {card:spell, col:data.target_col, row:data.target_row, extra:() => data.extra_target_col === undefined ? '' : tr(' + 额外({x},{y})', {x:data.extra_target_col, y:data.extra_target_row}), boost:logBoost(boostCount)});
                        selectedSkill.value = null;
                        selectedBoostSkills.value = [];
                        pendingExtraTargetCast.value = null;
                        selectedSpellPowerConsumeId.value = '';
                    });
                    return;
                }
                const data = {
                    instance_id: selectedSkill.value.instance_id,
                    target_type: 'unit',
                    target_col: col,
                    target_row: row,
                    target_owner: targetOwner,
                };
                if (selectedSkill.value.spell_area_choices?.length) data.area = activeSpellArea.value;
                if (selectedSkill.value.rainbow) data.rainbow_markers = {...rainbowMarkers.value};
                if (selectedBoostSkills.value.length > 0) {
                    data.boost_ids = [...selectedBoostSkills.value];
                }
                if (areaOrigin) {
                    data.area_col = areaOrigin.col;
                    data.area_row = areaOrigin.row;
                }
                if (selectedSkillNeedsExtraTarget(selectedSkill.value)) {
                    pendingExtraTargetCast.value = data;
                    addLog('{card}：选择一个额外目标，或点击“跳过追加目标”。', {card:logCard(selectedSkill.value)});
                    return;
                }
                setOptionalSpellConsume(data, selectedSkillPowerConsumeSource(), selectedSpellPowerConsumeId.value);
                const skillName = selectedSkill.value.name, spell = logCard(selectedSkill.value);
                const boostCount = selectedBoostSkills.value.length;
                const cost = attackActionCost(selectedSkill.value, selectedBoostSkills.value, ArcaneActionCostPlan.targetCostKey(data));
                sendPaidAction('cast_spell', data, cost, `施放 ${skillName}`, () => {
                    addLog('施放 {card} → ({col},{row}){boost}', {card:spell, col, row, boost:logBoost(boostCount)});
                    selectedSkill.value = null;
                    selectedBoostSkills.value = [];
                    pendingExtraTargetCast.value = null;
                    selectedSpellPowerConsumeId.value = '';
                });
            }

            function castSpellAtHero() {
                if (!selectedSkill.value || !isFriendlyHeroSpellTarget()) return;
                const data = {
                    instance_id: selectedSkill.value.instance_id,
                    target_type: 'hero'
                };
                if (selectedBoostSkills.value.length > 0) {
                    data.boost_ids = [...selectedBoostSkills.value];
                }
                setOptionalSpellConsume(data, selectedSkillPowerConsumeSource(), selectedSpellPowerConsumeId.value);
                const skillName = selectedSkill.value.name, spell = logCard(selectedSkill.value);
                const boostCount = selectedBoostSkills.value.length;
                const cost = attackActionCost(selectedSkill.value, selectedBoostSkills.value);
                sendPaidAction('cast_spell', data, cost, `施放 ${skillName}`, () => {
                    addLog('施放 {card} → 人物{boost}', {card:spell, boost:logBoost(boostCount)});
                    selectedSkill.value = null;
                    selectedBoostSkills.value = [];
                    pendingExtraTargetCast.value = null;
                    selectedSpellPowerConsumeId.value = '';
                });
            }

            function handleMyHeroClick() {
                if (isFriendlyHeroSpellTarget()) castSpellAtHero();
            }

            function castSpellWithoutTarget(skill = selectedSkill.value) {
                if (!skill || skillNeedsTarget(skill)) return;
                const data = {
                    instance_id: skill.instance_id,
                    target_type: 'none'
                };
                if (selectedBoostSkills.value.length > 0) {
                    data.boost_ids = [...selectedBoostSkills.value];
                }
                setOptionalSpellConsume(data, selectedSkillPowerConsumeSource(), selectedSpellPowerConsumeId.value);
                const skillName = skill.name;
                const cost = attackActionCost(skill, selectedBoostSkills.value);
                sendPaidAction('cast_spell', data, cost, `施放 ${skillName}`, () => {
                    addLog('施放 {card}', {card:logCard(skill)});
                    selectedSkill.value = null;
                    selectedBoostSkills.value = [];
                    pendingExtraTargetCast.value = null;
                    selectedSpellPowerConsumeId.value = '';
                });
            }

            function skillNeedsTarget(skill) {
                return ArcaneBattlePresentation.needsTarget(skill);
            }

            function canConsumeForFlameArray(unit) {
                return isFireCompanion(unit) && canConsumeUnit(unit) && totalCost(unit.elements_cost || {}) > 4;
            }

            const flameArrayConsumeCandidates = computed(() =>
                (myState.value.units || []).flat().filter(canConsumeForFlameArray));

            function selectFlameArrayCompanion(unit) {
                if (!canConsumeForFlameArray(unit)) return;
                selectedSpellScrollConsumeId.value = unit.instance_id;
                if (mobileViewport.matches) openMobileSection('arena');
            }

            function canConsumeForHellRoar(unit) {
                return isFireCompanion(unit) && !unit.is_horizontal &&
                    !activeStatus(unit, '眩晕') && !(unit.statuses?.['冷却'] > 0);
            }

            function canSupportOracleGlory(unit) {
                return !!unit && unit.type === '伙伴' && (Number(unit.current_life || 0) + cardLoadValue(unit)) > 5;
            }

            function selectedSkillPowerConsumeSource() {
                if (selectedSkill.value && selectedSkill.value.preparation === 'optional_fire_consume') return selectedSkill.value;
                return selectedBoostSkills.value
                    .map(id => allMySkills.value.find(skill => skill && skill.instance_id === id))
                    .find(skill => skill && skill.preparation === 'optional_fire_consume') || null;
            }

            function setOptionalSpellConsume(data, source, unitID) {
                if (source && unitID) data.consume_ids = { [source.instance_id]: unitID };
            }

            const defenseMain = ref(null);
            const defenseSelected = computed(() => defenseMain.value?.kind === 'skill' ? [defenseMain.value.id] : []);
            const defenseScrollSelected = computed(() => defenseMain.value?.kind === 'scroll' ? [defenseMain.value.id] : []);
            const defenseBoostSelected = ref([]);
            const defenseSubmission = computed(() => ArcaneActionCostPlan.defenseSelection(defenseMain.value, defenseBoostSelected.value));
            const defenseOverexertSelected = ref([]);

            const defenseReactionCard = ref(null);
            const defenseStep = ref(0);
            const tutorialDefenseHint = computed(() => ArcaneTutorial.defenseHint(tutorial.value, defenseStep.value,
                defenseSelected.value, defenseOverexertSelected.value, defenseBoostSelected.value,
                id => findVisibleCard(id) || '高亮卡牌'));
            watch(tutorialDefenseHint, async (hint, previous) => {
                await nextTick();
                ArcaneTutorial.highlight(tutorial.value, tutorialDefenseHint.value, tutorialBoost.value?.instance_id);
                if (hint && hint.step !== previous?.step) {
                    const panel = document.querySelector('.defense-panel .decision-scroll');
                    if (panel) panel.scrollTop = 0;
                }
                if (mobileViewport.matches && hint && (hint.selector !== previous?.selector || hint.cardId !== previous?.cardId)) {
                    // Wait for the decision section to open before revealing the next button.
                    requestAnimationFrame(() => {
                        if (tutorialDefenseHint.value === hint) document.querySelector(hint.selector)?.scrollIntoView({block:'nearest', inline:'nearest'});
                    });
                }
            });
            const defensePickMode = ref('normal');
            const locatedDefenseID = ref(''), defenseLocateMessage = ref(null);
            const defenseLocationText = computed(() => {
                const note = defenseLocateMessage.value;
                if (!note || typeof note === 'string') return tr(note);
                const {card, page, skillPage, equipmentPage} = note;
                const zone = page ? tr('手牌第 {n} 页', {n:page}) :
                    mySkillPages.value[skillPage]?.label || myEquipmentPages.value[equipmentPage]?.label || tr('战场');
                return tr('已定位：{card} · {zone}', {card:cardTitle(card), zone});
            });
            watch(defenseStep, () => {
                const panel = document.querySelector('.defense-panel .decision-scroll');
                if (panel) panel.scrollTop = 0;
            }, { flush: 'post' });
            watch([defenseStep, defensePickMode, showDefenseWindow], () => {locatedDefenseID.value='';defenseLocateMessage.value='';});
            const defenseStepCandidates = computed(() => {
                if (workspaceMode.value !== 'defense') return [];
                const wrap = (cards, kind) => cards.map(card => ({card,kind}));
                if (defensePickMode.value === 'reaction') return wrap(availableReactionSkills.value,'reaction');
                if (defensePickMode.value === 'consume') return wrap(defensePowerConsumeCandidates.value,'power_consume');
                if (defenseStep.value === 2) return wrap(defenseOverexertUnits.value,'overexert');
                if (defenseStep.value === 0) return [...wrap(availableDefenseSkills.value,'skill'),...wrap(availableDefenseScrolls.value,'scroll')];
                if (defenseStep.value === 1) return wrap(availableBoostSkills.value,'boost');
                return [];
            });
            const defenseInstruction = computed(() => {
                const available = defenseStepCandidates.value.length;
                if (defenseStep.value===0) {
                    if (available) return '主防限 1 张法术或卷轴。';
                    return availableReactionSkills.value.length ? '没有可用的主防，可选响应牌或不防御。' : '没有可用的主防法术或卷轴，可选不防御。';
                }
                if (defenseStep.value===1) {
                    if (!available) return '没有可用的强化牌，可直接进入透支。';
                    return '点法术强化，或点负载牌透支。';
                }
                return available ? '点单位或装备透支，再点取消。' : '没有可透支的牌。';
            });
            function defenseRole(id) {
                if (defenseReactionCard.value?.instance_id === id) return '响应';
                if (defenseMain.value?.id === id) return '主防';
                if (defenseStep.value === 0) return '';
                if (defenseBoostSelected.value.includes(id)) return '强化';
                if (defenseOverexertSelected.value.includes(id)) return '透支';
                if (defensePowerConsumeId.value === id) return '消耗';
                return '';
            }
            function defenseIsSelected(id) { return !!defenseRole(id); }
            const spellRoles = computed(() => {
                const roles = new Map();
                for (const {card,main} of spellLineup.value) {
                    if (card.instance_id) roles.set(card.instance_id, main ? '主攻' : '强化');
                }
                if (selectedMainSpell.value && !selectedMainSpell.value.is_sorcery) {
                    roles.set(selectedMainSpell.value.instance_id, '主攻');
                    for (const id of selectedBoostSkills.value) roles.set(id,'强化');
                }
                if (workspaceMode.value === 'defense') {
                    if (defenseMain.value) roles.set(defenseMain.value.id,'主防');
                    if (defenseStep.value > 0) {
                        for (const id of defenseBoostSelected.value) roles.set(id,'防御强化');
                    }
                    if (defenseReactionCard.value) roles.set(defenseReactionCard.value.instance_id,'响应');
                }
                return roles;
            });
            function shortRole(card) {
                const role = spellRole(card);
                return I.english() && ({'主攻':'Attack','主防':'Defense','防御强化':'Def. Boost','响应':'Respond','强化':'Boost'})[role] || role;
            }
            function spellRole(card) {
                return card?.instance_id && !card.hidden && !card.is_hidden ? spellRoles.value.get(card.instance_id) : undefined;
            }
            // In the boost step a ready load provider is never a spell. Treat
            // the click as both switching steps and marking it for overexertion.
            const quickOverexert = computed(() => workspaceMode.value === 'defense' &&
                defenseStep.value === 1 && defensePickMode.value === 'normal' &&
                (!tutorialDefenseHint.value || tutorialDefenseHint.value.canAdvance)
                ? defenseOverexertUnits.value.filter(c => totalCost(c.elements_gain || {}) > 0) : []);
            function defenseCardAttrs(card, skillSlot = false) {
                if (!card || card.is_hidden || card.hidden) return {};
                if (workspaceMode.value === 'pending' && entryDevour.value) {
                    const candidate = pendingCandidateByID(card.instance_id);
                    if (!candidate || candidate.can_select === false) return {};
                    const selected = pendingSelected.value.includes(card.instance_id);
                    return {
                        'data-devour-card': card.instance_id,
                        'data-defense-status': selected ? 'selected' : 'eligible',
                        'aria-pressed': String(selected),
                        'aria-label': [cardTitle(card), tr(selected ? '已选吞噬' : '可吞噬'), entryDevourLabel(candidate)].join(' · '),
                    };
                }
                if (skillSlot && canOpenCardActions.value && canBoostWith(card)) {
                    const boosted = selectedBoostSkills.value.includes(card.instance_id);
                    return {
                        'data-defense-card':card.instance_id, 'data-spell-role':spellRole(card), 'data-role-label':shortRole(card),
                        'data-can-boost':'true', 'aria-pressed':String(boosted),
                        'aria-label':cardTitle(card) + tr(boosted ? ' · 取消强化' : ' · 强化'),
                    };
                }
                const active = workspaceMode.value === 'defense';
                const shortcut = active && quickOverexert.value.some(c=>c.instance_id===card.instance_id);
                const eligible = active && defenseStepCandidates.value.some(e=>e.card.instance_id===card.instance_id);
                const role = active && defenseRole(card.instance_id);
                const selected = !!role;
                return {'data-defense-card':card.instance_id, 'data-defense-status':selected?'selected':eligible?'eligible':null,
                    'data-defense-role':role || null, 'data-spell-role':spellRole(card), 'data-role-label':shortRole(card),
                    'data-quick-overexert':shortcut?'true':null,
                    'data-defense-located':active && locatedDefenseID.value===card.instance_id?'true':null,
                    'aria-label':cardTitle(card)+(selected?tr(' · 已选')+tr(role):eligible?tr(' · 可选'):shortcut?tr(' · 透支'):''), 'aria-pressed': active?String(selected):null};
            }
            const defenseVisibleIDs = computed(()=>new Set([...myUnitCards(),...mySkills.value,...allMyBoundSkills.value,...(myState.value.equipment||[]),...myHand.value].filter(Boolean).map(c=>c.instance_id)));
            const defenseFallback = computed(()=>defenseStepCandidates.value.filter(e=>!defenseVisibleIDs.value.has(e.card.instance_id)));
            const defenseHandPages = computed(()=> [...new Set(defenseStepCandidates.value.map(e=>myHand.value.findIndex(c=>c.instance_id===e.card.instance_id)).filter(i=>i>=0).map(i=>Math.floor(i/fanSize.value)))].filter(p=>p!==currentFanPage.value));
            function defenseNames(ids) { return listNames(ids.map(id => cardTitle(findVisibleCard(id) || defenseCardById(id)) || tr('卡牌'))) || tr('未选'); }
            function defenseLocation(card) {
                const host=ownBindings.value.find(entry=>entry.card.instance_id===card.instance_id)?.host;
                return host ? tr('绑定于 {card}', {card:cardTitle(host)}) : '附属 / 绑定技能';
            }
            async function locateDefenseCards(page=null) {
                const entries=defenseStepCandidates.value.filter(entry=>page===null || Math.floor(myHand.value.findIndex(c=>c.instance_id===entry.card.instance_id)/fanSize.value)===page);
                if (!entries.length) { defenseLocateMessage.value='当前步骤没有可定位的牌'; return; }
                const previous=entries.findIndex(entry=>entry.card.instance_id===locatedDefenseID.value);
                const card=entries[(previous+1)%entries.length].card, id=card.instance_id;
                const handIndex=myHand.value.findIndex(c=>c.instance_id===id);
                const skillPage=ArcaneBattlePresentation.cardPage(mySkillPages.value,id);
                const equipmentPage=ArcaneBattlePresentation.cardPage(myEquipmentPages.value,id);
                if (handIndex>=0) {railTab.value='hand';fanPage.value=Math.floor(handIndex/fanSize.value);}
                else if (skillPage>=0) {selectMySkillPage(skillPage);}
                else if (equipmentPage>=0) {selectMyEquipmentPage(equipmentPage);}
                locatedDefenseID.value=id; previewCard(card);
                if (isTeamMatch.value && handIndex < 0) teamSelectedSeat.value=mySlot.value;
                defenseLocateMessage.value={card, page:handIndex>=0 ? fanPage.value+1 : 0, skillPage, equipmentPage};
                await nextTick();
                const el=[...document.querySelectorAll('[data-defense-card="'+CSS.escape(id)+'"]')].find(node=>node.getClientRects().length);
                el?.scrollIntoView({block:'nearest',inline:'nearest'}); el?.focus({preventScroll:true});
            }
            function revalidateDefenseDraft() {
                defenseBoostSelected.value=defenseBoostSelected.value.filter(id=>availableBoostSkills.value.some(c=>c.instance_id===id));
                if (!defensePowerConsumeCandidates.value.some(c=>c.instance_id===defensePowerConsumeId.value)) defensePowerConsumeId.value='';
                defensePaymentOverride.value=null;
            }
            function goDefenseStep(step) {
                if (actionBusy.value || (step>0 && !hasDefenseSource() && !defenseReactionCard.value)) return;
                if (step === 1 && defenseReactionCard.value) return;
                if (tutorialDefenseHint.value && step >= 2 && !tutorialDefenseHint.value.canAdvance) return;
                if (![0,1,2].includes(step)) return;
                if (step === 0 && defenseReactionCard.value) { resetDefenseDraft(); return; }
                defensePickMode.value='normal'; defenseStep.value=step; revalidateDefenseDraft();
                locatedDefenseID.value=''; defenseLocateMessage.value='';
            }
            function pickDefenseCard(id) {
                if (actionBusy.value || !connected.value || workspaceMode.value!=='defense') return;
                // Picking a main advances to boosts. A repeat click can still
                // withdraw the hand scroll before the defense is submitted.
                if (defenseStep.value === 1 && defensePickMode.value === 'normal' &&
                    defenseMain.value?.kind === 'scroll' && defenseMain.value.id === id) {
                    const scroll = availableDefenseScrolls.value.find(card => card.instance_id === id);
                    if (scroll) toggleDefenseMain('scroll', scroll);
                    return;
                }
                if (quickOverexert.value.some(c=>c.instance_id===id)) goDefenseStep(2);
                const entry=defenseStepCandidates.value.find(e=>e.card.instance_id===id); if(!entry)return;
                const card=entry.card; previewCard(card);
                if (entry.kind === 'reaction') {
                    resetDefenseDraft();
                    defenseReactionCard.value = card;
                    defenseStep.value = 2;
                    return;
                }
                if(entry.kind==='overexert') toggleDefenseOverexert(card);
                if (entry.kind === 'skill' || entry.kind === 'scroll') toggleDefenseMain(entry.kind, card);
                if(entry.kind==='boost') toggleDefenseBoost(card);
                if(entry.kind==='power_consume') {toggleDefensePowerConsume(card);defensePickMode.value='normal';}
                revalidateDefenseDraft();
            }
            function defenseKeydown(event) {
                if (event.target.closest('.field-picks,.choice-guide')) return;
                if (!['Enter',' '].includes(event.key) || workspaceMode.value!=='defense' || event.target.closest('[data-inspect]'))return;
                const el=event.target.closest('[data-defense-card]'); if(!el)return;
                event.preventDefault(); event.stopImmediatePropagation(); pickDefenseCard(el.dataset.defenseCard);
            }

            const availableDefenseSkills = computed(() => {
                if (!showDefenseWindow.value) return [];
                return allMySkills.value.filter(canUseSkillAsDefense);
            });

            function defensePowerConsumeSource() {
                return [...defenseSelected.value, ...defenseScrollSelected.value, ...defenseBoostSelected.value]
                    .map(defensePaymentCardById)
                    .find(card => card?.preparation === 'optional_fire_consume');
            }

            const defensePowerConsumeCandidates = computed(() => {
                if (!showDefenseWindow.value || !hasDefenseSource() || !defensePowerConsumeSource()) return [];
                return myUnitCards().filter(unit => canConsumeForHellRoar(unit) && !defenseOverexertSelected.value.includes(unit.instance_id));
            });

            const availableDefenseScrolls = computed(() => {
                if (!showDefenseWindow.value) return [];
                return myHand.value.filter(card => isSpellScrollItem(card) && card.can_defend);
            });

            const availableReactionSkills = computed(() => {
                if (!showDefenseWindow.value) return [];
                return [
                    ...allMySkills.value,
                    ...(myState.value.equipment || []),
                    ...(myState.value.units || []).flat(),
                ].filter(Boolean).filter(canUseSkillAsReaction);
            });

            const defenseOverexertUnits = computed(() => {
                if (!showDefenseWindow.value || !myState.value.units) return [];
                const units = [];
                for (let col = 0; col < 3; col++) {
                    for (let row = 0; row < 3; row++) {
                        const unit = getMyUnit(col, row);
                        if (unit && unit.instance_id !== defensePowerConsumeId.value && canOverexertForDefense(unit)) units.push(unit);
                    }
                }
                for (const equipment of (myState.value.equipment || [])) {
                    if (equipment && canOverexertForDefense(equipment)) units.push(equipment);
                }
                return units;
            });

            const availableDefenseBoostCandidates = computed(() => {
                if (!showDefenseWindow.value) return [];
                const learnedBoosts = allMySkills.value.filter(s =>
                    canUseSkillAsDefenseBoost(s)
                );
                const scrollBoosts = myHand.value.filter(s =>
                    canUseScrollAsDefenseBoost(s)
                );
                return [...learnedBoosts, ...scrollBoosts];
            });

            const availableBoostSkills = computed(() => {
                return availableDefenseBoostCandidates.value.filter(skill => !isDefenseBoostDisabled(skill));
            });

            const currentDefenseSource = computed(() => {
                const main = defenseMain.value;
                if (!main) return null;
                const choices = main.kind === 'skill' ? availableDefenseSkills.value : availableDefenseScrolls.value;
                return choices.find(card => card.instance_id === main.id) || null;
            });

            function hasDefenseSource() { return !!currentDefenseSource.value; }

            function isDefenseBoostDisabled(skill) {
                const source = currentDefenseSource.value;
                if (!skill || !source || source.instance_id === skill.instance_id || source.can_be_boosted === false) return true;
                return !!source.defense_only_boost_element && !isMatchingDefenseOnlyBoost(skill, source.defense_only_boost_element);
            }

            function isMatchingDefenseOnlyBoost(skill, element) {
                return !!skill.is_defense_only && skill.category === element;
            }

            function canOverexertForDefense(unit) {
                if (tutorial.value && !tutorial.value.allowed?.data?.overexert_ids?.includes(unit?.instance_id)) return false;
                return !!unit && !unit.is_horizontal &&
                    !activeStatus(unit, '眩晕') &&
                    !(unit.statuses?.['冷却'] > 0);
            }

            function defensePaymentCardById(id) {
                return allMySkills.value.find(s => s && s.instance_id === id) || myHand.value.find(c => c && c.instance_id === id) || null;
            }

            function defensePaymentCost(card, kind) {
                if (kind === 'reaction') return reactionActionCost(card);
                if (kind === 'skill') return plannedActionCost([{kind: 'skill', purpose: 'defend', card}]);
                if (kind === 'scroll') return playCost(card);
                if (kind !== 'boost') return {};
                // Price this boost after the main and all earlier uses of one-shot discounts.
                const ids = defenseBoostSelected.value;
                const id = card.instance_id;
                return ArcaneActionCostPlan.planActionCost(
                    defenseCostEntries(ids.includes(id) ? ids : [...ids, id]), myState.value.temp_modifiers, id);
            }

            function splitActionCostCards(ids) {
                const skills = [];
                const cards = [];
                for (const id of ids || []) {
                    const skill = allMySkills.value.find(candidate => candidate?.instance_id === id);
                    if (skill) {
                        skills.push(skill);
                        continue;
                    }
                    const card = myHand.value.find(candidate => candidate?.instance_id === id);
                    if (card) cards.push(card);
                }
                return { skills, cards };
            }

            function plannedActionCost(entries) {
                return ArcaneActionCostPlan.planActionCost(entries, myState.value.temp_modifiers || []);
            }

            function attackActionCost(mainSkill, boostIDs, targetKey) {
                if (!mainSkill) return {};
                if (targetKey === undefined && pendingExtraTargetCast.value?.instance_id === mainSkill.instance_id) {
                    targetKey = ArcaneActionCostPlan.targetCostKey(pendingExtraTargetCast.value);
                }
                const baseCost = myState.value.attack_target_cost_options?.[mainSkill.instance_id]?.[targetKey]
                    || myState.value.attack_target_costs?.[mainSkill.instance_id]?.[targetKey];
                // Allow selection even if the ring's markers are the only
                // affordable path. They are spent only by explicit choice.
                const markers = mainSkill.rainbow_light_markers &&
                    (selectedSkill.value?.instance_id === mainSkill.instance_id ? lightMarkers.value : mainSkill.rainbow_light_markers);
                const boosts = splitActionCostCards(boostIDs);
                return plannedActionCost([
                    isSpellScrollItem(mainSkill)
                        ? { kind: 'card', card: mainSkill }
                        : { kind: 'skill', purpose: 'attack', card: mainSkill, baseCost, lightMarkers:markers },
                    ...boosts.skills.map(card => ({ kind: 'skill', purpose: 'attack_boost', card })),
                    ...boosts.cards.map(card => ({ kind: 'card', card })),
                ]);
            }

            function canPayAttackAction(skill, boostIDs) {
                if (canPayCost(attackActionCost(skill, boostIDs))) return true;
                if (pendingExtraTargetCast.value?.instance_id === skill.instance_id) return false;
                return Object.keys(myState.value.attack_target_costs?.[skill.instance_id] || {})
                    .some(targetKey => canPayCost(attackActionCost(skill, boostIDs, targetKey)));
            }

            function defenseCostEntries(boostIDs) {
                const card = currentDefenseSource.value;
                if (!card) return [];
                const boosts = splitActionCostCards(boostIDs);
                return [
                    defenseMain.value.kind === 'skill' ? { kind: 'skill', purpose: 'defend', card } : { kind: 'card', card },
                    ...boosts.skills.map(card => ({ kind: 'skill', purpose: 'defense_boost', card })),
                    ...boosts.cards.map(card => ({ kind: 'card', card })),
                ];
            }

            function defenseActionCost() {
                return plannedActionCost(defenseCostEntries(defenseBoostSelected.value));
            }

            function reactionActionCost(skill) {
                return plannedActionCost([{ kind: 'skill', purpose: 'reaction', card: skill }]);
            }

            const totalDefenseCost = computed(() => defenseReactionCard.value ? reactionActionCost(defenseReactionCard.value) : defenseActionCost());

            const defenseQuote = computed(() => {
                const selected = defenseOverexertUnits.value.filter(card => defenseOverexertSelected.value.includes(card.instance_id));
                return ArcanePayments.withOverexert(myState.value, selected, calculatePaymentWithAvailable);
            });
            const defenseAvailableElements = computed(() => defenseQuote.value.available);
            const defaultDefensePayment = computed(() => defenseQuote.value.solve(defenseAvailableElements.value, totalDefenseCost.value));
            // Surplus load is discarded. Only different exact spends are a choice,
            // including when a wildcard or restricted arcane is involved.
            const defenseHasPaymentChoice = computed(() => defenseStep.value === 2 &&
                ArcanePayments.analyze(defenseAvailableElements.value, totalDefenseCost.value, defenseQuote.value.solve).kind === 'choice');

            function isSkillReady(skill) {
                return !!skill && !skill.is_horizontal &&
                    !(skill.statuses?.['冷却'] > 0) &&
                    !activeStatus(skill, '石化');
            }

            function canUseSkillAsDefense(skill) {
                if (tutorial.value && !tutorial.value.allowed?.data?.skill_ids?.includes(skill?.instance_id)) return false;
                if (!isSkillReady(skill)) return false;

                return !!skill.can_defend;
            }

            const fullReactionQuote = computed(() =>
                ArcanePayments.withOverexert(myState.value, defenseOverexertUnits.value, calculatePaymentWithAvailable));

            function canUseSkillAsReaction(skill) {
                if (!skill) return false;
                if (!skill.can_react) return false;
                if (skill.type === '技能' && !isSkillReady(skill)) return false;
                if (skill.type !== '技能' && activeStatus(skill, '石化')) return false;
                return fullReactionQuote.value.solve(fullReactionQuote.value.available, reactionActionCost(skill)) !== null;
            }

            function canPaySelectedReaction(skill) {
                return defenseQuote.value.solve(defenseAvailableElements.value, reactionActionCost(skill)) !== null;
            }

            function canUseSkillAsAttackBoost(skill) {
                if (!isSkillReady(skill)) return false;
                return !!skill.can_attack_boost;
            }

            function canUseSkillAsDefenseBoost(skill) {
                if (tutorial.value && !tutorial.value.allowed?.data?.boost_ids?.includes(skill?.instance_id)) return false;
                if (!isSkillReady(skill)) return false;

                return !!skill.can_defense_boost;
            }

            function canUseScrollAsDefenseBoost(scroll) {
                if (!isSpellScrollItem(scroll)) return false;

                if (activeStatus(scroll, '石化')) return false;
                return !!scroll.can_defense_boost;
            }

            function quoteDefense(ids) {
                const main = currentDefenseSource.value;
                if (!main) return null;
                const {skills, cards} = splitActionCostCards(ids);
                const preparation = {};
                if (defensePowerConsumeId.value) {
                    const unit = defensePowerConsumeCandidates.value.find(unit => unit.instance_id === defensePowerConsumeId.value);
                    const source = defensePowerConsumeSource();
                    if (unit && source) preparation[source.instance_id] = totalCost(unit.elements_cost);
                }
                return ArcaneBattlePresentation.defensePower(main, [...skills, ...cards], myState.value.temp_modifiers, preparation);
            }
            const defensePowerPreview = computed(() => quoteDefense(defenseBoostSelected.value));
            const totalDefensePower = computed(() => defensePowerPreview.value?.total ?? 0);

            function defensePower(card) {
                if (currentDefenseSource.value?.instance_id === card?.instance_id && defensePowerPreview.value) {
                    return defensePowerPreview.value.main;
                }
                return Math.max(Number(card?.effective_defense_power ?? card?.next_use_power ?? card?.power ?? 0), 0);
            }

            function defenseBoostPower(card) {
                const id = card?.instance_id;
                if (id && defensePowerPreview.value) {
                    const quote = defenseBoostSelected.value.includes(id) ? defensePowerPreview.value : quoteDefense([...defenseBoostSelected.value, id]);
                    if (quote?.powers[id] != null) return quote.powers[id];
                }
                const mainID = currentDefenseSource.value?.instance_id;
                const paired = card?.effective_defense_boost_power_by_main?.[mainID];
                return Math.max(Number(paired ?? card?.effective_defense_boost_power ?? card?.next_use_power ?? card?.power ?? 0), 0);
            }

            function combatStats(card) {
                if (card?.owner !== mySlot.value || !card?.instance_id || (card.type !== '技能' && !card.is_spell_scroll)) {
                    return ArcaneBattlePresentation.combatStats(card, undefined, pendingSpellView.value);
                }
                let power, attack;
                if (showDefenseWindow.value) {
                    if (currentDefenseSource.value?.instance_id === card.instance_id) power = defensePower(card);
                    else if (defenseBoostSelected.value.includes(card.instance_id) || (defenseStep.value !== 0 && availableBoostSkills.value.some(c => c.instance_id === card.instance_id))) power = defenseBoostPower(card);
                    else if (canUseSkillAsDefense(card) || (card.is_spell_scroll && card.can_defend)) power = defensePower(card);
                } else {
                    power = attackPowerPreview.value?.powers[card.instance_id];
                    if (selectedMainSpell.value?.instance_id === card.instance_id) attack = attackPowerPreview.value?.attack;
                }
                return ArcaneBattlePresentation.combatStats(card, power, pendingSpellView.value, attack);
            }

            const canSubmitDefense = computed(() => {
                if (defenseStep.value !== 2 || (tutorialDefenseHint.value && !tutorialDefenseHint.value.canReview)) return false;
                if (defenseReactionCard.value) return canPaySelectedReaction(defenseReactionCard.value);
                if (!hasDefenseSource() || !defenseSubmission.value) return false;
                if (!defenseBoostSelected.value.every(id => availableBoostSkills.value.some(card => card.instance_id === id))) return false;
                return defaultDefensePayment.value !== null;
            });

            function pendingAttackPower() {
                return pendingSpellView.value?.power || 0;
            }

            function defenseSummaryText() {
                if (defenseReactionCard.value) {
                    if (!canPaySelectedReaction(defenseReactionCard.value)) return '响应费用不足';
                    return defensePaymentValid.value ? '响应费用就绪' : '请调整支付';
                }
                if (!hasDefenseSource()) return '尚未主防';
                if (defaultDefensePayment.value === null) return '元素不足';
                if (!defensePaymentValid.value) return '请调整支付';
                if (defenseNeedsTapCost()) return '确认后需选择消耗的伙伴，再计入额外威力';
                if (defensePowerPreview.value?.pending) return defensePowerPreview.value.pending;
                return totalDefensePower.value >= pendingAttackPower() ? '预计可抵御' : '威力不足';
            }

            function defenseSummaryClass() {
                if ((!hasDefenseSource() && !defenseReactionCard.value) || defenseNeedsTapCost()) return '';
                if (defensePowerPreview.value?.pending) return '';
                if (defenseReactionCard.value) return defensePaymentValid.value ? 'power-win' : 'power-lose';
                return hasDefenseSource() && defensePaymentValid.value && totalDefensePower.value >= pendingAttackPower()
                    ? 'power-win'
                    : 'power-lose';
            }

            function defenseNeedsTapCost() {
                return [...defenseSelected.value, ...defenseScrollSelected.value, ...defenseBoostSelected.value]
                    .some(id => findVisibleCard(id)?.preparation === 'fire_consume');
            }

            function defenseCardById(id) {
                if (!id) return null;
                return [
                    ...availableReactionSkills.value,
                    ...defenseOverexertUnits.value,
                    ...availableDefenseScrolls.value,
                    ...availableDefenseSkills.value,
                    ...defensePowerConsumeCandidates.value,
                    ...availableDefenseBoostCandidates.value,
                    ...availableBoostSkills.value,
                ].find(card => card && card.instance_id === id) || null;
            }

            function toggleDefenseOverexert(unit) {
                const idx = defenseOverexertSelected.value.indexOf(unit.instance_id);
                if (idx >= 0) defenseOverexertSelected.value.splice(idx, 1);
                else defenseOverexertSelected.value.push(unit.instance_id);
                logDefenseSelection('defense_overexert_toggle', unit);
            }

            function toggleDefenseMain(kind, card) {
                const deselect = defenseMain.value?.id === card.instance_id;
                resetDefenseDraft();
                if (!deselect) {
                    defenseMain.value = { kind, id: card.instance_id };
                    defenseStep.value = 1;
                }
                logDefenseSelection('defense_' + kind + '_toggle', card);
            }

            function toggleDefensePowerConsume(unit) {
                defensePowerConsumeId.value = defensePowerConsumeId.value === unit.instance_id ? '' : unit.instance_id;
                logDefenseSelection('defense_power_consume_toggle', unit);
            }

            function toggleDefenseBoost(skill) {
                if (isDefenseBoostDisabled(skill)) {
                    logDefenseSelection('defense_boost_blocked', skill);
                    return;
                }
                const idx = defenseBoostSelected.value.indexOf(skill.instance_id);
                if (idx >= 0) {
                    defenseBoostSelected.value.splice(idx, 1);
                } else {
                    defenseBoostSelected.value.push(skill.instance_id);
                }
                logDefenseSelection('defense_boost_toggle', skill);
            }

            function logDefenseSelection(message, card = null) {
                sendClientLog('info', message, {
                    card: card ? { instance_id: card.instance_id, number: card.number, name: card.name } : null,
                    defense_selected: [...defenseSelected.value],
                    defense_scroll_selected: [...defenseScrollSelected.value],
                    defense_boost_selected: [...defenseBoostSelected.value],
                    defense_overexert_selected: [...defenseOverexertSelected.value],
                    defense_power_consume_id: defensePowerConsumeId.value || '',
                    can_submit_defense: canSubmitDefense.value,
                    total_defense_cost: totalDefenseCost.value,
                    defense_available_elements: defenseAvailableElements.value,
                    total_defense_power: totalDefensePower.value,
                    pending_spell_power: pendingAttackPower(),
                });
            }

            function reactSpell(skill) {
                if (!canUseSkillAsReaction(skill)) {
                    addLog('无法响应该法术');
                    return;
                }
                if (!canPaySelectedReaction(skill)) {
                    addLog('响应费用不足，请先选择透支单位');
                    return;
                }
                sendPaidAction('react_spell', { instance_id: skill.instance_id, overexert_ids: [...defenseOverexertSelected.value] }, reactionActionCost(skill), `响应 ${skill.name}`, null, defenseQuote.value);
                addLog('响应 {card}', {card:logCard(skill)});
            }

            const defensePaymentOverride = ref(null);
            const defensePaymentKey = computed(() => JSON.stringify([gameState.value?.revision, totalDefenseCost.value, defenseAvailableElements.value, defenseSelected.value, defenseScrollSelected.value, defenseBoostSelected.value, defenseOverexertSelected.value]));
            const defensePaymentPlan = computed(() => defensePaymentOverride.value?.key === defensePaymentKey.value ? defensePaymentOverride.value.payment : defaultDefensePayment.value || {});
            const defensePaymentValid = computed(() => isExactPaymentForCost(defensePaymentPlan.value,totalDefenseCost.value,defenseQuote.value.solve) && ELEMENT_ORDER.every(e=>(defensePaymentPlan.value[e]||0)<=(defenseAvailableElements.value[e]||0)));
            function adjustDefensePayment(elem,delta) {
                const p={...defensePaymentPlan.value};
                p[elem]=Math.max(0,Math.min(defenseAvailableElements.value[elem]||0,(p[elem]||0)+delta));
                defensePaymentOverride.value={key:defensePaymentKey.value,payment:p};
            }
            function resetDefenseDraft() {
                defenseStep.value=0; defensePickMode.value='normal'; defenseReactionCard.value=null;
                defenseMain.value=null; defenseBoostSelected.value=[]; defenseOverexertSelected.value=[]; defensePowerConsumeId.value=''; defensePaymentOverride.value=null;
            }
            function submitDefend() {
                if (actionBusy.value) return;
                if (!ownsDefenseWindow.value && !defenseReactionCard.value) return;
                if (!canSubmitDefense.value || !defensePaymentValid.value) {
                    addLog(hasDefenseSource() || defenseReactionCard.value ? '请核对防御牌和支付的元素' : '请选择 1 张主防牌');
                    logDefenseSelection('defense_submit_blocked');
                    return;
                }
                if (defenseReactionCard.value) {
                    sendAction('react_spell', {instance_id:defenseReactionCard.value.instance_id,overexert_ids:[...defenseOverexertSelected.value],payment:{...defensePaymentPlan.value}},null,true);
                    return;
                }
                const data = {
                    ...defenseSubmission.value,
                    overexert_ids: [...defenseOverexertSelected.value],
                };
                setOptionalSpellConsume(data, defensePowerConsumeSource(), defensePowerConsumeId.value);
                sendAction('defend', {...data,payment:{...defensePaymentPlan.value}},null,true);
            }

            function noDefend() { sendAction('no_defend', {}); }
            function delegateDefense() { sendAction('delegate_defense', {}, null, true); }
            function resumeTeamTurn() { sendAction('resume_turn', {}, null, true); }
            const teamReactions = computed(() => {
                if (!isTeamMatch.value || isSpectator || showDefenseWindow.value) return [];
                const ids = gameState.value?.team_reaction_ids || [];
                return ids.map(findVisibleCard).filter(card => card && canPayCost(reactionActionCost(card)));
            });
            function teamReact(card) {
                sendPaidAction('react_spell', {instance_id:card.instance_id}, reactionActionCost(card), `响应 ${card.name}`);
            }

            // Pending action selection
            const pendingSelected = ref([]);
            const pendingDeckOrder = ref([]);
            const pendingDeckBottom = ref([]);
            const pendingDeckKey = ref('');
            const pendingOverexertSelected = ref([]);

            const pendingAction = computed(() => gameState.value?.pending_action || null);
            function pendingPlayerID(action) {
                if (!action || action.player_id === undefined || action.player_id === null) return null;
                const id = Number(action.player_id);
                return Number.isFinite(id) ? id : null;
            }
            const isOwnPendingAction = computed(() =>
                !isSpectator &&
                pendingAction.value != null &&
                (pendingPlayerID(pendingAction.value) === null || pendingPlayerID(pendingAction.value) === mySlot.value)
            );
            const showPendingAction = computed(() => isOwnPendingAction.value);
            const expandedChoice = ref(null);
            const listChoices = ref(false);
            const directChoice = computed(() => workspaceMode.value === 'pending' && !tutorial.value &&
                ArcaneBoardChoices.immediate(pendingAction.value));
            const optionDecision = computed(() => {
                const action = pendingAction.value;
                return workspaceMode.value === 'pending' && action?.ui?.kind === 'selection' &&
                    !!action.candidates?.length && action.candidates.every(ArcaneBoardChoices.isOption);
            });
            const choiceSource = computed(() => {
                const action = pendingAction.value;
                if (workspaceMode.value !== 'pending' || !action) return null;
                if (optionDecision.value) {
                    const id = action.candidates[0].source_instance_id;
                    if (id && action.candidates.every(c=>c.source_instance_id===id)) return findVisibleCard(id);
                }
                return action.ui?.source_id ? findVisibleCard(action.ui.source_id) : null;
            });
            const replacing = computed(() => {
                if (workspaceMode.value==='skill') return skillReplaceRequest.value;
                if (workspaceMode.value==='equipment') return equipmentReplaceRequest.value;
                return null;
            });
            const replacementCards = computed(() => {
                if (!replacing.value) return [];
                return workspaceMode.value==='skill' ? replaceableSkills.value : replaceableEquipment.value;
            });
            // Only hide a list for cards that actually have a clickable slot on
            // the current page. A bound skill, graveyard or hidden hand needs a fallback.
            const visibleAnchors = computed(() => {
                const keys = new Set();
                const add = card=>{if (card?.instance_id) keys.add(card.instance_id);};
                function boardCellsFor(board, seat) {
                    if (board?.defeated) return;
                    for (let col=0;col<3;col++) for (let row=0;row<3;row++) {
                        keys.add(ArcaneBoardChoices.cellKey(seat,col,row));
                        add(board?.units?.[col]?.[row]);
                    }
                }
                if (isTeamMatch.value) {
                    for (const board of teamBoards.value) {
                        boardCellsFor(board,board.player_id);
                        if (!board.defeated) for (const lane of [board.skills,board.equipment,board.bound]) lane?.forEach(add);
                    }
                } else {
                    boardCellsFor(myState.value,myBoardOwnerID());
                    boardCellsFor(opponent.value,opponentBoardOwnerID());
                    for (const page of [mySkillPage.value,myEquipmentPage.value,opponentSkillPage.value,opponentEquipmentPage.value])
                        for (const e of page.entries) add(e.card);
                }
                return keys;
            });
            const fieldOnly = computed(()=>{
                if (replacing.value) return replacementCards.value.length>0 &&
                    replacementCards.value.every(c=>visibleAnchors.value.has(c.instance_id));
                if (!fieldDecision.value || pendingCanOverexert() || isDeckReorderPending()) return false;
                if (!['selection','allocation'].includes(pendingAction.value.ui?.kind)) return false;
                const represented = new Set();
                for (const [anchor,values] of choiceGroups.value) {
                    if (!visibleAnchors.value.has(anchor)) return false;
                    // A cell action and a card action can point to the same host.
                    if (anchor.startsWith('cell/')) {
                        const [,owner,col,row]=anchor.split('/');
                        const unit=targetBoard(+owner)?.units?.[col]?.[row];
                        if (choiceGroups.value.has(unit?.instance_id)) return false;
                    }
                    for (const c of values) represented.add(c.instance_id);
                }
                return pendingAction.value.candidates.every(c=>represented.has(c.instance_id));
            });
            const replacementName = computed(() => {
                const id = replacing.value?.replaceId;
                return id && replacementCards.value.find(c=>c.instance_id===id)?.name;
            });
            const choiceGroups = computed(() => workspaceMode.value === 'pending' && !tutorial.value && !entryDevour.value ?
                ArcaneBoardChoices.index(pendingAction.value, mySlot.value, isTeamMatch.value) : new Map());
            const reactions = computed(() => workspaceMode.value === 'defense' && defenseStep.value === 0 &&
                !isSpectator && !tutorial.value ? availableReactionSkills.value : []);
            const fieldDecision = computed(() => {
                for (const id of choiceGroups.value.keys()) {
                    if (id.startsWith('cell/') || findVisibleCard(id)) return true;
                }
                return false;
            });
            const choiceSummary = computed(() => pendingSelected.value.map(id => {
                const c = pendingCandidateByID(id);
                if (!c) return '';
                if (c.zone === 'unit_position' || c.area_origin) return pendingPositionLabel(c);
                const d=ArcaneBoardChoices.describe(c,pendingAction.value.ui||{},null,costLabel);
                const target=findVisibleCard(c.source_instance_id || id);
                if (d.danger) return (cardTitle(target) || choiceName(c))+tr(' · 支付后死亡（护盾无效）');
                return target && (c.load_element || c.zone==='choice' || c.preview_cost || c.action_label || pendingAction.value.ui?.verb)
                    ? choiceName(target)+' · '+tr(d.label) : choiceName(c);
            }).filter(Boolean).join(I.english() ? ', ' : '、'));
            function cancelActivation(){
                if (pendingAction.value?.ui?.cancel_activation && workspaceMode.value==='pending' && !actionBusy.value)
                    sendAction('resolve_action',{cancel_activation:true});
            }
            function activatePick(item){
                if (actionBusy.value || !connected.value) return;
                if (item.consumeId) {
                    if (workspaceMode.value==='scroll_consume') {
                        const unit = flameArrayConsumeCandidates.value.find(c=>c.instance_id===item.consumeId);
                        if (unit) selectFlameArrayCompanion(unit);
                    }
                } else if (item.square) {
                    chooseSquareArea(item.square);
                } else if (item.replaceId && replacing.value) {
                    if (replacementCards.value.some(c=>c.instance_id===item.replaceId))
                        replacing.value.replaceId = replacing.value.replaceId===item.replaceId ? '' : item.replaceId;
                } else if (item.reaction) {
                    if (!reactions.value.some(c=>c.instance_id===item.reaction)) return;
                    defensePickMode.value='reaction';
                    pickDefenseCard(item.reaction);
                } else if (workspaceMode.value==='pending' && pendingCandidateByID(item.candidate.instance_id)===item.candidate) {
                    togglePendingSelect(item.candidate);
                }
                expandedChoice.value=null;
            }
            const flameArraySource = computed(() => {
                const selected = selectedSpellScrollConsumeId.value;
                return flameArrayConsumeCandidates.value.find(c=>c.instance_id===(selected || hoverCard.value?.instance_id));
            });
            function fieldPicks(card,owner,col,row){
                const sq=squareAreaRequest.value;
                if (workspaceMode.value==='square' && sq?.owner===owner) {
                    const origin=squareOptionAt(sq,col,row);
                    return origin ? [{square:origin,label:'选方阵',title:origin.label,preview:()=>{sq.preview=origin;}}] : [];
                }
                if (workspaceMode.value==='scroll_consume' && card && owner===mySlot.value && canConsumeForFlameArray(card)) {
                    const selected=selectedSpellScrollConsumeId.value===card.instance_id;
                    const label=tr(selected?'✓ 已选':'消耗')+tr(' · 威力 +')+totalCost(card.elements_cost || {});
                    return [{consumeId:card.instance_id, selected, title:card.name, label, preview:()=>previewCard(card)}];
                }
                if (card && replacing.value && replacementCards.value.some(c=>c.instance_id===card.instance_id)) {
                    const selected=replacing.value.replaceId===card.instance_id;
                    return [{replaceId:card.instance_id,selected,label:selected?'✓ 替换':'替换',title:card.name}];
                }
                const reaction=card && reactions.value.find(r=>r.instance_id===card.instance_id);
                if (reaction) return [{label:reaction.reaction_label || '响应', reaction:reaction.instance_id, title:reaction.name}];
                const cells=owner!=null && choiceGroups.value.get(ArcaneBoardChoices.cellKey(owner,col,row));
                const options=cells || (card && choiceGroups.value.get(card.instance_id));
                if (!options) return [];
                return options.map(c=>{
                    const item=ArcaneBoardChoices.describe(c,pendingAction.value.ui||{},card,costLabel);
                    if (pendingAction.value.type==='spell_support') item.label=c.name;
                    if (typeof c.is_main==='boolean') item.label=tr(c.is_main?'主法术':'强化')+' · '+c.power+' '+tr('威');
                    if (c.area_origin) {
                        item.preview=()=>{pendingAreaHover.value=c;};
                        item.clearPreview=()=>{if (pendingAreaHover.value===c) pendingAreaHover.value=null;};
                    }
                    if (!item.preview && card) item.preview=()=>previewCard(card);
                    const index=pendingSelected.value.indexOf(c.instance_id);
                    item.selected=index>=0;
                    item.title=c.zone==='unit_position' || c.area_origin ? pendingPositionLabel(c) : card?.is_hidden?'盖牌':card?.name || c.name;
                    if (item.selected) item.label=(pendingAction.value.max_select>1 ? (index+1)+' · ' : '✓ ')+item.label;
                    if (pendingAction.value.ui?.kind === 'allocation') item.label = item.selected ? '取消分配' : '分配';
                    return item;
                });
            }
            function openChoice(items){
                expandedChoice.value=items;
                if (mobileViewport.matches) openMobileSection('decision');
                nextTick(()=>document.querySelector('#decision .target-options button')?.focus({preventScroll:false}));
            }
            watch([workspaceMode,()=>gameState.value?.revision],()=>{
                expandedChoice.value=null; listChoices.value=false; pendingAreaHover.value=null;
            });
            const entryDevour = computed(() => ArcaneActionCostPlan.entryDevourQuote(pendingAction.value, pendingSelected.value));
            function adjustAllocation(id, delta) {
                if (actionBusy.value || !pendingSelected.value.includes(id) || pendingAction.value?.ui?.kind !== 'allocation') return;
                const amount = Number(allocationAmounts.value[id] || 0) + delta;
                if (amount <= 0) togglePendingSelect(pendingCandidateByID(id));
                else if (amount <= pendingAction.value.ui.total) allocationAmounts.value[id] = amount;
            }
            const allocatedTotal = computed(() => pendingSelected.value.reduce((n,id)=>n+Number(allocationAmounts.value[id] || 0),0));
            const pendingSelectionValid = computed(() => {
                const action = pendingAction.value;
                if (!action) return false;
                if (tutorial.value && tutorial.value.allowed?.data?.selected?.length !== pendingSelected.value.length) return false;
                if (entryDevour.value) return entryDevour.value.valid;
                if (action.ui?.kind === 'allocation' && pendingSelected.value.length &&
                    (allocatedTotal.value !== action.ui.total || pendingSelected.value.some(id =>
                        !Number.isInteger(allocationAmounts.value[id]) || allocationAmounts.value[id] < 1))) return false;
                return !(pendingSelected.value.length < action.min_select || pendingSelected.value.length > action.max_select);
            });

            function entryDevourLabel(candidate) {
                const parts = Object.entries(candidate.devour_contribution || {}).map(([key, amount]) =>
                    `${devourValueName(key)} ${amount}`
                );
                if (entryDevour.value.needsPosition && candidate.entry_opens_position) parts.push('可腾出位置');
                return parts.join(' · ') || zoneLabel(candidate.zone);
            }

            const entryDevourProgress = computed(() => {
                if (!entryDevour.value) return '';
                const { requirement, total, needsPosition, missingPosition } = entryDevour.value;
                const progress = devourProgressText(requirement, total, pendingSelected.value.length, pendingAction.value.max_select);
                if (!needsPosition) return progress;
                return progress + tr(missingPosition ? ' · 还需腾出入场位置' : ' · 可腾出入场位置');
            });
            const isCounterPending = () => pendingAction.value?.type === 'counter_trigger';
            const pendingCanOverexert = () => !!pendingAction.value?.can_overexert;

            const pendingOverexertUnits = computed(() => {
                if (!pendingCanOverexert() || !myState.value.units) return [];
                const units = [];
                const selectedCounter = new Set(pendingSelected.value);
                for (let col = 0; col < 3; col++) {
                    for (let row = 0; row < 3; row++) {
                        const unit = getMyUnit(col, row);
                        if (unit && canOverexertForDefense(unit)) units.push(unit);
                    }
                }
                for (const equipment of (myState.value.equipment || [])) {
                    if (equipment && canOverexertForDefense(equipment) && !selectedCounter.has(equipment.instance_id)) units.push(equipment);
                }
                return units;
            });

            function togglePendingOverexert(unit) {
                const idx = pendingOverexertSelected.value.indexOf(unit.instance_id);
                if (idx >= 0) pendingOverexertSelected.value.splice(idx, 1);
                else pendingOverexertSelected.value.push(unit.instance_id);
            }

            function isDeckReorderPending() {
                return pendingAction.value?.ui?.kind === 'reorder';
            }

            function ensurePendingDeckOrder() {
                if (!isDeckReorderPending()) return;
                const ids = (pendingAction.value?.candidates || []).map(candidate => candidate.instance_id);
                const key = `${pendingAction.value?.type || ''}:${ids.join('|')}`;
                if (pendingDeckKey.value === key) return;
                pendingDeckKey.value = key;
                pendingDeckOrder.value = [...ids];
                pendingDeckBottom.value = [];
                pendingSelected.value = pendingSelected.value.filter(id => ids.includes(id));
            }

            function resetPendingSelectionState() {
                pendingSelected.value = [];
                pendingDeckOrder.value = [];
                pendingDeckBottom.value = [];
                pendingDeckKey.value = '';
                pendingOverexertSelected.value = [];
            }

            function pendingCandidateByID(id) {
                return (pendingAction.value?.candidates || []).find(candidate => candidate.instance_id === id);
            }

            const triggerSequence = computed(() => pendingSelected.value.map(pendingCandidateByID).filter(Boolean));
            function resetTriggerOrder() {
                pendingSelected.value = pendingAction.value.candidates.map(c => c.instance_id);
            }
            function moveTrigger(index, step) {
                const next = index + step;
                const order = pendingSelected.value;
                if (actionBusy.value || index < 0 || index >= order.length || next < 0 || next >= order.length) return;
                const [id] = order.splice(index, 1);
                order.splice(next, 0, id);
            }
            const loadPartners = computed(() => {
                const action = pendingAction.value;
                if (action?.ui?.kind !== 'load_distribution' || pendingSelected.value.length !== 2) return [];
                return pendingSelected.value.map(id => action.candidates.find(c => c.instance_id === id)).filter(Boolean);
            });
            function partnerLoad(partner, elem) {
                return loadDistribution.value[partner.instance_id]?.[elem] ?? partner.elements_gain?.[elem] ?? 0;
            }
            const sharedElements = computed(() => ELEMENT_ORDER.filter(elem =>
                loadPartners.value.some(partner => partner.elements_gain?.[elem] > 0)));
            function canTransferLoad(source, elem) {
                return partnerLoad(source, elem) > (source.fixed_load?.[elem] || 0);
            }
            function transferLoad(elem, from) {
                const source = loadPartners.value[from], target = loadPartners.value[1 - from];
                if (!source || !target || !canTransferLoad(source, elem)) return;
                setLoadDistribution(source.instance_id, elem, partnerLoad(source, elem) - 1);
                setLoadDistribution(target.instance_id, elem, partnerLoad(target, elem) + 1);
            }

            function pendingCandidateDetail(candidate) {
                if (!candidate) return '';
                const parts = [];
                if (candidate.number) {
                    const current = findVisibleCard(candidate.instance_id);
                    const card = current?.number === candidate.number ? current : candidate;
                    const stats = ArcaneBattlePresentation.combatStats(card, typeof candidate.is_main === 'boolean' ? candidate.power : undefined, pendingSpellView.value);
                    if (typeof candidate.is_main === 'boolean') parts.push(tr(candidate.is_main ? '主法术' : '强化法术'));
                    parts.push(...stats.map(stat => stat.title));
                }
                if (candidate.number && typeof candidate.position?.col === 'number' && typeof candidate.position?.row === 'number') {
                    parts.push(boardCoordinate(candidate.position.col, candidate.position.row));
                }
                if (!candidate.side && candidate.owner !== undefined) parts.unshift(pendingContextPlayerLabel(candidate.owner));
                if (candidate.current_life >= 0) parts.push(tr('血') + ` ${candidate.current_life}`);
                if (candidate.is_horizontal === false) parts.push(tr('竖置'));
                parts.push(...statusEntries(candidate, 0).map(status => status.label));
                return parts.join(' · ');
            }

            function pendingConfirmLabel() {
                if (pendingAction.value?.type === 'ice_dissolve_boost') return pendingSelected.value.length ? '追加强化' : '结束强化';
                if (pendingAction.value?.ui?.life_payment && (pendingSelected.value.length || pendingAction.value.min_select > 0)) return '确认支付';
                if (entryDevour.value) return '确认吞噬';
                if (pendingAction.value?.ui?.cancel_activation && pendingSelected.value.length) return '确认发动';
                if (pendingAction.value?.max_select === 0 && !isDeckReorderPending()) return '确认';
                if (!pendingSelected.value.length && pendingAction.value?.min_select === 0 && !isDeckReorderPending()) return '跳过';
                return '确认选择';
            }

            function pendingContextPlayerLabel(playerID) {
                if (playerID === undefined || playerID === null) return '';
                const id = Number(playerID);
                if (!Number.isFinite(id)) return '';
                if (isSpectator || isTeamMatch.value) return boardName(id);
                if (id === mySlot.value) return tr('你');
                if (id === 1 - mySlot.value) return tr('对手');
                return tr('玩家{seat}', {seat:id+1});
            }

            function pendingContextCardLabel(card, playerID) {
                if (!card) return '';
                const owner = pendingContextPlayerLabel(playerID);
                const name = cardTitle(card) || card.number || card.instance_id || tr('未知卡牌');
                return owner ? owner + (I.english() ? ' · ' : '的') + name : name;
            }

            function pendingContextText() {
                const ctx = pendingAction.value?.context;
                if (!ctx) return '';
                const parts = [];
                if (ctx.trigger_label) parts.push(tr(ctx.trigger_label));
                if (ctx.source) parts.push(tr('来源') + ` ${pendingContextCardLabel(ctx.source, ctx.source_player)}`);
                if (ctx.target) parts.push(tr('目标') + ` ${pendingContextCardLabel(ctx.target, ctx.target_player)}`);
                if (ctx.draw_count) parts.push(tr('抽 {n} 张', {n:ctx.draw_count}));
                if (Number.isFinite(ctx.power) && pendingAction.value.type !== 'ice_dissolve_boost') parts.push(tr('威力') + ` ${ctx.power}`);
                if (ctx.spell_target && !ctx.target) {
                    const targetType = ctx.spell_target.type || '';
                    if (targetType === 'hero') parts.push(tr('目标 人物'));
                    else if (ctx.spell_target.position) {
                        const pos = ctx.spell_target.position;
                        parts.push(tr('目标') + ` ${boardCoordinate(pos.col, pos.row)}`);
                    }
                }
                return parts.join(' · ');
            }

            function pendingOrderedCandidates() {
                if (tutorial.value && tutorial.value.allowed?.action === 'resolve_action') return (pendingAction.value?.candidates || []).filter(card => tutorial.value.allowed.data.selected?.includes(card.instance_id));
                if (!isDeckReorderPending()) return pendingAction.value?.candidates || [];
                ensurePendingDeckOrder();
                const ordered = pendingDeckOrder.value
                    .map(id => pendingCandidateByID(id))
                    .filter(Boolean);
                const seen = new Set(ordered.map(candidate => candidate.instance_id));
                for (const candidate of pendingAction.value?.candidates || []) {
                    if (!seen.has(candidate.instance_id)) ordered.push(candidate);
                }
                return ordered;
            }

            function pendingCandidatePosition(candidate) {
                if (!candidate) return null;
                const raw = candidate.position;
                if (raw && typeof raw === 'object') {
                    const col = Number(raw.col ?? raw.Col);
                    const row = Number(raw.row ?? raw.Row);
                    if (Number.isInteger(col) && Number.isInteger(row)) return { col, row };
                }
                const match = String(candidate.instance_id || '').match(/^pos:(\d+):(\d+)$/);
                if (!match) return null;
                return { col: Number(match[1]), row: Number(match[2]) };
            }

            function isPendingPositionCandidate(candidate) {
                return candidate?.zone === 'unit_position' || !!candidate?.area_origin || !!pendingCandidatePosition(candidate);
            }

            function pendingPositionLabel(candidate) {
                const owner = pendingPositionOwner(candidate);
                const board = owner != null ? displayBoard(owner) : tr(pendingPositionSide(candidate) === 'enemy' ? '敌方' : '己方');
                const pos = pendingCandidatePosition(candidate);
                if (candidate.area_origin) {
                    const center = candidate.position && pos ? tr(' · 落点 {position}', {position:boardCoordinate(pos.col, pos.row)}) : '';
                    return `${board} · ${ArcaneBoardView.squareLabel(candidate.area_origin)}${center}`;
                }
                if (!pos) return choiceName(candidate) || tr('位置');
                return `${board} · ${boardCoordinate(pos.col, pos.row)}`;
            }
            function pendingPositionOwner(candidate) {
                return candidate?.target_owner ?? candidate?.owner ?? candidate?.owner_id ?? candidate?.player_id;
            }
            function pendingPositionSide(candidate) {
                const owner = pendingPositionOwner(candidate);
                return owner != null ? boardSide(owner) : candidate?.side === 'enemy' ? 'enemy' : 'own';
            }

            function pendingPositionCells(candidate) {
                if (candidate.area_origin) {
                    return boardCells(pendingPositionSide(candidate), ArcaneBoardView.square(candidate.area_origin), pendingAction.value?.context?.center ?? candidate.position);
                }
                const pos = pendingCandidatePosition(candidate);
                return boardCells(pendingPositionSide(candidate), pos ? [pos] : []);
            }

            function isPendingBottom(id) {
                ensurePendingDeckOrder();
                return pendingDeckBottom.value.includes(id);
            }

            function movePendingCandidate(id, direction) {
                ensurePendingDeckOrder();
                const idx = pendingDeckOrder.value.indexOf(id);
                const next = idx + direction;
                if (idx < 0 || next < 0 || next >= pendingDeckOrder.value.length) return;
                const order = [...pendingDeckOrder.value];
                [order[idx], order[next]] = [order[next], order[idx]];
                pendingDeckOrder.value = order;
            }

            function togglePendingBottom(id) {
                ensurePendingDeckOrder();
                if (pendingSelected.value.includes(id)) return;
                const idx = pendingDeckBottom.value.indexOf(id);
                if (idx >= 0) {
                    pendingDeckBottom.value.splice(idx, 1);
                } else {
                    pendingDeckBottom.value.push(id);
                }
            }

            function pendingTopOrder() {
                ensurePendingDeckOrder();
                return pendingDeckOrder.value.filter(id => !pendingSelected.value.includes(id) && !pendingDeckBottom.value.includes(id));
            }

            function pendingBottomOrder() {
                ensurePendingDeckOrder();
                return pendingDeckOrder.value.filter(id => !pendingSelected.value.includes(id) && pendingDeckBottom.value.includes(id));
            }

            function togglePendingSelect(candidate) {
                if (!candidate || actionBusy.value || !connected.value || workspaceMode.value !== 'pending' ||
                    pendingCandidateByID(candidate.instance_id) !== candidate) return;
                if (tutorial.value && !tutorial.value.allowed?.data?.selected?.includes(candidate?.instance_id)) return;
                if (candidate.can_select === false) return;
                if (candidate.area_origin) pendingAreaHover.value=null;
                const id = candidate.instance_id;
                if (directChoice.value) {
                    pendingSelected.value = [id];
                    submitPendingAction();
                    return;
                }
                const idx = pendingSelected.value.indexOf(id);
                if (idx >= 0) {
                    if (pendingAction.value?.ui?.kind === 'load_distribution') loadDistribution.value = {};
                    pendingSelected.value.splice(idx, 1);
                } else {
                    if (pendingAction.value?.ui?.unique_by === 'side' && candidate.side) {
                        const existingSameSide = pendingSelected.value.find(selectedID => {
                            const selected = pendingAction.value.candidates.find(c => c.instance_id === selectedID);
                            return selected?.side === candidate.side;
                        });
                        if (existingSameSide) pendingSelected.value = pendingSelected.value.filter(old=>old!==existingSameSide);
                    }
                    if (pendingAction.value?.ui?.kind === 'allocation') allocationAmounts.value[id] = 1;
                    const max = pendingAction.value?.max_select || 1;
                    if (max === 1) {
                        pendingSelected.value = [id];
                    } else if (pendingSelected.value.length < max) {
                        pendingSelected.value.push(id);
                    }
                }
            }

            function submitPendingAction() {
                if (!pendingAction.value) {
                    sendClientLog('warn', 'submit_pending_without_action', {
                        phase: gameState.value?.phase || '',
                        my_slot: mySlot.value,
                    });
                    return;
                }
                if (!pendingSelectionValid.value) return;
                sendClientLog('info', 'pending_selection_submitted', { type: pendingAction.value.type, count: pendingSelected.value.length });
                const payload = { selected: [...pendingSelected.value] };
                if (pendingAction.value.ui?.kind === 'trigger_order') return sendAction('resolve_action', payload);
                if (pendingAction.value.ui?.kind === 'load_distribution') {
                    payload.load_distribution = Object.fromEntries(loadPartners.value.map(c => [
                        c.instance_id, { ...c.elements_gain, ...loadDistribution.value[c.instance_id] }
                    ]));
                }
                if (pendingAction.value.ui?.kind === 'allocation') payload.allocations = Object.fromEntries(pendingSelected.value.map(id => [id, Number(allocationAmounts.value[id] || 0)]));
                if (pendingAction.value.ui?.kind === 'resource_distribution') {
                    payload.payments = pendingSelected.value.flatMap(id => Object.entries(loadDistribution.value[id] || {}).filter(([,n])=>Number(n)>0).map(([resource,n])=>({instance_id:id, amount:Number(n), mode:resource==='life'?'life':'load', ...(resource==='life'?{}:{element:resource})})));
                    const total = payload.payments.reduce((sum,p)=>sum+p.amount,0);
                    if (total > pendingAction.value.ui.max_total || payload.payments.some(p=> !Number.isInteger(p.amount) || p.amount<1)) { decisionError.value = '请检查分配数量，不得超过总上限'; return; }
                    for (const p of payload.payments) {
                        const c = pendingAction.value.candidates.find(c=>c.instance_id===p.instance_id);
                        const capacity = p.mode==='life' ? Math.max(0,Number(c.current_life)) : Number(c.payable_load?.[p.element] || 0);
                        if (p.amount > capacity) { decisionError.value = '所选单位没有足够的可支付负载或生命'; return; }
                    }
                    if (pendingSelected.value.some(id=>!payload.payments.some(p=>p.instance_id===id))) { decisionError.value='请为所选单位填写支付资源，或取消选择该单位'; return; }
                }
                if (isDeckReorderPending()) {
                    payload.top_order = pendingTopOrder();
                    payload.bottom_order = pendingBottomOrder();
                }
                if (pendingCanOverexert()) {
                    payload.overexert_ids = [...pendingOverexertSelected.value];
                }
                const cost = pendingSelectionCost();
                const context = pendingAction.value.context || {};
                const selected = pendingOverexertUnits.value.filter(card => pendingOverexertSelected.value.includes(card.instance_id));
                // An explicit allocation pool already includes the arcane in that payment.
                const pool = context.payment_available ? {...context.payment_available} : myState.value.elements;
                const strict = context.payment_available ? Number(context.payment_strict_arcane || 0) : myState.value.strict_arcane;
                if (context.payment_available && strict) pool.无 = Math.max(0, (pool.无 || 0) - strict);
                const quote = ArcanePayments.withOverexert(myState.value, selected, calculatePaymentWithAvailable, pool, strict);
                sendPaidAction('resolve_action', payload, cost, pendingAction.value.prompt, null, quote);
                // Keep the draft until an authoritative state transition.
            }

            function pendingRequiresPaymentChoice() {
                return totalCost(pendingSelectionCost()) > 0 && !pendingCanOverexert();
            }

            function pendingSelectionCost() {
                if (!pendingSelected.value.length) return {};
                if (pendingAction.value.type === 'ice_dissolve_boost') {
                    const chosen = pendingAction.value.candidates.find(c => c.instance_id === pendingSelected.value[0]);
                    return ArcaneActionCostPlan.constrain(chosen?.payment_cost_options || chosen?.payment_cost || {}, chosen);
                }
                const costs = pendingSelected.value.map(id=>pendingAction.value.candidates.find(c=>c.instance_id===id)?.payment_cost).filter(Boolean);
                if (!costs.length) return pendingAction.value.cost_options || pendingAction.value.cost || {};
                const total = {};
                for (const cost of costs) for (const [elem,n] of Object.entries(cost)) total[elem]=(total[elem]||0)+n;
                return total;
            }

            function zoneLabel(zone) {
                return {
                    hand: '手牌',
                    equipment: '装备',
                    skill: '技能',
                    unit: '战场',
                    deck: '卡组',
                    graveyard: '弃牌堆',
                    exile: '移出游戏',
                    field: '场上',
                    unit_position: '战场',
                    bound_skill: '绑定技能',
                }[zone] || '';
            }

            // Ability functions
            function canUsePerTurn(unit) {
                if (tutorial.value) return false;
                if (!unit || !unit.has_per_turn || unit.per_turn_blocked) return false;
                if (activeStatus(unit, '石化')) return false;
                if (unit.per_turn_requires_tap && (unit.is_horizontal || activeStatus(unit, '眩晕') || unit.statuses?.['冷却'] > 0)) return false;
                const limit = unit.per_turn_limit || 1;
                return unit.per_turn_unlimited || (unit.used_this_turn || 0) < limit;
            }

            function canUseUltimate(unit) {
                if (tutorial.value && (!tutorialAllows('use_ability', unit) || tutorial.value.allowed.data.ability_type !== 'ultimate')) return false;
                if (!unit || !unit.has_ultimate || unit.ultimate_blocked) return false;
                if (activeStatus(unit, '石化')) return false;
                if (unit.ultimate_requires_tap && (unit.is_horizontal || activeStatus(unit, '眩晕') || unit.statuses?.['冷却'] > 0)) return false;
                return !unit.ultimate_used;
            }

            const commandChecks = {
                consume:canConsumeUnit, attack:canAttackWith, cast:canCastSkill,
                per_turn:canUsePerTurn, ultimate:canUseUltimate,
            };
            function commandReason(card, key) {
                return ArcaneBoardActions.unavailable(card, key, {
                    myTurn:isMyTurn.value, ready:canOpenCardActions.value, tutorial:tutorial.value,
                    activeStatus, can:commandChecks, canPayCost, missingCostText, castCost:attackActionCost,
                });
            }
            function showFieldCommands() {
                return !isSpectator && (compactDock.value || currentLesson.value?.practice) && workspaceMode.value === 'idle' && gameState.value?.phase === 'main' &&
                    !armedAction.value && !selectedMainSpell.value && !selectedAttacker.value && !selectedHandCard.value;
            }
            function boardActions(card, zone, own = false) {
                return ArcaneBoardActions.controls(card, zone, {
                    show:own && showFieldCommands() && (!currentLesson.value?.practice || tutorialAllows('use_ability', card)),
                    reason:commandReason, abilityLabel, elements:ELEMENT_ORDER, element:elemFull, icon:getElementIcon,
                    limited:own && gameState.value?.hero_consume_limited && card?.instance_id === myState.value?.hero?.instance_id,
                    aura:c => !c.aura_inactive && !activeStatus(c,'石化') && !c.statuses?.['月霞光环已失效'] &&
                        ArcaneCardKeywords.entries(c).some(note => note.id === 'K05'),
                });
            }
            function chooseBoardAction(card, key) {
                if (!showFieldCommands() || commandReason(card,key)) return;
                hideContextMenu();
                if (key === 'attack') selectAttacker(card);
                else useAbility(card,key);
            }

            function useAbility(unit, abilityType) {
                const data = {instance_id: unit.instance_id, ability_type: abilityType};
                const cost = unit.ability_costs?.[abilityType];
                if (!cost) return sendAction('use_ability', data, null, !!unit.staged_ability || !!tutorial.value);
                const title = `${unit.name} · ${ArcaneBattlePresentation.abilitySource(unit, abilityType)}`;
                if (!canPayCost(cost)) {
                    ArcaneUI.toast(`${title} · ${missingCostText(cost)}`);
                    return false;
                }
                return sendPaidAction('use_ability', data, cost, title);
            }

            function castDetailSkill(skill) {
                if (!canCastSkill(skill)) return;
                selectSkillToCast(skill);
                detailCard.value = null;
            }

            function useDetailAbility(unit, abilityType) {
                if (abilityType === 'per_turn' && !canUsePerTurn(unit)) return;
                if (abilityType === 'ultimate' && !canUseUltimate(unit)) return;
                useAbility(unit, abilityType);
                detailCard.value = null;
            }

            function learnSkill(card) {
                if (!isMyTurn.value || gameState.value.phase !== 'main') return;
                if (!canLearnSkill(card)) {
                    const detail = missingCostText(learnCost(card));
                    addLog('{card} {detail}', {card:logCard(card), detail:() => tr(detail)});
                    return;
                }
                if (!mySkills.value.some(skill => !skill)) {
                    skillReplaceRequest.value = { card, replaceId: '' };
                    return;
                }
                sendLearnSkill(card, '');
            }
            function canLearnSkill(card) {
                if (!tutorialAllows('learn_skill', card)) return false;
                const hasEmptySkillSlot = mySkills.value.some(skill => !skill);
                const canReplace = replaceableSkills.value.length > 0;
                return !!card && (hasEmptySkillSlot || canReplace) && isMyTurn.value && gameState.value.phase === 'main' && canPayCost(learnCost(card));
            }
            function sendLearnSkill(card, replaceId) {
                sendPaidAction('learn_skill', { instance_id: card.instance_id, replace_id: replaceId || '' }, learnCost(card), `学习 ${card.name}`, () => {
                    addLog(replaceId ? '学习技能 {card}，替代旧技能' : '学习技能 {card}', {card:logCard(card)});
                    skillReplaceRequest.value = null;
                });
            }
            function confirmSkillReplacement() {
                if (!skillReplaceRequest.value?.card || !skillReplaceRequest.value.replaceId) return;
                sendLearnSkill(skillReplaceRequest.value.card, skillReplaceRequest.value.replaceId);
            }
            function canPlayHandCard(card) {
                if (tutorial.value && !tutorialAllows(card?.type === '伙伴' ? 'summon' : 'equip', card)) return false;
                if (!card || !isMyTurn.value || gameState.value.phase !== 'main') return false;
                if (card.type === '技能') return false;
                if (card.unavailable_reason) return false;
                if (isSpellScrollItem(card) && !card.can_attack) return false;
                if (card.is_counter_trap) return canSetCounterCard(card) || (card.can_normal_counter_use && canPayCost(playCost(card)));
                if (isEquippableItem(card)) return canEquipCard(card);
                return canPayCost(playCost(card));
            }
            function handCardUnavailableText(card) {
                if (!card) return '无法使用';
                if (card.unavailable_reason) return card.unavailable_reason;
                if (isSpellScrollItem(card) && !card.can_attack) return card.copies_spell ? '当前没有可复制的进攻法术' : '这张卷轴不能主攻';
                if (card.is_counter_trap && !hasEmptyEquipmentSlot()) return tr('{name} 无法盖放，装备区已满', {name:cardTitle(card)});
                if (isEquippableItem(card) && canPayCost(playCost(card))) return tr('{name} 没有可替换的装备', {name:cardTitle(card)});
                return `${card.name} ${missingCostText(playCost(card))}`;
            }
            function endTurn() {
                if (!isMyTurn.value || gameState.value?.phase !== 'main') {
                    sendClientLog('warn', 'blocked_end_turn_not_main', {
                        phase: gameState.value?.phase || '',
                        my_slot: mySlot.value,
                        has_pending: !!pendingAction.value,
                        pending_type: pendingAction.value?.type || '',
                        pending_player_id: pendingPlayerID(pendingAction.value),
                    });
                    addLog(waitingNotice.value || '当前不能结束回合');
                    return;
                }
                sendAction('end_turn', {});
                clearSelection();
                addLog('结束回合');
            }

            const guideKicker = computed(() => {
                if (!gameState.value) return '连接';
                if (replayMode) return '战斗回放';
                if (isSpectator) return '观战';
                if (gameState.value.phase === 'mulligan') return '起手';
                if (showDefenseWindow.value) return '防御窗口';
                if (showPendingAction.value) return '选择';
                if (gameState.value.phase === 'game_over') return '终局';
                return isMyTurn.value ? '你的回合' : '对手回合';
            });

            const waitingNotice = computed(() => {
                if (!gameState.value) return '';
                if (isTeamMatch.value && gameState.value.phase === 'defense_window' && pendingSpellView.value) {
                    const spell = pendingSpellView.value;
                    return tr('{who}受击 · {ally}{action}', {who:teamName(spell.target_player), ally:teamName(spell.defender_id), action:tr(spell.defender_id === spell.target_player ? '选择防御' : '正在代防')});
                }
                if (isTeamMatch.value && gameState.value.phase === 'main' && isSpectator) {
                    return tr('{team}行动中', {team:tr(gameState.value.active_team === 0 ? '甲队' : '乙队')});
                }
                if (isSpectator) {
                    if (gameState.value.phase === 'waiting_action' && pendingAction.value) {
                        return tr('{who}正在选择', {who:boardName(pendingPlayerID(pendingAction.value))});
                    }
                    if (gameState.value.phase === 'defense_window' && gameState.value.pending_spell) {
                        return tr('{who}正在选择防御', {who:boardName(pendingSpellView.value?.defender_id)});
                    }
                    if (gameState.value.phase === 'mulligan') return '双方正在选择起手牌';
                    if (gameState.value.phase === 'main') return tr('{who}正在出牌', {who:boardName(gameState.value.current_turn)});
                    return '观战中。';
                }
                if (gameState.value.phase === 'mulligan' && mulliganSubmitted.value) return '等待对手确认起手…';
                if (showPendingAction.value) return pendingAction.value?.prompt || '请选择';
                if (gameState.value.phase === 'waiting_action') return '等待对手完成选择…';
                if (showDefenseWindow.value) return '请选择防御方式。';
                if (gameState.value.phase === 'defense_window' && pendingSpellAttackerID() === mySlot.value) return '等待对手选择防御…';
                if (gameState.value.phase === 'main' && !isMyTurn.value) return '等待对手行动…';
                return '';
            });

            function spellTargetHint() {
                switch (activeSpellArea.value) {
                    case 'square': return '在法力范围内点选落点。方阵须覆盖至少一个单位或可摧毁地形。';
                    case 'front_row': return '点选敌方前排任意格，命中这一整排。';
                    case 'column': return '在法力范围内点选落点，命中这一整列。';
                    case 'splash_cross': return '选择法力范围内的落点，命中该格和上下左右相邻格。';
                    case 'all': return '选择法力范围内的落点，命中该棋盘全场。';
                    default: return activeTargetSpell()?.friendly_target_only ? '选择 1 个己方单位。' : '选择法力范围内的目标。';
                }
            }
            const currentHint = computed(() => {
                if (!gameState.value) return '正在加载战场…';
                if (replayMode) {
                    const s = gameState.value;
                    if (s.phase === 'game_over') return resultSummary.value;
                    if (s.phase === 'mulligan') return '双方起手';
                    const last = publicEventLog.value[0];
                    return last ? [last.label,last.text].filter(Boolean).join(' · ') : tr('第 {turn} 回合',{turn:s.turn_number});
                }
                if (isSpectator) {
                    const s = gameState.value;
                    if (s.phase === 'game_over') return resultSummary.value;
                    const last = publicEventLog.value[0];
                    if (s.phase === 'main' && last?.turn === s.turn_number && last.text) return last.label + ' · ' + last.text;
                    return waitingNotice.value || '观战中';
                }
                if (gameState.value.phase === 'mulligan') return mulliganSubmitted.value ? (isTeamMatch.value ? '等待其他玩家确认起手…' : '等待对手确认起手…') : '查看起手牌，选择保留或全部重抽。';
                if (isTeamMatch.value && gameState.value.phase === 'defense_window') {
                    return showDefenseWindow.value ? '选择主防、强化和支付方式。' : waitingNotice.value;
                }
                if (showDefenseWindow.value) {
                    if (defenseStep.value===2) return defenseHasPaymentChoice.value ? '选择透支来源和支付元素。' : '选择透支来源。';
                    if (defenseStep.value===1) return '点法术强化，或直接点有负载的单位、装备透支。';
                    return '先选 1 张主防，再按需强化。也可以不防御。';
                }
                if (gameState.value.phase === 'defense_window' && pendingSpellAttackerID() === mySlot.value) return '等待对手选择防御。';
                if (showPendingAction.value) return pendingAction.value?.prompt || '';
                if (gameState.value.phase === 'waiting_action') return isTeamMatch.value ? decisionOwnerLabel.value : '等待对手完成选择。';
                if (gameState.value.phase === 'game_over') return '对局结束，可以返回大厅重新开局。';
                if (!isMyTurn.value) return isTeamMatch.value ? decisionOwnerLabel.value : '等待对手行动。';
                if (armedAction.value) {
                    const {id, label} = armedAction.value;
                    const card = findVisibleCard(id);
                    if (card) return tr('再点一次「{card}」{action}。',{card:cardTitle(card),action:tr(label)});
                }
                if (selectedItemSpellScroll.value) {
                    const name = cardTitle(selectedItemSpellScroll.value);
                    if (selectedItemSpellScroll.value.preparation === 'fire_consume' && !selectedSpellScrollConsumeId.value) return tr('先点要消耗的友方火焰伙伴，再选敌方目标施放 {name}。', {name});
                    if (selectedItemSpellScroll.value.preparation === 'companion_support' && !selectedSpellScrollSupportId.value) return tr('先选择生命值+负载大于5的友方伙伴支援，再选择目标使用 {name}。', {name});
                    if (!skillNeedsTarget(selectedItemSpellScroll.value)) return tr('确认强化后点击“准备施放”使用 {name}。', {name});
                    return spellTargetHint();
                }
                if (selectedHandCard.value) {
                    const name = cardTitle(selectedHandCard.value);
                    if (equipmentTarget.value) return tr('点击己方装备区装备「{name}」。', {name});
                    if (!canPayCost(playCost(selectedHandCard.value))) return tr('{name} 元素不足，先消耗竖置卡牌获得元素。', {name});
                    if (selectedHandCard.value.type === '伙伴') return tr('选择己方空格召唤 {name}。', {name});
                    if (selectedHandCard.value.is_terrain) return tr('选择己方没有地形的格子放置 {name}。', {name});
                    return tr('已选择「{name}」。', {name});
                }
                if (selectedAttacker.value) return tr('选择敌方前排目标，让 {name} 攻击。', {name:cardTitle(selectedAttacker.value)});
                if (selectedSkill.value?.companion_target_only) return tr('选择法力范围内的一名伙伴，使用 {name}。', {name:cardTitle(selectedSkill.value)});
                if (pendingExtraTargetCast.value?.rainbow_markers?.水) {
                    const draft = pendingExtraTargetCast.value;
                    return tr('五虹之束 · 追加目标 {picked}/{max}，可重复点击同一单位，包括主目标。', {picked:draft.extra_targets?.length || 0, max:draft.rainbow_markers.水});
                }
                if (pendingExtraTargetCast.value && selectedSkillNeedsExtraTarget(selectedSkill.value)) return tr('选择 {name} 的额外目标。', {name:cardTitle(selectedSkill.value)});
                if (selectedSkill.value && selectedSkillPowerConsumeSource() && !selectedSpellPowerConsumeId.value) return tr('可先选择友方火焰伙伴消耗，或直接选择目标施放 {name}。', {name:cardTitle(selectedSkill.value)});
                if (selectedSkill.value && !skillNeedsTarget(selectedSkill.value)) return tr('{name} 无需预选单位；确认强化后点击“准备施放”。', {name:cardTitle(selectedSkill.value)});
                if (selectedSkill.value) return spellTargetHint();
                return mobileViewport.matches ? '点手牌出牌，点场上的单位或装备消耗，点技能施放。' :
                    '左键出牌、消耗或施法　·　右键查看卡牌';
            });

            function paymentTitle(req) {
                if (!I.english()) return req.title;
                const action = {cast_spell:'施放', react_spell:'响应', use_item:'使用', equip:'装备', learn_skill:'学习', summon:'召唤', place_terrain:'放置地形'}[req.action];
                const card = findVisibleCard(req.data.instance_id || req.data.skill_id);
                if (action && card) return tr(action) + ' ' + cardTitle(card);
                if (card && req.action === 'use_ability') return cardTitle(card) + ' · ' + tr(abilityLabel(card, req.data.ability_type));
                return tr(req.title);
            }
            function logLine(row) {
                const values = {};
                for (const [name, value] of Object.entries(row.args || {})) {
                    values[name] = typeof value === 'function' ? value() : value;
                }
                return '[' + row.time.toLocaleTimeString(I.language) + '] ' + tr(row.message, values);
            }
            // Capture the visible name at the time of the action. Delayed lookups
            // must never consult a newer board or translate a player's nickname.
            function logCard(card, fallback = '卡牌') {
                if (!card || card.hidden || card.is_hidden || !card.name) return () => tr(fallback);
                const {number, name} = card;
                return () => number ? cardTitle({number, name}) : I.cardReference(name);
            }
            function logBoost(n) {
                return () => n ? tr(' (+{n}强化)', {n}) : '';
            }
            function logElement(element) { return () => elemFull(element); }
            function logSide(owner) {
                const seat = roomSeats.value[owner];
                if ((isTeamMatch.value || isSpectator) && seat?.is_bot && seat.name) {
                    const {name, bot_profile} = seat;
                    return () => I.botName(name, bot_profile);
                }
                const label = boardName(owner);
                return isTeamMatch.value || isSpectator ? label : () => tr(label);
            }
            function addLog(msg, args) {
                actionLog.value.unshift({time:new Date(), message:msg, args});
                if (actionLog.value.length > 80) actionLog.value.pop();
            }

            async function postTestRoomTool(path, payload) {
                const resp = await fetch(path, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(payload)
                });
                const data = await resp.json().catch(() => ({}));
                if (!resp.ok) throw new Error(data.error || `HTTP ${resp.status}`);
                return data;
            }

            async function testAddCard(zone) {
                const cardNumber = testCardNumber.value.trim();
                if (!cardNumber) {
                    addLog('测试工具：请输入卡号');
                    return;
                }
                try {
                    await postTestRoomTool('/api/test-room/add-card', {
                        room_id: roomID,
                        player: mySlot.value,
                        card_number: cardNumber,
                        zone,
                        count: 1
                    });
                    addLog('测试工具：已添加 {number} -> {zone}', {number:cardNumber, zone});
                } catch (err) {
                    addLog('测试工具错误：{message}', {message:() => tr(err.message)});
                }
            }

            async function testAddElements() {
                const amount = Number(testElementAmount.value || 0);
                if (!amount) {
                    addLog('测试工具：元素调整值不能为 0');
                    return;
                }
                try {
                    await postTestRoomTool('/api/test-room/elements', {
                        room_id: roomID,
                        player: mySlot.value,
                        elements: { [testElement.value]: amount },
                        mode: 'add'
                    });
                    addLog('测试工具：{element} {amount}', {element:logElement(testElement.value), amount:(amount>0 ? '+' : '') + amount});
                } catch (err) {
                    addLog('测试工具错误：{message}', {message:() => tr(err.message)});
                }
            }

            // WebSocket
            let clearedLegacyTriggerOrder = false;
            const transport = ArcaneDecisions.matchTransport({
                open() {
                    clearedLegacyTriggerOrder = false;
                    error.value = '';
                    ws = ArcaneMatchSessions.openSocket(params);
                    return ws;
                },
                canResume: () => !!gameState.value && gameState.value.phase !== 'game_over',
                retrying(attempt, total) {
                    connectionStatus.value = `正在自动重连（${attempt}/${total}）`;
                },
                receive(msg) {
                    try {
                        handleMessage(msg);
                        return connected.value;
                    } catch (err) {
                        sendClientLog('error', 'message_parse_or_handle_failed', { error: err.name });
                        throw err;
                    }
                },
                disconnected(code, retry) {
                    if (code === 4001 && tutorial.value) {
                        tutorialSeatTaken.value = true;
                        tutorialLeaveToken = '';
                        closeTutorialExit?.();
                    }
                    capture?.interrupted();
                    ws = null;
                    window.ArcaneEffects?.clear();
                    revealResult();
                    if (gameState.value?.phase === 'game_over') return;
                    window.ArcaneBattleAudio?.reset();
                    window.ArcaneAudio?.reset();
                    connected.value = false;
                    stopConsumeAll('连接已断开 · 一键消耗已停止');
                    connectionStatus.value = code === 4001 ? '此席位已在其他页面连接' : '连接断开';
                    if (code === 4002) {
                        connectionStatus.value = '对局已中断';
                        error.value = 'AI 服务不可用，对局已中断，不计胜负。请返回大厅。';
                    } else if (!retry && !error.value && code !== 4001) error.value = '请检查网络后重试。';
                    session.disconnect();
                    resetDefenseDraft();
                    actionBusy.value = false;
                    actionDraft.value = null;
                    contextMenu.value.show = false;
                    decisionError.value = code === 4002 ? error.value : '连接已断开，重连后请确认上一步是否生效。';
                },
            });

            function handleMessage(msg) {
                if (!connected.value && msg.type === 'error') {
                    if (msg.code === 'seat_expired' && !isSpectator) {
                        transport.stop();
                        ArcaneMatchSessions.remove(roomID, playerID);
                        location.replace(riverSeat ? homeURL : '/?notice=seat_expired');
                        return;
                    }
                    error.value = msg.message;
                    return;
                }
                if (msg.type === 'joined') {
                    tutorialLeaveToken = msg.data.tutorial_leave_token || '';
                    // A reconnect can receive a lobby message before the current
                    // board. Keep the old board inert until state_sync arrives.
                    connected.value = !gameState.value;
                    connectionStatus.value = connected.value ? '已连接' : '正在同步战场';
                    sendClientLog('info', 'websocket_open');
                    mySlot.value = msg.data.slot;
                    roomInfo.value = msg.data.room;
                    if (msg.data.room?.match_id) params.set("match_id", msg.data.room.match_id);
                    if (msg.data.reconnected || msg.data.room?.is_started) ArcaneMatchSessions.markStarted(params);
                    seatPresence.value = [];
                    isTestRoom.value = !!msg.data.room?.test_mode;
                    if (isSpectator || msg.data.role === 'spectator') {
                        mySlot.value = -1;
                        addLog('观战房间 #{room}', {room:msg.data.room_id});
                    } else if (!msg.data.reconnected) {
                        addLog('加入房间 #{room}', {room:msg.data.room_id});
                    }
                }
                else if (msg.type === 'room_seat') mySlot.value = msg.data.slot;
                else if (msg.type === 'game_event') handleGameEvent(msg.event);
                else if (msg.type === 'action_result') {
                    if (!msg.ok && msg.message) addLog('操作失败: {message}', {message:() => tr(msg.message)});
                    const outcome = session.result(msg);
                    actionBusy.value = session.busy;
                    if (outcome.startsWith('error')) decisionError.value = msg.message || '操作失败，请编辑后重试';
                    if (outcome === 'success') decisionError.value = '';
                    const request = consumeSequence.value?.request;
                    if (request && request.id === msg.request_id) {
                        if (!msg.ok || !Number.isInteger(msg.revision)) {
                            stopConsumeAll('一键消耗已停止 · 请核对战场');
                        } else {
                            request.revision = msg.revision;
                            advanceConsumeAll();
                        }
                    }
                }
                else if (msg.type === 'error') {
                    stopConsumeAll('一键消耗已停止 · 请核对战场');
                    decisionError.value = msg.message;
                    addLog('错误: {message}', {message:() => tr(msg.message)});
                }
            }

            function handleGameEvent(evt) {
                const d = evt.data || {};
                if (evt.type === 'room_update') {
                    roomInfo.value = d;
                    if (d.match_id) params.set("match_id", d.match_id);
                    if (d.is_started) ArcaneMatchSessions.markStarted(params);
                    return;
                }
                if (evt.type === 'seat_presence') {
                    if (Array.isArray(d.connected)) seatPresence.value = d.connected;
                    timers.presence(d);
                    return;
                }
                if (evt.type === 'game_over' && d.reason === 'surrender' && timeoutReason.value) {
                    evt = {...evt, data:{...d, reason:'timeout', timeout:timeoutReason.value}};
                }
                if (evt.type !== 'state_sync') capture?.event(evt);
                if (evt.type === 'timeout') {
                    const note = '席位 ' + (d.seat + 1) + ' · ' + ArcaneRoomUI.labels[d.kind] + '超时';
                    if (['disconnect','choice'].includes(d.kind)) timeoutReason.value = note;
                    ArcaneUI.toast(note);
                }
                try { window.ArcaneEffects?.event(evt, gameState.value, mySlot.value, isSpectator); }
                catch (error) { sendClientLog('warn', 'presentation_event_failed', {error:String(error)}); }
                if (connected.value && evt.type !== 'state_sync') {
                    try { window.ArcaneBattleAudio?.event(evt, gameState.value, mySlot.value, isSpectator); }
                    catch (error) { sendClientLog('warn', 'audio_event_failed', {error:String(error)}); }
                }
                if (evt.type === 'legendary_vfx') return;
                const record = ArcaneBattlePresentation.publicEvent(evt, logSide, {
                    coordinate: boardCoordinate, findCard: findVisibleCard, team: isTeamMatch.value, spectator:isSpectator,
                });
                if (record) {
                    // Prayer and other turn-start effects can precede the next snapshot.
                    record.turn = d.turn_number ?? Math.max(publicEventLog.value[0]?.turn || 0, gameState.value?.turn_number || 0);
                    publicEventLog.value.unshift(record);
                    if (record.revealed) showSearchNotice([...searchNotice.value,record].slice(-4));
                    if (publicEventLog.value.length > 180) publicEventLog.value.pop();
                }
                switch (evt.type) {
                    case 'state_sync': {
                        if (session.revision !== null && d.revision < session.revision) break;
                        ArcaneMatchSessions.markStarted(params);
                        const previous = connected.value ? gameState.value : null;
                        // The first snapshot identifies a lesson, including on reconnect.
                        // Drop any queued events before recording a frame or a reload draft.
                        if (d.tutorial) capture = null;
                        else if (!d.restore_waiting) capture?.snapshot(d,mySlot.value);
                        timers.snapshot(d);
                        if (d.phase !== 'game_over') timeoutReason.value = '';
                        acceptSnapshot(d);
                        try { window.ArcaneEffects?.snapshot(d, previous, mySlot.value, isSpectator); }
                        catch (error) { sendClientLog('warn', 'presentation_snapshot_failed', {error:String(error)}); }
                        if (d.phase === 'game_over' && gameState.value && gameState.value.phase !== 'game_over' &&
                            endedByHeroDefeat && window.ArcaneEffects?.hasFinishingImpact()) {
                            resultRevealTimer.value = setTimeout(revealResult, 850);
                        }
                        if (d.mode === '2v2' && d.pending_spell?.target_player != null &&
                            d.pending_spell?.window_id !== gameState.value?.pending_spell?.window_id) {
                            teamSelectedSeat.value = d.pending_spell.defender === mySlot.value ? mySlot.value : d.pending_spell.target_player;
                        }
                        if (d.mode === '2v2' && !d.pending_spell && gameState.value?.pending_spell) {
                            teamDefensePreview.value = false;
                            resetDefenseDraft();
                        }
                        if (riverSeat && d.phase !== 'game_over' && d.bot_error && d.bot_error !== previous?.bot_error) {
                            ArcaneUI.toast(d.bot_error);
                        }
                        gameState.value = d;
                        // Resumed saves may contain the old preference. Journal the reset
                        // after replay verification, without replacing an existing choice.
                        if (!clearedLegacyTriggerOrder && !isSpectator && !replayMode && !d.restore_waiting &&
                            d.phase !== 'game_over' && d.you?.manual_trigger_order === true &&
                            ws?.readyState === WebSocket.OPEN) {
                            clearedLegacyTriggerOrder = true;
                            ws.send(JSON.stringify({ action: 'set_trigger_order', data: { manual: false } }));
                        }
                        try {
                            window.ArcaneAudio?.match(d, resultKind.value, previous);
                            window.ArcaneBattleAudio?.snapshot(d, previous, mySlot.value, isSpectator);
                        } catch (error) { sendClientLog('warn', 'audio_snapshot_failed', {error:String(error)}); }
                        if (isOwnPendingAction.value && d.pending_action.ui?.kind === 'trigger_order' &&
                            (!pendingSelected.value.length || !pendingSelected.value.every(id => pendingCandidateByID(id)))) {
                            resetTriggerOrder();
                        }
                        if (!connected.value) {
                            connected.value = true;
                            connectionStatus.value = '已连接';
                            addLog('已重新连接并同步战场');
                        }
                        if (d.phase === 'mulligan') mulliganSubmitted.value = !!d.mulligan_done?.[mySlot.value];
                        rememberMatch();
                        if (detailCard.value?.instance_id && !detailCard.value.copy_source) detailCard.value = findVisibleCard(detailCard.value.instance_id) || null;
                        if (hoverCard.value?.instance_id && !hoverCard.value.copy_source) hoverCard.value = findVisibleCard(hoverCard.value.instance_id) || null;
                        logDefenseWindowStateSync(gameState.value);
                        advanceConsumeAll();
                        break;
                    }
                    case 'defense_delegated': addLog('{actor}将防御交给{defender}', {actor:logSide(d.target_player), defender:logSide(d.defender)}); break;
                    case 'player_defeated': addLog('{player}已败阵', {player:logSide(d.player)}); break;
                    case 'game_setup': addLog('游戏准备完成'); break;
                    case 'game_start': addLog('游戏开始！'); break;
                    case 'turn_start': addLog(d.team == null ? '回合 {n} · 玩家{player}' : '回合 {n} · {team}', {
                        n:d.turn_number, player:d.current_player + 1, team:() => tr(d.team === 0 ? '甲队' : '乙队'),
                    }); break;
                    case 'spell_cast':
                        addLog(d.is_sorcery || d.skill.is_sorcery
                            ? '{side} 施放咒术 {card}' : '{side} 施放 {card} · 威力 {power}',
                            {side:logSide(d.attacker), card:logCard(d.skill), power:d.power});
                        break;
                    case 'spell_reaction':
                        if (d.effect === 'ice_dissolve_boost') {
                            addLog('{card} 追加强化 +{boost} 威，{kind}总威力 {power}', {card:logCard(d.card), boost:d.boost_power, kind:() => tr(d.defense_use ? '防御' : '攻击'), power:d.power});
                        } else {
                            addLog('{card} 使{kind}威力变为 {power}', {card:logCard(d.card, '响应咒术'), kind:() => tr(d.defense_use ? '防御' : '法术'), power:d.power});
                        }
                        break;
                    case 'defense_success': addLog('防御成功！'); break;
                    case 'spell_hit': addLog(Number.isFinite(d.power) ? '{card}命中 · 威力 {power} · 攻击 {attack}' : '{card}命中 · 攻击 {attack}',
                        {card:logCard(d.skill, '法术'), power:d.power, attack:d.damage}); break;
                    case 'adventure':
                        addLog(d.message);
                        if (d.kind !== 'warning') ArcaneUI.toast(d.message);
                        break;
                    case 'unit_attack': addLog('{card} 直接攻击 · 攻击 {attack}', {card:logCard(d.attacker), attack:d.damage}); break;
                    case 'unit_moved': addLog('{card} 移动到 ({col},{row})', {card:logCard(d.card), col:d.to.col, row:d.to.row}); break;
                    case 'unit_destroyed': addLog('{card} 被摧毁', {card:logCard(d.card)}); break;
                    case 'terrain_destroyed': addLog('{side} {position} · {card} 被摧毁', {side:logSide(d.owner_id ?? d.player), position:() => boardCoordinate(d.position.col,d.position.row), card:logCard(d.card)}); break;
                    case 'unit_returned': addLog('{card} 返回手牌', {card:logCard(d.card)}); break;
                    case 'game_over':
                        endedByHeroDefeat = d.reason === 'hero_killed' || d.reason === 'both_heroes_killed';
                        ArcaneMatchSessions.remove(roomID, playerID);
                        if (evt.data?.reason === 'timeout') addLog(timeoutReason.value);
                        else if (d.reason === 'surrender') addLog('{actor}投降，{winner}获胜', {actor:logSide(d.actor), winner:logSide(d.winner)});
                        else if (d.reason === 'draw_agreement') addLog('双方同意和局');
                        else if (isTeamMatch.value) addLog(d.winner === -2 ? '游戏结束 · 平局' : '{team}获胜', {team:() => tr(d.winner===0?'甲队':'乙队')});
                        else addLog(d.winner === -2 ? '游戏结束 平局' : '对局结束，{winner}获胜', {winner:logSide(d.winner)});
                        break;
                    case 'draw_offer': addLog('{side}请求和局', {side:logSide(d.player)}); break;
                    case 'draw_offer_declined': addLog('{side}拒绝和局', {side:logSide(d.player)}); break;
                    case 'draw_card': addLog('抽到 {card}', {card:logCard(d.card)}); break;
                    case 'opponent_draw': addLog('对手抽取 {count} 张牌', {count:d.count}); break;
                    case 'effect_trigger':
                        if (d.effect === 'charge') addLog('充能+{amount}', {amount:d.amount});
                        else if (d.effect === 'damage') addLog('{card} 造成{amount}伤害', {card:logCard(d.source), amount:d.amount});
                        else if (d.effect === 'apply_status') addLog('{card} {status}+{amount}', {card:logCard(d.target), status:() => tr(d.status), amount:d.amount});
                        else if (d.effect === 'gain_shield' || d.effect === 'lose_shield') {
                            addLog(d.effect === 'gain_shield' ? '{side}获得护盾 {amount}，当前 {shield}' : '{side}失去护盾 {amount}，当前 {shield}',
                                {side:logSide(evt.player), amount:d.amount, shield:d.shield});
                        }
                        else if (d.effect === 'gain_stealth') addLog('{card} 获得隐蔽', {card:logCard(d.source)});
                        else if (d.effect === 'heal') addLog('{card} 回复{amount}生命', {card:logCard(d.target), amount:d.amount});
                        else if (d.effect === 'skip_draw') addLog('跳过本回合抽牌');
                        else if (d.effect === 'temp_modifier') addLog('获得临时效果');
                        break;
                    case 'ability_used': addLog('{card} 使用{ability}', {card:logCard(d.card), ability:() => abilityLabel(d.card, d.ability)}); break;
                    case 'defense_attempt': addLog('防御 威力{defense} vs {attack}', {defense:d.defense_power, attack:d.attack_power}); break;
                    case 'pending_action':
                        // Wait for the authoritative filtered snapshot.
                        break;
                    case 'pending_action_cleared':
                        // The next snapshot identifies the new decision.
                        break;
                    case 'discard':
                        addLog('弃置 {card}', {card:logCard(d.card)});
                        flashGraveyardCard(d.player, d.card);
                        break;
                    case 'use_item':
                        addLog('{card} 进入弃牌堆', {card:logCard(d.card, '道具')});
                        flashGraveyardCard(d.player, d.card);
                        break;
                    case 'search_card': addLog('检索 {card}', {card:logCard(d.card)}); break;
                    case 'deck_reveal': addLog('{source}翻开：{cards}', {source:logCard(d.source, '牌库'), cards:() => listNames((d.cards || []).map(cardTitle))}); break;
                    case 'place_terrain': addLog('放置地形 {card}', {card:logCard(d.card)}); break;
                    case 'consume': addLog('消耗 {detail}', {detail:() => record?.text || tr('卡牌')}); break;
                }
            }

            function flashGraveyardCard(player, card) {
                if (!card) return;
                const owner = card.owner ?? player;
                const side = Number(owner) === mySlot.value ? 'me' : 'opponent';
                graveyardFlash.value = { ...graveyardFlash.value, [side]: card };
                recentDiscardCard.value = card;
                clearTimeout(graveyardFlashTimer);
                clearTimeout(recentDiscardTimer);
                graveyardFlashTimer = setTimeout(() => {
                    graveyardFlash.value = { me: null, opponent: null };
                }, 1300);
                recentDiscardTimer = setTimeout(() => {
                    recentDiscardCard.value = null;
                }, 2200);
            }
            function logDefenseWindowStateSync(state) {
                if (!state || state.phase !== 'defense_window') return;
                const spell = normalizePendingSpell(state.pending_spell);
                sendClientLog('info', 'defense_window_state_sync', {
                    my_slot: currentPlayerSlot(),
                    attacker_id: spell?.attacker_id ?? null,
                    defender_id: spell?.defender_id ?? null,
                    power: spell?.power ?? null,
                    has_spell: !!spell,
                    show_defense_window: showDefenseWindow.value,
                    is_spectator: isSpectator,
                });
                nextTick(() => {
                    sendClientLog('info', 'defense_window_dom_check', {
                        my_slot: currentPlayerSlot(),
                        show_defense_window: showDefenseWindow.value,
                        overlay_exists: !!document.querySelector('.defense-overlay'),
                        panel_exists: !!document.querySelector('.defense-panel'),
                    });
                });
            }

            function onWindowError(evt) {
                sendClientLog('error', 'window_error', {
                    error: evt?.message || '',
                    source: evt?.filename || '',
                    line: evt?.lineno || 0,
                    column: evt?.colno || 0,
                    stack: evt?.error?.stack || ''
                });
            }

            function onUnhandledRejection(evt) {
                const reason = evt?.reason;
                sendClientLog('error', 'unhandled_rejection', {
                    error: String(reason),
                    stack: reason?.stack || ''
                });
            }

            // Reset only the draft, never skip a mandatory server decision.
            const canClearPending = computed(() => workspaceMode.value === 'pending' && !directChoice.value &&
                (pendingSelected.value.length > 0 || pendingOverexertSelected.value.length > 0 ||
                    pendingDeckBottom.value.length > 0 || pendingDeckOrder.value.some((id,i)=>id !== pendingAction.value.candidates[i]?.instance_id) ||
                    Object.keys(resourceModes.value).length > 0 || Object.keys(allocationAmounts.value).length > 0));
            function clearPendingChoice() {
                if (actionBusy.value || !canClearPending.value) return;
                expandedChoice.value = null;
                resetPendingSelectionState();
                loadDistribution.value = {};
                allocationAmounts.value = {};
                resourceModes.value = {};
            }
            function onMatchKeydown(event) {
                if (event.target.closest('.arcane-dialog-backdrop')) return;
                if (event.key === 'Escape') {
                    if (detailCard.value) detailCard.value = null;
                    else if (pileView.value) closePileView();
                    else if (contextMenu.value.show) hideContextMenu();
                    else return;
                    event.preventDefault();
                    return;
                }
                if (event.key !== 'Tab') return;
                const modal = document.querySelector('.overlay .card-detail-modal') ||
                    document.querySelector('.overlay .pile-modal') || document.querySelector('.overlay > .overlay-content');
                if (!modal) return;
                const buttons = [...modal.querySelectorAll('button, a[href], input, select, [tabindex="0"]')].filter(el => !el.disabled && el.getClientRects().length);
                if (!buttons.length) return;
                const first = buttons[0], last = buttons.at(-1);
                if (!modal.contains(document.activeElement) || !event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
                else if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
            }

            watch(() => gameState.value?.tutorial?.index, async () => {
                document.body.classList.toggle('tutorial-mode', !!tutorial.value);
                if (!tutorial.value) return;
                hideContextMenu();
                if (tutorial.value.completed) {
                    ArcaneTutorial.finish(tutorial.value.lesson_id);
                    return;
                }
                await locateTutorial(innerWidth >= 1100);
                if (mobileViewport.matches && !tutorial.value?.waiting && !tutorialDefenseHint.value && !consumeSequence.value) openMobileSection('tutorial-guide');
            });
            watch([workspaceMode, () => pendingAction.value?.decision_id], ([mode]) => {
                if (!mobileViewport.matches || isSpectator) return;
                if (mode==='square' || mode==='pending' && fieldDecision.value) openMobileSection('arena');
                else if (mode !== 'idle') openMobileSection('decision');
                else if (mobileSection.value === 'decision' && !tutorial.value?.reading) openMobileSection('arena');
            });
            watch([selectedHandCard, selectedAttacker, selectedMainSpell], ([card, attacker, spell]) => {
                if (!mobileViewport.matches || workspaceMode.value !== 'idle' || !(card || attacker || spell)) return;
                const section = spell && !skillNeedsTarget(spell) ? 'decision' :
                    (tutorial.value && (card || spell && tutorial.value.allowed?.data?.target_owner === 0)) ? 'tutorial-guide' : 'arena';
                if (mobileSection.value !== section) openMobileSection(section);
            });
            // Work in CSS pixels so operating-system display scaling is already
            // accounted for. Cap ultrawide tables by the usable height.
            function fitDesktopTable() {
                const scale = Math.max(1, Math.min(innerWidth / 1920, innerHeight / 990));
                document.body.style.setProperty('--table-scale', String(scale));
            }
            watch([() => gameState.value?.revision, connected, workspaceMode, railTab], ArcaneBoardDrag.cancel);
            onMounted(() => {
                if (typeof window !== 'undefined') {
                    fitDesktopTable();
                    window.addEventListener('resize', fitDesktopTable);
                    window.addEventListener('error', onWindowError);
                    window.addEventListener('arcane-preferences', syncHandSettings);
                    window.addEventListener('unhandledrejection', onUnhandledRejection);
                    window.addEventListener('keydown', onMatchKeydown);
                    window.__arcaneDebug = {
                        actionBusy, actionDraft,
                        gameState,
                        mySlot,
                        pendingAction,
                        showPendingAction,
                        incomingDrawOffer,
                        outgoingDrawOffer,
                        pendingSpellView,
                        showDefenseWindow,
                        isMyTurn,
                        myHand,
                        mySkills,
                        hoverCard,
                        pileView,
                        paymentRequest,
                        devourRequest,
                        skillReplaceRequest,
                        equipmentReplaceRequest,
                        skillNeedsTarget,
                        summonDevourRequirement,
                        devourCandidates,
                        selectedSkill,
                        selectedSpellScrollSupportId,
                        selectedSpellPowerConsumeId,
                        pendingExtraTargetCast,
                        beginSummonDevour,
                        showCardDetail,
                        sendAction: (action,data,callbacks) => sendAction(action,data,callbacks,false),
                        defenseSelected,
                        defenseScrollSelected,
                        defenseBoostSelected,
                        defenseOverexertSelected,
                        defensePowerConsumeId,
                        defensePowerConsumeCandidates,
                        canSubmitDefense,
                        availableDefenseBoostCandidates,
                    };
                }
                if (replayMode) openPlayback();
                else if (canConnect) {
                    window.addEventListener('pagehide', suspendReplay);
                    transport.connect();
                } else if (roomID) window.addEventListener('hashchange', onSeatFragment);
            });
            onUnmounted(() => {
                ArcaneBoardDrag.cancel();
                revealResult();
                if (typeof window !== 'undefined') {
                    window.ArcaneBattleAudio?.reset();
                    window.ArcaneAudio?.reset();
                    window.removeEventListener('resize', fitDesktopTable);
                    window.removeEventListener('error', onWindowError);
                    window.removeEventListener('arcane-preferences', syncHandSettings);
                    window.removeEventListener('unhandledrejection', onUnhandledRejection);
                    window.removeEventListener('keydown', onMatchKeydown);
                }
                clearTimeout(searchTimer);
                window.removeEventListener('pagehide', suspendReplay);
                window.removeEventListener('hashchange', onSeatFragment);
                transport.stop();
            });

            return {
                shortRole, dragAttrs, startCardDrag,
                waitingRules, clockItems: timers.items, timeoutReason, publicOnly, restoreWaiting,
                replayMode, playback, play:playback.view, playbackTurn, savedReplay, recording, saveReplay,
                tutorial, currentLesson, nextLesson, openLesson, openingLesson, lessonError, tutorialDefenseHint, tutorialBoost, tutorialAllows, continueTutorial, openSkillPool, locateTutorial, restartTutorial,
                crest: ArcaneUI.crest, artAttrs: ArcaneUI.artAttrs, showInspector, defenseReactionCard, resultDismissed, resultRevealTimer, revealResult, copyRoomLink, returnToLobby,
                adventure, journeyForecast, relicState, riverBook, riverTitle, riverPlace, riverSeat, homeURL, riverReturn, toggleRiverAid, powerReady, invokePower,
                playerName, resultKind, resultTitle, resultMotto, resultHero, resultSummary, slotStyle,
                arenaElement, compactDock, fanRack, fanSize, fanPosition, poolPage, poolPages, poolCards, poolRack,
                fanPage, fanSpread, fanLayout, fanPreviewID, fanPageCount, currentFanPage, fanCards, fanPreviewCard, showFanPreview, previewHand, changeFanPage, activateFanCard, navigateFan,
                choiceName, displayPlayer, logLine, paymentTitle, publicEventLog, searchNotice, localLogOpen, resourceModes, skillNeedsTarget, castSpellWithoutTarget, railTab, mobileSection, openMobileSection, reloadMatch, allocationAmounts, imageFallback, actionDraft, actionBusy, decisionError, workspaceMode, decisionOwnerLabel, decisionMessage: ArcaneBattlePresentation.decisionMessage, draftTitle, draftSummary, commitDraft, cancelDraft, guardInteraction, loadDistribution, setLoadDistribution, loadPartners, partnerLoad, sharedElements, canTransferLoad, transferLoad, paymentAvailable, removePayment,
                consumeSequence, canStartConsumeAll, toggleConsumeAll,
                connected, connectionStatus, error, tutorialSeatTaken,
                gameState, mySlot, roomID, isSpectator, mulliganSubmitted, detailCard, hoverCard, recentDiscardCard, graveyardFlash, activePreviewCard,
                isTeamMatch, roomSeats, roomGroups, roomRequiresReady, roomLobbyAction, chooseRoomBot,
                teamBoards, teamSelectedSeat, teamName, teamFrontRow, teamCellIsTarget, teamUnitClick, delegateDefense, resumeTeamTurn,
                teamReactions, teamReact,
                ownsDefenseWindow, teamDefensePreview, mayPrepareTeamDefense,
                selectedHandCard, selectedAttacker, selectedSkill, selectedMainSpell, selectedItemSpellScroll, useSpellScrollAt, selectedSpellScrollConsumeId, flameArrayConsumeCandidates, flameArraySource, selectFlameArrayCompanion, selectedSpellScrollSupportId, selectedSpellPowerConsumeId, selectedBoostSkills, pileView, actionLog,
                isTestRoom, testCardNumber, testElement, testElementAmount, ELEMENT_ORDER,
                myState, opponent, myHand, opponentHandCards, mySkills, myEquipment, mySkillSlotCount, myEquipmentSlotCount, opponentSkillSlotCount, opponentEquipmentSlotCount, allMySkills, allMyBoundSkills,
                mySkillPages, opponentSkillPages, myEquipmentPages, opponentEquipmentPages, mySkillPage, opponentSkillPage, myEquipmentPage, opponentEquipmentPage,
                selectMySkillPage, selectOpponentSkillPage, selectMyEquipmentPage, selectOpponentEquipmentPage,
                isMyTurn, showDefenseWindow, pendingSpellView, spellBrief, spellLineup, spellRole, myFrontRow, opponentFrontRow,
                incomingDrawOffer, outgoingDrawOffer, canUseMatchActions,
                getCardImage, getElementIcon, getMyUnit, getOpponentUnit, getMyTerrain, getOpponentTerrain, elemFull, costHTML, descriptionHTML, hasCost, hasUseCost, hasGain, playCost, learnCost, entryCostLabel, effectLabels,
                combatStats, lifePercent: ArcaneBattlePresentation.lifePercent, entryCost,
                pendingSpellTargetLabel, pendingSpellExtraTargetLabels, pendingSpellSources, pendingSpellAreas,
                showCardDetail, previewCard, mulligan, equipmentTarget, placeSelectedEquipment, isConsumable, canSummonAt,
                handleCellClick, canConsumeUnit, consumeCard,
                handleUnitImageClick, handleTerrainClick,
                canAttackWith, selectAttacker, isAttackTarget,
                abilityLabel, consumeActionLabel, castDetailSkill, useDetailAbility,
                canCastSkill, armedAction, isArmed, selectSkillToCast, canBoostWith, toggleBoostSkill, attackBoostCards, attackPowerPreview, noDefend, markerChoices, changeMarker,
                guideKicker, currentHint, waitingNotice, clearSelection, statusEntries,
                clickLoadCard, loadClickHint, clickSkill, skillClickHint, hasActiveTargeting, activeTargetSpell, isValidOpponentTarget, isSpellTarget, isFriendlySpellTarget, isFriendlyHeroSpellTarget, handleMyHeroClick, canUseMyCell, teamRackClick,
                myBoardOwnerID, opponentBoardOwnerID, isPendingSpellCenter, isPendingSpellAffected, boardCoordinate, boardName,
                missingCostText, attackActionCost, reactionActionCost, canLearnSkill, costLabel,
                skillReplaceRequest, replaceableSkills, confirmSkillReplacement,
                equipmentReplaceRequest, replaceableEquipment, confirmEquipmentReplacement,
                squareAreaRequest, chooseSquareArea, pendingExtraTargetCast, undoExtraTarget, castSpellAt,
                paymentRequest, paymentSelection, paymentElements, selectedPaymentTotal, discountPayments,
                canAddPayment, addPayment, isPaymentSelectionValid, paymentRemainingText, confirmPayment, cancelPayment, totalCost,
                consumeGainRequest, consumeGainSelection, consumeGainElements, selectedConsumeGainTotal,
                canAddConsumeGain, addConsumeGain, isConsumeGainValid, consumeGainRemainingText, confirmConsumeGain, cancelConsumeGain,
                devourRequest, devourSelection, devourSelectedLoad, devourSelectionMeetsRequirement,
                devourCandidates, devourLabel, devourProgress, toggleDevourSelection, confirmDevourSelection, cancelDevourSelection,
                canSubmitDefense,
                testAddCard, testAddElements,
                canPlayHandCard, canPayCost,
                // Defense
                defenseSelected, defenseScrollSelected, defenseBoostSelected, defenseOverexertSelected, defensePowerConsumeId, availableDefenseSkills, availableDefenseScrolls, availableReactionSkills, availableDefenseBoostCandidates, availableBoostSkills, defenseOverexertUnits, defensePowerConsumeCandidates,
                totalDefensePower, totalDefenseCost, defenseAvailableElements, pendingAttackPower, defenseSummaryText, defenseSummaryClass, defensePower, defenseBoostPower, defensePaymentCost, isDefenseBoostDisabled, inspectDefenseCard, toggleDefenseBoost, toggleDefenseOverexert, toggleDefensePowerConsume, reactSpell, submitDefend,
                hoverSpellCell, clearHoverSpellCell, isSpellAreaPreview, activeSpellArea, spellAreaChoice, spellAreaLabels,
                // Pending action
                directChoice, optionDecision, choiceSource, isOption: ArcaneBoardChoices.isOption,
                fieldPicks, fieldDecision, fieldOnly, canClearPending, clearPendingChoice, replacementName, adjustAllocation, pendingCandidateByID, listChoices, reactions, choiceSummary, expandedChoice, openChoice, activatePick, cancelActivation,
                pendingAction, showPendingAction, pendingSelected, togglePendingSelect, submitPendingAction, pendingConfirmLabel, pendingCandidateDetail, pendingContextText,
                entryDevour, entryDevourLabel, entryDevourProgress, pendingSelectionValid, allocatedTotal,
                triggerSequence, moveTrigger, resetTriggerOrder,
                isPendingPositionCandidate, pendingPositionLabel, pendingPositionCells,
                pendingCanOverexert, pendingSelectionCost, isCounterPending, pendingOverexertUnits, pendingOverexertSelected, togglePendingOverexert,
                isDeckReorderPending, pendingOrderedCandidates, movePendingCandidate, togglePendingBottom, isPendingBottom,
                zoneLabel,
                openPileView, closePileView, canActWithDetail, detailFieldCard, useDetailFieldAction, canTapFromBoard,
                // Abilities
                canUsePerTurn, canUseUltimate, useAbility, boardActions, chooseBoardAction, cardAvailabilityText,
                endTurn, surrender, voteTeamSurrender, offerDraw, respondDrawOffer,
                // Context menu
                defenseIsSelected, defenseStep, defensePickMode, defenseStepCandidates, defenseInstruction, defenseFallback, defenseHandPages, defenseCardAttrs, defenseNames, defenseLocation, locateDefenseCards, goDefenseStep, pickDefenseCard, defenseKeydown,
                defenseLocateMessage: defenseLocationText,
                menuItems, menuKeydown, previewMetadata, defensePaymentPlan, defensePaymentValid, defenseHasPaymentChoice, defenseQuote, adjustDefensePayment, resetDefenseDraft, ELEMENT_ORDER,
                contextMenu, showCardContextMenu, hideContextMenu, contextMenuAction, decisionCue
            };
        }
    }).use(ArcaneI18n).mount('#app');
