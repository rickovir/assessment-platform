package results

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"time"
)

// WriteCSV writes the results list as CSV (FR-22): one row per attempt in
// the list's order, with the same scores the list shows. Text a recruiter
// or candidate typed is escaped so a spreadsheet never runs it as a
// formula.
func WriteCSV(w io.Writer, list ResultsList) error {
	cw := csv.NewWriter(w)
	header := []string{"Candidate", "Email", "Status", "Started at", "Finished at", "Total score (%)", "Earned", "Possible", "Result"}
	for _, m := range list.Test.Modules {
		header = append(header, safeCell(m.Name)+" (%)")
	}
	header = append(header, "Integrity flags", "Rating", "Notes")
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, r := range list.Items {
		row := []string{
			safeCell(r.Candidate.Name), safeCell(r.Candidate.Email), string(r.Status),
			r.StartedAt.UTC().Format(time.RFC3339), timeCell(r.FinishedAt),
			numCell(r.TotalScore), numCell(r.TotalEarned), numCell(r.TotalPossible), passCell(r.Passed),
		}
		for _, m := range r.Modules {
			row = append(row, numCell(m.Score))
		}
		rating := ""
		if r.Rating != nil {
			rating = strconv.Itoa(*r.Rating)
		}
		row = append(row, strconv.Itoa(r.FlagCount), rating, safeCell(r.Notes))
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// safeCell stops spreadsheet formula injection (OWASP CSV injection): a
// cell starting with = + - @ tab or CR gets a leading apostrophe.
func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func numCell(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', 2, 64)
}

func timeCell(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func passCell(p *bool) string {
	switch {
	case p == nil:
		return ""
	case *p:
		return "pass"
	}
	return "fail"
}
