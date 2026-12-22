package main

import (
	"bytes"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"eraofarcane/match"
)

func TestDuelCommandValidation(t *testing.T) {
	for _, raw := range []string{"", "192.0.2.1:9090", "file:///game.html", "https://user@example.com", "http://host/game.html", "http://host?x=1", "http://host#start", "http://host:0", "http://host:88888", "http://host:"} {
		if _, err := gameOrigin(raw); err == nil {
			t.Errorf("accepted invalid game origin %q", raw)
		}
	}
	for _, args := range [][]string{
		{"-list", "-room", "xx12"},
		{"-list", "-restore", "save"},
		{"-interactive", "-restore", "save"},
		{"-interactive", "-list"},
		{"-interactive", "-turn", "1"},
		{"-interactive", "-side", "first"},
		{"-restore", "save", "-turn", "3", "-side", "third"},
		{"-restore", "save", "-turn", "0"},
		{"-restore", "save", "-turn", "1", "-room", "1234"},
	} {
		if err := run(append(args, "-base-url", "http://localhost:9090"), strings.NewReader(""), io.Discard, io.Discard); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestDuelCommandInteractive(t *testing.T) {
	saves := []match.DuelSaveInfo{
		{RoomID: "4321", ID: "other", Round: 7},
		{RoomID: "1234", ID: "new", Names: [2]string{"乙", "甲"}, First: 1, Round: 3},
		{RoomID: "1234", ID: "old", Names: [2]string{"丙", "丁"}, Round: 2, Second: true},
	}
	var b bytes.Buffer
	got, err := pickRestore(strings.NewReader("1234\r\n2\r\n2\r\n2\r\ny\r\n"), &b, saves, "")
	if err != nil || got != (selection{id: "old", round: 2, side: "second"}) {
		t.Fatalf("room selection %+v %v", got, err)
	}
	if strings.Contains(b.String(), "other") || !strings.Contains(b.String(), "1  new") || !strings.Contains(b.String(), "2  old") || !strings.Contains(b.String(), "第3回合先手") || !strings.Contains(b.String(), "第2回合后手") {
		t.Fatalf("unexpected menu %q", b.String())
	}
	b.Reset()
	got, err = pickRestore(strings.NewReader("1\n3\nfirst\nY\n"), &b, saves, "1234")
	if err != nil || got != (selection{id: "new", round: 3, side: "first"}) || !strings.Contains(b.String(), `1 先手 "甲"，2 后手 "乙"`) {
		t.Fatalf("preset room selection %+v %v %q", got, err, b.String())
	}
	for _, input := range []string{
		"123a\n", "9999\n", "1234\n0\n", "1234\n3\n", "1234\n1\n0\n", "1234\n1\n4\n",
		"1234\n1\n3\n2\ny\n", "1234\n1\n1\n3\ny\n", "1234\n1\n1\n1\nn\n",
		"", "1234\n", "1234\n1\n", "1234\n1\n1\n", "1234\n1\n1\n1\ny",
	} {
		if got, err := pickRestore(strings.NewReader(input), io.Discard, saves, ""); err == nil || got != (selection{}) {
			t.Errorf("should not submit incomplete or invalid input %q", input)
		}
	}
}

func TestDuelListMissingDirectory(t *testing.T) {
	err := run([]string{"-list", "-dir", filepath.Join(t.TempDir(), "missing")}, strings.NewReader(""), io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "-duel-dir") {
		t.Fatal("missing local directory needs an actionable error")
	}
}

func TestDuelPrivateLinks(t *testing.T) {
	origin, err := gameOrigin("http://192.0.2.1:9090/")
	if err != nil {
		t.Fatal(err)
	}
	result := match.DuelReturn{RoomID: "1234", Names: [2]string{"测试\n另起一行", "乙\x1b[2J"}, Tokens: [2]string{"private+a", "private&b"}}
	var b bytes.Buffer
	if err := printLinks(&b, origin, result, 3, true); err != nil {
		t.Fatal(err)
	}
	links := 0
	for _, line := range strings.Split(b.String(), "\n") {
		if !strings.HasPrefix(line, "http") {
			if strings.Contains(line, "private") || strings.HasPrefix(line, "另起一行") || strings.Contains(line, "\x1b") {
				t.Error("unexpected credentials or unescaped name")
			}
			continue
		}
		u, err := url.Parse(line)
		if err != nil || u.Path != "/game.html" || u.RawQuery != "room=1234" {
			t.Fatal("invalid public component")
		}
		fields, err := url.ParseQuery(u.EscapedFragment())
		if err != nil || len(fields) != 2 || fields.Get("resume") != "1" || links >= 2 || fields.Get("player_id") != result.Tokens[links] {
			t.Fatal("invalid private fragment")
		}
		links++
	}
	if links != 2 {
		t.Fatal("expected two private links")
	}
}

func TestDuelListFiltersAndReportsOrder(t *testing.T) {
	var b bytes.Buffer
	printSaves(&b, []match.DuelSaveInfo{
		{RoomID: "4321", ID: "old"},
		{RoomID: "1234", ID: "new", Names: [2]string{"乙", "甲"}, First: 1, Round: 3, Second: true},
	}, "1234", false)
	got := b.String()
	if strings.Contains(got, "old") || !strings.Contains(got, "new  1234") || !strings.Contains(got, "第3回合后手") || strings.Index(got, "甲") > strings.Index(got, "乙") {
		t.Fatalf("unexpected list %s", got)
	}
}
