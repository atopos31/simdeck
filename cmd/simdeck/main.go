package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/atopos31/simdeck/pkg/euicc"
	"github.com/atopos31/simdeck/pkg/mu300"
)

var version = "0.1.0-dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "probe" {
		if err := runProbe(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "probe failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	var (
		listenAddr = flag.String("listen", ":8090", "HTTP listen address")
		atDir      = flag.String("at-dir", mu300.DefaultATDir, "primary mu300-atd IPC directory")
		netIface   = flag.String("iface", "sipa_eth0", "cellular WAN network interface")
		smsPool    = flag.String("sms-pool", mu300.DefaultSMSPoolDir, "mu300-smsd persistent SMS pool directory")
		smsMeta    = flag.String("sms-meta", mu300.DefaultSMSMetaPath, "SimDeck SMS card attribution metadata file")
		demoMode   = flag.Bool("demo", false, "run with realistic simulated F50 eSIM + 5G/LTE telemetry")
		showVer    = flag.Bool("version", false, "print version and exit")
	)
	flag.Parse()

	if *showVer {
		fmt.Printf("simdeck %s\n", version)
		return
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	app := newAppServer(*atDir, *netIface, *smsPool, *smsMeta, *demoMode)
	mux := app.routes()

	srv := &http.Server{
		Addr:              *listenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app.startBackground(ctx)

	go func() {
		slog.Info("simdeck starting", "version", version, "listen", *listenAddr, "atDir", *atDir, "demo", app.demo)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("simdeck shutting down")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}

// runProbe performs a strictly read-only hardware verification against mu300-atd
// (GetEID, GetEUICCInfo2, GetProfilesInfo, ListNotification, TelemetrySnapshot).
func runProbe(args []string) error {
	fs := flag.NewFlagSet("probe", flag.ExitOnError)
	atDir := fs.String("at-dir", mu300.DefaultATDir, "primary mu300-atd directory")
	seSlot := fs.String("se", "default", "eUICC ISD-R target: default, se0, se1")
	_ = fs.Parse(args)

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	primaryAT := mu300.NewATDClient(*atDir)
	telAT := mu300.NewATDClient(mu300.ResolveTelemetryDir(*atDir))

	aid := resolveAID(*seSlot)
	client := euicc.NewClient(mu300.NewATAPDUTransport(primaryAT), euicc.WithAID(aid))
	if err := client.Init(ctx); err != nil {
		return fmt.Errorf("init euicc: %w", err)
	}
	defer client.Close(context.Background())

	eid, err := client.ES10cGetEID(ctx)
	if err != nil {
		return fmt.Errorf("get eid: %w", err)
	}
	info2, err := client.ES10cExGetEUICCInfo2(ctx)
	if err != nil {
		return fmt.Errorf("get euiccInfo2: %w", err)
	}
	addrs, _ := client.ES10aGetEuiccConfiguredAddresses(ctx)
	profiles, err := client.ES10cGetProfilesInfo(ctx)
	if err != nil {
		return fmt.Errorf("get profiles: %w", err)
	}
	notifs, err := client.ES10bListNotification(ctx)
	if err != nil {
		return fmt.Errorf("list notifications: %w", err)
	}

	collector := mu300.NewTelemetryCollector(telAT, "sipa_eth0")
	snap, _ := collector.Collect(ctx)

	out := map[string]any{
		"eid":                 eid,
		"configuredAddresses": addrs,
		"euiccInfo2":          info2,
		"profiles":            profiles,
		"notifications":       notifs,
		"telemetry":           snap,
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func resolveAID(se string) []byte {
	switch se {
	case "se0":
		return mu300.ESTKSE0AID
	case "se1":
		return mu300.ESTKSE1AID
	default:
		return euicc.DefaultISDRAID
	}
}
