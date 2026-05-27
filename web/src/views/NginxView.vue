<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  AlertTriangle,
  Check,
  CircleSlash,
  Code2,
  Copy,
  FileCode,
  Globe,
  Hash,
  Loader2,
  Lock,
  RefreshCw,
  Search,
  Shield,
  ShieldAlert,
  Unlock,
  X,
} from 'lucide-vue-next'

import { ApiError, api } from '@/api/client'

// Nginx Site 扩展自后端返回的结构，前端添加 Site 类型引用
interface NginxSite {
  name: string
  filename: string
  domains: string[]
  ports: number[]
  ssl: boolean
  ssl_cert_path?: string
  proxy_pass?: string[]
  root?: string
  enabled: boolean
}

// 状态定义
const sites = ref<NginxSite[]>([])
const loading = ref(false)
const errorMessage = ref('')

const searchQuery = ref('')
const typeFilter = ref<'all' | 'proxy' | 'static'>('all')
const sslFilter = ref<'all' | 'ssl' | 'nossl'>('all')

// 过滤后的站点列表
const filteredSites = computed(() => {
  const query = searchQuery.value.trim().toLowerCase()
  return sites.value.filter((s) => {
    const matchesSearch =
      s.name.toLowerCase().includes(query) ||
      s.filename.toLowerCase().includes(query) ||
      s.domains.some((d) => d.toLowerCase().includes(query))

    const isProxy = s.proxy_pass && s.proxy_pass.length > 0
    const matchesType =
      typeFilter.value === 'all' ||
      (typeFilter.value === 'proxy' && isProxy) ||
      (typeFilter.value === 'static' && !isProxy)

    const matchesSSL =
      sslFilter.value === 'all' ||
      (sslFilter.value === 'ssl' && s.ssl) ||
      (sslFilter.value === 'nossl' && !s.ssl)

    return matchesSearch && matchesType && matchesSSL
  })
})

// 配置文件查看弹窗状态
const showConfigModal = ref(false)
const activeSiteName = ref('')
const activeFilename = ref('')
const configText = ref('')
const configLoading = ref(false)
const configError = ref('')
const copied = ref(false)

// 获取站点列表
async function fetchSites(): Promise<void> {
  loading.value = true
  errorMessage.value = ''
  try {
    const { data } = await api.get<NginxSite[]>('/nginx/sites')
    sites.value = data
  } catch (err) {
    errorMessage.value = err instanceof ApiError ? err.message : '获取 Nginx 站点列表失败'
    sites.value = []
  } finally {
    loading.value = false
  }
}

// 打开配置查看弹窗
async function openConfig(filename: string, name: string): Promise<void> {
  activeFilename.value = filename
  activeSiteName.value = name
  configText.value = ''
  configError.value = ''
  showConfigModal.value = true
  await fetchConfig()
}

// 读取配置文件源码
async function fetchConfig(): Promise<void> {
  if (!activeFilename.value) return
  configLoading.value = true
  configError.value = ''
  try {
    const { data } = await api.get<{ config: string }>(
      `/nginx/sites/${encodeURIComponent(activeFilename.value)}/config`
    )
    configText.value = data.config
  } catch (err) {
    configError.value = err instanceof ApiError ? err.message : '读取配置文件失败'
  } finally {
    configLoading.value = false
  }
}

// 关闭配置弹窗
function closeConfig(): void {
  showConfigModal.value = false
  activeFilename.value = ''
  activeSiteName.value = ''
  configText.value = ''
}

// 一键复制配置文件
async function copyConfig(): Promise<void> {
  if (!configText.value) return
  try {
    await navigator.clipboard.writeText(configText.value)
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 2000)
  } catch (err) {
    // 降级处理
  }
}

onMounted(() => {
  fetchSites()
})
</script>

<template>
  <div class="nginx-layout">
    <section class="panel nginx-panel">
      <div class="panel-head">
        <div>
          <div class="panel-title">Nginx 虚拟主机站点</div>
          <div class="panel-subtitle">
            共 {{ filteredSites.length }} 个站点 · 包含反向代理、静态映射和重定向配置
          </div>
        </div>
        <div class="panel-tools">
          <input
            v-model="searchQuery"
            class="filter-input"
            type="text"
            placeholder="搜索域名或配置文件"
          />
          <select v-model="typeFilter" class="filter-select">
            <option value="all">所有类型</option>
            <option value="proxy">反向代理</option>
            <option value="static">静态目录</option>
          </select>
          <select v-model="sslFilter" class="filter-select">
            <option value="all">SSL/HTTPS 状态</option>
            <option value="ssl">启用 SSL</option>
            <option value="nossl">未启用 SSL</option>
          </select>
          <button type="button" class="icon-button" title="刷新列表" @click="fetchSites">
            <RefreshCw :size="16" :class="{ spinning: loading }" />
          </button>
        </div>
      </div>

      <div v-if="loading && sites.length === 0" class="empty-state">
        <Loader2 :size="20" class="spinning" />
        <span>正在扫描虚拟主机配置文件…</span>
      </div>
      <div v-else-if="errorMessage && sites.length === 0" class="empty-state error">
        <AlertTriangle :size="20" />
        <span>{{ errorMessage }}</span>
      </div>
      <div v-else-if="filteredSites.length === 0" class="empty-state">
        <CircleSlash :size="20" />
        <span>没有找到匹配的 Nginx 站点</span>
      </div>

      <div v-else class="table-container">
        <table class="nginx-table">
          <thead>
            <tr>
              <th>配置文件</th>
              <th>绑定域名 (server_name)</th>
              <th>监听端口</th>
              <th>SSL 状态</th>
              <th>映射目标 / 静态根目录</th>
              <th>站点状态</th>
              <th class="actions-col">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="s in filteredSites" :key="s.filename" :class="{ disabled: !s.enabled }">
              <td class="mono font-semibold file-col">
                <FileCode :size="14" class="file-icon" />
                <span>{{ s.filename }}</span>
              </td>
              <td>
                <div class="domains-list">
                  <span
                    v-for="d in s.domains"
                    :key="d"
                    class="domain-tag"
                  >
                    {{ d }}
                  </span>
                  <span v-if="s.domains.length === 0" class="text-soft">—</span>
                </div>
              </td>
              <td class="mono">
                {{ s.ports.join(', ') || '—' }}
              </td>
              <td>
                <span v-if="s.ssl" class="ssl-indicator enabled" :title="s.ssl_cert_path">
                  <Lock :size="12" />
                  HTTPS 启用
                </span>
                <span v-else class="ssl-indicator disabled">
                  <Unlock :size="12" />
                  HTTP 仅
                </span>
              </td>
              <td class="mono target-col text-soft">
                <div v-if="s.proxy_pass && s.proxy_pass.length > 0" class="proxy-badge">
                  <Globe :size="12" />
                  <span class="proxy-text" :title="s.proxy_pass.join(', ')">代: {{ s.proxy_pass.join(', ') }}</span>
                </div>
                <div v-else-if="s.root" class="root-badge">
                  <Database :size="12" />
                  <span class="root-text" :title="s.root">根: {{ s.root }}</span>
                </div>
                <div v-else class="text-soft">重定向或自定义路由</div>
              </td>
              <td>
                <span v-if="s.enabled" class="status-indicator enabled">
                  ● 已启用
                </span>
                <span v-else class="status-indicator disabled">
                  ○ 已停用
                </span>
              </td>
              <td class="actions-col">
                <button
                  type="button"
                  class="config-btn"
                  title="查看 Nginx 配置文件内容"
                  @click="openConfig(s.filename, s.name)"
                >
                  <Code2 :size="14" />
                  查看配置
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <!-- 配置查看弹窗 -->
    <div v-if="showConfigModal" class="modal-overlay">
      <div class="modal-card config-modal-card">
        <div class="modal-header">
          <div class="modal-title-group">
            <FileCode class="modal-icon text-teal" :size="18" />
            <h3 class="modal-title">Nginx 配置：{{ activeSiteName }}</h3>
          </div>
          <div class="modal-tools">
            <button
              v-if="configText"
              type="button"
              class="icon-button"
              :title="copied ? '已复制' : '复制配置'"
              @click="copyConfig"
            >
              <Check v-if="copied" :size="16" class="text-green" />
              <Copy v-else :size="16" />
            </button>
            <button type="button" class="icon-button" title="重新加载" @click="fetchConfig">
              <RefreshCw :size="16" :class="{ spinning: configLoading }" />
            </button>
            <button type="button" class="close-btn" @click="closeConfig">
              <X :size="16" />
            </button>
          </div>
        </div>

        <div class="config-modal-body">
          <div v-if="configLoading && !configText" class="config-loading">
            <Loader2 :size="24" class="spinning" />
            <span>读取配置文件中…</span>
          </div>
          <div v-else-if="configError" class="config-error-state">
            <ShieldAlert :size="24" />
            <span>{{ configError }}</span>
          </div>
          <pre v-else class="config-pre"><code v-if="configText">{{ configText }}</code><code v-else class="text-soft">（配置文件为空）</code></pre>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.nginx-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 18px;
}

.nginx-panel {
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

.nginx-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.nginx-table th,
.nginx-table td {
  padding: 10px 12px;
  text-align: left;
  border-bottom: 1px solid var(--border);
}

.nginx-table th {
  color: var(--text-dim);
  font-weight: 500;
  font-size: 11px;
  text-transform: uppercase;
  letter-spacing: 0.06em;
}

.nginx-table tbody tr:hover {
  background: var(--bg-subtle);
}

.nginx-table tbody tr.disabled {
  opacity: 0.55;
}

.file-col {
  display: flex;
  align-items: center;
  gap: 8px;
}

.file-icon {
  color: var(--teal);
  flex-shrink: 0;
}

.domains-list {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.domain-tag {
  font-size: 11px;
  padding: 2px 6px;
  background: var(--bg-elevated);
  border: 1px solid var(--border);
  color: var(--text);
  border-radius: var(--radius-sm);
  font-family: ui-monospace, Menlo, monospace;
}

.ssl-indicator {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
}

.ssl-indicator.enabled {
  color: var(--green);
}

.ssl-indicator.disabled {
  color: var(--text-soft);
}

.target-col {
  max-width: 260px;
}

.proxy-badge,
.root-badge {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
}

.proxy-badge svg {
  color: var(--blue);
}

.root-badge svg {
  color: var(--amber);
}

.proxy-text,
.root-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.status-indicator {
  font-size: 12px;
}

.status-indicator.enabled {
  color: var(--green);
}

.status-indicator.disabled {
  color: var(--text-soft);
}

.actions-col {
  text-align: right;
  width: 100px;
}

.config-btn {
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

.config-btn:hover {
  background: var(--teal-dim);
  border-color: rgba(61, 214, 196, 0.2);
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

.text-green {
  color: var(--green) !important;
}

/* 弹窗配置 */
.config-modal-card {
  max-width: 800px;
  width: 100%;
}

.config-modal-body {
  background: #05070a;
  height: 480px;
  position: relative;
  border-top: 1px solid var(--border);
}

.config-pre {
  margin: 0;
  padding: 14px;
  height: 100%;
  overflow-y: auto;
  font-family: ui-monospace, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  line-height: 1.5;
  color: #a4b1cd;
  white-space: pre;
}

.config-loading {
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

.config-error-state {
  padding: 20px;
  color: var(--rose);
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
}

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
