package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"sdyachok.dev/deye-monitor/internal/modbus"
	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// Only absence permits fallback. A broken preference must not redirect reads
// to a different logger left in the service environment.
func liveSource(record io.Writer) (telemetry.Source, error) {
	address, err := savedLogger()
	if errors.Is(err, os.ErrNotExist) {
		source, err := modbus.NewLiveSG05LP3(os.Getenv("DEYE_LOGGER_IPV4"), record)
		if err != nil {
			return nil, errors.New("invalid DEYE_LOGGER_IPV4; set a private IPv4 address in Preferences or the environment")
		}
		return source, nil
	}
	if err == nil {
		if source, err := modbus.NewLiveSG05LP3(address, record); err == nil {
			return source, nil
		}
	}
	return nil, errors.New("cannot use saved logger address; check deye-monitor/logger.ipv4 and its permissions")
}

func savedLogger() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		if os.Getenv("HOME") == "" && os.Getenv("XDG_CONFIG_HOME") == "" {
			return "", os.ErrNotExist
		}
		return "", err
	}
	dir := filepath.Join(base, "deye-monitor")
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return "", os.ErrPermission
	}
	f, err := os.OpenFile(filepath.Join(dir, "logger.ipv4"), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return "", err
	}
	stat := info.Sys().(*syscall.Stat_t)
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 {
		return "", os.ErrPermission
	}
	// At most 15 ASCII characters plus one optional newline.
	data, err := io.ReadAll(io.LimitReader(f, 17))
	return strings.TrimSuffix(string(data), "\n"), err
}
