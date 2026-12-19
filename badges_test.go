package main

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"regexp"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"

	"fbball_tui/espn"
)

// kittyOK is the reply a terminal with Kitty graphics sends to kittyQuery.
var kittyOK = uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyQueryID}, Payload: []byte("OK")}

// badgeRosterModel is a model showing My Roster with a PG, a G/F, which has
// no badge, and a bench player.
func badgeRosterModel() tea.Model {
	m, _ := newTestModel().Update(result[espn.League]{done: true, val: rosterLeague()})
	m, _ = m.Update(result[[]espn.TeamRoster]{done: true, val: []espn.TeamRoster{myRoster(
		rostered(0, "Point Guy", "ACTIVE"),
		rostered(8, "Wing Guy", "ACTIVE"),
		rostered(12, "Bench Guy", "ACTIVE"),
	)}})
	return openTab(m, "My Roster")
}

func TestKittyReplyTurnsOnSlotBadges(t *testing.T) {
	text := badgeRosterModel()
	withBadges, cmd := text.Update(kittyOK)
	if cmd == nil {
		t.Fatal("Kitty answered OK but no badges were sent")
	}
	if _, ok := cmd().(tea.RawMsg); !ok {
		t.Fatalf("command sent %T, want a tea.RawMsg with the badges", cmd())
	}
	if _, again := withBadges.Update(kittyOK); again != nil {
		t.Error("a second OK sent the badges again, want them sent once")
	}

	// nameColumn is the cell where a player's name starts in his row.
	nameColumn := func(m tea.Model, name string) int {
		row := lineWith(m.View().Content, name)
		return lipgloss.Width(row[:strings.Index(row, name)])
	}
	for _, c := range []struct{ name, slot string }{{"Point Guy", "PG"}, {"Bench Guy", "BE"}} {
		if got, want := nameColumn(withBadges, c.name), nameColumn(text, c.name); got != want {
			t.Errorf("%s's name starts at cell %d with badges and %d with text, want a 3-cell badge", c.name, got, want)
		}
		row := lineWith(withBadges.View().Content, c.name)
		if !strings.Contains(row, "\U0010EEEE") || strings.Contains(ansi.Strip(row), c.slot+" ") {
			t.Errorf("%s row %q should draw a badge, not the text %s", c.slot, row, c.slot)
		}
		if !strings.Contains(ansi.Strip(lineWith(text.View().Content, c.name)), c.slot+" ") {
			t.Errorf("without Kitty, the %s row should show the text %s", c.name, c.slot)
		}
	}
	if row := ansi.Strip(lineWith(withBadges.View().Content, "Wing Guy")); !strings.Contains(row, "G/F") {
		t.Errorf("G/F has no badge, so its row %q should keep the text label", row)
	}
}

func TestOtherKittyRepliesKeepTextSlots(t *testing.T) {
	for name, reply := range map[string]uv.KittyGraphicsEvent{
		"error":    {Options: kitty.Options{ID: kittyQueryID}, Payload: []byte("ENOTSUPPORTED:no graphics")},
		"other id": {Options: kitty.Options{ID: 7}, Payload: []byte("OK")},
	} {
		m, cmd := badgeRosterModel().Update(reply)
		if cmd != nil {
			t.Errorf("%s: reply %+v sent badges, want none", name, reply)
		}
		if strings.Contains(m.View().Content, "\U0010EEEE") {
			t.Errorf("%s: view draws badges, want text slots", name)
		}
	}
}

func TestBadgeTransmissionSendsEveryBadgeAsAPNG(t *testing.T) {
	images := map[int]string{}
	id := 0
	for _, cmd := range regexp.MustCompile("\x1b_G([^;]*);([^\x1b]*)\x1b\\\\").FindAllStringSubmatch(badgeTransmission(), -1) {
		control, chunk := cmd[1], cmd[2]
		if len(chunk) > 4096 {
			t.Errorf("chunk of %d bytes, Kitty takes at most 4096", len(chunk))
		}
		if i := strings.Index(control, "i="); i >= 0 {
			if !strings.HasPrefix(control, "a=T,U=1,f=100,t=d,") || !strings.Contains(control, "c=3,r=1") {
				t.Errorf("first chunk control %q, want a 3x1 virtual placement of a PNG", control)
			}
			id, _ = strconv.Atoi(strings.Split(control[i+2:], ",")[0])
		}
		images[id] += chunk
	}
	for slot, want := range badgeIDs {
		data, err := base64.StdEncoding.DecodeString(images[want])
		if err != nil {
			t.Fatalf("%s badge (id %d): %v", slot, want, err)
		}
		if _, err := png.DecodeConfig(bytes.NewReader(data)); err != nil {
			t.Errorf("%s badge (id %d) is not a PNG: %v", slot, want, err)
		}
	}
	if len(images) != len(badgeIDs) {
		t.Errorf("sent %d images, want %d", len(images), len(badgeIDs))
	}
	t.Logf("Kitty transmission: %d bytes", len(badgeTransmission()))
}
