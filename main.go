package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
	"doki/internal/tui"
)

func main() {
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

	_, err = tea.NewProgram(tui.New(cli)).Run()
	return err
}
