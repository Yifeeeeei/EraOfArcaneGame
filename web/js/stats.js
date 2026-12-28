(() => {
  const { ref, computed, onMounted } = Vue;
  const empty = () => ({
    days: "0",
    mode: "1v1",
    side: "pvp",
    order: "",
    source: "",
    profile: "",
    version: "",
    group: "",
    clauses: [],
  });
  const groups = {
    "": "卡牌排行",
    opponent: "敌方对位",
    copies: "携带数量",
    initiative: "先后手",
    month: "月度趋势",
    version: "版本对比",
  };
  const kinds = {
    own: "己方携带",
    used: "己方用过",
    without: "己方未带",
    enemy: "敌方携带",
    enemyUsed: "敌方用过",
  };
  const sides = {
    pvp: "纯真人对战",
    vsbot: "真人对阵 AI · 看真人",
    bot: "AI 操控席位",
    human: "所有真人席位",
    mixed: "含 AI 对局 · 双方",
    all: "全部席位",
  };
  const cardLabel = (c) => c.name + " · " + c.number;
  Vue.createApp({
    setup() {
      const form = ref(empty()),
        report = ref(null),
        cards = ref({}),
        busy = ref(false),
        error = ref(""),
        login = ref(false);
      const applied = ref(""),
        group = ref(""),
        sort = ref("games"),
        desc = ref(true),
        type = ref("全部"),
        search = ref("");
      const catalog = computed(() => Object.values(cards.value));
      const isCards = computed(() => ["", "opponent"].includes(group.value));
      const columns = computed(() => {
        const out = [
          ["games", "对局"],
          ["seats", "席位"],
          ["share", isCards.value ? "携带率" : "占比"],
          ["win", group.value === "opponent" ? "己方胜率" : group.value ? "胜率" : "携带胜率"],
        ];
        if (!group.value)
          out.push(
            ["use", "使用率"],
            ["useWin", "使用胜率"],
            ["hand", "上手率"],
            ["learn", "学习率"],
            ["activate", "发动率"],
            ["first", "首用"],
            ["mean", "场均"],
            ["full", "满编率"],
          );
        const skip = {
          人物: ["use", "useWin", "hand", "learn", "first", "mean", "full"],
          技能: ["hand", "full"],
          伙伴: ["learn"],
          道具: ["learn"],
        };
        return out.filter(([k]) => !skip[type.value]?.includes(k));
      });
      function value(r, k) {
        const t = cards.value[r.key]?.type;
        if (t === "人物" && ["use", "useWin", "mean", "first", "full"].includes(k)) return null;
        if ((k === "learn" && t !== "技能") || (k === "hand" && !["伙伴", "道具"].includes(t))) return null;
        return r[k] ?? r.metrics[k];
      }
      const rows = computed(() =>
        (report.value?.rows || [])
          .filter((r) => {
            if (!isCards.value) return true;
            const c = cards.value[r.key];
            return (
              (type.value === "全部" || c?.type === type.value) &&
              (!search.value || r.key.includes(search.value) || c?.name.includes(search.value))
            );
          })
          .sort((a, b) => {
            if (group.value === "month" && sort.value === "key") return b.key.localeCompare(a.key);
            const x = value(a, sort.value),
              y = value(b, sort.value);
            if (x == null || y == null) return (x == null) - (y == null);
            return (desc.value ? y - x : x - y) || a.key.localeCompare(b.key);
          }),
      );
      function format(r, k) {
        const n = value(r, k);
        return n == null ? "—" : ["games", "seats", "first", "mean"].includes(k) ? n : n + "%";
      }
      function label(k, dimension = group.value) {
        if (dimension === "copies") return k + " 张";
        return { first: "先手方", second: "后手方", legacy: "历史未知" }[k] || k;
      }
      function sortBy(k) {
        desc.value = sort.value === k ? !desc.value : true;
        sort.value = k;
      }
      async function apply() {
        if (busy.value) return;
        busy.value = true;
        error.value = "";
        login.value = false;
        try {
          if (!catalog.value.length) cards.value = await ArcaneUI.request("/api/cards");
          const { clauses, ...opts } = form.value;
          const q = new URLSearchParams(opts);
          const summary = [opts.mode, sides[opts.side], +opts.days ? "近 " + opts.days + " 天" : "全部时间"];
          if (opts.version) summary.push(label(opts.version, "version"));
          if (opts.order) summary.push(label(opts.order, "initiative"));
          if (opts.source) summary.push(opts.source === "external" ? "外部 Agent（自报）" : "服务器 AI");
          if (opts.profile)
            summary.push(
              opts.source === "external" ? opts.profile.toLowerCase() : report.value.profiles[opts.profile],
            );
          if (opts.group === "copies" && clauses[0]?.kind !== "own")
            throw Error("请将第一条条件设为己方携带。");
          for (const c of clauses) {
            const matches = catalog.value.filter((x) => [cardLabel(x), x.number, x.name].includes(c.text));
            if (matches.length !== 1) throw Error("请从列表选择具体卡牌，或输入完整编号。");
            const rule = c.kind + ":" + matches[0].number;
            if (q.getAll("card").includes(rule)) throw Error("请移除重复条件。");
            q.append("card", rule);
            summary.push(kinds[c.kind] + " " + matches[0].name);
          }
          const res = await fetch("/api/stats?" + q, { cache: "no-store" });
          login.value = res.status === 401;
          if (res.status === 404) throw Error("此服务器暂未开放环境统计。");
          const data = await res.json();
          if (!res.ok) throw Error(data.error || "查询失败");
          applied.value = summary.join("　·　");
          report.value = data;
          group.value = opts.group;
          sort.value = opts.group === "month" ? "key" : "games";
          desc.value = true;
          type.value = "全部";
          search.value = "";
        } catch (e) {
          error.value = e.message;
        } finally {
          busy.value = false;
        }
      }
      function reset() {
        if (busy.value) return;
        form.value = empty();
        apply();
      }
      function focus(id) {
        const card = cards.value[id];
        if (!card || busy.value) return;
        const text = cardLabel(card);
        const kind = group.value === "opponent" ? "enemy" : "own";
        const remaining = form.value.clauses.filter(
          (c) => !(c.kind === kind && [text, id, card.name].includes(c.text)),
        );
        if (remaining.length >= 3) {
          error.value = "已有三条条件，请先移除一条。";
          return;
        }
        form.value.clauses =
          kind === "enemy" ? [...remaining, { kind, text }] : [{ kind, text }, ...remaining];
        form.value.group = "";
        apply();
      }
      onMounted(apply);
      return {
        ui: ArcaneUI,
        form,
        groups,
        kinds,
        sides,
        cardLabel,
        report,
        cards,
        busy,
        error,
        login,
        applied,
        group,
        sort,
        desc,
        type,
        search,
        catalog,
        isCards,
        columns,
        rows,
        format,
        label,
        sortBy,
        apply,
        reset,
        focus,
      };
    },
  }).mount("#app");
})();
