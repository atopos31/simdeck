package euicc

import (
	"context"
	"encoding/base64"
	"fmt"
)

// ProfileInfo matches struct es10c_profile_info_list.
type ProfileInfo struct {
	ICCID               string       `json:"iccid"`
	ISDPAID             string       `json:"isdpAid"`
	ProfileState        ProfileState `json:"profileState"`
	ProfileClass        ProfileClass `json:"profileClass"`
	ProfileNickname     string       `json:"profileNickname,omitempty"`
	ServiceProviderName string       `json:"serviceProviderName,omitempty"`
	ProfileName         string       `json:"profileName,omitempty"`
	IconType            IconType     `json:"iconType"`
	Icon                string       `json:"icon,omitempty"`
}

// ES10cGetProfilesInfo lists all profiles installed on the eUICC
// (tag 0xBF2D; 1-to-1 equivalent of es10c_get_profiles_info).
func (c *Client) ES10cGetProfilesInfo(ctx context.Context) ([]ProfileInfo, error) {
	req, err := Pack(&DERNode{Tag: 0xBF2D})
	if err != nil {
		return nil, err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return nil, err
	}

	root, err := FindTag(resp, 0xBF2D)
	if err != nil {
		return nil, fmt.Errorf("es10c get profiles info: %w", err)
	}
	listNode, err := FindTag(root.Value, 0xA0)
	if err != nil {
		return nil, fmt.Errorf("es10c profile list 0xA0: %w", err)
	}

	profiles := make([]ProfileInfo, 0)
	for entry, err := range Nodes(listNode.Value) {
		if err != nil {
			return nil, err
		}
		if entry.Tag != 0xE3 {
			continue
		}

		p := ProfileInfo{
			ProfileState: ProfileStateNull,
			ProfileClass: ProfileClassNull,
			IconType:     IconTypeNull,
		}
		for field, err := range Nodes(entry.Value) {
			if err != nil {
				return nil, err
			}
			switch field.Tag {
			case 0x5A:
				p.ICCID = BytesToGSMBCD(field.Value)
			case 0x4F:
				p.ISDPAID = BytesToHex(field.Value)
			case 0x9F70:
				switch ProfileState(BinToUint64(field.Value)) {
				case ProfileStateDisabled:
					p.ProfileState = ProfileStateDisabled
				case ProfileStateEnabled:
					p.ProfileState = ProfileStateEnabled
				default:
					p.ProfileState = ProfileStateUndefined
				}
			case 0x90:
				p.ProfileNickname = string(field.Value)
			case 0x91:
				p.ServiceProviderName = string(field.Value)
			case 0x92:
				p.ProfileName = string(field.Value)
			case 0x93:
				switch IconType(BinToUint64(field.Value)) {
				case IconTypeJPEG:
					p.IconType = IconTypeJPEG
				case IconTypePNG:
					p.IconType = IconTypePNG
				default:
					p.IconType = IconTypeUndefined
				}
			case 0x94:
				p.Icon = base64.StdEncoding.EncodeToString(field.Value)
			case 0x95:
				switch ProfileClass(BinToUint64(field.Value)) {
				case ProfileClassTest:
					p.ProfileClass = ProfileClassTest
				case ProfileClassProvisioning:
					p.ProfileClass = ProfileClassProvisioning
				case ProfileClassOperational:
					p.ProfileClass = ProfileClassOperational
				default:
					p.ProfileClass = ProfileClassUndefined
				}
			}
		}
		profiles = append(profiles, p)
	}

	return profiles, nil
}

func (c *Client) es10cProfileOp(ctx context.Context, opTag uint16, id string, withRefresh bool, refresh bool) (int, error) {
	var idNode DERNode
	if len(id) == 32 {
		b, err := HexToBytes(id)
		if err != nil {
			return -1, err
		}
		idNode = DERNode{Tag: 0x4F, Value: b}
	} else {
		b, err := GSMBCDToBytes(id, 10)
		if err != nil {
			return -1, err
		}
		idNode = DERNode{Tag: 0x5A, Value: b}
	}

	reqNode := &DERNode{Tag: opTag}
	if withRefresh {
		flag := byte(0x00)
		if refresh {
			flag = 0xFF
		}
		reqNode.Children = []*DERNode{
			{Tag: 0xA0, Children: []*DERNode{&idNode}},
			{Tag: 0x81, Value: []byte{flag}},
		}
	} else {
		reqNode.Children = []*DERNode{&idNode}
	}

	req, err := Pack(reqNode)
	if err != nil {
		return -1, err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return -1, err
	}

	root, err := FindTag(resp, opTag)
	if err != nil {
		return -1, fmt.Errorf("es10c op %#x: %w", opTag, err)
	}
	resNode, err := FindTag(root.Value, 0x80)
	if err != nil {
		return -1, fmt.Errorf("es10c op %#x result: %w", opTag, err)
	}
	return int(BinToUint64(resNode.Value)), nil
}

// ES10cEnableProfile enables a profile by ICCID or 32-hex-char ISD-P AID
// (tag 0xBF31; 0 indicates success).
func (c *Client) ES10cEnableProfile(ctx context.Context, id string, refresh bool) (int, error) {
	return c.es10cProfileOp(ctx, 0xBF31, id, true, refresh)
}

// ES10cDisableProfile disables a profile by ICCID or 32-hex-char ISD-P AID
// (tag 0xBF32; 0 indicates success).
func (c *Client) ES10cDisableProfile(ctx context.Context, id string, refresh bool) (int, error) {
	return c.es10cProfileOp(ctx, 0xBF32, id, true, refresh)
}

// ES10cDeleteProfile deletes a disabled profile by ICCID or 32-hex-char ISD-P AID
// (tag 0xBF33; 0 indicates success).
func (c *Client) ES10cDeleteProfile(ctx context.Context, id string) (int, error) {
	return c.es10cProfileOp(ctx, 0xBF33, id, false, false)
}

// ES10cMemoryReset resets all operational/test/default profiles on the eUICC
// (tag 0xBF34 with resetOptions 0x82 = {0x05, 0xE0}; 1-to-1 with es10c_euicc_memory_reset).
func (c *Client) ES10cMemoryReset(ctx context.Context) (int, error) {
	req, err := Pack(&DERNode{
		Tag: 0xBF34,
		Children: []*DERNode{
			{Tag: 0x82, Value: []byte{0x05, 0xE0}},
		},
	})
	if err != nil {
		return -1, err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return -1, err
	}
	root, err := FindTag(resp, 0xBF34)
	if err != nil {
		return -1, fmt.Errorf("es10c memory reset: %w", err)
	}
	resNode, err := FindTag(root.Value, 0x80)
	if err != nil {
		return -1, fmt.Errorf("es10c memory reset result: %w", err)
	}
	return int(BinToUint64(resNode.Value)), nil
}

// ES10cGetEID retrieves the eUICC 32-character hexadecimal EID
// (tag 0xBF3E with tagList 0x5C = {0x5A}; 1-to-1 with es10c_get_eid).
func (c *Client) ES10cGetEID(ctx context.Context) (string, error) {
	req, err := Pack(&DERNode{
		Tag: 0xBF3E,
		Children: []*DERNode{
			{Tag: 0x5C, Value: []byte{0x5A}},
		},
	})
	if err != nil {
		return "", err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return "", err
	}
	root, err := FindTag(resp, 0xBF3E)
	if err != nil {
		return "", fmt.Errorf("es10c get eid: %w", err)
	}
	eidNode, err := FindTag(root.Value, 0x5A)
	if err != nil {
		return "", fmt.Errorf("es10c get eid 0x5A: %w", err)
	}
	return BytesToHex(eidNode.Value), nil
}

// ES10cSetNickname sets the user-visible nickname for the profile identified by iccid
// (tag 0xBF29; 0 indicates success; 1-to-1 with es10c_set_nickname).
func (c *Client) ES10cSetNickname(ctx context.Context, iccid, nickname string) (int, error) {
	iccidBin, err := GSMBCDToBytes(iccid, 10)
	if err != nil {
		return -1, err
	}
	req, err := Pack(&DERNode{
		Tag: 0xBF29,
		Children: []*DERNode{
			{Tag: 0x5A, Value: iccidBin},
			{Tag: 0x90, Value: []byte(nickname)},
		},
	})
	if err != nil {
		return -1, err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return -1, err
	}
	root, err := FindTag(resp, 0xBF29)
	if err != nil {
		return -1, fmt.Errorf("es10c set nickname: %w", err)
	}
	resNode, err := FindTag(root.Value, 0x80)
	if err != nil {
		return -1, fmt.Errorf("es10c set nickname result: %w", err)
	}
	return int(BinToUint64(resNode.Value)), nil
}
