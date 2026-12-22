// Command duel-restore runs on the game host, from the server directory.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"eraofarcane/match"
)

var roomNumber = regexp.MustCompile(`^[0-9]{4}$`)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "操作失败，"+strings.Map(func(r rune) rune {
			if !unicode.IsPrint(r) {
				return ' '
			}
			return r
		}, err.Error()))
		os.Exit(1)
	}
}

func run(args []string, in io.Reader, out, errOut io.Writer) error {
	fs := flag.NewFlagSet("duel-restore", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dir := fs.String("dir", "saves/duels", "服务器的对局存档目录")
	list := fs.Bool("list", false, "列出可恢复的存档")
	interactive := fs.Bool("interactive", false, "按房间号查找对局，选择回合和先后手后确认续赛")
	room := fs.String("room", "", "按原四位房间号筛选列表")
	id := fs.String("restore", "", "选定一条完整存档 ID，创建独立的续赛房间")
	round := fs.Int("turn", 0, "界面回合数，从 1 开始")
	side := fs.String("side", "first", "恢复到该回合先手方 first 或后手方 second 的行动开始")
	base := fs.String("base-url", "", "选手可访问的游戏服务器地址，含 http:// 或 https:// 和端口")
	timeout := fs.Duration("timeout", 30*time.Second, "等待服务器回应的时间，最长 5 分钟")
	fs.Usage = func() {
		fmt.Fprintln(errOut, "在游戏服务器本机操作。两条席位链接请分别私发，切勿在直播画面中展示。")
		fmt.Fprintln(errOut, "  duel-restore -list [-room 1234]")
		fmt.Fprintln(errOut, "  duel-restore -interactive [-room 1234] -base-url http://192.168.1.2:9090")
		fmt.Fprintln(errOut, "  duel-restore -restore <存档ID> -turn 3 -side first -base-url http://192.168.1.2:9090")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	modes := 0
	for _, enabled := range []bool{*list, *interactive, *id != ""} {
		if enabled {
			modes++
		}
	}
	if fs.NArg() != 0 || modes != 1 || *dir == "" {
		fs.Usage()
		return errors.New("请在 -list、-interactive、-restore 中选择一种操作")
	}
	if !*list && (*timeout <= 0 || *timeout > 5*time.Minute) {
		return errors.New("等待时间应大于 0 且不超过 5 分钟")
	}
	var origin string
	if !*list {
		var err error
		origin, err = gameOrigin(*base)
		if err != nil {
			return err
		}
	}
	if *list || *interactive {
		var conflicting bool
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "turn" || f.Name == "side" || f.Name == "restore" {
				conflicting = true
			}
		})
		if conflicting {
			return errors.New("在列表或交互模式下，请勿同时指定 -turn、-side 或 -restore")
		}
		if *room != "" && !roomNumber.MatchString(*room) {
			return errors.New("筛选房间号应为四位数字")
		}
		saves, err := match.ListDuelSaves(*dir)
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("找不到对局存档目录 %q，请在 server 目录运行，或用 -dir 指定与服务器 -duel-dir 相同的路径", *dir)
		}
		if err != nil {
			return err
		}
		if *list {
			printSaves(out, saves, *room, false)
			return nil
		}
		pick, err := pickRestore(in, out, saves, *room)
		if err != nil {
			return err
		}
		*id, *round, *side = pick.id, pick.round, pick.side
	} else if *room != "" || len(*id) > 128 || *round < 1 || (*side != "first" && *side != "second") {
		return errors.New("恢复需要完整的存档 ID、正整数回合数及 first 或 second。-room 只用于筛选列表")
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	result, err := match.RequestDuelRestore(ctx, *dir, *id, *round, *side == "second")
	if err != nil {
		return err
	}
	return printLinks(out, origin, result, *round, *side == "second")
}

func gameOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || strings.ContainsAny(raw, "?#\\") || strings.IndexFunc(raw, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return "", errors.New("请用 -base-url 指定两位选手能访问的游戏地址，例如 http://192.168.1.2:9090，不要附加路径、参数或凭据")
	}
	if u.Port() != "" || strings.HasSuffix(u.Host, ":") {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port <= 0 || port > 65535 {
			return "", errors.New("游戏服务器端口必须在 1 到 65535 之间")
		}
	}
	return u.Scheme + "://" + u.Host, nil
}

func sideName(second bool) string {
	if second {
		return "后手"
	}
	return "先手"
}

func printSaves(w io.Writer, saves []match.DuelSaveInfo, room string, indexed bool) []match.DuelSaveInfo {
	if indexed {
		fmt.Fprint(w, "序号  ")
	}
	fmt.Fprintln(w, "存档ID  原房间  最近存档时间  最晚恢复点  先手  后手")
	var matches []match.DuelSaveInfo
	for _, s := range saves {
		if room != "" && s.RoomID != room {
			continue
		}
		if s.First < 0 || s.First > 1 {
			continue
		}
		matches = append(matches, s)
		if indexed {
			fmt.Fprintf(w, "%d  ", len(matches))
		}
		fmt.Fprintf(w, "%s  %s  %s  第%d回合%s  %q  %q\n", s.ID, s.RoomID, s.SavedAt.Local().Format(time.RFC3339), s.Round, sideName(s.Second), s.Names[s.First], s.Names[1-s.First])
	}
	if len(matches) == 0 {
		fmt.Fprintln(w, "没有符合条件的存档")
	}
	return matches
}

type selection struct {
	id    string
	round int
	side  string
}

// Bind the operator's choice to the displayed snapshot. A concurrently saved
// game with the same room number must never change what a row means.
func pickRestore(in io.Reader, out io.Writer, saves []match.DuelSaveInfo, room string) (selection, error) {
	reader := bufio.NewReader(in)
	read := func(prompt string) (string, error) {
		if _, err := fmt.Fprint(out, prompt); err != nil {
			return "", err
		}
		line, err := reader.ReadString('\n')
		if err != nil {
			return "", errors.New("输入已中断，未提交恢复指令")
		}
		return strings.TrimSpace(line), nil
	}
	var empty selection
	if room == "" {
		var err error
		room, err = read("请输入原四位房间号，留空列出全部 > ")
		if err != nil {
			return empty, err
		}
		if room != "" && !roomNumber.MatchString(room) {
			return empty, errors.New("房间号应为四位数字")
		}
	}
	rows := printSaves(out, saves, room, true)
	if len(rows) == 0 {
		return empty, errors.New("没有可恢复的对局")
	}
	input, err := read("请选择存档序号 > ")
	if err != nil {
		return empty, err
	}
	n, err := strconv.Atoi(input)
	if err != nil || n < 1 || n > len(rows) {
		return empty, errors.New("无效的存档序号")
	}
	save := rows[n-1]
	input, err = read(fmt.Sprintf("请输入回合数（1 至 %d） > ", save.Round))
	if err != nil {
		return empty, err
	}
	round, err := strconv.Atoi(input)
	if err != nil || round < 1 || round > save.Round {
		return empty, errors.New("回合数超出存档范围")
	}
	input, err = read(fmt.Sprintf("选择行动方（1 先手 %q，2 后手 %q） > ", save.Names[save.First], save.Names[1-save.First]))
	if err != nil {
		return empty, err
	}
	side := "first"
	switch strings.ToLower(input) {
	case "1", "first", "先手":
	case "2", "second", "后手":
		if round == save.Round && !save.Second {
			return empty, errors.New("该回合还未轮到后手方")
		}
		side = "second"
	default:
		return empty, errors.New("请选择 1 或 2")
	}
	input, err = read(fmt.Sprintf("将从存档 %s 第 %d 回合%s方开始续赛。请先隐藏直播画面，输入 y 确认 > ", save.ID, round, sideName(side == "second")))
	if err != nil {
		return empty, err
	}
	if !strings.EqualFold(input, "y") {
		return empty, errors.New("已取消，未提交恢复指令")
	}
	return selection{id: save.ID, round: round, side: side}, nil
}

func printLinks(w io.Writer, origin string, result match.DuelReturn, round int, second bool) error {
	if !roomNumber.MatchString(result.RoomID) || result.Tokens[0] == "" || result.Tokens[1] == "" || result.Tokens[0] == result.Tokens[1] {
		return errors.New("服务器没有返回有效的两条独立席位链接")
	}
	fmt.Fprintf(w, "续赛房间 %s · 第 %d 回合%s方开始。双方进入后继续。\n", result.RoomID, round, sideName(second))
	fmt.Fprintln(w, "以下链接可直接接管对应席位。请分别私发，勿公开或直播。")
	for i, token := range result.Tokens {
		fmt.Fprintf(w, "席位 %d · %q\n%s/game.html?room=%s#player_id=%s&resume=1\n", i+1, result.Names[i], origin, result.RoomID, url.QueryEscape(token))
	}
	return nil
}
