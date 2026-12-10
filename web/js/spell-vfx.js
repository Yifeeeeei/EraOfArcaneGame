/* Canvas recipes for spell presentation. Positions are viewport coordinates. */
(function (root) {
  "use strict";
  const palette = {
    火: ["#f57535", "#ffd395", "#b73925"],
    水: ["#58b9db", "#d4f8ff", "#317099"],
    气: ["#9edcbd", "#e8fff2", "#4b9b8c"],
    地: ["#c89a55", "#f5d7a0", "#765332"],
    光: ["#e9ba60", "#fff3cf", "#a77532"],
    暗: ["#bf7aa9", "#eed1e5", "#4c284a"],
    无: ["#a7a9d7", "#ece6fa", "#665b99"],
  };
  const tau = Math.PI * 2;
  const dawnSun = new Image();
  dawnSun.src = new URL("../assets/vfx/dawn-sun.webp", document.currentScript.src);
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

  function tick(now) {
    frame = 0;
    for (const [canvas, job] of jobs) {
      const elapsed = now - job.start;
      if (!canvas.isConnected || elapsed >= job.duration) {
        jobs.delete(canvas);
        canvas.remove();
      } else {
        job.draw?.(unit(elapsed / job.duration));
      }
    }
    if (jobs.size) frame = requestAnimationFrame(tick);
  }

  function play(scene, name, bounds, duration, paint) {
    const layer = scene.layer;
    if (!layer) return;
    const stage = layer.getBoundingClientRect();
    const left = Math.floor(Math.max(stage.left, bounds.left));
    const top = Math.floor(Math.max(stage.top, bounds.top));
    const width = Math.ceil(Math.min(stage.right, bounds.right ?? bounds.left + bounds.width) - left);
    const height = Math.ceil(Math.min(stage.bottom, bounds.bottom ?? bounds.top + bounds.height) - top);
    if (width <= 0 || height <= 0) return;

    while (jobs.size >= 12) {
      const oldest = jobs.keys().next().value;
      oldest.remove();
      jobs.delete(oldest);
    }
    const canvas = document.createElement("canvas");
    canvas.className = "spell-vfx " + name;
    canvas.setAttribute("aria-hidden", "true");
    const dpr = Math.min(scene.low ? 1 : 1.75, root.devicePixelRatio || 1);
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
    });
    if (!frame) frame = requestAnimationFrame(tick);
  }

  function clear() {
    for (const canvas of jobs.keys()) canvas.remove();
    jobs.clear();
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
    const opacity = 1 - smooth(0.40, 1, p);
    for (let i = 0; i < count; i++) {
      const a = i / count * tau + fraction(i + 2) * 0.52;
      const extent = radius * (0.55 + fraction(i + 1) * 0.76);
      const travel = element === "暗" ? 1.1 - ease(p) : ease(p);
      const x = Math.cos(a) * extent * travel;
      const y = Math.sin(a) * extent * travel * 0.65 +
        (element === "火" ? -p * radius * 0.61 : element === "地" ? p * p * radius * 0.41 : 0);
      const size = 1.4 + 2.1 * fraction(i + 4);
      ctx.fillStyle = i % 3 ? colors[0] : colors[1];
      ctx.globalAlpha = opacity * (0.55 + 0.4 * fraction(i + 7));
      if (element === "水") {
        ellipse(ctx, x, y, size * 0.66, size * 1.35, 0, tau, a);
      } else if (element === "地") {
        ctx.fillStyle = colors[i % 3 ? 2 : 0];
        ctx.globalAlpha *= 0.86;
        ctx.save();
        ctx.translate(x, y);
        polygon(ctx, 4, size * 1.7, a + p);
        ctx.restore();
      } else {
        diamond(ctx, x, y, size, size * (element === "火" ? 1.6 : 1.2));
      }
      ctx.fill();
    }
  }

  function pathWave(ctx, from, to, amplitude, offset, cycles) {
    ctx.beginPath();
    for (let i = 0; i <= 24; i++) {
      const t = i / 24;
      const y = Math.sin(t * cycles * tau + offset) * Math.sin(t * Math.PI) * amplitude;
      ctx.lineTo(from + (to - from) * t, y);
    }
  }

  function cast(scene, from, to, element, kind) {
    if (!from || !to || scene.reduced) return;
    const dx = to.x - from.x, dy = to.y - from.y;
    const length = Math.hypot(dx, dy);
    if (length < 5) return;
    const colors = palette[element] || palette.无;
    const angle = Math.atan2(dy, dx);
    play(scene, "vfx-trail vfx-" + kind, around([from, to], 64), 510, (ctx, p) => {
      const alpha = smooth(0, 0.12, p) * (1 - smooth(0.67, 1, p));
      const head = length * smooth(0.08, 0.56, p);
      const tail = head - Math.min(head, 33 + length * (element === "气" ? 0.62 : 0.43));
      ctx.translate(from.x, from.y);
      ctx.rotate(angle);
      const wide = element === "火" ? 16 : element === "水" ? 13 : 8;
      const ribbon = ctx.createLinearGradient(tail, 0, head + 1, 0);
      ribbon.addColorStop(0, colors[2] + "00");
      ribbon.addColorStop(0.68, colors[0] + "85");
      ribbon.addColorStop(1, colors[1]);
      ctx.fillStyle = ribbon;
      ctx.globalAlpha = alpha * 0.8;
      ctx.beginPath();
      ctx.moveTo(tail, 0);
      ctx.quadraticCurveTo(head - (head - tail) * 0.2, -wide, head + 7, 0);
      ctx.quadraticCurveTo(head - (head - tail) * 0.2, wide * 0.68, tail, 0);
      ctx.fill();
      if (element === "地" || element === "无") {
        ctx.beginPath();
        ctx.moveTo(tail, 0);
        ctx.lineTo(tail + (head - tail) * 0.41, -7);
        ctx.lineTo(tail + (head - tail) * 0.59, 5);
        ctx.lineTo(head, 0);
        stroke(ctx, colors, 1.5, alpha);
      } else {
        pathWave(ctx, tail, head, element === "光" ? 1.5 : wide, p * 6, 1.2);
        stroke(ctx, colors, element === "光" ? 2.3 : 1.75, alpha);
        if (element === "水" || element === "气" || element === "暗") {
          pathWave(ctx, tail, head, wide * 1.25, p * 6 + Math.PI, 1.2);
          stroke(ctx, colors, 1, alpha * 0.56);
        }
      }
      glow(ctx, head, 0, wide * 2.15, colors[0], alpha * 0.63);
      if (!scene.low) {
        for (let i = 0; i < 10; i++) {
          const x = head - (head - tail) * fraction(i + 1);
          const y = (fraction(i + 6) - 0.5) * wide * 2 * (0.6 + p);
          const size = 1.75 + i % 3;
          ctx.fillStyle = i % 2 ? colors[0] : colors[1];
          ctx.globalAlpha = alpha * (0.2 + fraction(i + 3) * 0.67);
          if (element === "水") {
            ellipse(ctx, x, y, size * 1.65, size * 0.6);
          } else if (element === "地") {
            ctx.save();
            ctx.translate(x, y);
            polygon(ctx, 4, size * 1.45, p + i, 0.81);
            ctx.restore();
          } else {
            diamond(ctx, x, y, size * (element === "气" ? 2 : 1), 1.2 + i % 2);
          }
          ctx.fill();
        }
      }
    });
  }

  function impactShape(ctx, element, colors, radius, p, alpha) {
    switch (element) {
      case "火":
        for (let i = -2; i <= 2; i++) {
          const x = i * radius * 0.27;
          const height = radius * (1.3 - Math.abs(i) * 0.22);
          ctx.beginPath();
          ctx.moveTo(x * 0.47, radius * 0.33);
          ctx.bezierCurveTo(x - radius * 0.48, -height * 0.35, x + radius * 0.35, -height * 0.56, x + radius * 0.12, -height);
          ctx.quadraticCurveTo(x + radius * 0.62, -height * 0.27, x * 0.8 + radius * 0.13, radius * 0.21);
          ctx.closePath();
          ctx.fillStyle = colors[i % 2 ? 2 : 0];
          ctx.globalAlpha = alpha * 0.48;
          ctx.fill();
          stroke(ctx, colors, 1.2, alpha * (0.72 + 0.12 * (i === 0)));
        }
        break;
      case "水":
        for (let i = 0; i < 3; i++) {
          const r = radius * (1.04 - i * 0.21);
          ellipse(ctx, 0, 4 - i * 5, r, r * 0.48);
          stroke(ctx, colors, 2.2 - i * 0.54, alpha * (1 - i * 0.19));
        }
        ellipse(ctx, 0, 0, radius * 0.63, radius * 0.65, 0.94 * Math.PI, 1.81 * Math.PI, -0.38);
        stroke(ctx, colors, 2.6, alpha * 0.84);
        break;
      case "气":
        for (let i = 0; i < 4; i++) {
          const r = radius * (1.17 - 0.13 * i);
          const start = i * 1.55 + p * 3.6;
          ellipse(ctx, 0, 0, r, r * (0.38 + i * 0.07), start, start + Math.PI * 1.12, -0.52 + i * 0.28);
          stroke(ctx, colors, i === 0 ? 2.4 : 1.24, alpha * (1 - i * 0.15));
        }
        break;
      case "地":
        for (let i = 0; i < 6; i++) {
          const a = 0.5 + i * tau / 6;
          const x = Math.cos(a) * radius, y = Math.sin(a) * radius * 0.8;
          ctx.beginPath();
          ctx.moveTo(x * 0.2, y * 0.2);
          ctx.lineTo(x * 0.49 - y * 0.18, y * 0.47 + x * 0.13);
          ctx.lineTo(x * 0.72, y * 0.66);
          ctx.lineTo(x, y);
          ctx.moveTo(x * 0.72, y * 0.66);
          ctx.lineTo(x * 0.82 + y * 0.28, y * 0.82 - x * 0.28);
          stroke(ctx, colors, 2.1, alpha * (0.7 + fraction(i + 2) * 0.3));
        }
        break;
      case "光":
        ellipse(ctx, 0, 0, radius * 0.64, radius * 0.64);
        stroke(ctx, colors, 1.05, alpha * 0.8);
        diamond(ctx, 0, 0, radius * 0.48, radius * 1.17);
        ctx.fillStyle = colors[1];
        ctx.globalAlpha = alpha * 0.78;
        ctx.fill();
        ctx.save();
        ctx.rotate(Math.PI / 2);
        diamond(ctx, 0, 0, radius * 0.14, radius * 0.92);
        stroke(ctx, colors, 1.05, alpha);
        ctx.restore();
        break;
      case "暗":
        for (let i = 0; i < 3; i++) {
          const r = radius * (1.19 - i * 0.24) * (1.04 - 0.57 * p);
          const start = p * 6 + i * 1.9;
          ellipse(ctx, 0, 0, r, r * 0.76, start, start + Math.PI * 1.52, i * 0.28);
          stroke(ctx, colors, 3.2 - i * 0.55, alpha * (0.77 - 0.12 * i));
        }
        glow(ctx, 0, 0, radius * 0.68, "#21121e", alpha * 0.84);
        break;
      default:
        for (const direction of [-1, 1]) {
          polygon(ctx, 4, radius * (direction === 1 ? 0.94 : 0.7), direction * p * 0.9, 0.83);
          stroke(ctx, colors, 1.35, alpha * 0.82);
        }
        ellipse(ctx, 0, 0, radius * 0.48, radius * 0.48);
        ctx.setLineDash([2, 5]);
        stroke(ctx, colors, 1.05, alpha);
        ctx.setLineDash([]);
        break;
    }
  }

  function burst(ctx, target, element, p, scene, count) {
    const colors = palette[element] || palette.无;
    const size = clamp(Math.min(target.width || 100, target.height || 100) * 0.55, 33, 68);
    const alpha = smooth(0, 0.15, p) * (1 - smooth(0.39, 1, p));
    ctx.save();
    ctx.translate(target.x, target.y);
    glow(ctx, 0, 0, size * (1.3 + ease(p) * 0.53), colors[0], alpha * (scene.low ? 0.27 : 0.48));
    const radius = size * (0.28 + ease(p) * 0.78);
    impactShape(ctx, element, colors, radius, p, alpha);
    if (!scene.reduced) particles(ctx, element, colors, size * 1.42, p, count);
    ctx.restore();
  }

  function hit(scene, targets, element, kind) {
    if (!targets.length) return;
    play(scene, "vfx-spell-hit vfx-" + kind, around(targets, 154), 670, (ctx, p) => {
      const count = scene.low || targets.length > 4 ? 9 : element === "地" ? 14 : 21;
      targets.forEach((target) => burst(ctx, target, element, p, scene, count));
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
        burst(ctx, target, "光", unit((p - 0.09) / 0.91), scene, scene.low || targets.length > 4 ? 8 : 18);
      });
    });
  }

  root.ArcaneSpellVFX = { cast, hit, dawnCast, dawnHit, clear };
})(window);
