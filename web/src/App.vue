<script setup lang="ts">
import { Button } from '@ui-sdk/vue/button'
import { Activity, BookOpen, Layers3 } from '@lucide/vue'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { describeError, loadConfig } from './api'
import type { FrontendConfig } from './api'
import Notes from './Notes.vue'
import ServiceStatus from './ServiceStatus.vue'

type Screen = 'notes' | 'status'

const screens = { notes: '笔记', status: '服务状态' }
const currentScreen = (): Screen => location.hash === '#status' ? 'status' : 'notes'

const screen = ref(currentScreen())
const config = ref<FrontendConfig>()
const error = ref('')
const content = ref<HTMLElement>()
const selected = computed(() => config.value?.notesEnabled ? screen.value : 'status')
let request: AbortController | undefined

async function load() {
  error.value = ''
  const controller = new AbortController()
  request = controller
  try {
    config.value = await loadConfig(controller.signal)
  } catch (failure) {
    if (!controller.signal.aborted) error.value = describeError(failure)
  }
}

function onHashChange() {
  screen.value = currentScreen()
}

onMounted(() => {
  window.addEventListener('hashchange', onHashChange)
  void load()
})

onBeforeUnmount(() => {
  window.removeEventListener('hashchange', onHashChange)
  request?.abort()
})

watch(selected, (page) => {
  document.title = screens[page] + ' · 工作台'
}, { immediate: true })
</script>

<template>
  <div class="workspace">
    <a class="skip-link" href="#content" @click.prevent="content?.focus()">跳到内容</a>
    <aside class="sidebar">
      <div class="brand">
        <span class="brand-mark"><Layers3 :size="20" aria-hidden="true" /></span>
        <span>工作台</span>
      </div>
      <nav aria-label="主导航">
        <a v-if="config?.notesEnabled" href="#notes" :aria-current="selected === 'notes' ? 'page' : undefined">
          <BookOpen :size="18" aria-hidden="true" /> 笔记
        </a>
        <a href="#status" :aria-current="selected === 'status' ? 'page' : undefined">
          <Activity :size="18" aria-hidden="true" /> 服务状态
        </a>
      </nav>
    </aside>
    <main id="content" ref="content" tabindex="-1" class="main-content">
      <template v-if="config">
        <Notes v-if="selected === 'notes'" :prefix="config.apiPrefix" />
        <ServiceStatus v-else />
      </template>
      <div v-else-if="error" class="panel page-state">
        <p role="alert">{{ error }}</p>
        <Button class="action" @click="load">重试</Button>
      </div>
      <p v-else class="muted">正在载入工作台…</p>
    </main>
  </div>
</template>
