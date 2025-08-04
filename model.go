package main

import (
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	focusedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
	blurredStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	selectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("248"))
	cursorStyle   = focusedStyle
	noStyle       = lipgloss.NewStyle()
)

type modelMode int

const (
	ModelModeList modelMode = iota
	ModelModeCreate
)

type model struct {
	repo *Repository

	expenses []Expense
	cursor   int
	selected map[int]struct{}
	count    int
	mode     modelMode
	inputs   []textinput.Model

	height, width int

	keys KeyMap
	help help.Model
}

func newModel(repo *Repository) model {
	m := model{
		repo: repo,

		selected: make(map[int]struct{}),
		inputs:   make([]textinput.Model, 3),
		mode:     ModelModeList,

		height: 10,
		width:  10,

		help: help.New(),
		keys: DefaultKeyMap,
	}

	var t textinput.Model
	for i := range m.inputs {
		t = textinput.New()
		t.Cursor.Style = cursorStyle
		t.CharLimit = 32

		switch i {
		case 0:
			t.Placeholder = "Name"
			t.PromptStyle = focusedStyle
			t.TextStyle = focusedStyle
		case 1:
			t.Placeholder = "Date " + time.DateOnly
			t.Validate = func(s string) error {
				_, err := time.Parse(time.DateOnly, s)
				return err
			}
		case 2:
			t.Placeholder = "Amount"
			t.Validate = func(s string) error {
				_, err := strconv.ParseFloat(s, 64)
				return err
			}
		}

		m.inputs[i] = t
	}

	return m
}

func (m model) Init() tea.Cmd {
	expenses, err := m.repo.ListExpenses()
	if err != nil {
		log.Fatal("Couldn't list expenses:", err)
	}

	var batch tea.BatchMsg
	for _, e := range expenses {
		batch = append(batch, func() tea.Msg {
			return e
		})
	}

	return tea.Batch(batch...)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.help.Width = msg.Width
		m.height, m.width = msg.Height, msg.Width
		for i := range m.inputs {
			m.inputs[i].Width = msg.Width
		}

	case Expense:
		m.count++
		m.expenses = append(m.expenses, msg)
		slices.SortFunc(m.expenses, func(a, b Expense) int {
			return a.Date.Compare(b.Date)
		})
	}

	var cmds []tea.Cmd
	switch m.mode {
	case ModelModeCreate:
		cmds = append(cmds, m.updateModeCreate(msg))
	case ModelModeList:
		fallthrough
	default:
		cmds = append(cmds, m.updateModeList(msg))
	}

	return m, tea.Batch(cmds...)
}

func (m *model) updateModeList(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {

	case tea.KeyMsg:
		switch {
		// Exit the program.
		case key.Matches(msg, m.keys.Quit):
			return tea.Quit

		// Move up
		case key.Matches(msg, m.keys.Up):
			if m.cursor > 0 {
				m.cursor--
			}

		// Move down
		case key.Matches(msg, m.keys.Down):
			if m.cursor < len(m.expenses)-1 {
				m.cursor++
			}

		// Toggle selected state for the item the cursor is on
		case key.Matches(msg, m.keys.Select):
			_, ok := m.selected[m.cursor]
			if ok {
				delete(m.selected, m.cursor)
			} else {
				m.selected[m.cursor] = struct{}{}
			}

		// Switch modes
		case key.Matches(msg, m.keys.Mode):
			m.cursor = 0
			m.mode = ModelModeCreate
			m.keys = CreateKeyMap
			return m.updateInputsFocus()

		// Remove
		case key.Matches(msg, m.keys.Remove):
			if len(m.selected) == 0 {
				return nil
			}
			ids := make([]int, 0, len(m.selected))
			for id := range m.selected {
				ids = append(ids, m.expenses[id].ID)
				m.count--
			}
			clear(m.selected)

			for _, id := range ids {
				m.expenses = slices.DeleteFunc(m.expenses, func(e Expense) bool {
					return e.ID == id
				})
			}

			if err := m.repo.BatchDelete(ids); err != nil {
				log.Printf("Error deleting explenses: %v\n", err)
			}

		// Settle
		case key.Matches(msg, m.keys.Settle):
			if len(m.selected) == 0 {
				return nil
			}
			ids := make([]int, 0, len(m.selected))
			for id := range m.selected {
				m.expenses[id].SettledAt.Time = time.Now()
				m.expenses[id].SettledAt.Valid = true
				ids = append(ids, m.expenses[id].ID)
			}
			clear(m.selected)

			if err := m.repo.SettleExpenses(ids); err != nil {
				log.Printf("Error settling explenses: %v\n", err)
			}

		// Show help
		case key.Matches(msg, m.keys.Help):
			m.help.ShowAll = !m.help.ShowAll
		}
	}

	return nil
}

func (m *model) updateModeCreate(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {

	case tea.KeyMsg:
		switch {
		// Exit the program.
		case key.Matches(msg, m.keys.Quit):
			return tea.Quit

		// Move up
		case key.Matches(msg, m.keys.Up):
			if m.cursor > 0 {
				m.cursor--
			}

		// Move down
		case key.Matches(msg, m.keys.Down):
			if m.cursor < len(m.inputs)-1 {
				m.cursor++
			}

		// Switch modes
		case key.Matches(msg, m.keys.Mode):
			m.cursor = 0
			m.mode = ModelModeList
			m.keys = DefaultKeyMap

			for _, input := range m.inputs {
				if input.Err != nil {
					return m.updateInputsFocus()
				}
			}

			date, _ := time.Parse(time.DateOnly, m.inputs[1].Value())
			if m.inputs[1].Value() == "" {
				date = time.Now()
			}
			amount, _ := strconv.ParseFloat(m.inputs[2].Value(), 64)
			expense := Expense{
				Name:   m.inputs[0].Value(),
				Date:   date,
				Amount: int(amount * 100),
			}
			if expense.Amount == 0 || strings.Trim(expense.Name, " ") == "" {
				return m.updateInputsFocus()
			}
			m.repo.InsertExpense(expense)
			for i := range m.inputs {
				m.inputs[i].SetValue("")
			}
			return tea.Batch(m.updateInputsFocus(),
				func() tea.Msg {
					return expense
				},
			)

		// Show help
		case key.Matches(msg, m.keys.Help):
			m.help.ShowAll = !m.help.ShowAll
			return nil
		}
	}

	return tea.Batch(m.updateInputsFocus(), m.updateInputs(msg))
}

func (m *model) updateInputsFocus() tea.Cmd {
	cmds := make([]tea.Cmd, len(m.inputs))
	for i := 0; i <= len(m.inputs)-1; i++ {
		if m.inputs[i].Err != nil {
			m.inputs[i].Prompt = "⨯ "
		} else {
			m.inputs[i].Prompt = "> "
		}
		if i == m.cursor && m.mode == ModelModeCreate {
			// Set focused state
			cmds[i] = m.inputs[i].Focus()
			m.inputs[i].PromptStyle = focusedStyle
			m.inputs[i].TextStyle = focusedStyle
			continue
		}
		// Remove focused state
		m.inputs[i].Blur()
		m.inputs[i].PromptStyle = noStyle
		m.inputs[i].TextStyle = noStyle

	}

	return tea.Batch(cmds...)
}

func (m *model) updateInputs(msg tea.Msg) tea.Cmd {
	cmds := make([]tea.Cmd, len(m.inputs))

	// Only text inputs with Focus() set will respond, so it's safe to simply
	// update all of them here without any further logic.
	for i := range m.inputs {
		m.inputs[i], cmds[i] = m.inputs[i].Update(msg)
	}

	return tea.Batch(cmds...)
}

func (m model) View() string {
	var b strings.Builder
	switch m.mode {
	case ModelModeCreate:
		b.WriteString("New Expense\n\n")
		for i := range m.inputs {
			b.WriteString(m.inputs[i].View())
			if i < len(m.inputs)-1 {
				b.WriteRune('\n')
			}
		}

	case ModelModeList:
		fallthrough
	default:
		// The header
		fmt.Fprintf(&b, "List Expenses (%d)\n\n", m.count)

		// Iterate over our choices
		var total int
		var sum int
		for i, expense := range m.expenses {
			style := blurredStyle

			// Is this choice selected?
			checked := " " // not selected
			if _, ok := m.selected[i]; ok {
				checked = "x" // selected!
				sum += expense.Amount
				style = selectedStyle
			}

			// Is the cursor pointing at this choice?
			cursor := " " // no cursor
			if m.cursor == i {
				cursor = ">" // cursor!
				style = focusedStyle
			}

			if !expense.SettledAt.Valid {
				total += expense.Amount
			}

			// Render the row
			fmt.Fprintf(
				&b,
				"%s [%s] %s\n",
				style.Render(cursor),
				style.Render(checked),
				style.Render(expense.String()),
			)
		}
		balance := fmt.Sprintf("\n %6.2f/%.2f €", float64(sum)/100, float64(total)/100)
		fmt.Fprintln(&b, selectedStyle.Render(balance))
	}

	helpView := m.help.View(m.keys)
	height := m.height - strings.Count(b.String(), "\n") - strings.Count(helpView, "\n")
	if height <= 0 {
		height = 1
	}
	b.WriteString(strings.Repeat("\n", height-1))
	b.WriteString(helpView)

	// Send the UI for rendering
	return b.String()
}
