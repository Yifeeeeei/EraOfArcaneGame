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
  function texture(name) {
    const image = new Image();
    image.src = new URL("../assets/vfx/" + name + ".webp", document.currentScript.src);
    return image;
  }
  const dawnSun = texture("dawn-sun");
  const seaLotus = texture("mind-sea-lotus");
  const sacredFlame = texture("primal-flame");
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
        impactShape(ctx, "火", colors, radius * 0.94, p, alpha);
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

  root.ArcaneSpellVFX = {
    cast, hit, dawnCast, dawnHit, mindSeaCast, mindSeaHit, mindSeaReform, primalCast, primalHit, primalGrowth, clear,
  };
})(window);
