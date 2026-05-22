package helper

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

func RunCriuCheck(pid int) (bool, string) {
	cmd := exec.Command("criu", "check", "--tree", strconv.Itoa(pid))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return false, fmt.Sprintf("CRIU check failed: %s", stderr.String())
	}
	return true, "CRIU dry-run passed"
}

func DumpTree(pid int, imagesDir string) (bool, string, error) {
	if err := os.MkdirAll(imagesDir, 0700); err != nil {
		return false, "", fmt.Errorf("failed to create images dir: %w", err)
	}

	logPath := filepath.Join(imagesDir, "criu-dump.log")
	slog.Info("Executing criu dump", "pid", pid, "dir", imagesDir)

	cmd := exec.Command("criu", "dump",
		"--tree", strconv.Itoa(pid),
		"--images-dir", imagesDir,
		"--log-file", logPath,
		"--leave-running",   // Keep the process alive after saving
		"--tcp-established", // Handle established TCP connections
		"--shell-job",       // Allow session leader checkpointing
		"--ext-unix-sk",     // Allow external Unix sockets
		// "--file-locks",
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return false, string(output), fmt.Errorf("criu dump failed: %w", err)
	}

	return true, logPath, nil
}

func RestoreTree(imagesDir string) (bool, string, error) {
	logPath := filepath.Join(imagesDir, "criu-restore.log")
	slog.Info("Executing criu restore", "dir", imagesDir)

	cmd := exec.Command("criu", "restore",
		"--images-dir", imagesDir,
		"--log-file", logPath,
		"--tcp-established",
		"--shell-job",
		"--restore-detached", // Detach and let the process run in the background
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return false, string(output), fmt.Errorf("criu restore failed: %w", err)
	}

	return true, logPath, nil
}