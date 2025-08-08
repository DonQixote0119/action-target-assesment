package monitor

import (
    "sync"
    "time"

    ping "github.com/go-ping/ping"
)

type HostMetrics struct {
    Host        string        `json:"host"`
    Sent        int64         `json:"sent"`
    Received    int64         `json:"received"`
    PacketLoss  float64       `json:"packetLoss"`
    LastRTT     time.Duration `json:"lastRtt"`
    AverageRTT  time.Duration `json:"avgRtt"`
    MinRTT      time.Duration `json:"minRtt"`
    MaxRTT      time.Duration `json:"maxRtt"`
    Online      bool          `json:"online"`
    LastChange  time.Time     `json:"lastChange"`
}

type Monitor struct {
    hosts       []string
    interval    time.Duration
    timeout     time.Duration
    historySize int

    mu       sync.RWMutex
    metrics  map[string]*HostMetrics
    notifies map[chan map[string]HostMetrics]struct{}
}

func NewMonitor(hosts []string, interval time.Duration, timeout time.Duration, historySize int) *Monitor {
    m := &Monitor{
        hosts:       hosts,
        interval:    interval,
        timeout:     timeout,
        historySize: historySize,
        metrics:     make(map[string]*HostMetrics),
        notifies:    make(map[chan map[string]HostMetrics]struct{}),
    }
    for _, h := range hosts {
        m.metrics[h] = &HostMetrics{Host: h, MinRTT: 0}
    }
    return m
}

func (m *Monitor) Start() {
    for _, host := range m.hosts {
        h := host
        go m.loop(h)
    }
}

func (m *Monitor) loop(host string) {
    ticker := time.NewTicker(m.interval)
    defer ticker.Stop()
    for {
        m.pingOnce(host)
        <-ticker.C
    }
}

func (m *Monitor) pingOnce(host string) {
    pinger, err := ping.NewPinger(host)
    if err != nil {
        m.updateFailure(host)
        return
    }
    pinger.Count = 1
    pinger.Timeout = m.timeout
    // Try unprivileged first, works without root
    pinger.SetPrivileged(false)
    if err := pinger.Run(); err != nil {
        // As a fallback, try privileged in case CAP_NET_RAW is available
        pinger.SetPrivileged(true)
        _ = pinger.Run()
    }
    stats := pinger.Statistics()
    if stats == nil {
        m.updateFailure(host)
        return
    }
    if stats.PacketsRecv == 0 {
        m.updateFailure(host)
        return
    }
    rtt := stats.AvgRtt
    m.mu.Lock()
    hm := m.ensure(host)
    hm.Sent++
    hm.Received++
    hm.LastRTT = rtt
    if hm.MinRTT == 0 || rtt < hm.MinRTT {
        hm.MinRTT = rtt
    }
    if rtt > hm.MaxRTT {
        hm.MaxRTT = rtt
    }
    // Exponential moving average for stability
    if hm.AverageRTT == 0 {
        hm.AverageRTT = rtt
    } else {
        hm.AverageRTT = time.Duration(0.8*float64(hm.AverageRTT) + 0.2*float64(rtt))
    }
    prevOnline := hm.Online
    hm.Online = true
    hm.PacketLoss = loss(hm.Sent, hm.Received)
    if prevOnline != hm.Online {
        hm.LastChange = time.Now()
    }
    snapshot := m.snapshotLocked()
    m.mu.Unlock()
    m.broadcast(snapshot)
}

func (m *Monitor) updateFailure(host string) {
    m.mu.Lock()
    hm := m.ensure(host)
    hm.Sent++
    prevOnline := hm.Online
    hm.Online = false
    hm.PacketLoss = loss(hm.Sent, hm.Received)
    if prevOnline != hm.Online {
        hm.LastChange = time.Now()
    }
    snapshot := m.snapshotLocked()
    m.mu.Unlock()
    m.broadcast(snapshot)
}

func (m *Monitor) ensure(host string) *HostMetrics {
    hm, ok := m.metrics[host]
    if !ok {
        hm = &HostMetrics{Host: host}
        m.metrics[host] = hm
    }
    return hm
}

func loss(sent, recv int64) float64 {
    if sent == 0 {
        return 0
    }
    missed := sent - recv
    if missed < 0 {
        missed = 0
    }
    return float64(missed) / float64(sent) * 100
}

func (m *Monitor) Snapshot() map[string]HostMetrics {
    m.mu.RLock()
    defer m.mu.RUnlock()
    return m.snapshotLocked()
}

func (m *Monitor) snapshotLocked() map[string]HostMetrics {
    out := make(map[string]HostMetrics, len(m.metrics))
    for k, v := range m.metrics {
        out[k] = *v
    }
    return out
}

func (m *Monitor) Subscribe() (chan map[string]HostMetrics, func()) {
    ch := make(chan map[string]HostMetrics, 4)
    m.mu.Lock()
    m.notifies[ch] = struct{}{}
    m.mu.Unlock()
    // push initial snapshot
    ch <- m.Snapshot()
    return ch, func() {
        m.mu.Lock()
        delete(m.notifies, ch)
        close(ch)
        m.mu.Unlock()
    }
}

func (m *Monitor) broadcast(s map[string]HostMetrics) {
    m.mu.RLock()
    defer m.mu.RUnlock()
    for ch := range m.notifies {
        select {
        case ch <- s:
        default:
            // drop if slow consumer
        }
    }
}


