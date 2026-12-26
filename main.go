package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/example/tunpilot/internal/config"
	"github.com/example/tunpilot/internal/tui"
	"github.com/example/tunpilot/internal/tunnel"
)

func main() {
	if tunnel.IsAskPassMode() {
		if err := tunnel.RunAskPass(os.Args[1:], os.Stdout); err != nil {
			os.Exit(1)
		}
		return
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	mgr := tunnel.NewManager()
	defer func() {
		if mgr.Status() != tunnel.StatusDisconnected {
			_ = mgr.Disconnect()
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sigCh
		_ = mgr.Disconnect()
		os.Exit(0)
	}()

	p := tea.NewProgram(tui.NewModel(cfg, mgr), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error running tunpilot: %v\n", err)
		os.Exit(1)
	}
}
