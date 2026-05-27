<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { ArrowRight, Database, FileText, Globe, ShieldAlert, ShieldCheck, Zap } from 'lucide-vue-next'

import { getPageByRouteId, pages } from '@/nav'

const route = useRoute()

const activePageId = computed<string | undefined>(() => {
  const meta = route.meta as { pageId?: string }
  if (meta.pageId) return meta.pageId
  return route.params.pageId as string | undefined
})

const currentPage = computed(() =>
  getPageByRouteId(activePageId.value) ?? pages[0],
)

const pulseStats = computed(() =>
  currentPage.value.stats.map((stat, index) => ({
    ...stat,
    tone: (['teal', 'amber', 'rose'] as const)[index % 3],
  })),
)

const timeline = computed(() =>
  currentPage.value.feed.map((item, index) => ({
    label: `${index + 1}`,
    text: item,
  })),
)
</script>

<template>
  <section v-if="pulseStats.length > 0" class="stats-grid">
    <article v-for="stat in pulseStats" :key="stat.label" class="stat-card" :class="stat.tone">
      <div class="stat-label">{{ stat.label }}</div>
      <div class="stat-value">{{ stat.value }}</div>
      <div class="stat-note">{{ stat.note }}</div>
    </article>
  </section>

  <section class="workspace-grid">
    <article class="panel primary-panel">
      <div class="panel-head">
        <div>
          <div class="panel-title">{{ currentPage.title }}</div>
          <div class="panel-subtitle">{{ currentPage.section }} · 原型阶段，尚未接入真实数据</div>
        </div>
        <div class="panel-tools">
          <button
            v-for="action in currentPage.actions"
            :key="action"
            type="button"
            class="pill-action"
            disabled
          >
            {{ action }}
            <ArrowRight :size="14" />
          </button>
        </div>
      </div>

      <div class="action-grid">
        <button type="button" class="action-card" disabled>
          <ShieldCheck :size="18" />
          <div>
            <strong>安全检查</strong>
            <span>确认高危操作</span>
          </div>
        </button>
        <button type="button" class="action-card" disabled>
          <Zap :size="18" />
          <div>
            <strong>快速执行</strong>
            <span>触发常用任务</span>
          </div>
        </button>
        <button type="button" class="action-card" disabled>
          <FileText :size="18" />
          <div>
            <strong>查看详情</strong>
            <span>打开审计记录</span>
          </div>
        </button>
      </div>

      <div v-if="timeline.length > 0" class="timeline">
        <div class="timeline-head">最近状态（mock）</div>
        <div v-for="entry in timeline" :key="entry.label" class="timeline-row">
          <div class="timeline-badge">{{ entry.label }}</div>
          <div class="timeline-text">{{ entry.text }}</div>
        </div>
      </div>
    </article>

    <aside class="side-stack">
      <article class="panel side-panel">
        <div class="panel-head compact">
          <div>
            <div class="panel-title">面板信号</div>
            <div class="panel-subtitle">运行与安全</div>
          </div>
        </div>
        <div class="signal-list">
          <div class="signal-row">
            <Database :size="16" />
            <div>
              <strong>数据层</strong>
              <span>迁移仅向前</span>
            </div>
          </div>
          <div class="signal-row">
            <ShieldAlert :size="16" />
            <div>
              <strong>危险操作</strong>
              <span>需要 confirm 参数</span>
            </div>
          </div>
          <div class="signal-row">
            <Globe :size="16" />
            <div>
              <strong>API 前缀</strong>
              <span>/api/v1</span>
            </div>
          </div>
        </div>
      </article>
    </aside>
  </section>
</template>
