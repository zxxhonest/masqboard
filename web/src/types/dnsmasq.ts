export type TimeRange = '15m' | '1h' | '6h' | '24h'

export type QueryStatus =
  | 'cached'
  | 'local'
  | 'upstream'
  | 'nxdomain'
  | 'blocked'
  | 'failed'
  | 'timeout'

export interface SystemStatus {
  active: boolean
  subState: 'running' | 'stopped' | 'reloading' | string
  version: string
  pid: number
  uptimeSeconds: number
  cpuPercent: number
  memoryMb: number
  mockMode: boolean
  configPendingRestart: boolean
  loggingCheck: {
    logQueriesExtra: boolean
    journaldReady: boolean
    warning: string
  }
}

export interface LatencyBucket {
  label: string
  count: number
}

export interface DashboardOverview {
  totalQueries: number
  qps: number
  cacheHitRate: number
  activeLeases: number
  cacheSizeLimit: number
  statusDistribution: Record<QueryStatus, number>
  latency: {
    p50Ms: number
    p95Ms: number
    p99Ms: number
    buckets: LatencyBucket[]
  }
}

export interface TimeseriesPoint {
  time: string
  qps: number
  cacheHitRate: number
  p50Ms: number
  p95Ms: number
}

export interface TopDomainItem {
  domain: string
  count: number
  ratio: number
}

export interface TopClientItem {
  ip: string
  hostname: string
  count: number
  ratio: number
}

export interface UpstreamStatItem {
  server: string
  queries: number
  avgLatencyMs: number
  failRate: number
}

export interface QueryRecord {
  id: string
  timestamp: string
  serial: string
  clientIp: string
  clientHost: string
  domain: string
  qtype: 'A' | 'AAAA' | 'CNAME' | 'HTTPS' | 'PTR' | 'SRV' | 'TXT' | 'MX'
  status: QueryStatus
  answers: string[]
  upstream: string
  latencyMs: number
}

export interface DnsSettings {
  port: number
  interfaces: string
  listenAddresses: string
  bindInterfaces: boolean
  cacheSize: number
  domainNeeded: boolean
  bogusPriv: boolean
  noResolv: boolean
  strictOrder: boolean
  allServers: boolean
  noNegcache: boolean
  dnssec: boolean
  dnsForwardMax: number
  logQueriesExtra: boolean
}

export interface UpstreamServer {
  id: string
  domain: string
  server: string
  port: number
  comment: string
  lastTestMs?: number | null
  lastTestOk?: boolean | null
}

export type DnsRecordType = 'address' | 'host' | 'cname' | 'block'

export interface DnsRecord {
  id: string
  type: DnsRecordType
  domain: string
  value: string
  comment: string
}

export interface DhcpSettings {
  authoritative: boolean
  leaseFile: string
  leaseMax: number
}

export interface DhcpRange {
  id: string
  interfaceName: string
  startIp: string
  endIp: string
  netmask: string
  leaseTime: string
  tag: string
  comment: string
}

export interface DhcpHost {
  id: string
  mac: string
  ip: string
  hostname: string
  leaseTime: string
  ignore: boolean
  tag: string
  comment: string
}

export interface DhcpOption {
  id: string
  code: string
  name: string
  value: string
  tag: string
  comment: string
}

export interface DhcpLease {
  expiryUnix: number
  remainingText: string
  mac: string
  ip: string
  hostname: string
  clientId: string
  isStatic: boolean
}

export interface ConfigDiffLine {
  type: 'add' | 'remove' | 'modify'
  section: string
  before?: string
  after?: string
}
