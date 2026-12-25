// Command fbball_tui is a terminal app for an ESPN fantasy basketball
// league: it shows the league, and it sets the user's lineup for today.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"fbball_tui/espn"
)

func main() {
	season := flag.Int("season", 2027, "season id: the year the NBA season ends")
	flag.Parse()

	creds, err := espn.LoadCredentials()
	if err != nil {
		log.Fatal(err)
	}
	m := model{client: espn.NewClient(creds, *season), snapshotPath: snapshotPath(creds.LeagueID, *season)}
	if s, ok := loadSnapshot(m.snapshotPath, time.Now()); ok {
		m = m.seed(s)
	}
	if _, err := tea.NewProgram(m).Run(); err != nil {
		log.Fatal(err)
	}
}

// result is one dataset. asOf is when val was fetched; zero means no value
// yet. err is the latest fetch's error; any val is from before it.
type result[T any] struct {
	val  T
	asOf time.Time
	err  error
}

// fetched is the message a fetch sends back to Update. at is when its
// request started.
type fetched[T any] struct {
	val T
	err error
	at  time.Time
}

// apply is the one merge rule: success replaces the value, failure keeps
// it, and a request that started before the value held is dropped, so a
// slow fetch can't undo a newer one, such as the refetch after a lineup move.
func apply[T any](r result[T], f fetched[T]) result[T] {
	if f.at.Before(r.asOf) {
		return r
	}
	if f.err != nil {
		r.err = f.err
		return r
	}
	return result[T]{val: f.val, asOf: f.at}
}

// land merges a fetch into its dataset and settles the round.
func land[T any](m *model, r *result[T], f fetched[T]) (tea.Model, tea.Cmd) {
	*r = apply(*r, f)
	m.pending--
	return *m, m.settle()
}

func fetch[T any](get func(context.Context) (T, error)) tea.Cmd {
	return func() tea.Msg {
		at := time.Now()
		val, err := get(context.Background())
		return fetched[T]{val: val, err: err, at: at}
	}
}

type model struct {
	client     *espn.Client
	activeTab  int
	league     result[espn.League]
	matchups   result[[]espn.Matchup]
	rosters    result[[]espn.TeamRoster]
	freeAgents result[[]espn.PoolPlayer]
	games      result[[]espn.Game]
	schedule   result[espn.ProSchedule]
	// onCourt is whether each player in a live game of my matchup is on
	// the floor, keyed by player id.
	onCourt result[map[int]bool]
	// day is the day My Matchup shows, and 0 is today, so the page follows
	// the league to the next day. days holds the other days fetched so far.
	day  int
	days map[int]result[dayScores]
	// pending counts the current round's fetches still running, lastFull
	// is when the latest full round began, and tick numbers the one tick
	// that may start the next round.
	pending  int
	lastFull time.Time
	tick     int
	// frame is the live indicator's frame; animating is whether its
	// frames are running.
	frame     int
	animating bool
	// savedAt is when the snapshot the app started from was saved.
	savedAt      time.Time
	snapshotPath string
	showWeek     bool
	keyReleases  bool
	badges       bool
	edit         lineupEdit
	fa           faView
	// waitNote is whether the status line counts down to when r refreshes
	// again, and waitN numbers the one tick that may redraw it.
	waitNote bool
	waitN    int
}

// tab is one page of the app. view draws the page body below the tab bar.
// keys and hints are nil unless the page has keys of its own: keys sees
// each key press first and reports whether it handled it, and hints lists
// the page's keys for the footer.
type tab struct {
	title string
	view  func(m model) string
	keys  func(m model, key string) (next model, cmd tea.Cmd, handled bool)
	hints func(m model) []keyHint
}

// tabs lists every page in tab bar order. Adding a page means adding a row.
var tabs = []tab{
	{title: "My Matchup", view: viewMyMatchup, keys: matchupKeys, hints: matchupHints},
	{title: "My Roster", view: viewRoster, keys: rosterKeys, hints: rosterHints},
	{title: "Free Agents", view: viewFreeAgents, keys: freeAgentKeys, hints: freeAgentHints},
	{title: "League", view: viewLeague},
}

type keyHint struct{ key, desc string }

var keyHints = []keyHint{{"tab", "next"}, {"1-" + strconv.Itoa(len(tabs)), "jump"}, {"r", "refresh"}, {"q", "quit"}}

// Init's tick starts the first round, which is full because none has run.
func (m model) Init() tea.Cmd {
	return tea.Batch(tea.Raw(kittyQuery), func() tea.Msg { return tickMsg{m.tick} })
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tickMsg:
		return m.onTick(msg)
	case frameMsg:
		return m.onFrame()
	case waitMsg:
		return m.onWait(msg)
	case fetched[espn.League]:
		m.league = apply(m.league, msg)
		m.pending--
		if msg.err == nil {
			league := msg.val
			m.pending += 3
			// Refetch the day My Matchup shows, or go back to today if the
			// league has moved on to that day or to a new matchup.
			shownDay := m.showDay(m.shownDay())
			return m, tea.Batch(append(m.fetchToday(league),
				shownDay,
				fetch(func(ctx context.Context) ([]espn.PoolPlayer, error) {
					return m.client.FreeAgents(ctx, league.ScoringPeriodID, freeAgentLimit)
				}),
			)...)
		}
		return m, m.settle()
	case fetched[[]espn.Matchup]:
		// The scoreboard may have landed before the first matchup did, when
		// it was not yet known which of its games to look up.
		first := m.matchups.asOf.IsZero()
		m.matchups = apply(m.matchups, msg)
		var onCourt tea.Cmd
		if first && msg.err == nil {
			onCourt = m.fetchOnCourt(m.games.val)
		}
		m.pending--
		settled := m.settle()
		return m, tea.Batch(onCourt, settled)
	case fetched[[]espn.TeamRoster]:
		return land(&m, &m.rosters, msg)
	case fetched[[]espn.PoolPlayer]:
		selected, ok := m.selectedFreeAgent()
		next, cmd := land(&m, &m.freeAgents, msg)
		m = next.(model)
		if ok {
			m.fa = m.fa.follow(selected.pool.ID, m.freeAgentRows())
		}
		return m, cmd
	case fetched[[]espn.Game]:
		var onCourt tea.Cmd
		if msg.err == nil {
			onCourt = m.fetchOnCourt(msg.val)
		}
		next, cmd := land(&m, &m.games, msg)
		m = next.(model)
		return m, tea.Batch(cmd, onCourt, m.animate())
	case fetched[espn.ProSchedule]:
		return land(&m, &m.schedule, msg)
	case fetched[map[int]bool]:
		return land(&m, &m.onCourt, msg)
	case fetched[dayScores]:
		if m.days == nil {
			m.days = map[int]result[dayScores]{}
		}
		day := m.days[msg.val.day]
		next, cmd := land(&m, &day, msg)
		m.days[msg.val.day] = day
		return next, cmd
	case moved:
		return m.onMoved(msg)
	case uv.KittyGraphicsEvent:
		if kittyGraphicsOK(msg) && !m.badges {
			m.badges = true
			return m, tea.Raw(badgeTransmission())
		}
	case tea.KeyboardEnhancementsMsg:
		m.keyReleases = msg.SupportsEventTypes()
	case tea.KeyReleaseMsg:
		if msg.String() == "w" {
			m.showWeek = false
		}
	case tea.KeyPressMsg:
		m.edit.err = ""
		m.waitNote = false
		if keys := tabs[m.activeTab].keys; keys != nil {
			if next, cmd, handled := keys(m, msg.String()); handled {
				return next, cmd
			}
		}
		switch key := msg.String(); key {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case "r":
			// A round in flight is already fetching; its end schedules the next.
			if m.pending > 0 {
				break
			}
			if time.Since(m.lastFull) < manualGap {
				return m.showWait()
			}
			return m.refresh(scopeFull)
		case "tab":
			m = m.openTab((m.activeTab + 1) % len(tabs))
		case "shift+tab":
			m = m.openTab((m.activeTab - 1 + len(tabs)) % len(tabs))
		case "w":
			// Held keys repeat their press, so with release events the
			// press only sets showWeek and the release clears it.
			if m.keyReleases {
				m.showWeek = true
			} else {
				m.showWeek = !m.showWeek
			}
		default:
			// "1" jumps to the first tab, "2" to the second, and so on.
			if n, err := strconv.Atoi(key); err == nil && n >= 1 && n <= len(tabs) {
				m = m.openTab(n - 1)
			}
		}
	}
	return m, nil
}

// openTab switches to tab i. Leaving My Roster puts back a held player.
func (m model) openTab(i int) model {
	m.activeTab = i
	if m.edit.step == holding {
		m.edit.step = browsing
	}
	return m
}

var (
	orange = lipgloss.Color("#F5873B")
	dim    = lipgloss.Color("#6C7086")

	activeTabStyle = lipgloss.NewStyle().Background(orange).Foreground(lipgloss.Color("#1E1E2E")).Bold(true)
	tabNumberStyle = dimChip.Foreground(lipgloss.Color("#45475A"))
	tabTitleStyle  = dimChip
	leagueChip     = lipgloss.NewStyle().Background(lipgloss.Color("#313244")).Foreground(lipgloss.Color("#E6E6E6"))
	keyChip        = lipgloss.NewStyle().Background(lipgloss.Color("#313244")).Foreground(orange).Bold(true)
	dimChip        = lipgloss.NewStyle().Background(lipgloss.Color("#232634")).Foreground(dim)
)

// The app is screenWidth cells wide: a side margin on each side and the
// content between them. appWidth is the content's width, which the widest
// page, the My Roster box, fills.
const (
	screenWidth = 120
	sideMargin  = "  "
	appWidth    = screenWidth - 2*len(sideMargin)
)

func (m model) View() tea.View {
	pills := make([]string, len(tabs))
	for i, t := range tabs {
		n := strconv.Itoa(i + 1)
		if i == m.activeTab {
			pills[i] = activeTabStyle.Render("  " + n + "  " + t.title + "  ")
		} else {
			pills[i] = tabNumberStyle.Render("  "+n) + tabTitleStyle.Render("  "+t.title+"  ")
		}
	}
	header := strings.Join(pills, "")
	if !m.league.asOf.IsZero() {
		l := m.league.val
		right := leagueChip.Render(" "+l.Settings.Name+" ") +
			dimChip.Render(fmt.Sprintf(" Week %d · Day %d ", l.Status.CurrentMatchupPeriod, l.ScoringPeriodID))
		if gap := appWidth - lipgloss.Width(header) - lipgloss.Width(right); gap >= 1 {
			header += strings.Repeat(" ", gap) + right
		}
	}
	hints := keyHints
	if pageHints := tabs[m.activeTab].hints; pageHints != nil {
		hints = append(pageHints(m), keyHints...)
	}
	chips := make([]string, len(hints))
	for i, h := range hints {
		chips[i] = keyChip.Render(" "+h.key+" ") + dimChip.Render(" "+h.desc+" ")
	}
	footer := strings.Join(chips, " ")
	if live := m.liveIndicator(time.Now()); live != "" {
		if gap := appWidth - lipgloss.Width(footer) - lipgloss.Width(live); gap >= 1 {
			footer += strings.Repeat(" ", gap) + live
		}
	}
	// A blank line above the tab bar and one between it and the status line.
	content := "\n" + header + "\n\n" + m.statusLine(time.Now()) + "\n" + tabs[m.activeTab].view(m) + "\n" + footer
	lines := strings.Split(content, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = sideMargin + l
		}
	}
	// No newline after the footer: it would take one more row, and the
	// tallest pages fill a 30-row terminal exactly.
	v := tea.NewView(strings.Join(lines, "\n"))
	v.KeyboardEnhancements.ReportEventTypes = true
	return v
}

// render shows a loading line until r has a value or an error, the error
// if the fetch failed with no earlier value, and otherwise f applied to the
// value. what names the data, as in "Loading standings...".
func render[T any](r result[T], what string, f func(T) string) string {
	switch {
	case r.asOf.IsZero() && r.err == nil:
		return fmt.Sprintf("Loading %s...\n", what)
	case r.asOf.IsZero():
		return fmt.Sprintf("Could not load %s:\n%v\n", what, r.err)
	}
	return f(r.val)
}
