package euicc

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ActivationCode represents a parsed GSMA SGP.22 LPA activation code
// (`LPA:1$<SM-DP+>$<MatchingID>[$<OID>[$<CCRequired>]]`).
type ActivationCode struct {
	SMDP                     string `json:"smdp"`
	MatchingID               string `json:"matchingId,omitempty"`
	OID                      string `json:"oid,omitempty"`
	ConfirmationCodeRequired bool   `json:"confirmationCodeRequired"`
}

// ParseActivationCode parses an SGP.22 activation code string
// (1-to-1 with lpac/src/applet/profile/download.c).
func ParseActivationCode(raw string) (*ActivationCode, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "LPA:")
	parts := strings.Split(s, "$")
	if len(parts) < 2 || parts[0] != "1" {
		return nil, errors.New("euicc: invalid activation code format (expected LPA:1$...)")
	}

	ac := &ActivationCode{
		SMDP: strings.TrimSpace(parts[1]),
	}
	if len(parts) >= 3 {
		ac.MatchingID = strings.TrimSpace(parts[2])
	}
	if len(parts) >= 4 {
		ac.OID = strings.TrimSpace(parts[3])
	}
	if len(parts) >= 5 && strings.TrimSpace(parts[4]) == "1" {
		ac.ConfirmationCodeRequired = true
	}
	return ac, nil
}

// DownloadOptions configures a high-level SGP.22 profile download flow.
type DownloadOptions struct {
	ActivationCode   string
	SMDP             string
	MatchingID       string
	IMEI             string
	ConfirmationCode string

	// OnProgress is invoked at each SGP.22 stage (optional).
	OnProgress func(stage string, detail string, percent int)

	// OnPreview is invoked after ES9+ AuthenticateClient with parsed ProfileMetadata.
	// Return false (or an error) to cancel the session cleanly before writing to eUICC.
	OnPreview func(meta *ProfileMetadata) (proceed bool, err error)
}

// DownloadProfile executes the full GSMA SGP.22 profile download sequence
// (matching lpac/src/applet/profile/download.c), cancelling the session on both
// eUICC and SM-DP+ if interrupted or rejected.
func (c *Client) DownloadProfile(ctx context.Context, opts DownloadOptions) (LoadBoundProfilePackageResult, error) {
	c.ResetHTTPSession()
	defer c.ResetHTTPSession()

	smdp := strings.TrimSpace(opts.SMDP)
	matchingID := strings.TrimSpace(opts.MatchingID)
	confirmationCode := opts.ConfirmationCode

	if opts.ActivationCode != "" {
		ac, err := ParseActivationCode(opts.ActivationCode)
		if err != nil {
			return LoadBoundProfilePackageResult{}, err
		}
		if smdp == "" {
			smdp = ac.SMDP
		}
		if matchingID == "" {
			matchingID = ac.MatchingID
		}
		if ac.ConfirmationCodeRequired && confirmationCode == "" {
			return LoadBoundProfilePackageResult{}, errors.New("euicc: confirmation code required by activation code")
		}
	}

	emit := func(stage, detail string, pct int) {
		if opts.OnProgress != nil {
			opts.OnProgress(stage, detail, pct)
		}
	}

	if smdp == "" {
		emit("es10a_get_euicc_configured_addresses", "", 5)
		addrs, err := c.ES10aGetEuiccConfiguredAddresses(ctx)
		if err != nil {
			return LoadBoundProfilePackageResult{}, err
		}
		smdp = strings.TrimSpace(addrs.DefaultDPAddress)
	}
	if smdp == "" {
		return LoadBoundProfilePackageResult{}, errors.New("euicc: SM-DP+ server address is empty")
	}

	c.ServerAddress = smdp

	cancelSession := func(reason CancelSessionReason) {
		cancelCtx := context.WithoutCancel(ctx)
		emit("es10b_cancel_session", smdp, 95)
		if err := c.ES10bCancelSession(cancelCtx, reason); err == nil {
			emit("es9p_cancel_session", smdp, 98)
			_ = c.ES9pCancelSession(cancelCtx)
		}
	}

	emit("es10b_get_euicc_challenge_and_info", smdp, 10)
	if err := c.ES10bGetEuiccChallengeAndInfo(ctx); err != nil {
		return LoadBoundProfilePackageResult{}, err
	}

	emit("es9p_initiate_authentication", smdp, 20)
	if err := c.ES9pInitiateAuthentication(ctx); err != nil {
		return LoadBoundProfilePackageResult{}, err
	}

	emit("es10b_authenticate_server", smdp, 30)
	if err := c.ES10bAuthenticateServer(ctx, matchingID, opts.IMEI); err != nil {
		return LoadBoundProfilePackageResult{}, err
	}

	emit("es9p_authenticate_client", smdp, 40)
	if err := c.ES9pAuthenticateClient(ctx); err != nil {
		cancelSession(CancelReasonEndUserRejection)
		return LoadBoundProfilePackageResult{}, err
	}

	if meta, err := c.ProfileMetadataFromSession(); err == nil && meta != nil {
		emit("es8p_metadata_parse", meta.ProfileName, 45)
		if opts.OnPreview != nil {
			ok, previewErr := opts.OnPreview(meta)
			if previewErr != nil || !ok {
				cancelSession(CancelReasonEndUserRejection)
				if previewErr != nil {
					return LoadBoundProfilePackageResult{}, previewErr
				}
				return LoadBoundProfilePackageResult{}, errors.New("euicc: profile installation rejected at preview")
			}
		}
	}

	emit("es10b_prepare_download", smdp, 55)
	if err := c.ES10bPrepareDownload(ctx, confirmationCode); err != nil {
		cancelSession(CancelReasonEndUserRejection)
		return LoadBoundProfilePackageResult{}, err
	}

	emit("es9p_get_bound_profile_package", smdp, 65)
	if err := c.ES9pGetBoundProfilePackage(ctx); err != nil {
		cancelSession(CancelReasonEndUserRejection)
		return LoadBoundProfilePackageResult{}, err
	}

	emit("es10b_load_bound_profile_package", smdp, 70)
	result, err := c.ES10bLoadBoundProfilePackage(ctx, func(done, total int) {
		if total > 0 {
			pct := 70 + (done*28)/total
			emit("es10b_load_bound_profile_package", fmt.Sprintf("%d/%d", done, total), pct)
		}
	})
	if err != nil {
		cancelSession(CancelReasonLoadBPPExecutionError)
		return result, err
	}

	emit("completed", fmt.Sprintf("seq=%d", result.SeqNumber), 100)
	return result, nil
}

// ProcessNotification retrieves a pending notification by seqNumber, uploads it
// to its notificationAddress via ES9+, and optionally removes it from the eUICC
// (1-to-1 with lpac/src/applet/notification/process.c).
func (c *Client) ProcessNotification(ctx context.Context, seqNumber uint64, autoRemove bool) error {
	pending, err := c.ES10bRetrieveNotificationsList(ctx, seqNumber)
	if err != nil {
		return err
	}
	addr := strings.TrimSpace(pending.NotificationAddress)
	if err := c.ES9pHandleNotification(ctx, addr, pending.B64PendingNotification); err != nil {
		return err
	}
	if !autoRemove {
		return nil
	}
	rc, err := c.ES10bRemoveNotificationFromList(ctx, seqNumber)
	if err != nil {
		return err
	}
	if rc != 0 {
		return fmt.Errorf("euicc: remove notification seq=%d returned code %d", seqNumber, rc)
	}
	return nil
}

// DiscoverProfiles queries an SM-DS server (defaulting to lpa.ds.gsma.com) for
// SM-DP+ addresses holding pending orders for this eUICC
// (1-to-1 with lpac/src/applet/profile/discovery.c).
func (c *Client) DiscoverProfiles(ctx context.Context, smds, imei string) ([]string, error) {
	c.ResetHTTPSession()
	defer c.ResetHTTPSession()

	if strings.TrimSpace(smds) == "" {
		smds = "lpa.ds.gsma.com"
	}
	c.ServerAddress = strings.TrimSpace(smds)

	if err := c.ES10bGetEuiccChallengeAndInfo(ctx); err != nil {
		return nil, err
	}
	if err := c.ES9pInitiateAuthentication(ctx); err != nil {
		return nil, err
	}
	if err := c.ES10bAuthenticateServer(ctx, "", imei); err != nil {
		return nil, err
	}
	return c.ES11AuthenticateClient(ctx)
}
