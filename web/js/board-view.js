/* Presentation coordinates only. Wire coordinates always remain unchanged. */
(function (root, factory) {
  const view = factory();
  if (typeof module === "object" && module.exports) module.exports = view;
  else root.ArcaneBoardView = view;
})(typeof window === "undefined" ? globalThis : window, function () {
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
  // Range applies to the chosen cell. Any of the four covered cells
  // can supply the unit, including a unit behind the front row.
  function squareOptions(units, col, row) {
    const options = [];
    for (let c = Math.max(0, col - 1); c <= Math.min(1, col); c++) {
      for (let r = Math.max(0, row - 1); r <= Math.min(1, row); r++) {
        const origin = { col: c, row: r };
        if (square(origin).some(p => units?.[p.col]?.[p.row])) {
          options.push({ ...origin, label: squareLabel(origin) });
        }
      }
    }
    return options;
  }
  function coordinate(col, row) {
    return `${Number(col) + 1}列${Number(row) + 1}排`;
  }
  function squareLabel({ col, row }) {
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
  return { cells, square, squareOptions, coordinate, squareLabel, rack };
});
