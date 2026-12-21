package euicc

import (
	"context"
	"fmt"
)

// ExtCardResource matches es10c_ex_euiccinfo2.extCardResource.
type ExtCardResource struct {
	InstalledApplication  uint64 `json:"installedApplication"`
	FreeNonVolatileMemory uint64 `json:"freeNonVolatileMemory"`
	FreeVolatileMemory    uint64 `json:"freeVolatileMemory"`
}

// CertificationDataObject matches es10c_ex_euiccinfo2.certificationDataObject.
type CertificationDataObject struct {
	PlatformLabel    string `json:"platformLabel,omitempty"`
	DiscoveryBaseURL string `json:"discoveryBaseURL,omitempty"`
}

// EUICCInfo2 matches struct es10c_ex_euiccinfo2.
type EUICCInfo2 struct {
	ProfileVersion                 string                  `json:"profileVersion,omitempty"`
	SVN                            string                  `json:"svn,omitempty"`
	EUICCFirmwareVer               string                  `json:"euiccFirmwareVer,omitempty"`
	ExtCardResource                ExtCardResource         `json:"extCardResource"`
	UICCCapability                 []string                `json:"uiccCapability,omitempty"`
	TS102241Version                string                  `json:"ts102241Version,omitempty"`
	GlobalPlatformVersion          string                  `json:"globalplatformVersion,omitempty"`
	RSPCapability                  []string                `json:"rspCapability,omitempty"`
	EUICCCiPKIdListForVerification []string                `json:"euiccCiPKIdListForVerification,omitempty"`
	EUICCCiPKIdListForSigning      []string                `json:"euiccCiPKIdListForSigning,omitempty"`
	EUICCCategory                  string                  `json:"euiccCategory,omitempty"`
	ForbiddenProfilePolicyRules    []string                `json:"forbiddenProfilePolicyRules,omitempty"`
	PPVersion                      string                  `json:"ppVersion,omitempty"`
	SASAccreditationNumber         string                  `json:"sasAcreditationNumber,omitempty"`
	CertificationDataObject        CertificationDataObject `json:"certificationDataObject"`
}

var (
	uiccCapabilityDesc = []string{
		"contactlessSupport",
		"usimSupport",
		"isimSupport",
		"csimSupport",
		"akaMilenage",
		"akaCave",
		"akaTuak128",
		"akaTuak256",
		"rfu1",
		"rfu2",
		"gbaAuthenUsim",
		"gbaAuthenISim",
		"mbmsAuthenUsim",
		"eapClient",
		"javacard",
		"multos",
		"multipleUsimSupport",
		"multipleIsimSupport",
		"multipleCsimSupport",
		"berTlvFileSupport",
		"dfLinkSupport",
		"catTp",
		"getIdentity",
		"profile-a-x25519",
		"profile-b-p256",
		"suciCalculatorApi",
	}
	rspCapabilityDesc = []string{
		"additionalProfile",
		"crlSupport",
		"rpmSupport",
		"testProfileSupport",
		"deviceInfoExtensibilitySupport",
	}
	pprDesc = []string{
		"pprUpdateControl",
		"ppr1",
		"ppr2",
		"ppr3",
	}
)

func formatVersionType(b []byte) string {
	if len(b) != 3 {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", b[0], b[1], b[2])
}

// ES10cExGetEUICCInfo2 retrieves and decodes EUICCInfo2 (tag 0xBF22;
// 1-to-1 equivalent of es10c_ex_get_euiccinfo2).
func (c *Client) ES10cExGetEUICCInfo2(ctx context.Context) (*EUICCInfo2, error) {
	req, err := Pack(&DERNode{Tag: 0xBF22})
	if err != nil {
		return nil, err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return nil, err
	}
	return ParseEUICCInfo2(resp)
}

// ParseEUICCInfo2 parses a DER-encoded EUICCInfo2 response (tag 0xBF22).
func ParseEUICCInfo2(resp []byte) (*EUICCInfo2, error) {
	root, err := FindTag(resp, 0xBF22)
	if err != nil {
		return nil, fmt.Errorf("es10c_ex euiccInfo2: %w", err)
	}

	info := &EUICCInfo2{}
	for node, err := range Nodes(root.Value) {
		if err != nil {
			return nil, err
		}
		switch node.Tag {
		case 0x81:
			info.ProfileVersion = formatVersionType(node.Value)
		case 0x82:
			info.SVN = formatVersionType(node.Value)
		case 0x83:
			info.EUICCFirmwareVer = formatVersionType(node.Value)
		case 0x84:
			for child, err := range Nodes(node.Value) {
				if err != nil {
					return nil, err
				}
				switch child.Tag {
				case 0x81:
					info.ExtCardResource.InstalledApplication = BinToUint64(child.Value)
				case 0x82:
					info.ExtCardResource.FreeNonVolatileMemory = BinToUint64(child.Value)
				case 0x83:
					info.ExtCardResource.FreeVolatileMemory = BinToUint64(child.Value)
				}
			}
		case 0x85:
			bits, err := BinToBitStrings(node.Value, uiccCapabilityDesc)
			if err != nil {
				return nil, err
			}
			info.UICCCapability = bits
		case 0x86:
			info.TS102241Version = formatVersionType(node.Value)
		case 0x87:
			info.GlobalPlatformVersion = formatVersionType(node.Value)
		case 0x88:
			bits, err := BinToBitStrings(node.Value, rspCapabilityDesc)
			if err != nil {
				return nil, err
			}
			info.RSPCapability = bits
		case 0xA9:
			for child, err := range Nodes(node.Value) {
				if err != nil {
					return nil, err
				}
				info.EUICCCiPKIdListForVerification = append(info.EUICCCiPKIdListForVerification, BytesToHex(child.Value))
			}
		case 0xAA:
			for child, err := range Nodes(node.Value) {
				if err != nil {
					return nil, err
				}
				info.EUICCCiPKIdListForSigning = append(info.EUICCCiPKIdListForSigning, BytesToHex(child.Value))
			}
		case 0xAB:
			switch BinToUint64(node.Value) {
			case 1:
				info.EUICCCategory = "basicEuicc"
			case 2:
				info.EUICCCategory = "mediumEuicc"
			case 3:
				info.EUICCCategory = "contactlessEuicc"
			default:
				info.EUICCCategory = "other"
			}
		case 0x99:
			bits, err := BinToBitStrings(node.Value, pprDesc)
			if err != nil {
				return nil, err
			}
			info.ForbiddenProfilePolicyRules = bits
		case 0x04:
			info.PPVersion = formatVersionType(node.Value)
		case 0x0C:
			info.SASAccreditationNumber = string(node.Value)
		case 0xAC:
			for child, err := range Nodes(node.Value) {
				if err != nil {
					return nil, err
				}
				switch child.Tag {
				case 0x80:
					info.CertificationDataObject.PlatformLabel = string(child.Value)
				case 0x81:
					info.CertificationDataObject.DiscoveryBaseURL = string(child.Value)
				}
			}
		}
	}

	return info, nil
}
