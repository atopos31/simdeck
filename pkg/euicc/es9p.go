package euicc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	es9pUserAgent     = "gsma-rsp-lpad"
	es9pAdminProtocol = "gsma/rsp/v2.2.0"

	es9pEndpointInitiateAuth   = "/gsma/rsp2/es9plus/initiateAuthentication"
	es9pEndpointAuthClient     = "/gsma/rsp2/es9plus/authenticateClient"
	es9pEndpointGetBPP         = "/gsma/rsp2/es9plus/getBoundProfilePackage"
	es9pEndpointCancelSession  = "/gsma/rsp2/es9plus/cancelSession"
	es9pEndpointHandleNotify   = "/gsma/rsp2/es9plus/handleNotification"
)

// ES9PError represents a protocol-level error returned by an SM-DP+ or SM-DS server.
type ES9PError struct {
	HTTPStatus  int    `json:"httpStatus"`
	Status      string `json:"status,omitempty"`
	SubjectCode string `json:"subjectCode,omitempty"`
	ReasonCode  string `json:"reasonCode,omitempty"`
	Message     string `json:"message,omitempty"`
}

func (e *ES9PError) Error() string {
	if e.SubjectCode != "" || e.ReasonCode != "" {
		if e.Message != "" {
			return fmt.Sprintf("es9+: %s (%s/%s): %s", e.Status, e.SubjectCode, e.ReasonCode, e.Message)
		}
		return fmt.Sprintf("es9+: %s (%s/%s)", e.Status, e.SubjectCode, e.ReasonCode)
	}
	if e.Message != "" {
		return fmt.Sprintf("es9+: HTTP %d: %s", e.HTTPStatus, e.Message)
	}
	return fmt.Sprintf("es9+: HTTP %d", e.HTTPStatus)
}

type es9pResponseHeader struct {
	FunctionExecutionStatus struct {
		Status         string `json:"status"`
		StatusCodeData *struct {
			SubjectCode       string `json:"subjectCode"`
			ReasonCode        string `json:"reasonCode"`
			SubjectIdentifier string `json:"subjectIdentifier"`
			Message           string `json:"message"`
		} `json:"statusCodeData"`
	} `json:"functionExecutionStatus"`
}

type es9pEnvelope struct {
	Header *es9pResponseHeader `json:"header"`
}

func buildES9PURL(serverAddress, endpoint string) (string, error) {
	addr := strings.TrimSpace(serverAddress)
	if addr == "" {
		return "", errors.New("es9+: empty server address")
	}
	addr = strings.TrimRight(addr, "/")
	if strings.HasPrefix(addr, "https://") || strings.HasPrefix(addr, "http://") {
		return addr + endpoint, nil
	}
	return "https://" + addr + endpoint, nil
}

func stripBase64Whitespace(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\r', '\n', ' ', '\t':
			return -1
		default:
			return r
		}
	}, s)
}

func (c *Client) es9pPostJSON(ctx context.Context, serverAddress, endpoint string, reqPayload any, out any) error {
	if c.HTTP == nil {
		return errors.New("es9+: nil HTTP transport")
	}
	url, err := buildES9PURL(serverAddress, endpoint)
	if err != nil {
		return err
	}
	body, err := json.Marshal(reqPayload)
	if err != nil {
		return err
	}

	headers := map[string]string{
		"User-Agent":       es9pUserAgent,
		"X-Admin-Protocol": es9pAdminProtocol,
		"Content-Type":     "application/json",
	}

	c.LastStatus = HTTPStatus{}
	statusCode, respBody, err := c.HTTP.Post(ctx, url, headers, body)
	if err != nil {
		return fmt.Errorf("es9+ POST %s: %w", endpoint, err)
	}

	c.LastStatus.Code = statusCode
	if statusCode < 200 || statusCode >= 300 {
		errObj := &ES9PError{HTTPStatus: statusCode, Message: strings.TrimSpace(string(respBody))}
		c.LastStatus.Message = errObj.Error()
		return errObj
	}

	// 204 No Content or empty body (valid for handleNotification / cancelSession).
	if len(bytesTrimSpace(respBody)) == 0 {
		return nil
	}

	var env es9pEnvelope
	if err := json.Unmarshal(respBody, &env); err != nil {
		return fmt.Errorf("es9+ decode envelope: %w", err)
	}

	if env.Header != nil {
		fes := env.Header.FunctionExecutionStatus
		switch fes.Status {
		case "Executed-Success", "Executed-WithWarning", "":
			// OK
		default:
			errObj := &ES9PError{
				HTTPStatus: statusCode,
				Status:     fes.Status,
			}
			if fes.StatusCodeData != nil {
				errObj.SubjectCode = fes.StatusCodeData.SubjectCode
				errObj.ReasonCode = fes.StatusCodeData.ReasonCode
				errObj.Message = fes.StatusCodeData.Message
				if desc := ES9pErrorMessage(errObj.SubjectCode, errObj.ReasonCode); desc != "" {
					if errObj.Message == "" {
						errObj.Message = desc
					} else if !strings.Contains(errObj.Message, desc) {
						errObj.Message = errObj.Message + " (" + desc + ")"
					}
				}
			}
			c.LastStatus.Message = errObj.Error()
			return errObj
		}
	}

	if out != nil {
		if err := json.Unmarshal(respBody, out); err != nil {
			return fmt.Errorf("es9+ decode body: %w", err)
		}
	}
	return nil
}

func bytesTrimSpace(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}

// ES9pInitiateAuthentication sends euiccChallenge + euiccInfo1 to SM-DP+/SM-DS
// and stores transactionId + AuthenticateServerParam in the session
// (1-to-1 with es9p_initiate_authentication).
func (c *Client) ES9pInitiateAuthentication(ctx context.Context) error {
	if c.httpState.b64EUICCChallenge == "" || c.httpState.b64EUICCInfo1 == "" {
		return errors.New("es9+: missing euiccChallenge or euiccInfo1 in session")
	}

	req := struct {
		EUICCChallenge string `json:"euiccChallenge"`
		EUICCInfo1     string `json:"euiccInfo1"`
		SMDPAddress    string `json:"smdpAddress"`
	}{
		EUICCChallenge: c.httpState.b64EUICCChallenge,
		EUICCInfo1:     c.httpState.b64EUICCInfo1,
		SMDPAddress:    strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(c.ServerAddress), "https://"), "http://"),
	}

	var resp struct {
		TransactionID       string `json:"transactionId"`
		ServerSigned1       string `json:"serverSigned1"`
		ServerSignature1    string `json:"serverSignature1"`
		EUICCCiPKIdToBeUsed string `json:"euiccCiPKIdToBeUsed"`
		ServerCertificate   string `json:"serverCertificate"`
	}

	if err := c.es9pPostJSON(ctx, c.ServerAddress, es9pEndpointInitiateAuth, req, &resp); err != nil {
		return err
	}

	c.httpState.transactionID = resp.TransactionID
	c.httpState.authenticateServerParam = &AuthenticateServerParam{
		ServerSigned1:       stripBase64Whitespace(resp.ServerSigned1),
		ServerSignature1:    stripBase64Whitespace(resp.ServerSignature1),
		EUICCCiPKIdToBeUsed: stripBase64Whitespace(resp.EUICCCiPKIdToBeUsed),
		ServerCertificate:   stripBase64Whitespace(resp.ServerCertificate),
	}
	c.httpState.b64EUICCChallenge = ""
	c.httpState.b64EUICCInfo1 = ""
	return nil
}

// ES9pAuthenticateClient sends authenticateServerResponse to SM-DP+ and stores
// PrepareDownloadParam (including ProfileMetadata) in the session
// (1-to-1 with es9p_authenticate_client).
func (c *Client) ES9pAuthenticateClient(ctx context.Context) error {
	if c.httpState.b64AuthenticateServerResp == "" {
		return errors.New("es9+: missing authenticateServerResponse in session")
	}

	req := struct {
		TransactionID              string `json:"transactionId"`
		AuthenticateServerResponse string `json:"authenticateServerResponse"`
	}{
		TransactionID:              c.httpState.transactionID,
		AuthenticateServerResponse: c.httpState.b64AuthenticateServerResp,
	}

	var resp struct {
		TransactionID   string `json:"transactionId"`
		ProfileMetadata string `json:"profileMetadata"`
		SMDPSigned2     string `json:"smdpSigned2"`
		SMDPSignature2  string `json:"smdpSignature2"`
		SMDPCertificate string `json:"smdpCertificate"`
	}

	if err := c.es9pPostJSON(ctx, c.ServerAddress, es9pEndpointAuthClient, req, &resp); err != nil {
		return err
	}

	if resp.TransactionID != "" {
		c.httpState.transactionID = resp.TransactionID
	}
	c.httpState.prepareDownloadParam = &PrepareDownloadParam{
		ProfileMetadata: stripBase64Whitespace(resp.ProfileMetadata),
		SMDPSigned2:     stripBase64Whitespace(resp.SMDPSigned2),
		SMDPSignature2:  stripBase64Whitespace(resp.SMDPSignature2),
		SMDPCertificate: stripBase64Whitespace(resp.SMDPCertificate),
	}
	c.httpState.b64AuthenticateServerResp = ""
	return nil
}

// ES9pGetBoundProfilePackage sends prepareDownloadResponse to SM-DP+ and stores
// the base64 BoundProfilePackage in the session
// (1-to-1 with es9p_get_bound_profile_package).
func (c *Client) ES9pGetBoundProfilePackage(ctx context.Context) error {
	if c.httpState.b64PrepareDownloadResp == "" {
		return errors.New("es9+: missing prepareDownloadResponse in session")
	}

	req := struct {
		TransactionID           string `json:"transactionId"`
		PrepareDownloadResponse string `json:"prepareDownloadResponse"`
	}{
		TransactionID:           c.httpState.transactionID,
		PrepareDownloadResponse: c.httpState.b64PrepareDownloadResp,
	}

	var resp struct {
		TransactionID       string `json:"transactionId"`
		BoundProfilePackage string `json:"boundProfilePackage"`
	}

	if err := c.es9pPostJSON(ctx, c.ServerAddress, es9pEndpointGetBPP, req, &resp); err != nil {
		return err
	}

	c.httpState.b64BoundProfilePackage = stripBase64Whitespace(resp.BoundProfilePackage)
	c.httpState.b64PrepareDownloadResp = ""
	return nil
}

// ES9pCancelSession sends cancelSessionResponse to SM-DP+
// (1-to-1 with es9p_cancel_session).
func (c *Client) ES9pCancelSession(ctx context.Context) error {
	if c.httpState.b64CancelSessionResp == "" {
		return errors.New("es9+: missing cancelSessionResponse in session")
	}

	req := struct {
		TransactionID         string `json:"transactionId"`
		CancelSessionResponse string `json:"cancelSessionResponse"`
	}{
		TransactionID:         c.httpState.transactionID,
		CancelSessionResponse: c.httpState.b64CancelSessionResp,
	}

	if err := c.es9pPostJSON(ctx, c.ServerAddress, es9pEndpointCancelSession, req, nil); err != nil {
		return err
	}
	c.httpState.b64CancelSessionResp = ""
	return nil
}

// ES9pHandleNotification uploads a signed base64 PendingNotification to serverAddress
// (1-to-1 with es9p_handle_notification).
func (c *Client) ES9pHandleNotification(ctx context.Context, serverAddress, b64PendingNotification string) error {
	if serverAddress == "" {
		serverAddress = c.ServerAddress
	}
	req := struct {
		PendingNotification string `json:"pendingNotification"`
	}{
		PendingNotification: b64PendingNotification,
	}
	return c.es9pPostJSON(ctx, serverAddress, es9pEndpointHandleNotify, req, nil)
}

// ES11AuthenticateClient queries an SM-DS server for pending RSP event SM-DP+ addresses
// (1-to-1 with es11_authenticate_client).
func (c *Client) ES11AuthenticateClient(ctx context.Context) ([]string, error) {
	if c.httpState.b64AuthenticateServerResp == "" {
		return nil, errors.New("es11: missing authenticateServerResponse in session")
	}

	req := struct {
		TransactionID              string `json:"transactionId"`
		AuthenticateServerResponse string `json:"authenticateServerResponse"`
	}{
		TransactionID:              c.httpState.transactionID,
		AuthenticateServerResponse: c.httpState.b64AuthenticateServerResp,
	}

	var resp struct {
		EventEntries []struct {
			EventID          string `json:"eventId"`
			RSPServerAddress string `json:"rspServerAddress"`
		} `json:"eventEntries"`
	}

	if err := c.es9pPostJSON(ctx, c.ServerAddress, es9pEndpointAuthClient, req, &resp); err != nil {
		return nil, err
	}

	addrs := make([]string, 0, len(resp.EventEntries))
	for _, entry := range resp.EventEntries {
		if entry.RSPServerAddress != "" {
			addrs = append(addrs, entry.RSPServerAddress)
		}
	}
	c.httpState.b64AuthenticateServerResp = ""
	return addrs, nil
}
