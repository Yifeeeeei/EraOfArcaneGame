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
    const start = performance.now();
    jobs.set(canvas, {
      start, duration: visibleDuration, draw: scene.reduced ? null : draw,
      lastDraw: start, interval: scene.low ? 31 : 0,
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
        // Taper the wake along the flight path. A single painted head
        // stays distinct from the silk strands even on very short casts.
        const samples = scene.low ? 9 : 18;
        ctx.beginPath();
        for (const side of [-1, 1]) {
          for (let i = 0; i <= samples; i++) {
            const t = side === 1 ? 1 - i / samples : i / samples;
            const x = head - wake * (1 - t);
            const radius = width * (0.11 + t * 0.57) * Math.sin(t * Math.PI * 0.91);
            ctx.lineTo(x, offset(x / length) + side * radius);
          }
        }
        ctx.fillStyle = ribbon;
        ctx.globalAlpha = alpha * 0.52;
        ctx.fill();
        ctx.strokeStyle = ribbon;
        const threads = scene.low || !recipe.swirl ? 1 : 3;
        for (let j = 0; j < threads; j++) {
          ctx.beginPath();
          for (let i = 0; i <= samples; i++) {
            const t = i / samples;
            const x = head - wake * (1 - t);
            const y = offset(x / length) + (j === 0 ? 0 :
              width * recipe.swirl * Math.sin(t * 8 + p * 11 + j * Math.PI) * Math.sin(t * Math.PI));
            ctx.lineTo(x, y);
          }
          ctx.lineWidth = j ? 1.35 : 2.7;
          ctx.globalAlpha = alpha * 0.86;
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
      tile(ctx, element, head, offset(progress), size, alpha, turn - Math.PI / 2 + p * recipe.spin);
      glow(ctx, head, offset(progress), width * 0.74, colors[1], alpha * (element === "暗" ? 0.14 : 0.72));
    });
  }

  // Silhouette outside the painted core. Reserve the longest accents for
  // the primary hit so compact formations still read as a single spell.
  function impactAccent(ctx, element, colors, size, p, alpha, low) {
    const extent = size * ease(p / 0.59);
    const strength = alpha * (1 - smooth(0.28, 0.82, p));
    if (strength <= 0 || extent <= 0) return;
    ctx.save();
    if (element === "地") {
      ctx.scale(1, 0.55);
      for (let i = 0; i < (low ? 4 : 7); ++i) {
        const r = extent * (0.49 + 0.35 * fraction(i + 3));
        ctx.rotate(2.4);
        ctx.beginPath();
        ctx.moveTo(0, 0);
        ctx.lineTo(r * 0.46, -r * 0.12);
        ctx.lineTo(r * 0.61, r * 0.04);
        ctx.lineTo(r, -r * fraction(i + 8) * 0.23);
        ctx.lineWidth = 4.2;
        ctx.strokeStyle = "#30190d";
        ctx.globalAlpha = strength;
        ctx.stroke();
        ctx.strokeStyle = "#ffbf5b";
        ctx.lineWidth = 1.3;
        ctx.stroke();
      }
    } else if (element === "火") {
      const n = low ? 3 : 5;
      for (let i = 0; i < n; ++i) {
        const side = 2 * i / (n - 1) - 1;
        const rise = (0.86 - Math.abs(side) * 0.34 + 0.13 * fraction(i + 1)) * extent;
        ctx.save();
        ctx.rotate(side * 0.74);
        firePlume(ctx, 0, 0, size * 0.073, rise, p + i * 0.22, strength * 0.83);
        ctx.restore();
      }
    } else if (element === "水") {
      for (const side of [-1, 1]) {
        const reach = side * extent * 0.67;
        const y = size * (p * p - 0.27);
        const stream = ctx.createLinearGradient(0, 0, reach, y);
        stream.addColorStop(0, "#338cac24");
        stream.addColorStop(0.69, "#75d8f6a0");
        stream.addColorStop(1, "#ddfaff00");
        ctx.beginPath();
        ctx.moveTo(0, size * 0.13);
        ctx.quadraticCurveTo(reach * 0.54, -extent * 0.62, reach, y);
        ctx.quadraticCurveTo(reach * 0.69, -extent * 0.54, 0, size * 0.13);
        ctx.fillStyle = stream;
        ctx.globalAlpha = strength;
        ctx.fill();
      }
    } else if (element === "光") {
      ctx.rotate(-0.32 + 0.34 * p);
      for (let i = 0; i < 3; ++i) {
        ctx.rotate(Math.PI / 3);
        diamond(ctx, 0, 0, size * 0.042, extent * (i === 2 ? 0.72 : 0.6));
        ctx.fillStyle = colors[1];
        ctx.globalAlpha = strength * 0.85;
        ctx.fill();
      }
    } else if (element !== "气") {
      const dark = element === "暗";
      const radius = dark ? size * (0.77 - p * 0.8) : extent * 0.61;
      ctx.rotate(p * (dark ? -3.2 : 1.6));
      for (let i = 0; i < 3; ++i) {
        ctx.rotate(tau / 3);
        if (dark) {
          ctx.beginPath();
          ctx.moveTo(radius, 0);
          ctx.bezierCurveTo(radius, radius * 0.65, radius * 0.35, radius, 0, 0);
        } else {
          pinlight(ctx, radius, 0, size * 0.033, colors, strength);
          ellipse(ctx, 0, 0, radius, radius * 0.42, -0.6, 1.8);
        }
        stroke(ctx, colors, 0.85, strength * 0.76);
      }
    }
    ctx.restore();
  }

  function burst(ctx, target, element, p, scene, secondary) {
    const colors = palette[element] || palette.无;
    const span = Math.min(target.width || 95, target.height || 95);
    const size = secondary ? clamp(span * 1.08, 38, 95) : clamp(span * 1.54, 52, 138);
    const alpha = smooth(0, 0.09, p) * (1 - smooth(0.36, secondary ? 0.84 : 0.96, p)) * (secondary ? 0.84 : 1);
    const surge = ease(p / 0.51);
    const collapse = smooth(0.30, 1, p);
    const dark = element === "暗", flame = element === "火", wave = element === "水";
    const wind = element === "气", stone = element === "地", radiance = element === "光";
    ctx.save();
    ctx.translate(target.x, target.y);
    horizonHaze(ctx, 0, 0, size * 0.72, size * 0.40, colors[2], alpha * 0.69);
    glow(ctx, 0, 0, size * 0.56, colors[0], alpha * (dark ? 0.20 : 0.55));
    if (!secondary) impactAccent(ctx, element, colors, size, p, alpha, scene.low);
    if (wave || wind) {
      for (let i = 0; i < (secondary ? 1 : 2); i++) {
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
    const variation = secondary ? Math.sin(target.x * 0.13 + target.y * 0.17) * 0.23 : 0;
    const spin = variation + (dark ? -p * 2.66 : wind ? 0.22 * Math.sin(p * tau) : radiance ? 0.09 * p : 0);
    const spread = dark ? 1.12 - collapse * 0.67 : 0.36 + 0.61 * surge + p * 0.12;
    tile(ctx, element, 0, -size * lift, size * spread, alpha, spin);
    if (radiance || flame || stone || !atlas.naturalWidth) {
      const flare = alpha * (1 - smooth(0.11, 0.41, p));
      horizonHaze(ctx, 0, 0, size * 0.68, size * 0.075, colors[1], flare * 0.83);
      glow(ctx, 0, 0, size * 0.29, "#fff3d6", flare * 0.89);
    }
    const count = secondary ? (scene.low ? 4 : 8) : (scene.low ? 9 : 21);
    if (!scene.reduced) particles(ctx, element, colors, size * 0.55, p, count);
    ctx.restore();
  }

  function hit(scene, targets, element, kind, origin) {
    if (!targets.length) return;
    const focus = origin || targets[0];
    const waves = targets.map(target => {
      const distance = Math.hypot((target.x - focus.x) / (focus.width || 95), (target.y - focus.y) / (focus.height || 95));
      return { target, delay: scene.reduced ? 0 : Math.min(0.19, distance * 0.068) };
    });
    play(scene, "vfx-spell-hit vfx-" + kind, around(targets, 158), 740, (ctx, p) => {
      waves.forEach(({ target, delay }, i) => {
        if (p >= delay) burst(ctx, target, element, (p - delay) / (1 - delay), scene, i > 0);
      });
    });
  }

  // The red glass gathers during the defense window. Only a confirmed hit
  // breaks the surface. A friend's intervention draws the white thread taut.
  function riverBlade(scene, target, phase, power = 5) {
    if (!target) return;
    const cast = phase === "cast", aid = phase === "aid";
    const colors = aid ? ["#ffc771", "#fffde8", "#845937"] : ["#ff533b", "#ffe7b1", "#801829"];
    const span = clamp(target.height || 72, 52, 100) * (1 + clamp(power - 5, 0, 4) * .055);
    const count = scene.low ? 9 : 25;
    play(scene, "vfx-river-" + phase, around([target], span * 2.1), cast ? 1050 : 780, (ctx, p) => {
      const alpha = envelope(p, cast ? .68 : .36);
      const drop = cast ? ease(p * 2) : smooth(0, .2, p);
      ctx.translate(target.x, target.y);
      ctx.scale(span, span);
      glow(ctx, 0, 0, .82, colors[0], alpha * .58);
      for (let i = 0; i < 3; i++) {
        const wave = unit((p - i * .09) * 1.3);
        const r = cast ? .26 + (1 - wave) * .54 : .12 + ease(wave) * (1 - i * .13);
        ellipse(ctx, 0, 0, r, r * .34, 0, tau, -.08);
        ctx.globalAlpha = alpha * (1 - wave) * .82;
        ctx.strokeStyle = i === 1 ? colors[1] : colors[0];
        ctx.lineWidth = .017;
        ctx.stroke();
      }
      if (aid) {
        // A pair of warm arcs close over the target, then spring apart.
        for (const sign of [-1, 1]) {
          const bend = sign * (.72 * (1 - drop) + .16 + .2 * p);
          ctx.beginPath();
          ctx.moveTo(-1.28, bend);
          ctx.bezierCurveTo(-.4, -bend * 2, .4, -bend * 2, 1.28, bend);
          ctx.lineWidth = .019;
          ctx.strokeStyle = colors[1];
          ctx.globalAlpha = alpha;
          ctx.stroke();
        }
        tile(ctx, "光", 0, 0, .9 + .45 * drop, alpha, .08);
      } else {
        ctx.save();
        ctx.rotate(.39);
        ctx.translate(0, cast ? -.5 * (1 - drop) - .12 : .23 * drop - .19);
        const gleam = envelope(p, cast ? .67 : .12);
        ctx.globalAlpha = gleam;
        const glass = ctx.createLinearGradient(-.09, 0, .09, 0);
        for (const [stop, color] of [[0,"#ffbf68"],[.14,"#a92720"],[.43,"#fb5525"],[.5,"#fff7df"],[.6,"#ff6645"],[.9,"#740d20"],[1,"#ffd796"]]) glass.addColorStop(stop, color);
        ctx.fillStyle = glass;
        ctx.beginPath();
        ctx.moveTo(0, 0);
        for (const [x,y] of [[-.09,-.26],[-.09,-.96],[-.29,-.89],[-.21,-1.02],[-.035,-1.07],[0,-1.39],[.035,-1.07],[.21,-1.02],[.29,-.89],[.09,-.96],[.09,-.26]]) ctx.lineTo(x,y);
        ctx.closePath();
        ctx.fill();
        glow(ctx, 0, -1, .33, "#fc5c24", gleam);
        diamond(ctx, 0, -1, .058, .105);
        ctx.globalAlpha = gleam;
        ctx.fillStyle = "#fff3be";
        ctx.fill();
        ctx.restore();
      }
      if (scene.reduced) return;
      for (let i = 1; i <= count; i++) {
        const x = fraction(i) * 2 - 1, speed = .55 + fraction(i + 3) * 1.4;
        const t = unit((p - fraction(i * 7) * .12) * 1.24);
        const travel = cast ? 1 - ease(t) : t;
        const y = -speed * travel + (cast ? -.22 : 1.78 * travel * travel);
        ctx.globalAlpha = alpha * (1 - .48 * t);
        ctx.fillStyle = colors[i % 2];
        diamond(ctx, x * (.1 + travel * 1.1), y, .012, .024 + .04 * fraction(i * 6));
        ctx.fill();
      }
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

  function ward(scene, [target]) {
    if (!target) return;
    const span = Math.min(target.width || 105, target.height || 92);
    const size = clamp(span * 1.13, 40, 114);
    play(scene, "vfx-ward", around([target], size * 1.15), 810, (ctx, p) => {
      const alpha = envelope(p, 0.53);
      const brace = ease(p / 0.23), recoil = smooth(0.19, 0.29, p) - smooth(0.29, 0.48, p);
      const clash = envelope(unit((p - 0.16) / 0.48), 0.16);
      const h = size * (0.48 + 0.52 * brace - 0.085 * recoil);
      ctx.translate(target.x, target.y - size * 0.045);
      glow(ctx, 0, 0, size * 0.62, "#69bcf4", alpha * 0.67);
      // The two rims close around the painted shield. At contact a single
      // glint separates into gold splinters along both sides of the rim.
      for (const side of [-1, 1]) {
        ctx.save();
        ctx.scale(side, 1);
        const spread = h * (0.93 - 0.51 * brace + 0.17 * smooth(0.36, 1, p));
        ctx.beginPath();
        ctx.moveTo(spread * 0.55, -h * 0.4);
        ctx.bezierCurveTo(spread * 1.19, -h * 0.33, spread, h * 0.19, spread * 0.28, h * 0.4);
        stroke(ctx, palette.水, 1.1, alpha * 0.67);
        if (!scene.reduced) {
          for (let i = 0; i < (scene.low ? 3 : 8); i++) {
            const u = unit((p - 0.18 - 0.1 * fraction(i + 2)) / 0.57);
            const x = size * (0.24 + ease(u) * (0.23 + 0.46 * fraction(i + 4)));
            const y = size * ((fraction(i + 1) - 0.66) * u + 0.29 * u * u);
            ctx.globalAlpha = envelope(u, 0.21);
            ctx.fillStyle = i % 2 ? "#c8f6ff" : "#ffdb88";
            ellipse(ctx, x, y, 1 + 4 * (1 - u), 0.95, 0, tau, Math.atan2(y, x));
            ctx.fill();
          }
        }
        ctx.restore();
      }
      tile(ctx, "ward", 0, 0, h, alpha);
      horizonHaze(ctx, 0, 0, size * 0.81, size * 0.062, "#fff4d7", clash * 0.94);
      diamond(ctx, 0, 0, size * 0.035, size * (0.12 + 0.16 * clash));
      ctx.globalAlpha = alpha * (0.45 + 0.55 * clash);
      ctx.fillStyle = "#fff9d8";
      ctx.fill();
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

  // Hit points are ordered by distance to the aimed cell. Keep the last
  // impact close to the first and show the entire footprint in a still.
  function hitPhase(scene, p, index) {
    if (scene.reduced) return 0.32;
    const delay = Math.min(index * 0.043, 0.17);
    return unit((p - delay) / (1 - delay));
  }

  function dawnCast(scene, board) {
    const sun = sunGeometry(board);
    const r = sun.size * 0.64;
    const reach = Math.min(board.width * 0.48, r * 6.7);
    const bounds = { left: sun.x - reach, top: board.top, right: sun.x + reach, bottom: sun.y + r * 1.25 };
    play(scene, "vfx-dawn-cast", bounds, 1320, (ctx, p) => {
      const rise = smooth(0.01, 0.53, p);
      const alpha = smooth(0, 0.15, p) * (1 - smooth(0.59, 1, p));
      const y = sun.y + r * (0.72 - 1.33 * rise);
      const light = r * (0.76 + rise * 0.24);
      ctx.save();
      ctx.beginPath();
      ctx.rect(board.left, board.top, board.width, sun.y - board.top);
      ctx.clip();
      ctx.translate(sun.x, y);
      glow(ctx, 0, 0, r * 2.9, "#e5973b", alpha * 0.72);
      const rays = scene.low ? 3 : 6;
      for (let i = -rays; i <= rays; i++) {
        const length = light * (2.2 + 2.1 * fraction(i + 8)) * (0.72 + rise * 0.28);
        const width = light * (i % 2 ? 0.11 : 0.31);
        ctx.save();
        ctx.rotate(i / rays * (0.97 + rise * 0.47) + 0.14 * (p - 0.5));
        const shaft = ctx.createLinearGradient(0, -light * 0.71, 0, -length);
        shaft.addColorStop(0, "#ffdc86");
        shaft.addColorStop(0.45, "#ffbf5948");
        shaft.addColorStop(1, "#ea943100");
        ctx.globalAlpha = alpha * 0.66;
        ctx.fillStyle = shaft;
        ctx.beginPath();
        ctx.moveTo(0, -light * 0.57);
        ctx.lineTo(-width, -length);
        ctx.lineTo(width, -length);
        ctx.fill();
        ctx.restore();
      }
      const arc = 1.83 * rise;
      ellipse(ctx, 0, 0, light * 1.27, light * 1.27, -Math.PI / 2 - arc, -Math.PI / 2 + arc);
      ctx.globalAlpha = alpha * rise * 0.75;
      ctx.lineWidth = 1.25;
      ctx.strokeStyle = "#ffce79";
      ctx.stroke();
      for (const side of [-1, 1]) {
        diamond(ctx, side * Math.sin(arc) * light * 1.27, -Math.cos(arc) * light * 1.27, 4, 8);
        ctx.fillStyle = "#fff1b8";
        ctx.fill();
      }
      ctx.globalAlpha = alpha * 0.94;
      if (dawnSun.naturalWidth) {
        const size = light * 2.85;
        ctx.drawImage(dawnSun, -size / 2, -size / 2, size, size);
      } else {
        ellipse(ctx, 0, 0, light, light);
        ctx.fillStyle = "#ffe4ab";
        ctx.fill();
      }
      ctx.restore();
      horizonHaze(ctx, sun.x, sun.y, reach, r * 0.67, "#f3ac51", alpha * 0.73);
      horizonHaze(ctx, sun.x, sun.y, reach, r * 0.097, "#ffecc3", alpha);
      // Breaking reflections sink down the waterline as the sun rises.
      for (let i = 0; i < (scene.low ? 6 : 15); i++) {
        const t = (fraction(i) + p * 0.65) % 1;
        const x = sun.x + (fraction(i * 5 + 17) - 0.5) * r * (3.1 - t * 2);
        const w = r * (1 - t) * (0.25 + 0.59 * fraction(i + 6));
        ctx.globalAlpha = alpha * Math.sin(t * Math.PI) * 0.68;
        ctx.fillStyle = i % 2 ? "#ffca6f" : "#ffe1a0";
        diamond(ctx, x, sun.y + r * (0.05 + t * 0.81), w, 1.4);
        ctx.fill();
      }
    });
  }

  function dawnHit(scene, board, targets) {
    if (!targets.length) return;
    const sun = sunGeometry(board);
    const rays = targets.map(({ x, y, width, height }) => ({
      angle: Math.atan2(y - sun.y, x - sun.x),
      length: Math.hypot(x - sun.x, y - sun.y),
      r: clamp(Math.min(width || 78, height || 78) * 0.54, 23, 58),
    }));
    play(scene, "vfx-dawn-hit", around([sun, ...targets], 83), 820, (ctx, p) => {
      // A single sunrise fans out to the actual targets on either board.
      targets.forEach(({ x, y }, i) => {
        const q = hitPhase(scene, p, i);
        const { angle, length, r } = rays[i];
        if (!scene.reduced && q > 0 && q < 0.58 && length > r) {
          ctx.save();
          ctx.translate(sun.x, sun.y);
          ctx.rotate(angle);
          const tip = length * ease(q / 0.22);
          const tail = length * smooth(0.14, 0.63, q);
          const ray = ctx.createLinearGradient(tail, 0, tip, 0);
          ray.addColorStop(0, "#bf733c00");
          ray.addColorStop(0.62, "#ffb85498");
          ray.addColorStop(1, "#ffedaf");
          ctx.globalAlpha = smooth(0, 0.09, q) * (1 - smooth(0.2, 0.58, q));
          ctx.fillStyle = ray;
          ctx.beginPath();
          ctx.moveTo(tail, -r * 0.28);
          ctx.lineTo(tip, 0);
          ctx.lineTo(tail, r * 0.28);
          ctx.fill();
          ctx.beginPath();
          ctx.moveTo(tail, 0);
          ctx.lineTo(tip, 0);
          ctx.strokeStyle = ray;
          ctx.lineWidth = 2;
          ctx.stroke();
          ctx.restore();
        }
        const alpha = smooth(0.11, 0.24, q) * (1 - smooth(0.39, 1, q));
        if (!alpha) return;
        const size = r * (0.32 + 0.68 * ease((q - 0.11) / 0.35));
        glow(ctx, x, y, size * 1.4, "#ffb43c", alpha * 0.89);
        ellipse(ctx, x, y, size, size);
        ctx.globalAlpha = alpha * (1 - q);
        ctx.strokeStyle = "#ffce79";
        ctx.lineWidth = 1.6;
        ctx.stroke();
        tile(ctx, "光", x, y, size * 2.48, alpha * 0.8, q * 0.41);
        diamond(ctx, x, y, size * 0.11, size * (1.04 - q));
        ctx.globalAlpha = alpha;
        ctx.fillStyle = "#ffe7a6";
        ctx.fill();
        if (!scene.low && !scene.reduced) {
          ctx.save();
          ctx.translate(x, y);
          particles(ctx, "光", palette.光, r, q, 9);
          ctx.restore();
        }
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

  // Both the opening flower and the shards at impact use the same split
  // crystal petal, lit along its leading edge.
  function seaPetal(ctx, x, y, angle, w, h, alpha) {
    ctx.save();
    ctx.translate(x, y);
    ctx.rotate(angle);
    const glass = ctx.createLinearGradient(0, -h, 0, 0);
    glass.addColorStop(0, "#ffc9f3be");
    glass.addColorStop(0.38, "#87c6fe70");
    glass.addColorStop(1, "#318ab51a");
    ctx.beginPath();
    ctx.moveTo(0, 0);
    ctx.bezierCurveTo(-w, -h * 0.29, -w, -h * 0.6, 0, -h);
    ctx.bezierCurveTo(w, -h * 0.6, w, -h * 0.29, 0, 0);
    ctx.globalAlpha = alpha;
    ctx.fillStyle = glass;
    ctx.fill();
    ctx.lineWidth = 1.1;
    ctx.strokeStyle = "#bbe2ffb8";
    ctx.stroke();
    ctx.beginPath();
    ctx.moveTo(0, -h);
    ctx.lineTo(w * 0.66, -h * 0.47);
    ctx.lineTo(-w * 0.18, -h * 0.29);
    ctx.fillStyle = "#e9e7ff53";
    ctx.fill();
    diamond(ctx, 0, -h, Math.min(3, w / 4), Math.min(7, h / 8));
    ctx.fillStyle = "#fff0fc";
    ctx.fill();
    ctx.restore();
  }

  function seaRipple(ctx, x, y, size, q, opacity) {
    const r = size * (0.21 + 0.79 * ease(q));
    ellipse(ctx, x, y, r, r * 0.26, 0.18, tau - 0.18);
    ctx.globalAlpha = opacity * (1 - q * 0.73);
    ctx.strokeStyle = "#8bd8f9";
    ctx.lineWidth = 1.25;
    ctx.stroke();
    ellipse(ctx, x, y, r * 0.94, r * 0.24, q * 2, q * 2 + 1.27);
    ctx.lineWidth = 2;
    ctx.strokeStyle = "#ffd9f4";
    ctx.stroke();
  }

  function mindSeaCast(scene, board) {
    const size = clamp(Math.min(board.width, board.height) * 0.54, 170, 354);
    const x = board.left + board.width * 0.5;
    const baseline = board.top + board.height * 0.5 + size * 0.13;
    play(scene, "vfx-mind-sea-cast", around([{ x, y: baseline - size * 0.21 }], size * 0.68), 1130, (ctx, p) => {
      const fade = 1 - smooth(0.59, 1, p);
      const calm = smooth(0.01, 0.28, p) * fade;
      const bloom = smooth(0.04, 0.55, p);
      horizonHaze(ctx, x, baseline, size * 0.65, size * 0.19, "#519edc", calm * 0.62);
      seaRipple(ctx, x, baseline, size * 0.61, p, calm);
      const petals = scene.low ? 1 : 2;
      for (let i = -petals; i <= petals; i++) {
        const side = i / petals;
        const open = smooth(0.02 + Math.abs(side) * 0.07, 0.47, p);
        const h = size * (0.22 + open * 0.36) * (1 - Math.abs(side) * 0.16);
        seaPetal(ctx, x, baseline, side * (0.41 + bloom * 0.69 + p * 0.11),
          size * 0.135, h, open * fade * 0.78);
      }
      const width = size * (0.38 + 0.4 * bloom);
      sprite(ctx, seaLotus, x, baseline - width * 0.124, width, width * 0.67, calm);
      if (p > 0.21) seaRipple(ctx, x, baseline, size * 0.53, (p - 0.21) / 0.79, calm * 0.74);
    });
  }

  function mindSeaHit(scene, targets) {
    if (!targets.length) return;
    play(scene, "vfx-spell-hit vfx-mind-sea-hit", around(targets, 88), 790, (ctx, p) => {
      targets.forEach(({ x, y, width, height }, index) => {
        const r = clamp(Math.min(width || 75, height || 75) * 0.54, 23, 58);
        const q = hitPhase(scene, p, index);
        const alpha = smooth(0, 0.17, q) * (1 - smooth(0.46, 1, q));
        if (!alpha) return;
        horizonHaze(ctx, x, y, r * 1.28, r * 0.78, "#70c7ed", alpha * 0.72);
        seaRipple(ctx, x, y + r * 0.14, r * 1.38, q, alpha);
        const h = r * (0.34 + ease(q / 0.54) * 0.68);
        if (index === 0) {
          sprite(ctx, seaLotus, x, y - h * 0.18, h * 2.28, h * 1.52, alpha);
        } else {
          const count = scene.low ? 1 : 3;
          for (let i = 0; i < count; i++) {
            const side = i - (count - 1) * 0.5;
            seaPetal(ctx, x, y + r * 0.17, side * (0.42 + q * 0.91),
              h * 0.27, h * (1 - 0.22 * Math.abs(side)), alpha);
          }
        }
        if (!scene.low && !scene.reduced) {
          ctx.save();
          ctx.translate(x, y);
          particles(ctx, "水", palette.水, r * 0.82, q, 8);
          ctx.restore();
        }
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
      const opening = scene.reduced ? 1 : ease(p / 0.54);
      const visible = smooth(0, 0.2, p) * (1 - smooth(0.64, 1, p));
      const y = source.y - spacing * 0.62;
      glow(ctx, source.x, y, spacing * 2.05, "#71b1d9", visible * 0.47);
      seaRipple(ctx, source.x, source.y + spacing, spacing * 1.85, p, visible);
      for (const [col, row] of cells) {
        const x = source.x + col * spacing * opening;
        const cy = y + row * spacing * opening;
        const edge = spacing * 0.55 * opening;
        ctx.save();
        ctx.translate(x, cy);
        polygon(ctx, 4, edge, Math.PI / 4);
        const facet = ctx.createLinearGradient(-edge, -edge, edge, edge);
        facet.addColorStop(0, "#e7b4e4");
        facet.addColorStop(0.5, "#81d2fcaa");
        facet.addColorStop(0.51, "#438bc4a4");
        facet.addColorStop(1, "#2968a8");
        ctx.globalAlpha = visible * 0.87;
        ctx.fillStyle = facet;
        ctx.fill();
        ctx.lineWidth = 1.25;
        ctx.strokeStyle = "#e1edfd";
        ctx.stroke();
        diamond(ctx, 0, 0, edge * 0.29, edge * 0.51);
        ctx.fillStyle = "#ecf9ff";
        ctx.fill();
        ctx.restore();
      }
      sprite(ctx, seaLotus, source.x, source.y + spacing * 0.74,
        spacing * 2, spacing * 1.33, visible * 0.69);
    });
  }

  function flameCrown(ctx, x, ground, size, opacity, heat, count, p) {
    if (!opacity) return;
    horizonHaze(ctx, x, ground, size * 0.63, size * 0.14, "#f87326", opacity * 0.66);
    const turn = p * 4;
    ellipse(ctx, x, ground, size * 0.47, size * 0.09, turn, turn + 4.97);
    ctx.lineWidth = 1.3;
    ctx.strokeStyle = "#ffb565";
    ctx.globalAlpha = opacity * 0.78;
    ctx.stroke();
    const pulse = Math.sin(p * tau * 3) * 0.035;
    glow(ctx, x, ground - size * 0.56, size * 0.65, "#fd8d32", opacity * (0.3 + heat + pulse));
    // Paired tongues twist around the painted crown as the heart ignites.
    for (const side of [-1, 1]) {
      ctx.save();
      ctx.translate(x, ground);
      ctx.scale(side, 1);
      const reach = size * (0.49 + heat * 0.31 + pulse * side);
      const h = size * (0.74 + 0.16 * Math.sin(turn + side));
      const flame = ctx.createLinearGradient(0, 0, 0, -h);
      flame.addColorStop(0, "#ffe39700");
      flame.addColorStop(0.26, "#ffbe56");
      flame.addColorStop(0.63, "#f25720b3");
      flame.addColorStop(1, "#b1250900");
      ctx.beginPath();
      ctx.moveTo(0, 0);
      ctx.bezierCurveTo(reach * 0.12, -h * 0.41, reach * 1.41, -h * 0.27, reach * 0.81, -h);
      ctx.bezierCurveTo(reach * 1.43, -h * 0.24, reach * 0.2, -h * 0.33, 0, 0);
      ctx.globalAlpha = opacity * 0.58;
      ctx.fillStyle = flame;
      ctx.fill();
      ctx.beginPath();
      ctx.moveTo(reach * 0.16, -h * 0.1);
      ctx.bezierCurveTo(reach * 0.1, -h * 0.32, reach * 1.54, -h * 0.4, reach * 0.74, -h * 0.91);
      ctx.lineWidth = 1.1;
      ctx.strokeStyle = flame;
      ctx.stroke();
      ctx.restore();
    }
    const h = size * (1.26 + pulse);
    sprite(ctx, sacredFlame, x, ground - h * 0.451, size * 0.86, h, opacity);
    for (let i = 0; i < count; i++) {
      const rise = (fraction(i + 4) + p * (0.86 + fraction(i + 1) * 0.46)) % 1;
      const drift = Math.sin(rise * 5 + i) * 0.12;
      const px = x + size * (drift + (i % 2 ? 1 : -1) * (0.18 + fraction(i) * 0.29));
      const py = ground - size * rise * 1.1;
      ctx.globalAlpha = opacity * Math.sin(rise * Math.PI);
      ctx.fillStyle = i % 4 ? "#f49543" : "#ffecad";
      diamond(ctx, px, py, 0.9 + fraction(i), 2 + fraction(i) * 3);
      ctx.fill();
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
    const heat = clamp((Number(attack) - 2 || 0) * 0.042, 0, 0.30);
    play(scene, "vfx-spell-hit vfx-primal-hit", around(targets, 140), 820, (ctx, p) => {
      targets.forEach(({ x, y, width, height }, index) => {
        const q = hitPhase(scene, p, index);
        const alpha = smooth(0, 0.13, q) * (1 - smooth(0.4, 0.95, q));
        if (!alpha) return;
        const span = Math.min(width || 90, height || 90);
        const r = clamp(span * (0.66 + heat), 34, 80);
        const flare = ease(q / 0.47);
        ctx.save();
        ctx.translate(x, y);
        const ring = r * (0.23 + ease(q) * 1.26);
        ellipse(ctx, 0, r * 0.21, ring, ring * 0.33, q, q + 5.63);
        stroke(ctx, ["#e55215", "#ffbc62"], 1.3, alpha * (1 - q));
        glow(ctx, 0, 0, r * (0.47 + flare * 1.13), "#ff6320", alpha * 0.87);
        // The seal bursts out of the fireball, then escapes as rising embers.
        const core = r * (0.54 + 1.22 * flare);
        sprite(ctx, sacredFlame, 0, -r * q * 0.56, core * 0.73, core, alpha);
        tile(ctx, "火", 0, 0, core * 1.21, alpha * (1 - smooth(0.09, 0.5, q)) * 0.74);
        if (!scene.reduced) particles(ctx, "火", palette.火, r * 0.97, q, scene.low ? 10 : 28);
        ctx.restore();
      });
    });
  }

  // A tapered streak sampled on the same path as its moving tip.
  function traceTrail(ctx, path, t, length, color, opacity) {
    const start = Math.max(0, t - length);
    const from = path(start);
    const tip = path(t);
    const streak = ctx.createLinearGradient(from.x, from.y, tip.x, tip.y);
    streak.addColorStop(0, color + "00");
    streak.addColorStop(0.69, color + "ba");
    streak.addColorStop(1, "#fff3cf");
    ctx.beginPath();
    ctx.moveTo(from.x, from.y);
    for (let i = 1; i <= 14; i++) {
      const point = path(start + (t - start) * i / 14);
      ctx.lineTo(point.x, point.y);
    }
    stroke(ctx, [streak, streak], 1.2, opacity);
    return tip;
  }

  function primalGrowth(scene, source, exiled) {
    if (!source) return;
    const size = clamp((source.width || 70) * 0.68, 60, 127);
    const path = exiled && ((t) => ({
      x: exiled.x + (source.x - exiled.x) * t,
      y: exiled.y + (source.y - exiled.y) * t - Math.sin(t * Math.PI) * size * 0.67,
    }));
    const bounds = around(exiled ? [source, exiled] : [source], size * 1.12);
    play(scene, "vfx-primal-growth", bounds, 1150, (ctx, progress) => {
      const p = scene.reduced ? 0.68 : progress;
      if (path && p < 0.59) {
        const alpha = smooth(0, 0.08, p) * (1 - smooth(0.44, 0.59, p));
        const tip = traceTrail(ctx, path, smooth(0, 0.47, p), 0.48, "#fa672a", alpha);
        glow(ctx, tip.x, tip.y, size * 0.4, "#ff9129", alpha);
        tile(ctx, "火", tip.x, tip.y, size * 0.56, alpha);
        diamond(ctx, tip.x, tip.y, 3, 6);
        ctx.globalAlpha = alpha;
        ctx.fillStyle = "#ffda87";
        ctx.fill();
      }
      const gather = exiled ? 0.45 : 0.09;
      const flare = smooth(gather - 0.05, gather + 0.18, p);
      const opacity = flare * (1 - smooth(0.77, 1, p));
      flameCrown(ctx, source.x, source.y + size * 0.32, size * (0.5 + flare * 0.5), opacity, 0.18, scene.low ? 8 : 20, p);
    });
  }

  function starfallLeaf(scene, source, phase) {
    if (!scene.layer || !source) return;
    const storing = phase === "store";
    const casting = phase === "cast";
    const size = clamp((source.width || 65) * 0.94, 50, 100);
    const stage = scene.layer.getBoundingClientRect();
    const direction = source.y - stage.top < size * 1.86 ? 1 : -1;
    const edge = source.x - stage.left < size * 1.75 ? 1 : -1;
    // Storing and releasing follow the same breezy S-curve in reverse.
    // Casting makes a wider loop and brings the leaf back to the slot.
    const path = (t) => {
      const u = storing ? 1 - t : t;
      const sway = Math.sin(u * tau);
      const dx = casting ? 1.15 * Math.sin(Math.PI * u) : 0.94 * u + 0.39 * sway;
      const dy = casting ? u * (1 - u) * 2.91 + 0.29 * sway : 1.35 * u;
      return { x: source.x + edge * size * dx, y: source.y + direction * size * dy };
    };
    play(scene, "vfx-silverleaf-" + phase, around([source], size * 1.99), casting ? 1050 : 830, (ctx, p) => {
      const alpha = smooth(0, 0.16, p) * (1 - smooth(0.74, 1, p));
      const t = scene.reduced ? 0.48 : smooth(0, 0.87, p);
      const { x, y } = traceTrail(ctx, path, t, casting ? 0.49 : 0.64, "#74cfc7", alpha * 0.72);
      const stars = scene.low ? 7 : casting ? 23 : 16;
      for (let i = 0; i < stars; i++) {
        const age = t - fraction(i + 1);
        if (age < 0 || age > 0.73) continue;
        const spark = path(t - age);
        const sx = spark.x + size * (fraction(i * 7 + 2) - 0.5) * (0.57 + age);
        const sy = spark.y + size * (fraction(i * 3 + 4) - 0.5 + age * 0.42);
        const shine = Math.sin(age * Math.PI / 0.73);
        const h = (i % 3 ? 3 : 7) * shine;
        diamond(ctx, sx, sy, h * 0.62, h);
        ctx.fillStyle = i % 3 ? "#a4eacb" : "#f3fffe";
        ctx.globalAlpha = alpha * shine;
        ctx.fill();
      }
      const lift = casting ? Math.sin(t * Math.PI) : storing ? 1 - t : t;
      glow(ctx, x, y, size * 0.78, "#95decf", alpha * 0.42);
      ctx.save();
      ctx.translate(x, y);
      ctx.rotate(-0.26 + edge * (lift * 0.57 + Math.sin(t * tau) * 0.52));
      const h = size * (0.44 + lift * 0.68);
      const w = h * (0.85 + 0.15 * Math.cos(t * tau * 2));
      sprite(ctx, silverLeaf, 0, 0, w, h, alpha);
      diamond(ctx, -w * 0.13, -h * 0.14, 3.5, 8);
      ctx.globalAlpha = alpha * Math.sin(t * Math.PI);
      ctx.fillStyle = "#e7fffc";
      ctx.fill();
      ctx.restore();
    });
  }

  function sandStreams(ctx, x, y, rx, ry, turn, alpha, count) {
    // Three moving fronts lead loose grains around the painted array.
    for (let i = 0; i < 3; i++) {
      const a = turn + i * tau / 3;
      const headX = x + Math.cos(a) * rx;
      const headY = y + Math.sin(a) * ry;
      const streak = ctx.createLinearGradient(
        x + Math.cos(a - 1.48) * rx, y + Math.sin(a - 1.48) * ry, headX, headY);
      streak.addColorStop(0, "#b32f1600");
      streak.addColorStop(0.74, "#ff844b9e");
      streak.addColorStop(1, "#ffc386");
      ellipse(ctx, x, y, rx, ry, a - 1.48, a);
      ctx.globalAlpha = alpha;
      ctx.lineWidth = 1.65;
      ctx.strokeStyle = streak;
      ctx.stroke();
      diamond(ctx, headX, headY, 3.2, 6.7);
      ctx.fillStyle = "#ffd495";
      ctx.fill();
    }
    for (let i = 0; i < count; i++) {
      const drift = (fraction(i * 3 + 7) + turn * 0.24) % 1;
      const a = turn + i % 3 * tau / 3 - drift * 1.79;
      const r = 1 + (fraction(i * 7 + 5) - 0.5) * (0.16 + drift * 0.62);
      const sx = x + Math.cos(a) * rx * r;
      const sy = y + Math.sin(a) * ry * r;
      const length = 1.6 + fraction(i + 8) * 5.7;
      ctx.beginPath();
      ctx.moveTo(sx, sy);
      ctx.lineTo(sx + Math.sin(a) * length, sy - Math.cos(a) * length * ry / rx);
      ctx.strokeStyle = i % 4 ? "#d5744b" : "#ffbe81";
      ctx.globalAlpha = alpha * Math.sin(drift * Math.PI);
      ctx.lineWidth = i % 5 ? 1.1 : 2.1;
      ctx.stroke();
    }
  }

  function bloodSandField(scene, board, defending = false) {
    const x = board.left + board.width / 2;
    const y = board.top + board.height * 0.5;
    const width = board.width * (defending ? 0.91 : 1.01);
    const height = Math.min(board.height * 0.89, width * 0.55);
    const bounds = { left: x - width * 0.55, top: y - height * 0.53, width: width * 1.1, height: height * 1.06 };
    play(scene, defending ? "vfx-blood-sand-defense" : "vfx-blood-sand-cast", bounds, defending ? 830 : 1170, (ctx, p) => {
      const reveal = ease(p / 0.53);
      const alpha = smooth(0, 0.18, p) * (1 - smooth(0.57, 1, p));
      const scale = defending ? 1.06 - reveal * 0.29 : 0.45 + reveal * 0.55;
      const h = height * (defending ? 0.43 + reveal * 0.57 : 0.65 + reveal * 0.35);
      horizonHaze(ctx, x, y, width * 0.49 * scale, h * 0.36, "#ad4022", alpha * 0.39);
      sprite(ctx, sandSeal, x, y, width * scale, h, alpha * 0.87);
      sandStreams(ctx, x, y, width * scale * 0.37, h * 0.3, p * 4.18, alpha, scene.low ? 26 : 80);
    });
  }

  function bloodSandCharge(scene, source, amount) {
    const size = clamp((source.width || 60) * 0.68, 43, 75);
    const count = Math.min(scene.low ? 15 : 42, 12 + amount * 6);
    play(scene, "vfx-blood-sand-charge", around([source], size * 1.68), 790, (ctx, p) => {
      const alpha = smooth(0, 0.16, p) * (1 - smooth(0.58, 1, p));
      const radius = size * (1.21 - smooth(0.02, 0.69, p) * 1.12);
      sandStreams(ctx, source.x, source.y, radius, radius * 0.61, p * 4.94,
        alpha * (1 - smooth(0.53, 0.69, p)), count);
      const surge = smooth(0.13, 0.42, p) * (1 - smooth(0.67, 1, p));
      glow(ctx, source.x, source.y, size * 0.61, "#e64e26", surge * 0.62);
      sprite(ctx, sandSeal, source.x, source.y + 2, size * 1.89, size * 0.83, surge);
    });
  }

  function bloodSandHit(scene, targets) {
    if (!targets.length) return;
    play(scene, "vfx-spell-hit vfx-blood-sand-hit", around(targets, 102), 850, (ctx, p) => {
      targets.forEach(({ x, y, width, height }, index) => {
        const q = hitPhase(scene, p, index);
        const alpha = smooth(0, 0.15, q) * (1 - smooth(0.44, 0.96, q));
        if (!alpha) return;
        const size = clamp(Math.min(width || 74, height || 74) * 0.91, 35, 80);
        const reach = size * (0.28 + ease(q) * 0.87);
        ctx.save();
        ctx.translate(x, y);
        ctx.rotate(-0.31);
        horizonHaze(ctx, 0, 0, size, size * 0.47, "#df582c", alpha * 0.84);
        tile(ctx, "地", 0, 0, reach * 1.34, alpha * 0.64, q * 0.75);
        const dust = ctx.createLinearGradient(-reach, 0, reach, 0);
        dust.addColorStop(0, "#94261600");
        dust.addColorStop(0.49, "#e1683c");
        dust.addColorStop(0.75, "#ffc079");
        dust.addColorStop(1, "#bc402200");
        ctx.fillStyle = dust;
        ctx.globalAlpha = alpha;
        ctx.beginPath();
        ctx.moveTo(-reach, reach * 0.18);
        ctx.bezierCurveTo(-reach * 0.26, -reach * 0.34, reach * 0.37, reach * 0.21, reach, -reach * 0.26);
        ctx.bezierCurveTo(reach * 0.43, reach * 0.24, -reach * 0.17, -reach * 0.11, -reach, reach * 0.18);
        ctx.fill();
        ellipse(ctx, 0, 0, reach * 0.79, reach * 0.21, q * 6, q * 6 + 4.82);
        ctx.strokeStyle = dust;
        ctx.lineWidth = 2.7;
        ctx.stroke();
        if (!scene.reduced) particles(ctx, "地", ["#d37854", "#ffc5a4", "#903428"], size * 0.81, q, scene.low ? 8 : 19);
        ctx.restore();
      });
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
      // Decouple height and speed from x so the sparks don't line up in rows.
      const phase = (fraction(i * i + 4) + p * (0.45 + fraction(i * 13 + 7) * 0.7)) % 1;
      const px = x + (fraction(i + 11) - 0.5 + wind * phase) * width;
      const py = y + (0.5 - phase) * height;
      ctx.globalAlpha = opacity * Math.sin(Math.PI * phase) * (0.35 + fraction(i + 5) * 0.65);
      ctx.fillStyle = colors[i % 4 ? 0 : 1];
      ellipse(ctx, px, py, 0.62 + fraction(i + 2), 0.9 + fraction(i + 3) * 1.65, 0, tau, wind);
      ctx.fill();
    }
  }

  function pinlight(ctx, x, y, size, colors, alpha, aspect = 1.5) {
    if (size <= 0 || alpha <= 0) return;
    glow(ctx, x, y, size * 2.6, colors[0], alpha * 0.69);
    ctx.fillStyle = colors[1];
    ctx.globalAlpha = alpha;
    diamond(ctx, x, y, size, size * aspect);
    ctx.fill();
  }

  // Taper the ends of a moving filament without a blur filter or a separate canvas.
  function filament(ctx, x, y, tx, ty, bend, colors, alpha, width) {
    const dx = tx - x, dy = ty - y;
    const length = Math.hypot(dx, dy);
    if (length < 1 || alpha <= 0) return;
    ctx.save();
    ctx.translate(x, y);
    ctx.rotate(Math.atan2(dy, dx));
    const tint = ctx.createLinearGradient(0, 0, length, 0);
    tint.addColorStop(0, colors[0] + "00");
    tint.addColorStop(0.62, colors[0]);
    tint.addColorStop(1, colors[1]);
    ctx.beginPath();
    ctx.moveTo(0, 0);
    ctx.quadraticCurveTo(length * 0.54, bend - width, length, 0);
    ctx.quadraticCurveTo(length * 0.54, bend + width, 0, 0);
    ctx.fillStyle = tint;
    ctx.globalAlpha = alpha;
    ctx.fill();
    ctx.restore();
  }

  function astrolabe(ctx, x, y, size, p, opacity, low) {
    const colors = legendaryInks.oneness;
    const converge = smooth(0.02, 0.47, p);
    const flash = Math.sin(Math.PI * smooth(0.24, 0.76, p));
    const radius = size * (0.67 - 0.23 * converge);
    const focus = y - size * 0.04;
    glow(ctx, x, focus, size * 0.71, colors[2], opacity * 0.52);
    paintArt(ctx, legendaryArt.oneness, x, y, size, size * 1.15, opacity);
    // Small lights sweep on two inclined orbits. The near half travels in
    // front of the brass bands, the far half recedes into the silver mist.
    for (const sign of [-1, 1]) {
      const angle = sign * (0.86 - converge * 0.54);
      ctx.save();
      ctx.translate(x, focus);
      ctx.rotate(angle);
      for (let i = 0; i < (low ? 2 : 4); i++) {
        const a = sign * (p * 3.2 + converge * 1.7) + i * tau / 4;
        const intensity = opacity * (0.68 + 0.3 * Math.sin(a));
        const rx = radius * (1 + 0.28 * (1 - converge));
        const ry = radius * 0.33;
        const tail = a - sign * (0.45 + 0.73 * converge);
        ellipse(ctx, 0, 0, rx, ry, Math.min(a, tail), Math.max(a, tail));
        stroke(ctx, colors, 0.72, intensity * 0.71);
        pinlight(ctx, rx * Math.cos(a), ry * Math.sin(a), size * 0.022, colors, intensity);
      }
      ctx.restore();
    }
    for (const sign of [-1, 1]) {
      filament(ctx, x + sign * size * 0.86, focus, x, focus, 0, colors, opacity * flash, size * 0.018);
    }
    pinlight(ctx, x, focus, size * (0.025 + 0.085 * flash), colors, opacity);
  }

  function clockwork(ctx, x, y, size, p, opacity, retiring) {
    const colors = legendaryInks.time;
    const r = size * 0.48;
    const direction = retiring ? -1 : 1;
    const t = p * 6;
    // The escapement only advances during the first half of each beat.
    const ticks = Math.floor(t) + ease((t % 1) * 2);
    const hand = direction * ticks * tau / 12 - tau / 4;
    const tipX = x + Math.cos(hand) * r * 0.91, tipY = y + Math.sin(hand) * r * 0.91;
    glow(ctx, x, y, r * 1.46, colors[2], opacity * 0.74);
    paintArt(ctx, legendaryArt.time, x, y, size, size, opacity * 0.92);
    for (let i = 0; i < 12; i++) {
      const a = i * tau / 12;
      const pulse = Math.max(0, Math.cos(a - hand)) ** 12;
      const px = x + Math.cos(a) * r, py = y + Math.sin(a) * r;
      pinlight(ctx, px, py, r * (0.017 + 0.026 * pulse), colors, opacity * (0.42 + 0.57 * pulse));
    }
    const sweep = hand - direction * 0.83;
    ellipse(ctx, x, y, r * 0.91, r * 0.91, Math.min(sweep, hand), Math.max(sweep, hand));
    stroke(ctx, colors, 1, opacity * 0.56);
    filament(ctx, x, y, tipX, tipY, 0, colors, opacity, r * 0.025);
    pinlight(ctx, tipX, tipY, r * 0.054, colors, opacity);
    pinlight(ctx, x, y, r * 0.07, colors, opacity);
  }

  function firePlume(ctx, x, base, width, height, phase, alpha) {
    if (height < 2 || alpha <= 0) return;
    const sway = width * 0.67 * Math.sin(phase * 19);
    const fire = ctx.createLinearGradient(x, base + height * 0.21, x, base - height);
    fire.addColorStop(0, "#ee491900");
    fire.addColorStop(0.24, "#ffdf90e8");
    fire.addColorStop(0.41, "#ff8a31ce");
    fire.addColorStop(0.78, "#e3491b96");
    fire.addColorStop(1, "#a31f0900");
    ctx.fillStyle = fire;
    ctx.globalAlpha = alpha;
    ctx.beginPath();
    ctx.moveTo(x, base + height * 0.25);
    ctx.bezierCurveTo(x - width * 2, base - height * 0.21, x + sway * 2, base - height * 0.42, x + sway, base - height);
    ctx.bezierCurveTo(x + width - sway, base - height * 0.56, x + width * 1.58, base - height * 0.19, x, base + height * 0.25);
    ctx.fill();
  }

  function infernoFront(ctx, x, y, width, height, p, power, opacity, low) {
    const colors = legendaryInks.inferno;
    const rise = smooth(0, 0.84, p);
    const line = y + height * (0.34 - rise * 0.6);
    const front = width * (0.5 + 0.61 * ease(2 * p));
    const fissure = legendaryArt.inferno;
    const span = Math.min(front, height * 1.09 * (fissure.naturalWidth / fissure.naturalHeight || 3.3));
    const maxFlame = height * clamp(0.19 + power / 170, 0.19, 0.39);
    horizonHaze(ctx, x, line, front * 0.57, height * 0.35, colors[2], opacity * 0.85);
    const count = low ? 9 : 21;
    for (let i = 0; i < count; i++) {
      const side = (i + 0.5) / count - 0.5;
      const phase = p + fraction(i * 7 + 1);
      const heat = (0.67 + 0.31 * Math.cos(phase * 23)) * smooth(0, 0.22, p - Math.abs(side) * 0.25);
      const px = x + side * span * 0.84;
      const py = line + (0.05 + Math.sin(phase * 8) * 0.052) * height;
      const flame = maxFlame * heat;
      firePlume(ctx, px, py, span * 0.014, flame, phase, opacity * 0.37);
      glow(ctx, px, py - flame * 0.5, flame * 0.68, colors[0], opacity * 0.49);
    }
    paintArt(ctx, fissure, x, line - height * 0.084, front, height * 1.09, opacity);
    driftingSparks(ctx, x, line - height * 0.13, width * 0.96, height * 0.61, p, colors, low ? 18 : 54, opacity, 0.16);
  }

  function blizzard(ctx, x, y, width, height, p, opacity, retiring, low) {
    const colors = legendaryInks.snowfield;
    const direction = retiring ? -1 : 1;
    const flow = direction * (p - 0.5);
    const wind = height * 0.11 * Math.sin(p * tau);
    paintArt(ctx, legendaryArt.snowfield, x + flow * width, y - wind, width * 1.25, height, opacity * 0.92, -0.1);
    // Three layers of spindrift accelerate on different gusts, trailing
    // brighter streaks as they reach the front of the storm.
    const count = low ? 35 : 94;
    for (let i = 0; i < count; i++) {
      const depth = i % 3;
      const q = (fraction(i + 5) + p * (0.62 + depth * 0.31)) % 1;
      const px = x + direction * width * (q - 0.5);
      const wave = Math.sin(q * tau + i) * 0.06;
      const py = y + height * (fraction(i * i + 2) - 0.54 + wave - (q - 0.5) * 0.28);
      const a = opacity * Math.sin(Math.PI * q);
      if (depth === 2) {
        filament(ctx, px - direction * 37, py + 10, px, py, wave * 100, colors, a * 0.63, 1.4);
      }
      ctx.globalAlpha = a;
      ctx.fillStyle = colors[depth % 2];
      ellipse(ctx, px, py, 1 + depth * 0.88, 0.84 + 0.28 * depth, 0, tau, -0.34);
      ctx.fill();
    }
  }

  function legendaryField(scene, kind, board, { power = 0, retiring = false } = {}) {
    if (!board) return;
    const { left, top, width, height } = board;
    const x = left + width / 2, y = top + height / 2;
    const sceneSize = Math.min(width * 0.86, height * 0.81, 332);
    const name = retiring ? `vfx-${kind}-retire` : `vfx-${kind}-cast`;
    play(scene, name, board, retiring ? 1030 : 1430, (ctx, p) => {
      const opacity = envelope(p, 0.48);
      const progress = retiring ? 1 - smooth(0.16, 0.9, p) : ease(p * 2);
      const size = sceneSize * (0.68 + progress * 0.32);
      if (kind === "inferno") infernoFront(ctx, x, y, width, height, p, power, opacity, scene.low);
      else if (kind === "snowfield") blizzard(ctx, x, y, width, height, p, opacity, retiring, scene.low);
      else if (kind === "time") clockwork(ctx, x, y, size, p, opacity, retiring);
      else astrolabe(ctx, x, y, size, p, opacity, scene.low);
    });
  }

  function skyRibbon(ctx, point, p, alpha, plain, low) {
    const colors = legendaryInks.skyward;
    const { x, y } = point;
    const span = clamp((point.height || 63) * 2.88, 88, 226);
    const fall = smooth(0, 0.39, p);
    const height = y - span * (1 - fall);
    const width = clamp((point.width || 74) * 0.29, 17, 54);
    if (!plain) {
      paintArt(ctx, legendaryArt.skyward, x, height - span * 0.4, width * 2.8, span, alpha * 0.84);
    }
    // The luminous strands interleave in front of the painted silk.
    for (let i = 0; i < (low ? 2 : 3); i++) {
      const phase = p * tau * 1.2 + i * tau / 3;
      const px = x + width * Math.sin(phase);
      const sway = width * Math.cos(phase);
      const thread = ctx.createLinearGradient(px, height - span, x, height);
      thread.addColorStop(0, colors[0] + "00");
      thread.addColorStop(0.63, colors[0]);
      thread.addColorStop(1, colors[1]);
      ctx.beginPath();
      ctx.moveTo(px, height - span);
      ctx.bezierCurveTo(x - sway, height - span * 0.56, x + sway, height - span * 0.26, x, height);
      ctx.globalAlpha = alpha * (0.48 + Math.sin(phase) * 0.28);
      ctx.lineWidth = 1.34 + Math.cos(phase) * 0.84;
      ctx.strokeStyle = thread;
      ctx.stroke();
    }
    horizonHaze(ctx, x, height, width * 1.7, width * 0.45, colors[0], alpha * 0.85);
    pinlight(ctx, x, height, width * 0.23, colors, alpha);
  }

  function areaCast(scene, kind, points, origin) {
    if (!points.length) return;
    const loneStar = kind === "lastStand";
    const focus = origin || points[Math.floor(points.length / 2)];
    const colors = legendaryInks[kind];
    const size = clamp((focus.height || 60) * 3.3, 121, 271);
    play(scene, `vfx-${kind}-cast`, around([...points, focus], 243), 1250, (ctx, frame) => {
      const p = scene.reduced ? 0.56 : frame;
      const opacity = envelope(p, 0.49);
      if (loneStar) {
        const drop = smooth(0.04, 0.29, p);
        const base = focus.y - size * (1 - drop) * 0.43;
        paintArt(ctx, legendaryArt.lastStand, focus.x, base - size * 0.33, size, size, opacity);
        pinlight(ctx, focus.x, base, size * 0.094, colors, opacity * drop, 0.43);
      }
      points.forEach((point, i) => {
        const { x, y } = point;
        if (loneStar) {
          const q = smooth(0.25, 0.55, p);
          const tx = focus.x + (x - focus.x) * q;
          const ty = focus.y + (y - focus.y) * q;
          // Rays follow the actual footprint, including truncated crosses at edges.
          filament(ctx, focus.x, focus.y, tx, ty, 0, colors, opacity, size * 0.018);
          if (tx !== focus.x || ty !== focus.y) pinlight(ctx, tx, ty, size * 0.034, colors, opacity);
        } else {
          const t = unit(p - i * 0.048);
          skyRibbon(ctx, point, t, opacity * smooth(0, 0.1, t), i !== 0, scene.low);
        }
        driftingSparks(ctx, x, y - 18, size * 0.36, size * 0.39, 1 - p, colors, scene.low ? 4 : 11, opacity);
      });
    });
  }

  function clawDrop(scene, target) {
    if (!target) return;
    const { x, y, width = 70, height = 60 } = target;
    const size = clamp(Math.min(width * 2.35, height * 3.48), 130, 305);
    const bounds = { left: x - size, right: x + size, top: y - size * 1.72, bottom: y + size * 0.35 };
    play(scene, "vfx-erebos-cast", bounds, 1160, (ctx, p) => {
      const reach = smooth(0.1, 0.36, p);
      const recoil = smooth(0.44, 0.95, p);
      const opacity = envelope(p, 0.46);
      const py = y - size * (0.41 + (1 - reach) * 0.63 + recoil * 0.34);
      const armX = x - size * ((1 - reach) * 0.41 + recoil * 0.11);
      const colors = legendaryInks.erebos;
      horizonHaze(ctx, x, y + 9, size * 0.42, size * 0.09, colors[2], opacity * reach * 0.80);
      // A distinct arcing contrail behind each advancing talon.
      for (let i = -1; i <= 1; i++) {
        const start = x + size * (0.18 * i - 0.42);
        const end = armX + size * 0.18 * i;
        filament(ctx, start, y - size * 0.92, end, py + size * 0.41, -size * 0.21, colors,
          opacity * (1 - recoil) * 0.84, size * 0.038);
      }
      paintArt(ctx, legendaryArt.erebos, armX, py, size, size * 1.19, opacity, -0.24 + reach * 0.29 - recoil * 0.16);
      driftingSparks(ctx, x, y - size * 0.05, size * 0.56, size * 0.33, p, colors, scene.low ? 10 : 31, opacity * reach);
    });
  }

  function talonMarks(ctx, size, p, alpha, cut) {
    const colors = legendaryInks.erebos;
    for (let i = -1; i <= 1; i++) {
      const t = smooth(0.04 * (i + 1), 0.34 + 0.04 * i, p);
      const x = i * size * 0.28;
      const start = x + size * 0.28;
      const tx = start - size * t * 0.63, ty = size * (t * 1.4 - 0.74);
      const bend = size * t * 0.14;
      ctx.beginPath();
      ctx.moveTo(start, -size * 0.74);
      ctx.quadraticCurveTo(x + bend, ty - size * 0.42, tx, ty);
      ctx.lineWidth = size * 0.11;
      ctx.strokeStyle = "#1e0e1c";
      ctx.globalAlpha = alpha * t;
      ctx.stroke();
      stroke(ctx, colors, size * 0.018, alpha * t * (cut ? 1 : 0.71));
      pinlight(ctx, tx, ty, size * 0.12, colors, (1 - p) * alpha);
    }
  }

  function iceSpines(ctx, size, p, alpha, count) {
    const colors = legendaryInks.snowfield;
    for (let i = 0; i < count; i++) {
      const tilt = (i / (count - 1) - 0.5) * 1.92;
      const distance = size * (0.81 + 0.54 * fraction(i * 7 + 1)) * smooth(0, 0.31 + 0.03 * i, p);
      const width = size * 0.15;
      ctx.save();
      ctx.translate(tilt * size * 0.29, size * 0.29);
      ctx.rotate(tilt * 0.79);
      const face = ctx.createLinearGradient(0, -distance, 0, width);
      face.addColorStop(0, colors[1]);
      face.addColorStop(0.23, colors[0]);
      face.addColorStop(1, colors[2] + "00");
      for (const side of [-1, 1]) {
        ctx.beginPath();
        ctx.moveTo(0, -distance);
        ctx.lineTo(side * width, -distance * (side > 0 ? 0.46 : 0.79));
        ctx.lineTo(0, width * 0.26);
        ctx.closePath();
        ctx.fillStyle = side > 0 ? colors[2] + "90" : face;
        ctx.globalAlpha = alpha * 0.81;
        ctx.fill();
        ctx.strokeStyle = colors[1];
        ctx.lineWidth = 0.79;
        ctx.stroke();
      }
      ctx.restore();
    }
  }

  const impactArt = {
    oneness: "oneness", inferno: "inferno", skyward: "skyward", lastStand: "lastStand", erebos: "erebos",
    freeze: "snowfield", burn: "inferno", weaken: "erebos", erebosUse: "erebos",
  };

  // Keep a single painting for the cast. A hit draws a cell-sized response
  // specific to the spell, with less debris per cell on a large board.
  function legendaryImpact(scene, kind, targets, { amount = 1, defended = false, origin } = {}) {
    if (!targets.length) return;
    const art = impactArt[kind];
    const colors = legendaryInks[art];
    const secondary = ["freeze", "burn", "weaken", "erebosUse"].includes(kind);
    const name = secondary ? `vfx-${kind}-effect` : `vfx-${kind}-hit vfx-legendary-hit`;
    const count = Math.ceil((scene.low ? 9 : 23) / Math.sqrt(targets.length));
    const start = origin || targets[0];
    const delays = targets.map(({ x, y }) => Math.min(0.15, Math.hypot(x - start.x, y - start.y) / 3150));
    play(scene, name, around(targets, 119), secondary ? 1070 : 830, (ctx, frame) => {
      targets.forEach(({ x, y, width = 75, height = 60 }, index) => {
        const p = scene.reduced ? 0.45 : unit((frame - delays[index]) / (1 - delays[index]));
        const alpha = envelope(p, 0.34);
        if (alpha <= 0) return;
        const r = clamp(Math.min(width, height) * 0.65, 21, 61);
        const span = r * (0.5 + ease(p) * 0.69);
        ctx.save();
        ctx.translate(x, y);
        horizonHaze(ctx, 0, r * 0.21, r * 1.59, r * 0.67, colors[2], alpha * 0.66);
        if (art === "erebos") {
          talonMarks(ctx, r, p, alpha, kind === "erebos");
        } else if (art === "inferno") {
          const small = kind === "burn";
          const size = small ? r * clamp(0.42 + amount * 0.12, 0.42, 0.88) : span;
          const foot = small ? r * 0.49 : r * 0.34;
          glow(ctx, 0, foot, size * 1.2, colors[0], alpha * (defended ? 0.38 : 0.68));
          for (let i = -2; i <= 2; i++) {
            const flame = size * (1.65 - 0.36 * Math.abs(i) + Math.sin(p * 18 + i + index) * 0.19);
            firePlume(ctx, i * size * 0.29, foot + 4 * Math.sin(i * 3 + p * tau), size * 0.19, flame, p + i * 0.12, alpha * 0.58);
          }
          tile(ctx, "火", 0, foot - size * 0.48, size * 1.9, alpha * 0.87, 0.32 * Math.sin(p * 7 + index));
        } else if (kind === "freeze") {
          iceSpines(ctx, r, p, alpha, scene.low ? 4 : 7);
        } else if (kind === "oneness") {
          for (const sign of [-1, 1]) {
            const a = p * tau + sign * 0.67;
            ellipse(ctx, 0, 0, span, span * 0.36, a, a + tau * 0.81, sign * (0.5 + p * 0.43));
            stroke(ctx, colors, 0.78, alpha * 0.59);
          }
          pinlight(ctx, 0, 0, r * 0.49 * (1 - p), colors, alpha);
        } else if (kind === "lastStand") {
          pinlight(ctx, 0, 0, span, colors, alpha, 0.13);
          pinlight(ctx, 0, 0, span * 0.12, colors, alpha, 6.5);
        } else {
          for (const sign of [-1, 1]) {
            filament(ctx, sign * span * 0.93, -span, 0, r * 0.33, sign * span * 0.75, colors, alpha, r * 0.23);
          }
          pinlight(ctx, 0, 0, r * 0.32, colors, alpha);
        }
        driftingSparks(ctx, 0, -r * 0.27, r * 2, r * 1.56, p, colors, count, alpha);
        ctx.restore();
      });
    });
  }

  function frostDragon(scene, point) {
    const { x, y, width = 85 } = point;
    const colors = legendaryInks.snowfield;
    const size = clamp(width * 2.67, 165, 300);
    play(scene, "vfx-frost-dragon", around([point], size), 1680, (ctx, p) => {
      const opacity = envelope(p, 0.62);
      const rise = smooth(0.06, 0.55, p);
      const py = y - size * (0.06 + rise * 0.35);
      ctx.save();
      ctx.translate(x, y);
      iceSpines(ctx, size * 0.26, p, opacity * (1 - rise * 0.63), scene.low ? 4 : 7);
      ctx.restore();
      glow(ctx, x, y, size * 0.4, colors[2], opacity * 0.76);
      paintArt(ctx, legendaryArt.frostDragon, x, py, size * (0.73 + rise * 0.32), size, opacity);
      for (const sign of [-1, 1]) {
        const reach = size * (0.1 + rise * 0.43);
        filament(ctx, x, y, x + reach * sign, py, sign * size * 0.38, colors, opacity * 0.8, size * 0.023);
        pinlight(ctx, x + reach * sign, py, size * 0.04, colors, opacity);
      }
      driftingSparks(ctx, x, py + size * 0.13, size, size * 0.74, p, colors, scene.low ? 17 : 36, opacity);
    });
  }

  function skyCopy(scene, donor, source) {
    if (!source) return;
    const from = donor || source;
    const dx = source.x - from.x, dy = source.y - from.y, length = Math.hypot(dx, dy);
    const angle = Math.atan2(dy, dx);
    const colors = legendaryInks.phantasm;
    play(scene, "vfx-sky-copy", around([from, source], 114), 1090, (ctx, p) => {
      const opacity = envelope(p, 0.55);
      const reach = smooth(0, 0.33, p);
      const tail = smooth(0.24, 0.86, p);
      // Draw the wind in local coordinates. Its leading edge reaches the
      // receiving skill first, then the band unwinds into that slot.
      ctx.save();
      ctx.translate(from.x, from.y);
      ctx.rotate(angle);
      const head = length * reach;
      const span = length * (reach - tail);
      const size = clamp(span * 1.2, 98, 414);
      paintArt(ctx, legendaryArt.phantasm, head - span * 0.47, 0, size, size * 0.53, opacity);
      for (let i = 0; i < (scene.low ? 3 : 5); i++) {
        const phase = p * tau * 1.15 + i * tau / 5;
        const tip = head - span * 0.12 * (1 + Math.cos(phase));
        const altitude = Math.sin(phase) * 20 * (1 - tail);
        filament(ctx, length * tail, 0, tip, altitude, 62 * Math.cos(phase), colors, opacity * 0.77, 3.4);
        pinlight(ctx, tip, altitude, 3, colors, opacity);
      }
      ctx.restore();
      const x = from.x + dx * reach, y = from.y + dy * reach;
      pinlight(ctx, x, y, 8 + tail * 9, colors, opacity);
      driftingSparks(ctx, x, y, 72, 64, p, colors, scene.low ? 8 : 19, opacity);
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
        const q = smooth(i * 0.029, 0.76 + i * 0.029, phase);
        const arc = Math.sin(Math.PI * q);
        const px = x + fan * 172 * (draw ? q : 1 - q);
        const py = y + fan * fan * 57 * spread - 38 * arc - 58 * (draw ? 1 - q : q);
        paintArt(ctx, legendaryArt.hand, px, py, 39, 65, opacity, fan * spread * 1.03);
        pinlight(ctx, px, py + 27, arc * 5, colors, opacity);
      }
      driftingSparks(ctx, x, y, 147, 92, p, colors, scene.low ? 9 : 28, opacity * 0.87);
    });
  }

  root.ArcaneSpellVFX = {
    strike, collect, summon, departure, ward, shield, restoreLife, riverBlade,
    cast, hit, dawnCast, dawnHit, mindSeaCast, mindSeaHit, mindSeaReform, primalCast, primalHit, primalGrowth, clear,
    starfallLeaf, bloodSandField, bloodSandCharge, bloodSandHit,
    legendaryField, areaCast, clawDrop, legendaryImpact, frostDragon, skyCopy, arcaneCount, skywardHand,
  };
})(window);
