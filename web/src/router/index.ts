import { createRouter, createWebHashHistory } from 'vue-router'
import DashboardView from '@/views/DashboardView.vue'
import DnsConfigView from '@/views/DnsConfigView.vue'
import DhcpConfigView from '@/views/DhcpConfigView.vue'
import QueryLogsView from '@/views/QueryLogsView.vue'
import ConfigServiceView from '@/views/ConfigServiceView.vue'

const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', name: 'dashboard', component: DashboardView, meta: { titleKey: 'nav.dashboard' } },
    { path: '/dns', name: 'dns', component: DnsConfigView, meta: { titleKey: 'nav.dns' } },
    { path: '/dhcp', name: 'dhcp', component: DhcpConfigView, meta: { titleKey: 'nav.dhcp' } },
    { path: '/logs', name: 'logs', component: QueryLogsView, meta: { titleKey: 'nav.logs' } },
    { path: '/config', name: 'config', component: ConfigServiceView, meta: { titleKey: 'nav.config' } }
  ]
})

export default router
