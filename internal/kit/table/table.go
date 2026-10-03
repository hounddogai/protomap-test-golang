// Package table holds plain-text and CSV tables for reports.
package table

import (
	"fmt"
	"strings"
)

type Table struct {
	Title   string
	Headers []string
	Rows    [][]string
}

func (tx *Table) AddRow(cells []string) error {
	if len(cells) != len(tx.Headers) {
		return fmt.Errorf("row has %v cells, table %v has %v columns", len(cells), tx.Title, len(tx.Headers))
	}
	tx.Rows = append(tx.Rows, cells)
	return nil
}

func (tx *Table) Widths() []int {
	widths := []int{}
	for _, header := range tx.Headers {
		widths = append(widths, len(header))
	}
	for _, row := range tx.Rows {
		for i := range len(row) {
			if len(row[i]) > widths[i] {
				widths[i] = len(row[i])
			}
		}
	}
	return widths
}

func (tx *Table) Render() string {
	widths := tx.Widths()
	lines := []string{tx.Title}
	head := []string{}
	for i := range len(tx.Headers) {
		head = append(head, tx.Headers[i]+strings.Repeat(" ", max(0, widths[i]-len(tx.Headers[i]))))
	}
	lines = append(lines, strings.Join(head, " | "))
	for _, row := range tx.Rows {
		padded := []string{}
		for i := range len(row) {
			padded = append(padded, row[i]+strings.Repeat(" ", max(0, widths[i]-len(row[i]))))
		}
		lines = append(lines, strings.Join(padded, " | "))
	}
	return strings.Join(lines, "\n")
}

func (tx *Table) CSV() string {
	lines := []string{strings.Join(tx.Headers, ",")}
	for _, row := range tx.Rows {
		lines = append(lines, strings.Join(row, ","))
	}
	return strings.Join(lines, "\n")
}

func NewTable(title string, headers []string) *Table {
	return &Table{Title: title, Headers: headers, Rows: [][]string{}}
}
