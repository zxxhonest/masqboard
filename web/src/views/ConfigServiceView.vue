<script setup lang="ts">
import { ref, watch } from 'vue'
import {
  CheckCircle2,
  FileCode2,
  History,
  Play,
  RefreshCw,
  RotateCcw,
  Save,
  Search,
  ShieldAlert,
  Square,
  Terminal,
  Trash2
} from 'lucide-vue-next'
import { api, type DiagnoseResult } from '@/api/client'
import { t } from '@/i18n'
import { useDnsmasqStore } from '@/stores/dnsmasq'

const store = useDnsmasqStore()

const editorText = ref(store.rawConfigText)
const testOutput = ref<string>('')
const testPassed = ref<boolean | null>(null)

// Built-in DNS diagnostic tool
const diagDomain = ref('example.com')
const diagType = ref('A')
const diagResult = ref<DiagnoseResult | null>(null)
const diagLoading = ref(false)

watch(
  () => store.rawConfigText,
  (val) => {
    editorText.value = val
  }
)

function onEditorInput(e: Event) {
  const val = (e.target as HTMLTextAreaElement).value
  editorText.value = val
  store.rawConfigText = val
  store.rawEdited = true
}

async function handleValidateOnly() {
  testOutput.value = t('cfg.outputTesting')
  const res = await store.validateRawText(editorText.value)
  testPassed.value = res.ok
  testOutput.value = res.output
}

async function handleSaveApply() {
  const res = await store.saveAndApply()
  testPassed.value = res.ok
  testOutput.value = res.output
}

async function handleRollback() {
  const res = await store.rollbackBackup()
  testPassed.value = res.ok
  testOutput.value = res.output
}

async function handleDiagnose() {
  if (!diagDomain.value.trim()) return
  diagLoading.value = true
  try {
    diagResult.value = await api.diagnose(diagDomain.value.trim(), diagType.value)
  } catch (err) {
    store.notify(err instanceof Error ? err.message : 'Lookup failed', 'error')
  } finally {
    diagLoading.value = false
  }
}
</script>

<template>
  <div>
    <!-- Service Control Card -->
    <div class="card" style="margin-bottom: 18px;">
      <div class="card-header">
        <h3 class="card-title"><Terminal :size="15" /> {{ t('cfg.svcTitle') }}</h3>
        <div style="display: flex; gap: 8px; flex-wrap: wrap;">
          <button
            class="btn btn-sm"
            :disabled="store.systemStatus.active"
            @click="store.runServiceAction('start')"
          >
            <Play :size="13" /> {{ t('cfg.start') }}
          </button>
          <button
            class="btn btn-danger btn-sm"
            :disabled="!store.systemStatus.active"
            @click="store.runServiceAction('stop')"
          >
            <Square :size="13" /> {{ t('cfg.stop') }}
          </button>
          <button class="btn btn-sm" @click="store.runServiceAction('restart')">
            <RefreshCw :size="13" /> {{ t('cfg.restart') }}
          </button>
          <button class="btn btn-sm" @click="store.runServiceAction('reload')">
            <RotateCcw :size="13" /> {{ t('cfg.reload') }}
          </button>
          <button class="btn btn-sm" @click="store.runServiceAction('clear-cache')">
            <Trash2 :size="13" /> {{ t('cfg.clearCache') }}
          </button>
        </div>
      </div>
      <div class="card-body">
        <div class="form-grid">
          <div class="switch-row">
            <div>
              <div style="font-weight: 600;">{{ t('cfg.svcStatus') }}</div>
              <div class="form-hint mono">PID {{ store.systemStatus.pid }} · v{{ store.systemStatus.version }}</div>
            </div>
            <span class="badge" :class="store.systemStatus.active ? 'badge-success' : 'badge-danger'">
              {{ store.systemStatus.active ? 'active (running)' : 'inactive (dead)' }}
            </span>
          </div>

          <div class="switch-row">
            <div>
              <div style="font-weight: 600;">{{ t('cfg.journalStatus') }}</div>
              <div class="form-hint">{{ store.systemStatus.loggingCheck.warning || t('cfg.journalHint') }}</div>
            </div>
            <span
              class="badge"
              :class="store.systemStatus.loggingCheck.journaldReady ? 'badge-success' : 'badge-warning'"
            >
              {{ store.systemStatus.loggingCheck.journaldReady ? t('cfg.journalReady') : t('cfg.journalWarn') }}
            </span>
          </div>

          <div class="switch-row">
            <div>
              <div style="font-weight: 600;">{{ t('cfg.writeProtect') }}</div>
              <div class="form-hint">{{ t('cfg.writeProtectHint') }}</div>
            </div>
            <span class="badge badge-primary">{{ t('cfg.atomicWrite') }}</span>
          </div>
        </div>
      </div>
    </div>

    <!-- Built-in DNS Diagnostic Tool -->
    <div class="card" style="margin-bottom: 18px;">
      <div class="card-header">
        <h3 class="card-title"><Search :size="15" /> {{ t('cfg.diagTitle') }}</h3>
      </div>
      <div class="card-body">
        <div class="toolbar" style="margin-bottom: 0;">
          <input v-model="diagDomain" class="input mono" style="width: 260px;" :placeholder="t('cfg.diagPlaceholder')" @keyup.enter="handleDiagnose" />
          <select v-model="diagType" class="select" style="width: 110px;">
            <option value="A">A</option>
            <option value="AAAA">AAAA</option>
            <option value="CNAME">CNAME</option>
            <option value="TXT">TXT</option>
          </select>
          <button class="btn btn-primary btn-sm" :disabled="diagLoading" @click="handleDiagnose">
            {{ diagLoading ? t('cfg.diagTesting') : t('cfg.diagRun') }}
          </button>
          <template v-if="diagResult">
            <span class="badge" :class="diagResult.error ? 'badge-danger' : 'badge-success'">
              {{ diagResult.error ? `${t('cfg.diagFail')}: ${diagResult.error}` : `${t('cfg.diagResult')}: ${diagResult.answers.join(', ')}` }}
            </span>
            <span class="badge badge-neutral mono">{{ diagResult.latencyMs }} ms ({{ diagResult.server }})</span>
          </template>
        </div>
      </div>
    </div>

    <!-- Pending Diff Preview -->
    <div v-if="store.hasPendingChanges" class="card" style="margin-bottom: 18px; border-color: #fcd34d;">
      <div class="card-header" style="background: #fffbeb;">
        <h3 class="card-title" style="color: #92400e;">
          <ShieldAlert :size="15" /> {{ t('cfg.diffTitle', { count: store.pendingDiffs.length }) }}
        </h3>
        <div style="display: flex; gap: 8px;">
          <button class="btn btn-sm" @click="store.discardChanges()">{{ t('cfg.discardAll') }}</button>
          <button class="btn btn-primary btn-sm" :disabled="store.applying" @click="handleSaveApply">
            <Save :size="14" /> {{ store.applying ? t('cfg.applying') : t('layout.saveAndApply') }}
          </button>
        </div>
      </div>
      <div class="card-body">
        <div class="diff-box">
          <div v-for="(d, idx) in store.pendingDiffs" :key="idx" style="margin-bottom: 6px;">
            <span style="color: #94a3b8;">[{{ d.section }}]</span>
            <div v-if="d.before" class="diff-remove">- {{ d.before }}</div>
            <div v-if="d.after" class="diff-add">+ {{ d.after }}</div>
          </div>
        </div>
      </div>
    </div>

    <!-- Raw Config Editor -->
    <div class="card">
      <div class="card-header">
        <div style="display: flex; align-items: center; gap: 10px;">
          <h3 class="card-title"><FileCode2 :size="15" /> <code class="mono">/etc/dnsmasq.conf</code> {{ t('cfg.editorTitle') }}</h3>
          <span v-if="store.rawEdited" class="badge badge-purple">{{ t('cfg.editorManual') }}</span>
          <span v-else class="badge badge-neutral">{{ t('cfg.editorSynced') }}</span>
        </div>
        <div style="display: flex; gap: 8px;">
          <button class="btn btn-sm" :disabled="!store.hasBackup || store.applying" @click="handleRollback">
            <History :size="13" /> {{ t('cfg.rollback') }}
          </button>
          <button class="btn btn-sm" @click="handleValidateOnly">
            <CheckCircle2 :size="13" /> {{ t('cfg.validateOnly') }}
          </button>
          <button class="btn btn-primary btn-sm" :disabled="store.applying" @click="handleSaveApply">
            <Save :size="13" /> {{ t('layout.saveAndApply') }}
          </button>
        </div>
      </div>
      <div class="card-body">
        <textarea
          class="code-editor"
          :value="editorText"
          spellcheck="false"
          @input="onEditorInput"
        />

        <div style="margin-top: 12px;">
          <div style="font-size: 12px; font-weight: 600; color: var(--text-secondary); margin-bottom: 6px;">
            {{ t('cfg.outputLabel') }}
          </div>
          <pre
            class="diff-box"
            style="margin: 0; white-space: pre-wrap;"
            :style="{ color: testPassed === false ? '#f87171' : testPassed === true ? '#4ade80' : '#cbd5e1' }"
          >{{ testOutput || t('cfg.outputReady') }}</pre>
        </div>
      </div>
    </div>
  </div>
</template>
