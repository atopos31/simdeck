package euicc

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// ProfileMetadata matches struct es8p_metadata.
type ProfileMetadata struct {
	ICCID               string       `json:"iccid"`
	ServiceProviderName string       `json:"serviceProviderName,omitempty"`
	ProfileName         string       `json:"profileName,omitempty"`
	IconType            IconType     `json:"iconType"`
	Icon                string       `json:"icon,omitempty"`
	ProfileClass        ProfileClass `json:"profileClass"`
}

// ParseES8pMetadata decodes a base64-encoded StoreMetadataRequest (tag 0xBF25)
// (1-to-1 equivalent of es8p_metadata_parse).
func ParseES8pMetadata(b64ProfileMetadata string) (*ProfileMetadata, error) {
	raw, err := decodeBase64Flexible(b64ProfileMetadata)
	if err != nil {
		return nil, fmt.Errorf("es8p metadata base64 decode: %w", err)
	}

	root, err := FindTag(raw, 0xBF25)
	if err != nil {
		return nil, fmt.Errorf("es8p metadata tag 0xBF25: %w", err)
	}

	meta := &ProfileMetadata{
		IconType:     IconTypeNull,
		ProfileClass: ProfileClassNull,
	}

	for node, err := range Nodes(root.Value) {
		if err != nil {
			return nil, err
		}
		switch node.Tag {
		case 0x5A:
			meta.ICCID = BytesToGSMBCD(node.Value)
		case 0x91:
			meta.ServiceProviderName = string(node.Value)
		case 0x92:
			meta.ProfileName = string(node.Value)
		case 0x93:
			switch IconType(BinToUint64(node.Value)) {
			case IconTypeJPEG:
				meta.IconType = IconTypeJPEG
			case IconTypePNG:
				meta.IconType = IconTypePNG
			default:
				meta.IconType = IconTypeUndefined
			}
		case 0x94:
			meta.Icon = base64.StdEncoding.EncodeToString(node.Value)
		case 0x95:
			switch ProfileClass(BinToUint64(node.Value)) {
			case ProfileClassTest:
				meta.ProfileClass = ProfileClassTest
			case ProfileClassProvisioning:
				meta.ProfileClass = ProfileClassProvisioning
			case ProfileClassOperational:
				meta.ProfileClass = ProfileClassOperational
			default:
				meta.ProfileClass = ProfileClassUndefined
			}
		case 0xB6, 0xB7, 0x99:
			// Ignored in lpac es8p.c as well.
		}
	}

	return meta, nil
}

// decodeBase64Flexible strips whitespace and accepts padded or unpadded standard base64,
// matching lpac's tolerant base64 decoder.
func decodeBase64Flexible(s string) ([]byte, error) {
	clean := strings.Map(func(r rune) rune {
		switch r {
		case '\r', '\n', ' ', '\t':
			return -1
		default:
			return r
		}
	}, s)
	if b, err := base64.StdEncoding.DecodeString(clean); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(strings.TrimRight(clean, "="))
}
