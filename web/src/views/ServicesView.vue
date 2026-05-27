<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Activity, AlertTriangle, CircleSlash, Clock, FileCode2, Hash, Loader2, RefreshCw, X } from 'lucide-vue-next'

import { ApiError, api } from '@/api/client'
import type { ServiceDetail, ServiceSummary, ServicesStateFilter } from '@/types/api'

const route = useRoute()
const router = useRouter()

const filters: { value: ServicesStateFilter; label: string }[] = [
  { value: 'all', label: '全部' },
  { value: 'running', label: '运行中' },
  { value: 'failed', label: '失败' },
  { value: 'inactive', label: '已停止' },
]

const activeFilter = computed<ServicesStateFilter>(() => {
  const raw = (route.query.state as string | undefined) ?? 'all'
  return filters.some((option) => option.value === raw) ? (raw as ServicesStateFilter) : 'all'
})

const services = ref<ServiceSummary[]>([])
const listLoading = ref(false)
const listError = ref<string>('')

const detail = ref<ServiceDetail | null>(null)
const detailLoading = ref(false)
const detailError = ref<string>('')

const selectedName = computed<string | undefined>(() => route.params.name as string | undefined)

async function fetchServices(state: ServicesStateFilter): Promise<void> {
  listLoading.value = true
  listError.value = ''
  try {
    const query = state === 'all' ? {} : { state }
    const { data } = await api.get<ServiceSummary[]>('/services', { query })
    services.value = data
  } catch (err) {
    listError.value = err instanceof ApiError ? err.message : '读取服务列表失败'
    services.value = []
  } finally {
    listLoading.value = false
  }
}

async function fetchDetail(name: string): Promise<void> {
  detailLoading.value = true
  detailError.value = ''
  detail.value = null
  try {
    const { data } = await api.get<ServiceDetail>(`/services/${encodeURIComponent(name)}`)
    detail.value = data
  } catch (err) {
    detailError.value = err instanceof ApiError ? err.message : '读取服务详情失败'
  } finally {
    detailLoading.value = false
  }
}

function selectFilter(state: ServicesStateFilter): void {
  router.push({ name: 'services', query: state === 'all' ? {} : { state } })
}

function openDetail(name: string): void {
  router.push({ name: 'service-detail', params: { name }, query: route.query })
}

function closeDetail(): void {
  router.push({ name: 'services', query: route.query })
}

function badgeTone(activeState: string, subState: string): 'success' | 'warn' | 'error' | 'neutral' {
  if (activeState === 'failed') return 'error'
  if (activeState === 'active' && subState === 'running') return 'success'
  if (activeState === 'activating' || activeState === 'reloading') return 'warn'
  return 'neutral'
}

onMounted(() => {
  fetchServices(activeFilter.value)
  if (selectedName.value) fetchDetail(selectedName.value)
})

watch(activeFilter, (state) => {
  fetchServices(state)
})

watch(selectedName, (name) => {
  if (name) fetchDetail(name)
  else {
    detail.value = null
    detailError.value = ''
  }
})
</script>

<template>
  <div class="services-layout">
    <section class="panel services-panel">
      <div class="panel-head">
        <div>
          <div class="panel-title">systemd 单元</div>
          <div class="panel-subtitle">
            共 {{ services.length }} 个 ·
            <span v-if="listLoading">加载中…</span>
            <span v-else-if="listError" class="error-inline">{{ listError }}</span>
            <span v-else>{{ filters.find((f) => f.value === activeFilter)?.label }}</span>
          </div>
        </div>
        <div class="panel-tools">
          <button
            v-for="option in filters"
            :key="option.value"
            type="button"
            class="pill-action"
            :class="{ active: option.value === activeFilter }"
            @click="selectFilter(option.value)"
          >
            {{ option.label }}
          </button>
          <button type="button" class="icon-button" title="刷新" @click="fetchServices(activeFilter)">
            <RefreshCw :size="16" :class="{ spinning: listLoading }" />
          </button>
        </div>
      </div>

      <div v-if="listLoading && services.length === 0" class="empty-state">
        <Loader2 :size="20" class="spinning" />
        <span>正在拉取 systemd 单元…</span>
      </div>
      <div v-else-if="listError && services.length === 0" class="empty-state error">
        <AlertTriangle :size="20" />
        <span>{{ listError }}</span>
      </div>
      <div v-else-if="services.length === 0" class="empty-state">
        <CircleSlash :size="20" />
        <span>当前过滤下没有服务</span>
      </div>

      <ul v-else class="service-list">
        <li
          v-for="unit in services"
          :key="unit.name"
          class="service-row"
          :class="{ active: unit.name === selectedName }"
          @click="openDetail(unit.name)"
        >
          <div class="service-row-main">
            <div class="service-name">{{ unit.name }}</div>
            <div v-if="unit.description" class="service-desc">{{ unit.description }}</div>
          </div>
          <div class="service-row-state">
            <span class="badge" :class="badgeTone(unit.active_state, unit.sub_state)">
              {{ unit.active_state }}
            </span>
            <span class="service-substate">{{ unit.sub_state }}</span>
          </div>
        </li>
      </ul>
    </section>

    <aside v-if="selectedName" class="panel detail-panel">
      <div class="panel-head">
        <div>
          <div class="panel-title">{{ selectedName }}</div>
          <div class="panel-subtitle">
            <span v-if="detailLoading">加载详情…</span>
            <span v-else-if="detailError" class="error-inline">{{ detailError }}</span>
            <span v-else-if="detail">{{ detail.description }}</span>
          </div>
        </div>
        <button type="button" class="icon-button" title="关闭" @click="closeDetail">
          <X :size="16" />
        </button>
      </div>

      <div v-if="detail && !detailError" class="detail-grid">
        <div class="detail-row">
          <Activity :size="14" />
          <div>
            <strong>状态</strong>
            <span>
              <span class="badge" :class="badgeTone(detail.active_state, detail.sub_state)">
                {{ detail.active_state }}
              </span>
              · {{ detail.sub_state }} · {{ detail.load_state }}
            </span>
          </div>
        </div>
        <div v-if="detail.unit_file_state" class="detail-row">
          <FileCode2 :size="14" />
          <div>
            <strong>UnitFileState</strong>
            <span>{{ detail.unit_file_state }}</span>
          </div>
        </div>
        <div v-if="detail.fragment_path" class="detail-row">
          <FileCode2 :size="14" />
          <div>
            <strong>FragmentPath</strong>
            <span class="mono">{{ detail.fragment_path }}</span>
          </div>
        </div>
        <div v-if="detail.main_pid" class="detail-row">
          <Hash :size="14" />
          <div>
            <strong>MainPID</strong>
            <span class="mono">{{ detail.main_pid }}</span>
          </div>
        </div>
        <div v-if="detail.started_at" class="detail-row">
          <Clock :size="14" />
          <div>
            <strong>启动于</strong>
            <span>{{ new Date(detail.started_at).toLocaleString('zh-CN') }}</span>
          </div>
        </div>
        <div v-if="detail.doc_urls && detail.doc_urls.length > 0" class="detail-row">
          <FileCode2 :size="14" />
          <div>
            <strong>Documentation</strong>
            <span class="mono">
              <div v-for="url in detail.doc_urls" :key="url">{{ url }}</div>
            </span>
          </div>
        </div>
        <div v-if="detail.triggers && detail.triggers.length > 0" class="detail-row">
          <Activity :size="14" />
          <div>
            <strong>触发者</strong>
            <span class="mono">{{ detail.triggers.join(', ') }}</span>
          </div>
        </div>
      </div>
    </aside>
  </div>
</template>

<style scoped>
.services-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 360px;
  gap: 18px;
}
.services-layout:has(.detail-panel:not(.show)) {
  grid-template-columns: minmax(0, 1fr);
}
.services-panel,
.detail-panel {
  padding: 18px;
}
.pill-action.active {
  background: var(--teal-dim);
  color: var(--teal);
  border-color: rgba(61, 214, 196, 0.4);
}
.service-list {
  list-style: none;
  margin: 14px 0 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.service-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 14px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--bg-subtle);
  cursor: pointer;
  transition: border-color 0.15s ease, background 0.15s ease;
}
.service-row:hover {
  border-color: var(--border-strong);
}
.service-row.active {
  border-color: var(--teal);
  background: var(--teal-dim);
}
.service-row-main {
  min-width: 0;
}
.service-name {
  font-weight: 600;
  font-family: ui-monospace, Menlo, monospace;
}
.service-desc {
  font-size: 12px;
  color: var(--text-dim);
  margin-top: 2px;
}
.service-row-state {
  display: flex;
  align-items: center;
  gap: 10px;
}
.service-substate {
  font-size: 12px;
  color: var(--text-soft);
  font-family: ui-monospace, Menlo, monospace;
}
.badge {
  font-size: 11px;
  font-weight: 600;
  padding: 3px 8px;
  border-radius: 999px;
  letter-spacing: 0.04em;
}
.badge.success {
  background: var(--teal-dim);
  color: var(--teal);
}
.badge.warn {
  background: var(--amber-dim);
  color: var(--amber);
}
.badge.error {
  background: var(--rose-dim);
  color: var(--rose);
}
.badge.neutral {
  background: var(--bg-elevated);
  color: var(--text-dim);
}
.empty-state {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 18px;
  color: var(--text-dim);
  font-size: 14px;
}
.empty-state.error {
  color: var(--rose);
}
.error-inline {
  color: var(--rose);
}
.detail-grid {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding-top: 14px;
}
.detail-row {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  font-size: 13px;
}
.detail-row strong {
  display: block;
  color: var(--text-dim);
  font-size: 11px;
  font-weight: 500;
  text-transform: uppercase;
  letter-spacing: 0.06em;
  margin-bottom: 2px;
}
.detail-row .mono {
  font-family: ui-monospace, Menlo, monospace;
  word-break: break-all;
}
.spinning {
  animation: spin 1s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
