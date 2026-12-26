// In-place controls share the same legal-action checks and handlers as the card menu.
(function (root) {
    "use strict";

    function unavailable(card, key, ctx) {
        if (!ctx.myTurn) return '等待你的回合';
        if (!ctx.ready) return '请先完成当前操作';
        const ability = key === 'per_turn' || key === 'ultimate';
        if (ability && card[key+'_blocked']) return card[key+'_blocked'];
        if (ability && key === 'ultimate' && card.ultimate_used) return '绝技已用过';
        if (key === 'per_turn' && !card.per_turn_unlimited &&
            (card.used_this_turn || 0) >= (card.per_turn_limit || 1)) return '本回合次数已用完';
        if ((ability || key === 'cast') && ctx.activeStatus(card,'石化')) return '石化中';
        if (!ability || card[key+'_requires_tap']) {
            if (card.is_horizontal) return '已横置';
            if (key !== 'cast' && ctx.activeStatus(card,'眩晕')) return '眩晕中';
            if (key !== 'attack' && card.statuses?.['冷却'] > 0) return '冷却中';
        }
        if (key === 'cast' && !card.can_attack)
            return card.unavailable_reason || (card.copies_spell ? '没有可复制的进攻法术' : '暂时无法施放');
        if (ctx.tutorial && !ctx.can[key](card)) return '请按教程提示操作';
        const cost = card.ability_costs?.[key];
        if (cost && !ctx.canPayCost(cost)) return ctx.missingCostText(cost);
        if (ctx.can[key](card)) return '';
        if (key === 'cast') return ctx.missingCostText(ctx.castCost(card,[]));
        if (key === 'attack') return card.current_attack > 0 ? '需要在前排才能攻击' : '攻击力不足';
        return '暂时无法使用';
    }

    function controls(card, zone, ctx) {
        if (!card || card.hidden || card.is_hidden || card.is_set_counter) return null;
        const load = zone === 'skill' ? [] : ctx.elements.filter(k => card.elements_gain?.[k] > 0)
            .map(k => ({ key:k, value:card.elements_gain[k], icon:ctx.icon(k), name:ctx.element(k) }));
        const loadText = load.map(item => item.name + item.value).join('、');
        const actions = [];
        const add = (key, label, title) => {
            const reason = ctx.reason(card, key);
            actions.push({ key, label, reason, title:card.name + ' · ' + title + (reason ? ' · ' + reason : '') });
        };
        if (ctx.show) {
            if (zone === 'skill' && (card.can_attack || card.supports_attack || card.copies_spell)) add('cast','施放','施放');
            if (zone !== 'skill' && (card.current_attack > 0 || card.base_attack > 0)) add('attack','攻击','攻击');
            if (card.has_per_turn) {
                const title = ctx.abilityLabel(card,'per_turn');
                add('per_turn', title.length <= 4 ? title : '回合技', title);
            }
            if (card.has_ultimate) add('ultimate','绝技',ctx.abilityLabel(card,'ultimate'));
        }
        const tap = ctx.show && load.length > 0;
        const reason = tap ? ctx.reason(card, 'consume') : '';
        const hint = ctx.limited ? ' · 首回合可取 ' + Math.ceil(load.reduce((sum,i)=>sum+i.value,0)/2) : '';
        const title = card.name + ' · ' + (tap ? '消耗 · ' : '') + '负载 ' + loadText + hint + (reason ? ' · ' + reason : '');
        // The emblem identifies a continuous source. Individual bonuses can depend on
        // the spell/target, so never infer a numeric bonus from a printed keyword.
        const aura = ctx.aura(card);
        if (!load.length && !actions.length && !aura) return null;
        return { card, load, actions, tap, reason, title, aura };
    }

    const component = {
        props:['view'], emits:['use'],
        setup(props,{emit}) {
            const h = root.Vue.h;
            return () => {
                const v = props.view;
                if (!v) return null;
                const button = (key,title,reason,content) => h('button', {
                    key, type:'button', class:'field-command', 'data-command':key,
                    'aria-disabled':!!reason, 'aria-label':title, title,
                    onClick:e => {
                        e.stopPropagation();
                        if (reason) root.ArcaneUI.toast(reason);
                        else emit('use',v.card,key);
                    }
                }, content);
                const items = [];
                if (v.load.length) {
                    const icons = v.load.map(i => h('span',{key:i.key,class:'field-load'},
                        [h('img',{src:i.icon,alt:i.name}), String(i.value)]));
                    if (v.load.length>3) icons.push(h('span',{class:'load-total'},
                        '负载'+v.load.reduce((sum,i)=>sum+i.value,0)));
                    items.push(v.tap
                        ? button('consume',v.title,v.reason,[h('span',{class:'tap-label'},'消耗'),...icons])
                        : h('span',{class:'field-reserve','aria-label':v.title},icons));
                }
                for (const a of v.actions) items.push(button(a.key,a.title,a.reason,a.label));
                return h('span',{class:['board-commands',{'has-aura':v.aura,'many-elements':v.load.length>3}]},items);
            };
        }
    };
    const api = { controls, component, unavailable };
    if (typeof module !== 'undefined') module.exports = api;
    else root.ArcaneBoardActions = api;
})(globalThis);
