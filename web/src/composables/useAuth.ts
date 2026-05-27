// 鉴权态：模块级单例 reactive，多视图共享同一份 session 数据。

import { reactive, readonly } from 'vue'

import { ApiError, api } from '@/api/client'
import type { SessionView } from '@/types/api'

interface AuthState {
  session: SessionView | null
  bootstrapping: boolean
  ready: boolean
}

const state = reactive<AuthState>({
  session: null,
  bootstrapping: false,
  ready: false,
})

async function bootstrap(): Promise<void> {
  if (state.ready || state.bootstrapping) return
  state.bootstrapping = true
  try {
    const { data } = await api.get<SessionView>('/auth/me')
    state.session = data
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) {
      state.session = null
    } else {
      state.session = null
    }
  } finally {
    state.bootstrapping = false
    state.ready = true
  }
}

function setSession(session: SessionView): void {
  state.session = session
  state.ready = true
}

async function logout(): Promise<void> {
  try {
    await api.post('/auth/logout')
  } catch (err) {
    if (!(err instanceof ApiError) || err.status !== 401) {
      throw err
    }
  } finally {
    state.session = null
  }
}

export function useAuth() {
  return {
    state: readonly(state),
    bootstrap,
    setSession,
    logout,
  }
}
