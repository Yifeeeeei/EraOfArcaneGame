// Only the gesture lives here. Game.js decides legality and sends the same
// summon, learn and equip actions as the corresponding card menu items.
(function (root) {
    'use strict';
    const destinations = {
        summon: ['.my-board .unit-cell[data-col][data-row]', '拖到己方空位', '召唤'],
        learn: ['[data-slot-lane="my-skills"]', '拖到己方技能区', '学习'],
        equip: ['[data-slot-lane="my-equipment"]', '拖到己方装备区', '装备'],
        set: ['[data-slot-lane="my-equipment"]', '拖到己方装备区', '盖放'],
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

    function start(down, action, name, valid, allowed, drop) {
        if (!action || cancel || !down.isPrimary || down.button !== 0 ||
            down.target.closest('button, a, [data-inspect], .field-picks')) return;
        const [selector, hint, verb] = destinations[action];
        const source = down.currentTarget;
        const id = down.pointerId;
        const gesture = new AbortController();
        const opts = {capture:true, signal:gesture.signal};
        let ghost, label, targets, current;
        function stop() {
            gesture.abort();
            cancel = null;
            if (!ghost) return;
            suppressClick();
            if (source.hasPointerCapture(id)) source.releasePointerCapture(id);
            delete document.body.dataset.carryingCard;
            delete source.dataset.carrySource;
            for (const target of targets) delete target.dataset.dropHere;
            ghost.remove();
        }
        function lift() {
            source.setPointerCapture(id);
            source.dataset.carrySource = '';
            document.body.dataset.carryingCard = action;
            targets = [...document.querySelectorAll(selector)].filter(allowed);
            for (const target of targets) target.dataset.dropHere = 'open';
            ghost = document.createElement('div');
            ghost.className = 'board-carry';
            ghost.setAttribute('aria-hidden','true');
            const art = source.querySelector('.fan-art img, .sp-art img');
            if (art?.naturalWidth) {
                const image = new Image();
                image.alt = '';
                image.src = art.currentSrc || art.src;
                ghost.append(image);
            }
            const title = document.createElement('strong');
            title.textContent = name;
            label = document.createElement('small');
            label.textContent = targets.length ? hint : '没有可放置的位置';
            ghost.append(title, label);
            document.body.append(ghost);
        }
        function hit(event) {
            // A lifted fan can overlap a valid back-row cell. Returning to
            // the original press point must never play the card by accident.
            if (Math.hypot(event.clientX - down.clientX, event.clientY - down.clientY) < 18) return null;
            const node = document.elementFromPoint(event.clientX, event.clientY);
            if (!node || node.closest('.slot-pager')) return null;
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
            const x = Math.min(innerWidth - 184, event.clientX + 14);
            const y = Math.max(4, event.clientY - (down.pointerType === 'touch' ? 102 : 76));
            ghost.style.transform = 'translate3d(' + x + 'px,' + y + 'px,0)';
            const target = hit(event)?.closest(selector);
            if (target === current) return;
            if (current) current.dataset.dropHere = 'open';
            current = target;
            if (current) current.dataset.dropHere = 'active';
            ghost.classList.toggle('ready', !!target);
            label.textContent = target ? '松手' + verb + (target.dataset.coordinate ? ' · ' + target.dataset.coordinate : '') : hint;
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
