// Command fbball_tui is a terminal viewer for an ESPN fantasy basketball league.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strconv"
	"strings"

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
	m := model{client: espn.NewClient(creds, *season)}
	if _, err := tea.NewProgram(m).Run(); err != nil {
		log.Fatal(err)
	}
}

// result is one dataset fetched from ESPN. The zero value means the fetch
// is still running. Once it finishes, done is true and either val or err
// is set. A fetch also sends its result back to Update as a message.
type result[T any] struct {
	val  T
	err  error
	done bool
}

type model struct {
	client      *espn.Client
	activeTab   int
	league      result[espn.League]
	matchups    result[[]espn.Matchup]
	rosters     result[[]espn.TeamRoster]
	freeAgents  result[[]espn.PoolPlayer]
	activity    result[[]espn.Activity]
	players     result[map[int]string]
	showWeek    bool
	keyReleases bool
	badges      bool
}

// tab is one page of the app. view draws the page body below the tab bar.
type tab struct {
	title string
	view  func(m model) string
}

// tabs lists every page in tab bar order. Adding a page means adding a row.
var tabs = []tab{
	{"My Matchup", viewMyMatchup},
	{"My Roster", viewRoster},
	{"Free Agents", viewFreeAgents},
	{"Matchups", viewMatchups},
	{"Standings", viewStandings},
}

type keyHint struct{ key, desc string }

var keyHints = []keyHint{{"tab", "next"}, {"1-" + strconv.Itoa(len(tabs)), "jump"}, {"q", "quit"}}

func (m model) Init() tea.Cmd {
	return tea.Batch(
		tea.Raw(kittyQuery),
		func() tea.Msg {
			league, err := m.client.League(context.Background())
			return result[espn.League]{val: league, err: err, done: true}
		},
		func() tea.Msg {
			players, err := m.client.Players(context.Background())
			return result[map[int]string]{val: players, err: err, done: true}
		},
	)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case result[espn.League]:
		m.league = msg
		if msg.err == nil {
			league := msg.val
			return m, tea.Batch(
				func() tea.Msg {
					matchups, err := m.client.BoxScores(context.Background(), league.Status.CurrentMatchupPeriod, league.ScoringPeriodID)
					return result[[]espn.Matchup]{val: matchups, err: err, done: true}
				},
				func() tea.Msg {
					rosters, err := m.client.Rosters(context.Background(), league.ScoringPeriodID)
					return result[[]espn.TeamRoster]{val: rosters, err: err, done: true}
				},
				func() tea.Msg {
					players, err := m.client.FreeAgents(context.Background(), league.ScoringPeriodID, freeAgentRows)
					return result[[]espn.PoolPlayer]{val: players, err: err, done: true}
				},
				func() tea.Msg {
					// Every activity has at least one leg, so this many fill the section.
					activity, err := m.client.RecentActivity(context.Background(), activityRows)
					return result[[]espn.Activity]{val: activity, err: err, done: true}
				},
			)
		}
	case result[[]espn.Matchup]:
		m.matchups = msg
	case result[[]espn.TeamRoster]:
		m.rosters = msg
	case result[[]espn.PoolPlayer]:
		m.freeAgents = msg
	case result[[]espn.Activity]:
		m.activity = msg
	case result[map[int]string]:
		m.players = msg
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
		switch key := msg.String(); key {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case "tab":
			m.activeTab = (m.activeTab + 1) % len(tabs)
		case "shift+tab":
			m.activeTab = (m.activeTab - 1 + len(tabs)) % len(tabs)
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
				m.activeTab = n - 1
			}
		}
	}
	return m, nil
}

var (
	orange = lipgloss.Color("#F5873B")
	dim    = lipgloss.Color("#6C7086")

	activeTabStyle = lipgloss.NewStyle().Background(orange).Foreground(lipgloss.Color("#1E1E2E")).Bold(true)
	tabNumberStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#45475A"))
	tabTitleStyle  = lipgloss.NewStyle().Foreground(dim)
	leagueChip     = lipgloss.NewStyle().Background(lipgloss.Color("#313244")).Foreground(lipgloss.Color("#E6E6E6"))
	keyChip        = lipgloss.NewStyle().Background(lipgloss.Color("#313244")).Foreground(orange).Bold(true)
	dimChip        = lipgloss.NewStyle().Background(lipgloss.Color("#232634")).Foreground(dim)
)

// appWidth is the width of the widest page, the My Roster box.
const appWidth = 120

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
	if m.league.done && m.league.err == nil {
		l := m.league.val
		right := leagueChip.Render(" "+l.Settings.Name+" ") +
			dimChip.Render(fmt.Sprintf(" Week %d · Day %d ", l.Status.CurrentMatchupPeriod, l.ScoringPeriodID))
		if gap := appWidth - lipgloss.Width(header) - lipgloss.Width(right); gap >= 1 {
			header += strings.Repeat(" ", gap) + right
		}
	}
	chips := make([]string, len(keyHints))
	for i, h := range keyHints {
		chips[i] = keyChip.Render(" "+h.key+" ") + dimChip.Render(" "+h.desc+" ")
	}
	footer := strings.Join(chips, " ")
	v := tea.NewView(header + "\n\n" + tabs[m.activeTab].view(m) + "\n" + footer + "\n")
	v.KeyboardEnhancements.ReportEventTypes = true
	return v
}

// render shows a loading line until r is done, then the error if the fetch
// failed, and otherwise f applied to the data. what names the data, as in
// "Loading standings...".
func render[T any](r result[T], what string, f func(T) string) string {
	switch {
	case !r.done:
		return fmt.Sprintf("Loading %s...\n", what)
	case r.err != nil:
		return fmt.Sprintf("Could not load %s:\n%v\n", what, r.err)
	}
	return f(r.val)
}
