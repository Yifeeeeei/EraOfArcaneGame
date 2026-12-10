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
  function coordinate(col, row) {
    return `${Number(col) + 1}列${Number(row) + 1}排`;
  }
  function squareLabel({ col, row }) {
    return `${col + 1}–${col + 2}列 · ${row + 1}–${row + 2}排方阵`;
  }
  return { cells, square, coordinate, squareLabel };
});
