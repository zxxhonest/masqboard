<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Pause, Play, PlusCircle, RefreshCw, Search, ShieldBan } from 'lucide-vue-next'
import { t } from '@/i18n'
import { useDnsmasqStore } from '@/stores/dnsmasq'
import type { QueryStatus } from '@/types/dnsmasq'

const store = useDnsmasqStore()

const keyword = ref('')
const clientFilter = ref('')
const statusFilter = ref<string>('all')
const qtypeFilter = ref<string>('all')
const minLatency = ref<number>(0)
const liveTail = ref(true)

function fetchLogs() {
  store.loadQueryLogs({
    page: 1,
    pageSize: 200,
    domain: keyword.value,
    client: clientFilter.value,
    status: statusFilter.value,
    qtype: qtypeFilter.value,
    minLatencyMs: minLatency.value
  })
}

onMounted(() => {
  fetchLogs()
  if (liveTail.value) {
    store.startLogStream()
  }
})

onBeforeUnmount(() => {
  store.stopLogStream()
})

watch(liveTail, (val) => {
  if (val) store.startLogStream()
  else store.stopLogStream()
})

watch([statusFilter, qtypeFilter, minLatency], () => {
  fetchLogs()
})

const filteredLogs = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  const cli = clientFilter.value.trim().toLowerCase()
  return store.queryLogs.filter((log) => {
    if (kw && !log.domain.toLowerCase().includes(kw)) return false
    if (cli && !log.clientIp.toLowerCase().includes(cli) && !log.clientHost.toLowerCase().includes(cli)) return false
    if (statusFilter.value !== 'all' && log.status !== statusFilter.value) return false
    if (qtypeFilter.value !== 'all' && log.qtype !== qtypeFilter.value) return false
    if (minLatency.value > 0 && log.latencyMs < minLatency.value) return false
    return true
  })
})

const statusMeta = computed<Record<QueryStatus, { label: string; cls: string }>>(() => ({
  cached: { label: t('logs.status.cached'), cls: 'badge-success' },
  local: { label: t('logs.status.local'), cls: 'badge-cyan' },
  upstream: { label: t('logs.status.upstream'), cls: 'badge-primary' },
  nxdomain: { label: t('logs.status.nxdomain'), cls: 'badge-warning' },
  blocked: { label: t('logs.status.blocked'), cls: 'badge-purple' },
  failed: { label: t('logs.status.failed'), cls: 'badge-danger' },
  timeout: { label: t('logs.status.timeout'), cls: 'badge-danger' }
}))

function formatTime(iso: string): string {
  const d = new Date(iso)
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  const ss = String(d.getSeconds()).padStart(2, '0')
  const ms = String(d.getMilliseconds()).padStart(3, '0')
  return `${hh}:${mm}:${ss}.${ms}`
}

function latencyColor(ms: number): string {
  if (ms < 1) return '#059669'
  if (ms < 30) return '#2563eb'
  if (ms < 100) return '#d97706'
  return '#dc2626'
}
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div style="display: flex; align-items: center; gap: 10px;">
        <h3 class="card-title">{{ t('logs.title') }}</h3>
        <span class="badge badge-neutral">
          {{ t('logs.matchedCount', { matched: filteredLogs.length, total: store.queryLogsTotal }) }}
        </span>
        <span class="badge" :class="store.wsConnected ? 'badge-success' : 'badge-neutral'">
          {{ store.wsConnected ? t('logs.wsOn') : t('logs.wsOff') }}
        </span>
      </div>
      <div style="display: flex; gap: 8px;">
        <button class="btn btn-sm" @click="fetchLogs"><RefreshCw :size="13" /> {{ t('logs.queryBackend') }}</button>
        <button
          class="btn btn-sm"
          :class="liveTail ? 'btn-success' : ''"
          @click="liveTail = !liveTail"
        >
          <component :is="liveTail ? Pause : Play" :size="13" />
          {{ liveTail ? t('logs.streamRunning') : t('logs.streamPaused') }}
        </button>
      </div>
    </div>

    <div class="card-body" style="padding-bottom: 10px;">
      <div class="toolbar">
        <div style="position: relative; width: 220px;">
          <input
            v-model="keyword"
            class="input"
            :placeholder="t('logs.searchDomain')"
            style="padding-left: 30px;"
            @keyup.enter="fetchLogs"
          />
          <Search :size="14" style="position: absolute; left: 10px; top: 9px; color: #94a3b8;" />
        </div>

        <input
          v-model="clientFilter"
          class="input"
          :placeholder="t('logs.searchClient')"
          style="width: 170px;"
          @keyup.enter="fetchLogs"
        />

        <select v-model="statusFilter" class="select" style="width: 150px;">
          <option value="all">{{ t('logs.allStatus') }}</option>
          <option value="cached">{{ t('logs.status.cached') }}</option>
          <option value="upstream">{{ t('logs.status.upstream') }}</option>
          <option value="local">{{ t('logs.status.local') }}</option>
          <option value="nxdomain">{{ t('logs.status.nxdomain') }}</option>
          <option value="blocked">{{ t('logs.status.blocked') }}</option>
          <option value="failed">{{ t('logs.status.failed') }}</option>
          <option value="timeout">{{ t('logs.status.timeout') }}</option>
        </select>

        <select v-model="qtypeFilter" class="select" style="width: 120px;">
          <option value="all">{{ t('logs.allType') }}</option>
          <option value="A">A</option>
          <option value="AAAA">AAAA</option>
          <option value="CNAME">CNAME</option>
          <option value="HTTPS">HTTPS</option>
          <option value="PTR">PTR</option>
        </select>

        <select v-model.number="minLatency" class="select" style="width: 145px;">
          <option :value="0">{{ t('logs.allLatency') }}</option>
          <option :value="20">{{ t('logs.lat20') }}</option>
          <option :value="50">{{ t('logs.lat50') }}</option>
          <option :value="100">{{ t('logs.lat100') }}</option>
        </select>
      </div>
    </div>

    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>{{ t('logs.col.time') }}</th>
            <th>{{ t('logs.col.client') }}</th>
            <th>{{ t('logs.col.domain') }}</th>
            <th>{{ t('logs.col.type') }}</th>
            <th>{{ t('logs.col.status') }}</th>
            <th>{{ t('logs.col.answers') }}</th>
            <th>{{ t('logs.col.upstream') }}</th>
            <th>{{ t('logs.col.latency') }}</th>
            <th>{{ t('logs.col.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="log in filteredLogs" :key="log.id">
            <td class="mono" style="color: var(--text-muted); white-space: nowrap;">{{ formatTime(log.timestamp) }}</td>
            <td style="white-space: nowrap;">
              <div class="mono">{{ log.clientIp }}</div>
              <div v-if="log.clientHost" style="font-size: 11.5px; color: var(--text-muted);">{{ log.clientHost }}</div>
            </td>
            <td class="mono" style="font-weight: 500;">{{ log.domain }}</td>
            <td><span class="badge badge-neutral mono">{{ log.qtype }}</span></td>
            <td>
              <span class="badge" :class="statusMeta[log.status].cls">
                {{ statusMeta[log.status].label }}
              </span>
            </td>
            <td class="mono" style="max-width: 220px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">
              {{ log.answers.join(', ') }}
            </td>
            <td class="mono" style="color: var(--text-secondary);">{{ log.upstream }}</td>
            <td class="mono" :style="{ color: latencyColor(log.latencyMs), fontWeight: 600, whiteSpace: 'nowrap' }">
              {{ log.latencyMs }} ms
            </td>
            <td style="white-space: nowrap;">
              <button
                class="btn btn-ghost btn-sm"
                @click="store.quickAddRecordFromLog(log.domain, 'host', log.answers[0]?.match(/^\d+\./) ? log.answers[0] : '192.168.1.1')"
              >
                <PlusCircle :size="13" /> {{ t('logs.btn.static') }}
              </button>
              <button
                class="btn btn-ghost btn-sm"
                style="color: var(--danger);"
                @click="store.quickAddRecordFromLog(log.domain, 'block')"
              >
                <ShieldBan :size="13" /> {{ t('logs.btn.block') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
