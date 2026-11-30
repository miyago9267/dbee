package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/miyago9267/dbee/internal/ui"
)

func main() {
	if _, err := tea.NewProgram(ui.New()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
