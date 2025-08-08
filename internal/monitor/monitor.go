package monitor

import (
	"context"
	"sync"
	"time"

	ping "github.com/go-ping/ping"
)

type HostMetrics struct {
	Host       string        `json:"host"`
	Sent       int64         `json:"sent"`
	Received   int64         `json:"received"`
	PacketLoss float64       `json:"packetLoss"`
	LastRTT    time.Duration `json:"lastRtt"`
	AverageRTT time.Duration `json:"avgRtt"`
	MinRTT     time.Duration `json:"minRtt"`
	MaxRTT     time.Duration `json:"maxRtt"`
	Online     bool          `json:"online"`
	LastChange time.Time     `json:"lastChange"`
}

type Monitor struct {
	hosts         []string
	interval      time.Duration
	timeout       time.Duration
	historySize   int
	upThreshold   int
	downThreshold int

	ctx    context.Context
	cancel context.CancelFunc

	mu       sync.RWMutex
	metrics  map[string]*HostMetrics
	notifies map[chan map[string]HostMetrics]struct{}
	windows  map[string]*resultWindow
}

func NewMonitor(hosts []string, interval time.Duration, timeout time.Duration, historySize int, upThreshold int, downThreshold int) *Monitor {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Monitor{
		hosts:         hosts,
		interval:      interval,
		timeout:       timeout,
		historySize:   historySize,
		upThreshold:   upThreshold,
		downThreshold: downThreshold,
		ctx:           ctx,
		cancel:        cancel,
		metrics:       make(map[string]*HostMetrics),
		notifies:      make(map[chan map[string]HostMetrics]struct{}),
		windows:       make(map[string]*resultWindow),
	}
	for _, h := range hosts {
		m.metrics[h] = &HostMetrics{Host: h, MinRTT: 0}
		m.windows[h] = newResultWindow(historySize)
	}
	return m
}

func (m *Monitor) Start() {
	for _, host := range m.hosts {
		h := host
		go m.loop(h)
	}
}

func (m *Monitor) Stop() {
	m.cancel()
}

func (m *Monitor) loop(host string) {
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		default:
			m.pingOnce(host)
		}
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
		}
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
	// Update rolling window
	win := m.ensureWindow(host)
	win.push(true)

	prevOnline := hm.Online
	hm.PacketLoss = win.lossPercent()
	hm.Online = m.evaluateOnline(win, prevOnline, true)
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
	// Update rolling window
	win := m.ensureWindow(host)
	win.push(false)

	prevOnline := hm.Online
	hm.PacketLoss = win.lossPercent()
	hm.Online = m.evaluateOnline(win, prevOnline, false)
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

func (m *Monitor) ensureWindow(host string) *resultWindow {
	w, ok := m.windows[host]
	if !ok {
		w = newResultWindow(m.historySize)
		m.windows[host] = w
	}
	return w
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

// evaluateOnline decides online status based on configured thresholds and recent window.
// If thresholds are zero, fallback to success/failure toggling.
func (m *Monitor) evaluateOnline(w *resultWindow, prevOnline bool, lastSuccess bool) bool {
	if m.upThreshold <= 0 && m.downThreshold <= 0 {
		return lastSuccess
	}
	// If enough successes recently, mark up
	if m.upThreshold > 0 && w.successes() >= m.upThreshold {
		return true
	}
	// If enough failures recently, mark down
	if m.downThreshold > 0 && w.failures() >= m.downThreshold {
		return false
	}
	// Otherwise keep previous state
	return prevOnline
}

// resultWindow tracks last N success/failure results
type resultWindow struct {
	buf   []bool
	size  int
	head  int
	count int
	succ  int
}

func newResultWindow(n int) *resultWindow {
	if n <= 0 {
		n = 1
	}
	return &resultWindow{buf: make([]bool, n), size: n}
}

func (w *resultWindow) push(success bool) {
	if w.count < w.size {
		// not full yet
		if success {
			w.succ++
		}
		w.buf[w.head] = success
		w.head = (w.head + 1) % w.size
		w.count++
		return
	}
	// full: evict oldest
	oldest := w.buf[w.head]
	if oldest {
		w.succ--
	}
	w.buf[w.head] = success
	if success {
		w.succ++
	}
	w.head = (w.head + 1) % w.size
}

func (w *resultWindow) successes() int { return w.succ }
func (w *resultWindow) failures() int  { return w.count - w.succ }
func (w *resultWindow) lossPercent() float64 {
	if w.count == 0 {
		return 0
	}
	return float64(w.failures()) / float64(w.count) * 100
}
