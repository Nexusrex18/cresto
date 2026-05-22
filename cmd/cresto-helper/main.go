package main

import (
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Nexusrex18/cresto/helper"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	slog.SetDefault(logger)

	slog.Info("Starting cresto-helper privileged daemon...")

	srv, err := helper.NewServer()
	if err != nil {
		slog.Error("Failed to initialize D-Bus server", "err", err)
		os.Exit(1)
	}

	if err := srv.Start(); err != nil {
		slog.Error("Failed to start D-Bus server", "err", err)
		os.Exit(1)
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	slog.Info("cresto-helper is running and listening on System Bus: com.cresto.CriuHelper1")
	<-sigChan

	slog.Info("Shutting down cresto-helper...")
	srv.Stop()
}


