// Only the gesture lives here. Game.js decides legality and sends the same
// summon, learn and equip actions as the corresponding card menu items.
(function (root) {
    'use strict';
    // On team boards the list inside an empty rack has zero height.
    const equipment = '.slot-lane[data-slot-lane="my-equipment"], .my-board .team-rack[data-rack="equipment"]';
    const destinations = {
        summon: ['.my-board .unit-cell[data-col][data-row]', '拖到己方空位', '松手召唤'],
        learn: ['.slot-lane[data-slot-lane="my-skills"], .my-board .team-rack[data-rack="skills"]', '拖到己方技能区', '松手学习'],
        equip: [equipment, '拖到己方装备区', '松手装备'],
        set: [equipment, '拖到己方装备区', '松手盖放'],
    };
    let cancel = null;

    // The browser can synthesize a click after pointerup, even on a cancelled
    // drop. Never let that open a menu or activate the card under the pointer.
    function suppressClick() {
        const guard = new AbortController();
        const opts = {capture:true, signal:guard.signal};
        window.addEventListener('click', event => {
            if (!event.detail || event.button !== 0) return;
            event.preventDefault();
            event.stopImmediatePropagation();
            guard.abort();
        }, opts);
        window.addEventListener('pointerdown', () => guard.abort(), opts);
        setTimeout(() => guard.abort(), 500);
    }

    function start(down, {action, name, number, valid, allowed, blocked, blockedText, replacements}, drop) {
        if (!action || cancel || !down.isPrimary || down.button !== 0 ||
            down.target.closest('button, a, [data-inspect], .field-picks')) return;
        const [selector, hint, release] = destinations[action];
        const source = down.currentTarget;
        const id = down.pointerId;
        const gap = down.pointerType === 'touch' ? 34 : 18;
        const gesture = new AbortController();
        const opts = {capture:true, signal:gesture.signal};
        let ghost, title, label, targets, current, hovered, width, height;
        const choices = [];
        function stop() {
            gesture.abort();
            cancel = null;
            if (!ghost) return false;
            suppressClick();
            if (source.hasPointerCapture(id)) source.releasePointerCapture(id);
            delete document.body.dataset.carryingCard;
            delete source.dataset.carrySource;
            for (const target of targets) delete target.dataset.dropHere;
            for (const slot of choices) delete slot.dataset.dropReplacement;
            ghost.remove();
            return true;
        }
        // A drag ghost is a detached copy. Only refresh the two text nodes,
        // without changing its targets or restarting pointer capture.
        function render() {
            const i18n = root.ArcaneI18n;
            const tr = source => i18n?.message(source) ?? source;
            title.textContent = number ? i18n?.field({number, name}) ?? name : i18n?.cardReference(name) ?? name;
            if (blocked) label.textContent = tr(blockedText?.() || blocked);
            else if (!targets.length) label.textContent = tr('没有可放置的位置');
            else if (!current) label.textContent = tr(hint);
            else if (replacements.length) label.textContent = tr(hovered ? '松手后确认替换' : '松手选择替换');
            else {
                const {col, row, coordinate} = current.dataset;
                const square = coordinate && root.ArcaneBoardView && col != null && row != null
                    ? root.ArcaneBoardView.coordinate(col, row) : coordinate;
                label.textContent = tr(release) + (square ? ' · ' + square : '');
            }
        }
        function lift() {
            source.setPointerCapture(id);
            const face = source.querySelector('.fan-face, .sp-face');
            // The rack's hit strip can be narrower than its art, especially
            // in a full hand. Measure the visible face including table zoom.
            const bounds = face.getBoundingClientRect();
            width = Math.round(Math.min(Math.max(98, bounds.width), innerHeight * .18, 210));
            height = Math.round(width * 1.34);
            source.dataset.carrySource = '';
            document.body.dataset.carryingCard = action;
            targets = [...document.querySelectorAll(selector)].filter(allowed);
            if (!blocked) for (const target of targets) {
                target.dataset.dropHere = 'open';
                if (!replacements.length) continue;
                for (const slot of target.querySelectorAll('.slot[data-instance-id]')) {
                    if (!replacements.includes(slot.dataset.instanceId)) continue;
                    slot.dataset.dropReplacement = 'open';
                    choices.push(slot);
                }
            }
            ghost = document.createElement('div');
            ghost.className = 'board-carry';
            ghost.setAttribute('aria-hidden','true');
            ghost.classList.toggle('blocked', !!blocked || !targets.length);
            ghost.style.width = width + 'px';
            ghost.style.height = height + 'px';
            ghost.style.setProperty('--lift-x', (bounds.left - down.clientX + width + gap) + 'px');
            ghost.style.setProperty('--lift-y', (bounds.top - down.clientY + height * .88) + 'px');
            const copy = face.cloneNode(true);
            copy.querySelector('.card-confirm')?.remove();
            title = copy.querySelector('.fan-card-status > span, .sp-name');
            // cloneNode copies the image's current source but not Vue's
            // listeners. Retain preview fallback if a request is in flight.
            const art = copy.querySelector('.fan-art img, .sp-art img');
            art.addEventListener('error', root.ArcaneUI.imageError, opts);
            art.addEventListener('load', event => root.ArcaneUI.artworkLoaded(event, false), opts);
            label = document.createElement('div');
            label.className = 'carry-hint';
            render();
            const unsubscribe = root.ArcaneI18n?.subscribe(render);
            if (unsubscribe) gesture.signal.addEventListener('abort', unsubscribe, {once:true});
            ghost.append(copy, label);
            document.body.append(ghost);
        }
        function hit(event) {
            // A lifted fan can overlap a valid back-row cell. Returning to
            // the original press point must never play the card by accident.
            if (Math.hypot(event.clientX - down.clientX, event.clientY - down.clientY) < 18) return null;
            const node = document.elementFromPoint(event.clientX, event.clientY);
            if (!node || node.closest('.slot-pager, .slot-switch')) return null;
            const zone = node.closest(selector);
            return targets.includes(zone) ? node : null;
        }
        function move(event) {
            if (event.pointerId !== id) return;
            if (!(event.buttons & 1) || !source.isConnected || !valid()) return stop();
            if (!ghost) {
                const distance = Math.hypot(event.clientX - down.clientX, event.clientY - down.clientY);
                if (distance < (down.pointerType === 'touch' ? 12 : 7)) return;
                lift();
            }
            event.preventDefault();
            // Keep the cursor and landing slot clear, including on touch.
            const x = Math.max(6, event.clientX - width - gap);
            const y = Math.max(6, Math.min(innerHeight - height - 8, event.clientY - height * .88));
            ghost.style.transform = 'translate3d(' + x + 'px,' + y + 'px,0)';
            if (blocked || !targets.length) return;
            const node = hit(event);
            const target = node?.closest(selector);
            const slot = node?.closest('[data-drop-replacement]');
            if (target === current && slot === hovered) return;
            if (current) current.dataset.dropHere = 'open';
            if (hovered) hovered.dataset.dropReplacement = 'open';
            current = target;
            hovered = slot;
            if (current) current.dataset.dropHere = 'active';
            if (hovered) hovered.dataset.dropReplacement = 'active';
            ghost.classList.toggle('ready', !!target);
            render();
        }
        cancel = stop;
        window.addEventListener('pointermove', move, opts);
        window.addEventListener('pointerup', event => {
            if (event.pointerId !== id) return;
            const node = ghost && source.isConnected && valid() && hit(event);
            stop();
            if (node && allowed(node.closest(selector))) drop(node);
        }, opts);
        for (const type of ['resize','pagehide','pointercancel','pointerdown']) {
            window.addEventListener(type, stop, opts);
        }
        window.addEventListener('blur', stop, {signal:gesture.signal});
        source.addEventListener('lostpointercapture', event => {
            if (event.target === source && event.pointerId === id) stop();
        }, opts);
        window.addEventListener('keydown', event => {
            if (event.key !== 'Escape') return;
            event.preventDefault();
            event.stopImmediatePropagation();
            stop();
        }, opts);
    }
    root.ArcaneBoardDrag = {start, cancel:() => cancel?.()};
})(globalThis);
