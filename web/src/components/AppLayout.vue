<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Activity,
  AlertTriangle,
  CheckCircle2,
  FileCode2,
  Globe,
  Languages,
  Lock,
  Network,
  RotateCcw,
  Save,
  ScrollText,
  Server
} from 'lucide-vue-next'
import { currentLocale, t, toggleLocale, type MessageKey } from '@/i18n'
import { useDnsmasqStore } from '@/stores/dnsmasq'

const route = useRoute()
const router = useRouter()
const store = useDnsmasqStore()

const passwordInput = ref('')
let statusTimer: ReturnType<typeof setInterval> | null = null

onMounted(() => {
  store.bootstrap()
  statusTimer = setInterval(() => {
    if (!store.authRequired) {
      store.refreshStatus()
    }
  }, 10000)
})

onBeforeUnmount(() => {
  if (statusTimer) clearInterval(statusTimer)
})

const pageTitle = computed(() => {
  const key = (route.meta.titleKey as MessageKey) || 'nav.dashboard'
  return t(key)
})

const navItems = computed(() => [
  { to: '/', label: t('nav.dashboard'), icon: Activity },
  { to: '/dns', label: t('nav.dns'), icon: Globe },
  { to: '/dhcp', label: t('nav.dhcp'), icon: Network },
  { to: '/logs', label: t('nav.logs'), icon: ScrollText },
  { to: '/config', label: t('nav.config'), icon: FileCode2 }
])

async function handleSaveApply() {
  await store.saveAndApply()
}

async function handleLogin() {
  if (!passwordInput.value) return
  const ok = await store.loginWithPassword(passwordInput.value)
  if (ok) passwordInput.value = ''
}
</script>

<template>
  <div class="app-shell">
    <aside class="sidebar">
      <div class="sidebar-brand">
        <div class="brand-logo">
          <Server :size="18" />
        </div>
        <div>
          <div class="brand-title">Dnsmasq WebUI</div>
          <div class="brand-sub">v{{ store.systemStatus.version }} · systemd</div>
        </div>
      </div>

      <nav class="sidebar-nav">
        <router-link
          v-for="item in navItems"
          :key="item.to"
          :to="item.to"
          class="nav-item"
        >
          <component :is="item.icon" :size="17" />
          <span>{{ item.label }}</span>
        </router-link>
      </nav>

      <div class="sidebar-footer">
        <div style="display: flex; align-items: center; justify-content: space-between; margin-bottom: 4px;">
          <span>{{ t('layout.configFile') }}</span>
          <span class="mono" style="color: #e2e8f0; font-size: 11px;">/etc/dnsmasq.conf</span>
        </div>
        <div style="display: flex; align-items: center; justify-content: space-between;">
          <span>{{ t('layout.logSource') }}</span>
          <span class="mono" style="color: #38bdf8; font-size: 11px;">
            {{ store.systemStatus.mockMode ? 'mock-stream' : 'journald (extra)' }}
          </span>
        </div>
      </div>
    </aside>

    <div class="main-area">
      <header class="topbar">
        <div class="topbar-left">
          <h1 class="page-title">{{ pageTitle }}</h1>
          <span
            class="badge"
            :class="store.systemStatus.active ? 'badge-success' : 'badge-danger'"
          >
            <span class="status-dot" :class="store.systemStatus.active ? 'dot-green' : 'dot-red'" />
            {{ store.systemStatus.active ? t('layout.running') : t('layout.stopped') }}
            <template v-if="store.systemStatus.pid"> (PID {{ store.systemStatus.pid }})</template>
          </span>
          <span
            v-if="!store.systemStatus.loggingCheck.journaldReady"
            class="badge badge-warning"
            :title="store.systemStatus.loggingCheck.warning"
          >
            <AlertTriangle :size="12" />
            {{ store.systemStatus.loggingCheck.warning || t('layout.noExtraLog') }}
          </span>
        </div>

        <div class="topbar-right">
          <span v-if="store.systemStatus.mockMode" class="badge badge-neutral mono">{{ t('layout.mockMode') }}</span>
          <span v-else class="badge badge-primary mono">{{ t('layout.hostMode') }}</span>

          <button class="btn btn-sm" title="Switch Language / 切换语言" @click="toggleLocale">
            <Languages :size="14" />
            {{ currentLocale === 'zh' ? '中文 / EN' : 'EN / 中文' }}
          </button>

          <button
            class="btn btn-sm"
            :disabled="store.applying"
            @click="store.runServiceAction('clear-cache')"
          >
            {{ t('layout.clearCache') }}
          </button>
          <button
            v-if="store.hasPendingChanges"
            class="btn btn-primary btn-sm"
            :disabled="store.applying"
            @click="handleSaveApply"
          >
            <Save :size="14" />
            {{ store.applying ? t('layout.applying') : `${t('layout.saveAndApply')} (${store.pendingDiffs.length})` }}
          </button>
        </div>
      </header>

      <!-- Pending Changes Banner -->
      <div v-if="store.hasPendingChanges" class="pending-banner">
        <div class="pending-banner-info">
          <AlertTriangle :size="16" />
          <span>
            {{ t('layout.pendingBannerPrefix') }}
            <strong>{{ store.pendingDiffs.length }}</strong>
            {{ t('layout.pendingBannerMid') }}
            <code class="mono">/etc/dnsmasq.conf</code>{{ t('layout.pendingBannerSuffix') }}
          </span>
        </div>
        <div class="pending-banner-actions">
          <button class="btn btn-sm" @click="router.push('/config')">{{ t('layout.viewDiff') }}</button>
          <button class="btn btn-sm" :disabled="store.applying" @click="store.discardChanges()">
            <RotateCcw :size="13" />
            {{ t('layout.discardChanges') }}
          </button>
          <button class="btn btn-primary btn-sm" :disabled="store.applying" @click="handleSaveApply">
            <CheckCircle2 :size="14" />
            {{ store.applying ? t('layout.executing') : t('layout.saveAndApply') }}
          </button>
        </div>
      </div>

      <main class="content-scroll">
        <slot />
      </main>
    </div>

    <!-- Optional Password Auth Modal -->
    <div v-if="store.authRequired" class="modal-backdrop">
      <div class="modal-box" style="max-width: 380px;">
        <div class="modal-header">
          <h3 class="card-title"><Lock :size="15" /> {{ t('layout.authTitle') }}</h3>
        </div>
        <div class="modal-body">
          <div class="form-field">
            <label class="form-label">{{ t('layout.authLabel') }}</label>
            <input
              v-model="passwordInput"
              type="password"
              class="input"
              placeholder="DNSMASQ_UI_PASSWORD"
              @keyup.enter="handleLogin"
            />
          </div>
        </div>
        <div class="modal-footer">
          <button class="btn btn-primary" @click="handleLogin">{{ t('layout.login') }}</button>
        </div>
      </div>
    </div>

    <!-- Global Toast Stack -->
    <div class="toast-stack">
      <div
        v-for="tItem in store.toasts"
        :key="tItem.id"
        class="toast"
        :class="`toast-${tItem.type}`"
      >
        {{ tItem.text }}
      </div>
    </div>
  </div>
</template>
