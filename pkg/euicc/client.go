package euicc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
)

// Client is the stateful SGP.22 eUICC session context
// (1-to-1 equivalent of struct euicc_ctx in euicc.h / euicc.c).
type Client struct {
	APDU          APDUTransport
	HTTP          HTTPTransport
	AID           []byte
	MSS           int
	ServerAddress string

	logicChannel byte
	connected    bool
	channelOpen  bool

	// Session state populated during ES9+/ES10b download & discovery flows
	// (mirrors ctx->http._internal in lpac).
	httpState httpSessionState

	// LastStatus holds the last ES9+/ES11 server status returned.
	LastStatus HTTPStatus
}

// HTTPStatus matches struct euicc_ctx.http.status.
type HTTPStatus struct {
	Code    int    `json:"code"`
	Message string `json:"message,omitempty"`
}

type httpSessionState struct {
	transactionID               string
	transactionIDBin            []byte
	b64EUICCChallenge           string
	b64EUICCInfo1               string
	authenticateServerParam     *AuthenticateServerParam
	b64AuthenticateServerResp   string
	prepareDownloadParam        *PrepareDownloadParam
	b64PrepareDownloadResp      string
	b64BoundProfilePackage      string
	b64CancelSessionResp        string
}

// ClientOption configures a Client via functional options.
type ClientOption func(*Client)

// WithAID overrides the ISD-R AID (e.g., for eSTK multi-SE slots).
func WithAID(aid []byte) ClientOption {
	return func(c *Client) {
		c.AID = slices.Clone(aid)
	}
}

// WithMSS sets the ES10x STORE DATA maximum segment size (1..255).
func WithMSS(mss int) ClientOption {
	return func(c *Client) {
		c.MSS = mss
	}
}

// WithHTTPTransport sets a custom HTTPTransport.
func WithHTTPTransport(h HTTPTransport) ClientOption {
	return func(c *Client) {
		c.HTTP = h
	}
}

// NewClient creates a new SGP.22 Client using the supplied APDUTransport.
// By default it uses an HTTP transport matching lpac's curl driver (skipping
// WebPKI CA checks because GSMA SM-DP+ servers present GSMA RSP CI certificates
// rather than browser CAs, while eUICC hardware enforces mutual ECDSA auth).
func NewClient(apdu APDUTransport, opts ...ClientOption) *Client {
	c := &Client{
		APDU: apdu,
		HTTP: NewDefaultHTTPTransport(0, true),
		AID:  slices.Clone(DefaultISDRAID),
		MSS:  DefaultES10xMSS,
	}
	for _, opt := range opts {
		opt(c)
	}
	if len(c.AID) == 0 {
		c.AID = slices.Clone(DefaultISDRAID)
	}
	if c.MSS <= 0 || c.MSS > 255 {
		c.MSS = DefaultES10xMSS
	}
	return c
}

// Init connects the APDU interface and opens a logical channel to ISD-R
// (1-to-1 equivalent of euicc_init).
func (c *Client) Init(ctx context.Context) error {
	if c.APDU == nil {
		return errors.New("euicc: nil APDU transport")
	}
	if err := c.APDU.Connect(ctx); err != nil {
		return fmt.Errorf("euicc: connect APDU: %w", err)
	}
	c.connected = true

	ch, err := c.APDU.OpenLogicalChannel(ctx, c.AID)
	if err != nil {
		_ = c.APDU.Disconnect(ctx)
		c.connected = false
		return fmt.Errorf("euicc: open logical channel: %w", err)
	}
	c.logicChannel = ch
	c.channelOpen = true
	return nil
}

// Close closes the ISD-R logical channel, disconnects APDU, and clears session state
// (1-to-1 equivalent of euicc_fini + euicc_http_cleanup).
func (c *Client) Close(ctx context.Context) error {
	var errs []error
	if c.APDU != nil {
		if c.channelOpen {
			if err := c.APDU.CloseLogicalChannel(ctx, c.logicChannel); err != nil {
				errs = append(errs, err)
			}
			c.channelOpen = false
			c.logicChannel = 0
		}
		if c.connected {
			if err := c.APDU.Disconnect(ctx); err != nil {
				errs = append(errs, err)
			}
			c.connected = false
		}
	}
	c.ResetHTTPSession()
	return errors.Join(errs...)
}

// ResetHTTPSession clears all transient ES9+/ES10b session buffers
// (1-to-1 equivalent of euicc_http_cleanup).
func (c *Client) ResetHTTPSession() {
	c.httpState = httpSessionState{}
}

// LogicChannel returns the currently open ISO 7816 logical channel ID.
func (c *Client) LogicChannel() byte {
	return c.logicChannel
}

// ES10xCommand transmits a DER-encoded ES10x payload via segmented STORE DATA
// APDUs (0x80 0xE2 P1=0x11/0x91 P2=seq) and reassembles GET RESPONSE (0x61 -> 0xC0)
// chunks (1-to-1 equivalent of es10x_command / es10x_command_iter in euicc.c).
func (c *Client) ES10xCommand(ctx context.Context, req []byte) ([]byte, error) {
	if c.APDU == nil || !c.channelOpen {
		return nil, errors.New("euicc: logical channel not open")
	}

	cla := (apduCLAEUICC & 0xF0) | (c.logicChannel & 0x0F)
	mss := c.MSS
	if mss <= 0 || mss > 255 {
		mss = DefaultES10xMSS
	}

	var respBuf bytes.Buffer
	var seq byte

	// Send at least one APDU even if req is empty.
	offset := 0
	for {
		remaining := len(req) - offset
		chunkLen := min(remaining, mss)
		chunk := req[offset : offset+chunkLen]
		offset += chunkLen

		p1 := apduP1Continue
		if offset >= len(req) {
			p1 = apduP1Last
		}

		res, err := transmitAPDU(ctx, c.APDU, cla, apduINSStoreData, p1, seq, chunk, nil)
		if err != nil {
			return nil, err
		}
		seq++

		// Reassemble response across SW1=0x61 GET RESPONSE continuations.
		for {
			respBuf.Write(res.data)
			if res.sw1 == apduSW1MoreData {
				le := res.sw2
				res, err = transmitAPDU(ctx, c.APDU, cla, apduINSGetResponse, 0x00, 0x00, nil, &le)
				if err != nil {
					return nil, err
				}
				continue
			}
			if (res.sw1 & apduSW1SuccessMask) != apduSW1SuccessPrefix {
				return nil, &APDUError{SW1: res.sw1, SW2: res.sw2}
			}
			break
		}

		if offset >= len(req) {
			break
		}
	}

	return respBuf.Bytes(), nil
}
