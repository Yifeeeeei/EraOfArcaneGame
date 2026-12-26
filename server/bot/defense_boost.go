package bot

import "strings"

// boostExtra is the power a card adds only when it boosts the right spell. The
// view shows the power of each card on its own, without this.
func boostExtra(boost, main *card) int {
	switch boost.Number {
	case "3221003": // 激冻寒流
		if main.Category == "水" {
			return 2
		}
	case "3521102": // 神助
		if strings.Contains(main.Tag, "神秘") {
			return 2
		}
	}
	return 0
}
