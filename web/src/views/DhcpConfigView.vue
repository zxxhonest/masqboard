<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { Edit3, Pin, Plus, RefreshCw, Search, Trash2 } from 'lucide-vue-next'
import { t } from '@/i18n'
import { useDnsmasqStore } from '@/stores/dnsmasq'
import type { DhcpHost, DhcpOption, DhcpRange } from '@/types/dnsmasq'

const store = useDnsmasqStore()
const activeTab = ref<'leases' | 'hosts' | 'ranges' | 'options' | 'settings'>('leases')

// Leases search
const leaseSearch = ref('')
const filteredLeases = computed(() => {
  const kw = leaseSearch.value.trim().toLowerCase()
  return store.leasesWithStaticFlag.filter((l) => {
    if (!kw) return true
    return (
      l.ip.toLowerCase().includes(kw) ||
      l.mac.toLowerCase().includes(kw) ||
      l.hostname.toLowerCase().includes(kw)
    )
  })
})

// Static Host Modal
const showHostModal = ref(false)
const editingHostId = ref<string | null>(null)
const hostForm = reactive({
  mac: '',
  ip: '',
  hostname: '',
  leaseTime: '24h',
  ignore: false,
  tag: 'lan',
  comment: ''
})

function openAddHost() {
  editingHostId.value = null
  Object.assign(hostForm, { mac: '', ip: '', hostname: '', leaseTime: '24h', ignore: false, tag: 'lan', comment: '' })
  showHostModal.value = true
}

function openEditHost(h: DhcpHost) {
  editingHostId.value = h.id
  Object.assign(hostForm, { ...h })
  showHostModal.value = true
}

function submitHost() {
  if (!hostForm.mac.trim()) return
  if (editingHostId.value) {
    const tItem = store.draft.dhcpHosts.find((h) => h.id === editingHostId.value)
    if (tItem) Object.assign(tItem, { ...hostForm })
  } else {
    store.draft.dhcpHosts.push({ id: `tmp-host-${Date.now()}`, ...hostForm })
  }
  showHostModal.value = false
}

function deleteHost(id: string) {
  store.draft.dhcpHosts = store.draft.dhcpHosts.filter((h) => h.id !== id)
}

// Range Modal
const showRangeModal = ref(false)
const editingRangeId = ref<string | null>(null)
const rangeForm = reactive({
  interfaceName: 'br-lan',
  startIp: '',
  endIp: '',
  netmask: '255.255.255.0',
  leaseTime: '12h',
  tag: '',
  comment: ''
})

function openAddRange() {
  editingRangeId.value = null
  Object.assign(rangeForm, { interfaceName: 'br-lan', startIp: '', endIp: '', netmask: '255.255.255.0', leaseTime: '12h', tag: '', comment: '' })
  showRangeModal.value = true
}

function openEditRange(r: DhcpRange) {
  editingRangeId.value = r.id
  Object.assign(rangeForm, { ...r })
  showRangeModal.value = true
}

function submitRange() {
  if (!rangeForm.startIp.trim() || !rangeForm.endIp.trim()) return
  if (editingRangeId.value) {
    const tItem = store.draft.dhcpRanges.find((r) => r.id === editingRangeId.value)
    if (tItem) Object.assign(tItem, { ...rangeForm })
  } else {
    store.draft.dhcpRanges.push({ id: `tmp-rng-${Date.now()}`, ...rangeForm })
  }
  showRangeModal.value = false
}

function deleteRange(id: string) {
  store.draft.dhcpRanges = store.draft.dhcpRanges.filter((r) => r.id !== id)
}

// Option Modal
const showOptionModal = ref(false)
const editingOptionId = ref<string | null>(null)
const optionForm = reactive({
  code: 'option:router',
  name: 'Option 3 (Router)',
  value: '',
  tag: '',
  comment: ''
})

function openAddOption() {
  editingOptionId.value = null
  Object.assign(optionForm, { code: 'option:router', name: 'Option 3 (Router)', value: '', tag: '', comment: '' })
  showOptionModal.value = true
}

function openEditOption(o: DhcpOption) {
  editingOptionId.value = o.id
  Object.assign(optionForm, { ...o })
  showOptionModal.value = true
}

function submitOption() {
  if (!optionForm.code.trim() || !optionForm.value.trim()) return
  if (editingOptionId.value) {
    const tItem = store.draft.dhcpOptions.find((o) => o.id === editingOptionId.value)
    if (tItem) Object.assign(tItem, { ...optionForm })
  } else {
    store.draft.dhcpOptions.push({ id: `tmp-opt-${Date.now()}`, ...optionForm })
  }
  showOptionModal.value = false
}

function deleteOption(id: string) {
  store.draft.dhcpOptions = store.draft.dhcpOptions.filter((o) => o.id !== id)
}
</script>

<template>
  <div>
    <div class="tabs">
      <button class="tab-btn" :class="{ active: activeTab === 'leases' }" @click="activeTab = 'leases'">
        {{ t('dhcp.tab.leases') }} ({{ store.leasesWithStaticFlag.length }})
      </button>
      <button class="tab-btn" :class="{ active: activeTab === 'hosts' }" @click="activeTab = 'hosts'">
        {{ t('dhcp.tab.hosts') }} ({{ store.draft.dhcpHosts.length }})
      </button>
      <button class="tab-btn" :class="{ active: activeTab === 'ranges' }" @click="activeTab = 'ranges'">
        {{ t('dhcp.tab.ranges') }} ({{ store.draft.dhcpRanges.length }})
      </button>
      <button class="tab-btn" :class="{ active: activeTab === 'options' }" @click="activeTab = 'options'">
        {{ t('dhcp.tab.options') }} ({{ store.draft.dhcpOptions.length }})
      </button>
      <button class="tab-btn" :class="{ active: activeTab === 'settings' }" @click="activeTab = 'settings'">
        {{ t('dhcp.tab.settings') }}
      </button>
    </div>

    <!-- Tab 1: Active Leases -->
    <div v-if="activeTab === 'leases'" class="card">
      <div class="card-header">
        <h3 class="card-title">{{ t('dhcp.leases.title') }} (<code class="mono">{{ store.committed.dhcpSettings.leaseFile }}</code>)</h3>
        <div style="display: flex; gap: 8px; align-items: center;">
          <button class="btn btn-sm" @click="store.refreshConfigAndLeases()">
            <RefreshCw :size="13" /> {{ t('common.refresh') }}
          </button>
          <div style="position: relative; width: 240px;">
            <input v-model="leaseSearch" class="input" :placeholder="t('dhcp.leases.search')" style="padding-left: 30px;" />
            <Search :size="14" style="position: absolute; left: 10px; top: 9px; color: #94a3b8;" />
          </div>
        </div>
      </div>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>{{ t('dhcp.leases.ip') }}</th>
              <th>{{ t('dhcp.leases.mac') }}</th>
              <th>{{ t('dhcp.leases.hostname') }}</th>
              <th>{{ t('dhcp.leases.remaining') }}</th>
              <th>{{ t('dhcp.leases.allocType') }}</th>
              <th>{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="l in filteredLeases" :key="l.mac">
              <td class="mono" style="font-weight: 600;">{{ l.ip }}</td>
              <td class="mono">{{ l.mac }}</td>
              <td>{{ l.hostname }}</td>
              <td class="mono" style="color: var(--text-secondary);">{{ l.remainingText }}</td>
              <td>
                <span class="badge" :class="l.isStatic ? 'badge-primary' : 'badge-neutral'">
                  {{ l.isStatic ? t('dhcp.leases.static') : t('dhcp.leases.dynamic') }}
                </span>
              </td>
              <td>
                <button
                  v-if="!l.isStatic"
                  class="btn btn-sm"
                  @click="store.convertLeaseToStatic(l)"
                >
                  <Pin :size="13" /> {{ t('dhcp.leases.toStatic') }}
                </button>
                <span v-else style="font-size: 12px; color: var(--text-muted);">{{ t('common.none') }}</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Tab 2: Static Hosts -->
    <div v-if="activeTab === 'hosts'" class="card">
      <div class="card-header">
        <h3 class="card-title">{{ t('dhcp.hosts.title') }} (<code class="mono">dhcp-host=</code>)</h3>
        <button class="btn btn-primary btn-sm" @click="openAddHost"><Plus :size="14" /> {{ t('dhcp.hosts.add') }}</button>
      </div>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>{{ t('dhcp.leases.mac') }}</th>
              <th>{{ t('dhcp.hosts.fixedIp') }}</th>
              <th>{{ t('dhcp.leases.hostname') }}</th>
              <th>{{ t('dhcp.hosts.leaseTime') }}</th>
              <th>{{ t('dhcp.hosts.tagPolicy') }}</th>
              <th>{{ t('common.comment') }}</th>
              <th>{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="h in store.draft.dhcpHosts" :key="h.id">
              <td class="mono">{{ h.mac }}</td>
              <td class="mono" style="font-weight: 600;">{{ h.ignore ? '-' : h.ip }}</td>
              <td>{{ h.hostname || '-' }}</td>
              <td class="mono">{{ h.ignore ? '-' : h.leaseTime }}</td>
              <td>
                <span v-if="h.ignore" class="badge badge-danger">{{ t('dhcp.hosts.ignored') }}</span>
                <span v-else-if="h.tag" class="badge badge-cyan mono">tag:{{ h.tag }}</span>
                <span v-else class="badge badge-neutral">{{ t('common.default') }}</span>
              </td>
              <td style="color: var(--text-secondary);">{{ h.comment || '-' }}</td>
              <td style="white-space: nowrap;">
                <button class="btn btn-ghost btn-sm" @click="openEditHost(h)"><Edit3 :size="13" /> {{ t('common.edit') }}</button>
                <button class="btn btn-ghost btn-sm" style="color: var(--danger);" @click="deleteHost(h.id)">
                  <Trash2 :size="13" /> {{ t('common.delete') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Tab 3: DHCP Ranges -->
    <div v-if="activeTab === 'ranges'" class="card">
      <div class="card-header">
        <h3 class="card-title">{{ t('dhcp.ranges.title') }} (<code class="mono">dhcp-range=</code>)</h3>
        <button class="btn btn-primary btn-sm" @click="openAddRange"><Plus :size="14" /> {{ t('dhcp.ranges.add') }}</button>
      </div>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>{{ t('dhcp.ranges.iface') }}</th>
              <th>{{ t('dhcp.ranges.range') }}</th>
              <th>{{ t('dhcp.ranges.netmask') }}</th>
              <th>{{ t('dhcp.ranges.defaultLease') }}</th>
              <th>{{ t('dhcp.ranges.tag') }}</th>
              <th>{{ t('common.comment') }}</th>
              <th>{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in store.draft.dhcpRanges" :key="r.id">
              <td class="mono">{{ r.interfaceName || t('common.all') }}</td>
              <td class="mono" style="font-weight: 600;">{{ r.startIp }} ~ {{ r.endIp }}</td>
              <td class="mono">{{ r.netmask }}</td>
              <td class="mono">{{ r.leaseTime }}</td>
              <td><span v-if="r.tag" class="badge badge-cyan mono">{{ r.tag }}</span><span v-else>-</span></td>
              <td style="color: var(--text-secondary);">{{ r.comment || '-' }}</td>
              <td style="white-space: nowrap;">
                <button class="btn btn-ghost btn-sm" @click="openEditRange(r)"><Edit3 :size="13" /> {{ t('common.edit') }}</button>
                <button class="btn btn-ghost btn-sm" style="color: var(--danger);" @click="deleteRange(r.id)">
                  <Trash2 :size="13" /> {{ t('common.delete') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Tab 4: DHCP Options -->
    <div v-if="activeTab === 'options'" class="card">
      <div class="card-header">
        <h3 class="card-title">{{ t('dhcp.options.title') }} (<code class="mono">dhcp-option=</code>)</h3>
        <button class="btn btn-primary btn-sm" @click="openAddOption"><Plus :size="14" /> {{ t('dhcp.options.add') }}</button>
      </div>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>{{ t('dhcp.options.code') }}</th>
              <th>{{ t('dhcp.options.desc') }}</th>
              <th>{{ t('dhcp.options.value') }}</th>
              <th>{{ t('dhcp.options.scope') }}</th>
              <th>{{ t('common.comment') }}</th>
              <th>{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="o in store.draft.dhcpOptions" :key="o.id">
              <td class="mono">{{ o.code }}</td>
              <td>{{ o.name }}</td>
              <td class="mono" style="font-weight: 600;">{{ o.value }}</td>
              <td><span v-if="o.tag" class="badge badge-cyan mono">tag:{{ o.tag }}</span><span v-else class="badge badge-neutral">{{ t('common.global') }}</span></td>
              <td style="color: var(--text-secondary);">{{ o.comment || '-' }}</td>
              <td style="white-space: nowrap;">
                <button class="btn btn-ghost btn-sm" @click="openEditOption(o)"><Edit3 :size="13" /> {{ t('common.edit') }}</button>
                <button class="btn btn-ghost btn-sm" style="color: var(--danger);" @click="deleteOption(o.id)">
                  <Trash2 :size="13" /> {{ t('common.delete') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Tab 5: DHCP Global Settings -->
    <div v-if="activeTab === 'settings'" class="card">
      <div class="card-header">
        <h3 class="card-title">{{ t('dhcp.settings.title') }}</h3>
      </div>
      <div class="card-body">
        <div class="form-grid" style="margin-bottom: 16px;">
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.settings.leaseFile') }}</label>
            <input v-model="store.draft.dhcpSettings.leaseFile" class="input mono" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.settings.leaseMax') }}</label>
            <input v-model.number="store.draft.dhcpSettings.leaseMax" type="number" class="input mono" />
          </div>
        </div>
        <label class="switch-row" style="max-width: 560px;">
          <div>
            <div style="font-weight: 600;">{{ t('dhcp.settings.auth') }}</div>
            <div class="form-hint">{{ t('dhcp.settings.authHint') }}</div>
          </div>
          <input v-model="store.draft.dhcpSettings.authoritative" type="checkbox" class="switch-input" />
        </label>
      </div>
    </div>

    <!-- Host Modal -->
    <div v-if="showHostModal" class="modal-backdrop" @click.self="showHostModal = false">
      <div class="modal-box">
        <div class="modal-header">
          <h3 class="card-title">{{ editingHostId ? t('dhcp.hosts.modalEdit') : t('dhcp.hosts.modalAdd') }}</h3>
        </div>
        <div class="modal-body">
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.leases.mac') }} *</label>
            <input v-model="hostForm.mac" class="input mono" placeholder="aa:bb:cc:dd:ee:ff" />
          </div>
          <label class="switch-row">
            <div>
              <div style="font-weight: 600;">{{ t('dhcp.hosts.ignoreSwitch') }}</div>
              <div class="form-hint">{{ t('dhcp.hosts.ignoreHint') }}</div>
            </div>
            <input v-model="hostForm.ignore" type="checkbox" class="switch-input" />
          </label>
          <template v-if="!hostForm.ignore">
            <div class="form-field">
              <label class="form-label">{{ t('dhcp.hosts.fixedIp') }}</label>
              <input v-model="hostForm.ip" class="input mono" placeholder="192.168.1.100" />
            </div>
            <div class="form-field">
              <label class="form-label">{{ t('dhcp.leases.hostname') }}</label>
              <input v-model="hostForm.hostname" class="input mono" placeholder="nas-server" />
            </div>
            <div class="form-field">
              <label class="form-label">{{ t('dhcp.hosts.leaseTime') }}</label>
              <input v-model="hostForm.leaseTime" class="input mono" placeholder="24h / infinite" />
            </div>
          </template>
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.ranges.tag') }}</label>
            <input v-model="hostForm.tag" class="input mono" :placeholder="t('common.optional')" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('common.comment') }}</label>
            <input v-model="hostForm.comment" class="input" />
          </div>
        </div>
        <div class="modal-footer">
          <button class="btn" @click="showHostModal = false">{{ t('common.cancel') }}</button>
          <button class="btn btn-primary" @click="submitHost">{{ t('common.saveToDraft') }}</button>
        </div>
      </div>
    </div>

    <!-- Range Modal -->
    <div v-if="showRangeModal" class="modal-backdrop" @click.self="showRangeModal = false">
      <div class="modal-box">
        <div class="modal-header">
          <h3 class="card-title">{{ editingRangeId ? t('dhcp.ranges.modalEdit') : t('dhcp.ranges.modalAdd') }}</h3>
        </div>
        <div class="modal-body">
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.ranges.iface') }}</label>
            <input v-model="rangeForm.interfaceName" class="input mono" placeholder="br-lan" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.ranges.startIp') }}</label>
            <input v-model="rangeForm.startIp" class="input mono" placeholder="192.168.1.100" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.ranges.endIp') }}</label>
            <input v-model="rangeForm.endIp" class="input mono" placeholder="192.168.1.220" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.ranges.netmask') }}</label>
            <input v-model="rangeForm.netmask" class="input mono" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.ranges.defaultLease') }}</label>
            <input v-model="rangeForm.leaseTime" class="input mono" placeholder="12h" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.ranges.tag') }} (set:tag)</label>
            <input v-model="rangeForm.tag" class="input mono" :placeholder="t('common.optional')" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('common.comment') }}</label>
            <input v-model="rangeForm.comment" class="input" />
          </div>
        </div>
        <div class="modal-footer">
          <button class="btn" @click="showRangeModal = false">{{ t('common.cancel') }}</button>
          <button class="btn btn-primary" @click="submitRange">{{ t('common.saveToDraft') }}</button>
        </div>
      </div>
    </div>

    <!-- Option Modal -->
    <div v-if="showOptionModal" class="modal-backdrop" @click.self="showOptionModal = false">
      <div class="modal-box">
        <div class="modal-header">
          <h3 class="card-title">{{ editingOptionId ? t('dhcp.options.modalEdit') : t('dhcp.options.modalAdd') }}</h3>
        </div>
        <div class="modal-body">
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.options.code') }} *</label>
            <select v-model="optionForm.code" class="select mono">
              <option value="option:router">option:router (3)</option>
              <option value="option:dns-server">option:dns-server (6)</option>
              <option value="option:domain-name">option:domain-name (15)</option>
              <option value="option:ntp-server">option:ntp-server (42)</option>
              <option value="option:mtu">option:mtu (26)</option>
            </select>
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.options.desc') }}</label>
            <input v-model="optionForm.name" class="input" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.options.value') }} *</label>
            <input v-model="optionForm.value" class="input mono" placeholder="192.168.1.1" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('dhcp.options.scope') }} (tag)</label>
            <input v-model="optionForm.tag" class="input mono" :placeholder="t('common.optional')" />
          </div>
          <div class="form-field">
            <label class="form-label">{{ t('common.comment') }}</label>
            <input v-model="optionForm.comment" class="input" />
          </div>
        </div>
        <div class="modal-footer">
          <button class="btn" @click="showOptionModal = false">{{ t('common.cancel') }}</button>
          <button class="btn btn-primary" @click="submitOption">{{ t('common.saveToDraft') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>
