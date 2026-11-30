package cmdbase

import (
	"fmt"
	"io"
	"strings"
)

// PrintDoctorScreen writes a failed doctor check's screen, indented under its
// result line. An empty screen writes nothing.
func PrintDoctorScreen(w io.Writer, screen string) {
	rows := strings.Split(screen, "\n")
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	for _, row := range rows {
		if row != "" {
			row = "    " + row
		}
		fmt.Fprintln(w, row)
	}
}
