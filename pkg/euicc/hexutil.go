package euicc

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrInvalidHex indicates malformed hex input.
	ErrInvalidHex = errors.New("euicc: invalid hex string")
	// ErrInvalidGSMBCD indicates a non-BCD character in ICCID/IMEI input.
	ErrInvalidGSMBCD = errors.New("euicc: invalid GSM-BCD string")
)

// BytesToHex encodes bytes as a lowercase hexadecimal string
// (1-to-1 equivalent of euicc_hexutil_bin2hex).
func BytesToHex(src []byte) string {
	return hex.EncodeToString(src)
}

// HexToBytes decodes a hexadecimal string into bytes
// (1-to-1 equivalent of euicc_hexutil_hex2bin).
func HexToBytes(s string) ([]byte, error) {
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidHex, err)
	}
	return b, nil
}

// GSMBCDToBytes encodes a digit/F string (such as ICCID or IMEI) into
// nibble-swapped GSM-BCD bytes, padded with 0xFF up to padTo bytes
// (1-to-1 equivalent of euicc_hexutil_gsmbcd2bin).
func GSMBCDToBytes(s string, padTo int) ([]byte, error) {
	n := (len(s) + 1) / 2
	outLen := max(n, padTo)
	out := make([]byte, outLen)

	idx := 0
	for i := 0; i < len(s); i += 2 {
		lowChar := s[i]
		highChar := byte('F')
		if i+1 < len(s) {
			highChar = s[i+1]
		}

		lowVal, ok := parseBCDNibble(lowChar)
		if !ok {
			return nil, fmt.Errorf("%w: unexpected byte %q", ErrInvalidGSMBCD, lowChar)
		}
		highVal, ok := parseBCDNibble(highChar)
		if !ok {
			return nil, fmt.Errorf("%w: unexpected byte %q", ErrInvalidGSMBCD, highChar)
		}

		out[idx] = (highVal << 4) | lowVal
		idx++
	}

	for ; idx < outLen; idx++ {
		out[idx] = 0xFF
	}
	return out, nil
}

// BytesToGSMBCD decodes nibble-swapped GSM-BCD bytes into a lowercase string
// with trailing 'f' padding stripped
// (1-to-1 equivalent of euicc_hexutil_bin2gsmbcd).
func BytesToGSMBCD(src []byte) string {
	hexStr := hex.EncodeToString(src)
	buf := []byte(hexStr)
	for i := 0; i+1 < len(buf); i += 2 {
		buf[i], buf[i+1] = buf[i+1], buf[i]
	}
	return strings.TrimRight(string(buf), "f")
}

func parseBCDNibble(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c == 'F' || c == 'f':
		return 0x0F, true
	default:
		return 0, false
	}
}
