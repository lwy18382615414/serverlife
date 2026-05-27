<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Activity, AlertTriangle, KeyRound, Lock, ShieldAlert, ShieldCheck, Trash2 } from 'lucide-vue-next'

import { ApiError, api } from '@/api/client'
import { useAuth } from '@/composables/useAuth'
import type {
  HostKeyChallenge,
  HostView,
  LocalModeStatus,
  LoginResponse,
} from '@/types/api'

const router = useRouter()
const route = useRoute()
const auth = useAuth()

type TabName = 'remote' | 'local'

const activeTab = ref<TabName>('remote')
const submitting = ref(false)
const errorMessage = ref<string>('')
const successMessage = ref<string>('')

// 远程主机表单。
const remoteForm = ref({
  name: '',
  host: '',
  port: 22,
  username: 'root',
  auth_type: 'password' as 'password' | 'private_key',
  credential: '',
  passphrase: '',
  remember: false,
})
const trustFingerprint = ref<string>('')

// 本地主机表单。
const localPassword = ref('')

// 本地模式可用性 / 主机簿。
const localEnabled = ref(false)
const hosts = ref<HostView[]>([])
const selectedHostId = ref<string>('')

// TOFU 与 Host Key 异常状态。
const pendingChallenge = ref<HostKeyChallenge | null>(null)
const mismatchAlert = ref<{ fingerprint: string } | null>(null)

const redirectTarget = computed<string>(() => {
  if (typeof route.query.redirect === 'string') return route.query.redirect
  return '/services'
})

onMounted(async () => {
  try {
    const { data } = await api.get<LocalModeStatus>('/auth/local-status')
    localEnabled.value = data.enabled
  } catch {
    localEnabled.value = false
  }
  await loadHosts()
})

async function loadHosts(): Promise<void> {
  // 主机簿条目登录前是公开列表的话会暴露内网拓扑；走 /auth/me 后才请求会更安全，
  // 但登录页要预填还是得读。妥协：失败静默，给已登录用户的会话才能成功。
  try {
    const { data } = await api.get<HostView[]>('/hosts')
    hosts.value = data
  } catch {
    hosts.value = []
  }
}

function selectHost(host: HostView): void {
  selectedHostId.value = host.id
  remoteForm.value.name = host.name
  remoteForm.value.host = host.host
  remoteForm.value.port = host.port
  remoteForm.value.username = host.username
}

async function deleteHost(host: HostView): Promise<void> {
  if (!confirm(`确认删除主机簿条目 "${host.name}"？`)) return
  try {
    await api.delete(`/hosts/${encodeURIComponent(host.id)}`, { query: { confirm: host.id } })
    hosts.value = hosts.value.filter((h) => h.id !== host.id)
    if (selectedHostId.value === host.id) selectedHostId.value = ''
  } catch (err) {
    errorMessage.value = err instanceof ApiError ? err.message : '删除主机失败'
  }
}

function resetMessages(): void {
  errorMessage.value = ''
  successMessage.value = ''
}

async function onRemoteSubmit(): Promise<void> {
  if (submitting.value) return
  resetMessages()
  submitting.value = true
  try {
    const payload = {
      is_local: false,
      host: remoteForm.value.host.trim(),
      port: Number(remoteForm.value.port) || 22,
      username: remoteForm.value.username.trim(),
      auth_type: remoteForm.value.auth_type,
      credential: remoteForm.value.credential,
      passphrase: remoteForm.value.passphrase || undefined,
      trust_fingerprint: trustFingerprint.value || undefined,
    }
    const result = await api.post<LoginResponse>('/auth/login', payload)
    // 登录成功：可选写入主机簿（只在初次登录 + 用户勾选时入库）。
    if (remoteForm.value.remember && !selectedHostId.value) {
      try {
        await api.post('/hosts', {
          name: remoteForm.value.name.trim() || `${remoteForm.value.username}@${remoteForm.value.host}`,
          host: remoteForm.value.host.trim(),
          port: Number(remoteForm.value.port) || 22,
          username: remoteForm.value.username.trim(),
          remark: '',
        })
      } catch {
        // 主机簿失败不阻塞登录流程。
      }
    }
    auth.setSession(result.data.session)
    await router.replace(redirectTarget.value)
  } catch (err) {
    handleLoginError(err)
  } finally {
    submitting.value = false
    trustFingerprint.value = ''
  }
}

function handleLoginError(err: unknown): void {
  if (err instanceof ApiError) {
    if (err.code === 'HOST_KEY_MISMATCH') {
      const fp = (err.details as { observed_fingerprint?: string } | undefined)?.observed_fingerprint ?? ''
      mismatchAlert.value = { fingerprint: fp }
      return
    }
    if (err.code === 'HOST_KEY_CHALLENGE') {
      const challenge = (err.details as { host_key_challenge?: HostKeyChallenge } | undefined)?.host_key_challenge
      if (challenge) {
        pendingChallenge.value = challenge
        return
      }
    }
    errorMessage.value = err.message
  } else {
    errorMessage.value = '登录失败，请稍后再试'
  }
}

function confirmHostKey(): void {
  if (!pendingChallenge.value) return
  trustFingerprint.value = pendingChallenge.value.fingerprint
  pendingChallenge.value = null
  // 直接复用 onRemoteSubmit，二次提交时携带 trust_fingerprint。
  void onRemoteSubmit()
}

function cancelHostKey(): void {
  pendingChallenge.value = null
}

async function onLocalSubmit(): Promise<void> {
  if (submitting.value) return
  resetMessages()
  submitting.value = true
  try {
    const result = await api.post<LoginResponse>('/auth/login', {
      is_local: true,
      gateway_password: localPassword.value,
    })
    auth.setSession(result.data.session)
    await router.replace(redirectTarget.value)
  } catch (err) {
    errorMessage.value = err instanceof ApiError ? err.message : '登录失败，请稍后再试'
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="login-shell">
    <div class="login-card">
      <div class="login-brand">
        <div class="brand-mark">SL</div>
        <div>
          <div class="brand-name">ServerLite</div>
          <div class="brand-subtitle">无状态 SSH 登录网关</div>
        </div>
      </div>

      <div class="tabs" role="tablist">
        <button
          type="button"
          class="tab"
          :class="{ active: activeTab === 'remote' }"
          role="tab"
          :aria-selected="activeTab === 'remote'"
          @click="activeTab = 'remote'"
        >
          <KeyRound :size="14" /> 远程主机 (SSH)
        </button>
        <button
          type="button"
          class="tab"
          :class="{ active: activeTab === 'local' }"
          role="tab"
          :aria-selected="activeTab === 'local'"
          :disabled="!localEnabled"
          :title="localEnabled ? '本地管理模式已启用' : '未配置 SERVERLITE_ADMIN_PASSWORD'"
          @click="localEnabled && (activeTab = 'local')"
        >
          <Lock :size="14" /> 本地主机
        </button>
      </div>

      <div v-if="mismatchAlert" class="alert alert-error" role="alert">
        <ShieldAlert :size="18" />
        <div>
          <div class="alert-title">Host Key 指纹不一致，可能存在中间人攻击</div>
          <div class="alert-body">
            远端返回指纹 <code>{{ mismatchAlert.fingerprint }}</code> 与已记录的不一致。
            如确认远端 SSH 已重装，请联系运维通过 CLI 清理信任记录后再尝试。
          </div>
        </div>
        <button type="button" class="alert-dismiss" @click="mismatchAlert = null">关闭</button>
      </div>

      <!-- 远程主机 Tab -->
      <section v-if="activeTab === 'remote'" class="tab-panel">
        <div v-if="hosts.length > 0" class="host-book">
          <div class="host-book-title">主机簿</div>
          <ul class="host-list">
            <li
              v-for="host in hosts"
              :key="host.id"
              class="host-item"
              :class="{ active: selectedHostId === host.id }"
            >
              <button type="button" class="host-pick" @click="selectHost(host)">
                <div class="host-name">{{ host.name }}</div>
                <div class="host-meta">{{ host.username }}@{{ host.host }}:{{ host.port }}</div>
              </button>
              <button
                type="button"
                class="icon-button danger"
                title="删除"
                @click="deleteHost(host)"
              >
                <Trash2 :size="14" />
              </button>
            </li>
          </ul>
        </div>

        <form class="login-form" @submit.prevent="onRemoteSubmit">
          <label class="login-field">
            <span>名称（选填）</span>
            <input v-model="remoteForm.name" type="text" placeholder="Production Web" />
          </label>
          <div class="login-row">
            <label class="login-field grow">
              <span>SSH Host</span>
              <input v-model="remoteForm.host" type="text" required placeholder="192.168.1.100" autocomplete="off" />
            </label>
            <label class="login-field port">
              <span>端口</span>
              <input v-model.number="remoteForm.port" type="number" min="1" max="65535" required />
            </label>
          </div>
          <label class="login-field">
            <span>用户名</span>
            <input v-model="remoteForm.username" type="text" required autocomplete="off" />
          </label>
          <label class="login-field">
            <span>认证方式</span>
            <select v-model="remoteForm.auth_type">
              <option value="password">密码</option>
              <option value="private_key">私钥 (PEM)</option>
            </select>
          </label>
          <label class="login-field">
            <span>{{ remoteForm.auth_type === 'password' ? '密码' : '私钥内容（PEM）' }}</span>
            <textarea
              v-if="remoteForm.auth_type === 'private_key'"
              v-model="remoteForm.credential"
              rows="4"
              required
              autocomplete="off"
              placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
            />
            <input
              v-else
              v-model="remoteForm.credential"
              type="password"
              required
              autocomplete="new-password"
              placeholder="••••••••"
            />
          </label>
          <label v-if="remoteForm.auth_type === 'private_key'" class="login-field">
            <span>私钥口令（可选）</span>
            <input v-model="remoteForm.passphrase" type="password" autocomplete="new-password" />
          </label>
          <label class="login-checkbox">
            <input v-model="remoteForm.remember" type="checkbox" :disabled="!!selectedHostId" />
            <span>登录成功后保存到主机簿（仅 host/port/username/备注，不保存凭证）</span>
          </label>
          <button class="login-submit" type="submit" :disabled="submitting">
            <Activity :size="16" />
            {{ submitting ? '登录中…' : '登录' }}
          </button>
          <div v-if="errorMessage" class="login-error" role="alert">{{ errorMessage }}</div>
          <div v-if="successMessage" class="login-info">{{ successMessage }}</div>
        </form>
      </section>

      <!-- 本地主机 Tab -->
      <section v-else class="tab-panel">
        <form class="login-form" @submit.prevent="onLocalSubmit">
          <label class="login-field">
            <span>网关管理密码</span>
            <input
              v-model="localPassword"
              type="password"
              required
              autocomplete="current-password"
              placeholder="SERVERLITE_ADMIN_PASSWORD"
            />
          </label>
          <button class="login-submit" type="submit" :disabled="submitting">
            <Activity :size="16" />
            {{ submitting ? '登录中…' : '登录本地主机' }}
          </button>
          <div v-if="errorMessage" class="login-error" role="alert">{{ errorMessage }}</div>
        </form>
      </section>

      <div class="login-meta">
        <ShieldCheck :size="14" />
        <span>HttpOnly Cookie + CSRF · 凭证仅在内存中保留至会话结束</span>
      </div>
    </div>

    <!-- TOFU 确认弹窗 -->
    <div v-if="pendingChallenge" class="modal-backdrop" role="dialog" aria-modal="true">
      <div class="modal-card">
        <div class="modal-head">
          <AlertTriangle :size="18" />
          <h2>首次连接：请确认 Host Key 指纹</h2>
        </div>
        <p class="modal-body">
          首次连接到 <code>{{ pendingChallenge.host }}:{{ pendingChallenge.port }}</code>，
          远端 Host Key 类型为 <strong>{{ pendingChallenge.key_type }}</strong>，指纹：
        </p>
        <div class="fingerprint">{{ pendingChallenge.fingerprint }}</div>
        <p class="modal-hint">
          请通过 <code>ssh-keyscan</code> 或服务器登录后执行
          <code>ssh-keygen -lf /etc/ssh/ssh_host_*_key.pub</code>
          核对指纹是否一致，确认无误后点击信任。
        </p>
        <div class="modal-actions">
          <button type="button" class="ghost-button" @click="cancelHostKey">取消</button>
          <button type="button" class="primary-button" @click="confirmHostKey">信任并继续</button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.login-shell {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background:
    radial-gradient(60% 60% at 50% 0%, rgba(61, 214, 196, 0.08), transparent 70%),
    var(--bg);
}

.login-card {
  width: 100%;
  max-width: 480px;
  background: var(--bg-panel);
  border: 1px solid var(--border);
  border-radius: 12px;
  box-shadow: var(--shadow);
  padding: 24px;
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.login-brand {
  display: flex;
  align-items: center;
  gap: 12px;
}

.brand-mark {
  width: 40px;
  height: 40px;
  border-radius: 10px;
  background: linear-gradient(135deg, var(--teal), var(--blue));
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 700;
  color: #0d1117;
}

.brand-name {
  font-size: 16px;
  font-weight: 600;
}

.brand-subtitle {
  font-size: 12px;
  color: var(--text-dim);
}

.tabs {
  display: flex;
  gap: 4px;
  background: var(--bg-subtle);
  border-radius: var(--radius-sm);
  padding: 4px;
}

.tab {
  flex: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-dim);
  font-size: 13px;
  cursor: pointer;
}

.tab.active {
  background: var(--bg-panel);
  color: var(--text);
  box-shadow: 0 0 0 1px var(--border);
}

.tab:disabled {
  cursor: not-allowed;
  opacity: 0.45;
}

.host-book {
  background: var(--bg-subtle);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.host-book-title {
  font-size: 12px;
  color: var(--text-dim);
}

.host-list {
  list-style: none;
  padding: 0;
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-height: 140px;
  overflow-y: auto;
}

.host-item {
  display: flex;
  align-items: center;
  gap: 6px;
  border-radius: var(--radius-sm);
}

.host-pick {
  flex: 1;
  text-align: left;
  background: transparent;
  border: 1px solid transparent;
  border-radius: var(--radius-sm);
  padding: 6px 10px;
  color: var(--text);
  cursor: pointer;
}

.host-item.active .host-pick {
  background: var(--bg-elevated);
  border-color: var(--teal);
}

.host-name {
  font-size: 13px;
}

.host-meta {
  font-size: 11px;
  color: var(--text-dim);
  font-family: ui-monospace, Menlo, monospace;
}

.login-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.login-row {
  display: flex;
  gap: 10px;
}

.login-row .grow {
  flex: 1;
}

.login-row .port {
  width: 100px;
}

.login-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 12px;
  color: var(--text-dim);
}

.login-field input,
.login-field textarea,
.login-field select {
  border: 1px solid var(--border);
  background: var(--bg-subtle);
  border-radius: var(--radius-sm);
  padding: 10px 12px;
  color: var(--text);
  font-size: 14px;
  font-family: inherit;
}

.login-field textarea {
  font-family: ui-monospace, Menlo, monospace;
  font-size: 12px;
}

.login-field input:focus,
.login-field textarea:focus,
.login-field select:focus {
  border-color: var(--teal);
  box-shadow: var(--focus);
}

.login-checkbox {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--text-dim);
}

.login-submit {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  background: var(--teal);
  color: #0d1117;
  font-weight: 600;
  padding: 10px 14px;
  border-radius: var(--radius);
  cursor: pointer;
  transition: filter 0.15s ease;
  border: none;
}

.login-submit:hover:not(:disabled) {
  filter: brightness(1.05);
}

.login-submit:disabled {
  opacity: 0.6;
  cursor: progress;
}

.login-error {
  background: var(--rose-dim);
  border: 1px solid rgba(238, 106, 126, 0.35);
  color: var(--rose);
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  font-size: 13px;
}

.login-info {
  background: var(--teal-dim);
  color: var(--teal);
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  font-size: 13px;
}

.alert {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 12px;
  border-radius: var(--radius-sm);
  font-size: 13px;
}

.alert-error {
  background: var(--rose-dim);
  color: var(--rose);
  border: 1px solid rgba(238, 106, 126, 0.45);
}

.alert-title {
  font-weight: 600;
}

.alert-body {
  margin-top: 4px;
  color: var(--text);
}

.alert-dismiss {
  margin-left: auto;
  background: transparent;
  color: inherit;
  border: 1px solid currentColor;
  border-radius: var(--radius-sm);
  padding: 4px 8px;
  cursor: pointer;
  font-size: 12px;
}

.login-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--text-soft);
}

.modal-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.55);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}

.modal-card {
  max-width: 480px;
  width: 100%;
  background: var(--bg-panel);
  border: 1px solid var(--border);
  border-radius: 12px;
  box-shadow: var(--shadow);
  padding: 22px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.modal-head {
  display: flex;
  align-items: center;
  gap: 8px;
}

.modal-head h2 {
  font-size: 15px;
  margin: 0;
}

.modal-body {
  font-size: 13px;
  color: var(--text-dim);
  margin: 0;
}

.fingerprint {
  font-family: ui-monospace, Menlo, monospace;
  background: var(--bg-subtle);
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  word-break: break-all;
}

.modal-hint {
  font-size: 12px;
  color: var(--text-soft);
  margin: 0;
}

.modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}

.primary-button {
  background: var(--teal);
  color: #0d1117;
  border: none;
  border-radius: var(--radius-sm);
  padding: 8px 14px;
  font-weight: 600;
  cursor: pointer;
}

.ghost-button {
  background: transparent;
  color: var(--text-dim);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  padding: 8px 14px;
  cursor: pointer;
}

.icon-button.danger {
  color: var(--rose);
  background: transparent;
  border: 1px solid transparent;
  padding: 4px;
  border-radius: var(--radius-sm);
  cursor: pointer;
}

.icon-button.danger:hover {
  background: var(--rose-dim);
}

code {
  font-family: ui-monospace, Menlo, monospace;
  background: var(--bg-subtle);
  padding: 1px 4px;
  border-radius: 4px;
}
</style>
