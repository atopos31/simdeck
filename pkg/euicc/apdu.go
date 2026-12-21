package euicc

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// DefaultISDRAID is the GSMA SGP.22 default ISD-R Application Identifier
// (A0000005591010FFFFFFFF8900000100).
var DefaultISDRAID = []byte{
	0xA0, 0x00, 0x00, 0x05, 0x59, 0x10, 0x10, 0xFF,
	0xFF, 0xFF, 0xFF, 0x89, 0x00, 0x00, 0x01, 0x00,
}

const (
	// DefaultES10xMSS is the default maximum segment size for STORE DATA APDU chunks
	// matching lpac's euicc_init default (120 bytes).
	DefaultES10xMSS = 120

	apduCLAEUICC         byte = 0x80
	apduINSStoreData     byte = 0xE2
	apduINSGetResponse   byte = 0xC0
	apduP1Continue       byte = 0x11
	apduP1Last           byte = 0x91
	apduSW1MoreData      byte = 0x61
	apduSW1SuccessMask   byte = 0xF0
	apduSW1SuccessPrefix byte = 0x90
)

// APDUTransport is the pluggable hardware interface for sending ISO 7816-4 APDUs
// to the eUICC (1-to-1 equivalent of struct euicc_apdu_interface).
type APDUTransport interface {
	Connect(ctx context.Context) error
	Disconnect(ctx context.Context) error
	OpenLogicalChannel(ctx context.Context, aid []byte) (byte, error)
	CloseLogicalChannel(ctx context.Context, channel byte) error
	Transmit(ctx context.Context, tx []byte) ([]byte, error)
}

// HTTPTransport is the pluggable HTTPS client for ES9+ / ES11 communication
// (1-to-1 equivalent of struct euicc_http_interface).
type HTTPTransport interface {
	Post(ctx context.Context, url string, headers map[string]string, body []byte) (statusCode int, respBody []byte, err error)
}

// APDUError represents an unexpected ISO 7816 status word from the eUICC.
type APDUError struct {
	SW1 byte
	SW2 byte
}

func (e *APDUError) Error() string {
	return fmt.Sprintf("euicc: APDU status word %02X%02X", e.SW1, e.SW2)
}

// ErrShortAPDUResponse indicates an APDU response shorter than the 2-byte SW1/SW2 trailer.
var ErrShortAPDUResponse = errors.New("euicc: APDU response shorter than 2 bytes")

type apduResponse struct {
	data []byte
	sw1  byte
	sw2  byte
}

// transmitAPDU builds and sends a single ISO 7816-4 Case 2/3/4 short APDU
// (1-to-1 equivalent of euicc_apdu_transmit in interface.c).
func transmitAPDU(ctx context.Context, transport APDUTransport, cla, ins, p1, p2 byte, data []byte, le *byte) (apduResponse, error) {
	tx := make([]byte, 0, 4+1+len(data)+1)
	tx = append(tx, cla, ins, p1, p2)
	if len(data) > 0 {
		tx = append(tx, byte(len(data)))
		tx = append(tx, data...)
	}
	if le != nil {
		tx = append(tx, *le)
	}

	rx, err := transport.Transmit(ctx, tx)
	if err != nil {
		return apduResponse{}, err
	}
	if len(rx) < 2 {
		return apduResponse{}, ErrShortAPDUResponse
	}
	return apduResponse{
		data: rx[:len(rx)-2],
		sw1:  rx[len(rx)-2],
		sw2:  rx[len(rx)-1],
	}, nil
}

// DefaultHTTPTransport implements HTTPTransport using Go's net/http.Client.
type DefaultHTTPTransport struct {
	Client *http.Client
}

// NewDefaultHTTPTransport returns an HTTPTransport configured for GSMA RSP TLS.
// When insecureSkipVerify is true, certificate verification is disabled
// (matching LPAC_HTTP_SSL_VERIFY=0 for GSMA test CI servers).
func NewDefaultHTTPTransport(timeout time.Duration, insecureSkipVerify bool) *DefaultHTTPTransport {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: insecureSkipVerify, //nolint:gosec // user-configurable like LPAC_HTTP_SSL_VERIFY
	}
	return &DefaultHTTPTransport{
		Client: &http.Client{
			Timeout:   timeout,
			Transport: tr,
		},
	}
}

// Post sends an HTTP POST request with the specified headers and body.
func (t *DefaultHTTPTransport) Post(ctx context.Context, url string, headers map[string]string, body []byte) (int, []byte, error) {
	client := t.Client
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, respBody, nil
}
