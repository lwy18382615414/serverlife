<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Activity, LogOut, Menu, RefreshCw, Search } from 'lucide-vue-next'

import { useAuth } from '@/composables/useAuth'
import { pages, sectionOrder, type PageMeta } from '@/nav'

const router = useRouter()
const route = useRoute()
const auth = useAuth()

const search = ref('')

const visiblePages = computed<PageMeta[]>(() => {
  const keyword = search.value.trim().toLowerCase()
  if (!keyword) return pages
  return pages.filter((page) =>
    [page.title, page.section, page.description].some((field) =>
      field.toLowerCase().includes(keyword),
    ),
  )
})

const groupedPages = computed(() =>
  sectionOrder
    .map((section) => ({
      section,
      pages: visiblePages.value.filter((page) => page.section === section),
    }))
    .filter((group) => group.pages.length > 0),
)

const activePageId = computed<string | undefined>(() => {
  const meta = route.meta as { pageId?: string }
  if (meta.pageId) return meta.pageId
  if (route.name === 'placeholder') {
    return route.params.pageId as string | undefined
  }
  return undefined
})

const currentPage = computed<PageMeta | undefined>(() =>
  pages.find((page) => page.id === activePageId.value),
)

const hostLabel = computed<string>(() => {
  const session = auth.state.session
  if (!session) return ''
  if (session.is_local) return '管理中: Local Host'
  return `管理中: ${session.host_info}`
})

async function onLogout(): Promise<void> {
  try {
    await auth.logout()
  } finally {
    await router.replace({ name: 'login' })
  }
}

async function onSwitchHost(): Promise<void> {
  // 切换主机 = 注销当前会话后回到登录页，让用户重新选目标。
  await onLogout()
}
</script>

<template>
  <div class="app-shell">
    <aside class="sidebar">
      <div class="brand">
        <div class="brand-mark">SL</div>
        <div>
          <div class="brand-name">ServerLite</div>
          <div class="brand-subtitle">无状态 SSH 网关</div>
        </div>
      </div>

      <label class="search-box">
        <Search class="search-icon" :size="16" />
        <input v-model="search" type="search" placeholder="筛选页面" />
      </label>

      <nav class="nav">
        <section v-for="group in groupedPages" :key="group.section" class="nav-group">
          <h2>{{ group.section }}</h2>
          <router-link
            v-for="page in group.pages"
            :key="page.id"
            :to="page.to"
            class="nav-item"
            :class="{ active: page.id === activePageId }"
          >
            <component :is="page.icon" class="nav-icon" :size="18" />
            <span class="nav-label">{{ page.title }}</span>
            <span v-if="page.live" class="nav-live" title="已接通真实数据">●</span>
          </router-link>
        </section>
      </nav>
    </aside>

    <main class="workspace">
      <header class="topbar">
        <div>
          <div class="eyebrow">{{ hostLabel || '未连接' }}</div>
          <h1>{{ currentPage?.title ?? 'ServerLite' }}</h1>
          <p v-if="currentPage" class="subtitle">{{ currentPage.description }}</p>
        </div>

        <div class="topbar-actions">
          <span class="pill success">
            <Activity :size="14" />
            {{ auth.state.session?.is_local ? '本地模式' : '远程模式' }}
          </span>
          <button type="button" class="topbar-user" @click="onSwitchHost" title="切换到其他主机">
            切换主机
          </button>
          <button type="button" class="icon-button" @click="onLogout" title="注销并断开连接">
            <LogOut :size="16" />
          </button>
          <button type="button" class="icon-button" @click="router.go(0)" title="刷新">
            <RefreshCw :size="16" />
          </button>
          <button type="button" class="icon-button mobile-only" title="菜单">
            <Menu :size="16" />
          </button>
        </div>
      </header>

      <router-view />
    </main>
  </div>
</template>

<style scoped>
.nav-item {
  text-decoration: none;
}
.nav-live {
  margin-left: auto;
  color: var(--teal);
  font-size: 10px;
}
.topbar-user {
  font-size: 12px;
  color: var(--text-dim);
  padding: 4px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--bg-subtle);
  cursor: pointer;
}
.topbar-user:hover {
  border-color: var(--teal);
  color: var(--text);
}
</style>
