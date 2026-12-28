/* Both player entry points use the same pinned, validated official catalog. */
(function () {
  const { ref, computed, onMounted, onUnmounted, nextTick } = Vue;
  window.ArcanePreconstructedPicker = {
    props: {
      cards: { type: Object, required: true },
      busy: Boolean,
      error: { type: String, default: "" },
      actionLabel: { type: String, default: "选用" },
    },
    emits: ["pick", "close"],
    setup(props, { emit }) {
      const dialog = ref(null),
        catalog = ref(null),
        group = ref("新手入门"),
        loading = ref(true),
        loadError = ref("");
      const controller = new AbortController();
      const opener = document.activeElement;
      const entries = computed(() =>
        (catalog.value?.decks || []).map((recipe) => {
          const category = recipe.id.split("/")[0];
          // Keep the published name intact when importing a tournament deck.
          const result = category === "冠军卡组"
            ? recipe.name.match(/^(第.+?届巫师大会)(冠军|亚军)-([^-]+)-(.+)$/)
            : null;
          return {
            recipe,
            category,
            title: result ? result[4] : recipe.name,
            award: result ? result[1] + " · " + result[2] + " " + result[3] : "",
            runnerUp: result?.[2] === "亚军",
          };
        }),
      );
      const groups = computed(() => {
        const available = new Set(entries.value.map((item) => item.category));
        return [...new Set(["新手入门", "基础包", "王权纷争", "冠军卡组", ...available])]
          .filter((name) => available.has(name)).concat("全部");
      });
      const recipes = computed(() => {
        const visible = entries.value.filter(
          (item) => group.value === "全部" || item.category === group.value,
        );
        return visible.sort((a, b) =>
          (group.value === "冠军卡组" ? 0 : (b.recipe.stars || 0) - (a.recipe.stars || 0)) ||
          Number(a.runnerUp) - Number(b.runnerUp),
        );
      });
      function hero(recipe) {
        return props.cards[ArcaneDecks.parse(recipe.deckCode).hero];
      }
      function close() {
        if (!props.busy) emit("close");
      }
      function keydown(event) {
        if (event.key === "Escape") {
          event.stopPropagation();
          close();
        }
        if (event.key !== "Tab") return;
        const nodes = [
          ...dialog.value.querySelectorAll("button:not(:disabled), a[href]"),
        ];
        const first = nodes[0],
          last = nodes.at(-1);
        if (event.shiftKey && document.activeElement === first) {
          event.preventDefault();
          last?.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault();
          first?.focus();
        }
      }
      async function load() {
        loading.value = true;
        loadError.value = "";
        try {
          catalog.value = await ArcaneUI.request(
            "/assets/preconstructed-decks.json",
            {
              cache: "no-cache",
              signal: controller.signal,
            },
          );
          if (!groups.value.includes(group.value)) group.value = "全部";
        } catch (e) {
          if (e.name !== "AbortError")
            loadError.value = "预组卡组加载失败，请重试";
        } finally {
          loading.value = false;
        }
      }
      onMounted(async () => {
        await nextTick();
        dialog.value.querySelector("button")?.focus();
        load();
      });
      onUnmounted(() => {
        controller.abort();
        if (opener?.isConnected) opener.focus();
      });
      return {
        dialog,
        catalog,
        group,
        loading,
        loadError,
        groups,
        recipes,
        hero,
        close,
        keydown,
        load,
        artAttrs: ArcaneUI.artAttrs,
        imageError: ArcaneUI.imageError,
      };
    },
    template: `
      <div class="arcane-dialog-backdrop" @click.self="close">
        <section ref="dialog" class="arcane-dialog preconstructed-dialog" role="dialog"
          aria-modal="true" aria-label="预组卡组" @keydown="keydown">
          <button class="btn dialog-close" aria-label="关闭预组卡组" @click="close" :disabled="busy">×</button>
          <h2>预组卡组</h2>
          <p class="preconstructed-intro">星级代表对战强度，初次游玩推荐「新手入门」。</p>
          <p v-if="loading" role="status">正在读取预组…</p>
          <div v-else-if="loadError" class="notice-error" role="alert">
            {{ loadError }} <button class="mini-btn" @click="load">重试</button>
          </div>
          <template v-else>
            <div class="preconstructed-tabs" aria-label="预组分类">
              <button v-for="item in groups" :key="item" class="mini-btn"
                :aria-pressed="group===item" @click="group=item" :disabled="busy">{{ item==='冠军卡组'?'巫师大会':item }}</button>
            </div>
            <div class="preconstructed-list" :key="group">
              <button v-for="({recipe, title, award}, index) in recipes" :key="recipe.id" class="preconstructed-deck"
                :aria-label="actionLabel+' '+recipe.name+' · '+recipe.version.join(' / ')"
                :aria-describedby="'preset-guide-'+index"
                @click="$emit('pick',recipe)" :disabled="busy">
                <span class="preconstructed-hero card-art">
                  <img v-bind="artAttrs(hero(recipe))" loading="lazy" @error="imageError" alt="" />
                </span>
                <span class="preconstructed-info" :id="'preset-guide-'+index">
                  <span v-if="award" class="preconstructed-award">{{ award }}</span>
                  <span class="preconstructed-title">
                    <strong>{{ title }}</strong>
                    <span v-if="recipe.stars" class="preconstructed-rating" role="img"
                      :aria-label="'强度 '+recipe.stars+' 星，满分 5 星'">
                      <span aria-hidden="true">强度</span>
                      <i v-for="n in 5" :key="n" :class="{lit:n<=recipe.stars}"></i>
                    </span>
                  </span>
                  <span class="preconstructed-guide">{{ recipe.guide }}</span>
                </span>
                <span class="preconstructed-action">{{ busy?'处理中…':actionLabel }} ›</span>
              </button>
            </div>
            <p v-if="error" class="notice-error" role="alert">{{ error }}</p>
            <footer class="preconstructed-source">
              <span>{{ recipes.length }} 套卡组</span>
              <a :href="'https://github.com/Yifeeeeei/ArcaneDecks/tree/'+catalog.revision" target="_blank" rel="noopener">预组来源 ↗</a>
            </footer>
          </template>
        </section>
      </div>`,
  };
})();
