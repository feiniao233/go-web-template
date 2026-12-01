<script setup lang="ts">
import { Button } from '@ui-sdk/vue/button'
import { RefreshCw } from '@lucide/vue'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { describeError, readiness, version } from './api'
import type { Readiness, Version } from './api'

const result = ref<{
  readiness: PromiseSettledResult<Readiness>
  version: PromiseSettledResult<Version>
}>()
let request: AbortController | undefined

const ready = computed(() => result.value?.readiness.status === 'fulfilled' ? result.value.readiness.value : undefined)
const build = computed(() => result.value?.version.status === 'fulfilled' ? result.value.version.value : undefined)

async function refresh() {
  result.value = undefined
  const controller = new AbortController()
  request = controller
  const [ready, build] = await Promise.allSettled([readiness(controller.signal), version(controller.signal)])
  if (!controller.signal.aborted) result.value = { readiness: ready, version: build }
}

onMounted(refresh)
onBeforeUnmount(() => request?.abort())
</script>

<template>
  <header class="page-heading">
    <h1>服务状态</h1>
    <Button class="action" :disabled="!result" @click="refresh">
      <RefreshCw :size="16" aria-hidden="true" /> 刷新
    </Button>
  </header>
  <div class="status-grid" :aria-busy="!result">
    <section class="panel status-card">
      <h2>就绪状态</h2>
      <div class="status-value">
        <span class="status-dot" :class="{ ready, unavailable: result && !ready }" aria-hidden="true" />
        {{ ready ? '服务就绪' : result ? '服务未就绪' : '检查中…' }}
      </div>
      <p v-if="result?.readiness.status === 'rejected'" class="muted" role="alert">
        {{ describeError(result.readiness.reason) }}
      </p>
      <dl v-if="ready && Object.keys(ready.checks).length > 0" class="properties">
        <div v-for="(status, name) in ready.checks" :key="name">
          <dt>{{ name }}</dt><dd>{{ status === 'ok' ? '正常' : status }}</dd>
        </div>
      </dl>
    </section>
    <section class="panel status-card">
      <h2>构建信息</h2>
      <dl v-if="build" class="properties">
        <div><dt>版本</dt><dd>{{ build.version }}</dd></div>
        <div><dt>提交</dt><dd><code>{{ build.commit }}</code></dd></div>
        <div><dt>构建时间</dt><dd>{{ build.build_time === 'unknown' ? '未记录' : build.build_time }}</dd></div>
      </dl>
      <p v-else class="muted">{{ result ? '无法读取构建信息。' : '正在读取…' }}</p>
    </section>
  </div>
</template>
