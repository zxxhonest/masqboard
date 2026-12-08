<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { EChartsOption } from 'echarts'
import { Activity, Clock, Cpu, Gauge, Network, RefreshCw, ShieldCheck } from 'lucide-vue-next'
import EChartBox from '@/components/EChartBox.vue'
import { currentLocale, t } from '@/i18n'
import { useDnsmasqStore } from '@/stores/dnsmasq'
import type { TimeRange } from '@/types/dnsmasq'

const store = useDnsmasqStore()
const range = ref<TimeRange>(store.dashboardRange)
let refreshTimer: ReturnType<typeof setInterval> | null = null

const ranges = computed<Array<{ value: TimeRange; label: string }>>(() => [
  { value: '15m', label: t('dash.range15m') },
  { value: '1h', label: t('dash.range1h') },
  { value: '6h', label: t('dash.range6h') },
  { value: '24h', label: t('dash.range24h') }
])

const overview = computed(() => store.dashboardOverview)
const series = computed(() => store.dashboardSeries)

onMounted(() => {
  store.loadDashboard(range.value)
  refreshTimer = setInterval(() => {
    if (!store.authRequired) {
      store.loadDashboard(range.value)
    }
  }, 5000)
})

onBeforeUnmount(() => {
  if (refreshTimer) clearInterval(refreshTimer)
})

watch(range, (val) => {
  store.loadDashboard(val)
})

function formatUptime(sec: number): string {
  if (sec <= 0) return currentLocale.value === 'zh' ? '0分' : '0m'
  const d = Math.floor(sec / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const m = Math.floor((sec % 3600) / 60)
  if (currentLocale.value === 'en') {
    return d > 0 ? `${d}d ${h}h ${m}m` : `${h}h ${m}m`
  }
  return d > 0 ? `${d}天 ${h}小时 ${m}分` : `${h}小时 ${m}分`
}

const statusChartOption = computed<EChartsOption>(() => {
  const _lang = currentLocale.value
  void _lang
  const s = overview.value.statusDistribution
  return {
    tooltip: { trigger: 'item', formatter: '{b}: {c} ({d}%)' },
    legend: { bottom: 0, type: 'scroll', textStyle: { fontSize: 12, color: '#475569' } },
    series: [
      {
        name: t('dash.statusDistTitle'),
        type: 'pie',
        radius: ['48%', '74%'],
        center: ['50%', '44%'],
        avoidLabelOverlap: true,
        itemStyle: { borderRadius: 5, borderColor: '#fff', borderWidth: 2 },
        label: { show: false },
        data: [
          { value: s.cached, name: t('dash.pie.cached'), itemStyle: { color: '#10b981' } },
          { value: s.upstream, name: t('dash.pie.upstream'), itemStyle: { color: '#3b82f6' } },
          { value: s.local, name: t('dash.pie.local'), itemStyle: { color: '#06b6d4' } },
          { value: s.nxdomain, name: t('dash.pie.nxdomain'), itemStyle: { color: '#f59e0b' } },
          { value: s.blocked, name: t('dash.pie.blocked'), itemStyle: { color: '#8b5cf6' } },
          { value: s.failed + s.timeout, name: t('dash.pie.failed'), itemStyle: { color: '#ef4444' } }
        ]
      }
    ]
  }
})

const latencyChartOption = computed<EChartsOption>(() => {
  const _lang = currentLocale.value
  void _lang
  const buckets = overview.value.latency.buckets
  return {
    tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
    grid: { left: 48, right: 16, top: 20, bottom: 32 },
    xAxis: {
      type: 'category',
      data: buckets.map((b) => b.label),
      axisLabel: { color: '#64748b', fontSize: 11.5 }
    },
    yAxis: {
      type: 'value',
      splitLine: { lineStyle: { color: '#f1f5f9' } },
      axisLabel: { color: '#64748b', fontSize: 11.5 }
    },
    series: [
      {
        name: t('dash.chart.queryCount'),
        type: 'bar',
        barMaxWidth: 36,
        itemStyle: {
          borderRadius: [5, 5, 0, 0],
          color: (params: { dataIndex: number }) => {
            const palette = ['#10b981', '#22c55e', '#3b82f6', '#6366f1', '#f59e0b', '#f97316', '#ef4444']
            return palette[params.dataIndex] || '#3b82f6'
          }
        },
        data: buckets.map((b) => b.count)
      }
    ]
  }
})

const trendChartOption = computed<EChartsOption>(() => {
  const _lang = currentLocale.value
  void _lang
  const pts = series.value
  return {
    tooltip: { trigger: 'axis' },
    legend: { top: 0, left: 'center', textStyle: { fontSize: 12, color: '#475569' } },
    grid: { left: 46, right: 54, top: 42, bottom: 26 },
    xAxis: {
      type: 'category',
      data: pts.map((p) => p.time),
      axisLabel: { color: '#64748b', fontSize: 11.5 }
    },
    yAxis: [
      {
        type: 'value',
        name: 'QPS',
        nameTextStyle: { color: '#64748b', fontSize: 11 },
        splitLine: { lineStyle: { color: '#f1f5f9' } },
        axisLabel: { color: '#64748b', fontSize: 11 }
      },
      {
        type: 'value',
        name: t('dash.chart.hitRatePct'),
        min: 0,
        max: 100,
        nameTextStyle: { color: '#64748b', fontSize: 11 },
        splitLine: { show: false },
        axisLabel: { color: '#64748b', fontSize: 11, formatter: '{value}%' }
      }
    ],
    series: [
      {
        name: t('dash.chart.liveQps'),
        type: 'line',
        smooth: true,
        symbol: 'none',
        lineStyle: { width: 2.5, color: '#2563eb' },
        areaStyle: { color: 'rgba(37, 99, 235, 0.1)' },
        data: pts.map((p) => p.qps)
      },
      {
        name: t('dash.chart.cacheHit'),
        type: 'line',
        yAxisIndex: 1,
        smooth: true,
        symbol: 'none',
        lineStyle: { width: 2, color: '#10b981', type: 'dashed' },
        data: pts.map((p) => p.cacheHitRate)
      }
    ]
  }
})
</script>

<template>
  <div>
    <!-- Toolbar -->
    <div class="toolbar" style="justify-content: space-between;">
      <div style="display: flex; align-items: center; gap: 10px;">
        <span style="font-size: 13px; color: var(--text-secondary);">{{ t('dash.timeWindow') }}</span>
        <div class="segmented">
          <button
            v-for="r in ranges"
            :key="r.value"
            :class="{ active: range === r.value }"
            @click="range = r.value"
          >
            {{ r.label }}
          </button>
        </div>
        <button class="btn btn-sm" @click="store.loadDashboard(range)">
          <RefreshCw :size="13" /> {{ t('common.refresh') }}
        </button>
      </div>
      <div class="mono" style="font-size: 12px; color: var(--text-muted);">
        {{ t('dash.datasource') }}: {{ store.systemStatus.mockMode ? 'mock-stream' : 'journald' }} ({{ t('dash.memoryNote') }}) · {{ t('dash.uptime') }} {{ formatUptime(store.systemStatus.uptimeSeconds) }}
      </div>
    </div>

    <!-- KPI Row -->
    <div class="grid-kpi">
      <div class="kpi-card">
        <div class="kpi-label">
          <span>{{ t('dash.totalQueries') }}</span>
          <Activity :size="15" color="#2563eb" />
        </div>
        <div class="kpi-value">{{ overview.totalQueries.toLocaleString() }}</div>
        <div class="kpi-sub">{{ t('dash.avgQps') }}: <strong>{{ overview.qps }}</strong> req/s</div>
      </div>

      <div class="kpi-card">
        <div class="kpi-label">
          <span>{{ t('dash.cacheHitRate') }}</span>
          <ShieldCheck :size="15" color="#10b981" />
        </div>
        <div class="kpi-value" style="color: #059669;">{{ (overview.cacheHitRate * 100).toFixed(1) }}%</div>
        <div class="kpi-sub">{{ t('dash.cacheLimit') }}: <span class="mono">{{ overview.cacheSizeLimit }}</span></div>
      </div>

      <div class="kpi-card">
        <div class="kpi-label">
          <span>{{ t('dash.latencyTitle') }}</span>
          <Clock :size="15" color="#6366f1" />
        </div>
        <div class="kpi-value">
          {{ overview.latency.p50Ms }}<span style="font-size: 13px; font-weight: 500; color: var(--text-muted);"> ms</span>
          <span style="font-size: 15px; color: var(--text-muted); margin: 0 4px;">/</span>
          {{ overview.latency.p95Ms }}<span style="font-size: 13px; font-weight: 500; color: var(--text-muted);"> ms</span>
        </div>
        <div class="kpi-sub">{{ t('dash.p99Latency') }}: <strong>{{ overview.latency.p99Ms }} ms</strong></div>
      </div>

      <div class="kpi-card">
        <div class="kpi-label">
          <span>{{ t('dash.activeLeases') }}</span>
          <Network :size="15" color="#06b6d4" />
        </div>
        <div class="kpi-value">{{ overview.activeLeases }}</div>
        <div class="kpi-sub">
          {{ t('dash.staticBindings') }}: <strong>{{ store.committed.dhcpHosts.length }}</strong> · {{ t('dash.pools') }}: {{ store.committed.dhcpRanges.length }}
        </div>
      </div>

      <div class="kpi-card">
        <div class="kpi-label">
          <span>{{ t('dash.resourceUsage') }}</span>
          <Cpu :size="15" color="#f59e0b" />
        </div>
        <div class="kpi-value">{{ store.systemStatus.memoryMb }} <span style="font-size: 13px; font-weight: 500;">MB</span></div>
        <div class="kpi-sub">CPU: {{ store.systemStatus.cpuPercent }}% · v{{ store.systemStatus.version }}</div>
      </div>
    </div>

    <!-- Charts Row 1 -->
    <div class="grid-2">
      <div class="card">
        <div class="card-header">
          <h3 class="card-title"><Gauge :size="15" /> {{ t('dash.statusDistTitle') }}</h3>
          <span class="badge badge-neutral">{{ t('dash.statusDistTag') }}</span>
        </div>
        <div class="card-body">
          <EChartBox :option="statusChartOption" height="270px" />
        </div>
      </div>

      <div class="card">
        <div class="card-header">
          <h3 class="card-title"><Clock :size="15" /> {{ t('dash.latencyHistTitle') }}</h3>
          <div style="display: flex; gap: 6px;">
            <span class="badge badge-success">P50: {{ overview.latency.p50Ms }}ms</span>
            <span class="badge badge-primary">P95: {{ overview.latency.p95Ms }}ms</span>
            <span class="badge badge-warning">P99: {{ overview.latency.p99Ms }}ms</span>
          </div>
        </div>
        <div class="card-body">
          <EChartBox :option="latencyChartOption" height="270px" />
        </div>
      </div>
    </div>

    <!-- Charts Row 2 -->
    <div class="card" style="margin-bottom: 18px;">
      <div class="card-header">
        <h3 class="card-title"><Activity :size="15" /> {{ t('dash.trendTitle') }}</h3>
      </div>
      <div class="card-body">
        <EChartBox :option="trendChartOption" height="240px" />
      </div>
    </div>

    <!-- Top Tables Row -->
    <div class="grid-2">
      <div class="card">
        <div class="card-header">
          <h3 class="card-title">{{ t('dash.topDomains') }}</h3>
        </div>
        <div class="table-wrap">
          <table class="data-table">
            <thead>
              <tr>
                <th>{{ t('dash.col.domain') }}</th>
                <th>{{ t('dash.col.count') }}</th>
                <th>{{ t('dash.col.ratio') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in store.topDomains" :key="item.domain">
                <td class="mono">{{ item.domain }}</td>
                <td>{{ item.count.toLocaleString() }}</td>
                <td>
                  <div class="progress-bar"><div class="progress-fill" :style="{ width: `${Math.min(100, item.ratio * 4)}%` }" /></div>
                  <span style="margin-left: 8px; font-size: 12px; color: var(--text-secondary);">{{ item.ratio }}%</span>
                </td>
              </tr>
              <tr v-if="store.topDomains.length === 0">
                <td colspan="3" style="text-align: center; color: var(--text-muted);">{{ t('dash.empty') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <div class="card">
        <div class="card-header">
          <h3 class="card-title">{{ t('dash.topClients') }}</h3>
        </div>
        <div class="table-wrap">
          <table class="data-table">
            <thead>
              <tr>
                <th>{{ t('dash.col.client') }}</th>
                <th>{{ t('dash.col.count') }}</th>
                <th>{{ t('dash.col.ratio') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="c in store.topClients" :key="c.ip">
                <td>
                  <span class="mono">{{ c.ip }}</span>
                  <span v-if="c.hostname" class="badge badge-neutral" style="margin-left: 6px;">{{ c.hostname }}</span>
                </td>
                <td>{{ c.count.toLocaleString() }}</td>
                <td>
                  <div class="progress-bar"><div class="progress-fill" :style="{ width: `${Math.min(100, c.ratio * 2.5)}%` }" /></div>
                  <span style="margin-left: 8px; font-size: 12px; color: var(--text-secondary);">{{ c.ratio }}%</span>
                </td>
              </tr>
              <tr v-if="store.topClients.length === 0">
                <td colspan="3" style="text-align: center; color: var(--text-muted);">{{ t('dash.empty') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <div class="grid-2">
      <div class="card">
        <div class="card-header">
          <h3 class="card-title">{{ t('dash.upstreamStats') }}</h3>
        </div>
        <div class="table-wrap">
          <table class="data-table">
            <thead>
              <tr>
                <th>{{ t('dash.col.upstream') }}</th>
                <th>{{ t('dash.col.forwarded') }}</th>
                <th>{{ t('dash.col.avgLat') }}</th>
                <th>{{ t('dash.col.failRate') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="u in store.upstreamStats" :key="u.server">
                <td class="mono">{{ u.server }}</td>
                <td>{{ u.queries.toLocaleString() }}</td>
                <td><span class="mono">{{ u.avgLatencyMs }} ms</span></td>
                <td>
                  <span class="badge" :class="u.failRate > 1 ? 'badge-warning' : 'badge-success'">
                    {{ u.failRate }}%
                  </span>
                </td>
              </tr>
              <tr v-if="store.upstreamStats.length === 0">
                <td colspan="4" style="text-align: center; color: var(--text-muted);">{{ t('dash.emptyUpstream') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <div class="card">
        <div class="card-header">
          <h3 class="card-title">{{ t('dash.topNx') }}</h3>
        </div>
        <div class="table-wrap">
          <table class="data-table">
            <thead>
              <tr>
                <th>{{ t('dash.col.domain') }}</th>
                <th>{{ t('dash.col.times') }}</th>
                <th>{{ t('dash.col.ratio') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="nx in store.topNxDomains" :key="nx.domain">
                <td class="mono">{{ nx.domain }}</td>
                <td>{{ nx.count }}</td>
                <td><span class="badge badge-warning">{{ nx.ratio }}%</span></td>
              </tr>
              <tr v-if="store.topNxDomains.length === 0">
                <td colspan="3" style="text-align: center; color: var(--text-muted);">{{ t('dash.emptyNx') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  </div>
</template>
