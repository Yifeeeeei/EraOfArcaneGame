/* Shared presentation only. Match rules and decisions remain in game.js. */
(function (root) {
  "use strict";
  const KEY = "eraofarcane.preferences.v1";
  let PREVIEWS = root.ArcaneArtBase ? root.ArcaneArtBase + "previews/" : "/assets/card-previews/";
  let REMOTE_ART = root.ArcaneArtBase ||
    "https://raw.githubusercontent.com/Yifeeeeei/ArcaneImages/main/";
  const MISSING_CARD = "/images/card-back.svg";
  const defaults = {
    language: "zh-CN", motion: "full", effects: "normal", largeText: false,
    fanLayout: "fan", fanSpread: 105, cardPreviews: true,
    muted: false, musicVolume: 35, sfxVolume: 72,
  };
  const volumeKeys = ["musicVolume", "sfxVolume"];
  const audioKeys = ["muted", ...volumeKeys];
  function preferences() {
    try {
      const p = { ...defaults, ...JSON.parse(localStorage.getItem(KEY) || "{}") };
      p.language = p.language === "en" ? "en" : "zh-CN";
      p.fanLayout = p.fanLayout === "flat" ? "flat" : "fan";
      p.cardPreviews = p.cardPreviews !== false;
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
  let lastPreferences;
  function apply() {
    const p = preferences();
    lastPreferences = p;
    root.ArcaneI18n?.setLanguage(p.language);
    document.documentElement.classList.toggle(
      "reduce-motion",
      p.motion === "reduced",
    );
    lastPreferences = p;
    root.ArcaneI18n?.setLanguage(p.language);
    document.documentElement.classList.toggle("large-text", !!p.largeText);
    document.documentElement.dataset.effects = p.effects;
    refreshCardPreviews(p.cardPreviews);
    return p;
  }
  function save(p) {
    try {
      const before = preferences();
      localStorage.setItem(KEY, JSON.stringify(p));
      const next = apply();
      const event = new CustomEvent("arcane-preferences", { detail: next });
      // Image changes are handled by apply(). Leave active spells and choices alone.
      const changed = Object.keys(defaults).filter(key => key !== "language" && key !== "cardPreviews" && next[key] !== before[key]);
      if (!changed.length) return true;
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
    const refresh = () => { node.textContent = root.ArcaneI18n?.message(message) || message; };
    refresh();
    const unsubscribe = root.ArcaneI18n?.subscribe(refresh);
    document.body.append(node);
    setTimeout(() => { unsubscribe?.(); node.remove(); }, 3200);
  }
  function dialog(title, content, afterOpen, afterClose) {
    const previous = document.activeElement;
    const tr = text => root.ArcaneI18n?.message(text) || text;
    title = tr(title);
    const host = document.createElement("div");
    host.className = "arcane-dialog-backdrop";
    host.innerHTML =
      '<section class="arcane-dialog" role="dialog" aria-modal="true" aria-label="' +
      title +
      '"><button class="btn icon-btn dialog-close" aria-label="' + tr("关闭") + '">×</button><h2>' +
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
    const label = text => root.ArcaneI18n?.message(text) || text;
    dialog(
      "界面设置",
      '<div class="settings-body">' +
      '<label class="setting-row">' + label("语言") + '<select name="language"><option value="zh-CN" lang="zh-CN">简体中文</option><option value="en" lang="en">English</option></select></label>' +
      '<label class="setting-row">' + label("全部静音") + '<input type="checkbox" name="muted"></label>' +
      '<div class="setting-row volume-row"><label for="music-volume">' + label("音乐音量") + '</label><input id="music-volume" name="musicVolume" type="range" min="0" max="100"><output for="music-volume"></output></div>' +
      '<div class="setting-row volume-row"><label for="sfx-volume">' + label("音效音量") + '</label><input id="sfx-volume" name="sfxVolume" type="range" min="0" max="100"><output for="sfx-volume"></output></div>' +
      '<label class="setting-row">' + label("动态效果") + '<select name="motion"><option value="full">' + label("标准") + '</option><option value="reduced">' + label("减少动态效果") + '</option></select></label><label class="setting-row">' + label("特效强度") + '<select name="effects"><option value="normal">' + label("标准") + '</option><option value="low">' + label("轻量") + '</option><option value="off">' + (root.ArcaneI18n?.english() ? 'Off' : '关闭') + '</option></select></label><label class="setting-row">' + label("较大文字") + '<input type="checkbox" name="largeText"></label>' +
      '<label class="setting-row">' + label("高清卡图加载失败时使用低清备份") + '<input type="checkbox" name="cardPreviews"></label>' +
      '<label class="setting-row">' + label("手牌排列") + '<select name="fanLayout"><option value="fan">' + label("扇形") + '</option><option value="flat">' + label("平铺") + '</option></select></label>' +
      '<label class="setting-row">' + label("手牌间距") + '<input name="fanSpread" type="range" min="60" max="125" aria-label="' + label("手牌间距") + '"></label>' +
      '<p class="setting-order-help">' + label("1v1 中，在你的回合决定双方公开效果的结算顺序。更改从下一组生效。") + '</p></div><div class="dialog-footer"><button class="btn btn-primary" data-save>' + label("保存") + '</button></div>',
      (host, close) => {
        host.classList.add("arcane-settings");
        const muted = host.querySelector("[name=muted]");
        const sliders = volumeKeys.map(key => host.querySelector("[name=" + key + "]"));
        host.querySelector("[name=language]").value = p.language;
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
        host.querySelector("[name=cardPreviews]").checked = p.cardPreviews;
        host.querySelector("[name=fanLayout]").value = p.fanLayout;
        host.querySelector("[name=fanSpread]").value = p.fanSpread;
        host.querySelector("[data-save]").onclick = () => {
          const values = {
            ...readAudio(),
            language: host.querySelector("[name=language]").value,
            fanLayout: host.querySelector("[name=fanLayout]").value,
            fanSpread: host.querySelector("[name=fanSpread]").valueAsNumber,
            motion: host.querySelector("[name=motion]").value,
            effects: host.querySelector("[name=effects]").value,
            largeText: host.querySelector("[name=largeText]").checked,
            cardPreviews: host.querySelector("[name=cardPreviews]").checked,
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
    if (card?.number === "tutorial-six") return "/assets/tutorial-six.png";
    const portrait = /^adventure-([a-z][a-z0-9_]*)$/.exec(card?.number)?.[1];
    if (portrait) return "/assets/adventure/" + adventureScene(portrait) + ".webp";
    const path = card?.output_path?.replace(/\\/g, "/").replace(/\/{2,}/g, "/");
    return path?.startsWith("output/") ? REMOTE_ART + path : MISSING_CARD;
  }
  function artworkPath(card) {
    if (!card || card.hidden || card.is_hidden) return "";
    return root.ArcaneArtworkIndex?.[card.number] || "";
  }
  function artwork(card) {
    const path = artworkPath(card);
    return path ? REMOTE_ART + path : image(card);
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
    // Vue reuses the same slot when a different card takes its place.
    const src = img.getAttribute("src") || "";
    if (img.dataset.artwork !== "true" || !src.includes("/drawings/")) {
      artObserver?.unobserve(img);
      img.style.removeProperty("--art-position");
      if (img.dataset.artwork !== "true") img.removeAttribute("data-art-fallback");
      else if (src.includes("/output/")) img.setAttribute("data-art-fallback", "true");
      return;
    }
    img.removeAttribute("data-art-fallback");
    updateArtFocus(img);
    if (observe && img.dataset.artFocusX !== undefined)
      artObserver?.observe(img);
  }
  function artAttrs(card, observe = true) {
    const path = artworkPath(card);
    const art = path ? REMOTE_ART + path : null;
    const src = art || image(card);
    const isCard = src.startsWith(REMOTE_ART);
    const point = art && root.ArcaneArtworkFocusIndex?.[card.number];
    return {
      src,
      "data-artwork": isCard ? "true" : null,
      "data-art-type": card?.hidden || card?.is_hidden ? null : card?.type || null,
      "data-art-fallback": !art && isCard ? "true" : null,
      "data-art-focus-x": point ? point[0] : null,
      "data-art-focus-y": point ? point[1] : null,
      onLoad: observe ? artworkLoaded : (event) => artworkLoaded(event, false),
      ...(observe ? { onVnodeUnmounted: artworkUnmounted } : {}),
    };
  }
  function clearMissingCard(event) {
    const img = event.target;
    if (img.getAttribute("src") === MISSING_CARD) return;
    img.classList.remove("image-unavailable");
    img.removeEventListener("load", clearMissingCard);
  }
  function backupImage(url) {
    // Only numbered images from the card library have local previews.
    // Always derive the number from the failed request, never stale Vue data.
    if (url.startsWith(REMOTE_ART)) {
      const match = /^(drawings|output)\/.+\/(\d{7})\.(?:webp|png|jpe?g)$/i.exec(url.slice(REMOTE_ART.length));
      if (match) return PREVIEWS + match[1] + "/" + match[2] + ".webp";
    }
    if (url.startsWith(PREVIEWS + "drawings/"))
      return url.replace("/drawings/", "/output/");
    return MISSING_CARD;
  }
  function replaceImage(img, next) {
    if (img.dataset.artwork === "true") {
      if (next.includes("/drawings/")) img.removeAttribute("data-art-fallback");
      else img.setAttribute("data-art-fallback", next === MISSING_CARD ? "missing" : "true");
    }
    if (next === MISSING_CARD) {
      img.classList.add("image-unavailable");
      img.addEventListener("load", clearMissingCard);
    }
    img.src = next;
  }
  // Keep the original URL off the DOM and only for the exact fallback shown.
  const retries = new WeakMap();
  let previewsEnabled;
  function refreshCardPreviews(enabled) {
    if (previewsEnabled === enabled) return;
    const initial = previewsEnabled === undefined;
    previewsEnabled = enabled;
    if (initial) return;
    for (const img of document.images || []) {
      const url = img.getAttribute("src") || "";
      const retry = retries.get(img);
      if (retry && retry.fallback === url) {
        retries.delete(img);
        replaceImage(img, retry.original);
      } else if (url.startsWith(REMOTE_ART)) watchImage(img);
    }
  }
  function imageError(e) {
    const img = e.target;
    // A native error may be queued just before Vue reuses the same <img>.
    // A pending or already decoded replacement must not be downgraded.
    if (e.type === "error" && (!img.complete || img.naturalWidth)) return;
    stopWaiting(img);
    artObserver?.unobserve(img);
    img.style.removeProperty("--art-position");
    const url = img.getAttribute("src") || "";
    if (!url || url === MISSING_CARD) return;
    const fallback = previewsEnabled ? backupImage(url) : MISSING_CARD;
    const retry = retries.get(img);
    if (url.startsWith(REMOTE_ART)) retries.set(img, { original: url, fallback });
    else if (retry?.fallback === url) retry.fallback = fallback;
    else retries.delete(img);
    replaceImage(img, fallback);
  }

  // The full-card inspector and deck list bind only :src, while board art
  // uses artAttrs. Watch both without starting downloads for off-screen cards.
  const waiting = new WeakMap();
  const visible = root.IntersectionObserver && new root.IntersectionObserver((entries) => {
    for (const { target, isIntersecting } of entries)
      if (isIntersecting) watchImage(target, true);
  });
  function stopWaiting(img) {
    visible?.unobserve(img);
    if (!waiting.has(img)) return;
    root.clearTimeout(waiting.get(img));
    waiting.delete(img);
  }
  function watchImage(img, inView = false) {
    stopWaiting(img);
    const url = img.getAttribute("src") || "";
    if (retries.get(img)?.fallback !== url) retries.delete(img);
    if (!previewsEnabled || !img.isConnected || img.complete || !url.startsWith(REMOTE_ART)) return;
    if (!inView && img.loading === "lazy") {
      visible?.observe(img);
      return;
    }
    const timer = root.setTimeout(() => {
      if (waiting.get(img) !== timer) return;
      waiting.delete(img);
      if (previewsEnabled && img.isConnected && !img.complete && img.getAttribute("src") === url)
        imageError({ target: img });
    }, 4500);
    waiting.set(img, timer);
  }
  if (root.MutationObserver) {
    const selector = 'img[src^="' + REMOTE_ART + '"]';
    function visit(node) {
      if (node.tagName === "IMG") watchImage(node);
      else if (node.childElementCount)
        node.querySelectorAll(selector).forEach(img => watchImage(img));
    }
    new root.MutationObserver(records => {
      for (const record of records) {
        if (record.type === "attributes") {
          if (record.target.tagName === "IMG") watchImage(record.target);
        } else {
          record.removedNodes.forEach(visit);
          record.addedNodes.forEach(visit);
        }
      }
    }).observe(document.documentElement, { subtree: true, childList: true, attributeFilter: ["src"] });
    document.addEventListener("load", e => {
      if (e.target.tagName === "IMG" && e.target.complete) stopWaiting(e.target);
    }, true);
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
    useReplayArt(revision) {
      // A shared file cannot select a host. Pin only a revision on our configured CDN.
      if (typeof revision !== 'string' || !/^[0-9a-f]{40}$/.test(revision)) return;
      if (!/^https:\/\/[^/]+\/cards\/[a-f0-9]{40}\/$/.test(REMOTE_ART)) return;
      REMOTE_ART = REMOTE_ART.replace(/[a-f0-9]{40}\/$/,revision+'/');
      PREVIEWS = REMOTE_ART + 'previews/';
    },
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
      const previous = lastPreferences;
      const next = apply();
      if (audioKeys.some(k => previous[k] !== next[k])) root.ArcaneAudio?.setPreferences(next);
    }
  });
  document.addEventListener("click", (e) => {
    if (e.target.closest("[data-open-settings]")) settings();
  });
})(window);
