package euicc_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/atopos31/simdeck/pkg/euicc"
)

type mockHTTP struct {
	handler func(path string, headers map[string]string, body []byte) (int, []byte, error)
}

func (m *mockHTTP) Post(_ context.Context, rawURL string, headers map[string]string, body []byte) (int, []byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return 0, nil, err
	}
	return m.handler(u.Path, headers, body)
}

type mockAPDU struct {
	channel  byte
	txLog    [][]byte
	handler  func(tx []byte) ([]byte, error)
	closedCh []byte
}

func (m *mockAPDU) Connect(context.Context) error    { return nil }
func (m *mockAPDU) Disconnect(context.Context) error { return nil }
func (m *mockAPDU) OpenLogicalChannel(_ context.Context, _ []byte) (byte, error) {
	if m.channel == 0 {
		m.channel = 1
	}
	return m.channel, nil
}
func (m *mockAPDU) CloseLogicalChannel(_ context.Context, ch byte) error {
	m.closedCh = append(m.closedCh, ch)
	return nil
}
func (m *mockAPDU) Transmit(_ context.Context, tx []byte) ([]byte, error) {
	m.txLog = append(m.txLog, bytes.Clone(tx))
	return m.handler(tx)
}

func mustPack(t *testing.T, n *euicc.DERNode) []byte {
	t.Helper()
	b, err := euicc.Pack(n)
	if err != nil {
		t.Fatalf("Pack failed: %v", err)
	}
	return b
}

func TestHexUtilGSMBCD(t *testing.T) {
	// Synthetic 19-digit ICCID padded to 10 bytes: "8900101201234567890"
	iccid := "8900101201234567890"
	bcd, err := euicc.GSMBCDToBytes(iccid, 10)
	if err != nil {
		t.Fatalf("GSMBCDToBytes: %v", err)
	}
	wantHex := "980001211032547698f0"
	if got := euicc.BytesToHex(bcd); got != wantHex {
		t.Fatalf("GSMBCDToBytes hex = %s, want %s", got, wantHex)
	}
	if roundtrip := euicc.BytesToGSMBCD(bcd); roundtrip != iccid {
		t.Fatalf("BytesToGSMBCD = %s, want %s", roundtrip, iccid)
	}

	if _, err := euicc.GSMBCDToBytes("89AB", 10); !errors.Is(err, euicc.ErrInvalidGSMBCD) {
		t.Fatalf("expected ErrInvalidGSMBCD, got %v", err)
	}
}

func TestDERPackUnpackAndBitStrings(t *testing.T) {
	payload := bytes.Repeat([]byte{0xAB}, 300) // triggers 0x82 long-form length
	root := &euicc.DERNode{
		Tag: 0xBF2D,
		Children: []*euicc.DERNode{
			{Tag: 0x9F70, Value: []byte{0x01}},
			{
				Headless: true,
				Children: []*euicc.DERNode{
					{Tag: 0x80, Value: payload},
				},
			},
		},
	}

	packed := mustPack(t, root)
	top, err := euicc.UnpackFirst(packed)
	if err != nil {
		t.Fatalf("UnpackFirst: %v", err)
	}
	if top.Tag != 0xBF2D {
		t.Fatalf("tag = %#x, want 0xBF2D", top.Tag)
	}

	var seen []uint16
	for child, err := range euicc.Nodes(top.Value) {
		if err != nil {
			t.Fatalf("Nodes iter error: %v", err)
		}
		seen = append(seen, child.Tag)
	}
	if !slices.Equal(seen, []uint16{0x9F70, 0x80}) {
		t.Fatalf("seen tags = %#x, want [0x9f70, 0x80]", seen)
	}

	n80, err := euicc.FindTag(top.Value, 0x80)
	if err != nil || !bytes.Equal(n80.Value, payload) {
		t.Fatalf("FindTag 0x80 mismatch: err=%v len=%d", err, len(n80.Value))
	}

	// ASN.1 BIT STRING with unused trailing bits
	// 0x05 unused bits -> only top 3 bits of 0xFF are valid (bits 0, 1, 2)
	bits, err := euicc.BinToBitStrings([]byte{0x05, 0xFF}, []string{"a", "b", "c", "d", "e"})
	if err != nil {
		t.Fatalf("BinToBitStrings: %v", err)
	}
	if !slices.Equal(bits, []string{"a", "b", "c"}) {
		t.Fatalf("bits = %v, want [a b c]", bits)
	}

	encodedBits := euicc.BitsToBin([]uint32{0, 2, 9})
	decodedBits, err := euicc.BinToBitStrings(encodedBits, []string{"b0", "b1", "b2", "b3", "b4", "b5", "b6", "b7", "b8", "b9"})
	if err != nil || !slices.Equal(decodedBits, []string{"b0", "b2", "b9"}) {
		t.Fatalf("BitsToBin roundtrip = %v, err=%v", decodedBits, err)
	}
}

func TestES10xSegmentationAndGetResponse(t *testing.T) {
	// MSS = 4 bytes, request = 10 bytes -> 3 STORE DATA APDUs (4, 4, 2) with P1=0x11, 0x11, 0x91, P2=0, 1, 2.
	// Response split into 2 chunks via SW1=0x61 0x03 then 0x90 0x00.
	apdu := &mockAPDU{
		channel: 3,
		handler: func(tx []byte) ([]byte, error) {
			if tx[0] != 0x83 {
				t.Errorf("CLA = %#x, want 0x83", tx[0])
			}
			switch tx[1] {
			case 0xE2:
				if tx[2] == 0x11 {
					return []byte{0x90, 0x00}, nil
				}
				return []byte{0xAA, 0xBB, 0x61, 0x03}, nil
			case 0xC0:
				if tx[4] != 0x03 {
					t.Errorf("GET RESPONSE Le = %#x, want 0x03", tx[4])
				}
				return []byte{0xCC, 0xDD, 0xEE, 0x90, 0x00}, nil
			default:
				t.Fatalf("unexpected INS %#x", tx[1])
				return nil, nil
			}
		},
	}

	client := euicc.NewClient(apdu, euicc.WithMSS(4))
	ctx := context.Background()
	if err := client.Init(ctx); err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer client.Close(ctx)

	resp, err := client.ES10xCommand(ctx, []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10})
	if err != nil {
		t.Fatalf("ES10xCommand: %v", err)
	}
	wantResp := []byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE}
	if !bytes.Equal(resp, wantResp) {
		t.Fatalf("resp = %x, want %x", resp, wantResp)
	}
	if len(apdu.txLog) != 4 {
		t.Fatalf("tx count = %d, want 4", len(apdu.txLog))
	}
	if apdu.txLog[0][2] != 0x11 || apdu.txLog[0][3] != 0x00 ||
		apdu.txLog[1][2] != 0x11 || apdu.txLog[1][3] != 0x01 ||
		apdu.txLog[2][2] != 0x91 || apdu.txLog[2][3] != 0x02 {
		t.Fatalf("unexpected P1/P2 sequence: %x", apdu.txLog[:3])
	}
}

func TestES10cGetEIDProfilesAndInfo2(t *testing.T) {
	eidRaw, _ := euicc.HexToBytes("89049032001001234500012345678901")
	iccidRaw, _ := euicc.GSMBCDToBytes("8900101201234567890", 10)
	isdpAid, _ := euicc.HexToBytes("a0000005591010ffffffff8900001001")

	eidResp := mustPack(t, &euicc.DERNode{
		Tag:      0xBF3E,
		Children: []*euicc.DERNode{{Tag: 0x5A, Value: eidRaw}},
	})
	profilesResp := mustPack(t, &euicc.DERNode{
		Tag: 0xBF2D,
		Children: []*euicc.DERNode{
			{
				Tag: 0xA0,
				Children: []*euicc.DERNode{
					{
						Tag: 0xE3,
						Children: []*euicc.DERNode{
							{Tag: 0x5A, Value: iccidRaw},
							{Tag: 0x4F, Value: isdpAid},
							{Tag: 0x9F70, Value: []byte{0x01}},
							{Tag: 0x90, Value: []byte("Demo UK")},
							{Tag: 0x91, Value: []byte("DemoTel")},
							{Tag: 0x92, Value: []byte("DemoTel eSIM")},
							{Tag: 0x95, Value: []byte{0x02}},
						},
					},
				},
			},
		},
	})
	info2Resp := mustPack(t, &euicc.DERNode{
		Tag: 0xBF22,
		Children: []*euicc.DERNode{
			{Tag: 0x81, Value: []byte{2, 2, 0}},
			{Tag: 0x82, Value: []byte{2, 2, 1}},
			{Tag: 0x83, Value: []byte{5, 1, 0}},
			{
				Tag: 0x84,
				Children: []*euicc.DERNode{
					{Tag: 0x81, Value: []byte{0x03}},
					{Tag: 0x82, Value: euicc.Uint64ToBin(166400)},
					{Tag: 0x83, Value: euicc.Uint64ToBin(12000)},
				},
			},
			{Tag: 0x88, Value: []byte{0x03, 0x80}}, // additionalProfile
			{Tag: 0xAB, Value: []byte{0x02}},       // mediumEuicc
			{Tag: 0x0C, Value: []byte("GSMA-SAS-UP-TEST")},
		},
	})

	apdu := &mockAPDU{
		handler: func(tx []byte) ([]byte, error) {
			der := tx[5:]
			node, err := euicc.UnpackFirst(der)
			if err != nil {
				return nil, err
			}
			var out []byte
			switch node.Tag {
			case 0xBF3E:
				out = eidResp
			case 0xBF2D:
				out = profilesResp
			case 0xBF22:
				out = info2Resp
			case 0xBF31, 0xBF32, 0xBF33:
				// Verify Enable/Disable wrap in 0xA0 + 0x81, while Delete puts 0x5A directly.
				if node.Tag == 0xBF33 {
					if _, err := euicc.FindTag(node.Value, 0x5A); err != nil {
						t.Errorf("DeleteProfile missing direct 0x5A: %v", err)
					}
				} else {
					if _, err := euicc.FindTag(node.Value, 0xA0); err != nil {
						t.Errorf("Enable/Disable missing 0xA0: %v", err)
					}
					rf, err := euicc.FindTag(node.Value, 0x81)
					if err != nil || len(rf.Value) != 1 {
						t.Errorf("Enable/Disable missing 0x81 refreshFlag: %v", err)
					}
				}
				out = mustPack(t, &euicc.DERNode{
					Tag:      node.Tag,
					Children: []*euicc.DERNode{{Tag: 0x80, Value: []byte{0x00}}},
				})
			default:
				t.Fatalf("unexpected tag %#x", node.Tag)
			}
			return append(out, 0x90, 0x00), nil
		},
	}

	ctx := context.Background()
	c := euicc.NewClient(apdu)
	if err := c.Init(ctx); err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer c.Close(ctx)

	eid, err := c.ES10cGetEID(ctx)
	if err != nil || eid != "89049032001001234500012345678901" {
		t.Fatalf("GetEID = %q, err=%v", eid, err)
	}

	profiles, err := c.ES10cGetProfilesInfo(ctx)
	if err != nil || len(profiles) != 1 {
		t.Fatalf("GetProfilesInfo = %+v, err=%v", profiles, err)
	}
	if profiles[0].ICCID != "8900101201234567890" || profiles[0].ProfileState != euicc.ProfileStateEnabled || profiles[0].ProfileClass != euicc.ProfileClassOperational {
		t.Fatalf("unexpected profile: %+v", profiles[0])
	}

	info2, err := c.ES10cExGetEUICCInfo2(ctx)
	if err != nil {
		t.Fatalf("GetEUICCInfo2: %v", err)
	}
	if info2.SVN != "2.2.1" || info2.ExtCardResource.FreeNonVolatileMemory != 166400 || info2.EUICCCategory != "mediumEuicc" {
		t.Fatalf("unexpected info2: %+v", info2)
	}

	if rc, err := c.ES10cEnableProfile(ctx, "8900101201234567890", true); err != nil || rc != 0 {
		t.Fatalf("EnableProfile rc=%d err=%v", rc, err)
	}
	if rc, err := c.ES10cDeleteProfile(ctx, "8900101201234567890"); err != nil || rc != 0 {
		t.Fatalf("DeleteProfile rc=%d err=%v", rc, err)
	}
}

func TestDownloadProfileEndToEndMock(t *testing.T) {
	txID := []byte{0x01, 0x02, 0x03, 0x04}
	confirmCode := "1234"
	ccHash1 := sha256.Sum256([]byte(confirmCode))
	h2 := sha256.New()
	h2.Write(ccHash1[:])
	h2.Write(txID)
	wantHashCC := h2.Sum(nil)

	serverSigned1 := mustPack(t, &euicc.DERNode{
		Tag:      0x30,
		Children: []*euicc.DERNode{{Tag: 0x80, Value: txID}},
	})
	serverSig1 := mustPack(t, &euicc.DERNode{Tag: 0x5F37, Value: []byte{0x11, 0x22}})
	ciPKID := mustPack(t, &euicc.DERNode{Tag: 0x04, Value: []byte{0x33, 0x44}})
	cert := mustPack(t, &euicc.DERNode{Tag: 0x30, Value: []byte{0x55, 0x66}})

	smdpSigned2 := mustPack(t, &euicc.DERNode{
		Tag: 0x30,
		Children: []*euicc.DERNode{
			{Tag: 0x80, Value: txID},
			{Tag: 0x01, Value: []byte{0xFF}}, // ccRequiredFlag = true
		},
	})
	iccidRaw, _ := euicc.GSMBCDToBytes("8900101201234567891", 10)
	metaDER := mustPack(t, &euicc.DERNode{
		Tag: 0xBF25,
		Children: []*euicc.DERNode{
			{Tag: 0x5A, Value: iccidRaw},
			{Tag: 0x91, Value: []byte("SimDeck Tel")},
			{Tag: 0x92, Value: []byte("Test Profile")},
			{Tag: 0x95, Value: []byte{0x02}},
		},
	})

	bppDER := mustPack(t, &euicc.DERNode{
		Tag: 0xBF36,
		Children: []*euicc.DERNode{
			{Tag: 0xBF23, Value: []byte{0x01}},
			{Tag: 0xA0, Value: []byte{0x87, 0x01, 0x02}},
			{Tag: 0xA1, Children: []*euicc.DERNode{{Tag: 0x88, Value: []byte{0x03}}}},
			{Tag: 0xA3, Children: []*euicc.DERNode{{Tag: 0x86, Value: []byte{0x04}}, {Tag: 0x86, Value: []byte{0x05}}}},
		},
	})

	httpMock := &mockHTTP{
		handler: func(path string, headers map[string]string, _ []byte) (int, []byte, error) {
			if headers["X-Admin-Protocol"] != "gsma/rsp/v2.2.0" {
				t.Errorf("missing X-Admin-Protocol header")
			}
			okHeader := map[string]any{
				"functionExecutionStatus": map[string]any{"status": "Executed-Success"},
			}
			var payload map[string]any
			switch path {
			case "/gsma/rsp2/es9plus/initiateAuthentication":
				payload = map[string]any{
					"header":              okHeader,
					"transactionId":       "01020304",
					"serverSigned1":       base64.StdEncoding.EncodeToString(serverSigned1),
					"serverSignature1":    base64.StdEncoding.EncodeToString(serverSig1),
					"euiccCiPKIdToBeUsed": base64.StdEncoding.EncodeToString(ciPKID),
					"serverCertificate":   base64.StdEncoding.EncodeToString(cert),
				}
			case "/gsma/rsp2/es9plus/authenticateClient":
				payload = map[string]any{
					"header":          okHeader,
					"transactionId":   "01020304",
					"profileMetadata": base64.StdEncoding.EncodeToString(metaDER),
					"smdpSigned2":     base64.StdEncoding.EncodeToString(smdpSigned2),
					"smdpSignature2":  base64.StdEncoding.EncodeToString(serverSig1),
					"smdpCertificate": base64.StdEncoding.EncodeToString(cert),
				}
			case "/gsma/rsp2/es9plus/getBoundProfilePackage":
				payload = map[string]any{
					"header":              okHeader,
					"transactionId":       "01020304",
					"boundProfilePackage": base64.StdEncoding.EncodeToString(bppDER),
				}
			default:
				t.Fatalf("unexpected HTTP path: %s", path)
			}
			b, err := json.Marshal(payload)
			return http.StatusOK, b, err
		},
	}

	bppSegmentsReceived := 0
	var gotHashCC []byte
	apdu := &mockAPDU{
		handler: func(tx []byte) ([]byte, error) {
			der := tx[5:]
			if len(der) >= 2 && der[0] == 0xBF && der[1] == 0x2E {
				out := mustPack(t, &euicc.DERNode{Tag: 0xBF2E, Children: []*euicc.DERNode{{Tag: 0x80, Value: []byte{1, 2, 3, 4}}}})
				return append(out, 0x90, 0x00), nil
			}
			if len(der) >= 2 && der[0] == 0xBF && der[1] == 0x20 {
				out := mustPack(t, &euicc.DERNode{Tag: 0xBF20, Value: []byte{0x82, 0x03, 0x02, 0x02, 0x00}})
				return append(out, 0x90, 0x00), nil
			}
			if len(der) >= 2 && der[0] == 0xBF && der[1] == 0x38 {
				return append([]byte{0xBF, 0x38, 0x02, 0xA0, 0x00}, 0x90, 0x00), nil
			}
			if len(der) >= 2 && der[0] == 0xBF && der[1] == 0x21 {
				root, err := euicc.FindTag(der, 0xBF21)
				if err != nil {
					t.Fatalf("FindTag 0xBF21: %v", err)
				}
				ccNode, err := euicc.FindTag(root.Value, 0x04)
				if err != nil {
					t.Fatalf("missing hashCc 0x04: %v", err)
				}
				gotHashCC = bytes.Clone(ccNode.Value)
				return append([]byte{0xBF, 0x21, 0x02, 0xA0, 0x00}, 0x90, 0x00), nil
			}
			// BPP segments (7 total: BF36+BF23, A0, A1-hdr, A1-c0, A3-hdr, A3-c0, A3-c1)
			bppSegmentsReceived++
			if bppSegmentsReceived == 7 {
				installRes := mustPack(t, &euicc.DERNode{
					Tag: 0xBF37,
					Children: []*euicc.DERNode{
						{
							Tag: 0xBF27,
							Children: []*euicc.DERNode{
								{Tag: 0xBF2F, Children: []*euicc.DERNode{{Tag: 0x80, Value: []byte{0x2A}}}},
								{Tag: 0xA2, Children: []*euicc.DERNode{{Tag: 0xA0}}},
							},
						},
					},
				})
				return append(installRes, 0x90, 0x00), nil
			}
			return []byte{0x90, 0x00}, nil
		},
	}

	ctx := context.Background()
	client := euicc.NewClient(apdu, euicc.WithMSS(250), euicc.WithHTTPTransport(httpMock))
	if err := client.Init(ctx); err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer client.Close(ctx)

	var previewed *euicc.ProfileMetadata
	res, err := client.DownloadProfile(ctx, euicc.DownloadOptions{
		ActivationCode:   "LPA:1$smdp.simdeck.test$MATCH-123$$1",
		ConfirmationCode: confirmCode,
		OnPreview: func(meta *euicc.ProfileMetadata) (bool, error) {
			previewed = meta
			return true, nil
		},
	})
	if err != nil {
		t.Fatalf("DownloadProfile failed: %v", err)
	}
	if !bytes.Equal(gotHashCC, wantHashCC) {
		t.Fatalf("hashCc = %x, want %x", gotHashCC, wantHashCC)
	}
	if previewed == nil || previewed.ProfileName != "Test Profile" || previewed.ICCID != "8900101201234567891" {
		t.Fatalf("unexpected preview: %+v", previewed)
	}
	if res.SeqNumber != 0x2A || bppSegmentsReceived != 7 {
		t.Fatalf("res=%+v segments=%d", res, bppSegmentsReceived)
	}
}

func TestES9pErrorLookup(t *testing.T) {
	if msg := euicc.ES9pErrorMessage("8.2.6", "3.8"); msg != "MatchingID (AC_Token or EventID) is refused" {
		t.Fatalf("unexpected error msg: %q", msg)
	}
	if msg := euicc.ES9pErrorMessage("9.9", "9.9"); msg != "" {
		t.Fatalf("expected empty msg, got %q", msg)
	}
}
