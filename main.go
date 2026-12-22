package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
	"doki/internal/tui"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 {
		if os.Args[1] == "--version" || os.Args[1] == "-v" {
			fmt.Println("doki", version)
			return
		}
		fmt.Fprintf(os.Stderr, "doki: nieznany argument %q (dostępny: --version)\n", os.Args[1])
		os.Exit(2)
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "doki:", err)
		os.Exit(1)
	}
}

func run() error {
	cli, err := docker.New()
	if err != nil {
		return err
	}
	defer cli.Close()

	_, err = tea.NewProgram(tui.New(cli).WithVersion(version)).Run()
	return err
}
