Vue.createApp({
  setup() {
    const records = Vue.ref([]), ready = Vue.ref(false), error = Vue.ref(""), deleting = Vue.ref("");
    const total = Vue.computed(() => records.value.reduce((sum,r)=>sum+r.bytes,0));
    async function refresh() {
      try {
        records.value = await ArcaneReplays.list();
        ready.value = true;
        error.value = "";
      } catch { error.value = "无法读取本地记录，请检查站点存储权限。"; }
    }
    async function remove(id) {
      try {
        await ArcaneReplays.remove(id);
        deleting.value = "";
        await refresh();
      } catch { error.value = "未能删除回放，请稍后重试。"; }
    }
    Vue.onMounted(() => {
      refresh();
      window.addEventListener("pageshow", e => {if (e.persisted) refresh();});
    });
    return {records,ready,error,deleting,total,remove,crest:ArcaneUI.crest,
      size:n=>n<1048576 ? (n/1024).toFixed(1)+" KB" : (n/1048576).toFixed(2)+" MB",
      date:t=>new Date(t).toLocaleString("zh-CN",{dateStyle:"medium",timeStyle:"short"})};
  },
}).mount("#app");
