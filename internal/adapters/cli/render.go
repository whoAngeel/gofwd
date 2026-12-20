package cli

import (
	"fmt"
	"io"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
)

// theme groups every style used by the CLI output. It is built once by
// newTheme and passed to the commands, so there is no package-level state.
type theme struct {
	cell    lipgloss.Style
	header  lipgloss.Style
	border  lipgloss.Style
	alias   lipgloss.Style
	dim     lipgloss.Style
	process lipgloss.Style
	good    lipgloss.Style
	stale   lipgloss.Style
	warn    lipgloss.Style
	link    lipgloss.Style
}

func newTheme() theme {
	return theme{
		cell:    lipgloss.NewStyle().Padding(0, 1),
		header:  lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(lipgloss.Color("99")),
		border:  lipgloss.NewStyle().Foreground(lipgloss.Color("240")),
		alias:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212")),
		dim:     lipgloss.NewStyle().Foreground(lipgloss.Color("241")),
		process: lipgloss.NewStyle().Foreground(lipgloss.Color("86")),
		good:    lipgloss.NewStyle().Foreground(lipgloss.Color("42")),
		stale:   lipgloss.NewStyle().Foreground(lipgloss.Color("214")),
		warn:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214")),
		link:    lipgloss.NewStyle().Underline(true),
	}
}

// newTable returns a table with the shared look: rounded subtle border, no
// row separators and a bold purple header.
func (t theme) newTable(headers []string, style func(row, col int) lipgloss.Style) *table.Table {
	return table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(t.border).
		BorderRow(false).
		BorderColumn(true).
		BorderHeader(true).
		Headers(headers...).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == table.HeaderRow {
				return t.header
			}
			return style(row, col)
		})
}

// placeholder dims "-" cells and otherwise applies the given style.
func (t theme) placeholder(v string, s lipgloss.Style) lipgloss.Style {
	if v == "-" {
		return t.cell.Inherit(t.dim)
	}
	return t.cell.Inherit(s)
}

// printEmpty writes a dimmed empty-state message.
func (t theme) printEmpty(w io.Writer, msg string) error {
	_, err := lipgloss.Fprintln(w, t.dim.Render(msg))
	return err
}

// printWarning writes "warning:" in bold yellow followed by msg.
func (t theme) printWarning(w io.Writer, msg string) {
	_, _ = lipgloss.Fprintln(w, t.warn.Render("warning:")+" "+msg)
}

// scanRow is one line of the scan table.
type scanRow struct {
	port, process, local, alias string
}

func (t theme) renderScan(w io.Writer, rows []scanRow) error {
	tbl := t.newTable([]string{"PORT", "PROCESS", "LOCAL", "ALIAS"}, func(row, col int) lipgloss.Style {
		r := rows[row]
		switch col {
		case 1:
			return t.placeholder(r.process, t.process)
		case 2:
			return t.placeholder(r.local, lipgloss.NewStyle())
		case 3:
			return t.placeholder(r.alias, t.alias)
		}
		return t.cell
	})
	for _, r := range rows {
		tbl.Row(r.port, r.process, r.local, r.alias)
	}
	if _, err := lipgloss.Fprintln(w, tbl.String()); err != nil {
		return fmt.Errorf("writing scan output: %w", err)
	}
	return nil
}

// profileRow is one line of the profile ls table.
type profileRow struct {
	host, name, ports string
}

func (t theme) renderProfiles(w io.Writer, rows []profileRow) error {
	tbl := t.newTable([]string{"HOST", "PROFILE", "PORTS"}, func(row, col int) lipgloss.Style {
		if col == 1 {
			return t.cell.Inherit(t.alias)
		}
		return t.cell
	})
	for _, r := range rows {
		tbl.Row(r.host, r.name, r.ports)
	}
	if _, err := lipgloss.Fprintln(w, tbl.String()); err != nil {
		return fmt.Errorf("writing profile output: %w", err)
	}
	return nil
}

// tunnelRow is one line of the up/ls tables.
type tunnelRow struct {
	alias, host, ports, status, url string
}

func (t theme) renderTunnels(w io.Writer, rows []tunnelRow) error {
	tbl := t.newTable([]string{"ALIAS", "HOST", "REMOTE → LOCAL", "STATUS", "URL"}, func(row, col int) lipgloss.Style {
		r := rows[row]
		switch col {
		case 0:
			return t.placeholder(r.alias, t.alias)
		case 3:
			switch r.status {
			case "up", "already up", "restored":
				return t.cell.Inherit(t.good)
			case "stale", "reassigned":
				return t.cell.Inherit(t.stale)
			case "down":
				return t.cell.Inherit(t.dim)
			}
		case 4:
			if r.url == "-" {
				return t.placeholder(r.url, t.link)
			}
			return t.cell.Inherit(t.link).Hyperlink(r.url)
		}
		return t.cell
	})
	for _, r := range rows {
		tbl.Row(r.alias, r.host, r.ports, r.status, r.url)
	}
	if _, err := lipgloss.Fprintln(w, tbl.String()); err != nil {
		return fmt.Errorf("writing tunnel output: %w", err)
	}
	return nil
}
