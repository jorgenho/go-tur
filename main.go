package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/jorgenho/go-tur/internal/enturapi"
)

const listHeight = 14

var (
	titleStyle        = lipgloss.NewStyle().MarginLeft(2)
	itemStyle         = lipgloss.NewStyle().PaddingLeft(4)
	selectedItemStyle = lipgloss.NewStyle().PaddingLeft(2).Foreground(lipgloss.Color("170"))
	paginationStyle   = list.DefaultStyles().PaginationStyle.PaddingLeft(4)
	helpStyle         = list.DefaultStyles().HelpStyle.PaddingLeft(4).PaddingBottom(1)
	quitTextStyle     = lipgloss.NewStyle().Margin(1, 0, 2, 4)

	baseStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color("240"))
)

// Map of stop names to their Entur quay IDs
var stopToQuayID = map[string]string{
	"Hesthagen":               "NSR:Quay:102719",
	"Nordslettvegen snuplass": "NSR:Quay:74180",
	"Nordslettvegen":          "NSR:Quay:74172",
}

type item string

func (i item) FilterValue() string { return "" }

type itemDelegate struct{}

func (d itemDelegate) Height() int                             { return 1 }
func (d itemDelegate) Spacing() int                            { return 0 }
func (d itemDelegate) Update(_ tea.Msg, _ *list.Model) tea.Cmd { return nil }
func (d itemDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	i, ok := listItem.(item)
	if !ok {
		return
	}

	str := fmt.Sprintf("%d. %s", index+1, i)

	fn := itemStyle.Render
	if index == m.Index() {
		fn = func(s ...string) string {
			return selectedItemStyle.Render("> " + strings.Join(s, " "))
		}
	}

	fmt.Fprint(w, fn(str))
}

// Custom message types
type departuresMsg struct {
	departures enturapi.Departures
	err        error
}

type tickMsg time.Time

type viewState int

const (
	viewList viewState = iota
	viewTable
	viewLoading
)

type model struct {
	list          list.Model
	table         table.Model
	choice        string
	quitting      bool
	state         viewState
	apiClient     enturapi.Client
	departures    enturapi.Departures
	err           error
	windowWidth   int
	windowHeight  int
	lastUpdated   time.Time
	currentQuayID string
}

func (m model) Init() tea.Cmd {
	return nil
}

// updateTableColumns calculates responsive column widths based on window size
func (m *model) updateTableColumns() {
	if m.windowWidth == 0 {
		return
	}

	// Account for borders and padding (left border + right border + spacing between columns)
	// The table adds borders, so we need to account for that
	availableWidth := m.windowWidth - 6 // Account for border and padding

	// Fixed widths for smaller columns
	lineWidth := 8
	departureWidth := 12
	delayWidth := 12

	// Calculate remaining width for destination (the variable column)
	fixedWidth := lineWidth + departureWidth + delayWidth
	destinationWidth := availableWidth - fixedWidth

	// Ensure minimum width for destination column
	if destinationWidth < 20 {
		destinationWidth = 20
	}

	columns := []table.Column{
		{Title: "Line", Width: lineWidth},
		{Title: "Destination", Width: destinationWidth},
		{Title: "Departure", Width: departureWidth},
		{Title: "Delay", Width: delayWidth},
	}

	m.table.SetColumns(columns)
}

// fetchDepartures is a command that fetches departures from the API
func fetchDepartures(client enturapi.Client, quayID string) tea.Cmd {
	return func() tea.Msg {
		departures, err := client.GetDepartures(quayID)
		return departuresMsg{departures: departures, err: err}
	}
}

// tickCmd returns a command that sends a tick message every minute
func tickCmd() tea.Cmd {
	return tea.Tick(time.Minute, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.windowWidth = msg.Width
		m.windowHeight = msg.Height
		m.list.SetWidth(msg.Width)
		m.table.SetWidth(msg.Width)
		m.table.SetHeight(msg.Height - 10)

		// Update table columns with responsive widths
		if m.state == viewTable {
			m.updateTableColumns()
		}
		return m, nil

	case departuresMsg:
		if msg.err != nil {
			m.err = msg.err
			m.state = viewList
			return m, nil
		}
		m.departures = msg.departures
		m.lastUpdated = time.Now()
		m.state = viewTable

		// Update table columns with responsive widths
		m.updateTableColumns()

		// Create table rows from departures
		rows := []table.Row{}
		now := time.Now()
		for _, call := range msg.departures.Data.Quay.EstimatedCalls {
			line := call.ServiceJourney.Line.PublicCode
			destination := call.DestinationDisplay.FrontText

			// Calculate time until departure
			timeUntil := call.ExpectedDepartureTime.Sub(now)
			minutesUntil := int(timeUntil.Minutes())

			// Format departure time based on how soon it is
			var departureTime string
			if minutesUntil < 1 {
				departureTime = "now"
			} else if minutesUntil < 10 {
				departureTime = fmt.Sprintf("%d min", minutesUntil)
			} else {
				departureTime = call.ExpectedDepartureTime.Format("15:04")
			}

			// Calculate delay
			delay := call.ExpectedDepartureTime.Sub(call.AimedDepartureTime)
			delayStr := ""
			if delay > 0 {
				delayStr = fmt.Sprintf("+%d min", int(delay.Minutes()))
			} else if delay == 0 {
				delayStr = "On time"
			}

			rows = append(rows, table.Row{line, destination, departureTime, delayStr})
		}

		m.table.SetRows(rows)
		return m, tickCmd()

	case tickMsg:
		// Refresh departures every minute when in table view
		if m.state == viewTable && m.currentQuayID != "" {
			return m, fetchDepartures(m.apiClient, m.currentQuayID)
		}
		return m, tickCmd()

	case tea.KeyMsg:
		switch m.state {
		case viewList:
			switch keypress := msg.String(); keypress {
			case "q", "ctrl+c":
				m.quitting = true
				return m, tea.Quit

			case "enter":
				i, ok := m.list.SelectedItem().(item)
				if ok {
					m.choice = string(i)
					quayID, exists := stopToQuayID[m.choice]
					if !exists || quayID == "" {
						m.err = fmt.Errorf("quay ID not configured for %s", m.choice)
						return m, nil
					}
					m.currentQuayID = quayID
					m.state = viewLoading
					return m, fetchDepartures(m.apiClient, quayID)
				}
				return m, nil
			}

		case viewTable:
			switch keypress := msg.String(); keypress {
			case "q", "ctrl+c":
				m.quitting = true
				return m, tea.Quit

			case "esc", "backspace":
				m.state = viewList
				m.choice = ""
				m.currentQuayID = ""
				m.err = nil
				return m, nil
			}

			var cmd tea.Cmd
			m.table, cmd = m.table.Update(msg)
			return m, cmd

		case viewLoading:
			// Ignore input while loading
			return m, nil
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m model) View() string {
	switch m.state {
	case viewLoading:
		return quitTextStyle.Render("Loading departures...")

	case viewTable:
		if m.err != nil {
			return quitTextStyle.Render(fmt.Sprintf("Error: %v\n\nPress ESC to go back", m.err))
		}

		title := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("170")).
			MarginBottom(1).
			Render(fmt.Sprintf("Departures from %s", m.choice))

		// Format last updated time
		var lastUpdatedStr string
		if !m.lastUpdated.IsZero() {
			lastUpdatedStr = lipgloss.NewStyle().
				Foreground(lipgloss.Color("241")).
				Render(fmt.Sprintf("Last updated: %s", m.lastUpdated.Format("15:04:05")))
		}

		help := lipgloss.NewStyle().
			Foreground(lipgloss.Color("241")).
			MarginTop(1).
			Render("↑/↓: navigate • esc: back • q: quit")

		return "\n" + title + "\n" + lastUpdatedStr + "\n" + baseStyle.Render(m.table.View()) + "\n" + help

	case viewList:
		if m.err != nil {
			errMsg := lipgloss.NewStyle().
				Foreground(lipgloss.Color("196")).
				Render(fmt.Sprintf("Error: %v", m.err))
			return "\n" + m.list.View() + "\n" + errMsg
		}
		if m.quitting {
			return quitTextStyle.Render("Bye!")
		}
		return "\n" + m.list.View()
	}

	return ""
}

func main() {
	if len(os.Getenv("DEBUG")) > 0 {
		f, err := tea.LogToFile("debug.log", "debug")
		if err != nil {
			fmt.Println("fatal:", err)
			os.Exit(1)
		}
		defer f.Close()
	}
	items := []list.Item{
		item("Hesthagen"),
		item("Nordslettvegen snuplass"),
		item("Nordslettvegen"),
	}

	const defaultWidth = 20

	l := list.New(items, itemDelegate{}, defaultWidth, listHeight)
	l.Title = "Velg stopp"
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false)
	l.Styles.Title = titleStyle
	l.Styles.PaginationStyle = paginationStyle
	l.Styles.HelpStyle = helpStyle

	// Create table with columns
	columns := []table.Column{
		{Title: "Line", Width: 8},
		{Title: "Destination", Width: 30},
		{Title: "Departure", Width: 12},
		{Title: "Delay", Width: 12},
	}

	t := table.New(
		table.WithColumns(columns),
		table.WithFocused(true),
		table.WithHeight(10),
	)

	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("240")).
		BorderBottom(true).
		Bold(false)
	s.Selected = s.Selected.
		Foreground(lipgloss.Color("229")).
		Background(lipgloss.Color("57")).
		Bold(false)
	t.SetStyles(s)

	// Initialize API client
	apiClient := enturapi.NewClient()

	m := model{
		list:      l,
		table:     t,
		state:     viewList,
		apiClient: apiClient,
	}

	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		fmt.Println("Error running program:", err)
		os.Exit(1)
	}
}
