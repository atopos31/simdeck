package mu300

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// EgressInfo describes the F50's real-time public outbound IPv4/IPv6 and GeoIP metadata.
type EgressInfo struct {
	IP          string `json:"ip"`
	IPv6        string `json:"ipv6,omitempty"`
	Country     string `json:"country,omitempty"` // ISO 3166-1 alpha-2, e.g. "GB", "SG"
	CountryName string `json:"countryName,omitempty"`
	City        string `json:"city,omitempty"`
	Org         string `json:"org,omitempty"`
	UpdatedAt   int64  `json:"updatedAt"`
}

type egressTracker struct {
	mu          sync.Mutex
	cached      *EgressInfo
	lastLocalIP string
	lastAttempt time.Time
	lastSuccess time.Time
	fetching    bool
	generation  uint64 // incremented on Invalidate/IP change so stale in-flight replies are dropped
	transport   *http.Transport
	client      *http.Client
}

func newEgressTracker() *egressTracker {
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DisableKeepAlives = true // never reuse sockets across SIM/WAN IP switches
	tr.ResponseHeaderTimeout = 3 * time.Second
	// Prefer IPv4 when querying GeoIP so Egress.IP stays a clean IPv4 address on dual-stack SIMs
	// (while native global IPv6 is attached directly from sipa_eth0 without NAT).
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if conn, err := dialer.DialContext(ctx, "tcp4", addr); err == nil {
			return conn, nil
		}
		return dialer.DialContext(ctx, network, addr)
	}
	return &egressTracker{
		transport: tr,
		client: &http.Client{
			Timeout:   3500 * time.Millisecond,
			Transport: tr,
		},
	}
}

// Invalidate immediately drops cached egress IP, closes idle sockets, and
// bumps generation so any in-flight lookup from the old SIM is discarded.
func (e *egressTracker) Invalidate() {
	e.mu.Lock()
	e.cached = nil
	e.lastLocalIP = ""
	e.lastAttempt = time.Time{}
	e.lastSuccess = time.Time{}
	e.generation++
	e.fetching = false
	e.mu.Unlock()
	if e.transport != nil {
		e.transport.CloseIdleConnections()
	}
}

// Snapshot returns the latest cached EgressInfo and asynchronously refreshes
// whenever the local WAN IP changes, cache is empty (2s fast retry), or
// periodic TTL expires (45s).
func (e *egressTracker) Snapshot(localIP string, wanUp bool) *EgressInfo {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !wanUp {
		if e.cached != nil || e.lastLocalIP != "" {
			e.cached = nil
			e.lastLocalIP = ""
			e.generation++
			e.fetching = false
			if e.transport != nil {
				e.transport.CloseIdleConnections()
			}
		}
		return nil
	}

	ipChanged := localIP != "" && localIP != e.lastLocalIP
	if ipChanged {
		e.lastLocalIP = localIP
		e.cached = nil
		e.generation++
		e.fetching = false
		if e.transport != nil {
			e.transport.CloseIdleConnections()
		}
	}

	now := time.Now()
	needFetch := false
	if !e.fetching {
		switch {
		case ipChanged:
			needFetch = true
		case e.cached == nil && now.Sub(e.lastAttempt) >= 2*time.Second:
			// Fast 2s retry right after eSIM switch / WAN redial until new IP locks in.
			needFetch = true
		case e.cached != nil && now.Sub(e.lastSuccess) >= 45*time.Second && now.Sub(e.lastAttempt) >= 5*time.Second:
			needFetch = true
		}
	}

	if needFetch {
		e.fetching = true
		e.lastAttempt = now
		gen := e.generation
		go e.refresh(gen)
	}

	if e.cached == nil {
		return nil
	}
	cp := *e.cached
	return &cp
}

func (e *egressTracker) refresh(gen uint64) {
	ctx, cancel := context.WithTimeout(context.Background(), 3500*time.Millisecond)
	defer cancel()

	info := e.fetchEgressFastest(ctx)

	e.mu.Lock()
	defer e.mu.Unlock()
	// Ignore result if another card switch or invalidation happened while in flight.
	if gen != e.generation {
		return
	}
	e.fetching = false
	if info != nil && info.IP != "" {
		info.UpdatedAt = time.Now().UnixMilli()
		e.cached = info
		e.lastSuccess = time.Now()
	}
}

// fetchEgressFastest races all GeoIP providers concurrently and returns the first
// valid response (cancelling slower providers immediately), giving sub-second updates
// regardless of which country the active eSIM exits from.
func (e *egressTracker) fetchEgressFastest(ctx context.Context) *EgressInfo {
	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	providers := []func(context.Context) *EgressInfo{
		e.queryIPInfo,
		e.queryIPSB,
		e.queryIPAPI,
	}

	resCh := make(chan *EgressInfo, len(providers))
	for _, fn := range providers {
		go func(probe func(context.Context) *EgressInfo) {
			resCh <- probe(raceCtx)
		}(fn)
	}

	for range len(providers) {
		select {
		case <-ctx.Done():
			return nil
		case info := <-resCh:
			if info != nil && info.IP != "" {
				cancel()
				return info
			}
		}
	}
	return nil
}

func (e *egressTracker) getJSON(ctx context.Context, url string, dst any) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "SimDeck/0.1")
	req.Header.Set("Accept", "application/json")
	resp, err := e.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	return json.NewDecoder(resp.Body).Decode(dst) == nil
}

func (e *egressTracker) queryIPInfo(ctx context.Context) *EgressInfo {
	var r struct {
		IP      string `json:"ip"`
		Country string `json:"country"`
		City    string `json:"city"`
		Org     string `json:"org"`
	}
	if !e.getJSON(ctx, "https://ipinfo.io/json", &r) || strings.TrimSpace(r.IP) == "" {
		return nil
	}
	return &EgressInfo{
		IP:      strings.TrimSpace(r.IP),
		Country: strings.ToUpper(strings.TrimSpace(r.Country)),
		City:    strings.TrimSpace(r.City),
		Org:     strings.TrimSpace(r.Org),
	}
}

func (e *egressTracker) queryIPSB(ctx context.Context) *EgressInfo {
	var r struct {
		IP          string `json:"ip"`
		CountryCode string `json:"country_code"`
		Country     string `json:"country"`
		City        string `json:"city"`
		Org         string `json:"organization"`
	}
	if !e.getJSON(ctx, "https://api.ip.sb/geoip", &r) || strings.TrimSpace(r.IP) == "" {
		return nil
	}
	return &EgressInfo{
		IP:          strings.TrimSpace(r.IP),
		Country:     strings.ToUpper(strings.TrimSpace(r.CountryCode)),
		CountryName: strings.TrimSpace(r.Country),
		City:        strings.TrimSpace(r.City),
		Org:         strings.TrimSpace(r.Org),
	}
}

func (e *egressTracker) queryIPAPI(ctx context.Context) *EgressInfo {
	var r struct {
		Status      string `json:"status"`
		Query       string `json:"query"`
		CountryCode string `json:"countryCode"`
		Country     string `json:"country"`
		City        string `json:"city"`
		ISP         string `json:"isp"`
	}
	if !e.getJSON(ctx, "http://ip-api.com/json/?fields=status,country,countryCode,city,isp,query", &r) || r.Status != "success" || strings.TrimSpace(r.Query) == "" {
		return nil
	}
	return &EgressInfo{
		IP:          strings.TrimSpace(r.Query),
		Country:     strings.ToUpper(strings.TrimSpace(r.CountryCode)),
		CountryName: strings.TrimSpace(r.Country),
		City:        strings.TrimSpace(r.City),
		Org:         strings.TrimSpace(r.ISP),
	}
}
