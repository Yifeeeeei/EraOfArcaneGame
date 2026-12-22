// The playback controls never connect to the match transport.
(function () {
  function controls(render) {
    const view = Vue.reactive({index:0, length:0, playing:false, speed:1, name:"", checkpoints:[], gap:false});
    let frames = [], timer;
    function stop() {
      clearTimeout(timer);
      view.playing = false;
    }
    function step(index,animate = false) {
      if (!animate) stop();
      index = Math.min(frames.length-1,Math.max(0,Number(index)));
      if (!frames[index]) return;
      view.index = index;
      view.gap = frames[index].gap;
      render(frames,index,animate);
      if (index === frames.length-1) stop();
    }
    function schedule() {
      clearTimeout(timer);
      if (!view.playing) return;
      timer = setTimeout(() => {
        step(view.index+1,true);
        schedule();
      }, 2300 / view.speed);
    }
    function toggle() {
      if (view.playing) return stop();
      if (view.index === frames.length-1) step(0);
      view.playing = true;
      schedule();
    }
    function init(replay) {
      frames = replay.frames;
      view.length = frames.length;
      view.name = replay.meta.players.join(" · ");
      frames.forEach(({state},i) => {
        if (i && frames[i-1].state.turn_number === state.turn_number && state.phase !== "game_over") return;
        view.checkpoints.push({i,label:state.phase === "game_over" ? "终局" : state.turn_number ? "回合 " + state.turn_number : "起手"});
      });
      step(0);
    }
    Vue.onUnmounted(stop);
    return {view,init,step,stop,toggle,schedule};
  }
  window.ArcanePlayback = {controls};
})();
