package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	webui "dnsmasq-webui"
	"dnsmasq-webui/internal/api"
	"dnsmasq-webui/internal/appconfig"
	"dnsmasq-webui/internal/confparser"
	"dnsmasq-webui/internal/journal"
	"dnsmasq-webui/internal/leases"
	"dnsmasq-webui/internal/service"
	"dnsmasq-webui/internal/stats"
)

func main() {
	cfg := appconfig.LoadFromFlagsAndEnv()

	confMgr := confparser.NewManager(cfg.ConfPath, cfg.LockFile, cfg.DnsmasqBin, cfg.MockMode)
	if err := confMgr.EnsureMockConfig(); err != nil {
		log.Fatalf("failed to initialize mock config: %v", err)
	}

	leaseReader := leases.NewReader(cfg.LeaseFile, cfg.MockMode)
	if err := leaseReader.EnsureMockLeases(); err != nil {
		log.Fatalf("failed to initialize mock leases: %v", err)
	}

	statsEng := stats.NewEngine(cfg.RingCapacity)
	svcCtrl := service.NewController(cfg.ServiceName, cfg.DnsmasqBin, cfg.MockMode)
	logHub := api.NewLogHub()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	collector := journal.NewCollector(
		cfg.ServiceName,
		cfg.WarmupWindow,
		cfg.MockMode,
		statsEng,
		leaseReader.LookupHost,
		logHub.Broadcast,
	)
	collector.Start(ctx)

	staticFS, err := webui.DistFS()
	if err != nil {
		log.Printf("warning: embedded web/dist not available: %v", err)
		staticFS = nil
	}

	apiSrv := api.NewServer(confMgr, statsEng, leaseReader, svcCtrl, logHub, cfg.AuthPassword)
	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           apiSrv.Router(staticFS),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("Dnsmasq WebUI listening on %s (mock=%v, conf=%s)", cfg.ListenAddr, cfg.MockMode, cfg.ConfPath)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down gracefully...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = httpSrv.Shutdown(shutdownCtx)
}
