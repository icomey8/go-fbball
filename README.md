# fbball_tui

A terminal app for an ESPN fantasy basketball league. It shows your matchup, roster, free agents, every matchup, and the standings, and it sets today's lineup from the My Roster tab.

## Keys

| Key | What it does |
| --- | --- |
| `?` | Show or hide the current page's keys in the bottom bar, which starts hidden |
| `tab`, `shift+tab` | Next or previous tab |
| `1`-`4` | Jump to a tab |
| `r` | Refresh now, at most once every 15 seconds |
| `w` | On My Matchup, hold for the week's points (or toggle, in a terminal without key release events) |
| `↑` `↓` or `k` `j` | On My Roster, move the cursor over the lineup. On Free Agents, select a player for the Player card. |
| `p`, `s` | On Free Agents, cycle the position filter and the sort |
| `enter` | On My Roster, pick up the player under the cursor, then press it again on a slot to move him there. A player in that slot swaps with him. The `Bench` label is the slot for moving a starter to the bench. |
| `esc` | On My Roster, put a picked-up player back. Anywhere else, quit. |
| `q`, `ctrl+c` | Quit |
