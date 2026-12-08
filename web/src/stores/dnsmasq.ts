import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  api,
  ApiError,
  openLogsWebSocket,
  setAuthToken,
  type ManagedConfigBundle
} from '@/api/client'
import { t } from '@/i18n'
import type {
  ConfigDiffLine,
  DashboardOverview,
  DhcpLease,
  QueryRecord,
  SystemStatus,
  TimeRange,
  TimeseriesPoint,
  TopClientItem,
  TopDomainItem,
  UpstreamServer,
  UpstreamStatItem
} from '@/types/dnsmasq'

export interface ToastMessage {
  id: number
  type: 'success' | 'error' | 'info'
  text: string
}

function deepClone<T>(val: T): T {
  return JSON.parse(JSON.stringify(val))
}

const emptyBundle: ManagedConfigBundle = {
  baseHash: '',
  dnsSettings: {
    port: 0,
    interfaces: '',
    listenAddresses: '',
    bindInterfaces: false,
    cacheSize: 0,
    domainNeeded: false,
    bogusPriv: false,
    noResolv: false,
    strictOrder: false,
    allServers: false,
    noNegcache: false,
    dnssec: false,
    dnsForwardMax: 0,
    logQueriesExtra: false
  },
  upstreams: [],
  dnsRecords: [],
  dhcpSettings: {
    authoritative: false,
    leaseFile: '',
    leaseMax: 0
  },
  dhcpRanges: [],
  dhcpHosts: [],
  dhcpOptions: []
}

export const useDnsmasqStore = defineStore('dnsmasq', () => {
  const initialized = ref(false)
  const loading = ref(false)
  const authRequired = ref(false)

  // Committed (on-disk) state vs Draft (in-UI) state
  const committed = ref<ManagedConfigBundle>(deepClone(emptyBundle))
  const draft = ref<ManagedConfigBundle>(deepClone(emptyBundle))
  const rawConfigText = ref('')
  const rawConfigHash = ref('')
  const hasBackup = ref(false)
  const rawEdited = ref(false)
  const applying = ref(false)

  const systemStatus = ref<SystemStatus>({
    active: false,
    subState: 'stopped',
    version: '-',
    pid: 0,
    uptimeSeconds: 0,
    cpuPercent: 0,
    memoryMb: 0,
    mockMode: false,
    configPendingRestart: false,
    loggingCheck: {
      logQueriesExtra: true,
      journaldReady: true,
      warning: ''
    }
  })

  const activeLeases = ref<DhcpLease[]>([])

  // Dashboard state
  const dashboardRange = ref<TimeRange>('1h')
  const dashboardOverview = ref<DashboardOverview>({
    totalQueries: 0,
    qps: 0,
    cacheHitRate: 0,
    activeLeases: 0,
    cacheSizeLimit: 150,
    statusDistribution: {
      cached: 0,
      local: 0,
      upstream: 0,
      nxdomain: 0,
      blocked: 0,
      failed: 0,
      timeout: 0
    },
    latency: {
      p50Ms: 0,
      p95Ms: 0,
      p99Ms: 0,
      buckets: []
    }
  })
  const dashboardSeries = ref<TimeseriesPoint[]>([])
  const topDomains = ref<TopDomainItem[]>([])
  const topClients = ref<TopClientItem[]>([])
  const topNxDomains = ref<TopDomainItem[]>([])
  const upstreamStats = ref<UpstreamStatItem[]>([])

  // Query logs + WebSocket live tail
  const queryLogs = ref<QueryRecord[]>([])
  const queryLogsTotal = ref(0)
  const wsConnected = ref(false)
  let logWS: WebSocket | null = null

  const toasts = ref<ToastMessage[]>([])
  let toastSeq = 1

  function notify(text: string, type: ToastMessage['type'] = 'info') {
    const id = toastSeq++
    toasts.value.push({ id, type, text })
    setTimeout(() => {
      toasts.value = toasts.value.filter((t) => t.id !== id)
    }, 3800)
  }

  function handleApiError(err: unknown, fallback = '请求失败') {
    if (err instanceof ApiError) {
      if (err.code === 40101) {
        authRequired.value = true
      }
      notify(err.output ? `${err.message}: ${err.output}` : err.message, 'error')
      return
    }
    notify(err instanceof Error ? err.message : fallback, 'error')
  }

  async function loginWithPassword(password: string): Promise<boolean> {
    try {
      const res = await api.login(password)
      setAuthToken(res.token)
      authRequired.value = false
      await bootstrap()
      notify(t('toast.loginOk'), 'success')
      return true
    } catch (err) {
      handleApiError(err, t('toast.loginFail'))
      return false
    }
  }

  async function refreshStatus() {
    try {
      systemStatus.value = await api.getSystemStatus()
    } catch (err) {
      if (err instanceof ApiError && err.code === 40101) {
        authRequired.value = true
      }
    }
  }

  async function refreshConfigAndLeases() {
    const hadPending = hasPendingChanges.value
    const [bundle, raw, leaseList] = await Promise.all([
      api.getConfigBundle(),
      api.getRawConfig(),
      api.getLeases()
    ])
    committed.value = deepClone(bundle)
    if (!initialized.value || !hadPending) {
      draft.value = deepClone(bundle)
    }
    if (!rawEdited.value) {
      rawConfigText.value = raw.content
      rawConfigHash.value = raw.hash
    }
    hasBackup.value = raw.hasBak
    activeLeases.value = leaseList
  }

  async function bootstrap() {
    loading.value = true
    try {
      await refreshStatus()
      if (authRequired.value) return
      await refreshConfigAndLeases()
      await loadDashboard(dashboardRange.value)
      initialized.value = true
    } catch (err) {
      handleApiError(err, '初始化加载失败')
    } finally {
      loading.value = false
    }
  }

  async function loadDashboard(range: TimeRange) {
    dashboardRange.value = range
    try {
      const [ov, ts, top] = await Promise.all([
        api.getDashboardOverview(range),
        api.getDashboardTimeseries(range),
        api.getDashboardTop(range, 10)
      ])
      dashboardOverview.value = ov
      dashboardSeries.value = ts
      topDomains.value = top.topDomains
      topClients.value = top.topClients
      topNxDomains.value = top.topNxDomains
      upstreamStats.value = top.upstreamStats
    } catch (err) {
      handleApiError(err, '获取仪表盘统计失败')
    }
  }

  async function loadQueryLogs(params: {
    page?: number
    pageSize?: number
    domain?: string
    client?: string
    qtype?: string
    status?: string
    minLatencyMs?: number
  }) {
    try {
      const res = await api.getQueryLogs(params)
      queryLogs.value = res.items
      queryLogsTotal.value = res.total
    } catch (err) {
      handleApiError(err, '查询解析日志失败')
    }
  }

  function startLogStream(onNewRecord?: (rec: QueryRecord) => void) {
    if (logWS && (logWS.readyState === WebSocket.OPEN || logWS.readyState === WebSocket.CONNECTING)) {
      return
    }
    logWS = openLogsWebSocket(
      (rec) => {
        queryLogs.value.unshift(rec)
        queryLogsTotal.value += 1
        if (queryLogs.value.length > 500) {
          queryLogs.value.pop()
        }
        onNewRecord?.(rec)
      },
      (connected) => {
        wsConnected.value = connected
      }
    )
  }

  function stopLogStream() {
    if (logWS) {
      logWS.close()
      logWS = null
    }
    wsConnected.value = false
  }

  // Compute pending diff lines between committed and draft
  const pendingDiffs = computed<ConfigDiffLine[]>(() => {
    const diffs: ConfigDiffLine[] = []
    const c = committed.value
    const d = draft.value

    const dnsKeys = Object.keys(d.dnsSettings) as Array<keyof typeof d.dnsSettings>
    for (const k of dnsKeys) {
      const cv = typeof c.dnsSettings[k] === 'number' ? Number(c.dnsSettings[k]) || 0 : c.dnsSettings[k]
      const dv = typeof c.dnsSettings[k] === 'number' ? Number(d.dnsSettings[k]) || 0 : d.dnsSettings[k]
      if (cv !== dv) {
        diffs.push({
          type: 'modify',
          section: t('diff.dnsSettings'),
          before: `${k} = ${String(cv)}`,
          after: `${k} = ${String(dv)}`
        })
      }
    }

    const diffList = <T extends { id: string }>(
      section: string,
      oldList: T[],
      newList: T[],
      format: (item: T) => string
    ) => {
      const oldMap = new Map(oldList.map((i) => [i.id, i]))
      const newMap = new Map(newList.map((i) => [i.id, i]))
      for (const item of newList) {
        const prev = oldMap.get(item.id)
        if (!prev) {
          diffs.push({ type: 'add', section, after: format(item) })
        } else if (format(prev) !== format(item)) {
          diffs.push({ type: 'modify', section, before: format(prev), after: format(item) })
        }
      }
      for (const item of oldList) {
        if (!newMap.has(item.id)) {
          diffs.push({ type: 'remove', section, before: format(item) })
        }
      }
    }

    diffList(t('diff.upstreams'), c.upstreams, d.upstreams, (u) =>
      u.domain
        ? `server=/${u.domain}/${u.server}${u.port !== 53 ? '#' + u.port : ''}`
        : `server=${u.server}${u.port !== 53 ? '#' + u.port : ''}`
    )
    diffList(t('diff.records'), c.dnsRecords, d.dnsRecords, (r) =>
      r.type === 'host'
        ? `host-record=${r.domain},${r.value}`
        : r.type === 'cname'
          ? `cname=${r.domain},${r.value}`
          : r.type === 'block'
            ? `address=/${r.domain}/0.0.0.0`
            : `address=/${r.domain}/${r.value}`
    )

    if (c.dhcpSettings.authoritative !== d.dhcpSettings.authoritative) {
      diffs.push({
        type: 'modify',
        section: t('diff.dhcpSettings'),
        before: `dhcp-authoritative=${c.dhcpSettings.authoritative}`,
        after: `dhcp-authoritative=${d.dhcpSettings.authoritative}`
      })
    }
    if (c.dhcpSettings.leaseFile !== d.dhcpSettings.leaseFile) {
      diffs.push({
        type: 'modify',
        section: t('diff.dhcpSettings'),
        before: `dhcp-leasefile=${c.dhcpSettings.leaseFile}`,
        after: `dhcp-leasefile=${d.dhcpSettings.leaseFile}`
      })
    }
    if ((Number(c.dhcpSettings.leaseMax) || 0) !== (Number(d.dhcpSettings.leaseMax) || 0)) {
      diffs.push({
        type: 'modify',
        section: t('diff.dhcpSettings'),
        before: `dhcp-lease-max=${Number(c.dhcpSettings.leaseMax) || 0}`,
        after: `dhcp-lease-max=${Number(d.dhcpSettings.leaseMax) || 0}`
      })
    }

    diffList(
      t('diff.dhcpRanges'),
      c.dhcpRanges,
      d.dhcpRanges,
      (r) => `dhcp-range=${r.startIp},${r.endIp},${r.netmask},${r.leaseTime}`
    )
    diffList(
      t('diff.dhcpHosts'),
      c.dhcpHosts,
      d.dhcpHosts,
      (h) => `dhcp-host=${h.mac},${h.ignore ? 'ignore' : `${h.ip},${h.hostname}`}`
    )
    diffList(
      t('diff.dhcpOptions'),
      c.dhcpOptions,
      d.dhcpOptions,
      (o) => `dhcp-option=${o.tag ? `tag:${o.tag},` : ''}${o.code},${o.value}`
    )

    if (rawEdited.value) {
      diffs.push({
        type: 'modify',
        section: t('diff.rawEdit'),
        before: t('diff.rawBefore'),
        after: t('diff.rawAfter')
      })
    }

    return diffs
  })

  const hasPendingChanges = computed(() => pendingDiffs.value.length > 0)

  const leasesWithStaticFlag = computed<DhcpLease[]>(() => {
    const staticMacs = new Set(draft.value.dhcpHosts.map((h) => h.mac.toLowerCase()))
    return activeLeases.value.map((l) => ({
      ...l,
      isStatic: staticMacs.has(l.mac.toLowerCase())
    }))
  })

  // One-click Save: Write under lock -> dnsmasq --test -> Atomic Swap -> Restart/Reload
  async function saveAndApply(): Promise<{ ok: boolean; output: string }> {
    applying.value = true
    try {
      if (rawEdited.value) {
        const res = await api.putRawConfig(rawConfigText.value, rawConfigHash.value, true)
        rawEdited.value = false
        rawConfigText.value = res.raw.content
        rawConfigHash.value = res.raw.hash
        hasBackup.value = res.raw.hasBak
        const bundle = await api.getConfigBundle()
        committed.value = deepClone(bundle)
        draft.value = deepClone(bundle)
        await refreshStatus()
        notify(t('toast.rawApplied'), 'success')
        return { ok: true, output: `${res.testOutput}\n${res.restartOutput}`.trim() }
      }

      const res = await api.applyConfigBundle(draft.value)
      committed.value = deepClone(res.bundle)
      draft.value = deepClone(res.bundle)
      rawEdited.value = false
      const raw = await api.getRawConfig()
      rawConfigText.value = raw.content
      rawConfigHash.value = raw.hash
      hasBackup.value = raw.hasBak
      await refreshStatus()
      notify(t('toast.bundleApplied'), 'success')
      return { ok: true, output: `${res.testOutput}\n${res.restartOutput}`.trim() }
    } catch (err) {
      const msg = err instanceof ApiError ? err.output || err.message : String(err)
      notify(t('toast.applyFail') + msg, 'error')
      return { ok: false, output: msg }
    } finally {
      applying.value = false
    }
  }

  function discardChanges() {
    draft.value = deepClone(committed.value)
    rawEdited.value = false
    api
      .getRawConfig()
      .then((raw) => {
        rawConfigText.value = raw.content
        rawConfigHash.value = raw.hash
      })
      .catch(() => {})
    notify(t('toast.discarded'), 'info')
  }

  async function validateRawText(text: string): Promise<{ ok: boolean; output: string }> {
    try {
      const output = await api.validateRawConfig(text)
      notify(t('toast.validateOk'), 'success')
      return { ok: true, output }
    } catch (err) {
      const msg = err instanceof ApiError ? err.output || err.message : String(err)
      notify(t('toast.validateFail'), 'error')
      return { ok: false, output: msg }
    }
  }

  async function rollbackBackup(): Promise<{ ok: boolean; output: string }> {
    applying.value = true
    try {
      const res = await api.rollbackConfig()
      rawEdited.value = false
      rawConfigText.value = res.raw.content
      rawConfigHash.value = res.raw.hash
      hasBackup.value = res.raw.hasBak
      const bundle = await api.getConfigBundle()
      committed.value = deepClone(bundle)
      draft.value = deepClone(bundle)
      await refreshStatus()
      notify(t('toast.rollbackOk'), 'success')
      return { ok: true, output: `${res.testOutput}\n${res.restartOutput}`.trim() }
    } catch (err) {
      const msg = err instanceof ApiError ? err.output || err.message : String(err)
      notify(t('toast.rollbackFail') + msg, 'error')
      return { ok: false, output: msg }
    } finally {
      applying.value = false
    }
  }

  async function runServiceAction(action: 'start' | 'stop' | 'restart' | 'reload' | 'clear-cache') {
    try {
      const out = await api.systemAction(action)
      await refreshStatus()
      notify(out, 'success')
    } catch (err) {
      handleApiError(err, '服务控制执行失败')
    }
  }

  async function testUpstreamServer(u: UpstreamServer) {
    u.lastTestMs = null
    try {
      const res = await api.testUpstream(u.server, u.port)
      u.lastTestMs = res.latencyMs
      u.lastTestOk = res.ok
      if (res.ok) {
        notify(t('toast.upstreamOk', { server: u.server, ms: res.latencyMs }), 'success')
      } else {
        notify(t('toast.upstreamFail', { server: u.server, err: res.error || 'timeout' }), 'error')
      }
    } catch (err) {
      u.lastTestOk = false
      handleApiError(err, '测速请求失败')
    }
  }

  function convertLeaseToStatic(lease: DhcpLease) {
    const exists = draft.value.dhcpHosts.some((h) => h.mac.toLowerCase() === lease.mac.toLowerCase())
    if (exists) {
      notify(t('toast.leaseExists', { mac: lease.mac }), 'info')
      return
    }
    draft.value.dhcpHosts.push({
      id: `tmp-host-${Date.now()}`,
      mac: lease.mac,
      ip: lease.ip,
      hostname: lease.hostname === '*' ? '' : lease.hostname,
      leaseTime: '24h',
      ignore: false,
      tag: 'lan',
      comment: 'Converted from active lease'
    })
    notify(t('toast.leaseStaged', { ip: lease.ip, host: lease.hostname }), 'success')
  }

  function quickAddRecordFromLog(domain: string, type: 'host' | 'block', value = '0.0.0.0') {
    draft.value.dnsRecords.unshift({
      id: `tmp-rec-${Date.now()}`,
      type,
      domain,
      value,
      comment: type === 'block' ? 'Blocked from query log' : 'Pinned from query log'
    })
    notify(
      type === 'block'
        ? t('toast.blockStaged', { domain })
        : t('toast.hostStaged', { domain, value }),
      'success'
    )
  }

  return {
    initialized,
    loading,
    authRequired,
    committed,
    draft,
    rawConfigText,
    rawConfigHash,
    hasBackup,
    rawEdited,
    applying,
    systemStatus,
    activeLeases,
    leasesWithStaticFlag,
    dashboardRange,
    dashboardOverview,
    dashboardSeries,
    topDomains,
    topClients,
    topNxDomains,
    upstreamStats,
    queryLogs,
    queryLogsTotal,
    wsConnected,
    toasts,
    pendingDiffs,
    hasPendingChanges,
    notify,
    loginWithPassword,
    bootstrap,
    refreshStatus,
    refreshConfigAndLeases,
    loadDashboard,
    loadQueryLogs,
    startLogStream,
    stopLogStream,
    saveAndApply,
    discardChanges,
    validateRawText,
    rollbackBackup,
    runServiceAction,
    testUpstreamServer,
    convertLeaseToStatic,
    quickAddRecordFromLog
  }
})
