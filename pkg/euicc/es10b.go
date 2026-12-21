package euicc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
)

// AuthenticateServerParam matches struct es10b_authenticate_server_param.
type AuthenticateServerParam struct {
	ServerSigned1        string `json:"serverSigned1"`
	ServerSignature1     string `json:"serverSignature1"`
	EUICCCiPKIdToBeUsed  string `json:"euiccCiPKIdToBeUsed"`
	ServerCertificate    string `json:"serverCertificate"`
}

// PrepareDownloadParam matches struct es10b_prepare_download_param.
type PrepareDownloadParam struct {
	ProfileMetadata string `json:"profileMetadata,omitempty"`
	SMDPSigned2     string `json:"smdpSigned2"`
	SMDPSignature2  string `json:"smdpSignature2"`
	SMDPCertificate string `json:"smdpCertificate"`
}

// LoadBoundProfilePackageResult matches struct es10b_load_bound_profile_package_result.
type LoadBoundProfilePackageResult struct {
	SeqNumber    uint64       `json:"seqNumber"`
	BppCommandID BppCommandID `json:"bppCommandId"`
	ErrorReason  ErrorReason  `json:"errorReason"`
}

// LoadBPPError is returned when LoadBoundProfilePackage fails with an ErrorResult (0xA1).
type LoadBPPError struct {
	Result LoadBoundProfilePackageResult
}

func (e *LoadBPPError) Error() string {
	return fmt.Sprintf("euicc: load BPP failed (seq=%d, cmd=%s, reason=%s)",
		e.Result.SeqNumber, e.Result.BppCommandID, e.Result.ErrorReason)
}

// NotificationMetadata matches struct es10b_notification_metadata_list.
type NotificationMetadata struct {
	SeqNumber                  uint64                     `json:"seqNumber"`
	ProfileManagementOperation ProfileManagementOperation `json:"profileManagementOperation"`
	NotificationAddress        string                     `json:"notificationAddress"`
	ICCID                      string                     `json:"iccid,omitempty"`
}

// PendingNotification matches struct es10b_pending_notification.
type PendingNotification struct {
	NotificationAddress    string `json:"notificationAddress"`
	B64PendingNotification string `json:"pendingNotification"`
}

// OperatorID matches struct es10b_operation_id.
type OperatorID struct {
	PLMN string `json:"plmn,omitempty"`
	GID1 string `json:"gid1,omitempty"`
	GID2 string `json:"gid2,omitempty"`
}

// RATEntry matches struct es10b_rat.
type RATEntry struct {
	PPRIDs           []string     `json:"pprIds,omitempty"`
	AllowedOperators []OperatorID `json:"allowedOperators,omitempty"`
	PPRFlags         []string     `json:"pprFlags,omitempty"`
}

var defaultTAC = []byte{0x35, 0x29, 0x06, 0x11}

// ES10bGetEuiccChallengeRaw executes GetEuiccChallenge (tag 0xBF2E) and returns
// the base64-encoded challenge (1-to-1 with es10b_get_euicc_challenge_r).
func (c *Client) ES10bGetEuiccChallengeRaw(ctx context.Context) (string, error) {
	req, err := Pack(&DERNode{Tag: 0xBF2E})
	if err != nil {
		return "", err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return "", err
	}
	root, err := FindTag(resp, 0xBF2E)
	if err != nil {
		return "", fmt.Errorf("es10b get euicc challenge: %w", err)
	}
	challenge, err := FindTag(root.Value, 0x80)
	if err != nil {
		return "", fmt.Errorf("es10b get euicc challenge 0x80: %w", err)
	}
	return base64.StdEncoding.EncodeToString(challenge.Value), nil
}

// ES10bGetEuiccInfo1Raw executes GetEuiccInfo1 (tag 0xBF20) and returns the
// base64-encoded full TLV (1-to-1 with es10b_get_euicc_info_r).
func (c *Client) ES10bGetEuiccInfo1Raw(ctx context.Context) (string, error) {
	req, err := Pack(&DERNode{Tag: 0xBF20})
	if err != nil {
		return "", err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return "", err
	}
	root, err := FindTag(resp, 0xBF20)
	if err != nil {
		return "", fmt.Errorf("es10b get euicc info1: %w", err)
	}
	return base64.StdEncoding.EncodeToString(root.Raw), nil
}

// ES10bGetEuiccChallengeAndInfo populates the session challenge & EUICCInfo1
// (1-to-1 with es10b_get_euicc_challenge_and_info).
func (c *Client) ES10bGetEuiccChallengeAndInfo(ctx context.Context) error {
	if c.httpState.b64EUICCChallenge != "" || c.httpState.b64EUICCInfo1 != "" {
		return errors.New("euicc: session challenge or info1 already populated")
	}
	challenge, err := c.ES10bGetEuiccChallengeRaw(ctx)
	if err != nil {
		return err
	}
	info1, err := c.ES10bGetEuiccInfo1Raw(ctx)
	if err != nil {
		return err
	}
	c.httpState.b64EUICCChallenge = challenge
	c.httpState.b64EUICCInfo1 = info1
	return nil
}

// ES10bAuthenticateServerRaw executes AuthenticateServer (tag 0xBF38)
// (1-to-1 with es10b_authenticate_server_r).
func (c *Client) ES10bAuthenticateServerRaw(
	ctx context.Context,
	param *AuthenticateServerParam,
	matchingID string,
	imei string,
) (transactionID []byte, b64Resp string, err error) {
	if param == nil {
		return nil, "", errors.New("euicc: nil AuthenticateServerParam")
	}

	serverSigned1Bin, err := decodeBase64Flexible(param.ServerSigned1)
	if err != nil {
		return nil, "", fmt.Errorf("es10b decode serverSigned1: %w", err)
	}
	serverSig1Bin, err := decodeBase64Flexible(param.ServerSignature1)
	if err != nil {
		return nil, "", fmt.Errorf("es10b decode serverSignature1: %w", err)
	}
	ciPKIDBin, err := decodeBase64Flexible(param.EUICCCiPKIdToBeUsed)
	if err != nil {
		return nil, "", fmt.Errorf("es10b decode euiccCiPKIdToBeUsed: %w", err)
	}
	serverCertBin, err := decodeBase64Flexible(param.ServerCertificate)
	if err != nil {
		return nil, "", fmt.Errorf("es10b decode serverCertificate: %w", err)
	}

	nServerSigned1, err := FindTag(serverSigned1Bin, 0x30)
	if err != nil {
		return nil, "", fmt.Errorf("es10b serverSigned1 0x30: %w", err)
	}
	nTxID, err := FindTag(nServerSigned1.Value, 0x80)
	if err != nil {
		return nil, "", fmt.Errorf("es10b transactionId 0x80: %w", err)
	}
	nServerSig1, err := FindTag(serverSig1Bin, 0x5F37)
	if err != nil {
		return nil, "", fmt.Errorf("es10b serverSignature1 0x5F37: %w", err)
	}
	nCiPKID, err := FindTag(ciPKIDBin, 0x04)
	if err != nil {
		return nil, "", fmt.Errorf("es10b euiccCiPKIdToBeUsed 0x04: %w", err)
	}
	nServerCert, err := FindTag(serverCertBin, 0x30)
	if err != nil {
		return nil, "", fmt.Errorf("es10b serverCertificate 0x30: %w", err)
	}

	txID := bytes.Clone(nTxID.Value)

	var tac []byte
	var imeiNode *DERNode
	if imei != "" {
		imeiBin, err := GSMBCDToBytes(imei, 0)
		if err != nil || len(imeiBin) < 4 {
			return nil, "", fmt.Errorf("es10b invalid imei: %w", err)
		}
		tac = imeiBin[:4]
		imeiNode = &DERNode{Tag: 0x82, Value: imeiBin}
	} else {
		tac = defaultTAC
	}

	deviceInfoChildren := []*DERNode{
		{Tag: 0x80, Value: tac},
		{Tag: 0xA1}, // deviceCapabilities
	}
	if imeiNode != nil {
		deviceInfoChildren = append(deviceInfoChildren, imeiNode)
	}
	deviceInfo := &DERNode{
		Tag:      0xA1,
		Children: deviceInfoChildren,
	}

	ctxParamsChildren := make([]*DERNode, 0, 2)
	if matchingID != "" {
		ctxParamsChildren = append(ctxParamsChildren, &DERNode{
			Tag:   0x80,
			Value: []byte(matchingID),
		})
	}
	ctxParamsChildren = append(ctxParamsChildren, deviceInfo)

	reqNode := &DERNode{
		Tag: 0xBF38,
		Children: []*DERNode{
			{Tag: nServerSigned1.Tag, Value: nServerSigned1.Value},
			{Tag: nServerSig1.Tag, Value: nServerSig1.Value},
			{Tag: nCiPKID.Tag, Value: nCiPKID.Value},
			{Tag: nServerCert.Tag, Value: nServerCert.Value},
			{Tag: 0xA0, Children: ctxParamsChildren},
		},
	}

	req, err := Pack(reqNode)
	if err != nil {
		return nil, "", err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return nil, "", err
	}
	return txID, base64.StdEncoding.EncodeToString(resp), nil
}

// ES10bAuthenticateServer runs AuthenticateServer against the active session
// (1-to-1 with es10b_authenticate_server).
func (c *Client) ES10bAuthenticateServer(ctx context.Context, matchingID, imei string) error {
	if c.httpState.b64AuthenticateServerResp != "" {
		return errors.New("euicc: authenticate server response already populated")
	}
	if c.httpState.authenticateServerParam == nil {
		return errors.New("euicc: missing authenticate server params (call ES9pInitiateAuthentication first)")
	}
	txID, b64Resp, err := c.ES10bAuthenticateServerRaw(ctx, c.httpState.authenticateServerParam, matchingID, imei)
	if err != nil {
		return err
	}
	c.httpState.transactionIDBin = txID
	c.httpState.b64AuthenticateServerResp = b64Resp
	c.httpState.authenticateServerParam = nil
	return nil
}

// ES10bPrepareDownloadRaw executes PrepareDownload (tag 0xBF21)
// (1-to-1 with es10b_prepare_download_r).
func (c *Client) ES10bPrepareDownloadRaw(
	ctx context.Context,
	param *PrepareDownloadParam,
	confirmationCode string,
) (string, error) {
	if param == nil {
		return "", errors.New("euicc: nil PrepareDownloadParam")
	}

	signed2Bin, err := decodeBase64Flexible(param.SMDPSigned2)
	if err != nil {
		return "", fmt.Errorf("es10b decode smdpSigned2: %w", err)
	}
	sig2Bin, err := decodeBase64Flexible(param.SMDPSignature2)
	if err != nil {
		return "", fmt.Errorf("es10b decode smdpSignature2: %w", err)
	}
	certBin, err := decodeBase64Flexible(param.SMDPCertificate)
	if err != nil {
		return "", fmt.Errorf("es10b decode smdpCertificate: %w", err)
	}

	nSigned2, err := FindTag(signed2Bin, 0x30)
	if err != nil {
		return "", fmt.Errorf("es10b smdpSigned2 0x30: %w", err)
	}
	nSig2, err := FindTag(sig2Bin, 0x5F37)
	if err != nil {
		return "", fmt.Errorf("es10b smdpSignature2 0x5F37: %w", err)
	}
	nCert, err := FindTag(certBin, 0x30)
	if err != nil {
		return "", fmt.Errorf("es10b smdpCertificate 0x30: %w", err)
	}
	nTxID, err := FindTag(nSigned2.Value, 0x80)
	if err != nil {
		return "", fmt.Errorf("es10b smdpSigned2 transactionId 0x80: %w", err)
	}
	nCCFlag, err := FindTag(nSigned2.Value, 0x01)
	if err != nil {
		return "", fmt.Errorf("es10b smdpSigned2 ccRequiredFlag 0x01: %w", err)
	}

	children := []*DERNode{
		{Tag: nSigned2.Tag, Value: nSigned2.Value},
		{Tag: nSig2.Tag, Value: nSig2.Value},
	}

	if BinToUint64(nCCFlag.Value) != 0 {
		if confirmationCode == "" {
			return "", errors.New("euicc: confirmation code required by SM-DP+")
		}
		// SGP.22: hashCc = SHA256(SHA256(confirmationCode) || transactionId)
		ccHash := sha256.Sum256([]byte(confirmationCode))
		h := sha256.New()
		h.Write(ccHash[:])
		h.Write(nTxID.Value)
		hashCC := h.Sum(nil)
		children = append(children, &DERNode{Tag: 0x04, Value: hashCC})
	}

	children = append(children, &DERNode{Tag: nCert.Tag, Value: nCert.Value})

	req, err := Pack(&DERNode{
		Tag:      0xBF21,
		Children: children,
	})
	if err != nil {
		return "", err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(resp), nil
}

// ES10bPrepareDownload runs PrepareDownload against the active session
// (1-to-1 with es10b_prepare_download).
func (c *Client) ES10bPrepareDownload(ctx context.Context, confirmationCode string) error {
	if c.httpState.b64PrepareDownloadResp != "" {
		return errors.New("euicc: prepare download response already populated")
	}
	if c.httpState.prepareDownloadParam == nil {
		return errors.New("euicc: missing prepare download params (call ES9pAuthenticateClient first)")
	}
	b64Resp, err := c.ES10bPrepareDownloadRaw(ctx, c.httpState.prepareDownloadParam, confirmationCode)
	if err != nil {
		return err
	}
	c.httpState.b64PrepareDownloadResp = b64Resp
	c.httpState.prepareDownloadParam = nil
	return nil
}

// ProfileMetadataFromSession parses and returns the ES8+ ProfileMetadata preview
// received during ES9pAuthenticateClient, if any.
func (c *Client) ProfileMetadataFromSession() (*ProfileMetadata, error) {
	if c.httpState.prepareDownloadParam == nil || c.httpState.prepareDownloadParam.ProfileMetadata == "" {
		return nil, nil
	}
	return ParseES8pMetadata(c.httpState.prepareDownloadParam.ProfileMetadata)
}

func (c *Client) loadBoundProfilePackageTx(ctx context.Context, segment []byte) (LoadBoundProfilePackageResult, error) {
	result := LoadBoundProfilePackageResult{
		BppCommandID: BppCommandUndefined,
		ErrorReason:  ErrorReasonUndefined,
	}

	resp, err := c.ES10xCommand(ctx, segment)
	if err != nil {
		return result, err
	}
	if len(resp) == 0 {
		return result, nil
	}

	nRes, err := FindTag(resp, 0xBF37) // ProfileInstallationResult
	if err != nil {
		return result, err
	}
	nData, err := FindTag(nRes.Value, 0xBF27) // ProfileInstallationResultData
	if err != nil {
		return result, err
	}
	nMeta, err := FindTag(nData.Value, 0xBF2F) // NotificationMetadata
	if err != nil {
		return result, err
	}
	nFinalWrap, err := FindTag(nData.Value, 0xA2) // finalResult
	if err != nil {
		return result, err
	}
	nFinal, err := UnpackFirst(nFinalWrap.Value)
	if err != nil {
		return result, err
	}

	if nSeq, err := FindTag(nMeta.Value, 0x80); err == nil {
		result.SeqNumber = BinToUint64(nSeq.Value)
	}

	switch nFinal.Tag {
	case 0xA0: // SuccessResult
		return result, nil
	case 0xA1: // ErrorResult
		for field, err := range Nodes(nFinal.Value) {
			if err != nil {
				return result, err
			}
			switch field.Tag {
			case 0x80:
				cmd := BppCommandID(BinToUint64(field.Value))
				switch cmd {
				case BppCommandInitialiseSecureChannel,
					BppCommandConfigureISDP,
					BppCommandStoreMetadata,
					BppCommandStoreMetadata2,
					BppCommandReplaceSessionKeys,
					BppCommandLoadProfileElements:
					result.BppCommandID = cmd
				default:
					result.BppCommandID = BppCommandUndefined
				}
			case 0x81:
				reason := ErrorReason(BinToUint64(field.Value))
				switch reason {
				case ErrorReasonIncorrectInputValues,
					ErrorReasonInvalidSignature,
					ErrorReasonInvalidTransactionID,
					ErrorReasonUnsupportedCRTValues,
					ErrorReasonUnsupportedRemoteOperationType,
					ErrorReasonUnsupportedProfileClass,
					ErrorReasonSCP03TStructureError,
					ErrorReasonSCP03TSecurityError,
					ErrorReasonICCIDAlreadyExistsOnEUICC,
					ErrorReasonInsufficientMemoryForProfile,
					ErrorReasonInterruption,
					ErrorReasonPEProcessingError,
					ErrorReasonDataMismatch,
					ErrorReasonTestProfileInvalidNAAKey,
					ErrorReasonPPRNotAllowed,
					ErrorReasonUnknownError:
					result.ErrorReason = reason
				default:
					result.ErrorReason = ErrorReasonUndefined
				}
			}
		}
		return result, &LoadBPPError{Result: result}
	default:
		return result, fmt.Errorf("euicc: unexpected finalResult tag %#x", nFinal.Tag)
	}
}

// SegmentBoundProfilePackage splits a base64 BoundProfilePackage (0xBF36) into
// the exact ordered ES10b APDU transmission segments matching lpac/euicc/es10b.c.
func SegmentBoundProfilePackage(b64BPP string) ([][]byte, error) {
	bpp, err := decodeBase64Flexible(b64BPP)
	if err != nil {
		return nil, fmt.Errorf("es10b decode BPP: %w", err)
	}
	nBPP, err := FindTag(bpp, 0xBF36)
	if err != nil {
		return nil, fmt.Errorf("es10b BPP tag 0xBF36: %w", err)
	}

	var segments [][]byte

	// 1. Header of 0xBF36 + InitialiseSecureChannelRequest (0xBF23)
	nInitSC, err := FindTag(nBPP.Value, 0xBF23)
	if err != nil {
		return nil, fmt.Errorf("es10b BPP 0xBF23: %w", err)
	}
	hdrLen := len(nBPP.Raw) - len(nBPP.Value)
	initOffset := byteSliceOffset(nBPP.Value, nInitSC.Raw)
	if initOffset < 0 {
		return nil, ErrDERTruncated
	}
	segments = append(segments, nBPP.Raw[:hdrLen+initOffset+len(nInitSC.Raw)])

	// 2. firstSequenceOf87 (0xA0)
	nA0, err := FindTag(nBPP.Value, 0xA0)
	if err != nil {
		return nil, fmt.Errorf("es10b BPP 0xA0: %w", err)
	}
	segments = append(segments, nA0.Raw)

	// 3. sequenceOf88 (0xA1): tag+len header, then each child
	nA1, err := FindTag(nBPP.Value, 0xA1)
	if err != nil {
		return nil, fmt.Errorf("es10b BPP 0xA1: %w", err)
	}
	segments = append(segments, nA1.Raw[:len(nA1.Raw)-len(nA1.Value)])
	for child, err := range Nodes(nA1.Value) {
		if err != nil {
			return nil, err
		}
		segments = append(segments, child.Raw)
	}

	// 4. Optional secondSequenceOf87 (0xA2)
	if nA2, err := FindTag(nBPP.Value, 0xA2); err == nil {
		segments = append(segments, nA2.Raw)
	}

	// 5. sequenceOf86 (0xA3): tag+len header, then each child
	nA3, err := FindTag(nBPP.Value, 0xA3)
	if err != nil {
		return nil, fmt.Errorf("es10b BPP 0xA3: %w", err)
	}
	segments = append(segments, nA3.Raw[:len(nA3.Raw)-len(nA3.Value)])
	for child, err := range Nodes(nA3.Value) {
		if err != nil {
			return nil, err
		}
		segments = append(segments, child.Raw)
	}

	return segments, nil
}

// byteSliceOffset returns the byte index of sub inside base (same backing array).
func byteSliceOffset(base, sub []byte) int {
	if len(sub) == 0 || len(base) < len(sub) {
		return -1
	}
	return bytes.Index(base, sub)
}

// ES10bLoadBoundProfilePackageRaw streams a base64-encoded BPP into the eUICC
// (1-to-1 with es10b_load_bound_profile_package_r).
func (c *Client) ES10bLoadBoundProfilePackageRaw(
	ctx context.Context,
	b64BPP string,
	onSegment func(done, total int),
) (LoadBoundProfilePackageResult, error) {
	segments, err := SegmentBoundProfilePackage(b64BPP)
	if err != nil {
		return LoadBoundProfilePackageResult{
			BppCommandID: BppCommandUndefined,
			ErrorReason:  ErrorReasonUndefined,
		}, err
	}

	var lastResult LoadBoundProfilePackageResult
	total := len(segments)
	for i, seg := range segments {
		res, err := c.loadBoundProfilePackageTx(ctx, seg)
		lastResult = res
		if onSegment != nil {
			onSegment(i+1, total)
		}
		if err != nil {
			return res, err
		}
	}
	return lastResult, nil
}

// ES10bLoadBoundProfilePackage loads the active session's BoundProfilePackage
// (1-to-1 with es10b_load_bound_profile_package).
func (c *Client) ES10bLoadBoundProfilePackage(
	ctx context.Context,
	onSegment func(done, total int),
) (LoadBoundProfilePackageResult, error) {
	if c.httpState.b64BoundProfilePackage == "" {
		return LoadBoundProfilePackageResult{}, errors.New("euicc: missing bound profile package in session")
	}
	res, err := c.ES10bLoadBoundProfilePackageRaw(ctx, c.httpState.b64BoundProfilePackage, onSegment)
	if err != nil {
		return res, err
	}
	c.httpState.b64BoundProfilePackage = ""
	return res, nil
}

// ES10bCancelSessionRaw executes CancelSession (tag 0xBF41)
// (1-to-1 with es10b_cancel_session_r).
func (c *Client) ES10bCancelSessionRaw(ctx context.Context, transactionID []byte, reason CancelSessionReason) (string, error) {
	req, err := Pack(&DERNode{
		Tag: 0xBF41,
		Children: []*DERNode{
			{Tag: 0x80, Value: transactionID},
			{Tag: 0x81, Value: Uint64ToBin(uint64(reason))},
		},
	})
	if err != nil {
		return "", err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return "", err
	}
	root, err := FindTag(resp, 0xBF41)
	if err != nil {
		return "", fmt.Errorf("es10b cancel session: %w", err)
	}
	return base64.StdEncoding.EncodeToString(root.Raw), nil
}

// ES10bCancelSession cancels the current active session on the eUICC
// (1-to-1 with es10b_cancel_session).
func (c *Client) ES10bCancelSession(ctx context.Context, reason CancelSessionReason) error {
	if len(c.httpState.transactionIDBin) == 0 {
		return errors.New("euicc: no active transactionId to cancel")
	}
	if c.httpState.b64CancelSessionResp != "" {
		return errors.New("euicc: cancel session response already populated")
	}
	resp, err := c.ES10bCancelSessionRaw(ctx, c.httpState.transactionIDBin, reason)
	if err != nil {
		return err
	}
	c.httpState.b64CancelSessionResp = resp
	return nil
}

// ES10bListNotification lists pending notification metadata on the eUICC
// (tag 0xBF28; 1-to-1 with es10b_list_notification).
func (c *Client) ES10bListNotification(ctx context.Context) ([]NotificationMetadata, error) {
	req, err := Pack(&DERNode{Tag: 0xBF28})
	if err != nil {
		return nil, err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return nil, err
	}
	root, err := FindTag(resp, 0xBF28)
	if err != nil {
		return nil, fmt.Errorf("es10b list notification: %w", err)
	}
	listNode, err := FindTag(root.Value, 0xA0)
	if err != nil {
		return nil, fmt.Errorf("es10b list notification 0xA0: %w", err)
	}

	items := make([]NotificationMetadata, 0)
	for entry, err := range Nodes(listNode.Value) {
		if err != nil {
			return nil, err
		}
		if entry.Tag != 0xBF2F {
			continue
		}
		item := NotificationMetadata{
			ProfileManagementOperation: ProfileOpNull,
		}
		for field, err := range Nodes(entry.Value) {
			if err != nil {
				return nil, err
			}
			switch field.Tag {
			case 0x80:
				item.SeqNumber = BinToUint64(field.Value)
			case 0x81:
				if len(field.Value) >= 2 {
					switch ProfileManagementOperation(field.Value[1]) {
					case ProfileOpInstall, ProfileOpEnable, ProfileOpDisable, ProfileOpDelete:
						item.ProfileManagementOperation = ProfileManagementOperation(field.Value[1])
					default:
						item.ProfileManagementOperation = ProfileOpUndefined
					}
				}
			case 0x0C:
				item.NotificationAddress = string(field.Value)
			case 0x5A:
				item.ICCID = BytesToGSMBCD(field.Value)
			}
		}
		items = append(items, item)
	}
	return items, nil
}

// ES10bRetrieveNotificationsList fetches the full signed PendingNotification
// for a specific seqNumber (tag 0xBF2B; 1-to-1 with es10b_retrieve_notifications_list).
func (c *Client) ES10bRetrieveNotificationsList(ctx context.Context, seqNumber uint64) (*PendingNotification, error) {
	req, err := Pack(&DERNode{
		Tag: 0xBF2B,
		Children: []*DERNode{
			{
				Tag: 0xA0,
				Children: []*DERNode{
					{Tag: 0x80, Value: Uint64ToBin(seqNumber)},
				},
			},
		},
	})
	if err != nil {
		return nil, err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return nil, err
	}
	root, err := FindTag(resp, 0xBF2B)
	if err != nil {
		return nil, fmt.Errorf("es10b retrieve notification: %w", err)
	}
	listNode, err := FindTag(root.Value, 0xA0)
	if err != nil {
		return nil, fmt.Errorf("es10b retrieve notification 0xA0: %w", err)
	}
	nPending, err := FindAliasTags(listNode.Value, 0xBF37, 0x30)
	if err != nil {
		return nil, fmt.Errorf("es10b retrieve pending notification: %w", err)
	}

	var nMeta DERNode
	switch nPending.Tag {
	case 0xBF37: // profileInstallationResult
		nData, err := FindTag(nPending.Value, 0xBF27)
		if err != nil {
			return nil, err
		}
		nMeta, err = FindTag(nData.Value, 0xBF2F)
		if err != nil {
			return nil, err
		}
	case 0x30: // otherSignedNotification
		nMeta, err = FindTag(nPending.Value, 0xBF2F)
		if err != nil {
			return nil, err
		}
	}

	addrNode, err := FindTag(nMeta.Value, 0x0C)
	if err != nil {
		return nil, fmt.Errorf("es10b notification address 0x0C: %w", err)
	}

	return &PendingNotification{
		NotificationAddress:    string(addrNode.Value),
		B64PendingNotification: base64.StdEncoding.EncodeToString(nPending.Raw),
	}, nil
}

// ES10bRemoveNotificationFromList deletes a sent notification by seqNumber
// (tag 0xBF30; 0 indicates success; 1-to-1 with es10b_remove_notification_from_list).
func (c *Client) ES10bRemoveNotificationFromList(ctx context.Context, seqNumber uint64) (int, error) {
	req, err := Pack(&DERNode{
		Tag: 0xBF30,
		Children: []*DERNode{
			{Tag: 0x80, Value: Uint64ToBin(seqNumber)},
		},
	})
	if err != nil {
		return -1, err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return -1, err
	}
	root, err := FindTag(resp, 0xBF30)
	if err != nil {
		return -1, fmt.Errorf("es10b remove notification: %w", err)
	}
	resNode, err := FindTag(root.Value, 0x80)
	if err != nil {
		return -1, fmt.Errorf("es10b remove notification result: %w", err)
	}
	return int(BinToUint64(resNode.Value)), nil
}

// ES10bGetRAT reads the Rules Authorisation Table (tag 0xBF43; 1-to-1 with es10b_get_rat).
func (c *Client) ES10bGetRAT(ctx context.Context) ([]RATEntry, error) {
	req, err := Pack(&DERNode{Tag: 0xBF43})
	if err != nil {
		return nil, err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return nil, err
	}
	root, err := FindTag(resp, 0xBF43)
	if err != nil {
		return nil, fmt.Errorf("es10b get RAT: %w", err)
	}
	tableNode, err := FindTag(root.Value, 0xA0)
	if err != nil {
		return nil, fmt.Errorf("es10b get RAT 0xA0: %w", err)
	}

	pprFlagDesc := []string{"consentRequired"}
	entries := make([]RATEntry, 0)
	for rule, err := range Nodes(tableNode.Value) {
		if err != nil {
			return nil, err
		}
		var entry RATEntry
		for field, err := range Nodes(rule.Value) {
			if err != nil {
				return nil, err
			}
			switch field.Tag {
			case 0x80:
				bits, err := BinToBitStrings(field.Value, pprDesc)
				if err != nil {
					return nil, err
				}
				entry.PPRIDs = bits
			case 0xA1:
				for opWrap, err := range Nodes(field.Value) {
					if err != nil {
						return nil, err
					}
					var op OperatorID
					for opField, err := range Nodes(opWrap.Value) {
						if err != nil {
							return nil, err
						}
						if len(opField.Value) == 0 {
							continue
						}
						switch opField.Tag {
						case 0x80:
							op.PLMN = BytesToHex(opField.Value)
						case 0x81:
							op.GID1 = BytesToHex(opField.Value)
						case 0x82:
							op.GID2 = BytesToHex(opField.Value)
						}
					}
					entry.AllowedOperators = append(entry.AllowedOperators, op)
				}
			case 0x82:
				bits, err := BinToBitStrings(field.Value, pprFlagDesc)
				if err != nil {
					return nil, err
				}
				entry.PPRFlags = bits
			}
		}
		entries = append(entries, entry)
	}
	return entries, nil
}
