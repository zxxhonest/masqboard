import type {
  DashboardOverview,
  DhcpHost,
  DhcpLease,
  DhcpOption,
  DhcpRange,
  DhcpSettings,
  DnsRecord,
  DnsSettings,
  QueryRecord,
  QueryStatus,
  SystemStatus,
  TimeRange,
  TimeseriesPoint,
  TopClientItem,
  TopDomainItem,
  UpstreamServer,
  UpstreamStatItem
} from '@/types/dnsmasq'

export interface ManagedConfigBundle {
  dnsSettings: DnsSettings
  upstreams: UpstreamServer[]
  dnsRecords: DnsRecord[]
  dhcpSettings: DhcpSettings
  dhcpRanges: DhcpRange[]
  dhcpHosts: DhcpHost[]
  dhcpOptions: DhcpOption[]
  baseHash?: string
}

export interface RawConfigData {
  content: string
  hash: string
  hasBak: boolean
}

export interface TopStatsData {
  topDomains: TopDomainItem[]
  topClients: TopClientItem[]
  topNxDomains: TopDomainItem[]
  upstreamStats: UpstreamStatItem[]
  qtypes: Record<string, number>
}

export interface QueryLogsData {
  total: number
  page: number
  pageSize: number
  items: QueryRecord[]
}

export interface DiagnoseResult {
  domain: string
  type: string
  server: string
  answers: string[]
  latencyMs: number
  error?: string
}

export class ApiError extends Error {
  code: number
  output?: string

  constructor(message: string, code: number, output?: string) {
    super(message)
    this.code = code
    this.output = output
  }
}

const TOKEN_KEY = 'dnsmasq_ui_token'

export function getAuthToken(): string {
  return localStorage.getItem(TOKEN_KEY) || ''
}

export function setAuthToken(token: string) {
  if (token) localStorage.setItem(TOKEN_KEY, token)
  else localStorage.removeItem(TOKEN_KEY)
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...((init?.headers as Record<string, string>) || {})
  }
  const token = getAuthToken()
  if (token) {
    headers['Authorization'] = `Bearer ${token}`
  }

  const res = await fetch(`/api/v1${path}`, { ...init, headers })
  const json = await res.json().catch(() => null)
  if (!json) {
    throw new ApiError(`HTTP ${res.status}`, res.status)
  }
  if (!res.ok || json.code !== 0) {
    throw new ApiError(json.message || `HTTP ${res.status}`, json.code ?? res.status, json.data?.output)
  }
  return json.data as T
}

// --- Mappers (Backend snake_case <-> Frontend camelCase) ---

/* eslint-disable @typescript-eslint/no-explicit-any */
function mapSystemStatus(d: any): SystemStatus {
  return {
    active: Boolean(d.active),
    subState: d.sub_state || 'stopped',
    version: d.version || 'unknown',
    pid: d.pid ?? 0,
    uptimeSeconds: d.uptime_seconds ?? 0,
    cpuPercent: d.cpu_percent ?? 0,
    memoryMb: d.memory_mb ?? 0,
    mockMode: Boolean(d.mock_mode),
    configPendingRestart: Boolean(d.config_pending_restart),
    loggingCheck: {
      logQueriesExtra: Boolean(d.logging_check?.log_queries_extra),
      journaldReady: Boolean(d.logging_check?.journald_ready),
      warning: d.logging_check?.warning || ''
    }
  }
}

function mapBundleFromApi(d: any): ManagedConfigBundle {
  return {
    baseHash: d.base_hash || '',
    dnsSettings: {
      port: d.dns_settings?.port ?? 0,
      interfaces: d.dns_settings?.interfaces ?? '',
      listenAddresses: d.dns_settings?.listen_addresses ?? '',
      bindInterfaces: Boolean(d.dns_settings?.bind_interfaces),
      cacheSize: d.dns_settings?.cache_size ?? 0,
      domainNeeded: Boolean(d.dns_settings?.domain_needed),
      bogusPriv: Boolean(d.dns_settings?.bogus_priv),
      noResolv: Boolean(d.dns_settings?.no_resolv),
      strictOrder: Boolean(d.dns_settings?.strict_order),
      allServers: Boolean(d.dns_settings?.all_servers),
      noNegcache: Boolean(d.dns_settings?.no_negcache),
      dnssec: Boolean(d.dns_settings?.dnssec),
      dnsForwardMax: d.dns_settings?.dns_forward_max ?? 0,
      logQueriesExtra: Boolean(d.dns_settings?.log_queries_extra)
    },
    upstreams: (d.upstreams || []).map((u: any) => ({
      id: u.id,
      domain: u.domain || '',
      server: u.server,
      port: u.port || 53,
      comment: u.comment || '',
      lastTestMs: u.last_test_ms ?? null,
      lastTestOk: u.last_test_ok ?? null
    })),
    dnsRecords: (d.dns_records || []).map((r: any) => ({
      id: r.id,
      type: r.type,
      domain: r.domain,
      value: r.value,
      comment: r.comment || ''
    })),
    dhcpSettings: {
      authoritative: Boolean(d.dhcp_settings?.authoritative),
      leaseFile: d.dhcp_settings?.lease_file ?? '',
      leaseMax: d.dhcp_settings?.lease_max ?? 0
    },
    dhcpRanges: (d.dhcp_ranges || []).map((r: any) => ({
      id: r.id,
      interfaceName: r.interface_name || '',
      startIp: r.start_ip,
      endIp: r.end_ip,
      netmask: r.netmask || '',
      leaseTime: r.lease_time || '',
      tag: r.tag || '',
      comment: r.comment || ''
    })),
    dhcpHosts: (d.dhcp_hosts || []).map((h: any) => ({
      id: h.id,
      mac: h.mac,
      ip: h.ip || '',
      hostname: h.hostname || '',
      leaseTime: h.lease_time || '',
      ignore: Boolean(h.ignore),
      tag: h.tag || '',
      comment: h.comment || ''
    })),
    dhcpOptions: (d.dhcp_options || []).map((o: any) => ({
      id: o.id,
      code: o.code,
      name: o.name || o.code,
      value: o.value,
      tag: o.tag || '',
      comment: o.comment || ''
    }))
  }
}

function mapBundleToApi(b: ManagedConfigBundle): any {
  return {
    base_hash: b.baseHash || '',
    dns_settings: {
      port: Number(b.dnsSettings.port) || 0,
      interfaces: b.dnsSettings.interfaces,
      listen_addresses: b.dnsSettings.listenAddresses,
      bind_interfaces: b.dnsSettings.bindInterfaces,
      cache_size: Number(b.dnsSettings.cacheSize) || 0,
      domain_needed: b.dnsSettings.domainNeeded,
      bogus_priv: b.dnsSettings.bogusPriv,
      no_resolv: b.dnsSettings.noResolv,
      strict_order: b.dnsSettings.strictOrder,
      all_servers: b.dnsSettings.allServers,
      no_negcache: b.dnsSettings.noNegcache,
      dnssec: b.dnsSettings.dnssec,
      dns_forward_max: Number(b.dnsSettings.dnsForwardMax) || 0,
      log_queries_extra: b.dnsSettings.logQueriesExtra
    },
    upstreams: b.upstreams.map((u) => ({
      id: u.id.startsWith('tmp-') ? '' : u.id,
      domain: u.domain,
      server: u.server,
      port: u.port,
      comment: u.comment
    })),
    dns_records: b.dnsRecords.map((r) => ({
      id: r.id.startsWith('tmp-') ? '' : r.id,
      type: r.type,
      domain: r.domain,
      value: r.value,
      comment: r.comment
    })),
    dhcp_settings: {
      authoritative: b.dhcpSettings.authoritative,
      lease_file: b.dhcpSettings.leaseFile,
      lease_max: Number(b.dhcpSettings.leaseMax) || 0
    },
    dhcp_ranges: b.dhcpRanges.map((r) => ({
      id: r.id.startsWith('tmp-') ? '' : r.id,
      interface_name: r.interfaceName,
      start_ip: r.startIp,
      end_ip: r.endIp,
      netmask: r.netmask,
      lease_time: r.leaseTime,
      tag: r.tag,
      comment: r.comment
    })),
    dhcp_hosts: b.dhcpHosts.map((h) => ({
      id: h.id.startsWith('tmp-') ? '' : h.id,
      mac: h.mac,
      ip: h.ip,
      hostname: h.hostname,
      lease_time: h.leaseTime,
      ignore: h.ignore,
      tag: h.tag,
      comment: h.comment
    })),
    dhcp_options: b.dhcpOptions.map((o) => ({
      id: o.id.startsWith('tmp-') ? '' : o.id,
      code: o.code,
      name: o.name,
      value: o.value,
      tag: o.tag,
      comment: o.comment
    }))
  }
}

export function mapQueryRecord(d: any): QueryRecord {
  return {
    id: d.id,
    timestamp: d.timestamp,
    serial: d.serial || '',
    clientIp: d.client_ip || '',
    clientHost: d.client_host || '',
    domain: d.domain || '',
    qtype: (d.qtype || 'A') as QueryRecord['qtype'],
    status: (d.status || 'upstream') as QueryStatus,
    answers: d.answers || [],
    upstream: d.upstream || '-',
    latencyMs: d.latency_ms ?? 0
  }
}

export const api = {
  async login(password: string): Promise<{ authEnabled: boolean; token: string }> {
    const d = await request<any>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ password })
    })
    return { authEnabled: Boolean(d.auth_enabled), token: d.token || '' }
  },

  async getSystemStatus(): Promise<SystemStatus> {
    return mapSystemStatus(await request<any>('/system/status'))
  },

  async systemAction(action: 'start' | 'stop' | 'restart' | 'reload' | 'clear-cache'): Promise<string> {
    const d = await request<any>('/system/action', {
      method: 'POST',
      body: JSON.stringify({ action })
    })
    return d.output || 'ok'
  },

  async enableLogging(): Promise<string> {
    const d = await request<any>('/system/enable-logging', { method: 'POST' })
    return d.output || 'ok'
  },

  async diagnose(domain: string, type = 'A'): Promise<DiagnoseResult> {
    const d = await request<any>('/system/diagnose', {
      method: 'POST',
      body: JSON.stringify({ domain, type })
    })
    return {
      domain: d.domain,
      type: d.type,
      server: d.server,
      answers: d.answers || [],
      latencyMs: d.latency_ms ?? 0,
      error: d.error
    }
  },

  async getDashboardOverview(range: TimeRange): Promise<DashboardOverview> {
    const d = await request<any>(`/dashboard/overview?range=${range}`)
    return {
      totalQueries: d.total_queries ?? 0,
      qps: d.qps ?? 0,
      cacheHitRate: d.cache_hit_rate ?? 0,
      activeLeases: d.active_leases ?? 0,
      cacheSizeLimit: d.cache_size_limit ?? 150,
      statusDistribution: {
        cached: d.status_distribution?.cached ?? 0,
        local: d.status_distribution?.local ?? 0,
        upstream: d.status_distribution?.upstream ?? 0,
        nxdomain: d.status_distribution?.nxdomain ?? 0,
        blocked: d.status_distribution?.blocked ?? 0,
        failed: d.status_distribution?.failed ?? 0,
        timeout: d.status_distribution?.timeout ?? 0
      },
      latency: {
        p50Ms: d.latency?.p50_ms ?? 0,
        p95Ms: d.latency?.p95_ms ?? 0,
        p99Ms: d.latency?.p99_ms ?? 0,
        buckets: (d.latency?.buckets || []).map((b: any) => ({ label: b.label, count: b.count }))
      }
    }
  },

  async getDashboardTimeseries(range: TimeRange): Promise<TimeseriesPoint[]> {
    const list = await request<any[]>(`/dashboard/timeseries?range=${range}`)
    return (list || []).map((p) => ({
      time: p.time,
      qps: p.qps ?? 0,
      cacheHitRate: p.cache_hit_rate ?? 0,
      p50Ms: p.p50_ms ?? 0,
      p95Ms: p.p95_ms ?? 0
    }))
  },

  async getDashboardTop(range: TimeRange, limit = 10): Promise<TopStatsData> {
    const d = await request<any>(`/dashboard/top?range=${range}&limit=${limit}`)
    return {
      topDomains: (d.top_domains || []).map((x: any) => ({ domain: x.domain, count: x.count, ratio: x.ratio })),
      topClients: (d.top_clients || []).map((x: any) => ({
        ip: x.ip,
        hostname: x.hostname || '',
        count: x.count,
        ratio: x.ratio
      })),
      topNxDomains: (d.top_nx_domains || []).map((x: any) => ({ domain: x.domain, count: x.count, ratio: x.ratio })),
      upstreamStats: (d.upstream_stats || []).map((x: any) => ({
        server: x.server,
        queries: x.queries,
        avgLatencyMs: x.avg_latency_ms,
        failRate: x.fail_rate
      })),
      qtypes: d.qtypes || {}
    }
  },

  async getQueryLogs(params: {
    page?: number
    pageSize?: number
    domain?: string
    client?: string
    qtype?: string
    status?: string
    minLatencyMs?: number
  }): Promise<QueryLogsData> {
    const qs = new URLSearchParams()
    if (params.page) qs.set('page', String(params.page))
    if (params.pageSize) qs.set('page_size', String(params.pageSize))
    if (params.domain) qs.set('domain', params.domain)
    if (params.client) qs.set('client', params.client)
    if (params.qtype && params.qtype !== 'all') qs.set('qtype', params.qtype)
    if (params.status && params.status !== 'all') qs.set('status', params.status)
    if (params.minLatencyMs && params.minLatencyMs > 0) qs.set('min_latency_ms', String(params.minLatencyMs))

    const d = await request<any>(`/logs/queries?${qs.toString()}`)
    return {
      total: d.total ?? 0,
      page: d.page ?? 1,
      pageSize: d.page_size ?? 50,
      items: (d.items || []).map(mapQueryRecord)
    }
  },

  async getConfigBundle(): Promise<ManagedConfigBundle> {
    return mapBundleFromApi(await request<any>('/config/bundle'))
  },

  async applyConfigBundle(bundle: ManagedConfigBundle): Promise<{
    bundle: ManagedConfigBundle
    testOutput: string
    restartOutput: string
  }> {
    const d = await request<any>('/config/apply', {
      method: 'PUT',
      body: JSON.stringify(mapBundleToApi(bundle))
    })
    return {
      bundle: mapBundleFromApi(d.bundle),
      testOutput: d.test_output || '',
      restartOutput: d.restart_output || ''
    }
  },

  async getRawConfig(): Promise<RawConfigData> {
    const d = await request<any>('/config/raw')
    return {
      content: d.content || '',
      hash: d.hash || '',
      hasBak: Boolean(d.has_bak)
    }
  },

  async validateRawConfig(content: string): Promise<string> {
    const d = await request<any>('/config/validate', {
      method: 'POST',
      body: JSON.stringify({ content })
    })
    return d.output || 'dnsmasq: syntax check OK.'
  },

  async putRawConfig(content: string, baseHash: string, restart = true): Promise<{
    raw: RawConfigData
    testOutput: string
    restartOutput: string
  }> {
    const d = await request<any>('/config/raw', {
      method: 'PUT',
      body: JSON.stringify({ content, base_hash: baseHash, restart })
    })
    return {
      raw: {
        content: d.raw?.content || content,
        hash: d.raw?.hash || '',
        hasBak: Boolean(d.raw?.has_bak)
      },
      testOutput: d.test_output || '',
      restartOutput: d.restart_output || ''
    }
  },

  async rollbackConfig(): Promise<{
    raw: RawConfigData
    testOutput: string
    restartOutput: string
  }> {
    const d = await request<any>('/config/rollback', { method: 'POST' })
    return {
      raw: {
        content: d.raw?.content || '',
        hash: d.raw?.hash || '',
        hasBak: Boolean(d.raw?.has_bak)
      },
      testOutput: d.test_output || '',
      restartOutput: d.restart_output || ''
    }
  },

  async testUpstream(server: string, port = 53): Promise<{ ok: boolean; latencyMs: number; error?: string }> {
    const d = await request<any>('/dns/upstreams/test', {
      method: 'POST',
      body: JSON.stringify({ server, port })
    })
    return { ok: Boolean(d.ok), latencyMs: d.latency_ms ?? 0, error: d.error }
  },

  async getLeases(): Promise<DhcpLease[]> {
    const list = await request<any[]>('/dhcp/leases')
    return (list || []).map((l) => ({
      expiryUnix: l.expiry_unix ?? 0,
      remainingText: l.remaining_text || '',
      mac: l.mac,
      ip: l.ip,
      hostname: l.hostname || '*',
      clientId: l.client_id || '',
      isStatic: Boolean(l.is_static)
    }))
  }
}

export function openLogsWebSocket(onRecord: (rec: QueryRecord) => void, onStateChange?: (connected: boolean) => void): WebSocket {
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const token = getAuthToken()
  const qs = token ? `?token=${encodeURIComponent(token)}` : ''
  const ws = new WebSocket(`${proto}//${window.location.host}/api/v1/logs/stream${qs}`)
  ws.onopen = () => onStateChange?.(true)
  ws.onclose = () => onStateChange?.(false)
  ws.onerror = () => onStateChange?.(false)
  ws.onmessage = (evt) => {
    try {
      const parsed = JSON.parse(evt.data)
      onRecord(mapQueryRecord(parsed))
    } catch {
      // ignore malformed frame
    }
  }
  return ws
}
