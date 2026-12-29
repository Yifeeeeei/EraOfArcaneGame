// Room creation, reconnection and team seating errors from server/api and server/match.
(function (i18n) {
  i18n.add("rooms", {
    debugDisabled: ["此服务器已关闭后台测试房间", "Debug rooms are disabled on this server."],
    options: ["房间设置格式不正确", "Invalid room settings."],
    unavailable: ["暂无可用房间号，请稍后重试", "No room IDs are available. Try again later."],
    taken: ["这个房间号已被使用，请换一个或留空随机分配", "This room ID is taken. Choose another or leave it blank for a random ID."],
    range: ["房间号须为 1000 至 9999 的四位数字，或留空随机分配", "Enter a four-digit room ID from 1000 to 9999 or leave it blank for a random ID."],
    updating: ["服务器正在更新，暂时无法创建房间或开始新对局。进行中的对局可以重连。", "The server is updating. You can reconnect to an ongoing match, but creating rooms and starting new matches are temporarily unavailable."],
    expired: ["原席位已过期，请返回大厅重新加入。", "Your seat has expired. Return to the lobby to rejoin."],
    noTutorial: ["教学房间不开放观战", "Tutorials do not allow spectators."],
    noAdventure: ["冒险房间不开放观战", "Adventures do not allow spectators."],
    privateTutorial: ["这是独立教学房间，请从大厅开始自己的教程", "This tutorial is private. Start your own tutorial from the lobby."],
    privateAdventure: ["请从自己的冒险地图进入", "Enter through your own adventure map."],
    occupied: ["这个席位已被占用", "This seat is taken."],
    connected: ["此席位已在另一连接打开", "This seat is already open on another connection."],
    waiting: ["等待双方选手进入续赛房间", "Waiting for both players to join the room to resume the match."],
    version: ["不支持的游戏版本", "Unsupported game version."],
    turn: ["请选择有效的回合时限", "Choose a valid turn time limit."],
    disconnect: ["请选择有效的断线时限", "Choose a valid disconnect time limit."],
    deck: ["请选择卡组", "Choose a deck."],
    aiDeck: ["请选择 AI 卡组", "Choose an AI deck."],
    unknownCard: ["卡组中含有未知卡牌 {id}", "The deck contains an unknown card, {id}."],
    pack: ["房间仅允许{allowed}，卡组中的「{name}」属于{set}，请更换卡组", "This room only allows {allowed}. Your deck contains “{name}” from {set}. Choose another deck."],
    expiredAction: ["操作时间已到，请等待结算", "Time is up. Wait for the action to resolve."],
    longAction: ["操作编号过长", "Action ID too long."],
    ready: ["当前不能变更准备状态", "You can’t change your ready status right now."],
    noSeat: ["当前连接没有有效席位", "There’s no valid seat for this connection."],
    swap: ["当前不能换座", "You can’t switch seats right now."],
    empty: ["请选择一个空席", "Choose an empty seat."],
    aiSetup: ["只能在多人对局开始前调整 AI 席位", "AI seats can only be changed before a multiplayer match starts."],
    invalid: ["无效席位", "Invalid seat."],
    aiOnly: ["只能移除 AI 玩家", "You can only remove AI players."],
    emptyAI: ["请在空席添加 AI", "Add the AI to an empty seat."],
    interrupted: ["房间 {room} 的对局已中断，双方均不判负。", "The match in room {room} was interrupted. Neither side takes a loss."],
    aiError: ["该 AI 的卡组不适用。{reason}", "This AI’s deck can’t be used. {reason}"],
    roomLoad: ["无法读取房间：{reason}", "Couldn’t load the room. {reason}"],
    cardLoad: ["卡牌数据加载失败：{reason}", "Couldn’t load card data. {reason}"],
  });
  i18n.resolve(source => {
    const loadError = /^(无法读取房间|卡牌数据加载失败)：(.+)$/.exec(source);
    if (loadError) {
      const key = loadError[1] === "无法读取房间" ? "rooms.roomLoad" : "rooms.cardLoad";
      return i18n.t(key, loadError[1] + "：{reason}", {reason:i18n.message(loadError[2])});
    }
    const interruption = /^房间 (\d+) 的对局已中断，双方均不判负。$/.exec(source);
    if (interruption) return i18n.t("rooms.interrupted", "房间 {room} 的对局已中断，双方均不判负。", {room:interruption[1]});
    const prefix = "该 AI 的卡组不适用。";
    if (source.startsWith(prefix)) {
      return i18n.t("rooms.aiError", prefix + "{reason}", {reason:i18n.message(source.slice(prefix.length))});
    }
    const id = /^卡组中含有未知卡牌 (.+)$/.exec(source);
    if (id) return i18n.t("rooms.unknownCard", "卡组中含有未知卡牌 {id}", {id:id[1]});
    const pack = /^房间仅允许(.+)，卡组中的「(.+)」属于(.+)，请更换卡组$/.exec(source);
    if (pack) return i18n.t("rooms.pack", "房间仅允许{allowed}，卡组中的「{name}」属于{set}，请更换卡组", {
      allowed:pack[1].split("、").map(value => i18n.message(value)).join(", "),
      name:i18n.cardReference(pack[2]), set:i18n.message(pack[3]),
    });
  });
})(window.ArcaneI18n);
