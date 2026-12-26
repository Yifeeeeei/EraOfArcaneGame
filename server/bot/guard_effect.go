package bot

// guardEffect ranks what a card does when it was the main defence and held. As
// a booster it does nothing of the kind, for the same price, so between two
// defences with the same cards the one with the effect in front is better. The
// values only settle ties: paying more for the effect did not win more.
var guardEffect = map[string]int{
	"2121109": 3, // 唤灵术卷轴 烈焰犬: two damage
	"3221102": 3, // 唤灵术 蛟龙: one damage to all in range
	"3121013": 2, // 烈焰反噬: a burn on the enemy hero, wherever it stands
	"3121101": 1, // 唤灵术 火蛇: one damage in range
	"3121102": 1, // 雄狮之守护
	"3201001": 1, // 百川归海
	"3221014": 1, // 坚冰领域
	"3221103": 1, // 水镜壁
	"3321104": 1, // 收势
	"3621014": 1, // 业障
}
