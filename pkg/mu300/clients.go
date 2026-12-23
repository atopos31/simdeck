package mu300

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ConnectedClient describes a LAN device currently attached to the F50 via USB or Wi-Fi.
type ConnectedClient struct {
	Hostname   string `json:"hostname"`
	IP         string `json:"ip"`
	MAC        string `json:"mac"`
	Connection string `json:"connection"` // "usb", "wifi", or "lan"
	Interface  string `json:"interface,omitempty"`
	State      string `json:"state,omitempty"` // "REACHABLE", "STALE", "ACTIVE", etc.
	DeviceType string `json:"deviceType"`      // "phone", "laptop", "tablet", "device"
	SignalDBm  *int   `json:"signalDbm,omitempty"`
	Active     bool   `json:"active"`
}

// LANInfo holds F50's local bridge IP, Wi-Fi AP metadata, and connected clients.
type LANInfo struct {
	Bridge    string            `json:"bridge"`
	IP        string            `json:"ip"`
	SSID      string            `json:"ssid,omitempty"`
	Channel   int               `json:"channel,omitempty"`
	Clients   []ConnectedClient `json:"clients"`
}

// CollectLAN inspects br-lan, DHCP leases, neighbor table, bridge FDB, and Wi-Fi stations.
func CollectLAN(ctx context.Context, bridge string) LANInfo {
	if bridge == "" {
		bridge = "br-lan"
	}
	info := LANInfo{
		Bridge:  bridge,
		Clients: make([]ConnectedClient, 0),
	}

	// 1. Bridge LAN IPv4 (e.g. 192.168.77.1)
	if iface, err := net.InterfaceByName(bridge); err == nil {
		if addrs, err := iface.Addrs(); err == nil {
			for _, a := range addrs {
				if ipNet, ok := a.(*net.IPNet); ok {
					if ip4 := ipNet.IP.To4(); ip4 != nil {
						info.IP = ip4.String()
						break
					}
				}
			}
		}
	}

	// 2. Map bridge port_no -> interface name (e.g. 1 -> "usb0", 2 -> "wlan0")
	portIfaces := readBridgePortMap(bridge)

	// 3. Bridge MAC learning table -> MAC -> (iface, ageingSec)
	macPort := readBridgeMacs(ctx, bridge, portIfaces)

	// 4. Wi-Fi AP info + associated stations (iw dev / station dump)
	apIface, ssid, ch := readWiFiAPInfo(ctx)
	info.SSID = ssid
	info.Channel = ch
	wifiStations := map[string]*int{}
	if apIface != "" {
		wifiStations = readWiFiStations(ctx, apIface)
	}

	// 5. DHCP leases (/tmp/dhcp.leases)
	leases := readDHCPLeases("/tmp/dhcp.leases")

	// 6. Neighbor table (ip neigh show dev br-lan, fallback /proc/net/arp)
	neighs := readNeighbors(ctx, bridge)

	// Merge by MAC address
	byMAC := map[string]*ConnectedClient{}
	ensure := func(mac string) *ConnectedClient {
		mac = strings.ToLower(strings.TrimSpace(mac))
		if c, ok := byMAC[mac]; ok {
			return c
		}
		c := &ConnectedClient{
			MAC:        mac,
			Connection: "lan",
			DeviceType: "device",
		}
		byMAC[mac] = c
		return c
	}

	for _, l := range leases {
		c := ensure(l.MAC)
		if l.IP != "" {
			c.IP = l.IP
		}
		if l.Hostname != "" && l.Hostname != "*" {
			c.Hostname = l.Hostname
		}
	}

	for _, n := range neighs {
		if n.MAC == "" || n.State == "FAILED" {
			continue
		}
		c := ensure(n.MAC)
		if c.IP == "" && n.IP != "" {
			c.IP = n.IP
		}
		c.State = n.State
		if n.State == "REACHABLE" || n.State == "DELAY" || n.State == "PROBE" {
			c.Active = true
		}
	}

	for mac, sig := range wifiStations {
		c := ensure(mac)
		c.Connection = "wifi"
		c.Interface = apIface
		c.SignalDBm = sig
		c.Active = true
		if c.State == "" {
			c.State = "ASSOCIATED"
		}
	}

	for mac, entry := range macPort {
		c, exists := byMAC[mac]
		if !exists {
			continue
		}
		if c.Interface == "" {
			c.Interface = entry.iface
		}
		if strings.HasPrefix(entry.iface, "usb") || strings.HasPrefix(entry.iface, "rndis") || strings.HasPrefix(entry.iface, "ncm") {
			c.Connection = "usb"
		} else if strings.HasPrefix(entry.iface, "wlan") || strings.HasPrefix(entry.iface, "ap") || strings.HasPrefix(entry.iface, "phy") {
			c.Connection = "wifi"
		}
		if entry.ageingSec < 300 {
			c.Active = true
		}
	}

	for _, c := range byMAC {
		// Skip entries that have neither IP nor active Wi-Fi/bridge presence.
		if c.IP == "" && !c.Active {
			continue
		}
		if c.Hostname == "" {
			if c.Connection == "usb" {
				c.Hostname = "USB Host"
			} else if c.IP != "" {
				c.Hostname = c.IP
			} else {
				c.Hostname = c.MAC
			}
		}
		c.DeviceType = inferDeviceType(c.Hostname, c.Connection)
		info.Clients = append(info.Clients, *c)
	}

	// Deterministic order: USB first, then Wi-Fi, then by IP/Hostname.
	slices.SortFunc(info.Clients, func(a, b ConnectedClient) int {
		rank := func(conn string) int {
			switch conn {
			case "usb":
				return 0
			case "wifi":
				return 1
			default:
				return 2
			}
		}
		if ra, rb := rank(a.Connection), rank(b.Connection); ra != rb {
			return ra - rb
		}
		return strings.Compare(a.IP, b.IP)
	})

	return info
}

type dhcpLease struct {
	MAC      string
	IP       string
	Hostname string
}

// ParseDHCPLeases parses dnsmasq /tmp/dhcp.leases lines: "<exp> <mac> <ip> <host> <cid>".
func ParseDHCPLeases(content string) []dhcpLease {
	var out []dhcpLease
	for line := range strings.SplitSeq(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		out = append(out, dhcpLease{
			MAC:      strings.ToLower(fields[1]),
			IP:       fields[2],
			Hostname: fields[3],
		})
	}
	return out
}

func readDHCPLeases(path string) []dhcpLease {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return ParseDHCPLeases(string(b))
}

type neighEntry struct {
	IP    string
	MAC   string
	State string
}

// ParseIPNeigh parses `ip neigh show dev br-lan` IPv4 lines.
func ParseIPNeigh(content string) []neighEntry {
	var out []neighEntry
	for line := range strings.SplitSeq(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		ip := fields[0]
		if strings.Contains(ip, ":") { // skip IPv6 link-local duplicates
			continue
		}
		var mac, state string
		for i := 1; i < len(fields); i++ {
			if fields[i] == "lladdr" && i+1 < len(fields) {
				mac = strings.ToLower(fields[i+1])
				i++
			}
		}
		state = fields[len(fields)-1]
		if mac != "" {
			out = append(out, neighEntry{IP: ip, MAC: mac, State: state})
		}
	}
	return out
}

func readNeighbors(ctx context.Context, bridge string) []neighEntry {
	cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(cmdCtx, "ip", "-4", "neigh", "show", "dev", bridge).Output(); err == nil {
		return ParseIPNeigh(string(out))
	}
	return nil
}

func readBridgePortMap(bridge string) map[int]string {
	m := map[int]string{}
	entries, err := os.ReadDir(filepath.Join("/sys/class/net", bridge, "brif"))
	if err != nil {
		return m
	}
	for _, e := range entries {
		portBytes, err := os.ReadFile(filepath.Join("/sys/class/net", bridge, "brif", e.Name(), "port_no"))
		if err != nil {
			continue
		}
		s := strings.TrimSpace(string(portBytes))
		v, err := strconv.ParseInt(s, 0, 32)
		if err == nil {
			m[int(v)] = e.Name()
		}
	}
	return m
}

type bridgeMacEntry struct {
	iface     string
	ageingSec float64
}

// ParseBrctlShowmacs parses `brctl showmacs <bridge>` lines.
func ParseBrctlShowmacs(content string, portIfaces map[int]string) map[string]bridgeMacEntry {
	out := map[string]bridgeMacEntry{}
	for line := range strings.SplitSeq(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[0] == "port" {
			continue
		}
		if fields[2] == "yes" { // local bridge MAC
			continue
		}
		portNo, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		age, _ := strconv.ParseFloat(fields[3], 64)
		mac := strings.ToLower(fields[1])
		out[mac] = bridgeMacEntry{
			iface:     portIfaces[portNo],
			ageingSec: age,
		}
	}
	return out
}

func readBridgeMacs(ctx context.Context, bridge string, portIfaces map[int]string) map[string]bridgeMacEntry {
	cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(cmdCtx, "brctl", "showmacs", bridge).Output(); err == nil {
		return ParseBrctlShowmacs(string(out), portIfaces)
	}
	return nil
}

var wifiAPCache struct {
	mu      sync.Mutex
	checked time.Time
	iface   string
	ssid    string
	channel int
}

// discoverWirelessIfaces lists wireless netdevs from sysfs without invoking `iw dev`,
// because OpenWrt's `iw dev` calls if_nametoindex("dev") which triggers kernel
// `modprobe -q -- netdev-dev` storms on Linux 5.4.
func discoverWirelessIfaces() []string {
	matches, err := filepath.Glob("/sys/class/net/*/wireless")
	if err != nil || len(matches) == 0 {
		return nil
	}
	ifaces := make([]string, 0, len(matches))
	for _, m := range matches {
		if name := filepath.Base(filepath.Dir(m)); name != "" {
			ifaces = append(ifaces, name)
		}
	}
	slices.Sort(ifaces)
	return ifaces
}

func readWiFiAPInfo(ctx context.Context) (iface, ssid string, channel int) {
	wifiAPCache.mu.Lock()
	if !wifiAPCache.checked.IsZero() && time.Since(wifiAPCache.checked) < 30*time.Second {
		iface, ssid, channel = wifiAPCache.iface, wifiAPCache.ssid, wifiAPCache.channel
		wifiAPCache.mu.Unlock()
		return iface, ssid, channel
	}
	wifiAPCache.mu.Unlock()

	for _, name := range discoverWirelessIfaces() {
		cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		out, err := exec.CommandContext(cmdCtx, "iw", name, "info").Output()
		cancel()
		if err != nil {
			continue
		}
		var curSSID string
		var curCh int
		var isAP bool
		for line := range strings.SplitSeq(string(out), "\n") {
			t := strings.TrimSpace(line)
			if rest, ok := strings.CutPrefix(t, "ssid "); ok {
				curSSID = strings.TrimSpace(rest)
			} else if t == "type AP" {
				isAP = true
			} else if rest, ok := strings.CutPrefix(t, "channel "); ok {
				fields := strings.Fields(rest)
				if len(fields) > 0 {
					curCh, _ = strconv.Atoi(fields[0])
				}
			}
		}
		if isAP {
			iface, ssid, channel = name, curSSID, curCh
			break
		}
	}

	wifiAPCache.mu.Lock()
	wifiAPCache.checked = time.Now()
	wifiAPCache.iface = iface
	wifiAPCache.ssid = ssid
	wifiAPCache.channel = channel
	wifiAPCache.mu.Unlock()
	return iface, ssid, channel
}

// ParseIWStationDump parses `iw dev <iface> station dump` into MAC -> optional signal dBm.
func ParseIWStationDump(content string) map[string]*int {
	out := map[string]*int{}
	var curMAC string
	for line := range strings.SplitSeq(content, "\n") {
		t := strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(t, "Station "); ok {
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				curMAC = strings.ToLower(fields[0])
				out[curMAC] = nil
			}
			continue
		}
		if curMAC != "" {
			if rest, ok := strings.CutPrefix(t, "signal:"); ok {
				fields := strings.Fields(rest)
				if len(fields) > 0 {
					if v, err := strconv.Atoi(fields[0]); err == nil {
						out[curMAC] = &v
					}
				}
			}
		}
	}
	return out
}

func readWiFiStations(ctx context.Context, iface string) map[string]*int {
	cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// Pass interface directly (`iw <iface> station dump`) to avoid `iw dev` triggering modprobe netdev-dev.
	out, err := exec.CommandContext(cmdCtx, "iw", iface, "station", "dump").Output()
	if err != nil {
		return nil
	}
	return ParseIWStationDump(string(out))
}

func inferDeviceType(hostname, conn string) string {
	h := strings.ToLower(hostname)
	switch {
	case strings.Contains(h, "iphone"), strings.Contains(h, "android"),
		strings.Contains(h, "pixel"), strings.Contains(h, "xiaomi"),
		strings.Contains(h, "huawei"), strings.Contains(h, "oppo"),
		strings.Contains(h, "vivo"), strings.Contains(h, "oneplus"),
		strings.Contains(h, "redmi"), strings.Contains(h, "samsung"),
		strings.Contains(h, "phone"):
		return "phone"
	case strings.Contains(h, "ipad"), strings.Contains(h, "tablet"), strings.Contains(h, "pad"):
		return "tablet"
	case conn == "usb", strings.Contains(h, "mac"), strings.Contains(h, "book"),
		strings.Contains(h, "desktop"), strings.Contains(h, "laptop"),
		strings.Contains(h, "win"), strings.Contains(h, "pc"),
		strings.Contains(h, "usb-host"), strings.Contains(h, "thinkpad"):
		return "laptop"
	default:
		return "device"
	}
}
