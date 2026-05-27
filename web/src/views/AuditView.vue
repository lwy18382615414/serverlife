<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { AlertTriangle, CircleSlash, Loader2, RefreshCw } from 'lucide-vue-next'

import { ApiError, api } from '@/api/client'
import type { AuditAction, AuditEvent } from '@/types/api'

interface ActionOption {
  value: AuditAction | ''
  label: string
}

const actionOptions: ActionOption[] = [
  { value: '', label: '全部动作' },
  { value: 'auth.login', label: '登录' },
  { value: 'auth.logout', label: '登出' },
  { value: 'auth.throttled', label: '限流命中' },
  { value: 'host_key.trust', label: 'Host Key 信任' },
  { value: 'host_key.mismatch', label: 'Host Key 不一致' },
  { value: 'host.create', label: '新增主机' },
  { value: 'host.update', label: '修改主机' },
  { value: 'host.delete', label: '删除主机' },
]

const filterAction = ref<AuditAction | ''>('')
const filterActorId = ref<string>('')

const events = ref<AuditEvent[]>([])
const cursor = ref<string>('')
const hasMore = ref(false)

const loading = ref(false)
const loadingMore = ref(false)
const errorMessage = ref<string>('')

const limit = 30

async function reload(): Promise<void> {
  loading.value = true
  errorMessage.value = ''
  cursor.value = ''
  hasMore.value = false
  try {
    const result = await api.get<AuditEvent[]>('/audit/events', {
      query: {
        limit,
        action: filterAction.value || undefined,
        actor_id: filterActorId.value.trim() || undefined,
      },
    })
    events.value = result.data
    cursor.value = result.page?.cursor ?? ''
    hasMore.value = result.page?.has_more ?? false
  } catch (err) {
    events.value = []
    errorMessage.value = err instanceof ApiError ? err.message : '读取审计事件失败'
  } finally {
    loading.value = false
  }
}

async function loadMore(): Promise<void> {
  if (!hasMore.value || loadingMore.value || !cursor.value) return
  loadingMore.value = true
  try {
    const result = await api.get<AuditEvent[]>('/audit/events', {
      query: {
        limit,
        cursor: cursor.value,
        action: filterAction.value || undefined,
        actor_id: filterActorId.value.trim() || undefined,
      },
    })
    events.value = [...events.value, ...result.data]
    cursor.value = result.page?.cursor ?? ''
    hasMore.value = result.page?.has_more ?? false
  } catch (err) {
    errorMessage.value = err instanceof ApiError ? err.message : '加载更多失败'
  } finally {
    loadingMore.value = false
  }
}

function tone(result: string): 'success' | 'error' {
  return result === 'success' ? 'success' : 'error'
}

function actorLabel(event: AuditEvent): string {
  return event.actor_username || event.actor_id || '(匿名)'
}

function metadataReason(event: AuditEvent): string {
  if (!event.metadata) return ''
  const reason = event.metadata['reason']
  return typeof reason === 'string' ? reason : ''
}

function formatTime(value: string): string {
  return new Date(value).toLocaleString('zh-CN', { hour12: false })
}

onMounted(() => {
  reload()
})

watch([filterAction], () => {
  reload()
})

let debounceTimer: number | null = null
watch(filterActorId, () => {
  if (debounceTimer !== null) window.clearTimeout(debounceTimer)
  debounceTimer = window.setTimeout(() => {
    reload()
  }, 300)
})

const totalLoaded = computed(() => events.value.length)
</script>

<template>
  <section class="panel audit-panel">
    <div class="panel-head">
      <div>
        <div class="panel-title">审计事件</div>
        <div class="panel-subtitle">
          已加载 {{ totalLoaded }} 条<span v-if="hasMore"> · 还有更多</span>
        </div>
      </div>
      <div class="panel-tools">
        <select v-model="filterAction" class="filter-select">
          <option v-for="option in actionOptions" :key="option.value" :value="option.value">
            {{ option.label }}
          </option>
        </select>
        <input
          v-model="filterActorId"
          class="filter-input"
          type="text"
          placeholder="actor_id 过滤"
        />
        <button type="button" class="icon-button" title="刷新" @click="reload">
          <RefreshCw :size="16" :class="{ spinning: loading }" />
        </button>
      </div>
    </div>

    <div v-if="loading && events.length === 0" class="empty-state">
      <Loader2 :size="20" class="spinning" />
      <span>正在拉取审计事件…</span>
    </div>
    <div v-else-if="errorMessage && events.length === 0" class="empty-state error">
      <AlertTriangle :size="20" />
      <span>{{ errorMessage }}</span>
    </div>
    <div v-else-if="events.length === 0" class="empty-state">
      <CircleSlash :size="20" />
      <span>当前过滤下没有事件</span>
    </div>

    <table v-else class="audit-table">
      <thead>
        <tr>
          <th>时间</th>
          <th>操作者</th>
          <th>动作</th>
          <th>结果</th>
          <th>目标</th>
          <th>原因 / 备注</th>
          <th>来源</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="event in events" :key="event.id">
          <td class="mono">{{ formatTime(event.occurred_at) }}</td>
          <td>{{ actorLabel(event) }}</td>
          <td><span class="badge neutral mono">{{ event.action }}</span></td>
          <td><span class="badge" :class="tone(event.result)">{{ event.result }}</span></td>
          <td class="mono">
            <template v-if="event.target_type">{{ event.target_type }}:{{ event.target_id || '?' }}</template>
            <span v-else class="text-soft">—</span>
          </td>
          <td>{{ metadataReason(event) || '—' }}</td>
          <td class="mono text-soft">{{ event.remote_addr || '—' }}</td>
        </tr>
      </tbody>
    </table>

    <div v-if="hasMore" class="audit-more">
      <button
        type="button"
        class="pill-action"
        :disabled="loadingMore"
        @click="loadMore"
      >
        {{ loadingMore ? '加载中…' : '加载更多' }}
      </button>
    </div>

    <div v-if="errorMessage && events.length > 0" class="audit-error">
      {{ errorMessage }}
    </div>
  </section>
</template>

<style scoped>
.audit-panel {
  padding: 18px;
}
.filter-select,
.filter-input {
  background: var(--bg-subtle);
  border: 1px solid var(--border);
  color: var(--text);
  border-radius: var(--radius-sm);
  padding: 6px 10px;
  font-size: 12px;
}
.filter-select:focus,
.filter-input:focus {
  border-color: var(--teal);
  box-shadow: var(--focus);
}
.audit-table {
  width: 100%;
  border-collapse: collapse;
  margin-top: 14px;
  font-size: 13px;
}
.audit-table th,
.audit-table td {
  padding: 10px 12px;
  text-align: left;
  border-bottom: 1px solid var(--border);
}
.audit-table th {
  color: var(--text-dim);
  font-weight: 500;
  font-size: 11px;
  text-transform: uppercase;
  letter-spacing: 0.06em;
}
.audit-table tbody tr:hover {
  background: var(--bg-subtle);
}
.mono {
  font-family: ui-monospace, Menlo, monospace;
}
.text-soft {
  color: var(--text-soft);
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
}
.empty-state.error {
  color: var(--rose);
}
.audit-more {
  display: flex;
  justify-content: center;
  margin-top: 16px;
}
.audit-error {
  margin-top: 12px;
  padding: 10px 12px;
  background: var(--rose-dim);
  color: var(--rose);
  border-radius: var(--radius-sm);
  font-size: 12px;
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
