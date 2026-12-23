package mu300

import (
	"context"
	"encoding/hex"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

// ServingCell holds unified LTE or 5G NR serving cell RF metrics.
type ServingCell struct {
	RAT     string   `json:"rat"` // "LTE" or "NR"
	Band    int      `json:"band"`
	ARFCN   int      `json:"arfcn"`
	PCI     int      `json:"pci"`
	RSRP    *float64 `json:"rsrp,omitempty"`
	RSRQ    *float64 `json:"rsrq,omitempty"`
	SINR    *float64 `json:"sinr,omitempty"`
	BW      string   `json:"bw,omitempty"`
	NodeID  string   `json:"nodeId,omitempty"` // eNB or gNB
	CellID  string   `json:"cellId,omitempty"`
	TAC     string   `json:"tac,omitempty"`
	CA      string   `json:"ca,omitempty"`
	DLMCS   *int     `json:"dlMcs,omitempty"`
	ULMCS   *int     `json:"ulMcs,omitempty"`
	DLBLER  *float64 `json:"dlBler,omitempty"`
	ULBLER  *float64 `json:"ulBler,omitempty"`
}

// NeighborCell represents a detected neighboring LTE/NR base station sector.
type NeighborCell struct {
	RAT   string   `json:"rat"` // "lte" or "nr"
	Band  int      `json:"band"`
	ARFCN int      `json:"arfcn"`
	PCI   int      `json:"pci"`
	RSRP  float64  `json:"rsrp"`
	RSRQ  float64  `json:"rsrq"`
	SINR  *float64 `json:"sinr,omitempty"`
}

// OperatorInfo describes the currently attached mobile network operator.
type OperatorInfo struct {
	Name    string `json:"name"`
	PLMN    string `json:"plmn"`
	Act     int    `json:"act"`
	ActName string `json:"actName"`
	Roaming bool   `json:"roaming"`
}

// NetworkOperatorOption represents an available carrier returned by AT+COPS=?.
type NetworkOperatorOption struct {
	Status     int    `json:"status"` // 1=available, 2=current, 3=forbidden
	StatusName string `json:"statusName"`
	LongName   string `json:"longName"`
	ShortName  string `json:"shortName"`
	PLMN       string `json:"plmn"`
	Act        int    `json:"act"`
	ActName    string `json:"actName"`
}

// ThroughputStats captures real-time WAN interface counters and computed rates.
type ThroughputStats struct {
	Interface string   `json:"interface"`
	IPv4      []string `json:"ipv4,omitempty"`
	IPv6      []string `json:"ipv6,omitempty"`
	RXBytes   uint64   `json:"rxBytes"`
	TXBytes   uint64   `json:"txBytes"`
	RXBps     float64  `json:"rxBps"` // bytes/sec
	TXBps     float64  `json:"txBps"` // bytes/sec
	Up        bool     `json:"up"`
}

// ThermalReading represents a Linux thermal_zone temperature in Celsius.
type ThermalReading struct {
	Zone  string  `json:"zone"`
	TempC float64 `json:"tempC"`
}

// SystemStats holds host CPU, memory, uptime, and thermal telemetry.
type SystemStats struct {
	CPUPercent    float64          `json:"cpuPercent"`
	MemTotalKB    uint64           `json:"memTotalKb"`
	MemAvailKB    uint64           `json:"memAvailKb"`
	UptimeSeconds uint64           `json:"uptimeSeconds"`
	Thermals      []ThermalReading `json:"thermals,omitempty"`
}

// TelemetrySnapshot is the full Starlink-style live telemetry frame streamed to UI.
type TelemetrySnapshot struct {
	Timestamp  int64           `json:"timestamp"`
	Mode       string          `json:"mode"` // "5G SA", "5G NSA", "4G LTE", "SEARCHING", "OFFLINE", "DEMO"
	CFUN       int             `json:"cfun"`
	Registered bool            `json:"registered"`
	Operator   *OperatorInfo   `json:"operator,omitempty"`
	LTE        *ServingCell    `json:"lte,omitempty"`
	NR         *ServingCell    `json:"nr,omitempty"`
	Neighbors  []NeighborCell  `json:"neighbors"`
	Link       ThroughputStats `json:"link"`
	Egress     *EgressInfo     `json:"egress,omitempty"`
	LAN        LANInfo         `json:"lan"`
	System     SystemStats     `json:"system"`
	Quality    int             `json:"quality"` // 0..100 overall link quality score
	SMSUnread  int             `json:"smsUnread"`
}

// TelemetryCollector periodically samples modem RF + net + thermal stats.
type TelemetryCollector struct {
	AT         ATCommander
	NetIface   string
	egress     *egressTracker
	collectMu  sync.Mutex
	lastSnap   *TelemetrySnapshot
	lastSnapAt time.Time
	lastLAN    LANInfo
	lastLANAt  time.Time
	mu         sync.Mutex
	lastSample time.Time
	lastRX     uint64
	lastTX     uint64
	lastCPU    cpuTimes
}

type cpuTimes struct {
	total uint64
	idle  uint64
}

// NewTelemetryCollector creates a TelemetryCollector targeting netIface (default "sipa_eth0").
func NewTelemetryCollector(at ATCommander, netIface string) *TelemetryCollector {
	if netIface == "" {
		netIface = "sipa_eth0"
	}
	return &TelemetryCollector{
		AT:       at,
		NetIface: netIface,
		egress:   newEgressTracker(),
	}
}

// InvalidateEgress forces the next telemetry poll to re-query the outbound public IP.
func (tc *TelemetryCollector) InvalidateEgress() {
	if tc.egress != nil {
		tc.egress.Invalidate()
	}
	tc.collectMu.Lock()
	tc.lastSnapAt = time.Time{}
	tc.collectMu.Unlock()
}

// Collect gathers a fresh TelemetrySnapshot safely (never sends AT+SPENGMD=0,1,0).
// Concurrent callers within 1.5s share the same snapshot to keep F50 load minimal.
func (tc *TelemetryCollector) Collect(ctx context.Context) (*TelemetrySnapshot, error) {
	tc.collectMu.Lock()
	defer tc.collectMu.Unlock()

	if tc.lastSnap != nil && time.Since(tc.lastSnapAt) < 1500*time.Millisecond {
		cp := *tc.lastSnap
		return &cp, nil
	}

	snap := &TelemetrySnapshot{
		Timestamp: time.Now().UnixMilli(),
		Mode:      "SEARCHING",
		Neighbors: make([]NeighborCell, 0),
	}

	snap.Link = tc.collectNetwork()
	if tc.lastLANAt.IsZero() || time.Since(tc.lastLANAt) >= 5*time.Second {
		tc.lastLAN = CollectLAN(ctx, "br-lan")
		tc.lastLANAt = time.Now()
	}
	snap.LAN = tc.lastLAN
	if tc.egress != nil {
		localIP := ""
		if len(snap.Link.IPv4) > 0 {
			localIP = snap.Link.IPv4[0]
		}
		globalV6 := firstGlobalIPv6(snap.Link.IPv6)
		snap.Egress = tc.egress.Snapshot(localIP, snap.Link.Up && (localIP != "" || globalV6 != ""))
		if globalV6 != "" {
			if snap.Egress == nil {
				snap.Egress = &EgressInfo{IPv6: globalV6}
			} else {
				snap.Egress.IPv6 = globalV6
			}
		}
	}
	snap.System = tc.collectSystem()

	if tc.AT == nil {
		snap.Mode = "OFFLINE"
		return snap, nil
	}

	atTimeout := 2500 * time.Millisecond

	// 1. CFUN
	if lines, err := tc.AT.SendAT(ctx, "AT+CFUN?", atTimeout); err == nil {
		for _, l := range lines {
			if rest, ok := strings.CutPrefix(l, "+CFUN:"); ok {
				if v, err := strconv.Atoi(strings.TrimSpace(rest)); err == nil {
					snap.CFUN = v
				}
			}
		}
	}

	// 2. Registration (LTE & 5G NR)
	reg4Stat, reg4TAC, reg4CID := tc.queryReg(ctx, "AT+CEREG?", "+CEREG:", atTimeout)
	reg5Stat, reg5TAC, reg5CID := tc.queryReg(ctx, "AT+C5GREG?", "+C5GREG:", atTimeout)

	isReg := func(st int, tac, cid string) bool {
		if st == 1 || st == 5 || st == 10 {
			return true
		}
		// Issue #471 workaround from mu300-linux: stat 8 with valid hex TAC & CID.
		return st == 8 && isHexToken(tac) && isHexToken(cid)
	}
	snap.Registered = isReg(reg4Stat, reg4TAC, reg4CID) || isReg(reg5Stat, reg5TAC, reg5CID)
	roaming := reg4Stat == 5 || reg5Stat == 5

	// 3. Operator (+COPS?)
	if lines, err := tc.AT.SendAT(ctx, "AT+COPS?", atTimeout); err == nil {
		for _, l := range lines {
			if op := ParseCOPS(l, roaming); op != nil {
				snap.Operator = op
				break
			}
		}
	}

	// 4. Serving cell + neighbors (only when registered, avoiding modem AT timeouts)
	if snap.Registered {
		var lteLine, ltePhyLine, nrLine string
		if lines, err := tc.AT.SendAT(ctx, "AT+SPENGMD=0,6,0", atTimeout); err == nil {
			lteLine = firstDashLine(lines)
		}
		if lines, err := tc.AT.SendAT(ctx, "AT+SPENGMD=0,0,6", atTimeout); err == nil {
			ltePhyLine = firstDashLine(lines)
		}
		if lines, err := tc.AT.SendAT(ctx, "AT+SPENGMD=0,14,1", atTimeout); err == nil {
			nrLine = firstDashLine(lines)
		}

		snap.LTE = ParseSPENGMDLTE(lteLine, ltePhyLine)
		snap.NR = ParseSPENGMDNR(nrLine)

		if snap.LTE != nil && snap.LTE.TAC == "" && reg4TAC != "" {
			snap.LTE.TAC = reg4TAC
		}
		if snap.NR != nil && snap.NR.TAC == "" && reg5TAC != "" {
			snap.NR.TAC = reg5TAC
		}

		// LTE neighbors
		if lines, err := tc.AT.SendAT(ctx, "AT+SPENGMD=0,6,6", atTimeout); err == nil {
			if ln := firstDashLine(lines); ln != "" {
				snap.Neighbors = append(snap.Neighbors, ParseSPENGMDLTENeighbors(ln)...)
			}
		}
		// 5G NR neighbors
		if lines, err := tc.AT.SendAT(ctx, "AT+SPQ5GNCELLEX", atTimeout); err == nil {
			for _, l := range lines {
				if strings.Contains(l, ",") {
					snap.Neighbors = append(snap.Neighbors, ParseSPQ5GNCELLEX(l)...)
					break
				}
			}
		}
	}

	// Fallback CESQ if SPENGMD didn't provide RSRP
	if snap.LTE == nil && snap.NR == nil {
		if lines, err := tc.AT.SendAT(ctx, "AT+CESQ", atTimeout); err == nil {
			for _, l := range lines {
				if rsrp, rsrq, ok := ParseCESQ(l); ok {
					snap.LTE = &ServingCell{
						RAT:  "LTE",
						RSRP: rsrp,
						RSRQ: rsrq,
						TAC:  reg4TAC,
						CellID: reg4CID,
					}
					break
				}
			}
		}
	}

	// Determine radio mode
	switch {
	case snap.CFUN == 0 || snap.CFUN == 4:
		snap.Mode = "AIRPLANE"
	case snap.NR != nil && snap.LTE != nil:
		snap.Mode = "5G NSA"
	case snap.NR != nil:
		snap.Mode = "5G SA"
	case snap.LTE != nil && snap.Registered:
		snap.Mode = "4G LTE"
	case snap.Registered:
		snap.Mode = "CONNECTED"
	default:
		snap.Mode = "SEARCHING"
	}

	snap.Quality = computeSignalQuality(snap.NR, snap.LTE)
	cp := *snap
	tc.lastSnap = &cp
	tc.lastSnapAt = time.Now()
	return snap, nil
}

func (tc *TelemetryCollector) queryReg(ctx context.Context, cmd, prefix string, timeout time.Duration) (stat int, tac, cid string) {
	lines, err := tc.AT.SendAT(ctx, cmd, timeout)
	if err != nil {
		return 0, "", ""
	}
	for _, l := range lines {
		rest, ok := strings.CutPrefix(l, prefix)
		if !ok {
			continue
		}
		parts := strings.Split(strings.ReplaceAll(strings.TrimSpace(rest), `"`, ""), ",")
		if len(parts) >= 2 {
			stat, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
		}
		if len(parts) >= 3 {
			tac = strings.TrimSpace(parts[2])
		}
		if len(parts) >= 4 {
			cid = strings.TrimSpace(parts[3])
		}
		break
	}
	return stat, tac, cid
}

func firstDashLine(lines []string) string {
	for _, l := range lines {
		if !strings.HasPrefix(l, "AT") && strings.Contains(l, "-") {
			return l
		}
	}
	return ""
}

func isHexToken(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

// normalizeSPENGMD splits a Unisoc SPENGMD dash-separated line while preserving negative values ("--11747" -> "-11747").
func normalizeSPENGMD(line string) []string {
	s := strings.ReplaceAll(line, "\r", "")
	s = strings.ReplaceAll(s, ",-", ",+")
	s = strings.ReplaceAll(s, "--", "-+")
	if strings.HasPrefix(s, "-") {
		s = "+" + s[1:]
	}
	parts := strings.Split(s, "-")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func spScalarInt(tok string) (int, bool) {
	if idx := strings.IndexByte(tok, ','); idx >= 0 {
		tok = tok[:idx]
	}
	tok = strings.ReplaceAll(strings.TrimSpace(tok), "+", "-")
	if tok == "" || tok == "NA" || tok == "N/A" {
		return 0, false
	}
	v, err := strconv.Atoi(tok)
	if err != nil {
		return 0, false
	}
	return v, true
}

func spCentiFloat(tok string) *float64 {
	v, ok := spScalarInt(tok)
	if !ok {
		return nil
	}
	f := math.Round(float64(v)/10.0) / 10.0
	return &f
}

func spUnsignedID(tok string) string {
	if idx := strings.IndexByte(tok, ','); idx >= 0 {
		tok = tok[:idx]
	}
	tok = strings.TrimSpace(tok)
	if tok == "" || tok == "NA" || tok == "N/A" {
		return ""
	}
	if strings.HasPrefix(tok, "+") {
		if n, err := strconv.ParseUint(tok[1:], 10, 64); err == nil && n <= 4294967296 {
			return strconv.FormatUint(4294967296-n, 10)
		}
	}
	return tok
}

// ParseSPENGMDLTE parses AT+SPENGMD=0,6,0 (and optional AT+SPENGMD=0,0,6 PHY line).
func ParseSPENGMDLTE(line, phyLine string) *ServingCell {
	if line == "" {
		return nil
	}
	t := normalizeSPENGMD(line)
	get := func(i int) string {
		if i < len(t) {
			return t[i]
		}
		return ""
	}
	band, _ := spScalarInt(get(0))
	earfcn, _ := spScalarInt(get(1))
	pci, _ := spScalarInt(get(2))
	if band == 0 && earfcn == 0 && pci == 0 {
		return nil
	}

	cell := &ServingCell{
		RAT:   "LTE",
		Band:  band,
		ARFCN: earfcn,
		PCI:   pci,
		RSRP:  spCentiFloat(get(3)),
		RSRQ:  spCentiFloat(get(4)),
	}

	// Bandwidth codes: 0=1.4M, 1=3M, 2=5M, 3=10M, 4=15M, 5=20M
	if bwTok := get(7); bwTok != "" {
		var bws []string
		for code := range strings.SplitSeq(bwTok, ",") {
			switch strings.TrimSpace(code) {
			case "0":
				bws = append(bws, "1.4M")
			case "1":
				bws = append(bws, "3M")
			case "2":
				bws = append(bws, "5M")
			case "3":
				bws = append(bws, "10M")
			case "4":
				bws = append(bws, "15M")
			case "5":
				bws = append(bws, "20M")
			}
		}
		cell.BW = strings.Join(bws, "+")
	}

	if enb, ok := spScalarInt(get(11)); ok {
		cell.NodeID = strconv.Itoa(enb)
	}
	if cid, ok := spScalarInt(get(12)); ok {
		cell.CellID = strconv.Itoa(cid)
	}
	if strings.Contains(get(13), "DL_CA") {
		cell.CA = "DL_CA"
	}
	if tac, ok := spScalarInt(get(28)); ok && tac != 0 {
		cell.TAC = fmt.Sprintf("%X", tac)
	} else if tac, ok := spScalarInt(get(29)); ok && tac != 0 {
		cell.TAC = fmt.Sprintf("%X", tac)
	}

	if phyLine != "" {
		u := normalizeSPENGMD(phyLine)
		getU := func(i int) string {
			if i < len(u) {
				return u[i]
			}
			return ""
		}
		if s2, ok := spScalarInt(getU(2)); ok && s2 >= -2000 && s2 <= 4000 {
			v := math.Round(float64(s2)/10.0) / 10.0
			cell.SINR = &v
		}
		cell.ULBLER = spCentiFloat(getU(5))
		cell.DLBLER = spCentiFloat(getU(6))
		if mcs, ok := dominantHistogramIndex(getU(3)); ok {
			cell.ULMCS = &mcs
		}
		if mcs, ok := dominantHistogramIndex(getU(4)); ok {
			cell.DLMCS = &mcs
		}
	}

	return cell
}

func dominantHistogramIndex(csv string) (int, bool) {
	if csv == "" {
		return 0, false
	}
	bestIdx := -1
	bestCount := 0
	total := 0
	idx := 0
	for part := range strings.SplitSeq(csv, ",") {
		v, err := strconv.Atoi(strings.TrimSpace(part))
		if err == nil && v > 0 {
			total += v
			if v > bestCount {
				bestCount = v
				bestIdx = idx
			}
		}
		idx++
	}
	return bestIdx, total > 0 && bestIdx >= 0
}

// ParseSPENGMDNR parses AT+SPENGMD=0,14,1 (5G NR serving cell).
func ParseSPENGMDNR(line string) *ServingCell {
	if line == "" {
		return nil
	}
	t := normalizeSPENGMD(line)
	get := func(i int) string {
		if i < len(t) {
			return t[i]
		}
		return ""
	}
	band, _ := spScalarInt(get(0))
	arfcn, _ := spScalarInt(get(1))
	pci, _ := spScalarInt(get(2))
	if band == 0 && arfcn == 0 && pci == 0 {
		return nil
	}

	cell := &ServingCell{
		RAT:    "NR",
		Band:   band,
		ARFCN:  arfcn,
		PCI:    pci,
		RSRP:   spCentiFloat(get(3)),
		RSRQ:   spCentiFloat(get(4)),
		SINR:   spCentiFloat(get(15)),
		NodeID: spUnsignedID(get(8)),
		CellID: spUnsignedID(get(9)),
		ULBLER: spCentiFloat(get(18)),
		DLBLER: spCentiFloat(get(19)),
	}
	if bw, ok := spScalarInt(get(7)); ok && bw > 0 {
		cell.BW = fmt.Sprintf("%dM", bw)
	}
	if mcs, ok := spScalarInt(get(16)); ok {
		cell.ULMCS = &mcs
	}
	if mcs, ok := spScalarInt(get(17)); ok {
		cell.DLMCS = &mcs
	}
	return cell
}

// ParseSPENGMDLTENeighbors parses AT+SPENGMD=0,6,6 (up to 8 LTE neighbor 12-tuples).
func ParseSPENGMDLTENeighbors(line string) []NeighborCell {
	if line == "" {
		return nil
	}
	t := normalizeSPENGMD(line)
	out := make([]NeighborCell, 0, 8)
	for slot := range 8 {
		base := slot * 12
		if base+3 >= len(t) {
			break
		}
		earfcn, _ := spScalarInt(t[base])
		pci, _ := spScalarInt(t[base+1])
		if earfcn == 0 && pci == 0 {
			continue
		}
		rsrp := spCentiFloat(t[base+2])
		rsrq := spCentiFloat(t[base+3])
		if rsrp == nil || rsrq == nil {
			continue
		}
		out = append(out, NeighborCell{
			RAT:   "lte",
			Band:  lteBandFromEARFCN(earfcn),
			ARFCN: earfcn,
			PCI:   pci,
			RSRP:  *rsrp,
			RSRQ:  *rsrq,
		})
	}
	return out
}

// ParseSPQ5GNCELLEX parses AT+SPQ5GNCELLEX (5G NR neighbor CSV).
func ParseSPQ5GNCELLEX(line string) []NeighborCell {
	line = strings.TrimPrefix(strings.TrimSpace(line), "+SPQ5GNCELLEX:")
	fields := strings.Split(strings.TrimSpace(line), ",")
	if len(fields) < 9 {
		return nil
	}
	cnt, err := strconv.Atoi(strings.TrimSpace(fields[8]))
	if err != nil || cnt <= 0 {
		return nil
	}
	out := make([]NeighborCell, 0, min(cnt, 8))
	for i := range min(cnt, 8) {
		b := 9 + i*8
		if b+4 >= len(fields) {
			break
		}
		arfcn, _ := strconv.Atoi(strings.TrimSpace(fields[b]))
		pci, _ := strconv.Atoi(strings.TrimSpace(fields[b+1]))
		if arfcn == 0 && pci == 0 {
			continue
		}
		rsrpRaw, _ := strconv.Atoi(strings.TrimSpace(fields[b+2]))
		rsrqRaw, _ := strconv.Atoi(strings.TrimSpace(fields[b+3]))
		sinrRaw, _ := strconv.Atoi(strings.TrimSpace(fields[b+4]))
		sinr := math.Round(float64(sinrRaw)/10.0) / 10.0
		out = append(out, NeighborCell{
			RAT:   "nr",
			Band:  nrBandFromARFCN(arfcn),
			ARFCN: arfcn,
			PCI:   pci,
			RSRP:  math.Round(float64(rsrpRaw)/10.0) / 10.0,
			RSRQ:  math.Round(float64(rsrqRaw)/10.0) / 10.0,
			SINR:  &sinr,
		})
	}
	return out
}

// ParseCESQ parses "+CESQ: rxlev,ber,rscp,ecno,rsrq,rsrp".
func ParseCESQ(line string) (rsrp, rsrq *float64, ok bool) {
	rest, found := strings.CutPrefix(strings.TrimSpace(line), "+CESQ:")
	if !found {
		return nil, nil, false
	}
	parts := strings.Split(strings.TrimSpace(rest), ",")
	if len(parts) < 6 {
		return nil, nil, false
	}
	if v, err := strconv.Atoi(strings.TrimSpace(parts[5])); err == nil && v != 255 {
		f := float64(v - 140)
		rsrp = &f
	}
	if v, err := strconv.Atoi(strings.TrimSpace(parts[4])); err == nil && v != 255 {
		f := math.Round((-19.5+float64(v)*0.5)*10) / 10
		rsrq = &f
	}
	return rsrp, rsrq, rsrp != nil || rsrq != nil
}

// ParseCOPS parses "+COPS: <mode>,<format>,\"<oper>\",<act>".
func ParseCOPS(line string, roaming bool) *OperatorInfo {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "+COPS:")
	if !ok {
		return nil
	}
	firstQuote := strings.IndexByte(rest, '"')
	if firstQuote < 0 {
		return nil
	}
	secondQuote := strings.IndexByte(rest[firstQuote+1:], '"')
	if secondQuote < 0 {
		return nil
	}
	prefixParts := strings.Split(strings.TrimSpace(rest[:firstQuote]), ",")
	format := 0
	if len(prefixParts) >= 2 {
		format, _ = strconv.Atoi(strings.TrimSpace(prefixParts[1]))
	}
	operText := rest[firstQuote+1 : firstQuote+1+secondQuote]
	tail := strings.TrimLeft(rest[firstQuote+1+secondQuote+1:], ", ")
	act, _ := strconv.Atoi(strings.TrimSpace(tail))

	op := &OperatorInfo{
		Act:     act,
		ActName: actToString(act),
		Roaming: roaming,
	}
	if format == 2 {
		op.PLMN = operText
		op.Name = lookupPLMNName(operText)
	} else {
		op.Name = decodePossibleUCS2(operText)
	}
	return op
}

// ScanOperators runs AT+COPS=? (full 4G/5G band scan, typically 50-70s on Unisoc F50)
// using mu300-atd's maximum 99s timeout and returns available PLMNs.
func ScanOperators(ctx context.Context, at ATCommander) ([]NetworkOperatorOption, error) {
	lines, err := at.SendAT(ctx, "AT+COPS=?", 99*time.Second)
	if err != nil {
		return nil, err
	}
	var out []NetworkOperatorOption
	for _, l := range lines {
		rest, ok := strings.CutPrefix(l, "+COPS:")
		if !ok {
			continue
		}
		// Entries look like (stat,"long","short","plmn",act),(...)
		for len(rest) > 0 {
			open := strings.IndexByte(rest, '(')
			if open < 0 {
				break
			}
			closeIdx := strings.IndexByte(rest[open+1:], ')')
			if closeIdx < 0 {
				break
			}
			chunk := rest[open+1 : open+1+closeIdx]
			rest = rest[open+1+closeIdx+1:]

			parts := strings.Split(chunk, ",")
			if len(parts) < 4 {
				continue
			}
			stat, err := strconv.Atoi(strings.TrimSpace(parts[0]))
			if err != nil {
				continue
			}
			longName := decodePossibleUCS2(strings.Trim(strings.TrimSpace(parts[1]), `"`))
			shortName := decodePossibleUCS2(strings.Trim(strings.TrimSpace(parts[2]), `"`))
			plmn := strings.Trim(strings.TrimSpace(parts[3]), `"`)
			if plmn == "" {
				continue
			}
			if longName == "" {
				longName = lookupPLMNName(plmn)
			}
			act := 7
			if len(parts) >= 5 {
				if v, err := strconv.Atoi(strings.TrimSpace(parts[4])); err == nil {
					act = v
				}
			}
			out = append(out, NetworkOperatorOption{
				Status:     stat,
				StatusName: copsStatusName(stat),
				LongName:   longName,
				ShortName:  shortName,
				PLMN:       plmn,
				Act:        act,
				ActName:    actToString(act),
			})
		}
	}
	return out, nil
}

// SelectOperator switches to manual PLMN selection (plmn != "") or automatic (plmn == "").
func SelectOperator(ctx context.Context, at ATCommander, plmn string, act int) error {
	if strings.TrimSpace(plmn) == "" {
		_, err := at.SendAT(ctx, "AT+COPS=0", 35*time.Second)
		return err
	}
	cmd := fmt.Sprintf(`AT+COPS=1,2,"%s"`, strings.TrimSpace(plmn))
	if act > 0 {
		cmd = fmt.Sprintf(`AT+COPS=1,2,"%s",%d`, strings.TrimSpace(plmn), act)
	}
	_, err := at.SendAT(ctx, cmd, 35*time.Second)
	return err
}

func copsStatusName(s int) string {
	switch s {
	case 1:
		return "available"
	case 2:
		return "current"
	case 3:
		return "forbidden"
	default:
		return "unknown"
	}
}

func actToString(act int) string {
	switch act {
	case 0, 1, 3:
		return "2G GSM"
	case 2, 4, 5, 6:
		return "3G UMTS"
	case 7:
		return "4G LTE"
	case 11, 12:
		return "5G NR"
	case 13:
		return "5G EN-DC"
	default:
		return "LTE/NR"
	}
}

func lookupPLMNName(plmn string) string {
	known := map[string]string{
		"46000": "China Mobile (中国移动)",
		"46002": "China Mobile (中国移动)",
		"46004": "China Mobile (中国移动)",
		"46007": "China Mobile (中国移动)",
		"46008": "China Mobile (中国移动)",
		"46001": "China Unicom (中国联通)",
		"46006": "China Unicom (中国联通)",
		"46009": "China Unicom (中国联通)",
		"46003": "China Telecom (中国电信)",
		"46005": "China Telecom (中国电信)",
		"46011": "China Telecom (中国电信)",
		"46015": "China Broadnet (中国广电)",
	}
	if name, ok := known[plmn]; ok {
		return name
	}
	return "PLMN " + plmn
}

// decodePossibleUCS2 decodes UCS2-BE hex strings (e.g. "4E2D56FD8054901A" -> "中国联通")
// matching the heuristic in mu300-linux's cell script.
func decodePossibleUCS2(s string) string {
	if len(s) < 8 || len(s)%4 != 0 {
		return s
	}
	allDigits := true
	for _, r := range s {
		if r < '0' || r > '9' {
			allDigits = false
		}
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return s
		}
	}
	if allDigits {
		return s
	}
	raw, err := hex.DecodeString(s)
	if err != nil {
		return s
	}
	u16 := make([]uint16, len(raw)/2)
	for i := range u16 {
		v := uint16(raw[i*2])<<8 | uint16(raw[i*2+1])
		if v < 32 || (v >= 127 && v < 160) {
			return s
		}
		u16[i] = v
	}
	return string(utf16.Decode(u16))
}

func computeSignalQuality(nr, lte *ServingCell) int {
	primary := nr
	if primary == nil {
		primary = lte
	}
	if primary == nil || primary.RSRP == nil {
		return 0
	}
	// Map RSRP -120 dBm (0%) to -75 dBm (100%).
	pct := ((*primary.RSRP + 120.0) / 45.0) * 100.0
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return int(math.Round(pct))
}

func (tc *TelemetryCollector) collectNetwork() ThroughputStats {
	stats := ThroughputStats{Interface: tc.NetIface}

	if iface, err := net.InterfaceByName(tc.NetIface); err == nil {
		stats.Up = iface.Flags&net.FlagUp != 0
		if addrs, err := iface.Addrs(); err == nil {
			for _, a := range addrs {
				ipNet, ok := a.(*net.IPNet)
				if !ok {
					continue
				}
				if ip4 := ipNet.IP.To4(); ip4 != nil {
					stats.IPv4 = append(stats.IPv4, ip4.String())
				} else if !ipNet.IP.IsLinkLocalUnicast() {
					stats.IPv6 = append(stats.IPv6, ipNet.IP.String())
				}
			}
		}
	}

	rxPath := filepath.Join("/sys/class/net", tc.NetIface, "statistics/rx_bytes")
	txPath := filepath.Join("/sys/class/net", tc.NetIface, "statistics/tx_bytes")
	rxBytes := readUint64File(rxPath)
	txBytes := readUint64File(txPath)
	stats.RXBytes = rxBytes
	stats.TXBytes = txBytes

	now := time.Now()
	tc.mu.Lock()
	if !tc.lastSample.IsZero() {
		dt := now.Sub(tc.lastSample).Seconds()
		if dt > 0.1 {
			if rxBytes >= tc.lastRX {
				stats.RXBps = float64(rxBytes-tc.lastRX) / dt
			}
			if txBytes >= tc.lastTX {
				stats.TXBps = float64(txBytes-tc.lastTX) / dt
			}
		}
	}
	tc.lastSample = now
	tc.lastRX = rxBytes
	tc.lastTX = txBytes
	tc.mu.Unlock()

	return stats
}

func (tc *TelemetryCollector) collectSystem() SystemStats {
	var sys SystemStats

	// /proc/uptime
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(b))
		if len(fields) > 0 {
			if f, err := strconv.ParseFloat(fields[0], 64); err == nil {
				sys.UptimeSeconds = uint64(f)
			}
		}
	}

	// /proc/meminfo
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		for line := range strings.SplitSeq(string(b), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			switch fields[0] {
			case "MemTotal:":
				sys.MemTotalKB, _ = strconv.ParseUint(fields[1], 10, 64)
			case "MemAvailable:":
				sys.MemAvailKB, _ = strconv.ParseUint(fields[1], 10, 64)
			}
		}
	}

	// /proc/stat CPU utilization delta
	if cur, ok := readCPUTimes(); ok {
		tc.mu.Lock()
		prev := tc.lastCPU
		tc.lastCPU = cur
		tc.mu.Unlock()
		if prev.total > 0 && cur.total > prev.total {
			dt := float64(cur.total - prev.total)
			di := float64(cur.idle - prev.idle)
			sys.CPUPercent = math.Round(((dt-di)/dt)*1000) / 10
		}
	}

	// Linux thermal zones
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	for _, z := range zones {
		typeB, err1 := os.ReadFile(filepath.Join(z, "type"))
		tempB, err2 := os.ReadFile(filepath.Join(z, "temp"))
		if err1 != nil || err2 != nil {
			continue
		}
		name := strings.TrimSpace(string(typeB))
		milliC, err := strconv.ParseFloat(strings.TrimSpace(string(tempB)), 64)
		if err != nil {
			continue
		}
		switch {
		case strings.Contains(name, "soc"), strings.Contains(name, "apcpu0"),
			strings.Contains(name, "nr0"), strings.Contains(name, "board"):
			sys.Thermals = append(sys.Thermals, ThermalReading{
				Zone:  name,
				TempC: math.Round(milliC/100.0) / 10.0,
			})
		}
	}

	return sys
}

func readCPUTimes() (cpuTimes, bool) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuTimes{}, false
	}
	firstLine, _, _ := strings.Cut(string(b), "\n")
	fields := strings.Fields(firstLine)
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuTimes{}, false
	}
	var total, idle uint64
	for i, f := range fields[1:] {
		v, _ := strconv.ParseUint(f, 10, 64)
		total += v
		if i == 3 || i == 4 { // idle + iowait
			idle += v
		}
	}
	return cpuTimes{total: total, idle: idle}, true
}

func readUint64File(path string) uint64 {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	v, _ := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	return v
}

func firstGlobalIPv6(addrs []string) string {
	for _, s := range addrs {
		ip := net.ParseIP(s)
		if ip == nil || ip.To4() != nil {
			continue
		}
		// Global unicast 2000::/3 (exclude ULA fc00::/7 and link-local fe80::/10).
		if ip[0]&0xe0 == 0x20 {
			return ip.String()
		}
	}
	return ""
}

func lteBandFromEARFCN(earfcn int) int {
	type bandRange struct{ band, lo, hi int }
	ranges := []bandRange{
		{1, 0, 599}, {2, 600, 1199}, {3, 1200, 1949}, {4, 1950, 2399}, {5, 2400, 2649},
		{7, 2750, 3449}, {8, 3450, 3799}, {20, 6150, 6449}, {28, 9210, 9659},
		{38, 37750, 38249}, {39, 38250, 38649}, {40, 38650, 39649}, {41, 39650, 41589},
	}
	for _, r := range ranges {
		if earfcn >= r.lo && earfcn <= r.hi {
			return r.band
		}
	}
	return 0
}

func nrBandFromARFCN(arfcn int) int {
	type bandRange struct{ band, lo, hi int }
	ranges := []bandRange{
		{1, 422000, 434000}, {3, 361000, 376000}, {5, 173800, 178800}, {8, 185000, 192000},
		{28, 151600, 160600}, {40, 460000, 480000}, {41, 499200, 537999},
		{78, 620000, 653333}, {77, 620000, 680000}, {79, 693334, 733333},
	}
	for _, r := range ranges {
		if arfcn >= r.lo && arfcn <= r.hi {
			return r.band
		}
	}
	return 0
}
