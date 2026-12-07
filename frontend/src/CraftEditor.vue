<script setup lang="ts">
import { BookOpen, Box, ChevronDown, ChevronRight, Download, FileUp, FolderClosed, FolderOpen, FolderPlus, Package, Pencil, Plus, Search, Trash2, X } from '@lucide/vue'
import type { Component } from 'vue'
import { computed, nextTick, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import ItemEditor from './ItemEditor.vue'
import RecipeEditor from './RecipeEditor.vue'
import { exportCatalog, getCatalog, importCatalog, saveCatalog } from './desktop'
import { copyContent, entryKey, errorText, itemKinds, newItem, newRecipe } from './catalog'
import type { Catalog, CatalogDetails, CatalogItem, ContentKind, Folder, Json, Machine, Recipe, TextureSelection } from './catalog'
import { pinyinMatcher } from './pinyinSearch'
import { recipeProduct, recipeUsesItem } from './recipeLinks'

const props = defineProps<{ namespace: string }>()
const emit = defineEmits<{ testRecipe: [recipe: Recipe]; recipeList: [recipes: Recipe[], machines: Machine[]] }>()
const detail = ref<CatalogDetails>()
watch([() => detail.value?.content.recipes, () => detail.value?.machines], ([recipes, machines]) => {
  if (recipes && machines) emit('recipeList', recipes, machines)
})
const category = ref<ContentKind>('items')
const folder = ref('*')
const query = ref('')
const collapsed = ref(new Set<string>())
const error = ref('')
const notice = ref('')
const busy = ref(false)
const drag = ref<{ key: string; kind: ContentKind }>()
const dropTarget = ref<string>()
let pointerStart: { id: number; x: number; y: number; element: HTMLElement; key: string; kind: ContentKind } | undefined
let ignoreCardClickUntil = 0

type MenuAction = { label: string; icon: Component; run: () => void; destructive?: boolean }
const contextMenu = shallowRef<{ x: number; y: number; actions: MenuAction[] }>()
const itemEdit = ref<{ value: CatalogItem; from?: string }>()
const recipeEdit = ref<{ value: Recipe; from?: string }>()
const lookup = shallowRef<{ item: CatalogItem; mode: 'sources' | 'uses' }>()
const lookupDialog = ref<HTMLDialogElement>()
const folderEdit = ref<Folder>()
const folderDialog = ref<HTMLDialogElement>()
const folderError = ref('')
const confirmation = shallowRef<{ title: string; message: string; run: () => Promise<void> }>()
const confirmDialog = ref<HTMLDialogElement>()

const title = computed(() => category.value === 'items' ? '物品管理' : '配方管理')
const folders = computed(() => detail.value?.content.folders.filter(value => value.kind === category.value) ?? [])
const names = computed(() => new Map(detail.value?.machines.map(value => [value.id, value.name])))
const relatedRecipes = computed(() => {
  const request = lookup.value
  if (!request || !detail.value) return []
  const id = entryKey(request.item)
  return detail.value.content.recipes.filter(recipe => {
    if (request.mode === 'uses') return recipeUsesItem(recipe, request.item)
    const result = recipeProduct(recipe)
    return result?.kind === 'item' && result.id === id
  })
})
const groups = computed(() => {
  const records = detail.value?.content[category.value] ?? []
  const term = query.value.trim().toLocaleLowerCase()
  const matchesPinyin = pinyinMatcher(term)
  const matching = records.filter(record => {
    const label = 'chinese' in record ? `${record.chinese} ${record.english} ${itemKinds[record.kind]}` : `${record.name} ${names.value.get(record.machine) ?? record.machine}`
    return `${entryKey(record)} ${label}`.toLocaleLowerCase().includes(term) || ('chinese' in record && matchesPinyin(record.chinese))
  })
  return [...folders.value, { id: '', name: '未分类', kind: category.value }]
    .filter(group => folder.value === '*' || group.id === folder.value)
    .map(group => ({ ...group, entries: matching.filter(entry => entry.folder === group.id) }))
    .filter(group => !term || group.entries.length > 0)
})

function selectCategory(kind: ContentKind) {
  category.value = kind
  folder.value = '*'
  query.value = ''
  error.value = ''
  notice.value = ''
}

function openEditor(kind: ContentKind, entry?: CatalogItem | Recipe) {
  const selected = folder.value === '*' || kind !== category.value ? '' : folder.value
  if (kind === 'items') {
    const value = entry && 'chinese' in entry ? copyContent(entry) : newItem(props.namespace, selected)
    itemEdit.value = { value, from: entry && entryKey(entry) }
  } else {
    const value = entry && 'machine' in entry ? copyContent(entry) : newRecipe(props.namespace, selected)
    recipeEdit.value = { value, from: entry && entryKey(entry) }
  }
}

async function commit(change: (catalog: Catalog) => void) {
  if (!detail.value || busy.value) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const next = copyContent(detail.value.content)
    change(next)
    detail.value.content = await saveCatalog(next)
  } finally {
    busy.value = false
  }
}

function replaceReference(value: Json, oldKey: string, newKey: string): Json {
  if (value === oldKey) return newKey
  if (value === `${oldKey}_platter`) return `${newKey}_platter`
  if (Array.isArray(value)) return value.map(entry => replaceReference(entry, oldKey, newKey))
  if (value !== null && typeof value === 'object') {
    return Object.fromEntries(Object.entries(value).map(([key, entry]) => [key, replaceReference(entry, oldKey, newKey)]))
  }
  return value
}

async function saveItem(item: CatalogItem) {
  const oldKey = itemEdit.value?.from
  await commit(content => {
    const index = content.items.findIndex(entry => entryKey(entry) === oldKey)
    if (index < 0) content.items.push(item)
    else content.items[index] = item
    if (oldKey && oldKey !== entryKey(item)) {
      for (const recipe of content.recipes) {
        recipe.fields = replaceReference(recipe.fields, oldKey, entryKey(item)) as Recipe['fields']
      }
    }
  })
  itemEdit.value = undefined
}

async function saveRecipe(recipe: Recipe, openTest: boolean) {
  const oldKey = recipeEdit.value?.from
  await commit(content => {
    const index = content.recipes.findIndex(entry => entryKey(entry) === oldKey)
    if (index < 0) content.recipes.push(recipe)
    else content.recipes[index] = recipe
  })
  recipeEdit.value = undefined
  if (openTest) {
    const saved = detail.value?.content.recipes.find(entry => entryKey(entry) === entryKey(recipe))
    if (saved) emit('testRecipe', saved)
  }
}

function preview(texture: TextureSelection) {
  if (detail.value) detail.value.previews[texture.id] = texture.preview
}

function thumbnail(entry: CatalogItem | Recipe): string | undefined {
  if (!detail.value) return ''
  if ('chinese' in entry) return detail.value.previews[entry.texture ?? ''] || detail.value.icons[entry.kind]
  const result = recipeProduct(entry)
  const item = result?.kind === 'item' ? detail.value.content.items.find(candidate => entryKey(candidate) === result.id) : undefined
  return item ? thumbnail(item) : undefined
}

async function editFolder(existing?: Folder) {
  folderError.value = ''
  folderEdit.value = existing ? { ...existing } : {
    id: `folder_${Array.from(crypto.getRandomValues(new Uint32Array(2)), number => number.toString(16)).join('')}`,
    kind: category.value, name: '',
  }
  await nextTick()
  folderDialog.value?.showModal()
}

async function saveFolder() {
  const current = folderEdit.value
  if (!current) return
  try {
    await commit(content => {
      const index = content.folders.findIndex(entry => entry.id === current.id)
      if (index < 0) content.folders.push(current)
      else content.folders[index] = current
    })
    folderDialog.value?.close()
  } catch (problem) {
    folderError.value = errorText(problem)
  }
}

async function confirm(title: string, message: string, run: () => Promise<void>) {
  confirmation.value = { title, message, run }
  await nextTick()
  confirmDialog.value?.showModal()
}

async function commitConfirmation() {
  const action = confirmation.value
  confirmDialog.value?.close()
  try { await action?.run() }
  catch (problem) { error.value = errorText(problem) }
}

function removeFolder(old: Folder) {
  void confirm('删除文件夹', `「${old.name}」中的卡片会移到「未分类」。`, async () => {
    await commit(content => {
      content.folders = content.folders.filter(entry => entry.id !== old.id)
      for (const entry of content[old.kind]) if (entry.folder === old.id) entry.folder = ''
    })
    if (folder.value === old.id) folder.value = '*'
  })
}

function removeEntry(entry: CatalogItem | Recipe) {
  const key = entryKey(entry)
  const isItem = 'chinese' in entry
  if (isItem) {
    const reference = detail.value?.content.recipes.find(recipe => {
      const fields = JSON.stringify(recipe.fields)
      return fields.includes(JSON.stringify(key)) || fields.includes(JSON.stringify(`${key}_platter`))
    })
    if (reference) { error.value = `「${reference.name}」仍在使用此物品，请先修改对应的配方。`; return }
  }
  void confirm(isItem ? '删除物品' : '删除配方', `移除「${isItem ? entry.chinese : entry.name}」？`, () => commit(content => {
    if (isItem) content.items = content.items.filter(value => entryKey(value) !== key)
    else content.recipes = content.recipes.filter(value => entryKey(value) !== key)
  }))
}

function beginDrag(event: PointerEvent, entry: CatalogItem | Recipe) {
  if (event.button !== 0 || busy.value) return
  pointerStart = { id: event.pointerId, x: event.clientX, y: event.clientY,
    element: event.currentTarget as HTMLElement, key: entryKey(entry), kind: category.value }
}

function folderAt(event: PointerEvent) {
  return document.elementFromPoint(event.clientX, event.clientY)?.closest<HTMLElement>('[data-drop-folder]')?.dataset.dropFolder
}

function moveDrag(event: PointerEvent) {
  if (!pointerStart || pointerStart.id !== event.pointerId) return
  if (!drag.value) {
    if (Math.hypot(event.clientX - pointerStart.x, event.clientY - pointerStart.y) < 6) return
    pointerStart.element.setPointerCapture(event.pointerId)
    drag.value = { key: pointerStart.key, kind: pointerStart.kind }
  }
  dropTarget.value = folderAt(event)
}

function cancelDrag() {
  pointerStart = undefined
  drag.value = undefined
  dropTarget.value = undefined
}

async function finishDrag(event: PointerEvent) {
  if (!pointerStart || pointerStart.id !== event.pointerId) return
  const current = drag.value
  const target = folderAt(event)
  cancelDrag()
  if (!current || current.kind !== category.value) return
  ignoreCardClickUntil = performance.now() + 200
  const entry = detail.value?.content[current.kind].find(entry => entryKey(entry) === current.key)
  if (target === undefined || !entry || target === entry.folder) return
  try {
    await commit(content => {
      const entry = content[current.kind].find(entry => entryKey(entry) === current.key)
      if (entry) entry.folder = target
    })
  } catch (problem) { error.value = errorText(problem) }
}

function selectCard(event: MouseEvent, entry: CatalogItem | Recipe) {
  if (event.detail !== 0 && performance.now() < ignoreCardClickUntil) return
  openEditor(category.value, entry)
}

function toggleFolder(id: string) {
  const next = new Set(collapsed.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  collapsed.value = next
}

function menuAt(event: MouseEvent, actions: MenuAction[]) {
  if (!detail.value || busy.value) return
  event.preventDefault()
  event.stopPropagation()
  const button = event.type === 'click' ? (event.currentTarget as HTMLElement).getBoundingClientRect() : undefined
  contextMenu.value = {
    x: Math.max(8, Math.min(button?.left ?? event.clientX, window.innerWidth - 204)),
    y: Math.max(8, Math.min(button?.bottom ?? event.clientY, window.innerHeight - actions.length * 34 - 16)), actions,
  }
  void nextTick(() => document.querySelector<HTMLButtonElement>('.content-menu button')?.focus())
}

function newMenu(event: MouseEvent) {
  menuAt(event, [
    { label: '新建物品', icon: Box, run: () => openEditor('items') },
    { label: '新建配方', icon: BookOpen, run: () => openEditor('recipes') },
    { label: '新建文件夹', icon: FolderPlus, run: () => void editFolder() },
    { label: '导入模板或配方', icon: FileUp, run: () => void importFile('file') },
    { label: '导入田园示例', icon: Package, run: () => void importFile('example') },
  ])
}

function fileMenu(event: MouseEvent) {
  menuAt(event, [
    { label: '导出 Markdown', icon: Download, run: () => void exportFile('md') },
    { label: '导出 HTML', icon: Download, run: () => void exportFile('html') },
    { label: '导出模板 JSON', icon: Download, run: () => void exportFile('json') },
  ])
}

async function showRecipeLookup(item: CatalogItem, mode: 'sources' | 'uses') {
  lookup.value = { item, mode }
  await nextTick()
  lookupDialog.value?.showModal()
}

function openRelatedRecipe(recipe: Recipe) {
  lookupDialog.value?.close()
  lookup.value = undefined
  selectCategory('recipes')
  openEditor('recipes', recipe)
}

function cardMenu(event: MouseEvent, entry: CatalogItem | Recipe) {
  menuAt(event, [
    { label: '编辑', icon: Pencil, run: () => openEditor(category.value, entry) },
    ...('chinese' in entry ? [
      { label: '怎么获得', icon: BookOpen, run: () => void showRecipeLookup(entry, 'sources') },
      { label: '能做什么', icon: Package, run: () => void showRecipeLookup(entry, 'uses') },
    ] : []),
    { label: '删除', icon: Trash2, run: () => removeEntry(entry), destructive: true },
  ])
}

function folderMenu(event: MouseEvent, selected: Folder) {
  menuAt(event, [
    { label: '重命名文件夹', icon: Pencil, run: () => void editFolder(selected) },
    { label: '删除文件夹', icon: Trash2, run: () => removeFolder(selected), destructive: true },
  ])
}

function runMenu(action: MenuAction) { contextMenu.value = undefined; action.run() }

async function importFile(mode: 'example' | 'file') {
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const next = await importCatalog(mode)
    if (next) {
      detail.value = next
      folder.value = '*'
      query.value = ''
      notice.value = '导入完成'
    }
  } catch (problem) { error.value = errorText(problem) }
  finally { busy.value = false }
}

async function exportFile(format: 'md' | 'html' | 'json') {
  error.value = ''
  notice.value = ''
  busy.value = true
  try {
    const path = await exportCatalog(format)
    if (path) notice.value = `已导出到 ${path}`
  } catch (problem) { error.value = errorText(problem) }
  finally { busy.value = false }
}

function closeOutside(event: PointerEvent) {
  if (event.target instanceof Element && !event.target.closest('.content-menu')) contextMenu.value = undefined
}

onMounted(async () => {
  window.addEventListener('pointerdown', closeOutside)
  window.addEventListener('pointermove', moveDrag)
  window.addEventListener('pointerup', finishDrag)
  window.addEventListener('pointercancel', cancelDrag)
  try { detail.value = await getCatalog() }
  catch (problem) { error.value = errorText(problem) }
})
onUnmounted(() => {
  window.removeEventListener('pointerdown', closeOutside)
  window.removeEventListener('pointermove', moveDrag)
  window.removeEventListener('pointerup', finishDrag)
  window.removeEventListener('pointercancel', cancelDrag)
})
</script>

<template>
  <div class="craft-editor" @keydown.esc="contextMenu = undefined">
    <header class="craft-toolbar">
      <div class="craft-controls">
        <nav aria-label="制作分类" class="craft-navigation">
          <button type="button" :aria-current="category === 'items' ? 'page' : undefined" @click="selectCategory('items')"><Box :size="17" aria-hidden="true" /> 物品管理</button>
          <button type="button" :aria-current="category === 'recipes' ? 'page' : undefined" @click="selectCategory('recipes')"><BookOpen :size="17" aria-hidden="true" /> 配方管理</button>
        </nav>
        <div class="craft-actions">
          <label class="content-search"><Search :size="16" /><input v-model="query" type="search" :aria-label="`搜索${title.slice(0, 2)}`" :placeholder="category === 'items' ? '名称、拼音或 ID' : '搜索名称或 ID'" /></label>
          <button type="button" class="outline-button content-button" :disabled="busy || !detail" @click="fileMenu"><Download :size="15" /> 导出</button>
          <button type="button" class="solid-button content-button" :disabled="busy || !detail" @click="newMenu"><Plus :size="16" /> 新建 <ChevronDown :size="13" /></button>
        </div>
      </div>
      <div class="folder-bar">
        <span>文件夹</span>
        <nav class="folder-navigation" aria-label="按文件夹筛选">
          <button type="button" :aria-current="folder === '*' ? 'page' : undefined" @click="folder = '*'"><FolderOpen :size="15" aria-hidden="true" /> 全部</button>
          <button v-for="entry in folders" :key="entry.id" type="button" :title="entry.name"
            :aria-current="folder === entry.id ? 'page' : undefined" :data-drop-folder="entry.id"
            :class="{ 'drop-target': dropTarget === entry.id }" @click="folder = entry.id" @contextmenu="folderMenu($event, entry)">
            <FolderClosed :size="15" aria-hidden="true" /> <span>{{ entry.name }}</span>
          </button>
          <button type="button" :aria-current="folder === '' ? 'page' : undefined" data-drop-folder=""
            :class="{ 'drop-target': dropTarget === '' }" @click="folder = ''"><FolderClosed :size="15" aria-hidden="true" /> 未分类</button>
        </nav>
        <button class="icon-button" type="button" title="新建文件夹" aria-label="新建文件夹" :disabled="busy || !detail" @click="editFolder()"><FolderPlus :size="16" aria-hidden="true" /></button>
      </div>
    </header>

    <main class="craft-main" :aria-label="title" @contextmenu="newMenu">
      <p v-if="error" class="content-error" role="alert">{{ error }}</p>
      <p v-if="notice" class="content-notice" role="status">{{ notice }}</p>
      <div v-if="detail && !detail.content[category].length && !query" class="craft-empty">
        <component :is="category === 'items' ? Box : BookOpen" :size="24" :stroke-width="1.5" />
        <p>{{ category === 'items' ? '项目还没有物品' : '项目还没有配方' }}</p>
        <span>右键空白处或点击「新建」</span>
      </div>
      <p v-else-if="detail && !groups.length" class="content-notice">没有匹配的卡片</p>
      <div v-else-if="detail" class="craft-groups">
        <section v-for="group in groups" :key="group.id" class="content-group" :data-drop-folder="group.id" :class="{ 'drop-target': dropTarget === group.id }">
          <button class="group-header" type="button" :aria-expanded="!collapsed.has(group.id)" @click="toggleFolder(group.id)" @contextmenu="group.id && folderMenu($event, group)">
            <component :is="collapsed.has(group.id) ? ChevronRight : ChevronDown" :size="15" /><FolderClosed :size="16" /> {{ group.name }} <span>{{ group.entries.length }}</span>
          </button>
          <div v-if="!collapsed.has(group.id)" class="content-grid">
            <button v-for="entry in group.entries" :key="entryKey(entry)" type="button" class="content-card" :class="{ 'card-dragging': drag?.key === entryKey(entry) }" @click="selectCard($event, entry)" @contextmenu="cardMenu($event, entry)" @pointerdown="beginDrag($event, entry)">
              <span class="item-sprite"><img v-if="thumbnail(entry)" :src="thumbnail(entry)" alt="" draggable="false" /><BookOpen v-else :size="17" :stroke-width="1.6" /></span>
              <span class="card-label"><strong>{{ 'chinese' in entry ? entry.chinese : entry.name }}</strong><small :title="entryKey(entry)">{{ entryKey(entry) }}</small></span>
              <span class="card-kind">{{ 'chinese' in entry ? itemKinds[entry.kind] : names.get(entry.machine) ?? entry.machine }}</span>
            </button>
            <p v-if="!group.entries.length" class="folder-empty">此文件夹为空</p>
          </div>
        </section>
      </div>
      <p v-else-if="!error" class="content-notice" role="status">正在读取项目内容</p>
    </main>

    <div v-if="contextMenu" class="content-menu" :style="{ top: `${contextMenu.y}px`, left: `${contextMenu.x}px` }" aria-label="操作菜单">
      <button v-for="action in contextMenu.actions" :key="action.label" type="button" :class="{ 'danger-text': action.destructive }" @click="runMenu(action)"><component :is="action.icon" :size="16" /> {{ action.label }}</button>
    </div>

    <ItemEditor v-if="itemEdit && detail" :initial="itemEdit.value" :editing="Boolean(itemEdit.from)" :folders="detail.content.folders.filter(entry => entry.kind === 'items')" :previews="detail.previews" :icons="detail.icons" :save="saveItem" @preview="preview" @close="itemEdit = undefined" />
    <RecipeEditor v-if="recipeEdit && detail" :initial="recipeEdit.value" :editing="Boolean(recipeEdit.from)" :folders="detail.content.folders.filter(entry => entry.kind === 'recipes')" :machines="detail.machines" :items="detail.content.items" :previews="detail.previews" :icons="detail.icons" :save="saveRecipe" @close="recipeEdit = undefined" />
    <dialog v-if="lookup" ref="lookupDialog" class="content-dialog recipe-lookup-dialog" aria-labelledby="recipe-lookup-heading" @close="lookup = undefined">
      <form method="dialog">
        <header><h2 id="recipe-lookup-heading">{{ lookup.item.chinese }} · {{ lookup.mode === 'sources' ? '怎么获得' : '能做什么' }}</h2>
          <button type="submit" class="icon-button" aria-label="关闭"><X :size="19" /></button>
        </header>
        <div class="content-dialog-body">
          <p v-if="!relatedRecipes.length">{{ lookup.mode === 'sources' ? '当前项目暂无产出此物品的配方' : '当前项目暂无使用此物品的配方' }}</p>
          <ul v-else class="recipe-lookup-list">
            <li v-for="recipe in relatedRecipes" :key="entryKey(recipe)">
              <button type="button" @click="openRelatedRecipe(recipe)"><BookOpen :size="16" /><span><strong>{{ recipe.name }}</strong><small>{{ entryKey(recipe) }}</small></span><small>{{ names.get(recipe.machine) || recipe.machine }}</small><ChevronRight :size="15" /></button>
            </li>
          </ul>
        </div>
      </form>
    </dialog>

    <dialog ref="folderDialog" class="content-dialog small-dialog" aria-labelledby="folder-heading" @close="folderEdit = undefined" @cancel.prevent="!busy && folderDialog?.close()">
      <form v-if="folderEdit" @submit.prevent="saveFolder">
        <header><h2 id="folder-heading">{{ folders.some(value => value.id === folderEdit?.id) ? '重命名文件夹' : '新建文件夹' }}</h2><button type="button" class="icon-button" aria-label="关闭" :disabled="busy" @click="folderDialog?.close()"><X :size="17" /></button></header>
        <div class="content-dialog-body"><label class="editor-field">文件夹名称<input v-model="folderEdit.name" required autofocus /></label><p v-if="folderError" class="content-error" role="alert">{{ folderError }}</p></div>
        <footer><button type="button" class="outline-button" :disabled="busy" @click="folderDialog?.close()">取消</button><button class="solid-button" type="submit" :disabled="busy">保存</button></footer>
      </form>
    </dialog>

    <dialog ref="confirmDialog" class="content-dialog small-dialog" aria-labelledby="confirm-heading" @close="confirmation = undefined">
      <form v-if="confirmation" @submit.prevent="commitConfirmation">
        <header><h2 id="confirm-heading">{{ confirmation.title }}</h2></header>
        <div class="content-dialog-body"><p>{{ confirmation.message }}</p></div>
        <footer><button type="button" class="outline-button" autofocus @click="confirmDialog?.close()">取消</button><button class="solid-button danger-button" type="submit">删除</button></footer>
      </form>
    </dialog>
  </div>
</template>
