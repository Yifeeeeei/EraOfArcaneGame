/* Shared presentation only. Match rules and decisions remain in game.js. */
(function (root) {
  "use strict";
  const KEY = "eraofarcane.preferences.v1";
  const IMAGE_BASE =
    "https://raw.githubusercontent.com/Yifeeeeei/ArcaneImages/main/";
  const defaults = {
    motion: "full", effects: "normal", largeText: false, manualTriggerOrder: false,
    fanLayout: "fan", fanSpread: 105,
    muted: false, musicVolume: 35, sfxVolume: 72,
  };
  const volumeKeys = ["musicVolume", "sfxVolume"];
  const audioKeys = ["muted", ...volumeKeys];
  function preferences() {
    try {
      const p = { ...defaults, ...JSON.parse(localStorage.getItem(KEY) || "{}") };
      p.fanLayout = p.fanLayout === "flat" ? "flat" : "fan";
      p.fanSpread = Math.max(60, Math.min(125, Number(p.fanSpread) || defaults.fanSpread));
      p.muted = p.muted === true;
      for (const key of volumeKeys) {
        p[key] = Number.isFinite(p[key])
          ? Math.max(0, Math.min(100, Math.round(p[key])))
          : defaults[key];
      }
      return p;
    } catch {
      return { ...defaults };
    }
  }
  function apply() {
    const p = preferences();
    document.documentElement.classList.toggle(
      "reduce-motion",
      p.motion === "reduced",
    );
    document.documentElement.classList.toggle("large-text", !!p.largeText);
    document.documentElement.dataset.effects = p.effects;
    return p;
  }
  function save(p) {
    try {
      const before = preferences();
      localStorage.setItem(KEY, JSON.stringify(p));
      const next = apply();
      const event = new CustomEvent("arcane-preferences", { detail: next });
      // Adjusting the mix must not clear a spell or resend trigger preferences.
      const changed = Object.keys(defaults).filter(key => next[key] !== before[key]);
      event.audioOnly = changed.length > 0 && changed.every(key => audioKeys.includes(key));
      root.dispatchEvent(event);
      return true;
    } catch {
      toast("浏览器无法保存设置");
      return false;
    }
  }
  const crest =
    '<img class="brand-mark" src="/assets/brand/arcane-emblem.png" alt="" aria-hidden="true" decoding="async">';
  function toast(message) {
    document.querySelector(".arcane-toast")?.remove();
    const node = document.createElement("div");
    node.className = "arcane-toast";
    node.setAttribute("role", "status");
    node.textContent = message;
    document.body.append(node);
    setTimeout(() => node.remove(), 3200);
  }
  function dialog(title, content, afterOpen, afterClose) {
    const previous = document.activeElement;
    const host = document.createElement("div");
    host.className = "arcane-dialog-backdrop";
    host.innerHTML =
      '<section class="arcane-dialog" role="dialog" aria-modal="true" aria-label="' +
      title +
      '"><button class="btn icon-btn dialog-close" aria-label="关闭">×</button><h2>' +
      title +
      "</h2>" +
      content +
      "</section>";
    function close() {
      host.remove();
      document.removeEventListener("keydown", keydown);
      previous?.focus();
      afterClose?.();
    }
    function keydown(e) {
      if (e.key === "Escape") {
        e.preventDefault();
        close();
      }
      if (e.key === "Tab") {
        const nodes = [
          ...host.querySelectorAll("button,input,select,textarea,a[href]"),
        ].filter((n) => !n.disabled && n.getClientRects().length);
        const first = nodes[0],
          last = nodes.at(-1);
        if (e.shiftKey && document.activeElement === first) {
          e.preventDefault();
          last.focus();
        } else if (!e.shiftKey && document.activeElement === last) {
          e.preventDefault();
          first.focus();
        }
      }
    }
    host.addEventListener("click", (e) => {
      if (e.target === host || e.target.closest(".dialog-close")) close();
    });
    document.addEventListener("keydown", keydown);
    document.body.append(host);
    host.querySelector("button").focus();
    afterOpen?.(host, close);
    return close;
  }
  function settings() {
    const p = preferences();
    let previewed = false;
    dialog(
      "界面设置",
      '<div class="settings-body">' +
      '<label class="setting-row">全部静音<input type="checkbox" name="muted"></label>' +
      '<div class="setting-row volume-row"><label for="music-volume">音乐音量</label><input id="music-volume" name="musicVolume" type="range" min="0" max="100"><output for="music-volume"></output></div>' +
      '<div class="setting-row volume-row"><label for="sfx-volume">音效音量</label><input id="sfx-volume" name="sfxVolume" type="range" min="0" max="100"><output for="sfx-volume"></output></div>' +
      '<label class="setting-row">动态效果<select name="motion"><option value="full">标准</option><option value="reduced">减少动态效果</option></select></label><label class="setting-row">特效强度<select name="effects"><option value="normal">标准</option><option value="low">轻量</option><option value="off">关闭</option></select></label><label class="setting-row">较大文字<input type="checkbox" name="largeText"></label>' +
      '<label class="setting-row">手牌排列<select name="fanLayout"><option value="fan">扇形</option><option value="flat">平铺</option></select></label>' +
      '<label class="setting-row">手牌间距<input name="fanSpread" type="range" min="60" max="125" aria-label="手牌间距"></label>' +
      '<label class="setting-row">同时触发的效果<select name="triggerOrder"><option value="auto">自动排序</option><option value="manual">手动排序</option></select></label>' +
      '<p class="setting-order-help">1v1 中，在你的回合决定双方公开效果的结算顺序。更改从下一组生效。</p></div><div class="dialog-footer"><button class="btn btn-primary" data-save>保存</button></div>',
      (host, close) => {
        host.classList.add("arcane-settings");
        const muted = host.querySelector("[name=muted]");
        const sliders = volumeKeys.map(key => host.querySelector("[name=" + key + "]"));
        muted.checked = p.muted;
        function readAudio() {
          const values = { muted: muted.checked };
          for (const slider of sliders) values[slider.name] = slider.valueAsNumber;
          return values;
        }
        function preview() {
          previewed = true;
          root.ArcaneAudio?.setPreferences({ ...p, ...readAudio() });
        }
        muted.oninput = preview;
        for (const slider of sliders) {
          slider.value = p[slider.name];
          const update = () => {
            const percent = slider.value + "%";
            slider.nextElementSibling.value = percent;
            slider.setAttribute("aria-valuetext", percent);
          };
          update();
          slider.oninput = () => {
            update();
            preview();
          };
        }
        host.querySelector("[name=sfxVolume]").onchange = () => {
          if (!muted.checked) root.ArcaneAudio?.play("draw");
        };
        host.querySelector("[name=motion]").value = p.motion;
        host.querySelector("[name=effects]").value = p.effects;
        host.querySelector("[name=largeText]").checked = p.largeText;
        host.querySelector("[name=fanLayout]").value = p.fanLayout;
        host.querySelector("[name=fanSpread]").value = p.fanSpread;
        host.querySelector("[name=triggerOrder]").value = p.manualTriggerOrder ? "manual" : "auto";
        host.querySelector("[data-save]").onclick = () => {
          const values = {
            ...readAudio(),
            fanLayout: host.querySelector("[name=fanLayout]").value,
            fanSpread: host.querySelector("[name=fanSpread]").valueAsNumber,
            motion: host.querySelector("[name=motion]").value,
            effects: host.querySelector("[name=effects]").value,
            manualTriggerOrder: host.querySelector("[name=triggerOrder]").value === "manual",
            largeText: host.querySelector("[name=largeText]").checked,
          };
          // Keep changes from other tabs to settings left untouched here.
          const next = preferences();
          const changed = Object.keys(values).filter(
            key => values[key] !== p[key] && values[key] !== next[key],
          );
          if (!changed.length) return close();
          for (const key of changed) next[key] = values[key];
          if (save(next)) {
            previewed = false;
            close();
            toast("设置已保存");
          }
        };
      },
      () => {
        if (previewed) root.ArcaneAudio?.setPreferences(preferences());
      },
    );
  }
  const elementNames = {
    火: "fire",
    水: "water",
    气: "air",
    地: "earth",
    光: "light",
    暗: "dark",
    无: "none",
  };
  function elementIcon(k) {
    return "/assets/elements/" + (elementNames[k] || "none") + ".png";
  }
  // Adventure cards have stable content IDs, including virtual trigger sources.
  // The bridge panorama and its enemy portrait are separate paintings.
  function adventureScene(id) {
    return id === "bridge" ? "shadow" : id;
  }
  function image(card) {
    if (card?.hidden || card?.is_hidden) return "/assets/card-back.png";
    const portrait = /^adventure-([a-z][a-z0-9_]*)$/.exec(card?.number)?.[1];
    if (portrait) return "/assets/adventure/" + adventureScene(portrait) + ".webp";
    return card?.output_path
      ? IMAGE_BASE +
          card.output_path.replace(/\\/g, "/").replace(/\/{2,}/g, "/")
      : "/images/card-back.svg";
  }
  function artworkPath(card) {
    if (!card || card.hidden || card.is_hidden) return "";
    return root.ArcaneArtworkIndex?.[card.number] || "";
  }
  function artwork(card) {
    const path = artworkPath(card);
    return path ? IMAGE_BASE + path : image(card);
  }
  // Cover crops discard different amounts at different viewport aspect ratios.
  // Convert an original-image point into the CSS alignment for this viewport.
  function artFocusPosition(point, imageWidth, imageHeight, width, height) {
    if (![imageWidth, imageHeight, width, height].every((n) => n > 0))
      return "50% 40%";
    const scale = Math.max(width / imageWidth, height / imageHeight);
    function axis(percent, scaled, viewport) {
      const overflow = scaled - viewport;
      if (overflow < 0.01) return 50;
      return Math.max(
        0,
        Math.min(
          100,
          (((scaled * percent) / 100 - viewport / 2) / overflow) * 100,
        ),
      );
    }
    return `${axis(point[0], imageWidth * scale, width)}% ${axis(point[1], imageHeight * scale, height)}%`;
  }
  function updateArtFocus(img) {
    if (
      img.dataset.artwork !== "true" ||
      img.hasAttribute("data-art-fallback") ||
      !img.naturalWidth ||
      !img.clientWidth ||
      !img.clientHeight
    )
      return;
    const point = [
      Number(img.dataset.artFocusX),
      Number(img.dataset.artFocusY),
    ];
    if (!point.every(Number.isFinite) || img.dataset.artFocusX === undefined)
      return;
    img.style.setProperty(
      "--art-position",
      artFocusPosition(
        point,
        img.naturalWidth,
        img.naturalHeight,
        img.clientWidth,
        img.clientHeight,
      ),
    );
  }
  const artObserver = root.ResizeObserver
    ? new root.ResizeObserver((entries) =>
        entries.forEach(({ target }) => updateArtFocus(target)),
      )
    : null;
  function artworkUnmounted(vnode) {
    artObserver?.unobserve(vnode.el);
  }
  function artworkLoaded(event, observe = true) {
    const img = event.target;
    if ((img.currentSrc || img.src).includes("/drawings/")) {
      img.removeAttribute("data-art-fallback");
      updateArtFocus(img);
      if (observe && img.dataset.artFocusX !== undefined)
        artObserver?.observe(img);
    }
  }
  function artAttrs(card, observe = true) {
    const point =
      artworkPath(card) && root.ArcaneArtworkFocusIndex?.[card.number];
    return {
      src: artwork(card),
      "data-artwork": artworkPath(card) ? "true" : null,
      "data-art-type": card?.type || null,
      "data-card-src": image(card),
      "data-art-focus-x": point ? point[0] : null,
      "data-art-focus-y": point ? point[1] : null,
      onLoad: observe ? artworkLoaded : (event) => artworkLoaded(event, false),
      ...(observe ? { onVnodeUnmounted: artworkUnmounted } : {}),
    };
  }
  function imageError(e) {
    const img = e.target;
    artObserver?.unobserve(img);
    img.style.removeProperty("--art-position");
    const url = img.getAttribute("src") || "";
    if (img.dataset.artwork === "true" && url.includes("/drawings/")) {
      img.setAttribute("data-art-fallback", "true");
      img.src = img.dataset.cardSrc || "/images/card-back.svg";
    } else if (!url.includes("/images/card-back.svg")) {
      img.src = "/images/card-back.svg";
      img.classList.add("image-unavailable");
    }
  }
  function cost(cost) {
    const entries = Object.entries(cost || {}).filter(([, n]) => n > 0);
    return entries.length ? entries.map(([e, n]) => e + n).join(" ") : "免费";
  }
  async function request(url, options = {}) {
    const r = await fetch(url, options);
    let body;
    try {
      body = await r.json();
    } catch {
      throw Error("服务器返回无效响应");
    }
    if (!r.ok || body?.error) throw Error(body?.error || "请求失败");
    return body;
  }
  function download(name, text, type = "text/plain") {
    const link = document.createElement("a");
    const url = URL.createObjectURL(new Blob([text], { type }));
    link.href = url;
    link.download = name;
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  root.ArcaneUI = {
    preferences,
    apply,
    save,
    crest,
    toast,
    dialog,
    settings,
    elementIcon,
    adventureScene,
    image,
    artwork,
    artAttrs,
    artworkLoaded,
    artFocusPosition,
    imageError,
    cost,
    request,
    download,
  };
  apply();
  if (!artObserver)
    root.addEventListener("resize", () => {
      document
        .querySelectorAll('img[data-artwork="true"]')
        .forEach(updateArtFocus);
    });
  root.addEventListener("storage", (e) => {
    if (e.key === KEY || e.key === null) {
      const next = apply();
      root.ArcaneAudio?.setPreferences(next);
    }
  });
  document.addEventListener("click", (e) => {
    if (e.target.closest("[data-open-settings]")) settings();
  });
})(window);
