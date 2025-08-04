package main

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	timeFormat = "Mon Jan 02"
)

// Expense represents the structure of an expense
type Expense struct {
	ID        int
	Name      string
	Date      time.Time
	Amount    int // In cents
	SettledAt sql.NullTime
}

func (e Expense) String() string {
	// | Amount € Date  Name
	amount := float64(e.Amount) / 100
	settled := ''
	if e.SettledAt.Valid {
		settled = ''
	}
	return fmt.Sprintf("%c %6.2f € %s  %s", settled, amount, e.Date.Format(timeFormat), e.Name)

}

func main() {
	repo := newRepository()
	if err := repo.InitDB(); err != nil {
		log.Fatal("Couldn't init DB:", err)
	}
	defer repo.Close()

	p := tea.NewProgram(newModel(repo), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		log.Fatal("Couldn't run program", err)
	}
}
