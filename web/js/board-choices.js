// A candidate's value is opaque. Only explicit anchors and visible card IDs
// connect a choice to a board. Unknown shapes stay in the decision list.
(function (root) {
    function index(action, seat, team) {
        const groups = new Map();
        if (!action || (action.ui?.kind && !['selection','allocation','load_distribution'].includes(action.ui.kind))) return groups;
        for (const c of action.candidates || []) {
            if (c.can_select === false || c.area_origin || !c.instance_id) continue;
            let key;
            if (c.zone === 'unit_position') {
                const p = c.position;
                const owner = c.target_owner ?? c.owner ?? c.owner_id ?? c.player_id ??
                    (c.side === 'enemy' ? (team ? null : 1-seat) : c.side === 'own' ? seat : null);
                const col = p?.col ?? p?.Col, row = p?.row ?? p?.Row;
                if (owner == null || !Number.isInteger(col) || !Number.isInteger(row)) continue;
                key = cellKey(owner, col, row);
            } else if (c.source_instance_id) key = c.source_instance_id;
            else if (!['choice','deck','graveyard','exile','element','player'].includes(c.zone)) key = c.instance_id;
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
        if (life) label = lethal ? '−1 血 · 死亡' : '−1 血';
        else if (c.load_element) label = '−1 '+c.load_element+'负载';
        else if (c.zone === 'choice') label = c.name;
        else if (c.zone === 'unit_position') label = ui.swap && card ? '交换' : ui.verb || '放在此处';
        else if (ui.marker_cost_life) label += ' · '+Math.max(1,c.current_life)+'标记';
        if (c.preview_cost) label += ' · '+(Object.values(c.preview_cost).some(Boolean) ? costLabel(c.preview_cost) : '免费');
        return {label, danger:lethal, candidate:c};
    }
    const api = {index, cellKey, describe};
    if (typeof module !== 'undefined') module.exports = api;
    else root.ArcaneBoardChoices = api;
})(globalThis);
