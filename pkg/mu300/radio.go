package mu300

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// RedialResult describes the steps performed during a safe radio + WAN redial.
type RedialResult struct {
	RadioCycled bool   `json:"radioCycled"`
	WANRestarted bool  `json:"wanRestarted"`
	Method      string `json:"method"`
}

// CycleRadioAndWAN safely detaches any lingering PDP/GTP tunnel from a previous
// eSIM profile, cycles the modem RF protocol stack in-memory (AT+SFUN=5 -> AT+SFUN=4,
// falling back to AT+CFUN=4 -> AT+CFUN=1 without modifying /etc/mu300/sim-radio),
// and restarts the OpenWrt WAN interface (ifdown wan && ifup wan) so the newly
// enabled eSIM acquires its own native carrier IP and DNS.
func CycleRadioAndWAN(ctx context.Context, at ATCommander) (*RedialResult, error) {
	res := &RedialResult{}

	// 1. Bring down OpenWrt WAN cleanly if ifdown exists (flushes old IP & DNS).
	if ifdownPath, err := exec.LookPath("ifdown"); err == nil {
		cmdCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		_ = exec.CommandContext(cmdCtx, ifdownPath, "wan").Run()
		cancel()
	}

	// 2. Ensure PDP context 1 is deactivated and cycle RF stack on the modem.
	if at != nil {
		_, _ = at.SendAT(ctx, "AT+CGACT=0,1", 5*time.Second)

		// Prefer Unisoc vendor RIL sequence (AT+SFUN=5 off keeping SIM powered,
		// AT+SFUN=4 back on) per mu300-linux mobile-data; fall back to standard CFUN.
		if _, err := at.SendAT(ctx, "AT+SFUN=5", 20*time.Second); err == nil {
			res.Method = "sfun"
			sleepCtx(ctx, 1500*time.Millisecond)
			if _, err := at.SendAT(ctx, "AT+SFUN=4", 25*time.Second); err != nil {
				return res, fmt.Errorf("mu300: AT+SFUN=4 radio restore failed: %w", err)
			}
			res.RadioCycled = true
		} else {
			res.Method = "cfun"
			_, _ = at.SendAT(ctx, "AT+CFUN=4", 15*time.Second)
			sleepCtx(ctx, 1500*time.Millisecond)
			if _, err := at.SendAT(ctx, "AT+CFUN=1", 20*time.Second); err != nil {
				return res, fmt.Errorf("mu300: AT+CFUN=1 radio restore failed: %w", err)
			}
			res.RadioCycled = true
		}

		// Wait up to 12s for +CFUN: 1 before bringing WAN up.
		for range 6 {
			lines, err := at.SendAT(ctx, "AT+CFUN?", 3*time.Second)
			if err == nil && hasCFUN1(lines) {
				break
			}
			sleepCtx(ctx, 2*time.Second)
		}
	}

	// 3. Bring OpenWrt WAN back up so mobile-data dials on the active eSIM IMSI.
	if ifupPath, err := exec.LookPath("ifup"); err == nil {
		cmdCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		if err := exec.CommandContext(cmdCtx, ifupPath, "wan").Run(); err == nil {
			res.WANRestarted = true
		}
		cancel()
	}

	return res, nil
}

func hasCFUN1(lines []string) bool {
	for _, l := range lines {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "+CFUN:"); ok {
			if strings.TrimSpace(rest) == "1" {
				return true
			}
		}
	}
	return false
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
