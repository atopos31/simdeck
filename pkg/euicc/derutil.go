package euicc

import (
	"bytes"
	"errors"
	"fmt"
	"iter"
	"slices"
)

var (
	// ErrDERTruncated indicates a truncated or malformed BER/DER TLV structure.
	ErrDERTruncated = errors.New("euicc: truncated or malformed DER TLV")
	// ErrDERTagNotFound indicates the requested ASN.1 tag was not found.
	ErrDERTagNotFound = errors.New("euicc: DER tag not found")
	// ErrDERLengthUnsupported indicates a BER length encoding > 4 bytes.
	ErrDERLengthUnsupported = errors.New("euicc: unsupported DER length encoding")
)

// DERNode represents an ASN.1 BER/DER TLV node for both unpacking and packing
// (1-to-1 equivalent of struct euicc_derutil_node).
type DERNode struct {
	Tag      uint16
	Value    []byte
	Raw      []byte     // full TLV slice (tag + length + value) when unpacked
	Children []*DERNode // child nodes when packing
	Headless bool       // omit tag & length when packing (emit children/value only)
}

// UnpackFirst decodes the first BER-TLV node from buf
// (1-to-1 equivalent of euicc_derutil_unpack_first).
func UnpackFirst(buf []byte) (DERNode, error) {
	if len(buf) < 2 {
		return DERNode{}, ErrDERTruncated
	}

	pos := 0
	var tag uint16
	if (buf[pos] & 0x1F) == 0x1F {
		if len(buf) < 3 {
			return DERNode{}, ErrDERTruncated
		}
		tag = uint16(buf[pos])<<8 | uint16(buf[pos+1])
		pos += 2
	} else {
		tag = uint16(buf[pos])
		pos++
	}

	if pos >= len(buf) {
		return DERNode{}, ErrDERTruncated
	}

	var length int
	if (buf[pos] & 0x80) != 0 {
		numBytes := int(buf[pos] & 0x7F)
		pos++
		if numBytes == 0 || numBytes > 4 || pos+numBytes > len(buf) {
			return DERNode{}, ErrDERLengthUnsupported
		}
		for range numBytes {
			length = (length << 8) | int(buf[pos])
			pos++
		}
	} else {
		length = int(buf[pos])
		pos++
	}

	end := pos + length
	if end > len(buf) || end < pos {
		return DERNode{}, ErrDERTruncated
	}

	return DERNode{
		Tag:   tag,
		Value: buf[pos:end],
		Raw:   buf[:end],
	}, nil
}

// Nodes returns a Go 1.23+ iterator yielding each sibling BER-TLV node in buf
// (modern Go replacement for while (euicc_derutil_unpack_next(...) == 0)).
func Nodes(buf []byte) iter.Seq2[DERNode, error] {
	return func(yield func(DERNode, error) bool) {
		rem := buf
		for len(rem) > 0 {
			node, err := UnpackFirst(rem)
			if err != nil {
				yield(DERNode{}, err)
				return
			}
			if !yield(node, nil) {
				return
			}
			rem = rem[len(node.Raw):]
		}
	}
}

// FindAliasTags locates the first sibling TLV node whose tag matches any tag in tags
// (1-to-1 equivalent of euicc_derutil_unpack_find_alias_tags).
func FindAliasTags(buf []byte, tags ...uint16) (DERNode, error) {
	for node, err := range Nodes(buf) {
		if err != nil {
			return DERNode{}, err
		}
		if slices.Contains(tags, node.Tag) {
			return node, nil
		}
	}
	return DERNode{}, fmt.Errorf("%w: %#x", ErrDERTagNotFound, tags)
}

// FindTag locates the first sibling TLV node with the given tag
// (1-to-1 equivalent of euicc_derutil_unpack_find_tag).
func FindTag(buf []byte, tag uint16) (DERNode, error) {
	return FindAliasTags(buf, tag)
}

// Pack serializes a DERNode tree into BER/DER bytes
// (1-to-1 equivalent of euicc_derutil_pack_alloc).
func Pack(node *DERNode) ([]byte, error) {
	if node == nil {
		return nil, nil
	}

	var body []byte
	if len(node.Children) > 0 {
		var buf bytes.Buffer
		for _, child := range node.Children {
			if child == nil {
				continue
			}
			encoded, err := Pack(child)
			if err != nil {
				return nil, err
			}
			buf.Write(encoded)
		}
		body = buf.Bytes()
	} else {
		body = node.Value
	}

	if node.Headless {
		return bytes.Clone(body), nil
	}

	var out bytes.Buffer
	writeDERTag(&out, node.Tag)
	writeDERLength(&out, len(body))
	out.Write(body)
	return out.Bytes(), nil
}

func writeDERTag(out *bytes.Buffer, tag uint16) {
	if tag > 0xFF {
		out.WriteByte(byte(tag >> 8))
		out.WriteByte(byte(tag))
	} else {
		out.WriteByte(byte(tag))
	}
}

func writeDERLength(out *bytes.Buffer, n int) {
	switch {
	case n < 0x80:
		out.WriteByte(byte(n))
	case n <= 0xFF:
		out.WriteByte(0x81)
		out.WriteByte(byte(n))
	case n <= 0xFFFF:
		out.WriteByte(0x82)
		out.WriteByte(byte(n >> 8))
		out.WriteByte(byte(n))
	case n <= 0xFFFFFF:
		out.WriteByte(0x83)
		out.WriteByte(byte(n >> 16))
		out.WriteByte(byte(n >> 8))
		out.WriteByte(byte(n))
	default:
		out.WriteByte(0x84)
		out.WriteByte(byte(n >> 24))
		out.WriteByte(byte(n >> 16))
		out.WriteByte(byte(n >> 8))
		out.WriteByte(byte(n))
	}
}

// BinToUint64 converts a big-endian unsigned byte slice into uint64
// (1-to-1 equivalent of euicc_derutil_convert_bin2long).
func BinToUint64(buf []byte) uint64 {
	var v uint64
	for _, b := range buf {
		v = (v << 8) | uint64(b)
	}
	return v
}

// Uint64ToBin encodes a non-negative integer into minimal big-endian bytes
// (1-to-1 equivalent of euicc_derutil_convert_long2bin).
func Uint64ToBin(v uint64) []byte {
	if v == 0 {
		return []byte{0x00}
	}
	var tmp [8]byte
	i := len(tmp)
	for v > 0 {
		i--
		tmp[i] = byte(v & 0xFF)
		v >>= 8
	}
	return bytes.Clone(tmp[i:])
}

// BitsToBin encodes bit indices into an ASN.1 BIT STRING payload
// (leading unused-bits byte = 0x00, MSB first; 1-to-1 with euicc_derutil_convert_bits2bin).
func BitsToBin(bits []uint32) []byte {
	if len(bits) == 0 {
		return []byte{0x00}
	}
	maxBit := slices.Max(bits)
	out := make([]byte, (maxBit/8)+2)
	out[0] = 0x00
	for _, b := range bits {
		out[(b/8)+1] |= 1 << (7 - (b % 8))
	}
	return out
}

// BinToBitStrings decodes an ASN.1 BIT STRING payload using desc labels
// (1-to-1 equivalent of euicc_derutil_convert_bin2bits_str).
func BinToBitStrings(buf []byte, desc []string) ([]string, error) {
	if len(buf) < 1 {
		return nil, ErrDERTruncated
	}
	unused := buf[0]
	if unused > 7 {
		return nil, fmt.Errorf("%w: invalid bitstring unused bits %d", ErrDERTruncated, unused)
	}
	payload := buf[1:]
	out := make([]string, 0)
	for j, b := range payload {
		flags := b
		if j == len(payload)-1 && unused > 0 {
			flags &= ^byte(uint16(0xFF) >> (8 - unused))
		}
		for i := range 8 {
			bitIdx := j*8 + i
			if bitIdx >= len(desc) {
				break
			}
			if (flags & 0x80) != 0 {
				out = append(out, desc[bitIdx])
			}
			flags <<= 1
		}
	}
	return out, nil
}
