const tableBody = document.querySelector('#metricsTable tbody');
const cards = document.getElementById('cards');

let hosts = [];
let latencyChart, lossChart;
let chartInitialized = false;
const maxPoints = 120; // ~2 min at 1s updates
const latencySeries = {}; // host -> data array
const lossSeries = {}; // host -> data array

function initCharts() {
  const latencyCtx = document.getElementById('latencyChart').getContext('2d');
  const lossCtx = document.getElementById('lossChart').getContext('2d');

  const datasetsLatency = hosts.map((h, idx) => ({
    label: h,
    data: [],
    borderColor: palette(idx),
    backgroundColor: 'transparent',
    tension: 0.25,
  }));
  const datasetsLoss = hosts.map((h, idx) => ({
    label: h,
    data: [],
    borderColor: palette(idx),
    backgroundColor: 'transparent',
    tension: 0.25,
  }));

  latencyChart = new Chart(latencyCtx, {
    type: 'line',
    data: { labels: [], datasets: datasetsLatency },
    options: { scales: { y: { title: { display: true, text: 'ms' } } }, animation: false, plugins: { legend: { position: 'bottom' } } }
  });
  lossChart = new Chart(lossCtx, {
    type: 'line',
    data: { labels: [], datasets: datasetsLoss },
    options: { scales: { y: { title: { display: true, text: '%' }, min: 0, max: 100 } }, animation: false, plugins: { legend: { position: 'bottom' } } }
  });
  chartInitialized = true;
}

function palette(i) {
  const colors = ['#61dafb','#ff9f40','#4bc0c0','#9966ff','#ff6384','#36a2eb','#ffd166','#06d6a0','#ef476f','#a8dadc'];
  return colors[i % colors.length];
}

function updateUI(snapshot) {
  hosts = Object.keys(snapshot).sort();
  if (!chartInitialized) {
    initCharts();
    hosts.forEach(h => { latencySeries[h] = []; lossSeries[h] = []; });
    renderCards(snapshot);
  }

  // Update table
  tableBody.innerHTML = '';
  hosts.forEach(h => {
    const m = snapshot[h];
    const tr = document.createElement('tr');
    tr.innerHTML = `
      <td>${m.host}</td>
      <td><span class="badge ${m.online ? 'up' : 'down'}">${m.online ? 'UP' : 'DOWN'}</span></td>
      <td>${formatDurationMs(m.lastRtt)}</td>
      <td>${formatDurationMs(m.avgRtt)}</td>
      <td>${formatDurationMs(m.minRtt)}</td>
      <td>${formatDurationMs(m.maxRtt)}</td>
      <td>${m.sent}</td>
      <td>${m.received}</td>
      <td>${m.packetLoss.toFixed(1)}%</td>
      <td>${formatTime(m.lastChange)}</td>
    `;
    tableBody.appendChild(tr);
  });

  // Update charts
  const ts = new Date().toLocaleTimeString();
  latencyChart.data.labels.push(ts);
  lossChart.data.labels.push(ts);
  if (latencyChart.data.labels.length > maxPoints) {
    latencyChart.data.labels.shift();
    lossChart.data.labels.shift();
  }
  hosts.forEach((h, idx) => {
    const m = snapshot[h];
    latencySeries[h].push(durationToMs(m.lastRtt));
    lossSeries[h].push(m.packetLoss);
    if (latencySeries[h].length > maxPoints) latencySeries[h].shift();
    if (lossSeries[h].length > maxPoints) lossSeries[h].shift();
    latencyChart.data.datasets[idx].data = latencySeries[h];
    lossChart.data.datasets[idx].data = lossSeries[h];
  });
  latencyChart.update('none');
  lossChart.update('none');
  renderCards(snapshot);
}

function renderCards(snapshot) {
  cards.innerHTML = '';
  hosts.forEach(h => {
    const m = snapshot[h];
    const card = document.createElement('div');
    card.className = 'card';
    card.innerHTML = `
      <div class="card-header">
        <div class="card-host">${m.host}</div>
        <div class="badge ${m.online ? 'up' : 'down'}">${m.online ? 'UP' : 'DOWN'}</div>
      </div>
      <div class="card-body">
        <div class="metric"><span>RTT</span><strong>${formatDurationMs(m.lastRtt)}</strong></div>
        <div class="metric"><span>Loss</span><strong>${m.packetLoss.toFixed(1)}%</strong></div>
        <div class="metric"><span>Avg</span><strong>${formatDurationMs(m.avgRtt)}</strong></div>
        <div class="metric"><span>Sent</span><strong>${m.sent}</strong></div>
        <div class="metric"><span>Recv</span><strong>${m.received}</strong></div>
      </div>
    `;
    cards.appendChild(card);
  });
}

function formatDurationMs(dur) {
  const ms = durationToMs(dur);
  if (ms === 0) return '—';
  return `${ms.toFixed(1)} ms`;
}

function durationToMs(dur) {
  // dur is serialized as nanoseconds by Go's json for time.Duration
  return dur / 1e6;
}

function formatTime(ts) {
  if (!ts) return '—';
  const d = new Date(ts);
  if (isNaN(d.getTime())) return '—';
  return d.toLocaleString();
}

function start() {
  const ev = new EventSource('/events');
  ev.onmessage = (e) => {
    const data = JSON.parse(e.data);
    updateUI(data);
  };
  ev.onerror = () => {
    console.warn('SSE disconnected, retrying...');
  };
}

document.addEventListener('DOMContentLoaded', start);


