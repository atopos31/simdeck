package mu300

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/atopos31/simdeck/pkg/euicc"
)

// Known eSTKme Multi-SE & Management AIDs for dual-chip / ESTKme Plus+ support.
var (
	ESTKSE0AID     = []byte{0xA0, 0x65, 0x73, 0x74, 0x6B, 0x6D, 0x65, 0xFF, 0xFF, 0x49, 0x53, 0x44, 0x2D, 0x52, 0x20, 0x30}
	ESTKSE1AID     = []byte{0xA0, 0x65, 0x73, 0x74, 0x6B, 0x6D, 0x65, 0xFF, 0xFF, 0x49, 0x53, 0x44, 0x2D, 0x52, 0x20, 0x31}
	ESTKProductAID = []byte{0xA0, 0x65, 0x73, 0x74, 0x6B, 0x6D, 0x65, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x6D, 0x67, 0x74}
)

// ATAPDUTransport implements euicc.APDUTransport over an ATCommander
// using 3GPP TS 27.007 AT+CCHO, AT+CGLA, and AT+CCHC (matching lpac/driver/apdu/at.c).
type ATAPDUTransport struct {
	AT      ATCommander
	Timeout time.Duration

	channel byte
}

// NewATAPDUTransport wraps an ATCommander as an euicc.APDUTransport.
func NewATAPDUTransport(at ATCommander) *ATAPDUTransport {
	return &ATAPDUTransport{
		AT:      at,
		Timeout: 10 * time.Second,
	}
}

func (t *ATAPDUTransport) timeout() time.Duration {
	if t.Timeout <= 0 {
		return 10 * time.Second
	}
	return t.Timeout
}

// Connect verifies the modem supports AT+CCHO, AT+CCHC, and AT+CGLA.
func (t *ATAPDUTransport) Connect(ctx context.Context) error {
	if t.AT == nil {
		return errors.New("mu300: nil AT commander")
	}
	t.channel = 0
	for _, probe := range []string{"AT+CCHO=?", "AT+CCHC=?", "AT+CGLA=?"} {
		if _, err := t.AT.SendAT(ctx, probe, t.timeout()); err != nil {
			return fmt.Errorf("mu300: modem missing %s support: %w", probe, err)
		}
	}
	return nil
}

// Disconnect resets local channel state.
func (t *ATAPDUTransport) Disconnect(context.Context) error {
	t.channel = 0
	return nil
}

// OpenLogicalChannel closes any leaked channels (1..4) and opens a logical
// channel to aid via AT+CCHO="<HEX>".
func (t *ATAPDUTransport) OpenLogicalChannel(ctx context.Context, aid []byte) (byte, error) {
	if t.channel != 0 {
		return t.channel, nil
	}
	// Clean up leaked channels 1..4 just like lpac/driver/apdu/at.c.
	for ch := 1; ch <= 4; ch++ {
		_, _ = t.AT.SendAT(ctx, fmt.Sprintf("AT+CCHC=%d", ch), 2*time.Second)
	}

	aidHex := strings.ToUpper(hex.EncodeToString(aid))
	lines, err := t.AT.SendAT(ctx, fmt.Sprintf(`AT+CCHO="%s"`, aidHex), t.timeout())
	if err != nil {
		return 0, fmt.Errorf("mu300: AT+CCHO failed: %w", err)
	}
	for _, line := range lines {
		if rest, ok := strings.CutPrefix(line, "+CCHO:"); ok {
			ch, err := strconv.Atoi(strings.TrimSpace(rest))
			if err != nil || ch <= 0 || ch > 19 {
				return 0, fmt.Errorf("mu300: invalid +CCHO channel %q", line)
			}
			t.channel = byte(ch)
			return t.channel, nil
		}
	}
	return 0, fmt.Errorf("mu300: +CCHO response missing in %v", lines)
}

// CloseLogicalChannel closes channel via AT+CCHC=<channel>.
func (t *ATAPDUTransport) CloseLogicalChannel(ctx context.Context, channel byte) error {
	if channel == 0 {
		channel = t.channel
	}
	if channel == 0 {
		return nil
	}
	_, err := t.AT.SendAT(ctx, fmt.Sprintf("AT+CCHC=%d", channel), 3*time.Second)
	t.channel = 0
	return err
}

// Transmit sends an APDU via AT+CGLA=<ch>,<hexlen>,"<HEX>" and decodes +CGLA.
func (t *ATAPDUTransport) Transmit(ctx context.Context, tx []byte) ([]byte, error) {
	if t.channel == 0 {
		return nil, errors.New("mu300: logical channel not open")
	}
	hexTX := strings.ToUpper(hex.EncodeToString(tx))
	cmd := fmt.Sprintf(`AT+CGLA=%d,%d,"%s"`, t.channel, len(hexTX), hexTX)
	lines, err := t.AT.SendAT(ctx, cmd, t.timeout())
	if err != nil {
		return nil, fmt.Errorf("mu300: AT+CGLA failed: %w", err)
	}

	for _, line := range lines {
		rest, ok := strings.CutPrefix(line, "+CGLA:")
		if !ok {
			continue
		}
		_, hexPart, ok := strings.Cut(strings.TrimSpace(rest), ",")
		if !ok {
			return nil, fmt.Errorf("mu300: malformed +CGLA line %q", line)
		}
		hexPart = strings.Trim(strings.TrimSpace(hexPart), `"`)
		rx, err := hex.DecodeString(hexPart)
		if err != nil {
			return nil, fmt.Errorf("mu300: decode +CGLA hex %q: %w", hexPart, err)
		}
		return rx, nil
	}

	return nil, fmt.Errorf("mu300: +CGLA response missing in %v", lines)
}

// Ensure compile-time interface satisfaction.
var _ euicc.APDUTransport = (*ATAPDUTransport)(nil)
