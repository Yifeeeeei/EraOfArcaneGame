/* UI targeting hints and board geometry use wire coordinates, even on mirrored boards. */
(function (root, factory) {
  if (typeof module === "object" && module.exports) module.exports = factory(require("./battle-presentation.js"));
  else root.ArcaneBoardView = factory(root.ArcaneBattlePresentation);
})(typeof window === "undefined" ? globalThis : window, function ({activeStatus}) {
  function cells(side, active = [], center = null, mirrorEnemyColumns = true) {
    const rows = side === "enemy" ? [2, 1, 0] : [0, 1, 2];
    const cols = mirrorEnemyColumns ? rows : [0, 1, 2];
    return rows.flatMap((row) =>
      cols.map((col) => ({
        key: `${col}-${row}`,
        col,
        row,
        active: active.some((p) => p.col === col && p.row === row),
        center: center?.col === col && center?.row === row,
      })),
    );
  }
  function square(origin) {
    return [0, 1].flatMap((dc) =>
      [0, 1].map((dr) => ({ col: origin.col + dc, row: origin.row + dr })),
    );
  }
  function occupied(units, terrain, {col, row}) {
    return !!units?.[col]?.[row] || terrain?.[col]?.[row]?.can_be_destroyed === true;
  }
  // Range applies to the landing cell. Any covered cell can supply the hit.
  function squareOptions(units, col, row, terrain) {
    const options = [];
    for (let c = Math.max(0, col - 1); c <= Math.min(1, col); c++) {
      for (let r = Math.max(0, row - 1); r <= Math.min(1, row); r++) {
        const origin = { col: c, row: r };
        if (square(origin).some(p => occupied(units, terrain, p))) {
          options.push({ ...origin, label: squareLabel(origin) });
        }
      }
    }
    return options;
  }
  function stealthed(card) {
    return card?.has_stealth ?? (activeStatus(card, "隐蔽") && !activeStatus(card, "石化"));
  }
  function frontRow(board) {
    for (let row = 0; row < 3; row++) {
      if (board?.units?.some(col => col?.[row] && !stealthed(col[row]))) return row;
    }
    return -1;
  }
  function attackTarget(board, col, row) {
    const unit = board?.units?.[col]?.[row];
    return !board?.defeated && !!unit && !stealthed(unit) && row === frontRow(board);
  }
  function fieldHas(board, key) {
    if (!board) return false;
    const active = card => !!card?.[key] && !activeStatus(card, "石化");
    return active(board.hero) || board.units?.some(c => c?.some(active)) ||
      board.equipment?.some(active) || board.skills?.some(active) || !!board.terrain?.some(c => c?.some(active));
  }
  function spellArea(spell, choice) {
    const choices = spell?.spell_area_choices;
    if (choices?.length) return choices.includes(choice) ? choice : choices[0];
    return spell?.spell_area || "single";
  }
  const positions = [0, 1, 2].flatMap(col => [0, 1, 2].map(row => ({col, row})));
  function areaCells(board, area, col, row, origin) {
    switch (area) {
      case "all": return positions;
      case "front_row": {
        const front = frontRow(board);
        return positions.filter(p => p.row === front);
      }
      case "column": return positions.filter(p => p.col === col);
      case "splash_cross": return positions.filter(p => Math.abs(p.col - col) + Math.abs(p.row - row) <= 1);
      case "square": return origin ? square(origin) : [];
      default: return [{col, row}];
    }
  }
  // The server supplies the active traits. Check only the opposing board for
  // shielding and only the caster's own field for global range or 火云扇.
  function inRange(board, col, row, spell, caster, boostPierce) {
    const front = frontRow(board);
    if (front < 0 || row <= front) return true;
    const unit = board.units?.[col]?.[row];
    if (unit && !stealthed(unit) && (unit.has_taunt || unit.statuses?.["引魔"] > 0)) return true;
    if (fieldHas(caster, "has_global_spell_range")) return true;
    if ((spell.category === "火" || spell.category === "气") && !board.units?.[col]?.[row - 1] &&
        fieldHas(caster, "allow_open_lane_spell")) return true;
    const tagPierce = spell.pierce_companion_tag && unit?.is_companion && unit.tag?.includes(spell.pierce_companion_tag);
    return !!(spell.has_pierce || boostPierce || tagPierce) && !fieldHas(board, "has_shielding");
  }
  function spellTarget(board, col, row, spell, {side = "enemy", caster, choice, boostPierce, extra, extraSplash} = {}) {
    if (!board || board.defeated || !spell?.needs_target || !Number.isInteger(col) || !Number.isInteger(row) ||
        col < 0 || col > 2 || row < 0 || row > 2) return false;
    const unit = board.units?.[col]?.[row];
    const own = side === "own", enemy = side === "enemy";
    if (!enemy && !spell.allows_friendly_target && !(own && spell.can_attack !== false && !spell.is_sorcery)) return false;
    if (spell.friendly_target_only && (!own || !unit)) return false;
    if (spell.companion_target_only && !unit?.is_companion) return false;
    if (spell.requires_unstealthed_target && stealthed(unit)) return false;
    const area = extra ? (extraSplash ? "splash_cross" : "single") : spellArea(spell, choice);
    if (area === "front_row") return enemy && row === frontRow(board);
    const terrain = spell.is_sorcery ? null : board.terrain;
    if (area === "single") {
      if (enemy && stealthed(unit)) return !!spell.allows_stealth_target;
      if (!unit && (extra || !occupied(board.units, terrain, {col, row}))) return false;
    } else if (area === "square") {
      if (!squareOptions(board.units, col, row, terrain).length) return false;
    } else if (!areaCells(board, area, col, row).some(p => occupied(board.units, terrain, p))) {
      return false;
    }
    return !enemy || !!(extra && (spell.extra_target_ignore_range || extraSplash)) || inRange(board, col, row, spell, caster, boostPierce);
  }
  function coordinate(col, row) {
    if (globalThis.ArcaneI18n?.english()) return 'C' + (Number(col) + 1) + ' R' + (Number(row) + 1);
    return `${Number(col) + 1}列${Number(row) + 1}排`;
  }
  function squareLabel({ col, row }) {
    if (globalThis.ArcaneI18n?.english()) return 'Square C' + (col + 1) + '–' + (col + 2) + ' · R' + (row + 1) + '–' + (row + 2);
    return `${col + 1}–${col + 2}列 · ${row + 1}–${row + 2}排方阵`;
  }
  // Leave equal space on each side for tabs and optional paging. The final card
  // owns its full width, the others own only the strip visible to their left.
  function rack(width, count, layout, spread) {
    const pool = layout === "pool";
    const flat = layout === "flat";
    const available = Math.max(112, Math.floor(width) - 176);
    const face = Math.max(100, Math.min(pool ? 112 : 136, Math.round(width / 9)));
    const gap = flat ? Math.round((spread - 60) / 5) + 3 : 6;
    const minimum = flat ? face + gap : pool ? 74 : 43;
    const size = Math.max(1, Math.min(10, 1 + Math.floor((available - face) / minimum)));
    const visible = Math.max(1, Math.min(count, size));
    const step = Math.min(
      flat || pool ? face + gap : spread,
      Math.floor((available - face) / Math.max(1, visible - 1)),
    );
    return {
      size,
      dense: step < 76 && visible > 1,
      style: {
        "--face": face + "px",
        "--stride": step + "px",
        "--span": face + (visible - 1) * step + "px",
      },
    };
  }
  return { cells, square, squareOptions, coordinate, squareLabel, rack, frontRow, attackTarget, spellArea, spellTarget, areaCells };
});
