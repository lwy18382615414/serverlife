import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'

import { useAuth } from '@/composables/useAuth'

const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'login',
    component: () => import('@/views/LoginView.vue'),
    meta: { public: true },
  },
  {
    // 已登录路由统一走 AppShell 作为 layout。
    path: '/',
    component: () => import('@/layouts/AppShell.vue'),
    meta: { requiresAuth: true },
    children: [
      { path: '', redirect: '/services' },
      {
        path: 'dashboard',
        name: 'dashboard',
        component: () => import('@/views/PlaceholderView.vue'),
        meta: { requiresAuth: true, pageId: 'dashboard' },
      },
      {
        path: 'services',
        name: 'services',
        component: () => import('@/views/ServicesView.vue'),
        meta: { requiresAuth: true, pageId: 'services' },
      },
      {
        path: 'services/:name',
        name: 'service-detail',
        component: () => import('@/views/ServicesView.vue'),
        meta: { requiresAuth: true, pageId: 'services' },
      },
      {
        path: 'docker',
        name: 'docker',
        component: () => import('@/views/DockerView.vue'),
        meta: { requiresAuth: true, pageId: 'docker' },
      },
      {
        path: 'docker/:id',
        name: 'docker-detail',
        component: () => import('@/views/DockerView.vue'),
        meta: { requiresAuth: true, pageId: 'docker' },
      },
      {
        path: 'nginx',
        name: 'nginx',
        component: () => import('@/views/NginxView.vue'),
        meta: { requiresAuth: true, pageId: 'nginx' },
      },
      {
        path: 'audit',
        name: 'audit',
        component: () => import('@/views/AuditView.vue'),
        meta: { requiresAuth: true, pageId: 'logs' },
      },
      {
        // 14 个还未接通的模块共用 PlaceholderView。
        path: 'page/:pageId',
        name: 'placeholder',
        component: () => import('@/views/PlaceholderView.vue'),
        meta: { requiresAuth: true },
      },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/services',
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

router.beforeEach(async (to) => {
  const auth = useAuth()
  if (!auth.state.ready) {
    await auth.bootstrap()
  }
  const isAuthed = auth.state.session !== null
  if (to.matched.some((record) => record.meta.requiresAuth) && !isAuthed) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  if (to.name === 'login' && isAuthed) {
    return { path: '/services' }
  }
  return true
})

export default router
