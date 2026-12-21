package mu300_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/atopos31/simdeck/pkg/euicc"
	"github.com/atopos31/simdeck/pkg/mu300"
)

func TestParseSMSContentAndOTP(t *testing.T) {
	raw := `id: 000007
dir: mt
status: unread
from: +447700900123
scts: 2026-12-21 10:15:30
received: 1700001000
sim_index: 1
coding: ucs2
fingerprint: aabbccddeeff00112233445566778899
length: 48

【DemoBank】您的登录验证码为 482910，5分钟内有效。
`
	msg := mu300.ParseSMSContent(raw, "000007")
	if msg.ID != "000007" || msg.Dir != "mt" || msg.Status != "unread" || msg.Peer != "+447700900123" {
		t.Fatalf("unexpected headers: %+v", msg)
	}
	if msg.OTPCode != "482910" {
		t.Fatalf("OTPCode = %q, want 482910", msg.OTPCode)
	}
	if got := mu300.ExtractOTP("Welcome to DemoTel roaming in 2026."); got != "" {
		t.Fatalf("unexpected OTP false positive: %q", got)
	}
	if got := mu300.ExtractOTP("Your verification code is 739204."); got != "739204" {
		t.Fatalf("ExtractOTP English = %q, want 739204", got)
	}
}

func TestParseCCIDAndCNUMLines(t *testing.T) {
	got := mu300.ParseCCIDLines([]string{`+CCID: "8900000000000000001F"`})
	if got != "8900000000000000001" {
		t.Fatalf("ParseCCIDLines = %q, want 8900000000000000001", got)
	}

	if num := mu300.ParseCNUMLines([]string{`+CNUM: "","447700900123",145`}); num != "+447700900123" {
		t.Fatalf("ParseCNUMLines intl = %q, want +447700900123", num)
	}
	if num := mu300.ParseCNUMLines([]string{`+CNUM: "Main Line","+447700900123",145`}); num != "+447700900123" {
		t.Fatalf("ParseCNUMLines already-plus = %q, want +447700900123", num)
	}
	if num := mu300.ParseCNUMLines([]string{`+CNUM: "","",129`}); num != "" {
		t.Fatalf("ParseCNUMLines empty = %q, want empty", num)
	}
	if norm, err := mu300.NormalizeMSISDN("+44 7700-900123"); err != nil || norm != "+447700900123" {
		t.Fatalf("NormalizeMSISDN = %q, %v", norm, err)
	}
}

func TestSMSManagerCardAttribution(t *testing.T) {
	dir := t.TempDir()
	msgDir := filepath.Join(dir, "pool", "msg")
	if err := os.MkdirAll(msgDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Pre-existing historical message before SimDeck starts.
	histMsg := "id: 000001\ndir: mt\nstatus: read\nfrom: DemoTel\nscts: 2026-12-20 08:00:00\nreceived: 1700000100\nfingerprint: fp-hist-1\n\nHistorical welcome message\n"
	if err := os.WriteFile(filepath.Join(msgDir, "000001"), []byte(histMsg), 0o600); err != nil {
		t.Fatal(err)
	}

	activeICCID := "8900000000000000001"
	activeMSISDN := "447700900101"
	at := &fakeAT{
		reply: func(cmd string) ([]string, error) {
			switch cmd {
			case "AT+CCID":
				return []string{`+CCID: "` + activeICCID + `F"`}, nil
			case "AT+CNUM":
				if activeMSISDN == "" {
					return nil, nil
				}
				return []string{`+CNUM: "","` + activeMSISDN + `",145`}, nil
			default:
				return nil, nil
			}
		},
	}

	metaPath := filepath.Join(dir, "simdeck", "sms-meta.json")
	mgr := mu300.NewSMSManager(filepath.Join(dir, "pool"), metaPath, at, nil)
	mgr.SyncProfiles([]euicc.ProfileInfo{
		{ICCID: "8900000000000000001", ProfileNickname: "Travel UK", ServiceProviderName: "DemoTel", ProfileState: euicc.ProfileStateEnabled},
		{ICCID: "8900000000000000002", ProfileNickname: "SG Roam", ServiceProviderName: "RoamTel", ProfileState: euicc.ProfileStateDisabled},
	})

	ctx := context.Background()
	mgr.Bootstrap(ctx)

	// New message arrives on Card 1.
	time.Sleep(10 * time.Millisecond)
	msg2 := "id: 000002\ndir: mt\nstatus: unread\nfrom: +447700900111\nscts: 2026-12-21 12:00:00\nreceived: 1700000200\nfingerprint: fp-card1\n\nCode: 123456\n"
	if err := os.WriteFile(filepath.Join(msgDir, "000002"), []byte(msg2), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := mgr.ScanAndTag(ctx, true); err != nil {
		t.Fatal(err)
	}

	// Switch SIM to Card 2 (no EF_MSISDN) and receive another SMS.
	activeICCID = "8900000000000000002"
	activeMSISDN = ""
	mgr.RefreshActiveCard(ctx, activeICCID)

	// Card 1 must retain its cached SIM MSISDN even after switching to Card 2!
	metaMap := mgr.CardMetaMap()
	if metaMap["8900000000000000001"].MSISDN != "+447700900101" || metaMap["8900000000000000001"].MSISDNSource != "sim" {
		t.Fatalf("Card 1 lost cached MSISDN after switch: %+v", metaMap["8900000000000000001"])
	}
	// Manual override on Card 2 persists.
	if err := mgr.SetCardMSISDN("8900000000000000002", "+65 9000-0102"); err != nil {
		t.Fatal(err)
	}
	if got := mgr.CardMetaMap()["8900000000000000002"]; got.MSISDN != "+6590000102" || got.MSISDNSource != "manual" {
		t.Fatalf("Card 2 manual MSISDN mismatch: %+v", got)
	}
	msg3 := "id: 000003\ndir: mt\nstatus: unread\nfrom: RoamTel\nscts: 2026-12-21 12:05:00\nreceived: 1700000300\nfingerprint: fp-card2\n\nWelcome to Singapore!\n"
	if err := os.WriteFile(filepath.Join(msgDir, "000003"), []byte(msg3), 0o600); err != nil {
		t.Fatal(err)
	}

	resp, err := mgr.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if resp.TotalCount != 3 || resp.UnreadCount != 2 {
		t.Fatalf("counts = %d/%d, want 3/2", resp.TotalCount, resp.UnreadCount)
	}
	// Newest first: 000003 (Card 2), 000002 (Card 1), 000001 (historical)
	if resp.Messages[0].CardLabel != "SG Roam" || resp.Messages[0].CardSource != "live" {
		t.Fatalf("msg 3 attribution = %+v", resp.Messages[0])
	}
	if resp.Messages[1].CardLabel != "Travel UK" || resp.Messages[1].CardSource != "live" {
		t.Fatalf("msg 2 attribution = %+v", resp.Messages[1])
	}
	if resp.Messages[2].CardICCID != "" || resp.Messages[2].CardSource != "historical" {
		t.Fatalf("msg 1 should remain historical: %+v", resp.Messages[2])
	}

	// Manually assign historical message to Card 1.
	if err := mgr.AssignCard("000001", "8900000000000000001"); err != nil {
		t.Fatal(err)
	}
	filtered, err := mgr.List(ctx, "8900000000000000001")
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Messages) != 2 {
		t.Fatalf("filtered len = %d, want 2", len(filtered.Messages))
	}
}
