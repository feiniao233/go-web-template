<script setup lang="ts">
import { Button } from '@ui-sdk/vue/button'
import { Field, FieldLabel } from '@ui-sdk/vue/field'
import { Input } from '@ui-sdk/vue/input'
import { Textarea } from '@ui-sdk/vue/textarea'
import { FileText, Plus, Trash2, X } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { deleteNote, describeError, notes, saveNote } from './api'
import type { Note, NoteDraft, NotePage } from './api'

const props = defineProps<{ prefix: string }>()

const pageSize = 10
const dateFormat = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' })

type Action = { kind: 'create' } | { kind: 'edit' | 'delete'; note: Note }

const page = ref(1)
const data = ref<NotePage>()
const error = ref('')
const revision = ref(0)
const notice = ref('')
const loading = ref(true)

const action = ref<Action>()
const dialog = ref<HTMLDialogElement>()
const busy = ref(false)
const formError = ref('')

const lastPage = computed(() => Math.max(1, Math.ceil((data.value?.total ?? 0) / pageSize)))
const removing = computed(() => action.value?.kind === 'delete')
const dialogTitle = computed(() => removing.value ? '删除笔记' : action.value?.kind === 'edit' ? '编辑笔记' : '新建笔记')
const editing = computed(() => action.value?.kind === 'edit' ? action.value.note : undefined)

watch([() => props.prefix, page, revision], async ([prefix, requestedPage], _, onCleanup) => {
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    const result = await notes(prefix, requestedPage, pageSize, controller.signal)
    if (controller.signal.aborted) return
    const end = Math.max(1, Math.ceil(result.total / pageSize))
    if (requestedPage > end) {
      page.value = end
      return
    }
    data.value = result
    loading.value = false
  } catch (failure) {
    if (controller.signal.aborted) return
    error.value = describeError(failure)
    loading.value = false
  }
}, { immediate: true })

watch(action, (next) => {
  if (next) dialog.value?.showModal()
}, { flush: 'post' })

function load(pageToLoad = page.value) {
  error.value = ''
  loading.value = true
  page.value = pageToLoad
  revision.value++
}

function open(next: Action) {
  notice.value = ''
  formError.value = ''
  busy.value = false
  action.value = next
}

function close() {
  dialog.value?.close()
}

function readDraft(form: HTMLFormElement): NoteDraft {
  const fields = new FormData(form)
  return {
    title: String(fields.get('title') ?? '').trim(),
    content: String(fields.get('content') ?? ''),
  }
}

async function submit(event: SubmitEvent) {
  const current = action.value
  if (!current || busy.value || !(event.currentTarget instanceof HTMLFormElement)) return

  const draft = readDraft(event.currentTarget)
  if (current.kind !== 'delete') {
    if (!draft.title || Array.from(draft.title).length > 200) {
      formError.value = '标题需要包含 1 至 200 个字符。'
      return
    }
    if (new TextEncoder().encode(draft.content).length > 10_000) {
      formError.value = '内容超过 10 KB，请缩短后再保存。'
      return
    }
  }

  busy.value = true
  formError.value = ''
  try {
    if (current.kind === 'delete') {
      await deleteNote(props.prefix, current.note.id)
      notice.value = '已删除笔记。'
      load()
    } else {
      await saveNote(props.prefix, draft, current.kind === 'edit' ? current.note.id : undefined)
      notice.value = current.kind === 'edit' ? '已保存修改。' : '已新建笔记。'
      load(current.kind === 'create' ? Math.ceil(((data.value?.total ?? 0) + 1) / pageSize) : page.value)
    }
    close()
  } catch (failure) {
    formError.value = describeError(failure)
    busy.value = false
  }
}
</script>

<template>
  <header class="page-heading">
    <div>
      <h1>笔记</h1>
      <p v-if="data" class="page-meta">共 {{ data.total }} 条笔记</p>
    </div>
    <Button class="action primary" @click="open({ kind: 'create' })">
      <Plus :size="18" aria-hidden="true" /> 新建笔记
    </Button>
  </header>

  <p role="status" class="save-status">{{ notice }}</p>
  <div class="panel" :aria-busy="loading">
    <div v-if="error" class="page-state">
      <p role="alert">{{ error }}</p>
      <Button class="action" @click="load()">重新加载</Button>
    </div>
    <template v-else-if="data && data.data.length > 0">
      <table>
        <caption class="visually-hidden">笔记列表</caption>
        <thead>
          <tr><th scope="col">笔记</th><th scope="col">更新时间</th><th scope="col">操作</th></tr>
        </thead>
        <tbody>
          <tr v-for="note in data.data" :key="note.id">
            <th scope="row">
              <div class="note-record">
                <span class="file-icon"><FileText :size="18" aria-hidden="true" /></span>
                <div class="note-preview">
                  <Button class="note-title" @click="open({ kind: 'edit', note })">{{ note.title }}</Button>
                  <p v-if="note.content" class="excerpt">{{ note.content }}</p>
                </div>
              </div>
            </th>
            <td><time :datetime="note.updated_at">{{ dateFormat.format(new Date(note.updated_at)) }}</time></td>
            <td>
              <Button class="icon-action delete" :aria-label="'删除 ' + note.title" @click="open({ kind: 'delete', note })">
                <Trash2 :size="16" aria-hidden="true" />
              </Button>
            </td>
          </tr>
        </tbody>
      </table>
      <nav class="pagination" aria-label="笔记分页">
        <span>第 {{ data.page }} / {{ lastPage }} 页</span>
        <div class="button-row">
          <Button class="action small" :disabled="loading || page <= 1" @click="load(page - 1)">上一页</Button>
          <Button class="action small" :disabled="loading || page >= lastPage" @click="load(page + 1)">下一页</Button>
        </div>
      </nav>
    </template>
    <div v-else class="page-state">
      <span class="empty-icon"><FileText :size="27" aria-hidden="true" /></span>
      <h2>{{ loading ? '正在载入笔记…' : '还没有笔记' }}</h2>
      <Button v-if="!loading" class="action" @click="open({ kind: 'create' })">添加第一条笔记</Button>
    </div>
  </div>

  <dialog
    v-if="action"
    ref="dialog"
    class="dialog"
    :class="removing ? 'confirm-dialog' : 'editor-dialog'"
    aria-labelledby="dialog-heading"
    :aria-describedby="removing ? 'delete-description' : undefined"
    @close="action = undefined"
    @cancel="busy && $event.preventDefault()"
  >
    <form @submit.prevent="submit">
      <div class="dialog-heading">
        <h1 id="dialog-heading">{{ dialogTitle }}</h1>
        <Button v-if="!removing" class="icon-action" aria-label="关闭" :disabled="busy" @click="close">
          <X :size="20" aria-hidden="true" />
        </Button>
      </div>
      <p v-if="action.kind === 'delete'" id="delete-description" class="muted">「{{ action.note.title }}」将被永久删除。</p>
      <div v-else class="editor-fields">
        <Field name="title" class="field">
          <FieldLabel>标题</FieldLabel>
          <Input required autofocus autocomplete="off" :default-value="editing?.title" />
        </Field>
        <Field name="content" class="field">
          <FieldLabel>内容</FieldLabel>
          <Textarea :rows="8" :default-value="editing?.content" />
        </Field>
      </div>
      <p v-if="formError" class="form-error" role="alert">{{ formError }}</p>
      <footer class="dialog-actions">
        <Button class="action" :autofocus="removing" :disabled="busy" @click="close">取消</Button>
        <Button class="action" :class="removing ? 'destructive' : 'primary'" type="submit" :disabled="busy">
          {{ busy ? (removing ? '删除中…' : '保存中…') : (removing ? '确认删除' : '保存笔记') }}
        </Button>
      </footer>
    </form>
  </dialog>
</template>
