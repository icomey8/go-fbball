package main

import (
	"embed"
	"encoding/base64"
	"fmt"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
)

// Slot badges are small images of each lineup slot, drawn by terminals that
// support the Kitty graphics protocol. badges/render.swift draws the PNGs.
//
// At startup the app asks the terminal whether it shows Kitty graphics. If it
// answers OK, the app sends every badge once, and the view then draws a badge
// with three placeholder characters the terminal swaps for the image. The
// placeholders are ordinary text to Bubble Tea, 3 cells wide.

//go:embed badges/*.png
var badgePNGs embed.FS

// badgeIDs is the Kitty image id of each slot's badge. The view names a badge
// by its id as a 256-color foreground, so ids stay below 256.
var badgeIDs = map[string]int{
	"PG": 201, "SG": 202, "G": 203, "SF": 204, "PF": 205,
	"F": 206, "C": 207, "UT": 208, "BE": 209, "IR": 210,
}

// kittyQuery asks the terminal to check a 1x1 test image without keeping it.
// A terminal with Kitty graphics answers with image id kittyQueryID and "OK".
// Other terminals ignore it.
const (
	kittyQueryID = 31
	kittyQuery   = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"
)

// kittyGraphicsOK reports whether msg is the terminal's OK to kittyQuery.
func kittyGraphicsOK(msg uv.KittyGraphicsEvent) bool {
	return msg.Options.ID == kittyQueryID && string(msg.Payload) == "OK"
}

// badgeTransmission is the escape codes that send every badge to the
// terminal as a virtual placement (U=1), sized to 3 cells by 1 row, with
// replies turned off (q=2). The terminal keeps the images until it exits.
// Kitty takes the base64 PNG in chunks of at most 4096 bytes, with m=1 on
// every chunk but the last.
func badgeTransmission() string {
	const chunkSize = 4096
	var b strings.Builder
	for slot, id := range badgeIDs {
		png, err := badgePNGs.ReadFile("badges/" + slot + ".png")
		if err != nil {
			panic(err) // every slot in badgeIDs has an embedded PNG
		}
		data := base64.StdEncoding.EncodeToString(png)
		for start := 0; start < len(data); start += chunkSize {
			end := min(start+chunkSize, len(data))
			more := 0
			if end < len(data) {
				more = 1
			}
			b.WriteString("\x1b_G")
			if start == 0 {
				fmt.Fprintf(&b, "a=T,U=1,f=100,t=d,i=%d,c=3,r=1,q=2,", id)
			}
			fmt.Fprintf(&b, "m=%d;%s\x1b\\", more, data[start:end])
		}
	}
	return b.String()
}

// badge draws a slot's badge as 3 placeholder cells, or returns false when
// the slot has no badge. Each cell is U+10EEEE followed by two diacritics:
// the first says row 0 of the image, the second which of its 3 columns.
func badge(slot string) (string, bool) {
	id, ok := badgeIDs[slot]
	if !ok {
		return "", false
	}
	const placeholder, row0 = "\U0010EEEE", "\u0305"
	columns := []string{"\u0305", "\u030D", "\u030E"}
	var b strings.Builder
	fmt.Fprintf(&b, "\x1b[38;5;%dm", id)
	for _, column := range columns {
		b.WriteString(placeholder + row0 + column)
	}
	b.WriteString("\x1b[39m")
	return b.String(), true
}
