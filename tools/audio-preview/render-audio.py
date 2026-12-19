"""Render the local CC0 sample edit and the review scenes to mono PCM WAV."""

from array import array
from base64 import b64decode, b64encode
import json
from math import cos, exp, log10, pi, sin, sqrt, tanh
from pathlib import Path
import os
from zipfile import ZipFile
import wave

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parent
SOURCE = ROOT / "source"
if not (SOURCE / "sources.json").exists():
    # Existing local production archive. Never write to the original directory.
    SOURCE = ROOT.parents[1] / "agent-data" / "audio-review" / "source"
if not (SOURCE / "sources.json").is_file():
    raise SystemExit("Missing source/sources.json. See tools/README.md for the optional rebuild procedure.")
OUT = ROOT / "audio"
RATE = 32000
SOURCES = json.loads((SOURCE / "sources.json").read_text(encoding="utf-8"))
RECORDINGS = {}
SOUNDS = {}
TRACKS = {}
METADATA = []

DECODE = """
async ({bytes, rate}) => {
    const encoded = Uint8Array.from(atob(bytes), char => char.charCodeAt(0));
    const context = new OfflineAudioContext(1, 1, rate);
    const audio = await context.decodeAudioData(encoded.buffer);
    const samples = new Float32Array(Math.min(audio.length, rate * 17));
    for (let channel = 0; channel < audio.numberOfChannels; channel++) {
        const values = audio.getChannelData(channel);
        for (let i = 0; i < samples.length; i++) samples[i] += values[i] / audio.numberOfChannels;
    }
    const pcm = new Uint8Array(samples.buffer);
    let binary = "";
    for (let start = 0; start < pcm.length; start += 8192) {
        binary += String.fromCharCode(...pcm.subarray(start, start + 8192));
    }
    return btoa(binary);
}
"""


def decode(page, key, content):
    decoded = page.evaluate(DECODE, {"bytes": b64encode(content).decode(), "rate": RATE})
    samples = array("f")
    samples.frombytes(b64decode(decoded))
    RECORDINGS[key] = samples
    print(f"{key:12} {len(samples) / RATE:6.2f}s")


def gain(db):
    return 10 ** (db / 20)


def shape(values, fade_in, fade_out):
    first = min(len(values), max(1, round(fade_in * RATE)))
    last = min(len(values), max(1, round(fade_out * RATE)))
    for n in range(first):
        values[n] *= sin(pi * n / (2 * first)) ** 2
    for n in range(last):
        values[-1 - n] *= sin(pi * n / (2 * last)) ** 2
    return values


def filter_band(values, low=0, high=0):
    result = values
    for frequency, highpass in ((low, True), (high, False)):
        if frequency <= 0:
            continue
        lag = exp(-2 * pi * frequency / RATE)
        memory = 0
        filtered = []
        for value in result:
            memory = lag * memory + (1 - lag) * value
            filtered.append(value - memory if highpass else memory)
        result = filtered
    return result


def cut(key, start, duration, *, speed=1, low=45, high=8200, attack=.008, tail=.06, reverse=False):
    raw = RECORDINGS[key]
    begin = round(start * RATE)
    count = min(round(duration * RATE), int((len(raw) - 1 - begin) / speed) + 1)
    if count <= 0:
        raise ValueError(f"empty cut {key} at {start}")
    result = []
    for n in range(count):
        index = begin + n * speed
        first = int(index)
        remainder = index - first
        result.append(raw[first] * (1 - remainder) + raw[min(first + 1, len(raw) - 1)] * remainder)
    if reverse:
        result.reverse()
    return shape(filter_band(result, low, high), attack, tail)


def bell(note, seconds=.45, *, brightness=.18):
    pitch = 440 * 2 ** ((note - 69) / 12)
    values = []
    for sample in range(round(seconds * RATE)):
        t = sample / RATE
        body = sin(2 * pi * pitch * t) * exp(-t * 5.4 / seconds)
        metal = sin(2 * pi * pitch * 2.01 * t) * exp(-t * 9.4 / seconds)
        overtone = sin(2 * pi * pitch * 3.74 * t) * exp(-t * 14 / seconds)
        values.append(body + brightness * (metal + .45 * overtone))
    return shape(values, .018, .11)


def normalize(values, peak=.75):
    maximum = max(map(abs, values), default=0)
    if maximum < 1e-6:
        raise ValueError("silent clip")
    return [value * peak / maximum for value in values]


def mix(*layers, duration=None):
    length = round(duration * RATE) if duration is not None else max(round(offset * RATE) + len(values) for offset, values, _ in layers)
    output = [0.] * length
    for offset, values, db in layers:
        first = round(offset * RATE)
        amplitude = gain(db)
        for index, value in enumerate(values[:max(0, length - first)]):
            output[first + index] += amplitude * value
    return output


def layer(at, values, db=0):
    return at, normalize(values, .75), db


def source_at(at, name, start, duration, db=0, **settings):
    return layer(at, cut(name, start, duration, **settings), db)


def wave_shape(values, bands=128):
    step = max(1, len(values) // bands)
    peaks = []
    for i in range(bands):
        block = values[i * step:(i + 1) * step]
        if block:
            peaks.append(.68 * max(map(abs, block)) + .32 * sqrt(sum(v * v for v in block) / len(block)))
    return [round(value, 4) for value in peaks]


def write_clip(key, name, group, summary, values, *, steps=None, loop=False):
    peak = max(map(abs, values))
    if peak > .88:
        values = normalize(values, .88)
    data = array("h", (round(value * 32767) for value in values))
    with wave.open(str(OUT / f"{key}.wav"), "wb") as handle:
        handle.setparams((1, 2, RATE, 0, "NONE", "not compressed"))
        handle.writeframes(data.tobytes())
    TRACKS[key] = values
    METADATA.append(dict(
        id=key, name=name, group=group, summary=summary, duration=round(len(values) / RATE, 4),
        wave=wave_shape(values), steps=steps or [], loop=loop,
    ))


def cue(key, name, group, summary, peak, *layers, element=None, duration=None):
    audio = normalize(mix(*layers, duration=duration), peak)
    write_clip(key, name, group, summary, audio)
    if element:
        METADATA[-1]["element"] = element


def join_cues(key, name, summary, timeline, *, ambience=None):
    layers = []
    steps = []
    for at, event, desc in timeline:
        if event != "moon-bed" or ambience is None:
            layers.append((at, TRACKS[event], 0))
        steps.append(dict(at=at, label=desc, cue=event))
    if ambience:
        at, end = ambience
        source = TRACKS["moon-bed"]
        count = round((end - at) * RATE)
        repeat = (source * (1 + count // len(source)))[:count]
        layers.append((at, shape(repeat, .38, .6), 0))
    audio = mix(*layers, duration=max(at + len(values) / RATE for at, values, _ in layers) + .18)
    write_clip(key, name, "scene", summary, audio, steps=steps)


def read_inputs(page):
    for key, record in SOURCES.items():
        if "tracks" not in record:
            decode(page, key, (SOURCE / record["file"]).read_bytes())
    for key, pack, options in (
        ("page", "rpg-audio", ("bookFlip1.ogg", "bookFlip2.ogg", "bookOpen.ogg")),
    ):
        record = SOURCES[pack]
        candidates = {Path(name).name.lower(): name for name in record["tracks"]}
        chosen = next((candidates[name.lower()] for name in options if name.lower() in candidates), None)
        if not chosen:
            raise ValueError(f"No matching member in {pack}: {', '.join(options)}")
        with ZipFile(SOURCE / record["file"]) as archive:
            decode(page, key, archive.read(chosen))
        SOUNDS[key] = dict(record, track=Path(chosen).name)


def tabletop():
    cue("shuffle", "洗牌", "table", "一叠牌落定，停在真正开局前。", .31,
        source_at(0, "shuffle", 0, .77, high=6200, tail=.12))
    cue("draw", "抽牌", "table", "纸边滑过，接一记轻触。", .22,
        source_at(0, "cut", .012, .145, -2, high=5300),
        source_at(.076, "deal", 0, .077, -11, high=6500))
    cue("discard", "弃牌", "table", "一张牌干脆落在桌角。", .28,
        source_at(0, "place", .012, .235, high=4300),
        source_at(.035, "deal", 0, .08, -12))
    cue("summon", "召唤伙伴", "table", "落牌声下方加一层短木质共鸣。", .40,
        source_at(0, "place", .01, .22, -3, high=6000),
        source_at(.044, "wood", 0, .29, -7, speed=.85, low=90, high=2200),
        layer(.07, bell(55, .31), -17))
    cue("learn", "学习技能", "table", "翻过书页，留下一点符文回响。", .33,
        source_at(0, "page", .0, .32, -3, high=6300),
        layer(.116, bell(76, .36), -9))
    cue("equip", "装备", "table", "金属扣合，末端轻响。", .37,
        source_at(0, "deal", 0, .080, -8),
        source_at(.047, "metal", 0, .29, speed=.88, low=120, high=6100, tail=.13))
    cue("consume", "消耗负载", "table", "翻牌动作后收一粒低亮度的元素声。", .27,
        source_at(0, "flip", .10, .245, -4, high=5200, tail=.07),
        layer(.105, bell(67, .23, brightness=.08), -11))
    cue("turn", "回合交接", "table", "两记暖、短的钟片。", .35,
        layer(0, bell(62, .32), -4), layer(.109, bell(69, .37), -1))


def combat():
    cue("slash", "单位挥击", "combat", "刀刃擦过剑鞘的锐边，快速带出挥动。", .47,
        source_at(0, "sword", .05, .33, speed=1.32, high=6100, tail=.074),
        source_at(.02, "wind", .98, .22, -9, speed=1.53, high=3600, attack=.04))
    cue("hit", "单位受击", "combat", "木质实体撞击，尾巴很短。", .56,
        source_at(0, "wood", .0, .38, high=3950, low=80, tail=.21),
        source_at(.02, "stone", .08, .21, -8, speed=.87, high=1700))
    cue("sorcery", "咒术施术", "combat", "施术者附近一声短促共鸣。", .36,
        source_at(0, "magic", .10, .34, -7, high=2450, tail=.17),
        layer(.08, bell(72, .32), -9))
    cue("prompt", "等待防御", "combat", "轻提醒，给选择留出空间。", .27,
        layer(0, bell(73, .23), -2), layer(.07, bell(68, .30), -3))
    cue("block", "防御成功", "combat", "一记盾击，跟着收束的金属泛音。", .61,
        source_at(0, "metal", .0, .42, high=4400, low=105, tail=.23),
        source_at(.01, "wood", .0, .20, -10, speed=.92, high=960),
        layer(.042, bell(62, .38, brightness=.34), -7))
    cue("counter", "揭示反制", "combat", "翻牌后以短而明确的断音截住攻势。", .46,
        source_at(0, "flip", .09, .22, high=5400),
        source_at(.105, "metal", .0, .23, -6, speed=1.28, high=5900, tail=.145),
        layer(.115, bell(57, .23, brightness=.1), -8))
    cue("heal", "治疗", "combat", "柔和的三个上行音，带一点金属泛音。", .42,
        layer(0, bell(65, .36, brightness=.10), -6), layer(.084, bell(69, .4, brightness=.1), -4),
        layer(.17, bell(74, .51, brightness=.10), -1),
        source_at(.10, "chime", .16, .40, -15, high=4700, tail=.2))
    cue("depart", "单位离场", "combat", "短沉碰撞，抽走高频让最后一击更清楚。", .53,
        source_at(0, "stone", .05, .43, high=1950, speed=.70, low=98, tail=.27),
        layer(.03, bell(45, .36, brightness=.05), -8))
    cue("victory", "胜利", "combat", "两次上行后落在温和的大调和弦。", .53,
        layer(0, bell(62, .52), -3), layer(.16, bell(69, .55), -4),
        layer(.315, bell(74, 1.03), -1), layer(.33, bell(66, 1.03), -5), layer(.36, bell(69, .98), -7))
    cue("defeat", "败北", "combat", "慢半拍落下的低音，尾音留空。", .41,
        layer(0, bell(62, .62, brightness=.09), -3), layer(.20, bell(57, .72), -3),
        layer(.41, bell(50, .97, brightness=.10), -2), layer(.44, bell(53, .94), -9))


def elements():
    cue("fire-cast", "火 · 起势", "element", "短促热风，燃烧纹理从微弱到清楚。", .41,
        source_at(0, "fire", .06, .34, high=4800, tail=.11, speed=1.08), element="fire")
    cue("fire-hit", "火 · 命中", "element", "一记压实的火爆，余烬很快落下。", .65,
        source_at(0, "fire", .215, .54, high=6200, tail=.29),
        source_at(.022, "wood", .0, .22, -6, speed=1.02, high=1950), element="fire")
    cue("water-cast", "水 · 起势", "element", "潮水倒卷成短吸声，去掉多余水滴。", .37,
        source_at(0, "water", .08, .30, reverse=True, high=4900, tail=.055, attack=.09), element="water")
    cue("water-hit", "水 · 命中", "element", "一记水花，液体拍击清楚可辨。", .55,
        source_at(0, "water", .015, .50, high=6300, tail=.15),
        source_at(.034, "water", .075, .33, -13, speed=.73, high=2100), element="water")
    cue("air-cast", "气 · 起势", "element", "高频风切开始掠过，末端迅速散掉。", .37,
        source_at(0, "wind", 1.02, .35, speed=1.56, low=225, high=8150, attack=.046, tail=.12), element="air")
    cue("air-hit", "气 · 命中", "element", "风压短响，叠一丝薄的雷光颗粒。", .55,
        source_at(0, "wind", 1.27, .46, speed=1.33, low=120, high=6950, tail=.2),
        source_at(.035, "electric", .16, .25, -9, high=4600, low=390, tail=.085), element="air")
    cue("earth-cast", "地 · 起势", "element", "粗粒的石面摩擦，短而低。", .42,
        source_at(0, "stone", .38, .32, speed=.79, high=2180, reverse=True, attack=.07, tail=.060), element="earth")
    cue("earth-hit", "地 · 命中", "element", "厚重石击后留细碎滚落。", .67,
        source_at(0, "stone", .013, .60, speed=.87, high=5750, low=72, tail=.23),
        source_at(.024, "wood", .0, .29, -13, speed=.69, high=1100), element="earth")
    cue("light-cast", "光 · 起势", "element", "轻而亮的钟片点亮，尾音柔和。", .41,
        source_at(0, "chime", .135, .365, high=6350, low=175, tail=.17),
        layer(.065, bell(76, .36), -12), element="light")
    cue("light-hit", "光 · 命中", "element", "明亮泛音与结实的短接触。", .60,
        source_at(0, "chime", .17, .51, speed=.79, high=6500, tail=.23),
        source_at(.018, "metal", .0, .32, -11, high=3900, tail=.17),
        layer(.05, bell(67, .51), -8), element="light")
    cue("dark-cast", "暗 · 起势", "element", "低处涌起的反向吸声。", .41,
        source_at(0, "drone", 4.5, .38, -5, low=95, high=1650, attack=.095, tail=.055),
        source_at(.042, "wind", .85, .31, -4, reverse=True, speed=.78, high=1920, attack=.1), element="dark")
    cue("dark-hit", "暗 · 命中", "element", "低沉脉冲压下去，留下短促阴影。", .57,
        source_at(0, "drone", 5.2, .60, -6, high=1900, low=110, tail=.28),
        source_at(0, "wood", .0, .43, -1, speed=.61, low=70, high=1350, tail=.29),
        layer(.04, bell(46, .53, brightness=.07), -9), element="dark")
    cue("arcane-cast", "奥术 · 起势", "element", "中频共振先聚拢成一点，再立即退开。", .41,
        source_at(0, "magic", .11, .34, high=4200, low=115, tail=.17),
        layer(.065, bell(63, .28, brightness=.3), -11), element="none")
    cue("arcane-hit", "奥术 · 命中", "element", "符文短鸣与收束的落点感。", .59,
        source_at(0, "magic", .45, .55, speed=1.06, low=125, high=5400, tail=.23),
        source_at(.034, "metal", .0, .25, -10, speed=1.09, high=4200, tail=.1),
        layer(.026, bell(58, .46), -10), element="none")


def legends():
    cue("dawn-cast", "破晓 · 升起", "legend", "风缓缓打开，钟片与无词合声抬起。", .55,
        source_at(0, "wind", .76, .59, -13, high=2700, attack=.09, tail=.17),
        source_at(.18, "choir", .048, .91, -6, high=4100, attack=.145, tail=.42),
        layer(.19, bell(62, .65), -11), layer(.37, bell(74, .78), -6),
        source_at(.27, "chime", .17, .74, -11, high=5650, tail=.31), element="light")
    cue("dawn-repeat", "破晓 · 刷新再施放", "legend", "同一主题缩短起势，适合连续施放。", .49,
        source_at(0, "choir", .23, .46, -10, high=3650, attack=.08, tail=.25),
        source_at(.028, "chime", .21, .42, -8, high=5400, tail=.22),
        layer(.11, bell(74, .47), -4), element="light")
    cue("dawn-hit", "破晓 · 光落", "legend", "落点结实，随后以宽而短的钟鸣收束。", .71,
        source_at(0, "wood", .0, .27, -6, speed=.72, high=2550, tail=.18),
        source_at(.014, "chime", .135, .82, -5, speed=.81, high=5650, tail=.40),
        layer(.031, bell(50, .68, brightness=.21), -5),
        layer(.048, bell(69, .84), -8),
        source_at(.10, "choir", .40, .65, -16, high=3800, attack=.10, tail=.35), element="light")
    cue("moon-in", "红月 · 入场", "legend", "一记低音下沉，拉出微弱的低频共鸣。", .53,
        layer(0, bell(46, .97, brightness=.08), -4),
        source_at(.035, "drone", 4.0, 1.25, -5, low=85, high=1450, attack=.22, tail=.41),
        source_at(0, "stone", .10, .46, -12, speed=.63, high=1300, tail=.27), element="dark")
    body = cut("drone", 6.2, 7.1, low=92, high=1250, attack=0, tail=0)
    overlap = round(.68 * RATE)
    bed = body[overlap:-overlap]
    for n in range(overlap):
        blend = .5 - .5 * cos(pi * n / (overlap - 1))
        bed.append(body[len(body) - overlap + n] * (1 - blend) + body[n] * blend)
    write_clip("moon-bed", "红月 · 场上持续", "legend", "低音量环境层，可开循环检查接缝。", normalize(bed, .14), loop=True)
    METADATA[-1]["element"] = "dark"
    cue("moon-out", "红月 · 淡出", "legend", "环境余音轻轻退场。", .27,
        source_at(0, "drone", 8.3, 1.30, -1, low=92, high=950, attack=.024, tail=1.1),
        layer(.03, bell(43, .89, brightness=.07), -10), element="dark")


def scenes():
    join_cues("scene-opening", "起手到回合交接", "纸牌、木面和金属的音量基准。", [
        (0, "shuffle", "洗牌"), (.95, "draw", "抽牌"), (1.64, "summon", "召唤伙伴"),
        (2.50, "learn", "学习技能"), (3.42, "equip", "装备"), (4.23, "consume", "取得负载"),
        (5.03, "turn", "回合交接"),
    ])
    join_cues("scene-defense", "火系进攻与防御", "同一段里对照被挡住与实际命中。", [
        (0, "fire-cast", "宣告火系法术"), (.49, "prompt", "等待防御"), (1.45, "block", "防御成功"),
        (2.34, "fire-cast", "第二次施法"), (2.85, "prompt", "等待防御"),
        (3.81, "fire-hit", "法术命中"), (4.79, "heal", "恢复生命"),
    ])
    join_cues("scene-finish", "最后一击与结算", "先完整听见命中，再听胜负提示。", [
        (0, "slash", "单位挥击"), (.35, "hit", "单位受击"), (1.07, "earth-cast", "宣告地系法术"),
        (2.0, "earth-hit", "最后一击"), (2.25, "depart", "人物离场"), (3.12, "victory", "胜利面板"),
    ])
    taps = [("fire", "火"), ("water", "水"), ("air", "气"), ("earth", "地"), ("light", "光"), ("dark", "暗"), ("arcane", "奥术")]
    join_cues("scene-elements", "七元素对照", "依次比较每个元素的起势和落点。", [
        entry for index, (key, label) in enumerate(taps)
        for entry in [(round(index * 1.33, 2), f"{key}-cast", f"{label}起势"),
                      (round(index * 1.33 + .47, 2), f"{key}-hit", f"{label}命中")]
    ])
    join_cues("scene-dawn", "破晓连发", "首次升起、命中与刷新后的第二次施放。", [
        (0, "dawn-cast", "破晓升起"), (1.28, "prompt", "等待防御"), (2.25, "dawn-hit", "第一记光落"),
        (3.45, "learn", "技能刷新"), (4.18, "dawn-repeat", "破晓再施放"), (5.19, "dawn-hit", "第二记光落"),
    ])
    join_cues("scene-moon", "红月下的对局", "听红月入场、交叠普通操作与环境淡出。", [
        (0, "moon-in", "红月入场"), (.9, "moon-bed", "红月持续"), (1.72, "draw", "场上抽牌"),
        (2.67, "summon", "召唤伙伴"), (3.54, "dark-cast", "暗系起势"), (4.37, "block", "防御成功"),
        (5.40, "turn", "回合交接"), (6.60, "moon-out", "红月消退"),
    ], ambience=(.9, 6.95))


def main():
    for key, entry in SOURCES.items():
        if entry.get("license") != "https://creativecommons.org/publicdomain/zero/1.0/":
            raise SystemExit(f"Unexpected source license for {key}. Review it before rendering.")
        if not (SOURCE / entry["file"]).is_file():
            raise SystemExit(f"Missing source recording: {SOURCE / entry['file']}")
    OUT.mkdir(exist_ok=True)
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(executable_path=os.environ.get("ARCANE_CHROMIUM"), headless=True)
        page = browser.new_page()
        read_inputs(page)
        browser.close()

    tabletop()
    combat()
    elements()
    legends()
    scenes()
    data = json.dumps(METADATA, ensure_ascii=False, separators=(",", ":"))
    (ROOT / "clips.js").write_text("const ArcaneAudioClips = " + data + ";\n", encoding="utf-8")
    credits = [dict(record, track=record.get("track", record["title"])) for record in SOURCES.values() if "tracks" not in record]
    credits.extend(dict(record, track=record["track"]) for record in SOUNDS.values())
    for entry in credits:
        entry.pop("tracks", None)
    (ROOT / "credits.js").write_text(
        "const ArcaneAudioCredits = " + json.dumps(credits, ensure_ascii=False, indent=2) + ";\n", encoding="utf-8")
    for track in METADATA:
        if not 0.08 <= track["duration"] <= 15:
            raise ValueError(f"unexpected duration: {track['id']}: {track['duration']}")
    print(f"Rendered {len(METADATA)} clips with {len(credits)} credited recordings")


if __name__ == "__main__":
    main()
