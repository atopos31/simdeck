package mu300

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultATDir is the primary mu300-atd IPC directory on ZTE F50 / mu300-linux.
const DefaultATDir = "/run/mu300-at"

// ATCommander executes a single AT command and returns the raw response lines
// (without the trailing OK/ERROR status line).
type ATCommander interface {
	SendAT(ctx context.Context, cmd string, timeout time.Duration) ([]string, error)
}

// ATError represents a modem-returned ERROR / +CME ERROR / +CMS ERROR response.
type ATError struct {
	Command string
	Status  string
	Lines   []string
}

func (e *ATError) Error() string {
	if desc := describeCMEError(e.Status); desc != "" {
		return fmt.Sprintf("mu300-at %q: %s (%s)", e.Command, e.Status, desc)
	}
	return fmt.Sprintf("mu300-at %q: %s", e.Command, e.Status)
}

func describeCMEError(status string) string {
	rest, ok := strings.CutPrefix(strings.TrimSpace(status), "+CME ERROR:")
	if !ok {
		return ""
	}
	switch strings.TrimSpace(rest) {
	case "3":
		return "operation not allowed"
	case "4":
		return "operation not supported"
	case "10":
		return "SIM not inserted"
	case "13":
		return "SIM failure"
	case "14":
		return "SIM busy"
	case "30":
		return "no network service / registration rejected by carrier"
	case "31":
		return "network timeout"
	case "32":
		return "network not allowed — emergency calls only"
	default:
		return ""
	}
}

// ATDClient communicates natively with mu300-atd via its lock-protected FIFO
// directory protocol (/run/mu300-at{,4,6,7}), matching /opt/mu300/bin/mu300-at
// without spawning shell processes or ever opening /dev/stty_nr* directly.
type ATDClient struct {
	Dir string
	mu  sync.Mutex
}

// NewATDClient creates an ATDClient pointing to dir (defaulting to /run/mu300-at).
func NewATDClient(dir string) *ATDClient {
	if dir == "" {
		dir = DefaultATDir
	}
	return &ATDClient{Dir: dir}
}

// Available reports whether the mu300-atd command FIFO exists in Dir.
func (c *ATDClient) Available() bool {
	fi, err := os.Stat(filepath.Join(c.Dir, "cmd"))
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeNamedPipe != 0
}

// ResolveTelemetryDir picks a dedicated telemetry AT channel (/run/mu300-at6 or
// /run/mu300-at7) if present, falling back to primaryDir so telemetry polling
// avoids contending with eSIM APDU operations on /run/mu300-at.
func ResolveTelemetryDir(primaryDir string) string {
	for _, candidate := range []string{"/run/mu300-at6", "/run/mu300-at7"} {
		if NewATDClient(candidate).Available() {
			return candidate
		}
	}
	if primaryDir != "" {
		return primaryDir
	}
	return DefaultATDir
}

// SendAT sends an AT command through mu300-atd and returns the response lines.
func (c *ATDClient) SendAT(ctx context.Context, cmd string, timeout time.Duration) ([]string, error) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	timeoutSecs := max(int(timeout.Seconds()), 1)
	if timeout%time.Second != 0 {
		timeoutSecs++
	}
	timeoutSecs = min(timeoutSecs, 99)

	release, err := c.acquireDirLock(ctx, timeout+2*time.Second)
	if err != nil {
		return nil, err
	}
	defer release()

	// Wait briefly if SIM switch lock exists (/run/mu300/sim-control.lock).
	if err := waitSimControlUnlock(ctx, 10*time.Second); err != nil {
		return nil, err
	}

	// mu300-atd strictly requires $DIR/answer.<digits-only> and returns the reply
	// via atomic rename ($answer.part -> $answer).
	ansPath := filepath.Join(c.Dir, fmt.Sprintf("answer.%d", os.Getpid()))
	_ = os.Remove(ansPath)
	_ = os.Remove(ansPath + ".part")
	defer func() {
		_ = os.Remove(ansPath)
		_ = os.Remove(ansPath + ".part")
	}()

	cmdPath := filepath.Join(c.Dir, "cmd")
	fi, err := os.Stat(cmdPath)
	if err != nil || fi.Mode()&os.ModeNamedPipe == 0 {
		return nil, fmt.Errorf("mu300-at: daemon command fifo missing at %s", cmdPath)
	}

	// Open the FIFO O_RDWR and KEEP IT OPEN until the answer file arrives:
	// mu300-atd opens the FIFO once per command; closing before it reads would discard
	// the buffered command in the kernel pipe.
	cmdFile, err := os.OpenFile(cmdPath, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("mu300-at open cmd fifo %s: %w", cmdPath, err)
	}
	defer cmdFile.Close()

	cleanCmd := strings.ReplaceAll(strings.ReplaceAll(cmd, "\r", ""), "\n", "")
	if _, err := fmt.Fprintf(cmdFile, "%d %s %s\n", timeoutSecs, ansPath, cleanCmd); err != nil {
		return nil, fmt.Errorf("mu300-at write cmd: %w", err)
	}

	deadline := time.Now().Add(timeout + 10*time.Second)
	var raw []byte
	for {
		b, readErr := os.ReadFile(ansPath)
		if readErr == nil {
			raw = b
			break
		}
		if !errors.Is(readErr, os.ErrNotExist) {
			return nil, fmt.Errorf("mu300-at read answer: %w", readErr)
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("mu300-at %q: no answer from daemon", cleanCmd)
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("mu300-at %q: %w", cleanCmd, ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}

	var lines []string
	var status string
	for rawLine := range strings.SplitSeq(string(raw), "\n") {
		trimmed := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
		if trimmed == "" || trimmed == cleanCmd {
			continue
		}
		if isFinalATLine(trimmed) {
			status = trimmed
			break
		}
		lines = append(lines, trimmed)
	}

	if status == "" {
		return lines, errors.New("mu300-at: modem returned no final response")
	}
	if status != "OK" {
		return lines, &ATError{
			Command: cleanCmd,
			Status:  status,
			Lines:   lines,
		}
	}
	return lines, nil
}

func isFinalATLine(line string) bool {
	if line == "OK" || line == "ERROR" || line == "NO CARRIER" || line == "BUSY" || line == "NO ANSWER" {
		return true
	}
	return strings.HasPrefix(line, "+CME ERROR:") || strings.HasPrefix(line, "+CMS ERROR:")
}

// acquireDirLock implements the exact mkdir $DIR/lock + pid/until protocol of mu300-at.
func (c *ATDClient) acquireDirLock(ctx context.Context, hold time.Duration) (func(), error) {
	lockDir := filepath.Join(c.Dir, "lock")
	deadline := time.Now().Add(max(hold, 5*time.Second))

	for {
		err := os.Mkdir(lockDir, 0o700)
		if err == nil {
			_ = os.WriteFile(filepath.Join(lockDir, "pid"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600)
			until := time.Now().Add(hold).Unix()
			_ = os.WriteFile(filepath.Join(lockDir, "until"), []byte(strconv.FormatInt(until, 10)+"\n"), 0o600)
			return func() {
				_ = os.RemoveAll(lockDir)
			}, nil
		}

		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("mu300-at mkdir lock %s: %w", lockDir, err)
		}

		// Reclaim stale lock if holder PID is dead or 'until' expired.
		if isStaleLock(lockDir) {
			_ = os.RemoveAll(lockDir)
			continue
		}

		if time.Now().After(deadline) {
			return nil, fmt.Errorf("mu300-at lock busy at %s", lockDir)
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(40 * time.Millisecond):
		}
	}
}

func isStaleLock(lockDir string) bool {
	pidBytes, pidErr := os.ReadFile(filepath.Join(lockDir, "pid"))
	if pidErr == nil {
		pid, convErr := strconv.Atoi(strings.TrimSpace(string(pidBytes)))
		if convErr == nil && pid > 0 {
			if _, statErr := os.Stat(fmt.Sprintf("/proc/%d", pid)); errors.Is(statErr, os.ErrNotExist) {
				return true
			}
		}
	}
	untilBytes, untilErr := os.ReadFile(filepath.Join(lockDir, "until"))
	if untilErr == nil {
		until, convErr := strconv.ParseInt(strings.TrimSpace(string(untilBytes)), 10, 64)
		if convErr == nil && until > 0 {
			return time.Now().Unix() > until+2
		}
	}
	// Only fall back to mtime when neither pid nor valid until exists.
	if pidErr != nil && untilErr != nil {
		if fi, err := os.Stat(lockDir); err == nil && time.Since(fi.ModTime()) > 30*time.Second {
			return true
		}
	}
	return false
}

func waitSimControlUnlock(ctx context.Context, maxWait time.Duration) error {
	const simLock = "/run/mu300/sim-control.lock"
	deadline := time.Now().Add(maxWait)
	for {
		if _, err := os.Stat(simLock); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("mu300: SIM slot switch in progress (sim-control.lock held)")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
