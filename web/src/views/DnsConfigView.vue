<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { Edit3, Plus, Search, Trash2, Zap } from 'lucide-vue-next'
import { t } from '@/i18n'
import { useDnsmasqStore } from '@/stores/dnsmasq'
import type { DnsRecord, DnsRecordType, UpstreamServer } from '@/types/dnsmasq'

const store = useDnsmasqStore()
const activeTab = ref<'upstreams' | 'records' | 'settings'>('upstreams')

// Upstream modal state
const showUpstreamModal = ref(false)
const editingUpstreamId = ref<string | null>(null)
const upstreamForm = reactive({
  domain: '',
  server: '',
  port: 53,
  comment: ''
})

function openAddUpstream() {
  editingUpstreamId.value = null
  Object.assign(upstreamForm, { domain: '', server: '', port: 53, comment: '' })
  showUpstreamModal.value = true
}

function openEditUpstream(u: UpstreamServer) {
  editingUpstreamId.value = u.id
  Object.assign(upstreamForm, { domain: u.domain, server: u.server, port: u.port, comment: u.comment })
  showUpstreamModal.value = true
}

function submitUpstream() {
  if (!upstreamForm.server.trim()) return
  if (editingUpstreamId.value) {
    const target = store.draft.upstreams.find((u) => u.id === editingUpstreamId.value)
    if (target) {
      target.domain = upstreamForm.domain.trim()
      target.server = upstreamForm.server.trim()
      target.port = upstreamForm.port || 53
      target.comment = upstreamForm.comment.trim()
    }
  } else {
    store.draft.upstreams.push({
      id: `tmp-up-${Date.now()}`,
      domain: upstreamForm.domain.trim(),
      server: upstreamForm.server.trim(),
      port: upstreamForm.port || 53,
      comment: upstreamForm.comment.trim(),
      lastTestMs: null,
      lastTestOk: null
    })
  }
  showUpstreamModal.value = false
}

function deleteUpstream(id: string) {
  store.draft.upstreams = store.draft.upstreams.filter((u) => u.id !== id)
}

async function testUpstream(u: UpstreamServer) {
  await store.testUpstreamServer(u)
}

// Records filter & modal state
const recordKeyword = ref('')
const recordTypeFilter = ref<string>('all')
const showRecordModal = ref(false)
const editingRecordId = ref<string | null>(null)
const recordForm = reactive<{ type: DnsRecordType; domain: string; value: string; comment: string }>({
  type: 'host',
  domain: '',
  value: '',
  comment: ''
})

const filteredRecords = computed(() => {
  const kw = recordKeyword.value.trim().toLowerCase()
  return store.draft.dnsRecords.filter((r) => {
    if (recordTypeFilter.value !== 'all' && r.type !== recordTypeFilter.value) return false
    if (kw && !r.domain.toLowerCase().includes(kw) && !r.value.toLowerCase().includes(kw) && !r.comment.toLowerCase().includes(kw)) {
      return false
    }
    return true
  })
})

function openAddRecord() {
  editingRecordId.value = null
  Object.assign(recordForm, { type: 'host', domain: '', value: '', comment: '' })
  showRecordModal.value = true
}

function openEditRecord(r: DnsRecord) {
  editingRecordId.value = r.id
  Object.assign(recordForm, { type: r.type, domain: r.domain, value: r.value, comment: r.comment })
  showRecordModal.value = true
}

function submitRecord() {
  if (!recordForm.domain.trim()) return
  const val = recordForm.type === 'block' ? '0.0.0.0' : recordForm.value.trim()
  if (editingRecordId.value) {
    const target = store.draft.dnsRecords.find((r) => r.id === editingRecordId.value)
    if (target) {
      target.type = recordForm.type
      target.domain = recordForm.domain.trim()
      target.value = val
      target.comment = recordForm.comment.trim()
    }
  } else {
    store.draft.dnsRecords.unshift({
      id: `tmp-rec-${Date.now()}`,
      type: recordForm.type,
      domain: recordForm.domain.trim(),
      value: val,
      comment: recordForm.comment.trim()
    })
  }
  showRecordModal.value = false
}

function deleteRecord(id: string) {
  store.draft.dnsRecords = store.draft.dnsRecords.filter((r) => r.id !== id)
}

const recordTypeBadge = computed<Record<DnsRecordType, { label: string; cls: string }>>(() => ({
  host: { label: t('dns.records.typeHost'), cls: 'badge-primary' },
  address: { label: t('dns.records.typeAddress'), cls: 'badge-cyan' },
  cname: { label: t('dns.records.typeCname'), cls: 'badge-success' },
  block: { label: t('dns.records.typeBlock'), cls: 'badge-purple' }
}))
</script>

<template>
  <div>
    <div class="tabs">
      <button class="tab-btn" :class="{ active: activeTab === 'upstreams' }" @click="activeTab = 'upstreams'">
        {{ t('dns.tab.upstreams') }} ({{ store.draft.upstreams.length }})
      </button>
      <button class="tab-btn" :class="{ active: activeTab === 'records' }" @click="activeTab = 'records'">
        {{ t('dns.tab.records') }} ({{ store.draft.dnsRecords.length }})
      </button>
      <button class="tab-btn" :class="{ active: activeTab === 'settings' }" @click="activeTab = 'settings'">
        {{ t('dns.tab.settings') }}
      </button>
    </div>

    <!-- Tab 1: Upstreams -->
    <div v-if="activeTab === 'upstreams'" class="card">
      <div class="card-header">
        <div>
          <h3 class="card-title">{{ t('dns.upstreams.title') }} (<code class="mono">server=</code>)</h3>
        </div>
        <button class="btn btn-primary btn-sm" @click="openAddUpstream">
          <Plus :size="14" /> {{ t('dns.upstreams.add') }}
        </button>
      </div>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>{{ t('dns.upstreams.domain') }}</th>
              <th>{{ t('dns.upstreams.server') }}</th>
              <th>{{ t('dns.upstreams.port') }}</th>
              <th>{{ t('dns.upstreams.probe') }}</th>
              <th>{{ t('common.comment') }}</th>
              <th>{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="u in store.draft.upstreams" :key="u.id">
              <td>
                <span v-if="u.domain" class="badge badge-primary mono">{{ u.domain }}</span>
                <span v-else class="badge badge-neutral">{{ t('dns.upstreams.global') }}</span>
              </td>
              <td class="mono" style="font-weight: 600;">{{ u.server }}</td>
              <td class="mono">{{ u.port }}</td>
              <td>
                <span v-if="u.lastTestMs !== null && u.lastTestMs !== undefined" class="badge badge-success mono">
                  {{ u.lastTestMs }} ms
                </span>
                <span v-else style="color: var(--text-muted); font-size: 12px;">{{ t('dns.upstreams.untested') }}</span>
              </td>
              <td style="color: var(--text-secondary);">{{ u.comment || '-' }}</td>
              <td style="white-space: nowrap;">
                <button class="btn btn-ghost btn-sm" @click="testUpstream(u)"><Zap :size="13" /> {{ t('dns.upstreams.test') }}</button>
                <button class="btn btn-ghost btn-sm" @click="openEditUpstream(u)"><Edit3 :size="13" /> {{ t('common.edit') }}</button>
                <button class="btn btn-ghost btn-sm" style="color: var(--danger);" @click="deleteUpstream(u.id)">
                  <Trash2 :size="13" /> {{ t('common.delete') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Tab 2: Records -->
    <div v-if="activeTab === 'records'" class="card">
      <div class="card-header">
        <h3 class="card-title">{{ t('dns.records.title') }}</h3>
        <button class="btn btn-primary btn-sm" @click="openAddRecord">
          <Plus :size="14" /> {{ t('dns.records.add') }}
        </button>
      </div>
      <div class="card-body" style="padding-bottom: 10px;">
        <div class="toolbar">
          <div style="position: relative; width: 240px;">
            <input v-model="recordKeyword" class="input" :placeholder="t('dns.records.searchPlaceholder')" style="padding-left: 30px;" />
            <Search :size="14" style="position: absolute; left: 10px; top: 9px; color: #94a3b8;" />
          </div>
          <select v-model="recordTypeFilter" class="select" style="width: 190px;">
            <option value="all">{{ t('dns.records.allTypes') }}</option>
            <option value="host">{{ t('dns.records.typeHost') }}</option>
            <option value="address">{{ t('dns.records.typeAddress') }}</option>
            <option value="cname">{{ t('dns.records.typeCname') }}</option>
            <option value="block">{{ t('dns.records.typeBlock') }}</option>
          </select>
        </div>
      </div>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>{{ t('dns.records.type') }}</th>
              <th>{{ t('dns.records.domain') }}</th>
              <th>{{ t('dns.records.target') }}</th>
              <th>{{ t('common.comment') }}</th>
              <th>{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in filteredRecords" :key="r.id">
              <td>
                <span class="badge" :class="recordTypeBadge[r.type].cls">{{ recordTypeBadge[r.type].label }}</span>
              </td>
              <td class="mono" style="font-weight: 600;">{{ r.domain }}</td>
              <td class="mono">{{ r.value }}</td>
              <td style="color: var(--text-secondary);">{{ r.comment || '-' }}</td>
              <td style="white-space: nowrap;">
                <button class="btn btn-ghost btn-sm" @click="openEditRecord(r)"><Edit3 :size="13" /> {{ t('common.edit') }}</button>
                <button class="btn btn-ghost btn-sm" style="color: var(--danger);" @click="deleteRecord(r.id)">
                  <Trash2 :size="13" /> {{ t('common.delete') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Tab 3: Settings -->
    <div v-if="activeTab === 'settings'" class="card">
      <div class="card-header">
        <h3 class="card-title">{{ t('dns.settings.title') }}</h3>
      </div>
      <div class="card-body">
        <div class="form-grid" style="margin-bottom: 18px;">
          <div class="form-field">
            <label class="form-label">{{ t('dns.settings.port') }}</label>
            <input v-model.number="store.draft.dnsSettings.port" type="number" class="input mono" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dns.settings.cacheSize') }}</label>
            <input v-model.number="store.draft.dnsSettings.cacheSize" type="number" class="input mono" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dns.settings.forwardMax') }}</label>
            <input v-model.number="store.draft.dnsSettings.dnsForwardMax" type="number" class="input mono" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dns.settings.interfaces') }}</label>
            <input v-model="store.draft.dnsSettings.interfaces" class="input mono" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dns.settings.listenAddr') }}</label>
            <input v-model="store.draft.dnsSettings.listenAddresses" class="input mono" />
          </div>
        </div>

        <div class="form-grid">
          <label class="switch-row">
            <div>
              <div style="font-weight: 600;">{{ t('dns.settings.logExtra') }}</div>
              <div class="form-hint">{{ t('dns.settings.logExtraHint') }}</div>
            </div>
            <input v-model="store.draft.dnsSettings.logQueriesExtra" type="checkbox" class="switch-input" />
          </label>

          <label class="switch-row">
            <div>
              <div style="font-weight: 600;">{{ t('dns.settings.noResolv') }}</div>
              <div class="form-hint">{{ t('dns.settings.noResolvHint') }}</div>
            </div>
            <input v-model="store.draft.dnsSettings.noResolv" type="checkbox" class="switch-input" />
          </label>

          <label class="switch-row">
            <div>
              <div style="font-weight: 600;">{{ t('dns.settings.bindIf') }}</div>
              <div class="form-hint">{{ t('dns.settings.bindIfHint') }}</div>
            </div>
            <input v-model="store.draft.dnsSettings.bindInterfaces" type="checkbox" class="switch-input" />
          </label>

          <label class="switch-row">
            <div>
              <div style="font-weight: 600;">{{ t('dns.settings.domainNeeded') }}</div>
              <div class="form-hint">{{ t('dns.settings.domainNeededHint') }}</div>
            </div>
            <input v-model="store.draft.dnsSettings.domainNeeded" type="checkbox" class="switch-input" />
          </label>

          <label class="switch-row">
            <div>
              <div style="font-weight: 600;">{{ t('dns.settings.bogusPriv') }}</div>
              <div class="form-hint">{{ t('dns.settings.bogusPrivHint') }}</div>
            </div>
            <input v-model="store.draft.dnsSettings.bogusPriv" type="checkbox" class="switch-input" />
          </label>

          <label class="switch-row">
            <div>
              <div style="font-weight: 600;">{{ t('dns.settings.strictOrder') }}</div>
              <div class="form-hint">{{ t('dns.settings.strictOrderHint') }}</div>
            </div>
            <input v-model="store.draft.dnsSettings.strictOrder" type="checkbox" class="switch-input" />
          </label>

          <label class="switch-row">
            <div>
              <div style="font-weight: 600;">{{ t('dns.settings.allServers') }}</div>
              <div class="form-hint">{{ t('dns.settings.allServersHint') }}</div>
            </div>
            <input v-model="store.draft.dnsSettings.allServers" type="checkbox" class="switch-input" />
          </label>

          <label class="switch-row">
            <div>
              <div style="font-weight: 600;">{{ t('dns.settings.noNegcache') }}</div>
              <div class="form-hint">{{ t('dns.settings.noNegcacheHint') }}</div>
            </div>
            <input v-model="store.draft.dnsSettings.noNegcache" type="checkbox" class="switch-input" />
          </label>
        </div>
      </div>
    </div>

    <!-- Upstream Modal -->
    <div v-if="showUpstreamModal" class="modal-backdrop" @click.self="showUpstreamModal = false">
      <div class="modal-box">
        <div class="modal-header">
          <h3 class="card-title">{{ editingUpstreamId ? t('dns.upstreams.modalEdit') : t('dns.upstreams.modalAdd') }}</h3>
        </div>
        <div class="modal-body">
          <div class="form-field">
            <label class="form-label">{{ t('dns.upstreams.domainField') }}</label>
            <input v-model="upstreamForm.domain" class="input mono" placeholder="corp.internal" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dns.upstreams.serverField') }}</label>
            <input v-model="upstreamForm.server" class="input mono" placeholder="223.5.5.5" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dns.upstreams.port') }}</label>
            <input v-model.number="upstreamForm.port" type="number" class="input mono" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('common.comment') }}</label>
            <input v-model="upstreamForm.comment" class="input" />
          </div>
        </div>
        <div class="modal-footer">
          <button class="btn" @click="showUpstreamModal = false">{{ t('common.cancel') }}</button>
          <button class="btn btn-primary" @click="submitUpstream">{{ t('common.saveToDraft') }}</button>
        </div>
      </div>
    </div>

    <!-- Record Modal -->
    <div v-if="showRecordModal" class="modal-backdrop" @click.self="showRecordModal = false">
      <div class="modal-box">
        <div class="modal-header">
          <h3 class="card-title">{{ editingRecordId ? t('dns.records.modalEdit') : t('dns.records.modalAdd') }}</h3>
        </div>
        <div class="modal-body">
          <div class="form-field">
            <label class="form-label">{{ t('dns.records.ruleType') }}</label>
            <select v-model="recordForm.type" class="select">
              <option value="host">{{ t('dns.records.typeHost') }}</option>
              <option value="address">{{ t('dns.records.typeAddress') }}</option>
              <option value="cname">{{ t('dns.records.typeCname') }}</option>
              <option value="block">{{ t('dns.records.typeBlock') }}</option>
            </select>
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dns.records.domain') }} *</label>
            <input v-model="recordForm.domain" class="input mono" placeholder="nas.home.arpa" />
          </div>
          <div v-if="recordForm.type !== 'block'" class="form-field">
            <label class="form-label">{{ recordForm.type === 'cname' ? t('dns.records.targetHost') : t('dns.records.targetIp') }}</label>
            <input v-model="recordForm.value" class="input mono" :placeholder="recordForm.type === 'cname' ? 'nas.home.arpa' : '192.168.1.10'" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('common.comment') }}</label>
            <input v-model="recordForm.comment" class="input" />
          </div>
        </div>
        <div class="modal-footer">
          <button class="btn" @click="showRecordModal = false">{{ t('common.cancel') }}</button>
          <button class="btn btn-primary" @click="submitRecord">{{ t('common.saveToDraft') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>
