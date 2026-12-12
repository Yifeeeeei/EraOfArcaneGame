/* Canvas recipes for spell presentation. Positions are viewport coordinates. */
(function (root) {
  "use strict";
  const palette = {
    火: ["#f57535", "#ffd395", "#b73925"],
    水: ["#58b9db", "#d4f8ff", "#317099"],
    气: ["#9edcbd", "#e8fff2", "#4b9b8c"],
    地: ["#c89a55", "#f5d7a0", "#765332"],
    光: ["#e9ba60", "#fff3cf", "#a77532"],
    暗: ["#d75065", "#ffd0c2", "#40112c"],
    无: ["#bc9ae8", "#f8f2ff", "#70469b"],
  };
  const tau = Math.PI * 2;
  function texture(name) {
    const image = new Image();
    image.decoding = "async";
    // Let deck and opening-hand artwork load before rarer spell paintings.
    if (name !== "element-atlas") image.fetchPriority = "low";
    image.src = new URL("../assets/vfx/" + name + ".webp", document.currentScript.src);
    return image;
  }
  // Nine paintings share one transparent sheet. The order is fixed in the art.
  const atlas = texture("element-atlas");
  const tiles = { 火: 0, 水: 1, 气: 2, 地: 3, 光: 4, 暗: 5, 无: 6, ward: 7, portal: 8 };
  const dawnSun = texture("dawn-sun");
  const seaLotus = texture("mind-sea-lotus");
  const sacredFlame = texture("primal-flame");
  const silverLeaf = texture("starfall-silverleaf");
  const sandSeal = texture("blood-sand-array");
  const jobs = new Map();
  let frame = 0;

  const clamp = (value, low, high) => Math.max(low, Math.min(high, value));
  const unit = (value) => clamp(value, 0, 1);
  const ease = (p) => 1 - (1 - unit(p)) ** 3;
  function smooth(start, end, p) {
    const t = unit((p - start) / (end - start));
    return t * t * (3 - 2 * t);
  }
  const fraction = (n) => (n * 0.61803398875) % 1;

  function retire(canvas) {
    const job = jobs.get(canvas);
    if (job?.timer) clearTimeout(job.timer);
    canvas.remove();
    jobs.delete(canvas);
  }

  function tick(now) {
    frame = 0;
    let animate = false;
    for (const [canvas, job] of jobs) {
      const elapsed = now - job.start;
      if (!canvas.isConnected || elapsed >= job.duration) {
        retire(canvas);
      } else if (job.draw) {
        animate = true;
        if (now - job.lastDraw >= job.interval) {
          job.draw(unit(elapsed / job.duration));
          job.lastDraw = now;
        }
      }
    }
    if (animate) frame = requestAnimationFrame(tick);
  }

  function play(scene, name, bounds, duration, paint) {
    const layer = scene.layer;
    if (!layer) return;
    const stage = layer.getBoundingClientRect();
    const left = Math.floor(Math.max(stage.left, bounds.left));
    const top = Math.floor(Math.max(stage.top, bounds.top));
    const width = Math.ceil(Math.min(stage.right, bounds.right ?? bounds.left + bounds.width) - left);
    const height = Math.ceil(Math.min(stage.bottom, bounds.bottom ?? bounds.top + bounds.height) - top);
    if (!(width > 0 && height > 0)) return;

    while (jobs.size >= 12) retire(jobs.keys().next().value);
    const canvas = document.createElement("canvas");
    canvas.className = "spell-vfx " + name;
    canvas.setAttribute("aria-hidden", "true");
    // A diagonal cast can span the whole board. Limit its backing buffer on
    // large high-DPI screens without sacrificing sharpness on small effects.
    const pixelBudget = scene.low ? 450000 : 1550000;
    const dpr = Math.min(scene.low ? 1 : 1.75, root.devicePixelRatio || 1,
      Math.sqrt(pixelBudget / (width * height)));
    canvas.width = Math.ceil(width * dpr);
    canvas.height = Math.ceil(height * dpr);
    Object.assign(canvas.style, {
      left: left - stage.left + "px", top: top - stage.top + "px",
      width: width + "px", height: height + "px",
    });
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    const visibleDuration = scene.reduced ? 360 : duration;
    const draw = (p) => {
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, width, height);
      ctx.save();
      ctx.translate(-left, -top);
      ctx.lineCap = "round";
      ctx.lineJoin = "round";
      paint(ctx, scene.reduced ? 0.32 : p);
      ctx.restore();
    };
    layer.append(canvas);
    draw(0);
    jobs.set(canvas, {
      start: performance.now(), duration: visibleDuration, draw: scene.reduced ? null : draw,
      lastDraw: -Infinity, interval: scene.low ? 31 : 0,
      timer: scene.reduced ? setTimeout(() => retire(canvas), visibleDuration) : null,
    });
    if (!frame && !scene.reduced) frame = requestAnimationFrame(tick);
  }

  function clear() {
    for (const canvas of jobs.keys()) retire(canvas);
    if (frame) cancelAnimationFrame(frame);
    frame = 0;
  }

  function around(points, padding) {
    return {
      left: Math.min(...points.map(({ x }) => x)) - padding,
      right: Math.max(...points.map(({ x }) => x)) + padding,
      top: Math.min(...points.map(({ y }) => y)) - padding,
      bottom: Math.max(...points.map(({ y }) => y)) + padding,
    };
  }

  function glow(ctx, x, y, radius, color, alpha) {
    if (radius <= 0 || alpha <= 0) return;
    const wash = ctx.createRadialGradient(x, y, 0, x, y, radius);
    wash.addColorStop(0, color);
    wash.addColorStop(0.36, color + "65");
    wash.addColorStop(1, color + "00");
    ctx.globalAlpha = alpha;
    ctx.fillStyle = wash;
    ctx.fillRect(x - radius, y - radius, radius * 2, radius * 2);
  }

  function stroke(ctx, colors, width, alpha) {
    ctx.globalAlpha = alpha * 0.22;
    ctx.strokeStyle = colors[0];
    ctx.lineWidth = width + 7;
    ctx.stroke();
    ctx.globalAlpha = alpha * 0.82;
    ctx.lineWidth = width + 2;
    ctx.stroke();
    ctx.strokeStyle = colors[1];
    ctx.globalAlpha = alpha;
    ctx.lineWidth = width;
    ctx.stroke();
  }

  function ellipse(ctx, x, y, rx, ry, a = 0, end = tau, rotation = 0) {
    ctx.beginPath();
    ctx.ellipse(x, y, rx, ry, rotation, a, end);
  }

  function diamond(ctx, x, y, wide, tall) {
    ctx.beginPath();
    ctx.moveTo(x, y - tall);
    ctx.quadraticCurveTo(x + wide * 0.2, y - tall * 0.15, x + wide, y);
    ctx.quadraticCurveTo(x + wide * 0.2, y + tall * 0.15, x, y + tall);
    ctx.quadraticCurveTo(x - wide * 0.2, y + tall * 0.15, x - wide, y);
    ctx.quadraticCurveTo(x - wide * 0.2, y - tall * 0.15, x, y - tall);
    ctx.closePath();
  }

  function polygon(ctx, sides, radius, rotation, yScale = 1) {
    ctx.beginPath();
    for (let i = 0; i < sides; i++) {
      const a = rotation + i / sides * tau;
      ctx.lineTo(Math.cos(a) * radius, Math.sin(a) * radius * yScale);
    }
    ctx.closePath();
  }

  function particles(ctx, element, colors, radius, p, count) {
    const inward = element === "暗", gust = element === "气";
    const gravity = element === "地" ? 0.97 : element === "水" ? 0.68 : 0;
    for (let i = 0; i < count; i++) {
      const age = unit((p - fraction(i + 6) * 0.13) / 0.87);
      const a = i / count * tau + fraction(i + 2) * 0.52 + age * (gust ? 4.1 : inward ? -3.1 : 0);
      const extent = radius * (0.78 + fraction(i + 1) * 0.68);
      const travel = inward ? 1.14 - smooth(0, 1, age) : ease(age);
      const x = Math.cos(a) * extent * travel;
      const lift = element === "火" || gust ? -age * 0.84 : gravity * age * (age * 1.84 - 1.04);
      const y = Math.sin(a) * extent * travel * (gust ? 0.31 : 0.78) + lift * radius;
      const size = (1.05 + 1.9 * fraction(i + 4)) * (1 - age * 0.44);
      ctx.fillStyle = i % 3 ? colors[0] : colors[1];
      ctx.globalAlpha = envelope(age, 0.42) * (0.55 + 0.4 * fraction(i + 7));
      if (element === "水") {
        ellipse(ctx, x, y, size * 0.66, size * 1.35, 0, tau, a);
      } else if (element === "地") {
        ctx.fillStyle = colors[i % 3 ? 2 : 0];
        ctx.globalAlpha *= 0.86;
        ctx.save();
        ctx.translate(x, y);
        polygon(ctx, 5, size * 1.5, a + p * 4, 0.76);
        ctx.restore();
      } else {
        diamond(ctx, x, y, size, size * (element === "火" ? 1.6 : 1.2));
      }
      ctx.fill();
    }
  }

  function tile(ctx, name, x, y, size, opacity, angle = 0) {
    if (!atlas.naturalWidth || opacity <= 0) return;
    const index = tiles[name] ?? tiles.无;
    const cell = atlas.naturalWidth / 3;
    // Small gutter prevents bilinear filtering from sampling adjacent cells.
    ctx.save();
    ctx.translate(x, y);
    ctx.rotate(angle);
    ctx.globalAlpha = unit(opacity);
    ctx.drawImage(atlas, index % 3 * cell + 2, Math.floor(index / 3) * cell + 2,
      cell - 4, cell - 4, -size / 2, -size / 2, size, size);
    ctx.restore();
  }

  // Deterministic trails keep their shape at any refresh rate. Each tip travels
  // the same path as its wake, including curved water and corkscrewing air.
  const flights = {
    火: { bend: -0.44, width: 21, swirl: 0.24, spin: 0.4 },
    水: { bend: 0.38, width: 19, swirl: 0.76, spin: -0.65 },
    气: { bend: -0.72, width: 18, swirl: 0.94, spin: 1.6 },
    地: { bend: 0.13, width: 21, swirl: 0.18, spin: 0.33 },
    光: { bend: 0, width: 15, swirl: 0, spin: 0.25 },
    暗: { bend: 0.54, width: 23, swirl: 0.58, spin: -4.6 },
    无: { bend: -0.21, width: 16, swirl: 0.29, spin: 0.87 },
  };
  function cast(scene, from, to, element, kind) {
    if (!from || !to || scene.reduced) return;
    const dx = to.x - from.x, dy = to.y - from.y;
    const length = Math.hypot(dx, dy);
    if (length < 5) return;
    const colors = palette[element] || palette.无;
    const recipe = flights[element] || flights.无;
    const angle = Math.atan2(dy, dx);
    const width = recipe.width * clamp(length / 230, 0.57, 1);
    const curve = Math.min(length * 0.19, 82) * recipe.bend;
    const offset = (u) => 4 * u * (1 - u) * curve;
    play(scene, "vfx-trail vfx-" + kind, around([from, to], Math.abs(curve) + 57), 540, (ctx, p) => {
      const alpha = smooth(0, 0.12, p) * (1 - smooth(0.64, 1, p));
      const progress = smooth(0.08, 0.71, p);
      const head = progress * length;
      const wake = Math.min(head, 165, 22 + length * 0.45) * (1 - smooth(0.63, 1, p));
      const turn = Math.atan(4 * (1 - 2 * progress) * curve / length);
      ctx.translate(from.x, from.y);
      ctx.rotate(angle);
      glow(ctx, 0, 0, 52, colors[0], alpha * (1 - smooth(0.16, 0.47, p)) * 0.76);
      if (wake > 0) {
        const ribbon = ctx.createLinearGradient(head - wake, 0, head, 0);
        ribbon.addColorStop(0, colors[2] + "00");
        ribbon.addColorStop(0.57, colors[0] + "aa");
        ribbon.addColorStop(1, colors[1]);
        ctx.strokeStyle = ribbon;
        for (let j = 0; j < (scene.low ? 2 : 4); j++) {
          ctx.beginPath();
          const samples = scene.low ? 10 : 21;
          for (let i = 0; i <= samples; i++) {
            const t = i / samples;
            const x = head - wake * (1 - t);
            const y = offset(x / length) + (j < 2 ? 0 :
              width * recipe.swirl * Math.sin(t * 8 + p * 11 + j * Math.PI) * (1 - t));
            ctx.lineTo(x, y);
          }
          ctx.lineWidth = j ? j === 1 ? 3.1 : 1.35 : width * 0.85;
          ctx.globalAlpha = alpha * (j ? 0.86 : 0.28);
          ctx.stroke();
        }
        const count = scene.low ? 7 : 19;
        for (let i = 0; i < count; i++) {
          const age = (fraction(i + 3) + p * 1.2) % 1;
          const x = head - wake * age;
          const spread = Math.sin(i * 14.8 + p * 5) * width * age;
          const y = offset(x / length) + spread;
          ctx.fillStyle = colors[i % 3 === 0 ? 1 : 0];
          ctx.globalAlpha = alpha * (1 - age) * 0.95;
          ellipse(ctx, x, y, i % 3 + 1.25, 0.85, 0, tau, turn - spread * 0.016);
          ctx.fill();
        }
      }
      glow(ctx, head, offset(progress), width * 2.2, colors[0], alpha * 0.62);
      const size = width * (1.83 + 1.65 * smooth(0, 0.24, p));
      if (!scene.low && wake > 8) {
        for (let i = 3; i > 0; i--) {
          const x = head - wake * i * 0.18;
          tile(ctx, element, x, offset(x / length), size * (0.95 - i * 0.14),
            alpha * (0.40 - i * 0.10), turn - 1.43 + i * 0.43 + p * recipe.spin);
        }
      }
      tile(ctx, element, head, offset(progress), size, alpha, turn - Math.PI / 2 + p * recipe.spin);
      glow(ctx, head, offset(progress), width * 0.74, colors[1], alpha * (element === "暗" ? 0.14 : 0.72));
    });
  }

  function burst(ctx, target, element, p, scene, count, multiple = false) {
    const colors = palette[element] || palette.无;
    const span = Math.min(target.width || 95, target.height || 95);
    const size = clamp(span * (multiple ? 1.25 : 1.67), multiple ? 47 : 67, multiple ? 114 : 145);
    const alpha = smooth(0, 0.09, p) * (1 - smooth(0.36, 0.96, p));
    const surge = ease(p / 0.51);
    const collapse = smooth(0.30, 1, p);
    const dark = element === "暗", flame = element === "火", wave = element === "水";
    const wind = element === "气", stone = element === "地", radiance = element === "光";
    ctx.save();
    ctx.translate(target.x, target.y);
    horizonHaze(ctx, 0, 0, size * 0.72, size * 0.40, colors[2], alpha * 0.69);
    glow(ctx, 0, 0, size * 0.56, colors[0], alpha * (dark ? 0.20 : 0.55));
    if (wave || wind) {
      for (let i = 0; i < 2; i++) {
        const ripple = unit((p - i * 0.11) / 0.77);
        const r = size * (0.13 + 0.47 * ease(ripple));
        const angle = wind ? p * 6.3 + i * Math.PI : 0;
        ellipse(ctx, 0, wave ? size * 0.16 : 0, r, r * (wind ? 0.31 : 0.23),
          angle, angle + (wind ? 3.6 : tau), wind ? -0.46 : 0);
        stroke(ctx, colors, 1.1, alpha * (1 - ripple) * 0.76);
      }
    }
    const lift = flame ? 0.10 + p * 0.25 : wind ? p * 0.29 : wave ? 0.14 - 0.10 * collapse :
      stone ? 0.05 - p * p * 0.19 : 0;
    const variation = multiple ? Math.sin(target.x * 0.13 + target.y * 0.17) * 0.23 : 0;
    const spin = variation + (dark ? -p * 2.66 : wind ? 0.22 * Math.sin(p * tau) : radiance ? 0.09 * p : 0);
    const spread = dark ? 1.12 - collapse * 0.67 : 0.36 + 0.61 * surge + p * 0.12;
    tile(ctx, element, 0, -size * lift, size * spread, alpha, spin);
    if (radiance || flame || stone || !atlas.naturalWidth) {
      const flare = alpha * (1 - smooth(0.11, 0.41, p));
      horizonHaze(ctx, 0, 0, size * 0.68, size * 0.075, colors[1], flare * 0.83);
      glow(ctx, 0, 0, size * 0.29, "#fff3d6", flare * 0.89);
    }
    if (!scene.reduced) particles(ctx, element, colors, size * 0.55, p, count);
    ctx.restore();
  }

  function hit(scene, targets, element, kind) {
    if (!targets.length) return;
    play(scene, "vfx-spell-hit vfx-" + kind, around(targets, 147), 720, (ctx, p) => {
      const count = scene.low || targets.length > 4 ? 8 : 21;
      targets.forEach((target, i) => {
        const stagger = Math.min(0.13, i * 0.026);
        if (p >= stagger) burst(ctx, target, element, (p - stagger) / (1 - stagger), scene, count, targets.length > 1);
      });
    });
  }

  // Give attacks and payments distinct cues while sharing the frame scheduler.
  function strike(scene, from, to, element) {
    if (!to) return;
    const colors = palette[element] || palette.无;
    const origin = scene.reduced || !from ? to : from;
    const dx = to.x - origin.x, dy = to.y - origin.y;
    const length = Math.hypot(dx, dy), angle = Math.atan2(dy, dx);
    const span = clamp((to.height || 70) * 0.97, 48, 104);
    play(scene, "vfx-strike", around([origin, to], span), 470, (ctx, p) => {
      ctx.translate(origin.x, origin.y);
      ctx.rotate(angle);
      if (length && p < 0.64) {
        const reach = smooth(0, 0.41, p);
        const end = reach * length, start = length * smooth(0.22, 0.62, p);
        const blade = ctx.createLinearGradient(start, 0, end + 1, 0);
        blade.addColorStop(0, colors[2] + "00");
        blade.addColorStop(0.78, colors[0]);
        blade.addColorStop(1, "#fff1d2");
        ctx.fillStyle = blade;
        ctx.globalAlpha = envelope(p / 0.64);
        ctx.beginPath();
        ctx.moveTo(start, 0);
        ctx.quadraticCurveTo(end - (end - start) * 0.34, -16, end, 0);
        ctx.quadraticCurveTo(end - (end - start) * 0.24, 4, start, 0);
        ctx.fill();
      }
      const hit = scene.reduced ? 0.28 : unit((p - 0.29) / 0.71);
      if (!hit) return;
      ctx.translate(length, 0);
      const alpha = envelope(hit, 0.25);
      horizonHaze(ctx, 0, 0, span * 0.74, span * 0.19, colors[0], alpha);
      tile(ctx, "光", 0, 0, span * (0.46 + ease(hit) * 0.56), alpha, 0.46);
      if (!scene.reduced) particles(ctx, element, colors, span * 0.67, hit, scene.low ? 6 : 15);
    });
  }

  function collect(scene, from, gains) {
    if (!from || !gains.length || scene.reduced) return;
    const path = [from, ...gains.map(g => g.to)];
    play(scene, "vfx-collect", around(path, 90), 620, (ctx, p) => {
      for (const { to, element, amount } of gains) {
        const colors = palette[element] || palette.无;
        const dx = to.x - from.x, dy = to.y - from.y;
        const lift = Math.min(63, Math.hypot(dx, dy) * 0.19);
        const count = scene.low ? 1 : Math.min(4, amount);
        for (let i = 0; i < count; i++) {
          const progress = smooth(0.04 + i * 0.053, 0.78 + i * 0.053, p);
          if (progress <= 0 || progress >= 1) continue;
          for (let j = scene.low ? 1 : 4; j >= 0; j--) {
            const t = Math.max(0, progress - j * 0.018);
            const x = from.x + dx * t;
            const y = from.y + dy * t - 4 * t * (1 - t) * lift * (1 - i * 0.28);
            const alpha = (1 - j / 5) * 0.9;
            if (!j) glow(ctx, x, y, 16, colors[0], alpha);
            ctx.globalAlpha = alpha;
            ctx.fillStyle = j ? colors[0] : colors[1];
            ellipse(ctx, x, y, 3.2 - j * 0.44, 3.2 - j * 0.44);
            ctx.fill();
          }
        }
        glow(ctx, to.x, to.y, 28, colors[0], envelope(unit((p - 0.69) / 0.31)) * 0.8);
      }
    });
  }

  function summon(scene, target, element) {
    if (!target) return;
    const colors = palette[element] || palette.无;
    const size = clamp(Math.min(target.width || 140, (target.height || 84) * 1.72), 68, 169);
    const { x, y } = target;
    play(scene, "vfx-summon", around([target], size), 840, (ctx, p) => {
      const alpha = envelope(p, 0.46);
      const open = ease(p / 0.41);
      const base = y + size * 0.11;
      horizonHaze(ctx, x, base, size * 0.54, size * 0.26, colors[0], alpha * 0.62);
      tile(ctx, "portal", x, base, size * (0.43 + 0.58 * open), alpha);
      if (!scene.reduced) {
        driftingSparks(ctx, x, y - size * p * 0.22, size * 0.84, size * 0.68, p, colors,
          scene.low ? 9 : 28, alpha, 0.04);
      }
      horizonHaze(ctx, x, base, size * 0.58, size * 0.05, colors[1], alpha * (1 - smooth(0.18, 0.64, p)));
    });
  }

  function departure(scene, target, element) {
    if (!target || scene.reduced || scene.low) return;
    const { x, y, width = 110, height = 70 } = target;
    const w = Math.min(width, 190), h = Math.min(height, 104);
    const colors = palette[element] || palette.无;
    play(scene, "vfx-ashes", around([target], 148), 810, (ctx, p) => {
      const fade = envelope(p, 0.48);
      // Scatter ash from the bottom edge in a rising cross-draft. Only
      // particles persist so a replacement on this cell stays visible.
      const level = y + h * (0.35 - ease(p) * 0.51);
      horizonHaze(ctx, x, level, w * 0.62, h * 0.35, "#1b110d", fade * 0.75);
      for (let i = 0; i < 31; i++) {
        const t = unit((p - fraction(i + 8) * 0.22) / 0.78);
        const drift = Math.sin(t * 5 + i) * t * 14;
        const px = x + (fraction(i + 3) - 0.5) * w * 0.88 + drift + t * 12;
        const py = y + h * (0.45 - fraction(i + 7) * 0.56) - t * (0.36 + fraction(i + 2) * 0.6) * h;
        const size = (1.7 + fraction(i + 1) * 2.8) * (1 - t * 0.7);
        ctx.fillStyle = i % 3 ? "#201710" : colors[i % 2];
        ctx.globalAlpha = envelope(t, 0.50) * 0.87;
        ellipse(ctx, px, py, size * 0.42, size, 0, tau, i + t * 6);
        ctx.fill();
      }
    });
  }

  function ward(scene, targets) {
    if (!targets.length) return;
    const multiple = targets.length > 1;
    play(scene, "vfx-ward", around(targets, 112), 790, (ctx, p) => {
      const alpha = envelope(p, 0.48);
      const meet = smooth(0, 0.24, p), recoil = smooth(0.24, 0.36, p);
      for (const target of targets) {
        const { x, y } = target;
        const span = Math.min(target.width || 105, target.height || 92);
        const size = clamp(span * (multiple ? 0.85 : 1.28), multiple ? 42 : 61, multiple ? 76 : 118);
        const h = size * (0.62 + meet * 0.44 - recoil * 0.08);
        glow(ctx, x, y, size * 0.63, "#76c5ff", alpha * 0.63);
        tile(ctx, "ward", x, y, h, alpha);
        const clash = envelope(unit((p - 0.16) / 0.50), 0.22);
        horizonHaze(ctx, x, y, size * 0.78, size * 0.055, "#fff4d7", clash * 0.9);
        if (!scene.low && !scene.reduced) {
          driftingSparks(ctx, x, y, size * 0.89, size, p, palette.水, multiple ? 7 : 19, alpha, 0.13);
        }
      }
    });
  }

  // Facets share vertices until impact, then separate along the same seams.
  // Distances are measured in pixels local to the recipient's board cell.
  const shieldRim = [
    [0,-1], [.48,-.79], [.91,-.69], [.86,-.15], [.72,.39], [.42,.79],
    [0,1.06], [-.42,.79], [-.72,.39], [-.86,-.15], [-.91,-.69], [-.48,-.79],
  ];
  function shield(scene, target, mode) {
    const { x, y, width, height } = target;
    const r = clamp(Math.min(width, height) * .53, 23, 56);
    const gain = mode === "gain", broken = mode === "break";
    const ink = gain ? ["#79e6c1", "#ecffea", "#216969"] : ["#61c9fa", "#dcffff", "#305e9d"];
    play(scene, "vfx-crystal vfx-crystal-" + mode, around([target], r * 3.4), broken ? 970 : 860, (ctx, p) => {
      const fade = envelope(p, .58);
      const t = unit((p - .15) / .85);
      const gaps = broken ? ease(t) : gain ? 1 - smooth(.08, .5, p) : 0;
      const flash = Math.sin(Math.PI * unit((p - (gain ? .25 : .06)) / .37));
      const size = r * (gain ? .71 + .29 * ease(p / .42) : 1 - .11 * flash);
      ctx.translate(x, y);
      glow(ctx, 0, 0, r * 1.55, ink[0], fade * (.28 + .4 * flash));
      const facets = shieldRim.length;
      const surface = ctx.createLinearGradient(0, -r, 0, r);
      surface.addColorStop(0, "#d3ffff");
      surface.addColorStop(.22, gain ? "#61d9b6" : "#569cde");
      surface.addColorStop(.56, gain ? "#146464" : "#153973");
      surface.addColorStop(.9, "#4cb4cd");
      surface.addColorStop(1, "#fbf5ba");
      for (let i = 0; i < facets; i++) {
        const [a,b] = shieldRim[i], [c,d] = shieldRim[(i+1)%facets];
        const vx = (a+c)*.5, vy = (b+d)*.5;
        const travel = gaps * r * (.65 + fraction(i+2) * .91);
        const split = broken ? t * t : 0;
        const opacity = fade * (broken ? 1 - smooth(.2,.98,t) : 1);
        ctx.save();
        ctx.translate(vx * travel, vy * travel + split * r * (1.1 + fraction(i+6)));
        ctx.translate(vx * size * .65, vy * size * .65);
        ctx.rotate(gaps * (fraction(i+1)-.5) * (broken ? 3.1 : 1));
        ctx.translate(-vx * size * .65, -vy * size * .65);
        ctx.beginPath();
        ctx.moveTo(a * size, b * size);
        ctx.lineTo(-.08 * size, -.13 * size);
        ctx.lineTo(c * size, d * size);
        ctx.closePath();
        ctx.globalAlpha = opacity * (.64 + .22 * (i%2));
        ctx.fillStyle = surface;
        ctx.fill();
        ctx.lineWidth = .8;
        ctx.strokeStyle = "#b8f3ff";
        ctx.globalAlpha = opacity * (.22 + .69 * gaps);
        ctx.stroke();
        ctx.beginPath();
        ctx.moveTo(a * size, b * size);
        ctx.lineTo(c * size, d * size);
        stroke(ctx, broken && t > .05 && i%3 === 0 ? palette.光 : ink, 1.2, opacity * .92);
        ctx.restore();
      }
      const seal = fade * (1 - gaps);
      if (seal > .01) {
        tile(ctx, "ward", 0, -size*.04, size*1.86, seal*.94);
        diamond(ctx, 0, 0, size * .07, size * .33);
        ctx.globalAlpha = seal;
        ctx.fillStyle = "#ffedb9";
        ctx.fill();
      }
      horizonHaze(ctx, 0, -size*.08, r * 1.86, r * .11, "#dcfeff", flash);
      if (!scene.reduced) {
        const ring = unit((p - (gain ? .3 : .12)) / .65);
        ellipse(ctx, 0, 0, r * (.4 + ease(ring) * 1.49), r * (.28 + ease(ring) * .96), 0, tau, -.24);
        stroke(ctx, ink, .9, Math.sin(Math.PI * ring) * .5);
      }
      if (!scene.low) driftingSparks(ctx, 0, 0, size * 2.75, size * 2.8, p, ink, 21, fade);
    });
  }

  function restoreLife(scene, target) {
    const { x, y, width, height } = target;
    const r = clamp(Math.min(width, height) * .69, 26, 67);
    const mint = ["#54d4a4", "#e5ffcd", "#336651"];
    play(scene, "vfx-restore", around([target], r * 1.9), 1040, (ctx, p) => {
      const alpha = envelope(p, .61);
      const rise = ease(p / .89);
      ctx.translate(x, y);
      glow(ctx, 0, r * (.45 - rise * .64), r * 1.28, "#4bf5b9", alpha * .58);
      const base = r * (.18 + .76 * ease(p / .35));
      ellipse(ctx, 0, r * .43, base, base * .26);
      stroke(ctx, mint, 1.1, alpha * .87);
      // Crossed strands orbit the life number. The far arc is dimmer.
      for (let arm = 0; arm < 2; arm++) {
        const coords = u => {
          const a = u * 5.5 + Math.PI * arm + p * 1.7;
          const radius = r * (.43 + .44 * Math.sin(Math.PI * u));
          return [Math.cos(a) * radius, r * (.48 - 1.57 * u) + Math.sin(a)*radius*.23, Math.sin(a)];
        };
        const tip = ease(p / .81), start = smooth(.34,1,p) * .94;
        for (let i=0; i<4; i++) {
          ctx.beginPath();
          let z;
          for (let k=0;k<=7;k++) {
            const u = start + (tip-start)*(i+k/7)/4;
            const [a,b,c] = coords(u);
            ctx.lineTo(a,b);
            z = c;
          }
          stroke(ctx, mint, 1.25, (.56 + z * .29) * alpha);
        }
        for (let i=0;i<6;i++) {
          const u = (i+.6) / 6;
          if (u > tip || u < start) continue;
          const [a,b,z] = coords(u);
          const size = r * .19 * (.84 + .16*z) * smooth(u-.02, u+.085, tip);
          ctx.save();
          ctx.translate(a,b);
          ctx.rotate((arm ? -1 : 1) * (i%2 ? 1 : -.56));
          ctx.globalAlpha = alpha * (.85 + .15*z);
          ctx.fillStyle = i%2 ? "#c1ffba" : "#ffde83";
          ctx.beginPath();
          ctx.moveTo(0,0);
          ctx.quadraticCurveTo(-size*.75,-size*.59,0,-size*1.55);
          ctx.quadraticCurveTo(size*.75,-size*.73,0,0);
          ctx.fill();
          ctx.restore();
        }
      }
      if (!scene.low) driftingSparks(ctx, 0, -r*.24, r*2.17, r*2.43, p, mint, 27, alpha, .1);
    });
  }

  function sunGeometry(board) {
    return {
      x: board.left + board.width * 0.5,
      y: board.top + board.height * 0.5,
      size: clamp(Math.min(board.width, board.height) * 0.15, 44, 104),
    };
  }

  function horizonHaze(ctx, x, y, width, height, color, alpha) {
    ctx.save();
    ctx.translate(x, y);
    ctx.scale(1, height / width);
    glow(ctx, 0, 0, width, color, alpha);
    ctx.restore();
  }

  function dawnCast(scene, board) {
    const sun = sunGeometry(board);
    const angles = [-1.04, -0.65, -0.26, 0.16, 0.54, 0.89];
    play(scene, "vfx-dawn-cast", board, 1320, (ctx, p) => {
      const alpha = smooth(0, 0.2, p) * (1 - smooth(0.56, 1, p));
      const radius = sun.size * 0.64;
      const horizon = sun.y;
      const y = horizon + radius * (0.67 - 1.02 * smooth(0.04, 0.57, p));
      const reach = Math.min(board.width * 0.48, sun.size * 4.6);
      horizonHaze(ctx, sun.x, horizon, reach, radius * 1.45, "#c48c52", alpha * 0.61);

      ctx.save();
      ctx.beginPath();
      ctx.rect(board.left, board.top, board.width, horizon - board.top);
      ctx.clip();
      glow(ctx, sun.x, y, radius * 2.8, "#ce8d47", alpha * 0.59);
      for (const [i, angle] of angles.entries()) {
        if (scene.low && i % 2 === 0) continue;
        const length = radius * (2.4 + fraction(i + 6) * 2.2);
        const endX = sun.x + Math.sin(angle) * length;
        const endY = y - Math.cos(angle) * length;
        const width = radius * (0.17 + fraction(i + 3) * 0.49);
        const light = ctx.createLinearGradient(sun.x, y, endX, endY);
        light.addColorStop(0, "#eac58d8c");
        light.addColorStop(0.42, "#be85482b");
        light.addColorStop(1, "#ae6b3300");
        ctx.beginPath();
        ctx.moveTo(sun.x - width * 0.12, y);
        ctx.lineTo(endX - width, endY);
        ctx.lineTo(endX + width, endY);
        ctx.lineTo(sun.x + width * 0.35, y);
        ctx.closePath();
        ctx.globalAlpha = alpha * (0.35 + fraction(i + 1) * 0.25);
        ctx.fillStyle = light;
        ctx.fill();
      }
      ctx.globalAlpha = alpha * 0.9;
      if (dawnSun.naturalWidth) {
        const size = radius * 2.85;
        ctx.drawImage(dawnSun, sun.x - size / 2, y - size / 2, size, size);
      } else {
        const face = ctx.createLinearGradient(sun.x, y - radius, sun.x, y + radius);
        face.addColorStop(0, "#edc997");
        face.addColorStop(0.61, "#fff3d6");
        face.addColorStop(1, "#eead65");
        ellipse(ctx, sun.x, y, radius, radius);
        ctx.fillStyle = face;
        ctx.fill();
      }
      horizonHaze(ctx, sun.x - radius * 0.34, horizon - radius * 0.28, reach * 0.73, radius * 0.16, "#534033", alpha * 0.61);
      horizonHaze(ctx, sun.x + radius * 0.52, horizon - radius * 0.68, reach * 0.6, radius * 0.13, "#a06b42", alpha * 0.55);
      ctx.restore();

      horizonHaze(ctx, sun.x, horizon, reach, radius * 0.22, "#f7d9a6", alpha * 0.72);
      horizonHaze(ctx, sun.x + radius * 0.3, horizon + radius * 0.16, reach * 0.85, radius * 0.24, "#b48b58", alpha * 0.38);
    });
  }

  function dawnHit(scene, board, targets) {
    if (!targets.length) return;
    const colors = palette.光;
    const sun = sunGeometry(board);
    // The rays terminate at the cells named by the resolved hit event.
    const origins = targets.map(({ x, y }) => ({
      x: x + (sun.x - x) * 0.45,
      y: Math.max(board.top + 8, y - sun.size * 2.45),
    }));
    play(scene, "vfx-dawn-hit", around([...origins, ...targets], 155), 820, (ctx, p) => {
      const beam = smooth(0, 0.12, p) * (1 - smooth(0.34, 0.78, p));
      const reach = ease(p / 0.2);
      targets.forEach((target, i) => {
        const source = origins[i];
        if (!scene.reduced) {
          const x = source.x + (target.x - source.x) * reach;
          const y = source.y + (target.y - source.y) * reach;
          const ray = ctx.createLinearGradient(source.x, source.y, target.x, target.y);
          ray.addColorStop(0, "#e0a64c00");
          ray.addColorStop(0.26, "#deaa4f26");
          ray.addColorStop(0.59, "#edb85e90");
          ray.addColorStop(1, "#fff2c7");
          const spread = sun.size * 0.18;
          ctx.fillStyle = ray;
          ctx.globalAlpha = beam * 0.73;
          ctx.beginPath();
          ctx.moveTo(source.x - spread, source.y);
          ctx.lineTo(source.x + spread, source.y);
          ctx.lineTo(x + spread * 0.29, y);
          ctx.lineTo(x - spread * 0.29, y);
          ctx.closePath();
          ctx.fill();
          ctx.beginPath();
          ctx.moveTo(source.x, source.y);
          ctx.lineTo(x, y);
          ctx.strokeStyle = ray;
          ctx.lineWidth = 3;
          ctx.globalAlpha = beam;
          ctx.stroke();
        }
        burst(ctx, target, "光", unit((p - 0.09) / 0.91), scene, scene.low || targets.length > 4 ? 8 : 18, targets.length > 1);
      });
    });
  }

  function sprite(ctx, image, x, y, width, height, opacity) {
    if (!image.naturalWidth || opacity <= 0) return;
    ctx.save();
    ctx.globalCompositeOperation = "screen";
    ctx.globalAlpha = unit(opacity);
    ctx.drawImage(image, x - width / 2, y - height / 2, width, height);
    ctx.restore();
  }

  function mirrorPane(ctx, x, y, width, height, p, opacity, detail) {
    const bend = height * 0.18;
    ctx.save();
    ctx.translate(x, y);
    ctx.beginPath();
    ctx.moveTo(-width * 0.5, -height);
    ctx.bezierCurveTo(-width * 0.18, -height + bend, width * 0.23, -height + bend * 1.75, width * 0.5, -height + bend * 0.9);
    ctx.lineTo(width * 0.42, -bend * 0.48);
    ctx.quadraticCurveTo(0, bend * 0.85, -width * 0.42, -bend * 0.12);
    ctx.closePath();
    const glass = ctx.createLinearGradient(-width / 2, -height, width / 2, 0);
    glass.addColorStop(0, "#4c84aa28");
    glass.addColorStop(0.46, "#6fbee767");
    glass.addColorStop(0.72, "#dbb4d249");
    glass.addColorStop(1, "#73bddf08");
    ctx.globalAlpha = opacity;
    ctx.fillStyle = glass;
    ctx.fill();
    ctx.lineWidth = 1.35;
    ctx.strokeStyle = "#b0e0ff8c";
    ctx.stroke();
    ctx.clip();
    sprite(ctx, seaLotus, 0, -height * 0.22, width * 0.81, height * 0.75, opacity * 0.21);
    for (let i = 0; i < detail; i++) {
      const lineX = (fraction(i + 3) - 0.5) * width;
      const top = -height + height * ((p * 0.56 + fraction(i + 11)) % 1);
      ctx.beginPath();
      ctx.moveTo(lineX, top);
      ctx.bezierCurveTo(lineX + width * 0.07, top + height * 0.10,
        lineX - width * 0.014, top + height * 0.18, lineX + width * 0.036, top + height * 0.33);
      ctx.lineWidth = i % 4 === 0 ? 1.7 : 0.65;
      ctx.strokeStyle = i % 3 === 0 ? "#f6c8e487" : "#c2ebff64";
      ctx.globalAlpha = opacity * 0.85;
      ctx.stroke();
    }
    ctx.beginPath();
    ctx.moveTo(-width * 0.53, -height * (0.65 - p * 0.16));
    ctx.bezierCurveTo(-width * 0.23, -height * 0.44, width * 0.23, -height * 0.57, width * 0.54, -height * 0.41);
    ctx.globalAlpha = opacity * 0.24;
    ctx.lineWidth = 4;
    ctx.strokeStyle = "#b4dafa";
    ctx.stroke();
    ctx.restore();
  }

  function mindSeaCast(scene, board) {
    const size = clamp(Math.min(board.width, board.height) * 0.54, 170, 354);
    const x = board.left + board.width * 0.5;
    const y = board.top + board.height * 0.5;
    const baseline = clamp(y + size * 0.14, board.top + size * 0.62, board.top + board.height - 14);
    play(scene, "vfx-mind-sea-cast", around([{ x, y: baseline - size * 0.28 }], size * 0.68), 1130, (ctx, p) => {
      const fade = 1 - smooth(0.59, 1, p);
      const calm = smooth(0.04, 0.36, p) * fade;
      horizonHaze(ctx, x, baseline, size * 0.61, size * 0.19, "#65b5df", calm * 0.55);
      const layers = scene.low ? 2 : 3;
      for (let i = 0; i < layers; i++) {
        const open = smooth(0.03 + i * 0.09, 0.49 + i * 0.04, p);
        mirrorPane(ctx, x + (i - 1) * size * 0.052,
          baseline - (layers - 1 - i) * size * 0.135,
          size * (0.70 + i * 0.11) * (0.74 + open * 0.26),
          size * (0.47 - i * 0.057) * (0.24 + open * 0.76),
          p + i * 0.11, open * fade * (0.72 + i * 0.06), scene.low ? 5 : 17);
      }
      sprite(ctx, seaLotus, x, baseline - size * 0.041 - smooth(0.1, 0.5, p) * size * 0.053,
        size * 0.55, size * 0.37, calm * 0.92);
    });
  }

  function mindSeaHit(scene, targets) {
    if (!targets.length) return;
    play(scene, "vfx-spell-hit vfx-mind-sea-hit", around(targets, 82), 790, (ctx, p) => {
      targets.forEach((target, index) => {
        const spread = clamp(Math.min(target.width || 75, target.height || 75) * 0.51, 23, 58);
        const q = unit((p - Math.min(index * 0.028, 0.14)) / 0.86);
        const alpha = smooth(0, 0.17, q) * (1 - smooth(0.46, 1, q));
        horizonHaze(ctx, target.x, target.y, spread * 1.1, spread * 0.78, "#83cce9", alpha * 0.71);
        for (let i = 0; i < (scene.low ? 2 : 4); i++) {
          const ripple = unit(q * 1.24 - i * 0.12);
          if (ripple <= 0) continue;
          const radius = spread * (0.21 + 0.84 * ease(ripple));
          ellipse(ctx, target.x, target.y + spread * 0.15, radius, radius * (0.5 + i * 0.05), 0.25 + i * 0.3, tau - 0.4, -0.14);
          stroke(ctx, ["#549cc0", i === 1 ? "#f4c3df" : "#cdeafa"], 1.5, alpha * (1 - ripple * 0.75));
        }
        const petalGlow = alpha * (1 - smooth(0.43, 0.77, q));
        sprite(ctx, seaLotus, target.x, target.y - spread * (0.10 + q * 0.46),
          spread * 1.82, spread * 1.23, petalGlow * 0.76);
      });
    });
  }

  const seaForm = {
    front_row: [[-1, 0], [0, 0], [1, 0]],
    column: [[0, -1], [0, 0], [0, 1]],
    square: [[-0.5, -0.5], [-0.5, 0.5], [0.5, -0.5], [0.5, 0.5]],
    splash_cross: [[0, -1], [-1, 0], [0, 0], [1, 0], [0, 1]],
  };

  function mindSeaReform(scene, source, area) {
    const cells = seaForm[area];
    if (!source || !cells) return;
    const spacing = clamp((source.width || 60) * 0.27, 19, 32);
    play(scene, "vfx-mind-sea-reform", around([source], spacing * 3.1), 910, (ctx, p) => {
      const opening = smooth(0.1, 0.52, p);
      const visible = smooth(0, 0.2, p) * (1 - smooth(0.64, 1, p));
      const y = source.y - spacing * 0.62;
      glow(ctx, source.x, y, spacing * 2.05, "#71b1d9", visible * 0.47);
      for (const [col, row] of cells) {
        const x = source.x + col * spacing * opening;
        const cy = y + row * spacing * opening;
        const edge = spacing * 0.41;
        ctx.beginPath();
        ctx.rect(x - edge, cy - edge, edge * 2, edge * 2);
        ctx.globalAlpha = visible * 0.87;
        ctx.fillStyle = "#74b8d16b";
        ctx.fill();
        ctx.lineWidth = 1.25;
        ctx.strokeStyle = "#e1edfd";
        ctx.stroke();
      }
      sprite(ctx, seaLotus, source.x, source.y + spacing * 0.74,
        spacing * 2, spacing * 1.33, visible * 0.69);
    });
  }

  function flameCrown(ctx, x, ground, size, opacity, heat, count, p) {
    horizonHaze(ctx, x, ground, size * 0.67, size * 0.18, "#bc5426", opacity * 0.73);
    for (let i = 0; i < 2; i++) {
      ellipse(ctx, x, ground, size * (0.37 + i * 0.12), size * (0.075 + i * 0.042), 0.1 + i * 0.6, tau - 0.13);
      stroke(ctx, ["#a34c28", "#f3c185"], 1.05, opacity * (0.56 - i * 0.18));
    }
    glow(ctx, x, ground - size * 0.54, size * 0.67, "#e89141", opacity * (0.31 + heat));
    sprite(ctx, sacredFlame, x, ground - size * 0.58, size * 0.85, size * 1.28, opacity);
    for (let i = 0; i < count; i++) {
      const rise = (fraction(i + 4) + p * 0.73) % 1;
      const px = x + (fraction(i + 13) - 0.5) * size * (0.38 + rise * 0.72);
      const py = ground - size * rise * 1.07;
      ctx.globalAlpha = opacity * Math.sin(rise * Math.PI) * 0.69;
      ctx.fillStyle = i % 4 === 0 ? "#fff0bd" : "#e39a54";
      ctx.fillRect(px, py, i % 4 === 0 ? 2 : 1.2, 2.8 + fraction(i) * 2);
    }
  }

  function primalCast(scene, board, source, attack) {
    const size = clamp(Math.min(board.width, board.height) * 0.40, 100, 209);
    const midX = board.left + board.width * 0.5;
    const x = source ? midX + clamp(source.x - midX, -size, size) * 0.42 : midX;
    const ground = board.top + board.height * 0.65;
    const heat = clamp((Number(attack) - 2 || 0) * 0.04, 0, 0.26);
    play(scene, "vfx-primal-cast", around([{ x, y: ground - size * 0.57 }], size * 0.78), 1030, (ctx, p) => {
      const rise = smooth(0.02, 0.46, p);
      const opacity = smooth(0.03, 0.21, p) * (1 - smooth(0.6, 1, p));
      flameCrown(ctx, x, ground, size * (0.62 + rise * 0.38), opacity, heat, scene.low ? 9 : 26, p);
    });
  }

  function primalHit(scene, targets, attack) {
    if (!targets.length) return;
    const colors = palette.火;
    const heat = clamp((Number(attack) - 2 || 0) * 0.042, 0, 0.30);
    play(scene, "vfx-spell-hit vfx-primal-hit", around(targets, 188), 820, (ctx, p) => {
      const alpha = smooth(0, 0.12, p) * (1 - smooth(0.44, 1, p));
      const flash = smooth(0.03, 0.20, p) * (1 - smooth(0.38, 0.76, p));
      for (const target of targets) {
        const span = Math.min(target.width || 90, target.height || 90);
        const size = clamp(span * (0.94 + heat), 54, 102);
        const radius = size * (0.37 + ease(p) * 0.70);
        ctx.save();
        ctx.translate(target.x, target.y);
        glow(ctx, 0, 0, radius * 1.78, "#e56b2e", alpha * 0.67);
        // Flame jets erupt behind the incandescent core. The legendary hit
        // stays distinct from the painted, smoky standard fire explosion.
        for (let i = -2; i <= 2; i++) {
          const x = i * radius * 0.26;
          const height = radius * (1.38 - Math.abs(i) * 0.22 + Math.sin(p * 15 + i) * 0.12);
          ctx.beginPath();
          ctx.moveTo(x * 0.47, radius * 0.33);
          ctx.bezierCurveTo(x - radius * 0.48, -height * 0.35, x + radius * 0.35, -height * 0.56, x + radius * 0.12, -height);
          ctx.quadraticCurveTo(x + radius * 0.62, -height * 0.27, x * 0.8 + radius * 0.13, radius * 0.21);
          ctx.closePath();
          ctx.fillStyle = colors[i % 2 ? 2 : 0];
          ctx.globalAlpha = alpha * 0.48;
          ctx.fill();
          stroke(ctx, colors, 1.2, alpha * (i === 0 ? 0.84 : 0.72));
        }
        const core = ctx.createRadialGradient(-radius * 0.16, -radius * 0.14, 0, 0, 0, radius);
        core.addColorStop(0, "#fff6cf");
        core.addColorStop(0.28, "#ffd082");
        core.addColorStop(0.61, "#fd8239dc");
        core.addColorStop(0.84, "#db4e2280");
        core.addColorStop(1, "#af302600");
        ellipse(ctx, 0, 0, radius, radius * 0.87);
        ctx.globalAlpha = flash * 0.97;
        ctx.fillStyle = core;
        ctx.fill();
        if (!scene.reduced) particles(ctx, "火", colors, size * 1.62, p, scene.low ? 10 : 30);
        ctx.restore();
      }
    });
  }

  function primalGrowth(scene, source, exiled) {
    if (!source) return;
    cast(scene, exiled, source, "火", "fire");
    const size = clamp((source.width || 70) * 0.68, 60, 127);
    play(scene, "vfx-primal-growth", around([source], size + 60), 1150, (ctx, progress) => {
      const p = scene.reduced ? 0.68 : progress;
      const gather = exiled ? 0.45 : 0.12;
      const flare = smooth(gather - 0.05, gather + 0.18, p) * (1 - smooth(0.77, 1, p));
      flameCrown(ctx, source.x, source.y + size * 0.32, size, flare, 0.18, scene.low ? 8 : 20, p);
    });
  }

  function starfallLeaf(scene, source, phase) {
    if (!scene.layer) return;
    const storing = phase === "store";
    const casting = phase === "cast";
    const size = clamp((source.width || 65) * 0.86, 47, 94);
    const stage = scene.layer.getBoundingClientRect();
    const direction = source.y - stage.top < size + 40 ? 1 : -1;
    const edge = source.x - stage.left < size + 42 ? 1 : -1;
    play(scene, "vfx-silverleaf-" + phase, around([source], size * 1.65 + 24), casting ? 1050 : 830, (ctx, p) => {
      const alpha = smooth(0.02, 0.2, p) * (1 - smooth(0.64, 1, p));
      const unfold = casting ? Math.sin(p * Math.PI) : storing ? 1 - ease(p) : ease(p);
      const x = source.x + edge * size * unfold * 0.82;
      const y = source.y + direction * size * unfold * 0.74;
      glow(ctx, x, y, size * 0.87, "#a2d5dc", alpha * 0.44);
      const stars = scene.low ? 6 : casting ? 23 : 12;
      for (let i = 0; i < stars; i++) {
        const travel = (p * (0.58 + fraction(i + 8) * 0.28) + fraction(i + 1)) % 1;
        const spread = (fraction(i + 11) - 0.5) * size * (casting ? 2.3 : 1.5);
        const starX = x + spread - edge * size * travel * 0.55;
        const starY = y + (fraction(i + 4) - 0.5) * size + direction * size * travel * 0.6;
        const shine = alpha * Math.sin(travel * Math.PI) * (0.46 + fraction(i + 3) * 0.5);
        if (i % 4 === 0) {
          const tail = size * (0.20 + fraction(i + 6) * 0.44);
          const light = ctx.createLinearGradient(starX, starY, starX - edge * tail, starY + direction * tail * 0.72);
          light.addColorStop(0, "#eafcff");
          light.addColorStop(1, "#a1d7dd00");
          ctx.beginPath();
          ctx.moveTo(starX, starY);
          ctx.lineTo(starX - edge * tail, starY + direction * tail * 0.72);
          ctx.globalAlpha = shine;
          ctx.strokeStyle = light;
          ctx.lineWidth = 1.25;
          ctx.stroke();
        }
        const dot = i % 5 === 0 ? 2.7 : 1.3;
        diamond(ctx, starX, starY, dot * 0.65, dot);
        ctx.fillStyle = i % 3 === 0 ? "#effbfb" : "#a1cbd1";
        ctx.globalAlpha = shine;
        ctx.fill();
      }
      ctx.save();
      ctx.translate(x, y);
      ctx.rotate(-0.39 + unfold * 0.78 * edge);
      const leafWidth = size * (0.43 + unfold * 0.62);
      sprite(ctx, silverLeaf, 0, 0, leafWidth, leafWidth * 0.97, alpha * (casting ? 0.92 : 1));
      ctx.restore();
    });
  }

  function bloodSandField(scene, board, defending = false) {
    const x = board.left + board.width / 2;
    const y = board.top + board.height * 0.52;
    const width = board.width * (defending ? 0.97 : 1.11);
    const height = Math.min(board.height * 0.91, width * 0.56);
    const bounds = around([
      { x: x - width / 2, y: y - height / 2 },
      { x: x + width / 2, y: y + height / 2 },
    ], 30);
    play(scene, defending ? "vfx-blood-sand-defense" : "vfx-blood-sand-cast", bounds, defending ? 830 : 1170, (ctx, p) => {
      const reveal = smooth(0, 0.38, p);
      const alpha = smooth(0.02, 0.20, p) * (1 - smooth(0.60, 1, p));
      const scale = defending ? 1.04 - reveal * 0.23 : 0.62 + reveal * 0.38;
      horizonHaze(ctx, x, y, width * 0.55, height * 0.46, "#9b3b2b", alpha * 0.52);
      sprite(ctx, sandSeal, x, y, width * scale, height * scale, alpha * (defending ? 0.68 : 0.93));
      const count = scene.low ? 23 : 66;
      for (let i = 0; i < count; i++) {
        const angle = fraction(i + 4) * tau + p * (defending ? -1.4 : 1.8);
        const distance = (0.67 + fraction(i + 13) * 0.46) * scale;
        const sx = x + Math.cos(angle) * width * 0.47 * distance;
        const sy = y + Math.sin(angle) * height * 0.42 * distance;
        const length = 1.8 + fraction(i + 16) * 5.6;
        ctx.beginPath();
        ctx.moveTo(sx, sy);
        ctx.lineTo(sx + Math.sin(angle) * length, sy - Math.cos(angle) * length * 0.44);
        ctx.strokeStyle = i % 6 === 0 ? "#ffb17e" : "#b95f41";
        ctx.globalAlpha = alpha * (0.29 + fraction(i + 2) * 0.65);
        ctx.lineWidth = i % 5 === 0 ? 1.5 : 0.8;
        ctx.stroke();
      }
    });
  }

  function bloodSandCharge(scene, source, amount) {
    const size = clamp((source.width || 60) * 0.68, 43, 75);
    play(scene, "vfx-blood-sand-charge", around([source], size * 1.5), 790, (ctx, p) => {
      const alpha = smooth(0, 0.16, p) * (1 - smooth(0.58, 1, p));
      const pull = 1 - ease(p) * 0.89;
      const count = Math.min(scene.low ? 15 : 36, 9 + amount * 5);
      for (let i = 0; i < count; i++) {
        const theta = fraction(i + 1) * tau + p * 2.45;
        const distance = size * (0.44 + fraction(i + 7) * 0.78) * pull;
        ctx.globalAlpha = alpha * (0.45 + fraction(i + 3) * 0.48);
        ctx.fillStyle = i % 4 ? "#c96749" : "#ffc098";
        ctx.fillRect(source.x + Math.cos(theta) * distance, source.y + Math.sin(theta) * distance * 0.67, i % 3 + 1, 1.5);
      }
      const surge = smooth(0.14, 0.40, p) * (1 - smooth(0.67, 1, p));
      sprite(ctx, sandSeal, source.x, source.y + 2, size * 1.78, size * 0.59, surge * 0.92);
    });
  }

  function bloodSandHit(scene, targets) {
    if (!targets.length) return;
    play(scene, "vfx-spell-hit vfx-blood-sand-hit", around(targets, 115), 850, (ctx, p) => {
      for (const target of targets) {
        const size = clamp(Math.min(target.width || 74, target.height || 74) * 0.83, 35, 90);
        const spread = 0.56 + ease(p) * 0.57;
        const alpha = smooth(0, 0.17, p) * (1 - smooth(0.51, 1, p));
        ctx.save();
        ctx.translate(target.x, target.y);
        horizonHaze(ctx, 0, size * 0.14, size * 0.97, size * 0.40, "#c25238", alpha * 0.62);
        sprite(ctx, sandSeal, 0, size * 0.2, size * spread * 2.32, size * spread * 0.84, alpha * 0.83);
        particles(ctx, "地", ["#d37854", "#ffc5a4", "#903428"], size, p, scene.low ? 7 : 14);
        ctx.restore();
      }
    });
  }

  const legendaryArt = {
    oneness: texture("arcane-astrolabe"),
    inferno: texture("inferno-fissure"),
    snowfield: texture("snowfield-storm"),
    frostDragon: texture("snowfield-wings"),
    phantasm: texture("phantasm-wind"),
    time: texture("time-gate"),
    skyward: texture("skyward-radiance"),
    hand: texture("skyward-card"),
    lastStand: texture("last-stand-star"),
    erebos: texture("erebos-claw"),
  };
  const legendaryInks = {
    oneness: ["#9977e4", "#f7eaff", "#5b4799"],
    inferno: ["#fa7835", "#ffdd9b", "#8f2617"],
    snowfield: ["#99c8ee", "#e6f7ff", "#355d92"],
    phantasm: ["#8dbadd", "#faf1d7", "#345979"],
    time: ["#bb9c5e", "#f6e3a3", "#46887a"],
    skyward: ["#dbaf69", "#fff0c7", "#947444"],
    lastStand: ["#e6c88d", "#ffffff", "#856d54"],
    erebos: ["#bb5151", "#ffb992", "#53233c"],
  };

  function envelope(p, hold = 0.55) {
    return smooth(0, 0.15, p) * (1 - smooth(hold, 1, p));
  }

  // Retain the dark material of the painting when it lands over a bright card.
  function paintArt(ctx, image, x, y, width, height, opacity, angle = 0, flipped = false) {
    if (!image.naturalWidth || opacity <= 0) return;
    const scale = Math.min(width / image.naturalWidth, height / image.naturalHeight);
    const w = image.naturalWidth * scale, h = image.naturalHeight * scale;
    ctx.save();
    ctx.translate(x, y);
    ctx.rotate(angle);
    ctx.scale(flipped ? -1 : 1, 1);
    ctx.globalAlpha = unit(opacity);
    ctx.drawImage(image, -w / 2, -h / 2, w, h);
    ctx.restore();
  }

  function driftingSparks(ctx, x, y, width, height, p, colors, count, opacity, wind = 0.25) {
    for (let i = 0; i < count; i++) {
      const phase = (fraction(i + 4) + p * (0.45 + fraction(i + 7) * 0.7)) % 1;
      const px = x + (fraction(i + 11) - 0.5 + wind * phase) * width;
      const py = y + (0.5 - phase) * height;
      ctx.globalAlpha = opacity * Math.sin(Math.PI * phase) * (0.35 + fraction(i + 5) * 0.65);
      ctx.fillStyle = colors[i % 4 ? 0 : 1];
      ellipse(ctx, px, py, 0.62 + fraction(i + 2), 0.9 + fraction(i + 3) * 1.65, 0, tau, wind);
      ctx.fill();
    }
  }

  function legendaryField(scene, kind, board, { power = 0, retiring = false } = {}) {
    if (!board) return;
    const { left, top, width, height } = board;
    const x = left + width / 2, y = top + height / 2;
    const sceneSize = Math.min(width * 0.91, height * 0.94, 385);
    const image = legendaryArt[kind], colors = legendaryInks[kind];
    const name = retiring ? `vfx-${kind}-retire` : `vfx-${kind}-cast`;
    const duration = retiring ? 1180 : 1510;
    play(scene, name, board, duration, (ctx, p) => {
      const progress = ease(p);
      const opacity = envelope(p, 0.56);
      if (kind === "inferno") {
        const sweep = y + height * (0.36 - progress * 0.68);
        const heat = clamp(0.72 + Number(power || 0) / 85, 0.72, 1.05);
        horizonHaze(ctx, x, sweep, width * 0.60, height * 0.36, colors[2], opacity * 0.77);
        paintArt(ctx, image, x, sweep - height * 0.09, width * (1.02 + progress * 0.18), height * heat, opacity);
        driftingSparks(ctx, x, sweep - height * 0.12, width * 0.85, height * 0.55, p, colors,
          scene.low ? 16 : 48, opacity, 0.16);
      } else if (kind === "snowfield") {
        const drift = (progress - 0.5) * width * (retiring ? 0.58 : 0.31);
        paintArt(ctx, image, x + drift, y + height * 0.11, width * 1.4, height * 0.87, opacity * 0.93, -0.16);
        paintArt(ctx, image, x + drift * 0.63, y - height * 0.22, width * 1.10, height * 0.54, opacity * 0.56, -0.19);
        driftingSparks(ctx, x, y, width * 0.92, height, p, colors, scene.low ? 22 : 65, opacity, 0.77);
      } else {
        const size = sceneSize * (retiring ? 1.02 - progress * 0.40 : 0.66 + progress * 0.33);
        const turn = kind === "time" ? (retiring ? -progress * 0.56 : (progress - 1) * 0.35) : 0;
        const py = kind === "time" ? y : y - sceneSize * 0.05;
        glow(ctx, x, py, size * 0.69, colors[2], opacity * 0.54);
        paintArt(ctx, image, x, py, size, size * 1.15, opacity, turn);
        driftingSparks(ctx, x, py, size * 0.89, size * 0.92, p, colors, scene.low ? 10 : 31, opacity * 0.71);
      }
    });
  }

  function areaCast(scene, kind, points, origin) {
    if (!points.length) return;
    const colors = legendaryInks[kind];
    const loneStar = kind === "lastStand";
    play(scene, `vfx-${kind}-cast`, around(points, 245), 1310, (ctx, p) => {
      const opacity = envelope(p, 0.61);
      const progress = ease(p);
      if (loneStar && origin) {
        const height = clamp((origin.height || 60) * 4.1, 225, 340);
        const star = legendaryArt.lastStand;
        glow(ctx, origin.x, origin.y, 62, colors[0], opacity * 0.54);
        paintArt(ctx, star, origin.x, origin.y - height * (0.52 - progress * 0.24),
          height * 0.78, height, opacity);
      }
      for (let i = 0; i < points.length; i++) {
        const { x, y, width, height } = points[i];
        const w = clamp(width || 80, 43, 130);
        const h = height || 60;
        const locationOpacity = opacity * smooth(i * 0.035, 0.26 + i * 0.035, p);
        horizonHaze(ctx, x, y, w * 0.56, h * 0.41, colors[0], locationOpacity * 0.5);
        if (!loneStar) {
          paintArt(ctx, legendaryArt.skyward, x, y - h * (0.95 - progress * 0.53),
            w * 1.49, h * 2.75, locationOpacity, Math.sin(i * 1.7) * 0.13, i % 2 === 1);
        }
        driftingSparks(ctx, x, y - h * 0.3, w * 0.72, h * 1.5, 1 - p, colors, scene.low ? 5 : 14, locationOpacity);
      }
    });
  }

  function clawDrop(scene, target) {
    if (!target) return;
    const { x, y, width = 70 } = target;
    const size = clamp(width * 4.0, 240, 375);
    const bounds = { left: x - size, right: x + size, top: y - size * 1.85, bottom: y + 93 };
    play(scene, "vfx-erebos-cast", bounds, 1160, (ctx, p) => {
      const reach = smooth(0.10, 0.42, p);
      const recoil = smooth(0.48, 0.95, p);
      const opacity = envelope(p, 0.52);
      const height = y - size * (0.25 + (1 - reach) * 0.79 + recoil * 0.20);
      const armX = x - size * ((1 - reach) * 0.23 + 0.11);
      const colors = legendaryInks.erebos;
      horizonHaze(ctx, x, y + 9, size * 0.35, size * 0.09, colors[2], opacity * reach * 0.80);
      glow(ctx, x, y, size * 0.4, colors[0], opacity * reach * 0.69);
      paintArt(ctx, legendaryArt.erebos, armX, height, size, size * 1.29, opacity, -0.15 + reach * 0.24);
      driftingSparks(ctx, x, y - size * 0.1, size * 0.5, size * 0.43, p, colors, scene.low ? 12 : 37, opacity * reach);
    });
  }

  const impactArt = {
    oneness: "oneness", inferno: "inferno", skyward: "skyward", lastStand: "lastStand", erebos: "erebos",
    freeze: "snowfield", burn: "inferno", weaken: "erebos", erebosUse: "erebos",
  };

  function legendaryImpact(scene, kind, targets, { amount = 1, defended = false } = {}) {
    if (!targets.length) return;
    const art = impactArt[kind];
    const colors = legendaryInks[art], image = legendaryArt[art];
    const secondary = ["freeze", "burn", "weaken", "erebosUse"].includes(kind);
    const name = secondary ? `vfx-${kind}-effect` : `vfx-${kind}-hit vfx-legendary-hit`;
    play(scene, name, around(targets, 119), secondary ? 1120 : 830, (ctx, p) => {
      const opacity = envelope(p, 0.5);
      for (const { x, y, width = 75, height = 60 } of targets) {
        const scale = 0.62 + 0.43 * ease(p);
        const w = clamp(width, 48, 120), h = clamp(height, 40, 92);
        const dark = art === "erebos", fire = art === "inferno";
        const cloud = kind === "freeze", small = kind === "burn";
        const assetSize = w * scale * (small ? 1.08 : 1.49);
        horizonHaze(ctx, x, y + h * 0.22, w * 0.80, h * 0.48, colors[dark ? 2 : 0], opacity * 0.51);
        if (defended) glow(ctx, x, y + h * 0.20, w * 0.61, colors[2], opacity * 0.62);
        const offset = fire ? h * (small ? 0.28 : 0.10) : h * (dark ? -0.36 : -0.20);
        const drawHeight = h * (dark ? 1.56 : cloud ? 1.65 : fire ? 1.36 : 2.11);
        const strength = small ? clamp(0.66 + amount * 0.14, 0.66, 1) : dark && kind === "erebos" ? 0.44 : 0.94;
        paintArt(ctx, image, x, y + offset, assetSize, drawHeight, opacity * strength, cloud ? -0.27 : dark ? -0.15 : 0);
        driftingSparks(ctx, x, y - h * 0.14, w * 1.03, h * 1.36, p, colors, scene.low ? 8 : 22, opacity * strength);
      }
    });
  }

  function frostDragon(scene, point) {
    const { x, y, width = 85 } = point;
    const colors = legendaryInks.snowfield;
    const size = clamp(width * 2.67, 165, 300);
    play(scene, "vfx-frost-dragon", around([point], size), 1680, (ctx, p) => {
      const opacity = envelope(p, 0.68);
      const rise = ease(p), py = y - size * (0.06 + rise * 0.35);
      paintArt(ctx, legendaryArt.snowfield, x, y + size * 0.04, size * 1.38, size * 0.51, opacity * 0.84);
      glow(ctx, x, y, size * 0.4, colors[2], opacity * 0.76);
      paintArt(ctx, legendaryArt.frostDragon, x, py, size * (0.85 + rise * 0.20), size, opacity);
      driftingSparks(ctx, x, py + size * 0.13, size, size * 0.74, p, colors, scene.low ? 22 : 46, opacity);
    });
  }

  function skyCopy(scene, donor, source) {
    if (!source) return;
    const from = donor || source;
    const dx = source.x - from.x, dy = source.y - from.y, length = Math.hypot(dx, dy);
    const angle = Math.atan2(dy, dx);
    const colors = legendaryInks.phantasm;
    play(scene, "vfx-sky-copy", around([from, source], 114), 1090, (ctx, p) => {
      const opacity = envelope(p, 0.67), reach = smooth(0.04, 0.63, p);
      const head = { x: from.x + dx * reach, y: from.y + dy * reach };
      const size = Math.max(118, length * (0.32 + reach * 0.65));
      paintArt(ctx, legendaryArt.phantasm, head.x - dx * reach * 0.47, head.y - dy * reach * 0.47,
        size, Math.max(65, size * 0.53), opacity, angle);
      glow(ctx, head.x, head.y, 50, colors[0], opacity * 0.56);
      driftingSparks(ctx, head.x, head.y, 72, 64, p, colors, scene.low ? 8 : 19, opacity);
    });
  }

  function arcaneCount(scene, source, count) {
    const { x, y } = source;
    const colors = legendaryInks.oneness;
    const shown = Math.min(9, count);
    play(scene, "vfx-arcane-count", around([source], 109), 1130, (ctx, p) => {
      const opacity = envelope(p, 0.65);
      paintArt(ctx, legendaryArt.oneness, x, y, 80, 105, opacity * 0.73);
      for (let i = 0; i < shown; i++) {
        const angle = Math.PI * (1.06 + 0.88 * (i + 1) / (shown + 1));
        const reveal = smooth(0.06 + i * 0.04, 0.20 + i * 0.04, p);
        const r = 39 + reveal * 16;
        const px = x + Math.cos(angle) * r, py = y + Math.sin(angle) * r;
        glow(ctx, px, py, 7, colors[0], opacity * reveal);
        ctx.globalAlpha = opacity * reveal * 0.88;
        ctx.fillStyle = colors[1];
        diamond(ctx, px, py, 2.1, 4.4);
        ctx.fill();
      }
    });
  }

  function skywardHand(scene, target, discarded, drawn) {
    const { x, y } = target;
    const colors = legendaryInks.skyward;
    play(scene, "vfx-skyward-hand", around([target], 131), 1540, (ctx, p) => {
      const draw = drawn > 0 && (p >= 0.43 || discarded === 0 || scene.reduced);
      const phase = discarded === 0 || drawn === 0 || scene.reduced ? p : draw ? (p - 0.43) / 0.57 : p / 0.43;
      const opacity = envelope(phase, 0.69);
      const cards = Math.min(8, draw ? drawn : discarded);
      const spread = draw ? ease(phase) : 1 - phase ** 2;
      paintArt(ctx, legendaryArt.skyward, x, y - 20, 111, 148, opacity * 0.51);
      for (let i = 0; i < cards; i++) {
        const fan = (i + 0.5) / cards - 0.5;
        paintArt(ctx, legendaryArt.hand, x + fan * 172 * spread, y + fan * fan * 57 * spread,
          39, 65, opacity, fan * spread * 1.03);
      }
      driftingSparks(ctx, x, y, 147, 92, p, colors, scene.low ? 9 : 28, opacity * 0.87);
    });
  }

  root.ArcaneSpellVFX = {
    strike, collect, summon, departure, ward, shield, restoreLife,
    cast, hit, dawnCast, dawnHit, mindSeaCast, mindSeaHit, mindSeaReform, primalCast, primalHit, primalGrowth, clear,
    starfallLeaf, bloodSandField, bloodSandCharge, bloodSandHit,
    legendaryField, areaCast, clawDrop, legendaryImpact, frostDragon, skyCopy, arcaneCount, skywardHand,
  };
})(window);
