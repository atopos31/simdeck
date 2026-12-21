package mu300

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/atopos31/simdeck/pkg/euicc"
)

const (
	// DefaultSMSPoolDir is mu300-smsd's persistent SMS pool directory on OpenWrt.
	DefaultSMSPoolDir = "/etc/mu300/sms-pool"
	// DefaultSMSMetaPath stores SimDeck's per-message SIM/eSIM card attribution metadata.
	DefaultSMSMetaPath = "/etc/simdeck/sms-meta.json"
	// DefaultSMSStorageNotePath is written by mu300-sms sync in tmpfs.
	DefaultSMSStorageNotePath = "/run/mu300-sms-storage"
)

// SMSCardMeta describes a known SIM / eSIM profile for SMS attribution and phone number caching.
type SMSCardMeta struct {
	ICCID        string `json:"iccid"`
	Nickname     string `json:"nickname,omitempty"`
	Provider     string `json:"provider,omitempty"`
	ProfileName  string `json:"profileName,omitempty"`
	Label        string `json:"label"`
	MSISDN       string `json:"msisdn,omitempty"`
	MSISDNSource string `json:"msisdnSource,omitempty"` // "sim" or "manual"
	UpdatedAt    int64  `json:"updatedAt,omitempty"`
}

// SMSMessage represents a decoded SMS from mu300-smsd's pool enriched with SIM card attribution.
type SMSMessage struct {
	ID          string `json:"id"`
	Dir         string `json:"dir"`    // "mt" (received) or "mo" (sent)
	Status      string `json:"status"` // "unread", "read", "sent"
	Peer        string `json:"peer"`   // sender (mt) or recipient (mo)
	SCTS        string `json:"scts"`   // service center timestamp string
	Received    int64  `json:"received"`
	Coding      string `json:"coding,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Incomplete  string `json:"incomplete,omitempty"`
	Body        string `json:"body"`
	OTPCode     string `json:"otpCode,omitempty"`

	CardICCID    string `json:"cardIccid,omitempty"`
	CardLabel    string `json:"cardLabel,omitempty"`
	CardProvider string `json:"cardProvider,omitempty"`
	CardMSISDN   string `json:"cardMsisdn,omitempty"`
	CardSource   string `json:"cardSource,omitempty"` // "live", "sent", "manual", "historical"
}

// SMSStorageInfo reports SIM SMS slot occupancy from /run/mu300-sms-storage.
type SMSStorageInfo struct {
	Store     string `json:"store,omitempty"`
	Used      int    `json:"used"`
	Total     int    `json:"total"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
}

// SMSListResponse is returned by GET /api/sms.
type SMSListResponse struct {
	Messages    []SMSMessage    `json:"messages"`
	UnreadCount int             `json:"unreadCount"`
	TotalCount  int             `json:"totalCount"`
	ActiveCard  *SMSCardMeta    `json:"activeCard,omitempty"`
	KnownCards  []SMSCardMeta   `json:"knownCards"`
	Storage     *SMSStorageInfo `json:"storage,omitempty"`
}

type smsCardTag struct {
	ICCID    string `json:"iccid"`
	Source   string `json:"source"` // "live", "sent", "manual"
	TaggedAt int64  `json:"taggedAt"`
}

type smsMetaDisk struct {
	Initialized bool                   `json:"initialized"`
	BaselineIDs map[string]bool        `json:"baselineIds,omitempty"`
	KnownCards  map[string]SMSCardMeta `json:"knownCards,omitempty"`
	MsgTags     map[string]smsCardTag  `json:"msgTags,omitempty"`
}

// SMSManager integrates with mu300-smsd's pool (/etc/mu300/sms-pool/msg) without
// competing for AT+CNMI or SIM slots, while attributing every new SMS to the
// exact active SIM / eSIM ICCID in real time.
type SMSManager struct {
	poolDir  string
	metaPath string
	cliBin   string
	telAT    ATCommander
	primAT   ATCommander

	mu          sync.Mutex
	meta        smsMetaDisk
	activeICCID string
	lastMTime   time.Time
	lastCount   int

	unreadCount atomic.Int32
}

// NewSMSManager creates a manager backed by poolDir and metaPath.
func NewSMSManager(poolDir, metaPath string, telAT, primAT ATCommander) *SMSManager {
	if poolDir == "" {
		if env := strings.TrimSpace(os.Getenv("MU300_SMS_POOL")); env != "" {
			poolDir = env
		} else {
			poolDir = DefaultSMSPoolDir
		}
	}
	if metaPath == "" {
		metaPath = DefaultSMSMetaPath
	}
	cliBin, _ := exec.LookPath("mu300-sms")
	if cliBin == "" {
		if _, err := os.Stat("/opt/mu300/bin/mu300-sms"); err == nil {
			cliBin = "/opt/mu300/bin/mu300-sms"
		}
	}

	m := &SMSManager{
		poolDir:  poolDir,
		metaPath: metaPath,
		cliBin:   cliBin,
		telAT:    telAT,
		primAT:   primAT,
		meta: smsMetaDisk{
			BaselineIDs: make(map[string]bool),
			KnownCards:  make(map[string]SMSCardMeta),
			MsgTags:     make(map[string]smsCardTag),
		},
	}
	m.loadMetaLocked()
	return m
}

// Start runs a low-overhead watcher that checks the SMS pool directory mtime every
// 2 seconds and immediately attributes newly arrived SMS to the active SIM ICCID.
func (m *SMSManager) Start(ctx context.Context) {
	// Initial bootstrap scan (marks pre-existing historical messages on first run).
	initCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	m.Bootstrap(initCtx)
	cancel()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			scanCtx, c := context.WithTimeout(ctx, 4*time.Second)
			_ = m.ScanAndTag(scanCtx, false)
			c()
		}
	}
}

// Bootstrap initializes the baseline on first run and caches the current active ICCID & MSISDN.
func (m *SMSManager) Bootstrap(ctx context.Context) {
	iccid := m.queryActiveICCID(ctx)
	msisdn := ""
	if iccid != "" {
		msisdn = m.queryActiveMSISDN(ctx)
	}
	msgs, _ := m.readPoolMessages()

	m.mu.Lock()
	defer m.mu.Unlock()

	dirty := false
	if iccid != "" {
		m.activeICCID = iccid
		if m.ensureKnownCardLocked(iccid) {
			dirty = true
		}
		if m.applySimMSISDNLocked(iccid, msisdn) {
			dirty = true
		}
	}

	if !m.meta.Initialized {
		for _, msg := range msgs {
			m.meta.BaselineIDs[msg.ID] = true
		}
		m.meta.Initialized = true
		dirty = true
	} else {
		// Tag any messages that arrived while simdeck was restarted.
		for _, msg := range msgs {
			key := smsTagKey(msg)
			if _, ok := m.meta.MsgTags[key]; ok {
				continue
			}
			if m.meta.BaselineIDs[msg.ID] {
				continue
			}
			if m.activeICCID != "" {
				src := "live"
				if msg.Dir == "mo" {
					src = "sent"
				}
				m.meta.MsgTags[key] = smsCardTag{
					ICCID:    m.activeICCID,
					Source:   src,
					TaggedAt: time.Now().Unix(),
				}
				dirty = true
			}
		}
	}

	m.updateUnreadLocked(msgs)
	if dirty {
		_ = m.saveMetaLocked()
	}
}

// UnreadCount returns the cached unread SMS count without disk I/O.
func (m *SMSManager) UnreadCount() int {
	return int(m.unreadCount.Load())
}

// SyncProfiles updates known eSIM card names/providers from ES10c GetProfilesInfo.
func (m *SMSManager) SyncProfiles(profiles []euicc.ProfileInfo) {
	if len(profiles) == 0 {
		return
	}
	now := time.Now().Unix()

	m.mu.Lock()
	defer m.mu.Unlock()

	dirty := false
	for _, p := range profiles {
		iccid := NormalizeICCID(p.ICCID)
		if iccid == "" {
			continue
		}
		label := cardLabelFor(p.ProfileNickname, p.ProfileName, p.ServiceProviderName, iccid)
		next := SMSCardMeta{
			ICCID:       iccid,
			Nickname:    strings.TrimSpace(p.ProfileNickname),
			Provider:    strings.TrimSpace(p.ServiceProviderName),
			ProfileName: strings.TrimSpace(p.ProfileName),
			Label:       label,
			UpdatedAt:   now,
		}
		prev, exists := m.meta.KnownCards[iccid]
		next.MSISDN = prev.MSISDN
		next.MSISDNSource = prev.MSISDNSource
		if !exists || prev.Label != next.Label || prev.Provider != next.Provider || prev.Nickname != next.Nickname {
			m.meta.KnownCards[iccid] = next
			dirty = true
		}
		if p.ProfileState == euicc.ProfileStateEnabled {
			m.activeICCID = iccid
		}
	}
	if dirty {
		_ = m.saveMetaLocked()
	}
}

// SnapshotBeforeSwitch forces a scan right before switching eSIM profiles so any
// just-received SMS is attributed to the outgoing card before it is disabled.
func (m *SMSManager) SnapshotBeforeSwitch(ctx context.Context) {
	_ = m.ScanAndTag(ctx, true)
}

// RefreshActiveCard updates the active SIM ICCID and reads its EF_MSISDN (AT+CNUM).
func (m *SMSManager) RefreshActiveCard(ctx context.Context, hintICCID string) {
	iccid := m.queryActiveICCID(ctx)
	if iccid == "" {
		iccid = NormalizeICCID(hintICCID)
	}
	if iccid == "" {
		return
	}
	msisdn := m.queryActiveMSISDN(ctx)

	m.mu.Lock()
	m.activeICCID = iccid
	dirty := m.ensureKnownCardLocked(iccid)
	if m.applySimMSISDNLocked(iccid, msisdn) {
		dirty = true
	}
	if dirty {
		_ = m.saveMetaLocked()
	}
	m.mu.Unlock()
}

// SetCardMSISDN saves or clears a manual phone number for a card identified by ICCID.
func (m *SMSManager) SetCardMSISDN(iccid, msisdn string) error {
	normICCID := NormalizeICCID(iccid)
	if normICCID == "" {
		return fmt.Errorf("invalid iccid %q", iccid)
	}
	normNum, err := NormalizeMSISDN(msisdn)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureKnownCardLocked(normICCID)
	c := m.meta.KnownCards[normICCID]
	c.MSISDN = normNum
	if normNum == "" {
		c.MSISDNSource = ""
	} else {
		c.MSISDNSource = "manual"
	}
	c.UpdatedAt = time.Now().Unix()
	m.meta.KnownCards[normICCID] = c
	return m.saveMetaLocked()
}

// CardMetaMap returns a snapshot copy of all known cards keyed by ICCID.
func (m *SMSManager) CardMetaMap() map[string]SMSCardMeta {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]SMSCardMeta, len(m.meta.KnownCards))
	for k, v := range m.meta.KnownCards {
		out[k] = v
	}
	return out
}

// ScanAndTag inspects the SMS pool directory and tags any newly arrived messages
// with the currently active SIM ICCID.
func (m *SMSManager) ScanAndTag(ctx context.Context, force bool) error {
	msgDir := filepath.Join(m.poolDir, "msg")
	fi, err := os.Stat(msgDir)
	if err != nil {
		return nil // pool directory does not exist yet
	}

	m.mu.Lock()
	unchanged := !force && !m.lastMTime.IsZero() && fi.ModTime().Equal(m.lastMTime)
	m.mu.Unlock()
	if unchanged {
		return nil
	}

	msgs, err := m.readPoolMessages()
	if err != nil {
		return err
	}

	m.mu.Lock()
	m.lastMTime = fi.ModTime()
	m.lastCount = len(msgs)
	needICCID := false
	for _, msg := range msgs {
		if _, ok := m.meta.MsgTags[smsTagKey(msg)]; !ok && !m.meta.BaselineIDs[msg.ID] {
			needICCID = true
			break
		}
	}
	cachedICCID := m.activeICCID
	m.mu.Unlock()

	activeICCID := cachedICCID
	if needICCID {
		if queried := m.queryActiveICCID(ctx); queried != "" {
			activeICCID = queried
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	dirty := false
	if activeICCID != "" {
		m.activeICCID = activeICCID
		if _, ok := m.meta.KnownCards[activeICCID]; !ok {
			m.ensureKnownCardLocked(activeICCID)
			dirty = true
		}
	}
	if !m.meta.Initialized {
		for _, msg := range msgs {
			m.meta.BaselineIDs[msg.ID] = true
		}
		m.meta.Initialized = true
		dirty = true
	} else if activeICCID != "" {
		now := time.Now().Unix()
		for _, msg := range msgs {
			key := smsTagKey(msg)
			if _, ok := m.meta.MsgTags[key]; ok {
				continue
			}
			if m.meta.BaselineIDs[msg.ID] {
				continue
			}
			src := "live"
			if msg.Dir == "mo" {
				src = "sent"
			}
			m.meta.MsgTags[key] = smsCardTag{
				ICCID:    activeICCID,
				Source:   src,
				TaggedAt: now,
			}
			dirty = true
		}
	}

	m.updateUnreadLocked(msgs)
	if dirty {
		_ = m.saveMetaLocked()
	}
	return nil
}

// List returns all SMS messages newest-first, optionally filtered by card ICCID
// (or "untagged" for historical messages without a card tag).
func (m *SMSManager) List(ctx context.Context, filterCard string) (*SMSListResponse, error) {
	_ = m.ScanAndTag(ctx, true)
	msgs, err := m.readPoolMessages()
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.activeICCID == "" {
		m.mu.Unlock()
		queried := m.queryActiveICCID(ctx)
		m.mu.Lock()
		if queried != "" {
			m.activeICCID = queried
			m.ensureKnownCardLocked(queried)
			_ = m.saveMetaLocked()
		}
	}

	unread := 0
	out := make([]SMSMessage, 0, len(msgs))
	for _, msg := range msgs {
		if msg.Dir == "mt" && msg.Status == "unread" {
			unread++
		}
		key := smsTagKey(msg)
		if tag, ok := m.meta.MsgTags[key]; ok && tag.ICCID != "" {
			msg.CardICCID = tag.ICCID
			msg.CardSource = tag.Source
			if card, ok := m.meta.KnownCards[tag.ICCID]; ok {
				msg.CardLabel = card.Label
				msg.CardProvider = card.Provider
				msg.CardMSISDN = card.MSISDN
			} else {
				msg.CardLabel = fallbackCardLabel(tag.ICCID)
			}
		} else {
			msg.CardSource = "historical"
		}

		if filterCard != "" {
			if filterCard == "untagged" {
				if msg.CardICCID != "" {
					continue
				}
			} else if msg.CardICCID != NormalizeICCID(filterCard) {
				continue
			}
		}
		out = append(out, msg)
	}
	m.unreadCount.Store(int32(unread))

	known := make([]SMSCardMeta, 0, len(m.meta.KnownCards))
	for _, c := range m.meta.KnownCards {
		known = append(known, c)
	}
	slices.SortFunc(known, func(a, b SMSCardMeta) int {
		if a.ICCID == m.activeICCID && b.ICCID != m.activeICCID {
			return -1
		}
		if b.ICCID == m.activeICCID && a.ICCID != m.activeICCID {
			return 1
		}
		return cmp.Compare(a.Label, b.Label)
	})

	var active *SMSCardMeta
	if m.activeICCID != "" {
		if c, ok := m.meta.KnownCards[m.activeICCID]; ok {
			copyC := c
			active = &copyC
		} else {
			active = &SMSCardMeta{
				ICCID: m.activeICCID,
				Label: fallbackCardLabel(m.activeICCID),
			}
		}
	}

	return &SMSListResponse{
		Messages:    out,
		UnreadCount: unread,
		TotalCount:  len(msgs),
		ActiveCard:  active,
		KnownCards:  known,
		Storage:     readSMSStorageNote(DefaultSMSStorageNotePath),
	}, nil
}

// MarkRead sets a message's status to read or unread.
func (m *SMSManager) MarkRead(ctx context.Context, id string, read bool) error {
	normID, err := normalizeSMSID(id)
	if err != nil {
		return err
	}
	state := "unread"
	if read {
		state = "read"
	}
	if m.cliBin != "" {
		if err := m.runCLI(ctx, "", "mark", normID, state); err == nil {
			_ = m.ScanAndTag(ctx, true)
			return nil
		}
	}
	path := filepath.Join(m.poolDir, "msg", normID)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	updated := replaceHeaderLine(string(raw), "status", state)
	if err := atomicWriteFile(path, []byte(updated), 0o600); err != nil {
		return err
	}
	_ = m.ScanAndTag(ctx, true)
	return nil
}

// Delete removes a message from the SMS pool (via mu300-sms to preserve tombstones).
func (m *SMSManager) Delete(ctx context.Context, id string) error {
	normID, err := normalizeSMSID(id)
	if err != nil {
		return err
	}
	var fp string
	if msg, err := ParseSMSFile(filepath.Join(m.poolDir, "msg", normID)); err == nil {
		fp = smsTagKey(msg)
	}

	if m.cliBin != "" {
		if err := m.runCLI(ctx, "", "delete", normID); err != nil {
			return err
		}
	} else {
		if err := os.Remove(filepath.Join(m.poolDir, "msg", normID)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}

	m.mu.Lock()
	delete(m.meta.BaselineIDs, normID)
	if fp != "" {
		delete(m.meta.MsgTags, fp)
	}
	_ = m.saveMetaLocked()
	m.mu.Unlock()

	_ = m.ScanAndTag(ctx, true)
	return nil
}

// AssignCard manually associates (or clears) a SIM/eSIM ICCID tag for an SMS.
func (m *SMSManager) AssignCard(id, iccid string) error {
	normID, err := normalizeSMSID(id)
	if err != nil {
		return err
	}
	msg, err := ParseSMSFile(filepath.Join(m.poolDir, "msg", normID))
	if err != nil {
		return err
	}
	normICCID := NormalizeICCID(iccid)
	key := smsTagKey(msg)

	m.mu.Lock()
	defer m.mu.Unlock()
	if normICCID == "" {
		delete(m.meta.MsgTags, key)
	} else {
		m.ensureKnownCardLocked(normICCID)
		m.meta.MsgTags[key] = smsCardTag{
			ICCID:    normICCID,
			Source:   "manual",
			TaggedAt: time.Now().Unix(),
		}
		delete(m.meta.BaselineIDs, normID)
	}
	return m.saveMetaLocked()
}

// SyncNow invokes `mu300-sms sync` to pull any waiting SIM messages into the pool
// and immediately attributes new messages to the active SIM card.
func (m *SMSManager) SyncNow(ctx context.Context) error {
	if m.cliBin != "" {
		if err := m.runCLI(ctx, "", "sync"); err != nil {
			return err
		}
	}
	return m.ScanAndTag(ctx, true)
}

// Send submits an outbound SMS via `mu300-sms send --stdin <number>` and tags the
// resulting pool entry with the active SIM card.
func (m *SMSManager) Send(ctx context.Context, number, text string) error {
	number = strings.TrimSpace(number)
	text = strings.TrimSpace(text)
	if !isValidSMSNumber(number) {
		return errors.New("invalid phone number")
	}
	if text == "" {
		return errors.New("message text is empty")
	}
	if m.cliBin == "" {
		return errors.New("mu300-sms CLI not found on host")
	}
	if err := m.runCLI(ctx, text+"\n", "send", "--stdin", number); err != nil {
		return err
	}
	return m.ScanAndTag(ctx, true)
}

func (m *SMSManager) runCLI(ctx context.Context, stdin string, args ...string) error {
	cmd := exec.CommandContext(ctx, m.cliBin, args...)
	cmd.Env = append(os.Environ(), "MU300_SMS_POOL="+m.poolDir)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(out.String())
		if msg != "" {
			return fmt.Errorf("mu300-sms %s: %s", args[0], msg)
		}
		return fmt.Errorf("mu300-sms %s: %w", args[0], err)
	}
	return nil
}

func (m *SMSManager) queryActiveICCID(ctx context.Context) string {
	for _, at := range []ATCommander{m.telAT, m.primAT} {
		if at == nil {
			continue
		}
		if iccid := ReadActiveICCID(ctx, at); iccid != "" {
			return iccid
		}
	}
	return ""
}

func (m *SMSManager) queryActiveMSISDN(ctx context.Context) string {
	for _, at := range []ATCommander{m.telAT, m.primAT} {
		if at == nil {
			continue
		}
		if num := ReadActiveMSISDN(ctx, at); num != "" {
			return num
		}
	}
	return ""
}

func (m *SMSManager) readPoolMessages() ([]SMSMessage, error) {
	msgDir := filepath.Join(m.poolDir, "msg")
	entries, err := os.ReadDir(msgDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []SMSMessage{}, nil
		}
		return nil, err
	}
	msgs := make([]SMSMessage, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !isAllDigits(name) {
			continue
		}
		msg, err := ParseSMSFile(filepath.Join(msgDir, name))
		if err != nil {
			continue
		}
		msgs = append(msgs, msg)
	}
	// Newest first by numeric ID descending (matching mu300-sms list).
	slices.SortFunc(msgs, func(a, b SMSMessage) int {
		ai, _ := strconv.Atoi(a.ID)
		bi, _ := strconv.Atoi(b.ID)
		return cmp.Compare(bi, ai)
	})
	return msgs, nil
}

func (m *SMSManager) updateUnreadLocked(msgs []SMSMessage) {
	n := 0
	for _, msg := range msgs {
		if msg.Dir == "mt" && msg.Status == "unread" {
			n++
		}
	}
	m.unreadCount.Store(int32(n))
}

func (m *SMSManager) ensureKnownCardLocked(iccid string) bool {
	if iccid == "" {
		return false
	}
	if _, ok := m.meta.KnownCards[iccid]; !ok {
		m.meta.KnownCards[iccid] = SMSCardMeta{
			ICCID:     iccid,
			Label:     fallbackCardLabel(iccid),
			UpdatedAt: time.Now().Unix(),
		}
		return true
	}
	return false
}

func (m *SMSManager) applySimMSISDNLocked(iccid, msisdn string) bool {
	if iccid == "" || msisdn == "" {
		return false
	}
	c, ok := m.meta.KnownCards[iccid]
	if !ok {
		return false
	}
	// Never overwrite a user's manual override.
	if c.MSISDNSource == "manual" && c.MSISDN != "" {
		return false
	}
	if c.MSISDN == msisdn && c.MSISDNSource == "sim" {
		return false
	}
	c.MSISDN = msisdn
	c.MSISDNSource = "sim"
	c.UpdatedAt = time.Now().Unix()
	m.meta.KnownCards[iccid] = c
	return true
}

func (m *SMSManager) loadMetaLocked() {
	raw, err := os.ReadFile(m.metaPath)
	if err != nil {
		return
	}
	var disk smsMetaDisk
	if err := json.Unmarshal(raw, &disk); err != nil {
		return
	}
	if disk.BaselineIDs == nil {
		disk.BaselineIDs = make(map[string]bool)
	}
	if disk.KnownCards == nil {
		disk.KnownCards = make(map[string]SMSCardMeta)
	}
	if disk.MsgTags == nil {
		disk.MsgTags = make(map[string]smsCardTag)
	}
	m.meta = disk
}

func (m *SMSManager) saveMetaLocked() error {
	if err := os.MkdirAll(filepath.Dir(m.metaPath), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(m.meta, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(m.metaPath, raw, 0o600)
}

// ParseSMSFile reads and parses a single mu300-sms pool message file.
func ParseSMSFile(path string) (SMSMessage, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return SMSMessage{}, err
	}
	msg := ParseSMSContent(string(raw), filepath.Base(path))
	return msg, nil
}

// ParseSMSContent parses mu300-sms's "key: value\n...\n\nbody" file format.
func ParseSMSContent(content, fallbackID string) SMSMessage {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	head, body, _ := strings.Cut(content, "\n\n")
	body = strings.TrimRight(body, "\n")

	msg := SMSMessage{
		ID:     fallbackID,
		Dir:    "mt",
		Status: "read",
		Body:   body,
	}
	for line := range strings.SplitSeq(head, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "id":
			if v != "" {
				msg.ID = v
			}
		case "dir":
			msg.Dir = v
		case "status":
			msg.Status = v
		case "from", "to":
			msg.Peer = v
		case "scts":
			msg.SCTS = v
		case "received":
			msg.Received, _ = strconv.ParseInt(v, 10, 64)
		case "coding":
			msg.Coding = v
		case "fingerprint":
			msg.Fingerprint = v
		case "incomplete":
			msg.Incomplete = v
		}
	}
	if msg.Dir == "mt" {
		msg.OTPCode = ExtractOTP(msg.Body)
	}
	return msg
}

// ReadActiveICCID queries AT+CCID (fast, read-only, zero logical channels) and
// returns the normalized ICCID string.
func ReadActiveICCID(ctx context.Context, at ATCommander) string {
	lines, err := at.SendAT(ctx, "AT+CCID", 3*time.Second)
	if err != nil {
		return ""
	}
	return ParseCCIDLines(lines)
}

// ReadActiveMSISDN queries AT+CNUM (EF_MSISDN on the active SIM) and returns
// the normalized subscriber phone number, or "" if the SIM has no EF_MSISDN.
func ReadActiveMSISDN(ctx context.Context, at ATCommander) string {
	lines, err := at.SendAT(ctx, "AT+CNUM", 3*time.Second)
	if err != nil {
		return ""
	}
	return ParseCNUMLines(lines)
}

// ParseCNUMLines parses +CNUM: "<alpha>","<number>",<type> responses from AT+CNUM.
func ParseCNUMLines(lines []string) string {
	for _, line := range lines {
		line = strings.TrimSpace(line)
		upper := strings.ToUpper(line)
		if !strings.HasPrefix(upper, "+CNUM:") {
			continue
		}
		rest := strings.TrimSpace(line[len("+CNUM:"):])
		parts := splitATCSV(rest)
		if len(parts) < 2 {
			continue
		}
		num := strings.Trim(strings.TrimSpace(parts[1]), `"`)
		if num == "" {
			continue
		}
		numType := 0
		if len(parts) >= 3 {
			numType, _ = strconv.Atoi(strings.TrimSpace(parts[2]))
		}
		if numType == 145 && !strings.HasPrefix(num, "+") {
			num = "+" + num
		}
		if norm, err := NormalizeMSISDN(num); err == nil && norm != "" {
			return norm
		}
	}
	return ""
}

// NormalizeMSISDN cleans formatting characters (spaces/hyphens/parens) and validates
// an optional subscriber phone number. Empty input returns ("", nil) to allow clearing.
func NormalizeMSISDN(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	var b strings.Builder
	for i, r := range s {
		switch {
		case r == '+' && b.Len() == 0:
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '(' || r == ')':
			continue
		default:
			return "", fmt.Errorf("invalid character %q at index %d in phone number", r, i)
		}
	}
	out := b.String()
	digits := strings.TrimPrefix(out, "+")
	if len(digits) < 4 || len(digits) > 20 {
		return "", fmt.Errorf("phone number length out of range")
	}
	return out, nil
}

func splitATCSV(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for _, r := range s {
		switch r {
		case '"':
			inQuote = !inQuote
			cur.WriteRune(r)
		case ',':
			if inQuote {
				cur.WriteRune(r)
			} else {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	out = append(out, cur.String())
	return out
}

// ParseCCIDLines extracts and normalizes an ICCID from AT+CCID / AT+ICCID output.
func ParseCCIDLines(lines []string) string {
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		upper := strings.ToUpper(line)
		if rest, ok := strings.CutPrefix(upper, "+CCID:"); ok {
			if iccid := NormalizeICCID(rest); iccid != "" {
				return iccid
			}
		}
		if rest, ok := strings.CutPrefix(upper, "+ICCID:"); ok {
			if iccid := NormalizeICCID(rest); iccid != "" {
				return iccid
			}
		}
		if iccid := NormalizeICCID(upper); len(iccid) >= 18 {
			return iccid
		}
	}
	return ""
}

// NormalizeICCID strips quotes/spaces and trailing GSM 'F' padding from an ICCID.
func NormalizeICCID(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"'`)
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "Ff")
	if len(s) < 15 || len(s) > 22 {
		return ""
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return s
}

var (
	reOTPContext = regexp.MustCompile(`(?i)(验证码|校验码|动态码|安全码|口令|确认码|登录码|verification\s*code|security\s*code|passcode|one[- ]?time|otp|pin|code)`)
	reOTPDigits  = regexp.MustCompile(`\b([0-9]{4,8})\b`)
)

// ExtractOTP returns a 4-8 digit verification code when the SMS body clearly
// contains OTP context keywords.
func ExtractOTP(body string) string {
	if body == "" || !reOTPContext.MatchString(body) {
		return ""
	}
	// Prefer a code appearing after the first OTP keyword.
	if loc := reOTPContext.FindStringIndex(body); loc != nil {
		if m := reOTPDigits.FindStringSubmatch(body[loc[0]:]); len(m) == 2 {
			return m[1]
		}
	}
	if m := reOTPDigits.FindStringSubmatch(body); len(m) == 2 {
		return m[1]
	}
	return ""
}

func readSMSStorageNote(path string) *SMSStorageInfo {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	fields := strings.Fields(string(raw))
	if len(fields) < 3 {
		return nil
	}
	used, err1 := strconv.Atoi(fields[1])
	total, err2 := strconv.Atoi(fields[2])
	if err1 != nil || err2 != nil || total <= 0 {
		return nil
	}
	var ts int64
	if len(fields) >= 4 {
		ts, _ = strconv.ParseInt(fields[3], 10, 64)
	}
	return &SMSStorageInfo{
		Store:     fields[0],
		Used:      used,
		Total:     total,
		UpdatedAt: ts,
	}
}

func smsTagKey(msg SMSMessage) string {
	if msg.Fingerprint != "" {
		return msg.Fingerprint
	}
	return "id:" + msg.ID
}

func cardLabelFor(nickname, profileName, provider, iccid string) string {
	if s := strings.TrimSpace(nickname); s != "" {
		return s
	}
	if s := strings.TrimSpace(profileName); s != "" {
		return s
	}
	if s := strings.TrimSpace(provider); s != "" {
		return s
	}
	return fallbackCardLabel(iccid)
}

func fallbackCardLabel(iccid string) string {
	if len(iccid) >= 4 {
		return "SIM ••••" + iccid[len(iccid)-4:]
	}
	return "SIM"
}

func normalizeSMSID(id string) (string, error) {
	id = strings.TrimSpace(id)
	if !isAllDigits(id) || len(id) > 8 {
		return "", fmt.Errorf("invalid sms id %q", id)
	}
	n, err := strconv.Atoi(id)
	if err != nil || n < 0 {
		return "", fmt.Errorf("invalid sms id %q", id)
	}
	return fmt.Sprintf("%06d", n), nil
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isValidSMSNumber(s string) bool {
	if len(s) < 2 || len(s) > 24 {
		return false
	}
	for i, r := range s {
		if r == '+' && i == 0 {
			continue
		}
		if r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

func replaceHeaderLine(content, key, value string) string {
	head, body, hasBody := strings.Cut(strings.ReplaceAll(content, "\r\n", "\n"), "\n\n")
	lines := strings.Split(head, "\n")
	prefix := key + ":"
	replaced := false
	for i, line := range lines {
		if strings.HasPrefix(line, prefix) {
			lines[i] = key + ": " + value
			replaced = true
			break
		}
	}
	if !replaced {
		lines = append(lines, key+": "+value)
	}
	if hasBody {
		return strings.Join(lines, "\n") + "\n\n" + body
	}
	return strings.Join(lines, "\n")
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	tmp := path + ".part"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
