package helper

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func CheckPIDOwnership(pid int, expectedUID uint32) error {
	procPath := filepath.Join("/proc", strconv.Itoa(pid))
	info, err := os.Stat(procPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("pid %d does not exist", pid)
		}
		return fmt.Errorf("failed to stat pid %d: %w", pid, err)
	}

	if stat, ok := info.Sys().(interface{ Uid() uint32 }); ok {
		if stat.Uid() != expectedUID {
			return fmt.Errorf("security violation: pid %d is owned by uid %d, not %d", pid, stat.Uid(), expectedUID)
		}
	}

	return nil
}

func ValidateImagesDir(dir string, callerUID uint32) error {
	cleanPath := filepath.Clean(dir)
	if !strings.Contains(cleanPath, "/cresto/checkpoints/") {
		return fmt.Errorf("security violation: path %s is outside allowed workspace directories", cleanPath)
	}

	return nil
}
