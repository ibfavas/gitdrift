package service

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const UnitName = "gitdrift.service"

// UnitConfig holds the values rendered into the systemd user unit.
type UnitConfig struct {
	BinaryPath string
	Addr       string
	DataDir    string
	ScanDirs   string // optional GITDRIFT_SCAN_DIRS value
}

// GenerateUnit renders a systemd user unit with Restart=on-failure,
// MemoryMax=128M, and WantedBy=default.target.
func GenerateUnit(cfg UnitConfig) string {
	bin := cfg.BinaryPath
	if bin == "" {
		bin = "gitdrift"
	}
	addr := cfg.Addr
	if addr == "" {
		addr = DefaultAddr
	}
	var b strings.Builder
	b.WriteString("[Unit]\n")
	b.WriteString("Description=gitdrift - GitHub and local git control room\n")
	b.WriteString("After=network-online.target\n")
	b.WriteString("Wants=network-online.target\n\n")
	b.WriteString("[Service]\n")
	b.WriteString("Type=simple\n")
	b.WriteString("ExecStart=" + systemdQuote(bin) + " serve\n")
	b.WriteString("Environment=" + systemdQuote("GITDRIFT_ADDR="+addr) + "\n")
	if cfg.DataDir != "" {
		b.WriteString("Environment=" + systemdQuote("GITDRIFT_DATA_DIR="+cfg.DataDir) + "\n")
	}
	if cfg.ScanDirs != "" {
		b.WriteString("Environment=" + systemdQuote("GITDRIFT_SCAN_DIRS="+cfg.ScanDirs) + "\n")
	}
	b.WriteString("Restart=on-failure\n")
	b.WriteString("RestartSec=3\n")
	b.WriteString("MemoryMax=128M\n")
	b.WriteString("NoNewPrivileges=yes\n\n")
	b.WriteString("[Install]\n")
	b.WriteString("WantedBy=default.target\n")
	return b.String()
}

// systemdQuote quotes an ExecStart/Environment argument per systemd syntax and
// escapes literal percent specifiers.
func systemdQuote(s string) string {
	s = strings.ReplaceAll(s, "%", "%%")
	needsQuote := strings.ContainsAny(s, " \t\"'\\")
	if !needsQuote {
		return s
	}
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	return "\"" + s + "\""
}

func unitDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "systemd", "user"), nil
}

// InstallService writes the user unit, reloads systemd, and enables+starts it.
func InstallService(binaryPath, addr, dataDir, scanDirs string) (string, error) {
	if binaryPath == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		binaryPath = exe
	}
	bin, err := filepath.Abs(binaryPath)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(bin); err != nil {
		return "", fmt.Errorf("binary not found: %s", bin)
	}
	dir, err := unitDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, UnitName)
	unit := GenerateUnit(UnitConfig{BinaryPath: bin, Addr: addr, DataDir: dataDir, ScanDirs: scanDirs})
	if err := os.WriteFile(path, []byte(unit), 0o644); err != nil {
		return "", err
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return path, fmt.Errorf("unit written to %s, but systemctl not found; enable manually", path)
	}
	if out, err := exec.Command("systemctl", "--user", "daemon-reload").CombinedOutput(); err != nil {
		return path, fmt.Errorf("unit written to %s, daemon-reload failed: %v: %s", path, err, strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("systemctl", "--user", "enable", "--now", UnitName).CombinedOutput(); err != nil {
		return path, fmt.Errorf("unit written to %s, enable failed: %v: %s", path, err, strings.TrimSpace(string(out)))
	}
	return path, nil
}

// ServiceState describes the installed user unit and its runtime state.
type ServiceState struct {
	Installed bool
	Active    string // active, inactive, failed, unknown, or not installed
}

// CheckService inspects the user unit file and queries systemctl --user is-active.
func CheckService() ServiceState {
	st := ServiceState{Active: "not installed"}
	dir, err := unitDir()
	if err == nil {
		if _, statErr := os.Stat(filepath.Join(dir, UnitName)); statErr == nil {
			st.Installed = true
		}
	}
	if !st.Installed {
		return st
	}
	st.Active = "unknown"
	if _, err := exec.LookPath("systemctl"); err == nil {
		out, _ := exec.Command("systemctl", "--user", "is-active", UnitName).Output()
		if s := strings.TrimSpace(string(out)); s != "" {
			st.Active = s
		}
	}
	return st
}

// UninstallService disables and removes the user unit. A missing unit is not an error.
func UninstallService() (string, error) {
	dir, err := unitDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, UnitName)
	if _, err := exec.LookPath("systemctl"); err == nil {
		_ = exec.Command("systemctl", "--user", "disable", "--now", UnitName).Run()
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return path, err
	}
	if _, err := exec.LookPath("systemctl"); err == nil {
		if out, err := exec.Command("systemctl", "--user", "daemon-reload").CombinedOutput(); err != nil {
			return path, fmt.Errorf("unit removed but daemon-reload failed: %v: %s", err, strings.TrimSpace(string(out)))
		}
	}
	return path, nil
}
