package bot

// Adapted from yutation/ArcaneCoach-open at 4c420d04, advisor/plans/*.json
// and _overlay/bot/zz_generic.go (planBonus). MIT license in coach/LICENSE.
// Only shared cards have offsets. Use the first column for our first three
// turns and the second thereafter. Never add legal actions from a foreign deck.
var coachPriorities = map[string]map[string][2]int{
	DreamWaterProfileID: { // shield.json · 沃尔波特防守水
		"1211001": {-45, 17},  // 人鱼 菲尔
		"1211102": {9, 0},     // 花海梦鲸
		"1211103": {51, 14},   // 海上巾帼 珊瑚 雯迪
		"1221001": {8, 24},    // 海豚伙伴
		"1221007": {9, -45},   // 冰原狼
		"1221010": {-25, -58}, // 护壁者
		"1221011": {72, -24},  // 凛冬城术士
		"1221012": {9, -12},   // 龙王子裔
		"1221014": {8, 14},    // 北海飞鱼
		"2211001": {15, -66},  // 人鱼之泪
		"2221001": {7, -9},    // 冰霜之心
		"2221007": {-51, -37}, // 凝霜手镯
		"3201001": {17, 14},   // 百川归海
		"3221002": {16, 13},   // 冰锥术
		"3221003": {10, 38},   // 激冻寒流
		"3221008": {-52, 31},  // 冰封消解
		"3221102": {9, 16},    // 唤灵术 蛟龙
		"3221103": {15, 12},   // 水镜壁
		"3221109": {10, 15},   // 波纹斩
	},
	RedMoonProfileID: { // moon.json · 红月自伤暗
		"1021014": {-27, -63}, // 急不可耐的小师弟
		"1601101": {-23, 15},  // 血影之躯
		"1611101": {-19, -35}, // 红月魔巫 瑟薇安娜
		"1611102": {24, 10},   // 蔷薇花园的血荆棘
		"1611103": {87, -8},   // 鲜血贵公子 罗伯特 黑松
		"1621001": {3, 41},    // 冥界信鸽
		"1621002": {7, 20},    // 元素躯壳
		"1621003": {-65, -25}, // 恐惧魔
		"1621008": {1, -34},   // 南境奴隶
		"1621009": {14, 20},   // 唤魔邪术士
		"1621011": {-16, 5},   // 白骨骑士
		"1621012": {35, -24},  // 灵魂祭司
		"1621101": {38, 28},   // 苦痛之魂
		"1621108": {-7, 40},   // 恶魔之子
		"1621109": {-46, 15},  // 猩红之翼
		"1621111": {-40, 40},  // 红月先知
		"1621113": {41, 18},   // 谧语精灵祭司
		"2611002": {-2, -59},  // 与恶魔的契约书
		"2621012": {-54, -36}, // 暗影披风
		"2621101": {13, 10},   // 黑松木魔杖
		"2621105": {-31, -29}, // 红月吊坠
		"3021004": {47, 42},   // 刻印
		"3611101": {3, -51},   // 红月
		"3621002": {-44, -57}, // 噬血
		"3621003": {25, 18},   // 死亡收割
		"3621007": {9, 53},    // 安迪斯的惩罚
		"3621013": {68, 16},   // 亡灵护壁
		"3621101": {-25, -38}, // 歃血
		"3621104": {6, 62},    // 血蔷薇咒印
		"3621106": {-2, 16},   // 红月吞噬
		"3621107": {12, -9},   // 意志侵蚀
	},
}

// This is a preference among existing candidates. Keep the tactical overrides
// for forced plays, immediate wins and rescues ahead of normal development.
func (p *Policy) applyCoachPriority(s state, m *intent) {
	if s.Adventure.Node != "" || p.encounter != "" || m.move.Action == "consume" || m.score >= 1000 || m.score <= 0 {
		return
	}
	id := text(m.move.Data["instance_id"])
	if id == "" {
		return
	}
	stage := 0
	if ownTurn(s) > 3 {
		stage = 1
	}
	for _, list := range [][]*card{s.You.Hand, s.You.Pool, s.You.Skills, s.You.Equipment} {
		for _, c := range list {
			if c != nil && c.ID == id {
				m.score += coachPriorities[p.profile][c.Number][stage]
				return
			}
		}
	}
}
