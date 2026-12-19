package main

import (
	"embed"
	"encoding/base64"
	"fmt"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

//go:embed badges/*.png
var badgePNGs embed.FS

// badgeIDs is the Kitty image id of each slot's badge. The view names a badge
// by its id as a 256-color foreground, so ids stay below 256.
var badgeIDs = map[string]int{
	"PG": 201, "SG": 202, "G": 203, "SF": 204, "PF": 205,
	"F": 206, "C": 207, "UT": 208, "BE": 209, "IR": 210,
}

const kittyQueryID = 31

// kittyQuery asks the terminal to check a 1x1 test image without keeping it.
// Terminals without Kitty graphics ignore it.
var kittyQuery = ansi.KittyGraphics([]byte("AAAA"), (&kitty.Options{
	Action: kitty.Query, ID: kittyQueryID, Format: kitty.RGB, ImageWidth: 1, ImageHeight: 1,
}).Options()...)

func kittyGraphicsOK(msg uv.KittyGraphicsEvent) bool {
	return msg.Options.ID == kittyQueryID && string(msg.Payload) == "OK"
}

// Kitty takes the base64 PNG in chunks of at most kitty.MaxChunkSize bytes,
// with m=1 on every chunk but the last.
func badgeTransmission() string {
	var b strings.Builder
	for slot, id := range badgeIDs {
		png, err := badgePNGs.ReadFile("badges/" + slot + ".png")
		if err != nil {
			panic(err)
		}
		data := base64.StdEncoding.EncodeToString(png)
		for start := 0; start < len(data); start += kitty.MaxChunkSize {
			end := min(start+kitty.MaxChunkSize, len(data))
			var opts []string
			if start == 0 {
				opts = (&kitty.Options{
					Action: kitty.TransmitAndPut, VirtualPlacement: true, Format: kitty.PNG,
					ID: id, Columns: 3, Rows: 1, Quiet: 2,
				}).Options()
			}
			more := 0
			if end < len(data) {
				more = 1
			}
			b.WriteString(ansi.KittyGraphics([]byte(data[start:end]), append(opts, fmt.Sprintf("m=%d", more))...))
		}
	}
	return b.String()
}

func badge(slot string) (string, bool) {
	id, ok := badgeIDs[slot]
	if !ok {
		return "", false
	}
	var cells strings.Builder
	for column := range 3 {
		cells.WriteRune(kitty.Placeholder)
		cells.WriteRune(kitty.Diacritic(0))
		cells.WriteRune(kitty.Diacritic(column))
	}
	style := ansi.Style{}.ForegroundColor(ansi.IndexedColor(id))
	return style.String() + cells.String() + ansi.Style{}.DefaultForegroundColor().String(), true
}
