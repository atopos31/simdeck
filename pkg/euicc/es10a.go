package euicc

import (
	"context"
	"fmt"
)

// ConfiguredAddresses matches struct es10a_euicc_configured_addresses.
type ConfiguredAddresses struct {
	DefaultDPAddress string `json:"defaultDpAddress,omitempty"`
	RootDSAddress    string `json:"rootDsAddress,omitempty"`
}

// ES10aGetEuiccConfiguredAddresses retrieves the default SM-DP+ and root SM-DS
// addresses stored in the eUICC (tag 0xBF3C; 1-to-1 with es10a_get_euicc_configured_addresses).
func (c *Client) ES10aGetEuiccConfiguredAddresses(ctx context.Context) (*ConfiguredAddresses, error) {
	req, err := Pack(&DERNode{Tag: 0xBF3C})
	if err != nil {
		return nil, err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return nil, err
	}

	root, err := FindTag(resp, 0xBF3C)
	if err != nil {
		return nil, fmt.Errorf("es10a get configured addresses: %w", err)
	}

	addr := &ConfiguredAddresses{}
	for node, err := range Nodes(root.Value) {
		if err != nil {
			return nil, err
		}
		switch node.Tag {
		case 0x80:
			addr.DefaultDPAddress = string(node.Value)
		case 0x81:
			addr.RootDSAddress = string(node.Value)
		}
	}
	return addr, nil
}

// ES10aSetDefaultDpAddress updates the default SM-DP+ address in the eUICC
// (tag 0xBF3F; returns SGP.22 result code 0 on success; 1-to-1 with es10a_set_default_dp_address).
func (c *Client) ES10aSetDefaultDpAddress(ctx context.Context, dpAddress string) (int, error) {
	req, err := Pack(&DERNode{
		Tag: 0xBF3F,
		Children: []*DERNode{
			{Tag: 0x80, Value: []byte(dpAddress)},
		},
	})
	if err != nil {
		return -1, err
	}
	resp, err := c.ES10xCommand(ctx, req)
	if err != nil {
		return -1, err
	}

	root, err := FindTag(resp, 0xBF3F)
	if err != nil {
		return -1, fmt.Errorf("es10a set default dp address: %w", err)
	}
	resNode, err := FindTag(root.Value, 0x80)
	if err != nil {
		return -1, fmt.Errorf("es10a set default dp address result: %w", err)
	}
	return int(BinToUint64(resNode.Value)), nil
}
