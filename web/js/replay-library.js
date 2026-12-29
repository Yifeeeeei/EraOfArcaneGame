Vue.createApp({
  setup() {
    const {ref}=Vue;
    const records=ref([]),ready=ref(false),error=ref(""),deleting=ref(""),notice=ref("");
    const hasCloud=ref(false),cloud=ref(false),page=ref(1),more=ref(false),query=ref(""),result=ref("");
    const sharing=ref(""),busy=ref(false),signedOut=ref(false);
    let request=0;
    async function refresh(number=1) {
      const token=++request;
      error.value=notice.value=deleting.value=sharing.value="";
      ready.value=false;
      records.value=[];
      more.value=signedOut.value=false;
      try {
        if(cloud.value) {
          const params=new URLSearchParams({page:number,q:query.value.trim(),result:result.value});
          const res=await fetch("/api/account/replays?"+params,{cache:"no-store"});
          if(token!==request)return;
          if(res.status===401){signedOut.value=true;return;}
          if(!res.ok)throw Error();
          const data=await res.json();
          if(token!==request)return;
          records.value=data.records;
          more.value=data.more;
        } else {
          const local=await ArcaneReplays.list();
          if(token!==request)return;
          records.value=local;
        }
        page.value=number;
      } catch {
        if(token===request)error.value=cloud.value?"暂时无法读取云端战绩，请稍后重试。":"无法读取本地记录，请检查存储权限。";
      } finally {if(token===request)ready.value=true;}
    }
    function switchTab(value) {
      cloud.value=value;
      history.replaceState(null,"",value?"/replays.html":"/replays.html?local");
      refresh();
    }
    async function remove(id) {
      if(cloud.value || busy.value)return;
      try {await ArcaneReplays.remove(id);await refresh();}
      catch {error.value="未能删除本地回放。";}
    }
    async function download(id) {
      busy.value=true;
      error.value="";
      try {await ArcaneReplays.exportFile(id);sharing.value="";}
      catch(e){error.value=e.message||"导出失败，请稍后重试。";}
      finally{busy.value=false;}
    }
    async function upload(event) {
      const file=event.target.files[0];
      event.target.value="";
      if(!file||busy.value)return;
      busy.value=true;
      try {
        const id=await ArcaneReplays.importFile(file);
        cloud.value=false;
        history.replaceState(null,"","/replays.html?local");
        await refresh();
        const index=records.value.findIndex(r=>r.id===id);
        if(index>0)records.value.unshift(...records.value.splice(index,1));
        notice.value="已导入本地收藏，未上传到服务器。";
      } catch(e){error.value=e.message||"无法导入回放。";}
      finally{busy.value=false;}
    }
    Vue.onMounted(async()=>{
      try {
        const res=await fetch("/api/account/config");
        hasCloud.value=res.ok && !!(await res.json()).replays;
      } catch {}
      cloud.value=hasCloud.value&&!new URLSearchParams(location.search).has("local");
      refresh();
      window.addEventListener("pageshow",e=>{if(e.persisted)refresh();});
    });
    return {records,ready,error,deleting,remove,refresh,switchTab,cloud,hasCloud,page,more,query,result,
      download,upload,sharing,notice,busy,signedOut,crest:ArcaneUI.crest,
      size:n=>n<1048576?(n/1024).toFixed(1)+" KB":(n/1048576).toFixed(2)+" MB",
      date:t=>new Date(t).toLocaleString(ArcaneI18n.language,{dateStyle:"medium",timeStyle:"short"})};
  },
}).use(ArcaneI18n).mount("#app");
