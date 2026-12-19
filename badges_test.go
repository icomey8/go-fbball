package main

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

func badgeRosterModel(t *testing.T) tea.Model {
	return rosterPage(t, rosterLeague(), myRoster(
		rostered(0, "Point Guy", "ACTIVE"),
		rostered(8, "Wing Guy", "ACTIVE"),
		rostered(12, "Bench Guy", "ACTIVE"),
	))
}

var kittyOK = uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyQueryID}, Payload: []byte("OK")}

func TestKittyReplyTurnsOnSlotBadges(t *testing.T) {
	text := badgeRosterModel(t)
	withBadges, cmd := text.Update(kittyOK)
	if cmd == nil {
		t.Fatal("Kitty answered OK but no badges were sent")
	}
	if _, ok := cmd().(tea.RawMsg); !ok {
		t.Fatal("command did not send a tea.RawMsg with the badges")
	}
	if _, again := withBadges.Update(kittyOK); again != nil {
		t.Error("a second OK sent the badges again, want them sent once")
	}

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
		m, cmd := badgeRosterModel(t).Update(reply)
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
		var opts kitty.Options
		if err := opts.UnmarshalText([]byte(control)); err != nil {
			t.Fatalf("control %q: %v", control, err)
		}
		if opts.ID != 0 {
			if opts.Action != kitty.TransmitAndPut || !opts.VirtualPlacement || opts.Format != kitty.PNG || opts.Columns != 3 || opts.Rows != 1 {
				t.Errorf("first chunk options %+v, want a 3x1 virtual placement of a PNG", opts)
			}
			id = opts.ID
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
