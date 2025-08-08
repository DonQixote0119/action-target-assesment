package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/DonQixote0119/action-target-assessment/internal/config"
	"github.com/DonQixote0119/action-target-assessment/internal/monitor"
	"github.com/DonQixote0119/action-target-assessment/internal/server"
)

func main() {
	var (
		hostsFlag    string
		portFlag     int
		bindFlag     string
		intervalFlag time.Duration
		timeoutFlag  time.Duration
		historyFlag  int
		upThrFlag    int
		downThrFlag  int
		logUpdates   bool
		configPath   string
	)

	flag.StringVar(&hostsFlag, "hosts", "", "Comma-separated list of hosts to monitor (e.g. 8.8.8.8,1.1.1.1,example.com)")
	flag.IntVar(&portFlag, "port", 8080, "Port for the web UI server")
	flag.StringVar(&bindFlag, "bind", "0.0.0.0", "Bind address (use 127.0.0.1 to restrict to localhost)")
	flag.DurationVar(&intervalFlag, "interval", time.Second, "Ping interval (e.g. 500ms, 1s, 2s)")
	flag.DurationVar(&timeoutFlag, "timeout", time.Second*2, "Per-ping timeout")
	flag.IntVar(&historyFlag, "history", 100, "Number of most recent pings to keep for packet-loss calculation")
	flag.IntVar(&upThrFlag, "up-threshold", 3, "Mark host UP if at least this many recent successes in window")
	flag.IntVar(&downThrFlag, "down-threshold", 3, "Mark host DOWN if at least this many recent failures in window")
	flag.BoolVar(&logUpdates, "log-updates", false, "Log per-host updates in realtime to stdout")
	flag.StringVar(&configPath, "config", "", "Optional YAML config file path")
	flag.Parse()

	cfg := config.Config{}
	if configPath != "" {
		fileCfg, err := config.Load(configPath)
		if err != nil {
			log.Fatalf("failed to load config: %v", err)
		}
		cfg = *fileCfg
	}

	// Override config with flags if provided
	if hostsFlag != "" {
		cfg.Hosts = parseHosts(hostsFlag)
	}
	if portFlag != 0 {
		cfg.Port = portFlag
	}
	if intervalFlag != 0 {
		cfg.Interval = intervalFlag
	}
	if timeoutFlag != 0 {
		cfg.Timeout = timeoutFlag
	}
	if historyFlag != 0 {
		cfg.History = historyFlag
	}
	if upThrFlag != 0 {
		cfg.UpThreshold = upThrFlag
	}
	if downThrFlag != 0 {
		cfg.DownThreshold = downThrFlag
	}

	// Reasonable defaults if still unset
	if len(cfg.Hosts) == 0 {
		// Provide some sensible defaults; user should override in real usage
		cfg.Hosts = []string{"1.1.1.1", "8.8.8.8", "example.com"}
	}
	if cfg.Port == 0 {
		cfg.Port = 8080
	}
	if cfg.Interval == 0 {
		cfg.Interval = time.Second
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 2 * time.Second
	}
	if cfg.History == 0 {
		cfg.History = 100
	}
	if cfg.UpThreshold == 0 {
		cfg.UpThreshold = 3
	}
	if cfg.DownThreshold == 0 {
		cfg.DownThreshold = 3
	}

	log.Printf("Starting ActionTarget with hosts=%v, bind=%s, port=%d, interval=%s, timeout=%s, history=%d, upThr=%d, downThr=%d", cfg.Hosts, bindFlag, cfg.Port, cfg.Interval, cfg.Timeout, cfg.History, cfg.UpThreshold, cfg.DownThreshold)

	if cfg.Timeout >= cfg.Interval {
		log.Printf("warning: timeout (%s) >= interval (%s); consider lowering timeout or increasing interval", cfg.Timeout, cfg.Interval)
	}

	mon := monitor.NewMonitor(cfg.Hosts, cfg.Interval, cfg.Timeout, cfg.History, cfg.UpThreshold, cfg.DownThreshold)
	mon.Start()

	if logUpdates {
		go func() {
			updates, cancel := mon.Subscribe()
			defer cancel()
			for snap := range updates {
				for _, m := range snap {
					status := "DOWN"
					if m.Online {
						status = "UP"
					}
					log.Printf("host=%s status=%s rtt_ms=%.2f loss=%.1f%% sent=%d recv=%d", m.Host, status, float64(m.LastRTT.Microseconds())/1000.0, m.PacketLoss, m.Sent, m.Received)
				}
			}
		}()
	}

	srv := server.NewServer(mon)
	addr := fmt.Sprintf("%s:%d", bindFlag, cfg.Port)
	if err := srv.ListenAndServe(addr); err != nil {
		log.Printf("server exited: %v", err)
		os.Exit(1)
	}
}

func parseHosts(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		v := strings.TrimSpace(p)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}
