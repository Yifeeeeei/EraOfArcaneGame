// A candidate's value is opaque. Only explicit anchors and visible card IDs
// connect a choice to a board. Unknown shapes stay in the decision list.
(function (root) {
    // A 2×2 area is uniquely identified by its corner opposite the landing
    // cell. For cards that choose a whole square, use its outer board corner.
    function squareCorner(origin, center) {
        if (![origin?.col,origin?.row].every(n=>n===0 || n===1)) return null;
        if (!center) return {col:2*origin.col, row:2*origin.row};
        if (![center.col-origin.col,center.row-origin.row].every(n=>n===0 || n===1)) return null;
        return {col:2*origin.col + 1-center.col, row:2*origin.row + 1-center.row};
    }
    function isOption(c) {
        return !c.area_origin && (c.zone === 'choice' || c.zone === 'element');
    }
    function immediate(action) {
        const ui = action?.ui;
        return ui?.kind === 'selection' && ui.immediate === true &&
            action.min_select === 1 && action.max_select === 1 &&
            !ui.cancel_activation && !ui.life_payment && !ui.marker_cost_life &&
            !action.can_overexert && !action.cost && !action.cost_options && !action.context?.payment_available &&
            !!action.candidates?.length && action.candidates.every(c =>
                !c.payment_cost && !c.payment_cost_options && !c.preview_cost && c.load_element == null);
    }
    function index(action, seat, team) {
        const groups = new Map();
        if (!action || (action.ui?.kind && !['selection','allocation','load_distribution'].includes(action.ui.kind))) return groups;
        for (const c of action.candidates || []) {
            if (c.can_select === false || !c.instance_id) continue;
            let key;
            if (c.zone === 'unit_position' || c.area_origin) {
                const p = c.area_origin ? squareCorner(c.area_origin,action.context?.center) : c.position;
                const owner = c.target_owner ?? c.owner ?? c.owner_id ?? c.player_id ??
                    (c.side === 'enemy' ? (team ? null : 1-seat) : c.side === 'own' ? seat : null);
                const col = p?.col ?? p?.Col, row = p?.row ?? p?.Row;
                if (!Number.isInteger(owner) || owner < 0 || ![col,row].every(n=>Number.isInteger(n) && n>=0 && n<=2)) continue;
                key = cellKey(owner, col, row);
            } else {
                // An option can refer to the card that offered it. That does
                // not turn its source into a target.
                if (isOption(c) || ['deck','graveyard','exile','player'].includes(c.zone)) continue;
                key = c.source_instance_id || c.instance_id;
            }
            if (!key) continue;
            if (!groups.has(key)) groups.set(key, []);
            groups.get(key).push(c);
        }
        return groups;
    }
    function cellKey(seat,col,row) { return 'cell/'+seat+'/'+col+'/'+row; }
    function describe(c, ui, card, costLabel) {
        const life = ui.life_payment && c.load_element === '';
        const lethal = life && Number(c.current_life ?? card?.current_life) === 1;
        let label = c.action_label || ui.verb || '选择';
        const I = root.ArcaneI18n;
        const text = s => I?.message(s) || s;
        if (life) label = lethal ? '−1 血 · 死亡' : '−1 血';
        else if (c.load_element) label = '−1 '+c.load_element+'负载';
        else if (c.area_origin) label = '选方阵';
        else if (c.zone === 'choice') label = c.name;
        else if (c.zone === 'unit_position') label = ui.swap && card ? '交换' : ui.verb || '放在此处';
        label = text(label);
        if (I?.english() && c.load_element && !life) label = '−1 ' + I.element(c.load_element) + ' Yield';
        if (ui.marker_cost_life && !life && !c.load_element && !c.area_origin && !['choice','unit_position'].includes(c.zone)) {
            const n = Math.max(1, c.current_life);
            label += ' · ' + (I?.message('{n}标记', {n}) || n+'标记');
        }
        if (c.preview_cost) label += ' · '+(Object.values(c.preview_cost).some(Boolean) ? costLabel(c.preview_cost) : text('免费'));
        return {label, danger:lethal, candidate:c};
    }
    // Match cards by instance, including when two copies have the same name.
    // Server contributions survive changes to the card after declaration.
    function spellLineup(spell) {
        if (!spell?.skill) return [];
        const sources = spell.power_sources || [];
        return [spell.skill, ...(spell.boost_skills || [])].map((card, i) => {
            const source = sources.find(s=>s.instance_id && s.instance_id===card?.instance_id &&
                (!s.card_number || !card.number || s.card_number===card.number));
            const power = source?.power ?? card?.power;
            return {card, main:i===0, power:Number.isFinite(power) && power>=0 ? power : null};
        }).filter(item=>item.card && !item.card.is_hidden && !item.card.hidden);
    }
    const api = {index, isOption, immediate, cellKey, describe, squareCorner, spellLineup};
    if (typeof module !== 'undefined') module.exports = api;
    else root.ArcaneBoardChoices = api;
})(globalThis);
