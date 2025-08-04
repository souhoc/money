package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

const (
	dbName            = "default.db"
	tableExpensesName = "expenses"
)

var (
	NotFound = errors.New("Not found")
)

type Repository struct {
	db *sql.DB
}

func newRepository() *Repository {
	dir, _ := os.UserConfigDir()
	p := filepath.Join(dir, "money")
	if err := os.MkdirAll(p, 0755); err != nil {
		log.Fatalf("Couldn't make data dir: %v\n", err)
	}
	p = filepath.Join(p, dbName)

	db, err := sql.Open("sqlite3", p)
	if err != nil {
		log.Fatal(err)
	}
	return &Repository{db}
}

func (r *Repository) Close() error {
	return r.db.Close()
}

// InitDB initializes the database and creates the Expense table if it doesn't exist
func (r *Repository) InitDB() error {
	query := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
		ID INTEGER PRIMARY KEY AUTOINCREMENT,
		Name TEXT NOT NULL,
		Date DATE NOT NULL,
		Amount INTEGER NOT NULL,
		SettledAt DATE
	);`, tableExpensesName)

	_, err := r.db.Exec(query)
	return err
}

// InsertExpense inserts a new expense into the database
func (r *Repository) InsertExpense(expense Expense) error {
	query := fmt.Sprintf("INSERT INTO %s(Name, Date, Amount, SettledAt) VALUES (?, ?, ?, ?)", tableExpensesName)
	_, err := r.db.Exec(query, expense.Name, expense.Date, expense.Amount, expense.SettledAt)
	return err
}

// ListExpenses lists all expenses from the database
func (r *Repository) ListExpenses() ([]Expense, error) {
	var expenses []Expense

	query := fmt.Sprintf("SELECT ID, Name, Date, Amount, SettledAt FROM %s", tableExpensesName)
	rows, err := r.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var expense Expense
		err := rows.Scan(&expense.ID, &expense.Name, &expense.Date, &expense.Amount, &expense.SettledAt)
		if err != nil {
			return nil, err
		}
		expenses = append(expenses, expense)
	}

	return expenses, nil
}

// Delete deletes an expense by its ID
func (r *Repository) Delete(id int) error {
	query := fmt.Sprintf("DELETE FROM %s WHERE ID = ?", tableExpensesName)
	result, err := r.db.Exec(query, id)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return NotFound
	}

	return nil
}

// BatchDelete deletes multiple expenses by their IDs
func (r *Repository) BatchDelete(ids []int) error {
	if len(ids) == 0 {
		return errors.New("no IDs provided for deletion")
	}

	// Start a transaction
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}

	// Prepare the statement for deletion
	query := fmt.Sprintf("DELETE FROM %s WHERE ID = ?", tableExpensesName)
	stmt, err := tx.Prepare(query)
	if err != nil {
		tx.Rollback()
		return err
	}
	defer stmt.Close()

	// Delete each expense
	for _, id := range ids {
		result, err := stmt.Exec(id)
		if err != nil {
			tx.Rollback()
			return err
		}

		rowsAffected, err := result.RowsAffected()
		if err != nil {
			tx.Rollback()
			return err
		}

		if rowsAffected == 0 {
			tx.Rollback()
			return fmt.Errorf("%w: %d", NotFound, id)
		}
	}

	// Commit the transaction
	return tx.Commit()
}

// Get retrieves an expense by its ID
func (r *Repository) Get(id int) (Expense, error) {
	var expense Expense
	query := fmt.Sprintf("SELECT * FROM %s WHERE ID = ?", tableExpensesName)
	err := r.db.QueryRow(query, id).Scan(
		&expense.ID, &expense.Name, &expense.Date, &expense.Amount, &expense.SettledAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return Expense{}, errors.New("no expense found with the given ID")
		}
		return Expense{}, err
	}

	return expense, nil
}

// SettleExpense updates the SettledAt field for a specific expense
func (r *Repository) SettleExpense(id int) error {
	query := fmt.Sprintf("UPDATE %s SET SettledAt = ? WHERE ID = ?", tableExpensesName)
	_, err := r.db.Exec(query, time.Now(), id)
	return err
}

// SettleExpenses updates the SettledAt field for multiple expenses
func (r *Repository) SettleExpenses(ids []int) error {
	// Start a transaction
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}

	// Prepare the statement for updating
	query := fmt.Sprintf("UPDATE %s SET SettledAt = ? WHERE ID = ?", tableExpensesName)
	stmt, err := tx.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()

	// Update each expense
	for _, id := range ids {
		_, err = stmt.Exec(time.Now(), id)
		if err != nil {
			tx.Rollback()
			return err
		}
	}

	// Commit the transaction
	return tx.Commit()
}
