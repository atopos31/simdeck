package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/atopos31/simdeck/pkg/euicc"
	"github.com/atopos31/simdeck/pkg/mu300"
)

type appServer struct {
	atDir     string
	primaryAT *mu300.ATDClient
	collector *mu300.TelemetryCollector
	sms       *mu300.SMSManager
	demo      bool
	demoState *demoBackend

	// esimMu serializes all eSIM APDU and AT+COPS operations so concurrent web
	// clicks never collide on the logical channel.
	esimMu sync.Mutex
}

func newAppServer(atDir, netIface, smsPool, smsMeta string, demo bool) *appServer {
	primary := mu300.NewATDClient(atDir)
	if !demo && !primary.Available() {
		demo = true
	}
	telAT := mu300.NewATDClient(mu300.ResolveTelemetryDir(atDir))
	s := &appServer{
		atDir:     atDir,
		primaryAT: primary,
		collector: mu300.NewTelemetryCollector(telAT, netIface),
		sms:       mu300.NewSMSManager(smsPool, smsMeta, telAT, primary),
		demo:      demo,
	}
	if demo {
		s.demoState = newDemoBackend()
	}
	return s
}

func (s *appServer) startBackground(ctx context.Context) {
	if s.demo || s.sms == nil {
		return
	}
	go s.sms.Start(ctx)
}

func (s *appServer) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/telemetry", s.handleTelemetry)
	mux.HandleFunc("GET /api/telemetry/stream", s.handleTelemetryStream)

	mux.HandleFunc("GET /api/esim/overview", s.handleOverview)
	mux.HandleFunc("GET /api/esim/chip", s.handleChipInfo)
	mux.HandleFunc("GET /api/esim/profiles", s.handleProfilesList)
	mux.HandleFunc("POST /api/esim/profiles/{id}/enable", s.handleProfileEnable)
	mux.HandleFunc("POST /api/esim/profiles/{id}/disable", s.handleProfileDisable)
	mux.HandleFunc("DELETE /api/esim/profiles/{id}", s.handleProfileDelete)
	mux.HandleFunc("PATCH /api/esim/profiles/{id}/nickname", s.handleProfileNickname)
	mux.HandleFunc("PATCH /api/esim/profiles/{id}/msisdn", s.handleProfileMSISDN)
	mux.HandleFunc("POST /api/esim/download", s.handleProfileDownload)

	mux.HandleFunc("GET /api/esim/notifications", s.handleNotificationsList)
	mux.HandleFunc("POST /api/esim/notifications/{seq}/process", s.handleNotificationProcess)
	mux.HandleFunc("DELETE /api/esim/notifications/{seq}", s.handleNotificationRemove)

	mux.HandleFunc("POST /api/network/scan", s.handleNetworkScan)
	mux.HandleFunc("POST /api/network/select", s.handleNetworkSelect)
	mux.HandleFunc("POST /api/network/redial", s.handleNetworkRedial)

	mux.HandleFunc("GET /api/sms", s.handleSMSList)
	mux.HandleFunc("POST /api/sms/sync", s.handleSMSSync)
	mux.HandleFunc("POST /api/sms/send", s.handleSMSSend)
	mux.HandleFunc("POST /api/sms/{id}/read", s.handleSMSRead)
	mux.HandleFunc("PATCH /api/sms/{id}/card", s.handleSMSAssignCard)
	mux.HandleFunc("DELETE /api/sms/{id}", s.handleSMSDelete)

	mux.Handle("/", spaHandler())
	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// withEUICC runs fn with an initialized eUICC client.
// Matches lpac/driver/http/curl.c: GSMA SGP.22 SM-DP+ servers present TLS
// certificates signed by GSMA RSP CI roots (not OS WebPKI CAs), while mutual
// authentication is cryptographically enforced by the eUICC hardware itself.
// Passing verifyWebPKI=true opts into standard OS root CA verification.
func (s *appServer) withEUICC(ctx context.Context, se string, verifyWebPKI bool, fn func(*euicc.Client) error) error {
	s.esimMu.Lock()
	defer s.esimMu.Unlock()

	client := euicc.NewClient(
		mu300.NewATAPDUTransport(s.primaryAT),
		euicc.WithAID(resolveAID(se)),
		euicc.WithHTTPTransport(euicc.NewDefaultHTTPTransport(30*time.Second, !verifyWebPKI)),
	)
	if err := client.Init(ctx); err != nil {
		return err
	}
	defer client.Close(context.WithoutCancel(ctx))
	return fn(client)
}

func (s *appServer) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": version,
		"demo":    s.demo,
		"atDir":   s.atDir,
	})
}

func (s *appServer) getSnapshot(ctx context.Context) (*mu300.TelemetrySnapshot, error) {
	if s.demo {
		return s.demoState.snapshot(), nil
	}
	snap, err := s.collector.Collect(ctx)
	if err == nil && snap != nil && s.sms != nil {
		snap.SMSUnread = s.sms.UnreadCount()
	}
	return snap, err
}

func (s *appServer) handleTelemetry(w http.ResponseWriter, r *http.Request) {
	snap, err := s.getSnapshot(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *appServer) handleTelemetryStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, errors.New("streaming unsupported"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	send := func() bool {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		snap, err := s.getSnapshot(ctx)
		cancel()
		if err != nil {
			return false
		}
		b, err := json.Marshal(snap)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: telemetry\ndata: %s\n\n", b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	if !send() {
		return
	}

	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if !send() {
				return
			}
		}
	}
}

func (s *appServer) handleOverview(w http.ResponseWriter, r *http.Request) {
	se := r.URL.Query().Get("se")
	if s.demo {
		writeJSON(w, http.StatusOK, map[string]any{
			"chip":          s.demoState.chipInfo(se),
			"profiles":      s.demoState.profilesList(),
			"notifications": s.demoState.notificationsList(),
			"cardMeta":      s.demoState.cardMetaMap(),
		})
		return
	}

	var payload map[string]any
	err := s.withEUICC(r.Context(), se, false, func(c *euicc.Client) error {
		eid, err := c.ES10cGetEID(r.Context())
		if err != nil {
			return err
		}
		info2, err := c.ES10cExGetEUICCInfo2(r.Context())
		if err != nil {
			return err
		}
		addrs, _ := c.ES10aGetEuiccConfiguredAddresses(r.Context())
		profiles, err := c.ES10cGetProfilesInfo(r.Context())
		if err != nil {
			return err
		}
		notifs, err := c.ES10bListNotification(r.Context())
		if err != nil {
			return err
		}
		if s.sms != nil {
			s.sms.SyncProfiles(profiles)
		}
		payload = map[string]any{
			"chip": map[string]any{
				"eid":                 eid,
				"se":                  se,
				"configuredAddresses": addrs,
				"euiccInfo2":          info2,
			},
			"profiles":      profiles,
			"notifications": notifs,
		}
		return nil
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	if s.sms != nil {
		s.sms.RefreshActiveCard(r.Context(), "")
		payload["cardMeta"] = s.sms.CardMetaMap()
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *appServer) handleChipInfo(w http.ResponseWriter, r *http.Request) {
	se := r.URL.Query().Get("se")
	if s.demo {
		writeJSON(w, http.StatusOK, s.demoState.chipInfo(se))
		return
	}
	var payload map[string]any
	err := s.withEUICC(r.Context(), se, false, func(c *euicc.Client) error {
		eid, err := c.ES10cGetEID(r.Context())
		if err != nil {
			return err
		}
		info2, err := c.ES10cExGetEUICCInfo2(r.Context())
		if err != nil {
			return err
		}
		addrs, _ := c.ES10aGetEuiccConfiguredAddresses(r.Context())
		payload = map[string]any{
			"eid":                 eid,
			"se":                  se,
			"configuredAddresses": addrs,
			"euiccInfo2":          info2,
		}
		return nil
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *appServer) handleProfilesList(w http.ResponseWriter, r *http.Request) {
	se := r.URL.Query().Get("se")
	if s.demo {
		writeJSON(w, http.StatusOK, map[string]any{
			"profiles": s.demoState.profilesList(),
			"cardMeta": s.demoState.cardMetaMap(),
		})
		return
	}
	var profiles []euicc.ProfileInfo
	err := s.withEUICC(r.Context(), se, false, func(c *euicc.Client) error {
		var err error
		profiles, err = c.ES10cGetProfilesInfo(r.Context())
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	resp := map[string]any{"profiles": profiles}
	if s.sms != nil {
		s.sms.SyncProfiles(profiles)
		s.sms.RefreshActiveCard(r.Context(), "")
		resp["cardMeta"] = s.sms.CardMetaMap()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *appServer) handleProfileEnable(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	se := r.URL.Query().Get("se")
	var body struct {
		Refresh *bool `json:"refresh"`
		Redial  *bool `json:"redial"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	refresh := true
	if body.Refresh != nil {
		refresh = *body.Refresh
	}
	redial := true
	if body.Redial != nil {
		redial = *body.Redial
	}

	if s.demo {
		if err := s.demoState.enableProfile(id); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "code": 0, "redialed": redial})
		return
	}
	if s.sms != nil {
		s.sms.SnapshotBeforeSwitch(r.Context())
	}
	var rc int
	err := s.withEUICC(r.Context(), se, false, func(c *euicc.Client) error {
		var err error
		rc, err = c.ES10cEnableProfile(r.Context(), id, refresh)
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	if rc == 0 {
		s.collector.InvalidateEgress()
		if s.sms != nil {
			s.sms.RefreshActiveCard(r.Context(), id)
		}
	}

	var redialRes *mu300.RedialResult
	var redialErr string
	if rc == 0 && redial {
		s.esimMu.Lock()
		var rErr error
		redialRes, rErr = mu300.CycleRadioAndWAN(r.Context(), s.primaryAT)
		s.esimMu.Unlock()
		s.collector.InvalidateEgress()
		if s.sms != nil {
			s.sms.RefreshActiveCard(r.Context(), id)
		}
		if rErr != nil {
			redialErr = rErr.Error()
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        rc == 0,
		"code":      rc,
		"redialed":  redialRes != nil && redialRes.RadioCycled,
		"redial":    redialRes,
		"redialErr": redialErr,
	})
}

func (s *appServer) handleProfileDisable(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	se := r.URL.Query().Get("se")
	var body struct {
		Refresh *bool `json:"refresh"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	refresh := true
	if body.Refresh != nil {
		refresh = *body.Refresh
	}

	if s.demo {
		if err := s.demoState.disableProfile(id); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "code": 0})
		return
	}
	var rc int
	err := s.withEUICC(r.Context(), se, false, func(c *euicc.Client) error {
		var err error
		rc, err = c.ES10cDisableProfile(r.Context(), id, refresh)
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": rc == 0, "code": rc})
}

func (s *appServer) handleProfileDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	se := r.URL.Query().Get("se")
	if s.demo {
		if err := s.demoState.deleteProfile(id); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "code": 0})
		return
	}
	var rc int
	err := s.withEUICC(r.Context(), se, false, func(c *euicc.Client) error {
		var err error
		rc, err = c.ES10cDeleteProfile(r.Context(), id)
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": rc == 0, "code": rc})
}

func (s *appServer) handleProfileNickname(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	se := r.URL.Query().Get("se")
	var body struct {
		Nickname string `json:"nickname"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if s.demo {
		if err := s.demoState.setNickname(id, body.Nickname); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "code": 0})
		return
	}
	var rc int
	err := s.withEUICC(r.Context(), se, false, func(c *euicc.Client) error {
		var err error
		rc, err = c.ES10cSetNickname(r.Context(), id, body.Nickname)
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": rc == 0, "code": rc})
}

func (s *appServer) handleProfileDownload(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ActivationCode   string `json:"activationCode"`
		SMDP             string `json:"smdp"`
		MatchingID       string `json:"matchingId"`
		ConfirmationCode string `json:"confirmationCode"`
		IMEI             string `json:"imei"`
		SE               string `json:"se"`
		InsecureTLS      bool   `json:"insecureTls"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)

	emit := func(v any) {
		_ = json.NewEncoder(w).Encode(v)
		if flusher != nil {
			flusher.Flush()
		}
	}

	if s.demo {
		stages := []struct {
			stage string
			pct   int
		}{
			{"es10b_get_euicc_challenge_and_info", 15},
			{"es9p_initiate_authentication", 30},
			{"es10b_authenticate_server", 45},
			{"es9p_authenticate_client", 60},
			{"es10b_prepare_download", 75},
			{"es9p_get_bound_profile_package", 85},
			{"es10b_load_bound_profile_package", 95},
		}
		for _, st := range stages {
			emit(map[string]any{"type": "progress", "stage": st.stage, "percent": st.pct})
			time.Sleep(180 * time.Millisecond)
		}
		emit(map[string]any{"type": "done", "seqNumber": 42})
		return
	}

	var result euicc.LoadBoundProfilePackageResult
	err := s.withEUICC(r.Context(), body.SE, !body.InsecureTLS, func(c *euicc.Client) error {
		var err error
		result, err = c.DownloadProfile(r.Context(), euicc.DownloadOptions{
			ActivationCode:   body.ActivationCode,
			SMDP:             body.SMDP,
			MatchingID:       body.MatchingID,
			ConfirmationCode: body.ConfirmationCode,
			IMEI:             body.IMEI,
			OnProgress: func(stage, detail string, percent int) {
				emit(map[string]any{
					"type":    "progress",
					"stage":   stage,
					"detail":  detail,
					"percent": percent,
				})
			},
		})
		return err
	})
	if err != nil {
		emit(map[string]any{"type": "error", "error": err.Error()})
		return
	}
	emit(map[string]any{"type": "done", "result": result})
}

func (s *appServer) handleNotificationsList(w http.ResponseWriter, r *http.Request) {
	se := r.URL.Query().Get("se")
	if s.demo {
		writeJSON(w, http.StatusOK, map[string]any{"notifications": s.demoState.notificationsList()})
		return
	}
	var list []euicc.NotificationMetadata
	err := s.withEUICC(r.Context(), se, false, func(c *euicc.Client) error {
		var err error
		list, err = c.ES10bListNotification(r.Context())
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notifications": list})
}

func (s *appServer) handleNotificationProcess(w http.ResponseWriter, r *http.Request) {
	seq, err := strconv.ParseUint(r.PathValue("seq"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	se := r.URL.Query().Get("se")
	var body struct {
		Remove      *bool `json:"remove"`
		InsecureTLS bool  `json:"insecureTls"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	remove := true
	if body.Remove != nil {
		remove = *body.Remove
	}

	if s.demo {
		s.demoState.removeNotification(seq)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	err = s.withEUICC(r.Context(), se, false, func(c *euicc.Client) error {
		return c.ProcessNotification(r.Context(), seq, remove)
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *appServer) handleNotificationRemove(w http.ResponseWriter, r *http.Request) {
	seq, err := strconv.ParseUint(r.PathValue("seq"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	se := r.URL.Query().Get("se")
	if s.demo {
		s.demoState.removeNotification(seq)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "code": 0})
		return
	}
	var rc int
	err = s.withEUICC(r.Context(), se, false, func(c *euicc.Client) error {
		var err error
		rc, err = c.ES10bRemoveNotificationFromList(r.Context(), seq)
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": rc == 0, "code": rc})
}

func (s *appServer) handleNetworkScan(w http.ResponseWriter, r *http.Request) {
	if s.demo {
		time.Sleep(600 * time.Millisecond)
		writeJSON(w, http.StatusOK, map[string]any{"operators": s.demoState.operators()})
		return
	}
	s.esimMu.Lock()
	defer s.esimMu.Unlock()
	ops, err := mu300.ScanOperators(r.Context(), s.primaryAT)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"operators": ops})
}

func (s *appServer) handleNetworkSelect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Auto bool   `json:"auto"`
		PLMN string `json:"plmn"`
		Act  int    `json:"act"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if s.demo {
		s.demoState.selectOperator(body.Auto, body.PLMN)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	s.esimMu.Lock()
	defer s.esimMu.Unlock()
	plmn := strings.TrimSpace(body.PLMN)
	if body.Auto {
		plmn = ""
	}
	if err := mu300.SelectOperator(r.Context(), s.primaryAT, plmn, body.Act); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	s.collector.InvalidateEgress()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *appServer) handleNetworkRedial(w http.ResponseWriter, r *http.Request) {
	if s.demo {
		time.Sleep(800 * time.Millisecond)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true,
			"redial": &mu300.RedialResult{
				RadioCycled:  true,
				WANRestarted: true,
				Method:       "demo",
			},
		})
		return
	}
	s.collector.InvalidateEgress()
	s.esimMu.Lock()
	defer s.esimMu.Unlock()
	res, err := mu300.CycleRadioAndWAN(r.Context(), s.primaryAT)
	s.collector.InvalidateEgress()
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "redial": res})
}

func (s *appServer) handleSMSList(w http.ResponseWriter, r *http.Request) {
	card := r.URL.Query().Get("card")
	if s.demo {
		writeJSON(w, http.StatusOK, s.demoState.smsList(card))
		return
	}
	res, err := s.sms.List(r.Context(), card)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *appServer) handleSMSSync(w http.ResponseWriter, r *http.Request) {
	if s.demo {
		writeJSON(w, http.StatusOK, s.demoState.smsList(""))
		return
	}
	if err := s.sms.SyncNow(r.Context()); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	res, err := s.sms.List(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *appServer) handleSMSSend(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Number string `json:"number"`
		Text   string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if s.demo {
		if err := s.demoState.sendSMS(body.Number, body.Text); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if err := s.sms.Send(r.Context(), body.Number, body.Text); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *appServer) handleSMSRead(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Read *bool `json:"read"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	read := true
	if body.Read != nil {
		read = *body.Read
	}
	if s.demo {
		if err := s.demoState.markSMSRead(id, read); err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if err := s.sms.MarkRead(r.Context(), id, read); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *appServer) handleSMSAssignCard(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		ICCID string `json:"iccid"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if s.demo {
		if err := s.demoState.assignSMSCard(id, body.ICCID); err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if err := s.sms.AssignCard(id, body.ICCID); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *appServer) handleSMSDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.demo {
		if err := s.demoState.deleteSMS(id); err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if err := s.sms.Delete(r.Context(), id); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *appServer) handleProfileMSISDN(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		MSISDN string `json:"msisdn"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if s.demo {
		if err := s.demoState.setCardMSISDN(id, body.MSISDN); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if err := s.sms.SetCardMSISDN(id, body.MSISDN); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(body.MSISDN) == "" {
		// If cleared and this card is active, re-read SIM EF_MSISDN if present.
		s.sms.RefreshActiveCard(r.Context(), "")
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// demoBackend provides realistic live animated data when running outside an F50.
type demoBackend struct {
	mu          sync.Mutex
	started     time.Time
	tick        int
	plmn        string
	profiles    []euicc.ProfileInfo
	notifs      []euicc.NotificationMetadata
	messages    []mu300.SMSMessage
	cardNumbers map[string]struct {
		msisdn string
		source string
	}
}

func newDemoBackend() *demoBackend {
	return &demoBackend{
		started: time.Now(),
		plmn:    "46011",
		profiles: []euicc.ProfileInfo{
			{
				ICCID:               "8900000000000000001",
				ISDPAID:             "a0000005591010ffffffff8900001001",
				ProfileState:        euicc.ProfileStateEnabled,
				ProfileClass:        euicc.ProfileClassOperational,
				ProfileNickname:     "Travel UK",
				ServiceProviderName: "DemoTel",
				ProfileName:         "DemoTel eSIM",
				IconType:            euicc.IconTypeNull,
			},
			{
				ICCID:               "8900000000000000002",
				ISDPAID:             "a0000005591010ffffffff8900001002",
				ProfileState:        euicc.ProfileStateDisabled,
				ProfileClass:        euicc.ProfileClassOperational,
				ProfileNickname:     "SG Roam",
				ServiceProviderName: "RoamTel",
				ProfileName:         "RoamTel_001",
				IconType:            euicc.IconTypeNull,
			},
			{
				ICCID:               "8900000000000000003",
				ISDPAID:             "a0000005591010ffffffff8900001003",
				ProfileState:        euicc.ProfileStateDisabled,
				ProfileClass:        euicc.ProfileClassOperational,
				ProfileNickname:     "Backup Data",
				ServiceProviderName: "CloudSIM",
				ProfileName:         "CLOUDSIM_DATA",
				IconType:            euicc.IconTypeNull,
			},
		},
		notifs: []euicc.NotificationMetadata{
			{
				SeqNumber:                  12,
				ProfileManagementOperation: euicc.ProfileOpEnable,
				NotificationAddress:        "smdp.example.test",
				ICCID:                      "8900000000000000001",
			},
		},
		messages: []mu300.SMSMessage{
			{
				ID:           "000003",
				Dir:          "mt",
				Status:       "unread",
				Peer:         "DemoBank",
				SCTS:         time.Now().Add(-6 * time.Minute).Format("2006-01-02 15:04:05"),
				Received:     time.Now().Add(-6 * time.Minute).Unix(),
				Coding:       "ucs2",
				Body:         "【DemoBank】您的登录验证码为 482910，5 分钟内有效，请勿泄露给他人。",
				OTPCode:      "482910",
				CardICCID:    "8900000000000000001",
				CardLabel:    "Travel UK",
				CardProvider: "DemoTel",
				CardSource:   "live",
			},
			{
				ID:           "000002",
				Dir:          "mt",
				Status:       "read",
				Peer:         "RoamTel",
				SCTS:         time.Now().Add(-3 * time.Hour).Format("2006-01-02 15:04:05"),
				Received:     time.Now().Add(-3 * time.Hour).Unix(),
				Coding:       "gsm",
				Body:         "Welcome to RoamTel 5G! Your 10 GB travel data pass is now active.",
				CardICCID:    "8900000000000000002",
				CardLabel:    "SG Roam",
				CardProvider: "RoamTel",
				CardSource:   "live",
			},
			{
				ID:       "000001",
				Dir:      "mt",
				Status:   "read",
				Peer:     "+447700900123",
				SCTS:     time.Now().Add(-26 * time.Hour).Format("2006-01-02 15:04:05"),
				Received: time.Now().Add(-26 * time.Hour).Unix(),
				Coding:   "gsm",
				Body:     "Your verification code is 739204. Valid for 10 minutes.",
				OTPCode:  "739204",
				CardSource: "historical",
			},
		},
		cardNumbers: map[string]struct {
			msisdn string
			source string
		}{
			"8900000000000000001": {msisdn: "+447700900101", source: "sim"},
			"8900000000000000002": {msisdn: "+6590000102", source: "manual"},
		},
	}
}

func (d *demoBackend) snapshot() *mu300.TelemetrySnapshot {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.tick++
	t := float64(d.tick)
	rsrp := math.Round((-86.0+2.5*math.Sin(t*0.4))*10) / 10
	rsrq := math.Round((-8.2+0.8*math.Cos(t*0.3))*10) / 10
	sinr := math.Round((18.5+2.1*math.Sin(t*0.5))*10) / 10
	lteRsrp := math.Round((-92.0+1.8*math.Cos(t*0.35))*10) / 10
	lteRsrq := math.Round((-9.5+0.6*math.Sin(t*0.25))*10) / 10
	lteSinr := math.Round((13.4+1.5*math.Cos(t*0.45))*10) / 10
	rxBps := (18.5 + 14.0*math.Abs(math.Sin(t*0.6))) * 1024 * 1024 / 8
	txBps := (4.2 + 3.5*math.Abs(math.Cos(t*0.5))) * 1024 * 1024 / 8

	opName := "China Telecom (中国电信)"
	if d.plmn == "46001" {
		opName = "China Unicom (中国联通)"
	}

	return &mu300.TelemetrySnapshot{
		Timestamp:  time.Now().UnixMilli(),
		Mode:       "5G NSA",
		CFUN:       1,
		Registered: true,
		Operator: &mu300.OperatorInfo{
			Name:    opName,
			PLMN:    d.plmn,
			Act:     13,
			ActName: "5G EN-DC",
			Roaming: true,
		},
		NR: &mu300.ServingCell{
			RAT:    "NR",
			Band:   78,
			ARFCN:  627264,
			PCI:    384,
			RSRP:   &rsrp,
			RSRQ:   &rsrq,
			SINR:   &sinr,
			BW:     "100M",
			NodeID: "842109",
			CellID: "2579463431",
			TAC:    "1F0A",
			DLMCS:  new(24),
			ULMCS:  new(16),
			DLBLER: new(1.2),
			ULBLER: new(0.8),
		},
		LTE: &mu300.ServingCell{
			RAT:    "LTE",
			Band:   3,
			ARFCN:  1825,
			PCI:    142,
			RSRP:   &lteRsrp,
			RSRQ:   &lteRsrq,
			SINR:   &lteSinr,
			BW:     "20M+20M",
			NodeID: "518204",
			CellID: "49",
			TAC:    "1F0A",
			CA:     "DL_CA",
			DLMCS:  new(19),
			ULMCS:  new(14),
		},
		Neighbors: []mu300.NeighborCell{
			{RAT: "nr", Band: 78, ARFCN: 627264, PCI: 109, RSRP: -94.5, RSRQ: -10.8, SINR: new(12.1)},
			{RAT: "nr", Band: 78, ARFCN: 633984, PCI: 277, RSRP: -101.2, RSRQ: -12.4, SINR: new(7.4)},
			{RAT: "lte", Band: 3, ARFCN: 1825, PCI: 211, RSRP: -97.0, RSRQ: -11.2},
			{RAT: "lte", Band: 1, ARFCN: 100, PCI: 405, RSRP: -104.8, RSRQ: -13.1},
			{RAT: "lte", Band: 5, ARFCN: 2452, PCI: 88, RSRP: -89.4, RSRQ: -9.0},
		},
		Link: mu300.ThroughputStats{
			Interface: "sipa_eth0",
			IPv4:      []string{"10.0.0.2"},
			RXBytes:   uint64(d.tick) * 4_800_000,
			TXBytes:   uint64(d.tick) * 1_100_000,
			RXBps:     rxBps,
			TXBps:     txBps,
			Up:        true,
		},
		Egress: &mu300.EgressInfo{
			IP:        "203.0.113.42",
			IPv6:      "2001:db8:85a3::8a2e:370:7334",
			Country:   "GB",
			City:      "London",
			Org:       "Demo Telecom",
			UpdatedAt: time.Now().UnixMilli(),
		},
		LAN: mu300.LANInfo{
			Bridge:  "br-lan",
			IP:      "192.168.77.1",
			SSID:    "ZTE_F50_5G",
			Channel: 6,
			Clients: []mu300.ConnectedClient{
				{
					Hostname:   "MacBook-Pro",
					IP:         "192.168.77.200",
					MAC:        "00:00:5e:00:53:01",
					Connection: "usb",
					Interface:  "usb0",
					State:      "REACHABLE",
					DeviceType: "laptop",
					Active:     true,
				},
				{
					Hostname:   "iPhone",
					IP:         "192.168.77.218",
					MAC:        "00:00:5e:00:53:02",
					Connection: "wifi",
					Interface:  "wlan0",
					State:      "ASSOCIATED",
					DeviceType: "phone",
					SignalDBm:  new(-46),
					Active:     true,
				},
			},
		},
		System: mu300.SystemStats{
			CPUPercent:    math.Round((12.4+4.0*math.Sin(t*0.3))*10) / 10,
			MemTotalKB:    2048000,
			MemAvailKB:    1680000,
			UptimeSeconds: uint64(time.Since(d.started).Seconds()) + 43200,
			Thermals: []mu300.ThermalReading{
				{Zone: "soc-thmzone", TempC: 44.2},
				{Zone: "nr0-thmzone", TempC: 47.8},
				{Zone: "board-thmzone", TempC: 39.5},
			},
		},
		Quality:   84,
		SMSUnread: d.smsUnreadLocked(),
	}
}

func (d *demoBackend) chipInfo(se string) map[string]any {
	eid := "89049032001001234500012345678901"
	if se == "se1" {
		eid = "89049032001001234500012345678902"
	}
	return map[string]any{
		"eid": eid,
		"se":  se,
		"configuredAddresses": &euicc.ConfiguredAddresses{
			DefaultDPAddress: "smdp.io",
			RootDSAddress:    "lpa.ds.gsma.com",
		},
		"euiccInfo2": &euicc.EUICCInfo2{
			ProfileVersion:        "2.2.0",
			SVN:                   "2.2.1",
			EUICCFirmwareVer:      "5.1.0",
			TS102241Version:       "15.0.0",
			GlobalPlatformVersion: "2.3.0",
			EUICCCategory:         "mediumEuicc",
			SASAccreditationNumber: "WT-DEMO-01",
			ExtCardResource: euicc.ExtCardResource{
				InstalledApplication:  3,
				FreeNonVolatileMemory: 169984,
				FreeVolatileMemory:    14336,
			},
			RSPCapability: []string{"additionalProfile", "crlSupport", "rpmSupport"},
		},
	}
}

func (d *demoBackend) profilesList() []euicc.ProfileInfo {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]euicc.ProfileInfo, len(d.profiles))
	copy(out, d.profiles)
	return out
}

func (d *demoBackend) enableProfile(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	found := false
	for i := range d.profiles {
		if d.profiles[i].ICCID == id || d.profiles[i].ISDPAID == id {
			d.profiles[i].ProfileState = euicc.ProfileStateEnabled
			found = true
		} else {
			d.profiles[i].ProfileState = euicc.ProfileStateDisabled
		}
	}
	if !found {
		return errors.New("profile not found")
	}
	return nil
}

func (d *demoBackend) disableProfile(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.profiles {
		if d.profiles[i].ICCID == id || d.profiles[i].ISDPAID == id {
			d.profiles[i].ProfileState = euicc.ProfileStateDisabled
			return nil
		}
	}
	return errors.New("profile not found")
}

func (d *demoBackend) deleteProfile(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.profiles {
		if d.profiles[i].ICCID == id || d.profiles[i].ISDPAID == id {
			if d.profiles[i].ProfileState == euicc.ProfileStateEnabled {
				return errors.New("cannot delete enabled profile")
			}
			d.profiles = append(d.profiles[:i], d.profiles[i+1:]...)
			return nil
		}
	}
	return errors.New("profile not found")
}

func (d *demoBackend) setNickname(id, nick string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.profiles {
		if d.profiles[i].ICCID == id || d.profiles[i].ISDPAID == id {
			d.profiles[i].ProfileNickname = nick
			return nil
		}
	}
	return errors.New("profile not found")
}

func (d *demoBackend) notificationsList() []euicc.NotificationMetadata {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]euicc.NotificationMetadata, len(d.notifs))
	copy(out, d.notifs)
	return out
}

func (d *demoBackend) removeNotification(seq uint64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	kept := d.notifs[:0]
	for _, n := range d.notifs {
		if n.SeqNumber != seq {
			kept = append(kept, n)
		}
	}
	d.notifs = kept
}

func (d *demoBackend) operators() []mu300.NetworkOperatorOption {
	return []mu300.NetworkOperatorOption{
		{Status: 2, StatusName: "current", LongName: "China Telecom", ShortName: "CT", PLMN: "46011", Act: 13, ActName: "5G EN-DC"},
		{Status: 1, StatusName: "available", LongName: "China Unicom", ShortName: "CU", PLMN: "46001", Act: 7, ActName: "4G LTE"},
		{Status: 3, StatusName: "forbidden", LongName: "China Mobile", ShortName: "CMCC", PLMN: "46000", Act: 7, ActName: "4G LTE"},
	}
}

func (d *demoBackend) selectOperator(auto bool, plmn string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if auto || plmn == "" {
		d.plmn = "46011"
		return
	}
	d.plmn = plmn
}

func (d *demoBackend) smsUnreadLocked() int {
	n := 0
	for _, m := range d.messages {
		if m.Dir == "mt" && m.Status == "unread" {
			n++
		}
	}
	return n
}

func (d *demoBackend) smsList(filterCard string) *mu300.SMSListResponse {
	d.mu.Lock()
	defer d.mu.Unlock()

	known := make([]mu300.SMSCardMeta, 0, len(d.profiles))
	byICCID := make(map[string]mu300.SMSCardMeta, len(d.profiles))
	var active *mu300.SMSCardMeta
	for _, p := range d.profiles {
		label := p.ProfileNickname
		if label == "" {
			label = p.ProfileName
		}
		cn := d.cardNumbers[p.ICCID]
		meta := mu300.SMSCardMeta{
			ICCID:        p.ICCID,
			Nickname:     p.ProfileNickname,
			Provider:     p.ServiceProviderName,
			ProfileName:  p.ProfileName,
			Label:        label,
			MSISDN:       cn.msisdn,
			MSISDNSource: cn.source,
		}
		known = append(known, meta)
		byICCID[p.ICCID] = meta
		if p.ProfileState == euicc.ProfileStateEnabled {
			c := meta
			active = &c
		}
	}

	out := make([]mu300.SMSMessage, 0, len(d.messages))
	for _, m := range d.messages {
		if m.CardICCID != "" {
			if c, ok := byICCID[m.CardICCID]; ok {
				m.CardLabel = c.Label
				m.CardProvider = c.Provider
				m.CardMSISDN = c.MSISDN
			}
		}
		if filterCard == "untagged" && m.CardICCID != "" {
			continue
		}
		if filterCard != "" && filterCard != "untagged" && m.CardICCID != filterCard {
			continue
		}
		out = append(out, m)
	}
	return &mu300.SMSListResponse{
		Messages:    out,
		UnreadCount: d.smsUnreadLocked(),
		TotalCount:  len(d.messages),
		ActiveCard:  active,
		KnownCards:  known,
		Storage:     &mu300.SMSStorageInfo{Store: "SM", Used: 0, Total: 10},
	}
}

func (d *demoBackend) markSMSRead(id string, read bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.messages {
		if d.messages[i].ID == id {
			if read {
				d.messages[i].Status = "read"
			} else {
				d.messages[i].Status = "unread"
			}
			return nil
		}
	}
	return errors.New("sms not found")
}

func (d *demoBackend) assignSMSCard(id, iccid string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.messages {
		if d.messages[i].ID == id {
			d.messages[i].CardICCID = iccid
			if iccid == "" {
				d.messages[i].CardLabel = ""
				d.messages[i].CardProvider = ""
				d.messages[i].CardSource = "historical"
			} else {
				d.messages[i].CardSource = "manual"
			}
			return nil
		}
	}
	return errors.New("sms not found")
}

func (d *demoBackend) deleteSMS(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.messages {
		if d.messages[i].ID == id {
			d.messages = append(d.messages[:i], d.messages[i+1:]...)
			return nil
		}
	}
	return errors.New("sms not found")
}

func (d *demoBackend) sendSMS(number, text string) error {
	number = strings.TrimSpace(number)
	text = strings.TrimSpace(text)
	if number == "" || text == "" {
		return errors.New("number and text are required")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var activeICCID, activeLabel, activeProv string
	for _, p := range d.profiles {
		if p.ProfileState == euicc.ProfileStateEnabled {
			activeICCID = p.ICCID
			activeLabel = p.ProfileNickname
			if activeLabel == "" {
				activeLabel = p.ProfileName
			}
			activeProv = p.ServiceProviderName
			break
		}
	}
	nextID := fmt.Sprintf("%06d", len(d.messages)+1)
	msg := mu300.SMSMessage{
		ID:           nextID,
		Dir:          "mo",
		Status:       "sent",
		Peer:         number,
		SCTS:         time.Now().Format("2006-01-02 15:04:05"),
		Received:     time.Now().Unix(),
		Coding:       "ucs2",
		Body:         text,
		CardICCID:    activeICCID,
		CardLabel:    activeLabel,
		CardProvider: activeProv,
		CardSource:   "sent",
	}
	d.messages = append([]mu300.SMSMessage{msg}, d.messages...)
	return nil
}

func (d *demoBackend) cardMetaMap() map[string]mu300.SMSCardMeta {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make(map[string]mu300.SMSCardMeta, len(d.profiles))
	for _, p := range d.profiles {
		label := p.ProfileNickname
		if label == "" {
			label = p.ProfileName
		}
		cn := d.cardNumbers[p.ICCID]
		out[p.ICCID] = mu300.SMSCardMeta{
			ICCID:        p.ICCID,
			Nickname:     p.ProfileNickname,
			Provider:     p.ServiceProviderName,
			ProfileName:  p.ProfileName,
			Label:        label,
			MSISDN:       cn.msisdn,
			MSISDNSource: cn.source,
		}
	}
	return out
}

func (d *demoBackend) setCardMSISDN(iccid, msisdn string) error {
	norm, err := mu300.NormalizeMSISDN(msisdn)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if norm == "" {
		delete(d.cardNumbers, iccid)
		return nil
	}
	d.cardNumbers[iccid] = struct {
		msisdn string
		source string
	}{msisdn: norm, source: "manual"}
	return nil
}
