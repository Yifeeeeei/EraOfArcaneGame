(() => {
    const groups = new Map([
        ["scene", "连续演出"], ["table", "桌面"], ["combat", "战斗"],
        ["element", "元素"], ["legend", "传奇"],
    ]);
    const colors = {
        fire: "#e48c58", water: "#83b6c6", air: "#a0c69f", earth: "#ce9e61",
        light: "#f1d38b", dark: "#ce8e9b", none: "#c6afd5",
    };
    const byId = id => document.getElementById(id);
    const clips = byId("clips");
    const groupsNav = byId("groups");
    const player = byId("player");
    const play = byId("play");
    const stop = byId("stop");
    const loop = byId("loop");
    const seek = byId("seek");
    const volume = byId("volume");
    const status = byId("status");
    const waveform = byId("waveform");
    const steps = byId("steps");
    const tracks = new Map(ArcaneAudioClips.map(track => [track.id, track]));
    let group = "scene";
    let current = tracks.get("scene-defense");
    let activeStep = -1;
    let painted = 0;
    let frame = 0;
    let failure = false;
    let starting = false;
    let playAttempt = 0;

    function element(tag, className, text) {
        const node = document.createElement(tag);
        if (className) node.className = className;
        if (text) node.textContent = text;
        return node;
    }

    function timestamp(seconds) {
        return seconds.toFixed(2) + " 秒";
    }

    function addGroupFilters() {
        for (const [key, label] of groups) {
            const filter = element("button", "", label);
            filter.type = "button";
            filter.dataset.group = key;
            filter.addEventListener("click", () => {
                group = key;
                showCatalog();
            });
            groupsNav.append(filter);
        }
    }

    function showCatalog() {
        for (const filter of groupsNav.children) {
            filter.setAttribute("aria-pressed", filter.dataset.group === group);
        }
        const items = ArcaneAudioClips.filter(track => track.group === group).map(track => {
            const item = element("li");
            const choice = element("button", "clip");
            choice.type = "button";
            choice.dataset.clip = track.id;
            choice.title = track.summary;
            const icon = element("span", "clip-icon", "▶");
            icon.setAttribute("aria-hidden", "true");
            if (track.element) {
                const image = element("img");
                image.src = "../../web/assets/elements/" + track.element + ".png";
                image.width = 17;
                image.height = 17;
                image.alt = "";
                icon.replaceChildren(image);
            }
            choice.append(icon, element("span", "", track.name), element("span", "clip-duration", track.duration.toFixed(2) + " 秒"));
            choice.addEventListener("click", () => {
                select(track);
                start();
            });
            item.append(choice);
            return item;
        });
        clips.replaceChildren(...items);
        markSelected();
    }

    function markSelected() {
        for (const choice of clips.querySelectorAll("button")) {
            choice.setAttribute("aria-current", choice.dataset.clip === current.id);
        }
    }

    function showSteps() {
        const rows = current.steps.map((step, index) => {
            const row = element("li");
            const skip = element("button");
            skip.type = "button";
            const time = element("time", "", step.at.toFixed(2));
            time.dateTime = "PT" + step.at + "S";
            skip.append(time, element("span", "", step.label));
            skip.setAttribute("aria-label", "从" + step.label + "播放");
            skip.addEventListener("click", () => {
                player.currentTime = step.at;
                start();
                refresh(true);
            });
            skip.dataset.step = index;
            row.append(skip);
            return row;
        });
        steps.replaceChildren(...rows);
        byId("sequence").hidden = rows.length === 0;
    }

    function showWave() {
        const peak = Math.max(.22, ...current.wave);
        waveform.replaceChildren(...current.wave.map(value => {
            const bar = element("i");
            bar.style.height = (2 + 95 * Math.pow(value / peak, .83)) + "%";
            return bar;
        }));
        painted = 0;
    }

    function select(track) {
        playAttempt++;
        starting = false;
        failure = false;
        player.pause();
        current = track;
        activeStep = -1;
        player.src = "audio/" + track.id + ".wav";
        player.loop = !!track.loop;
        loop.setAttribute("aria-pressed", player.loop);
        seek.max = track.duration;
        byId("clip-group").textContent = groups.get(track.group);
        byId("clip-title").textContent = track.name;
        byId("clip-description").textContent = track.summary;
        byId("stage").dataset.art = track.id.includes("dawn") ? "dawn" : track.id.includes("moon") ? "moon" : "";
        byId("stage").style.setProperty("--hue", colors[track.element] || colors[track.id === "scene-moon" ? "dark" : "light"]);
        markSelected();
        showWave();
        showSteps();
        refresh(true);
    }

    function refresh(force = false) {
        const position = player.currentTime;
        const running = !player.paused && !player.ended;
        const count = Math.min(waveform.children.length, Math.floor(position / current.duration * waveform.children.length));
        if (count !== painted) {
            const from = Math.min(count, painted);
            const to = Math.max(count, painted);
            for (let index = from; index < to; index++) {
                waveform.children[index].classList.toggle("is-played", index < count);
            }
            painted = count;
        }
        const stepIndex = current.steps.findLastIndex(step => position >= step.at);
        const hasStep = stepIndex >= 0 && (position > 0 || running);
        const nextStep = hasStep ? stepIndex : -1;
        if (activeStep !== nextStep || force) {
            for (const row of steps.children) {
                const button = row.firstElementChild;
                if (Number(button.dataset.step) === nextStep) button.setAttribute("aria-current", "step");
                else button.removeAttribute("aria-current");
            }
            activeStep = nextStep;
        }
        seek.value = position;
        seek.setAttribute("aria-valuetext", timestamp(position) + " / " + timestamp(current.duration));
        const times = timestamp(position) + " / " + timestamp(current.duration);
        if (byId("time").value !== times) byId("time").value = times;
        const activity = failure ? "音频加载失败" : starting ? "正在加载" : player.ended ? "已播完" :
            running ? (current.steps[nextStep]?.label || "正在播放") : position > 0 ? "已暂停" : "待播放";
        if (status.value !== activity) status.value = activity;
        play.textContent = running ? "暂停" : "播放";
        stop.disabled = !running && !starting && position === 0;
    }

    function updateWhilePlaying() {
        refresh();
        if (!player.paused && !player.ended) frame = requestAnimationFrame(updateWhilePlaying);
    }

    async function start() {
        const attempt = ++playAttempt;
        starting = true;
        failure = false;
        refresh();
        try {
            await player.play();
        } catch (err) {
            if (playAttempt === attempt && err.name !== "AbortError") failure = true;
        } finally {
            if (playAttempt === attempt) {
                starting = false;
                refresh();
            }
        }
    }

    function togglePlayback() {
        if (starting || !player.paused) {
            playAttempt++;
            starting = false;
            player.pause();
            refresh();
            return;
        }
        if (player.ended) player.currentTime = 0;
        start();
    }

    function resetPlayback() {
        playAttempt++;
        starting = false;
        player.pause();
        player.currentTime = 0;
        refresh(true);
    }

    function setVolume() {
        player.volume = Number(volume.value) / 100;
        byId("volume-value").value = volume.value + "%";
    }

    function showCredits() {
        const entries = ArcaneAudioCredits.map(source => {
            const item = element("li");
            const link = element("a", "", source.track);
            link.href = source.url;
            link.target = "_blank";
            link.rel = "noopener";
            item.append(link, document.createTextNode(" · " + source.author));
            return item;
        });
        byId("source-list").replaceChildren(...entries);
        byId("source-link").addEventListener("click", () => {
            byId("sources").open = true;
        });
    }

    play.addEventListener("click", togglePlayback);
    stop.addEventListener("click", resetPlayback);
    loop.addEventListener("click", () => {
        player.loop = !player.loop;
        loop.setAttribute("aria-pressed", player.loop);
    });
    seek.addEventListener("input", () => {
        player.currentTime = Number(seek.value);
        refresh();
    });
    volume.addEventListener("input", setVolume);
    player.addEventListener("playing", () => {
        cancelAnimationFrame(frame);
        frame = requestAnimationFrame(updateWhilePlaying);
    });
    for (const event of ["loadedmetadata", "seeked", "pause", "ended"]) {
        player.addEventListener(event, () => refresh(true));
    }
    player.addEventListener("error", () => {
        starting = false;
        failure = true;
        refresh();
    });

    addGroupFilters();
    showCatalog();
    showCredits();
    setVolume();
    select(current);
})();
