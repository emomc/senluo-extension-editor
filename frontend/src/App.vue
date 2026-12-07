<script setup lang="ts">
import {
  ArrowDownToLine,
  ArrowLeft,
  ArrowRight,
  ChevronDown,
  ChevronRight,
  FileJson,
  FolderOpen,
  LayoutGrid,
  Plus,
  Search,
  X,
} from '@lucide/vue'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { createProject, desktopAvailable, listRecent, openRecent, pickItem } from './desktop'
import type { ProjectMetadata, RecentItem } from './desktop'

const commands = [
  { kind: 'project', icon: FileJson, label: '打开项目', shortcut: 'O' },
  { kind: 'folder', icon: FolderOpen, label: '打开文件夹', shortcut: 'F' },
  { kind: 'workspace', icon: LayoutGrid, label: '打开工作区', shortcut: 'W' },
  { kind: 'extension', icon: ArrowDownToLine, label: '选择扩展包', shortcut: 'I' },
] as const

const itemIcons = { project: FileJson, folder: FolderOpen, workspace: LayoutGrid, extension: ArrowDownToLine }
const itemLabels = { project: '项目', folder: '文件夹', workspace: '工作区', extension: '所选扩展包' }
const forgeTarget = { minecraftVersion: '1.20.1', loader: 'forge' }

const recent = ref<RecentItem[]>([])
const query = ref('')
const collapsed = ref<string[]>([])
const loading = ref(desktopAvailable)
const busy = ref(false)
const error = ref('')
const workspace = ref(false)
const activeItem = ref<RecentItem | null>(null)
const searchInput = ref<HTMLInputElement | null>(null)
const projectDialog = ref<HTMLDialogElement | null>(null)
const nameInput = ref<HTMLInputElement | null>(null)
const projectDraft = ref<ProjectMetadata>(emptyProject())
const namespaceEdited = ref(false)
const creating = ref(false)

function emptyProject(): ProjectMetadata {
  return { ...forgeTarget, name: '', modVersion: '1.0.0', namespace: '', author: '', description: '' }
}

watch(() => projectDraft.value.name, name => {
  if (namespaceEdited.value) return
  const suggestion = name.toLowerCase().match(/[a-z0-9]+/g)?.join('_') ?? ''
  projectDraft.value.namespace = /^[a-z][a-z0-9_]{1,63}$/.test(suggestion) ? suggestion : ''
})

const filtered = computed(() => {
  const term = query.value.trim().toLocaleLowerCase()
  return recent.value.filter(item => `${item.name} ${item.path}`.toLocaleLowerCase().includes(term))
})

const groups = computed(() => {
  const today = new Date()
  const yesterday = new Date(today)
  yesterday.setDate(yesterday.getDate() - 1)

  const byDate = [
    { label: '今天', date: today.toDateString(), items: [] as RecentItem[] },
    { label: '昨天', date: yesterday.toDateString(), items: [] as RecentItem[] },
    { label: '更早', date: '', items: [] as RecentItem[] },
  ]

  for (const item of filtered.value) {
    const date = new Date(item.openedAt).toDateString()
    const group = byDate.find(section => section.date === date) ?? byDate[2]
    group.items.push(item)
  }

  return byDate.filter(group => group.items.length > 0)
})

const timeFormat = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric', month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
})

function messageFor(problem: unknown) {
  return problem instanceof Error ? problem.message : String(problem)
}

async function loadRecent() {
  if (!desktopAvailable) return
  try {
    recent.value = await listRecent() ?? []
  } catch (problem) {
    error.value = `读取最近项目失败。${messageFor(problem)}`
  } finally {
    loading.value = false
  }
}

function toggleGroup(label: string) {
  collapsed.value = collapsed.value.includes(label)
    ? collapsed.value.filter(current => current !== label)
    : [...collapsed.value, label]
}

function clearSearch() {
  query.value = ''
  searchInput.value?.focus()
}

async function showNewProject() {
  if (!desktopAvailable || busy.value || creating.value) return
  creating.value = true
  namespaceEdited.value = false
  projectDraft.value = emptyProject()
  error.value = ''
  await nextTick()
  projectDialog.value?.showModal()
  nameInput.value?.focus()
}

async function perform(action: () => ReturnType<typeof pickItem>) {
  if (!desktopAvailable || busy.value) return
  busy.value = true
  error.value = ''

  try {
    const result = await action()
    if (!result?.item) return

    const item = result.item
    recent.value = [item, ...recent.value.filter(previous =>
      previous.kind !== item.kind || previous.path.toLowerCase() !== item.path.toLowerCase())].slice(0, 40)
    projectDialog.value?.close()
    error.value = result.warning ?? ''
    if (result.project) return
    activeItem.value = item
    workspace.value = true
  } catch (problem) {
    error.value = messageFor(problem)
  } finally {
    busy.value = false
  }
}

function openBlankWorkspace() {
  activeItem.value = null
  workspace.value = true
  error.value = ''
}

function returnToStart() {
  workspace.value = false
  query.value = ''
  error.value = ''
}

function shortcut(event: KeyboardEvent) {
  if (creating.value || busy.value) return
  const key = event.key.toUpperCase()

  if (!workspace.value && ((event.altKey && key === 'S') || (event.ctrlKey && key === 'K'))) {
    event.preventDefault()
    searchInput.value?.focus()
    return
  }

  if (!event.altKey || !desktopAvailable) return
  if (key === 'N') {
    event.preventDefault()
    void showNewProject()
    return
  }

  const command = commands.find(item => item.shortcut === key)
  if (command) {
    event.preventDefault()
    void perform(() => pickItem(command.kind))
  }
}

onMounted(() => {
  void loadRecent()
  window.addEventListener('keydown', shortcut)
})
onUnmounted(() => window.removeEventListener('keydown', shortcut))
</script>

<template>
  <div class="launcher">
    <main v-if="!workspace" class="start-layout">
      <section class="recent" aria-labelledby="recent-heading">
        <h1 id="recent-heading">最近项目</h1>
        <div class="search">
          <Search :size="18" aria-hidden="true" />
          <input ref="searchInput" v-model="query" type="search" aria-label="搜索最近项目" aria-keyshortcuts="Alt+S Control+K" placeholder="搜索名称或路径" />
          <button v-if="query" type="button" class="icon-button" aria-label="清空搜索" @click="clearSearch">
            <X :size="16" aria-hidden="true" />
          </button>
          <kbd v-else>Alt+S</kbd>
        </div>

        <div class="recent-list" :aria-busy="loading">
          <section v-for="group in groups" :key="group.label" class="recent-group">
            <button type="button" class="group-toggle" :aria-expanded="!collapsed.includes(group.label)" @click="toggleGroup(group.label)">
              <component :is="collapsed.includes(group.label) ? ChevronRight : ChevronDown" :size="16" aria-hidden="true" />
              {{ group.label }}
            </button>
            <ul v-if="!collapsed.includes(group.label)">
              <li v-for="item in group.items" :key="`${item.kind}:${item.path}`">
                <button type="button" class="recent-item" :disabled="busy || !desktopAvailable" @click="perform(() => openRecent(item))">
                  <component :is="itemIcons[item.kind]" class="item-icon" :size="18" :stroke-width="1.65" aria-hidden="true" />
                  <span class="item-name">
                    <strong>{{ item.name }}</strong>
                    <span :title="item.path">{{ item.path }}</span>
                  </span>
                  <time :datetime="new Date(item.openedAt).toISOString()">{{ timeFormat.format(item.openedAt) }}</time>
                </button>
              </li>
            </ul>
          </section>

          <div v-if="!groups.length" class="empty">
            <span>{{ loading ? '正在读取最近项目' : query ? '没有匹配的项目' : '还没有最近项目' }}</span>
            <button v-if="query" type="button" class="text-button" @click="clearSearch">清空搜索</button>
          </div>
        </div>
      </section>

      <aside class="actions" aria-label="项目操作">
        <button class="command command-primary" type="button" title="Alt+N" aria-keyshortcuts="Alt+N" :disabled="busy || !desktopAvailable" @click="showNewProject">
          <Plus :size="18" :stroke-width="1.75" aria-hidden="true" />
          <span>新建项目</span>
        </button>
        <button v-for="command in commands" :key="command.kind" class="command" type="button" :title="`Alt+${command.shortcut}`" :aria-keyshortcuts="`Alt+${command.shortcut}`" :disabled="busy || !desktopAvailable" @click="perform(() => pickItem(command.kind))">
          <component :is="command.icon" :size="17" :stroke-width="1.65" aria-hidden="true" />
          <span>{{ command.label }}</span>
        </button>
      </aside>
    </main>

    <main v-else class="work-area">
      <button type="button" class="back-button" @click="returnToStart"><ArrowLeft :size="17" aria-hidden="true" /> 返回启动页</button>
      <div class="work-content">
        <h1>{{ activeItem?.name ?? '空白工作区' }}</h1>
        <p v-if="activeItem"><strong>{{ itemLabels[activeItem.kind] }}</strong> <span>{{ activeItem.path }}</span></p>
        <div v-if="!activeItem" class="work-buttons">
          <button type="button" class="solid-button" :disabled="busy || !desktopAvailable" @click="showNewProject">新建项目</button>
          <button type="button" class="outline-button" :disabled="busy || !desktopAvailable" @click="perform(() => pickItem('project'))">打开项目</button>
        </div>
      </div>
    </main>

    <p v-if="error && !creating" class="notice" role="alert">{{ error }}</p>

    <footer v-if="!workspace || !desktopAvailable" class="app-footer">
      <span v-if="!desktopAvailable">请从 Windows 应用打开本地项目</span>
      <button v-if="!workspace" type="button" class="footer-action" @click="openBlankWorkspace">
        进入空白工作区 <ArrowRight :size="15" :stroke-width="1.65" aria-hidden="true" />
      </button>
    </footer>
  </div>

  <dialog ref="projectDialog" class="new-dialog" aria-labelledby="dialog-title" @close="creating = false" @cancel.prevent="!busy && projectDialog?.close()">
    <form class="new-form" @submit.prevent="perform(() => createProject(projectDraft))">
      <button type="button" class="icon-button dialog-close" aria-label="关闭" :disabled="busy" @click="projectDialog?.close()"><X :size="19" aria-hidden="true" /></button>
      <h2 id="dialog-title">新建项目</h2>
      <div class="new-field-row target-fields">
        <div class="new-field">
          <label for="minecraft-version">Minecraft 版本</label>
          <select id="minecraft-version" v-model="projectDraft.minecraftVersion" :disabled="busy">
            <option :value="forgeTarget.minecraftVersion">{{ forgeTarget.minecraftVersion }}</option>
          </select>
        </div>
        <div class="new-field">
          <label for="mod-loader">加载器</label>
          <select id="mod-loader" v-model="projectDraft.loader" :disabled="busy">
            <option :value="forgeTarget.loader">Forge</option>
          </select>
        </div>
      </div>
      <div class="new-field">
        <label for="project-name">项目名称</label>
        <input id="project-name" ref="nameInput" v-model="projectDraft.name" required :disabled="busy" />
      </div>
      <div class="new-field-row">
        <div class="new-field">
          <label for="mod-version">模组版本</label>
          <input id="mod-version" v-model="projectDraft.modVersion" required :disabled="busy" spellcheck="false" />
        </div>
        <div class="new-field">
          <label for="mod-namespace">模组命名空间（Mod ID）</label>
          <input id="mod-namespace" v-model="projectDraft.namespace" required :disabled="busy" placeholder="forest_world" aria-describedby="namespace-help" spellcheck="false" autocapitalize="none" @input="namespaceEdited = true" />
        </div>
        <p id="namespace-help" class="field-help">以小写字母开头，2–64 位，可使用小写字母、数字和下划线。</p>
      </div>
      <details class="new-options">
        <summary>作者与描述（选填）</summary>
        <div class="new-option-fields">
          <div class="new-field">
            <label for="mod-author">作者</label>
            <input id="mod-author" v-model="projectDraft.author" :disabled="busy" />
          </div>
          <div class="new-field">
            <label for="mod-description">描述</label>
            <textarea id="mod-description" v-model="projectDraft.description" rows="2" :disabled="busy"></textarea>
          </div>
        </div>
      </details>
      <p v-if="error" class="form-error" role="alert">{{ error }}</p>
      <button type="submit" class="solid-button" :disabled="busy">选择位置并创建</button>
    </form>
  </dialog>
</template>
