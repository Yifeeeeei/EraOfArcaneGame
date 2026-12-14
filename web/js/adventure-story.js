/* The lantern and the river's reflections fill the interval between
   the fall from the bridge and the return to the altar in 光辉骑士. */
(function (root) {
  "use strict";
  // Positions are percentages of the route chart, measured from its top left.
  const places = {
    shoal: {
      step: 1, x: 50, y: 90,
      story: "河里漂来一盏引路灯，柄上缠着骑士团认路用的白线。她刚把它捞起，线的另一头就有人拉了三下。",
      threat: "激冻寒流强化冰锥术时，额外增加 2 威。",
      cards: ["3221002", "3221003"],
      victory: "水里的手松开了灯柄。一只旧皮囊浮了上来，里面的牌竟然还是干的。",
    },
    bones: {
      step: 2, x: 24, y: 74,
      story: "西岸的旗帜垂进河里。她认得这面旗，前年冬天，他们用它裹着伤员，走了整整一夜。",
      threat: "白骨骑士能复生一次。每有伙伴阵亡，亡者之怒便永久增加 1 威。",
      cards: ["1621011", "3621008", "1621006"],
      victory: "她替那双握紧的手松开了旗杆。藏在旗角的铜扣掉下来，敲响了脚下的栈道。",
    },
    echo: {
      step: 2, x: 76, y: 74,
      story: "东岸的书记埋头抄写，纸上满是失踪骑士的名字。蕾曦娅念出第一个名字，整条长廊都替那人应了一声。",
      threat: "诅咒魔像入场时，使你的一道法术获得虚弱 2。你的法术每有一道带虚弱，恐吓便增加 1 威、1 攻，最多各增加 2。",
      cards: ["1621005", "3621105"],
      victory: "回声一层层散去。她把那份名单贴身收好，终于听见一个活人的喘息。",
    },
    bridge: {
      step: 3, x: 50, y: 57,
      story: "河水倒流，桥上站着她亲手送别的战友。「这次，别犹豫。」她抬起矛尖，向水中的倒影行了一礼。",
      threat: "敌方第 2 回合，归剑以 5 威、2 攻袭向中列。",
      cards: ["3621007"],
      victory: "剑落进水里，桥上的人终于笑了。他遗下的三束光，照见了三条截然不同的归途。",
    },
    frost: {
      step: 4, x: 24, y: 41,
      story: "西廊的泉水向上结成了台阶。冰里封着一根纯白的羽毛，深处传来圣兽极轻的鼻息。",
      threat: "玄冰阵以溅射施加冻结 1。西境航海图可使一道水纹法术获得穿透。",
      cards: ["3221005", "3221011", "2221108"],
      victory: "蕾曦娅把羽毛拢在手心。冰层下，几件骑士团的旧物随着泉水浮了上来。",
    },
    pillars: {
      step: 4, x: 76, y: 41,
      story: "东廊的石柱被一道剑痕拦腰切开。远处，掌旗官挥动了右臂。那是命令全军向前的手势。",
      threat: "死亡收割横扫前排。暗影箭可无视法力范围，直接指定后排目标。",
      cards: ["3621003", "3621004"],
      victory: "破损的军旗终于垂落。石缝里露出了掌旗官一路护送的行李。",
    },
    gate: {
      step: 5, x: 50, y: 25,
      story: "守门的骑士人人都有一张艾尔文的脸。她从人群里穿过去。真正的敲击声，来自门后。",
      threat: "血魔爆献祭一名前排暗影伙伴，对法力范围内的一个目标造成等同于该伙伴剩余生命的伤害。",
      cards: ["1621008", "3621010"],
      victory: "门开了。艾尔文将最后几副卷轴摊在地上。「进去之前，再数一遍你手里的牌。」",
    },
    altar: {
      step: 6, x: 50, y: 9,
      story: "「你一个人，如何对抗他们全部？」讷什把剑抛入暗河。她还没开口，背后就响起一道熟悉的声音。「还有我们！」",
      threat: "敌方第 2、4、6 回合，归剑依次以 5、7、9 威袭向中列，每剑 2 攻。",
      cards: ["3621011", "3621005"],
    },
  };
  const endings = {
    aid: {
      title: "桥上的灯",
      scene: "bridge", hint: "在艾尔文援护下取胜",
      after: "很久以后，那盏灯仍挂在骑士团的门口。每逢有人在外值夜，便有一名骑士留下，为他添足灯油。",
      story: "艾尔文把一截焦黑的灯柄放进她手里。「桥上的灯是你留的吧？我们赶到的时候，它还够亮。」",
    },
    unused: {
      title: "照见归路",
      scene: "dawn", hint: "挂灯后独力取胜",
      after: "最后一队人踏过断桥，灯油还有一小半。大家商量了很久，最后用它点燃了当晚的第一堆篝火。",
      story: "背后传来熟悉的脚步声。骑士们举着灯穿过空殿，这一次，他们用它照亮了撤离的路。",
    },
    safe: {
      title: "最后一个人",
      scene: "river", hint: "带着仍亮的灯归来",
      after: "「现在可以走了。」艾尔文说。蕾曦娅又等了一会儿，直到河里最后一圈涟漪散尽，才把灯交给他。",
      story: "她拎着灯走在队伍最后。每过去一个人，就把灯向来路伸远一点。直到最后一个人从暗处走了出来。",
    },
    spent: {
      title: "白线的另一头",
      scene: "bridge", hint: "燃尽灯油后归来",
      after: "她朝晨雾中走去，隔了一小会儿才停下脚步。腕上轻轻一紧。她没回头，只拉了三下。另一头也拉了三下。",
      story: "艾尔文认出了她掌心的白线。他把一端绕回她手腕上。「下回要是看不见路，就拉三下。」",
    },
  };
  // Reference existing game art, keeping the story independent of card rules.
  const packArt = {
    march: "1521107", heal: "3521108", pursuit: "1521011",
    dawn: "3511010", star: "1521115", pegasus: "1511003",
    cleanse: "1521106", reinforce: "1521002", tome: "3521102",
  };
  const relicArt = {
    clasp: "1521107", flask: "2521003", book: "3521007", rations: "2521001",
    mantle: "3221004", shield: "2521105", bell: "3521108", scabbard: "3521006",
  };
  const journey = {
    choiceTitle: "白线又动了",
    choiceStory: "三下。隔了一会儿，又是三下。下游有人正摸黑涉水。桥头的灯钩还空着。",
    keepTitle: "带灯上路",
    keepText: "保留一次战败后原地再战的机会。",
    aidTitle: "把灯挂在桥头",
    aidText: "放弃重试。艾尔文将循光赶到祭坛，在决战中替你拦下一次指定的归剑。",
    victory: "祭坛倾塌，珀伽索斯展开双翼，将最后一队骑士送出神殿。",
    defeat: "只剩白线在水面上打转。再度出发时，你将从浅滩重新起步。图鉴仍会留存。",
    endings,
  };
  const river = { journey, places, endings, packArt, relicArt };
  if (typeof module !== "undefined") module.exports = river;
  else root.ArcaneRiver = river;
})(typeof window === "undefined" ? globalThis : window);
