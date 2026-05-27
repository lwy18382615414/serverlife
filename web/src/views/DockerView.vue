<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Activity,
  AlertTriangle,
  Box,
  Calendar,
  CircleSlash,
  Clock,
  Cpu,
  Database,
  FileText,
  Globe,
  HardDrive,
  Loader2,
  Network,
  RefreshCw,
  Search,
  Server,
  ShieldAlert,
  Terminal,
  X,
} from 'lucide-vue-next'

import { ApiError, api } from '@/api/client'
import type { DockerContainer, DockerContainerDetail } from '@/types/api'

const route = useRoute()
const router = useRouter()

// 状态定义
const containers = ref<DockerContainer[]>([])
const listLoading = ref(false)
const listError = ref('')

const detail = ref<DockerContainerDetail | null>(null)
const detailLoading = ref(false)
const detailError = ref('')

const searchQuery = ref('')
const stateFilter = ref<'all' | 'running' | 'exited'>('all')

// 选中的容器 ID (从路由参数获取)
const selectedId = computed<string | undefined>(() => route.params.id as string | undefined)

// 过滤后的容器列表
const filteredContainers = computed(() => {
  const query = searchQuery.value.trim().toLowerCase()
  return containers.value.filter((c) => {
    const matchesSearch =
      c.names.some((name) => name.toLowerCase().includes(query)) ||
      c.image.toLowerCase().includes(query) ||
      c.id.toLowerCase().includes(query)

    const matchesState =
      stateFilter.value === 'all' ||
      (stateFilter.value === 'running' && c.state === 'running') ||
      (stateFilter.value === 'exited' && c.state !== 'running')

    return matchesSearch && matchesState
  })
})

// 日志查看弹窗状态
const showLogsModal = ref(false)
const logContainerId = ref('')
const logContainerName = ref('')
const logs = ref('')
const logsLoading = ref(false)
const logsError = ref('')
const logsLimit = ref(100)
const logPreRef = ref<HTMLPreElement | null>(null)

// 获取容器列表
async function fetchContainers(): Promise<void> {
  listLoading.value = true
  listError.value = ''
  try {
    const { data } = await api.get<DockerContainer[]>('/docker/containers')
    containers.value = data
  } catch (err) {
    listError.value = err instanceof ApiError ? err.message : '获取容器列表失败'
    containers.value = []
  } finally {
    listLoading.value = false
  }
}

// 获取容器详情
async function fetchDetail(id: string): Promise<void> {
  detailLoading.value = true
  detailError.value = ''
  detail.value = null
  try {
    const { data } = await api.get<DockerContainerDetail>(`/docker/containers/${id}`)
    detail.value = data
  } catch (err) {
    detailError.value = err instanceof ApiError ? err.message : '获取容器详情失败'
  } finally {
    detailLoading.value = false
  }
}

// 展开详情页
function openDetail(id: string): void {
  router.push({ name: 'docker-detail', params: { id } })
}

// 关闭详情页
function closeDetail(): void {
  router.push({ name: 'docker' })
}

// 打开日志弹窗
async function openLogs(id: string, name: string): Promise<void> {
  logContainerId.value = id
  logContainerName.value = name
  logs.value = ''
  logsError.value = ''
  showLogsModal.value = true
  await fetchLogs()
}

// 获取日志
async function fetchLogs(): Promise<void> {
  if (!logContainerId.value) return
  logsLoading.value = true
  logsError.value = ''
  try {
    const { data } = await api.get<{ logs: string }>(
      `/docker/containers/${logContainerId.value}/logs`,
      { query: { limit: logsLimit.value } }
    )
    logs.value = data.logs
    // 滚动日志区域到底部
    await nextTick()
    if (logPreRef.value) {
      logPreRef.value.scrollTop = logPreRef.value.scrollHeight
    }
  } catch (err) {
    logsError.value = err instanceof ApiError ? err.message : '获取容器日志失败'
  } finally {
    logsLoading.value = false
  }
}

// 关闭日志弹窗
function closeLogs(): void {
  showLogsModal.value = false
  logContainerId.value = ''
  logContainerName.value = ''
  logs.value = ''
}

// 状态样式映射
function stateBadgeClass(state: string): 'success' | 'error' | 'neutral' {
  if (state === 'running') return 'success'
  if (state === 'exited' || state === 'dead') return 'error'
  return 'neutral'
}

// 整理端口映射字符串
function formatPorts(c: DockerContainer): string {
  if (!c.ports || c.ports.length === 0) return '无端口映射'
  const mapped = c.ports
    .filter((p) => p.public_port)
    .map((p) => `${p.public_port}:${p.private_port}/${p.type}`)
  if (mapped.length === 0) {
    return c.ports.map((p) => `${p.private_port}/${p.type}`).join(', ')
  }
  return mapped.slice(0, 3).join(', ') + (mapped.length > 3 ? '...' : '')
}

function formatTime(unix: number): string {
  if (!unix) return '—'
  return new Date(unix * 1000).toLocaleString('zh-CN', { hour12: false })
}

onMounted(() => {
  fetchContainers()
  if (selectedId.value) {
    fetchDetail(selectedId.value)
  }
})

watch(selectedId, (newId) => {
  if (newId) {
    fetchDetail(newId)
  } else {
    detail.value = null
    detailError.value = ''
  }
})

watch(logsLimit, () => {
  fetchLogs()
})
</script>

<template>
  <div class="docker-layout">
    <section class="panel docker-panel">
      <div class="panel-head">
        <div>
          <div class="panel-title">Docker 容器</div>
          <div class="panel-subtitle">
            共 {{ filteredContainers.length }} 个容器 ·
            <span v-if="listLoading">正在拉取…</span>
            <span v-else-if="listError" class="error-inline">{{ listError }}</span>
            <span v-else>运行状态监控</span>
          </div>
        </div>
        <div class="panel-tools">
          <input
            v-model="searchQuery"
            class="filter-input"
            type="text"
            placeholder="搜索名称、镜像或 ID"
          />
          <select v-model="stateFilter" class="filter-select">
            <option value="all">全部状态</option>
            <option value="running">运行中</option>
            <option value="exited">已停止</option>
          </select>
          <button type="button" class="icon-button" title="刷新列表" @click="fetchContainers">
            <RefreshCw :size="16" :class="{ spinning: listLoading }" />
          </button>
        </div>
      </div>

      <div v-if="listLoading && containers.length === 0" class="empty-state">
        <Loader2 :size="20" class="spinning" />
        <span>正在读取 Docker 引擎状态…</span>
      </div>
      <div v-else-if="listError && containers.length === 0" class="empty-state error">
        <AlertTriangle :size="20" />
        <span>{{ listError }}</span>
      </div>
      <div v-else-if="filteredContainers.length === 0" class="empty-state">
        <CircleSlash :size="20" />
        <span>未搜索到匹配的容器</span>
      </div>

      <div v-else class="table-container">
        <table class="docker-table">
          <thead>
            <tr>
              <th>容器名称</th>
              <th>镜像</th>
              <th>运行状态</th>
              <th>IP 地址</th>
              <th>端口映射</th>
              <th>创建时间</th>
              <th class="actions-col">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="c in filteredContainers"
              :key="c.id"
              :class="{ active: c.id === selectedId }"
              @click="openDetail(c.id)"
            >
              <td class="mono font-semibold container-name-col">
                <Box :size="14" class="container-icon" />
                <span class="name-text">{{ c.names.join(', ') || c.id.slice(0, 12) }}</span>
              </td>
              <td class="text-soft mono" :title="c.image">{{ c.image }}</td>
              <td>
                <span class="badge" :class="stateBadgeClass(c.state)">
                  {{ c.state }}
                </span>
                <span class="status-text">{{ c.status }}</span>
              </td>
              <td class="mono text-soft">{{ c.ip_address || '—' }}</td>
              <td class="mono text-soft">{{ formatPorts(c) }}</td>
              <td class="mono text-soft">{{ formatTime(c.created) }}</td>
              <td class="actions-col" @click.stop>
                <button
                  type="button"
                  class="log-btn"
                  title="查看容器日志"
                  @click="openLogs(c.id, c.names[0] || c.id.slice(0, 12))"
                >
                  <FileText :size="14" />
                  日志
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <!-- 详情抽屉 -->
    <aside v-if="selectedId" class="panel detail-drawer">
      <div class="panel-head">
        <div>
          <div class="panel-title">容器属性</div>
          <div class="panel-subtitle">
            <span v-if="detailLoading">加载属性中…</span>
            <span v-else-if="detailError" class="error-inline">{{ detailError }}</span>
            <span v-else-if="detail">{{ detail.names[0] }}</span>
          </div>
        </div>
        <button type="button" class="icon-button" title="关闭详情" @click="closeDetail">
          <X :size="16" />
        </button>
      </div>

      <div v-if="detail && !detailError" class="detail-content">
        <div class="detail-grid">
          <div class="detail-row">
            <HardDrive :size="14" />
            <div>
              <strong>容器 ID</strong>
              <span class="mono break-all">{{ detail.id }}</span>
            </div>
          </div>
          <div class="detail-row">
            <Server :size="14" />
            <div>
              <strong>镜像名称</strong>
              <span class="mono">{{ detail.image }}</span>
            </div>
          </div>
          <div class="detail-row">
            <Terminal :size="14" />
            <div>
              <strong>启动命令</strong>
              <span class="mono command-text" :title="detail.command">{{ detail.command }}</span>
            </div>
          </div>
          <div class="detail-row">
            <Activity :size="14" />
            <div>
              <strong>容器状态</strong>
              <span>
                <span class="badge" :class="stateBadgeClass(detail.state)">
                  {{ detail.state }}
                </span>
                · 重启次数: {{ detail.restart_count }}
                <span v-if="detail.oom_killed" class="oom-badge">OOM 被杀</span>
              </span>
            </div>
          </div>
          <div class="detail-row">
            <Clock :size="14" />
            <div>
              <strong>启动 / 停止时间</strong>
              <div class="mono time-block">
                <span>起：{{ detail.started_at ? new Date(detail.started_at).toLocaleString() : '—' }}</span>
                <span v-if="detail.finished_at && detail.finished_at !== '0001-01-01T00:00:00Z'">
                  止：{{ new Date(detail.finished_at).toLocaleString() }}
                </span>
              </div>
            </div>
          </div>
          <div class="detail-row">
            <Network :size="14" />
            <div>
              <strong>网络信息 (IP)</strong>
              <span class="mono">{{ detail.ip_address || '无网络配置' }}</span>
            </div>
          </div>
        </div>

        <!-- 数据卷挂载 -->
        <div class="section-title">数据卷挂载 (Mounts)</div>
        <div v-if="detail.mounts.length === 0" class="sub-empty">无卷挂载</div>
        <ul v-else class="mounts-list">
          <li v-for="m in detail.mounts" :key="m.destination" class="mount-item">
            <div class="mount-header">
              <Database :size="12" />
              <span class="badge neutral">{{ m.mode }}</span>
            </div>
            <div class="mount-paths">
              <div class="path-row"><span class="path-label">宿主机:</span> <span class="mono path-text">{{ m.source }}</span></div>
              <div class="path-row"><span class="path-label">容器内:</span> <span class="mono path-text">{{ m.destination }}</span></div>
            </div>
          </li>
        </ul>

        <!-- 环境变量 -->
        <div class="section-title">环境变量 (Env)</div>
        <div v-if="!detail.env || detail.env.length === 0" class="sub-empty">无环境变量</div>
        <div v-else class="env-box">
          <div v-for="e in detail.env" :key="e" class="env-row">
            <span class="mono break-all">{{ e }}</span>
          </div>
        </div>
      </div>
    </aside>

    <!-- 日志弹窗 -->
    <div v-if="showLogsModal" class="modal-overlay">
      <div class="modal-card log-modal-card">
        <div class="modal-header">
          <div class="modal-title-group">
            <Terminal class="modal-icon text-teal" :size="18" />
            <h3 class="modal-title">容器日志：{{ logContainerName }}</h3>
          </div>
          <div class="modal-tools">
            <select v-model="logsLimit" class="filter-select log-select">
              <option :value="50">最新 50 行</option>
              <option :value="100">最新 100 行</option>
              <option :value="500">最新 500 行</option>
              <option :value="1000">最新 1000 行</option>
            </select>
            <button type="button" class="icon-button" title="刷新日志" @click="fetchLogs">
              <RefreshCw :size="16" :class="{ spinning: logsLoading }" />
            </button>
            <button type="button" class="close-btn" @click="closeLogs">
              <X :size="16" />
            </button>
          </div>
        </div>

        <div class="log-modal-body">
          <div v-if="logsLoading && !logs" class="log-loading">
            <Loader2 :size="24" class="spinning" />
            <span>读取日志中…</span>
          </div>
          <div v-else-if="logsError" class="log-error-state">
            <ShieldAlert :size="24" />
            <span>{{ logsError }}</span>
          </div>
          <pre
            v-else
            ref="logPreRef"
            class="log-pre"
          ><code v-if="logs">{{ logs }}</code><code v-else class="text-soft">（无日志输出）</code></pre>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.docker-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 380px;
  gap: 18px;
}

.docker-layout:has(.detail-drawer:not(.show)),
.docker-layout:not(:has(.detail-drawer)) {
  grid-template-columns: minmax(0, 1fr);
}

.docker-panel,
.detail-drawer {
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

.table-container {
  overflow-x: auto;
  margin-top: 14px;
}

.docker-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.docker-table th,
.docker-table td {
  padding: 10px 12px;
  text-align: left;
  border-bottom: 1px solid var(--border);
}

.docker-table th {
  color: var(--text-dim);
  font-weight: 500;
  font-size: 11px;
  text-transform: uppercase;
  letter-spacing: 0.06em;
}

.docker-table tbody tr {
  cursor: pointer;
}

.docker-table tbody tr:hover {
  background: var(--bg-subtle);
}

.docker-table tbody tr.active {
  border-color: var(--teal);
  background: var(--teal-dim);
}

.container-name-col {
  display: flex;
  align-items: center;
  gap: 8px;
}

.container-icon {
  color: var(--teal);
  flex-shrink: 0;
}

.name-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.status-text {
  font-size: 11px;
  color: var(--text-soft);
  margin-left: 6px;
}

.actions-col {
  text-align: right;
  width: 80px;
}

.log-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--teal);
  cursor: pointer;
  padding: 4px 8px;
  border-radius: var(--radius-sm);
  border: 1px solid transparent;
  transition: all 0.15s ease;
}

.log-btn:hover {
  background: var(--teal-dim);
  border-color: rgba(61, 214, 196, 0.2);
}

.badge {
  font-size: 11px;
  font-weight: 600;
  padding: 3px 8px;
  border-radius: 999px;
  letter-spacing: 0.04em;
}

.badge.success {
  background: var(--green-dim);
  color: var(--green);
}

.badge.error {
  background: var(--rose-dim);
  color: var(--rose);
}

.badge.neutral {
  background: var(--bg-elevated);
  color: var(--text-dim);
}

.oom-badge {
  font-size: 10px;
  background: var(--rose-dim);
  color: var(--rose);
  border: 1px solid rgba(238, 106, 126, 0.3);
  padding: 1px 4px;
  border-radius: var(--radius-sm);
  margin-left: 6px;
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

.error-inline {
  color: var(--rose);
}

.spinning {
  animation: spin 1s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.mono {
  font-family: ui-monospace, Menlo, monospace;
}

.text-soft {
  color: var(--text-soft);
}

.break-all {
  word-break: break-all;
}

/* 详情抽屉样式 */
.detail-content {
  display: flex;
  flex-direction: column;
  gap: 16px;
  overflow-y: auto;
  max-height: calc(100vh - 180px);
  padding-right: 4px;
}

.detail-grid {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.detail-row {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  font-size: 13px;
}

.detail-row svg {
  margin-top: 2px;
  color: var(--text-soft);
  flex-shrink: 0;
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

.command-text {
  display: block;
  background: var(--bg-subtle);
  border: 1px solid var(--border);
  padding: 6px 8px;
  border-radius: var(--radius-sm);
  font-size: 12px;
  white-space: pre-wrap;
}

.time-block {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 12px;
}

.section-title {
  font-size: 13px;
  font-weight: 700;
  color: var(--text);
  border-bottom: 1px solid var(--border);
  padding-bottom: 6px;
  margin-top: 10px;
}

.sub-empty {
  font-size: 12px;
  color: var(--text-soft);
  padding: 4px 0;
}

.mounts-list {
  list-style: none;
  padding: 0;
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.mount-item {
  background: var(--bg-subtle);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  padding: 8px;
}

.mount-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
  color: var(--text-soft);
}

.mount-paths {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 11px;
}

.path-row {
  display: flex;
  align-items: flex-start;
  gap: 4px;
}

.path-label {
  color: var(--text-soft);
  flex-shrink: 0;
  width: 48px;
}

.path-text {
  word-break: break-all;
  color: var(--text-dim);
}

.env-box {
  background: var(--bg-subtle);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  max-height: 200px;
  overflow-y: auto;
  padding: 8px;
}

.env-row {
  font-size: 11px;
  padding: 4px 0;
  border-bottom: 1px solid rgba(255, 255, 255, 0.03);
}

.env-row:last-child {
  border-bottom: 0;
}

/* 日志弹窗样式 */
.log-modal-card {
  max-width: 900px;
  width: 100%;
}

.log-select {
  padding: 4px 8px;
  font-size: 11px;
}

.log-modal-body {
  background: #05070a;
  height: 500px;
  position: relative;
  border-top: 1px solid var(--border);
}

.log-pre {
  margin: 0;
  padding: 14px;
  height: 100%;
  overflow-y: auto;
  font-family: ui-monospace, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  line-height: 1.5;
  color: #a4b1cd;
  white-space: pre-wrap;
  word-break: break-all;
}

.log-loading {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  background: rgba(5, 7, 10, 0.85);
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  color: var(--text-dim);
  font-size: 13px;
  z-index: 10;
}

.log-error-state {
  padding: 20px;
  color: var(--rose);
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
}

/* 复用 modal 的公共样式，但补充一些局部微调 */
.modal-overlay {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  background: rgba(7, 10, 15, 0.8);
  backdrop-filter: blur(8px);
  display: grid;
  place-items: center;
  z-index: 1000;
  padding: 20px;
}

.modal-card {
  background: var(--bg-panel);
  border: 1px solid var(--border-strong);
  border-radius: 12px;
  box-shadow: var(--shadow);
  overflow: hidden;
  animation: modal-enter 0.25s cubic-bezier(0.16, 1, 0.3, 1);
}

@keyframes modal-enter {
  from {
    opacity: 0;
    transform: scale(0.96) translateY(10px);
  }
  to {
    opacity: 1;
    transform: scale(1) translateY(0);
  }
}

.modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 20px;
}

.modal-title-group {
  display: flex;
  align-items: center;
  gap: 10px;
}

.modal-icon.text-teal {
  color: var(--teal);
}

.modal-title {
  margin: 0;
  font-size: 15px;
  font-weight: 700;
}

.modal-tools {
  display: flex;
  align-items: center;
  gap: 8px;
}

.close-btn {
  color: var(--text-soft);
  cursor: pointer;
  width: 28px;
  height: 28px;
  display: grid;
  place-items: center;
  border-radius: 6px;
  transition: all 0.15s ease;
}

.close-btn:hover {
  background: var(--bg-subtle);
  color: var(--text);
}
</style>
