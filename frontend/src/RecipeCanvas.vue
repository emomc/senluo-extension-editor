<script setup lang="ts">
import { ArrowRight, Boxes, Droplet, Search, Tag, X } from '@lucide/vue'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import RecipeCell from './RecipeCell.vue'
import { entryKey, errorText } from './catalog'
import type { CatalogItem, ItemKind, Json, Machine, PaletteEntry, Recipe, RecipeIssue } from './catalog'
import { getRecipePalette, getRecipePaletteIcons } from './desktop'
import { pinyinMatcher } from './pinyinSearch'
import { acceptsResource, assignRecipeSlot, jsonObject, slotResource, visualSlots } from './recipeVisual'
import type { RecipeSlot } from './recipeVisual'

const props = defineProps<{
  machine: Machine
  modelValue: Recipe['fields']
  items: CatalogItem[]
  previews: Record<string, string>
  icons: Record<ItemKind, string>
  issues: RecipeIssue[]
}>()
const emit = defineEmits<{ 'update:modelValue': [fields: Recipe['fields']] }>()
const resourceKinds = [
  { id: 'item', label: '物品' }, { id: 'tag', label: '标签' }, { id: 'fluid', label: '流体' },
] as const
const sourceLabels: Record<string, string> = {
  minecraft: '原版', forge: 'Forge 标签', kaleidoscope_cookery: '森罗厨房', kaleidoscope_tavern: '森罗酒馆', project: '当前项目',
}
const iconBatchLimit = 96

const surface = ref<HTMLElement>()
const paletteGrid = ref<HTMLElement>()
const nativeEntries = ref<PaletteEntry[]>([])
const loading = ref(true)
const loadError = ref('')
const actionError = ref('')
const countError = ref('')
const icons = ref<Record<string, string>>({})
const query = ref('')
const source = ref('')
const kind = ref<PaletteEntry['kind']>('item')
const pickedId = ref('')
const hoverId = ref('')
const floating = ref<{ entry: PaletteEntry; x: number; y: number }>()
const requestedIcons = new Set<string>()
let press: { entry: PaletteEntry; element: HTMLElement; id: number; x: number; y: number } | undefined
let suppressDragClick = false

const projectEntries = computed<PaletteEntry[]>(() => props.items.map(item => ({
  id: entryKey(item), name: item.chinese, english: item.english, source: 'project', kind: 'item',
})))
const projectIcons = computed(() => new Map(props.items.map(item => [
  entryKey(item), props.previews[item.texture ?? ''] || props.icons[item.kind],
])))
const library = computed(() => [...projectEntries.value, ...nativeEntries.value])
const byID = computed(() => new Map(library.value.map(entry => [`${entry.kind}:${entry.id}`, entry])))
const selectedKind = computed(() => query.value.trim().startsWith('#') ? 'tag' : kind.value)
const sourceOptions = computed(() => Array.from(new Set(library.value.filter(entry => entry.kind === selectedKind.value).map(entry => entry.source))))
const filtered = computed(() => {
  const words = query.value.toLocaleLowerCase().trim().split(/\s+/).filter(Boolean)
  const matchesPinyin = pinyinMatcher(query.value)
  return library.value.filter(entry => entry.kind === selectedKind.value && (!source.value || entry.source === source.value) &&
    (words.every(word => `${entry.name} ${entry.english ?? ''} ${entry.id}`.toLocaleLowerCase().includes(word)) || matchesPinyin(entry.name)))
})
const layout = computed(() => visualSlots(props.machine, props.modelValue))
const allSlots = computed(() => [...layout.value.inputs, ...layout.value.accessories, ...(layout.value.output ? [layout.value.output] : [])])
const selected = computed(() => allSlots.value.find(slot => slot.id === pickedId.value) ?? allSlots.value[0])
const countField = computed(() => props.machine.fields.find(field => field.key === 'count'))
const countIssue = computed(() => props.issues.find(issue => issue.part === 'count'))
const outputCount = computed(() => {
  const result = layout.value.output?.value
  return Number(jsonObject(result)?.count ?? props.modelValue.count ?? countField.value?.default ?? 1)
})
const parameters = computed(() => layout.value.supplementary.filter(field => field.key !== countField.value?.key))
const slotIssues = computed(() => new Map(allSlots.value.map(slot => [slot.id, props.issues.filter(issue => {
  if (issue.part === 'count') return false
  if (issue.field !== slot.field && !(slot.storage === 'shape' && issue.field === 'key')) return false
  if (issue.symbol !== undefined) return slot.symbol === issue.symbol
  if (issue.index !== undefined) return slot.index === issue.index
  return slot.index === undefined || slot.index === 0
})])))
const inputIssues = computed(() => [...new Set(layout.value.inputs.flatMap(slot => slotIssues.value.get(slot.id) ?? []))])
const outputIssues = computed(() => slotIssues.value.get(layout.value.output?.id ?? '') ?? [])
const manualID = computed(() => {
  const id = query.value.trim()
  const tag = id.startsWith('#')
  if (!selected.value || !/^#?[a-z0-9_]+:[a-z0-9_./-]+$/.test(id)) return ''
  const resourceKind = tag ? 'tag' : kind.value === 'fluid' ? 'fluid' : 'item'
  return acceptsResource(selected.value, resourceKind) && !byID.value.has(`${resourceKind}:${id}`) ? id : ''
})

const workstationIcons: Record<string, string> = {
  'minecraft:crafting_shaped': 'minecraft:crafting_table',
  'minecraft:crafting_shapeless': 'minecraft:crafting_table',
  'minecraft:smelting': 'minecraft:furnace',
  'minecraft:blasting': 'minecraft:blast_furnace',
  'minecraft:smoking': 'minecraft:smoker',
  'minecraft:campfire_cooking': 'minecraft:campfire',
  'minecraft:stonecutting': 'minecraft:stonecutter',
  'minecraft:smithing_transform': 'minecraft:smithing_table',
  'senluo:brewing': 'minecraft:brewing_stand',
  'senluo:shawarma': 'kaleidoscope_cookery:shawarma_spit',
  'kaleidoscope_cookery:flex_pot': 'kaleidoscope_cookery:pot',
  'kaleidoscope_cookery:flex_stockpot': 'kaleidoscope_cookery:stockpot',
  'kaleidoscope_cookery:rice_bowl': 'minecraft:crafting_table',
}
const device = computed(() => workstationIcons[props.machine.id] ?? props.machine.id)

function iconFor(id: string, kind: PaletteEntry['kind'] = 'item') {
  if (kind === 'fluid' && byID.value.has(`item:${id}`)) return undefined
  return projectIcons.value.get(id) || icons.value[id]
}

function slotIcon(slot: RecipeSlot) { return iconFor(slotResource(slot.value), slot.accepts === 'fluid' ? 'fluid' : 'item') }
function slotName(slot: RecipeSlot) {
  const id = slotResource(slot.value)
  const kind = slot.accepts === 'fluid' ? 'fluid' : id.startsWith('#') ? 'tag' : 'item'
  return byID.value.get(`${kind}:${id}`)?.name
}
function nameForSource(id: string) { return sourceLabels[id] ?? id }
function slotIssue(slot: RecipeSlot) {
  const issues = slotIssues.value.get(slot.id)
  return issues?.find(issue => issue.level === 'error') ?? issues?.[0]
}
function parameterIssue(field: string) { return props.issues.find(issue => issue.field === field) }

async function loadPalette() {
  loading.value = true
  loadError.value = ''
  try { nativeEntries.value = await getRecipePalette() ?? [] }
  catch (error) { loadError.value = errorText(error) }
  finally { loading.value = false }
}

async function requestIcons(values: string[]) {
  const ids = [...new Set(values)].filter(id => id && !id.startsWith('#') && !projectIcons.value.has(id) && !requestedIcons.has(id))
  ids.forEach(id => requestedIcons.add(id))
  for (let start = 0; start < ids.length; start += iconBatchLimit) {
    const batch = ids.slice(start, start + iconBatchLimit)
    try { Object.assign(icons.value, await getRecipePaletteIcons(batch)) }
    catch { batch.forEach(id => requestedIcons.delete(id)) }
  }
}

watch([query, source, kind], () => {
  if (paletteGrid.value) paletteGrid.value.scrollTop = 0
  actionError.value = ''
}, { flush: 'post' })
watch(sourceOptions, choices => { if (source.value && !choices.includes(source.value)) source.value = '' })
watch(() => [device.value, ...allSlots.value.map(slot => slotResource(slot.value))], requestIcons, { immediate: true })
watch([paletteGrid, filtered], ([grid], _, onCleanup) => {
  if (!grid || selectedKind.value === 'tag') return
  const observer = new IntersectionObserver(entries => {
    const ids = entries.filter(entry => entry.isIntersecting)
      .map(entry => (entry.target as HTMLElement).dataset.resourceId ?? '')
    void requestIcons(ids)
  }, { root: grid, rootMargin: '70px 0px' })
  grid.querySelectorAll('[data-resource-id]').forEach(tile => observer.observe(tile))
  onCleanup(() => observer.disconnect())
}, { flush: 'post' })

function activateSlot(slot: RecipeSlot) {
  pickedId.value = slot.id
  actionError.value = ''
  if (slot.accepts === 'fluid') {
    kind.value = 'fluid'
    if (query.value.startsWith('#')) query.value = ''
  } else if (kind.value === 'fluid' || (slot.accepts === 'item' && selectedKind.value === 'tag')) {
    kind.value = 'item'
    if (query.value.startsWith('#')) query.value = ''
  }
}

function changeKind(value: PaletteEntry['kind']) {
  kind.value = value
  if (value !== 'tag' && query.value.startsWith('#')) query.value = ''
}

function place(entry: PaletteEntry, slot?: RecipeSlot) {
  if (!slot) return
  if (!acceptsResource(slot, entry.kind)) {
    actionError.value = `「${slot.label}」需要${slot.accepts === 'fluid' ? '流体或汤底' : slot.accepts === 'item' ? '具体物品' : '物品或标签'}`
    return
  }
  emit('update:modelValue', assignRecipeSlot(props.modelValue, slot, entry.id))
  actionError.value = ''
  const group = layout.value.inputs
  const after = group.findIndex(value => value.id === slot.id)
  const next = after >= 0 && (slot.storage === 'shape' || slot.storage === 'list') ? group.slice(after + 1).find(value => !value.value) : undefined
  pickedId.value = next?.id ?? slot.id
}

function clear(slot: RecipeSlot) {
  emit('update:modelValue', assignRecipeSlot(props.modelValue, slot))
  activateSlot(slot)
}

function placeManual() {
  const id = manualID.value
  if (id) place({ id, name: id, source: '', kind: id.startsWith('#') ? 'tag' : kind.value === 'fluid' ? 'fluid' : 'item' }, selected.value)
}

function acceptSearchMatch(event: KeyboardEvent) {
  if (event.isComposing) return
  event.preventDefault()
  if (!query.value.trim()) return
  const term = query.value.trim().toLocaleLowerCase()
  const entry = filtered.value.find(value => value.id === term) ?? (filtered.value.length === 1 ? filtered.value[0] : undefined)
  if (entry) place(entry, selected.value)
  else placeManual()
}

function setOutputCount(event: Event) {
  const count = (event.target as HTMLInputElement).valueAsNumber
  countError.value = Number.isInteger(count) && count >= 1 && count <= 64 ? '' : '产出数量须为 1–64 的整数'
  if (!Number.isFinite(count)) return
  if (layout.value.output?.storage === 'stack') {
    emit('update:modelValue', { ...props.modelValue, result: { ...jsonObject(props.modelValue.result), count } })
  } else setParameter('count', count)
}

watch(() => slotResource(layout.value.output?.value), () => { countError.value = '' })

function setParameter(key: string, value: Json | undefined) {
  const fields = { ...props.modelValue }
  if (value === undefined || value === '') delete fields[key]
  else fields[key] = value
  emit('update:modelValue', fields)
}

function numericParameter(key: string, event: Event) {
  const number = (event.target as HTMLInputElement).valueAsNumber
  setParameter(key, Number.isNaN(number) ? undefined : number)
}

function startDrag(event: PointerEvent, entry: PaletteEntry) {
  if (event.button !== 0) return
  suppressDragClick = false
  press = { entry, element: event.currentTarget as HTMLElement, id: event.pointerId, x: event.clientX, y: event.clientY }
}

function slotAt(event: PointerEvent) {
  const element = document.elementFromPoint(event.clientX, event.clientY)?.closest<HTMLElement>('[data-recipe-slot]')
  if (!element || !surface.value?.contains(element)) return undefined
  return allSlots.value.find(slot => slot.id === element.dataset.recipeSlot)
}

function moveDrag(event: PointerEvent) {
  if (!press || press.id !== event.pointerId) return
  if (!floating.value) {
    if (Math.hypot(event.clientX - press.x, event.clientY - press.y) < 6) return
    press.element.setPointerCapture(event.pointerId)
  }
  floating.value = { entry: press.entry, x: event.clientX, y: event.clientY }
  const slot = slotAt(event)
  hoverId.value = slot && acceptsResource(slot, press.entry.kind) ? slot.id : ''
}

function cancelDrag() { press = undefined; floating.value = undefined; hoverId.value = '' }

function finishDrag(event: PointerEvent) {
  if (!press || press.id !== event.pointerId) return
  const moving = floating.value
  const slot = moving ? slotAt(event) : undefined
  cancelDrag()
  if (!moving) return
  suppressDragClick = true
  if (slot) place(moving.entry, slot)
}

function chooseEntry(event: MouseEvent, entry: PaletteEntry) {
  if (event.detail !== 0 && suppressDragClick) {
    suppressDragClick = false
    return
  }
  place(entry, selected.value)
}

onMounted(() => {
  window.addEventListener('pointermove', moveDrag)
  window.addEventListener('pointerup', finishDrag)
  window.addEventListener('pointercancel', cancelDrag)
  void loadPalette()
})
onUnmounted(() => {
  window.removeEventListener('pointermove', moveDrag)
  window.removeEventListener('pointerup', finishDrag)
  window.removeEventListener('pointercancel', cancelDrag)
})
</script>

<template>
  <div ref="surface" class="recipe-visual">
    <section class="recipe-board" aria-label="配方配置区">
      <div class="recipe-device"><span class="recipe-device-icon"><img v-if="iconFor(device)" :src="iconFor(device)" alt="" /><Boxes v-else :size="18" /></span><strong>{{ machine.name }}</strong></div>
      <div class="recipe-flow">
        <div class="recipe-flow-input">
          <h3>材料</h3>
          <div class="recipe-input-grid" :class="{ 'show-labels': layout.inputs.every(slot => slot.storage === 'ingredient') }">
            <div v-for="slot in layout.inputs" :key="slot.id" class="recipe-slot-wrap">
              <RecipeCell :slot="slot" :name="slotName(slot)" :icon="slotIcon(slot)" :issue="slotIssue(slot)"
                :selected="selected?.id === slot.id" :hover="hoverId === slot.id" @select="activateSlot(slot)" @clear="clear(slot)" />
              <span v-if="slot.storage === 'ingredient'">{{ slot.label }}</span>
            </div>
          </div>
          <p v-for="(issue, index) in inputIssues" :key="index" class="recipe-field-issue" :data-level="issue.level">{{ issue.message }}</p>
        </div>
        <ArrowRight class="recipe-arrow" :size="24" :stroke-width="1.55" aria-hidden="true" />
        <div v-if="layout.output" class="recipe-flow-output">
          <h3>{{ layout.output.accepts === 'fluid' ? '产出流体' : '产出' }}</h3>
          <RecipeCell :slot="layout.output" :name="slotName(layout.output)" :icon="slotIcon(layout.output)" :issue="slotIssue(layout.output)"
            :selected="selected?.id === layout.output.id" :hover="hoverId === layout.output.id" @select="activateSlot(layout.output)" @clear="clear(layout.output)" />
          <p v-for="(issue, index) in outputIssues" :key="index" class="recipe-field-issue" :data-level="issue.level">{{ issue.message }}</p>
          <label v-if="layout.output.storage === 'stack' || countField" class="recipe-count-field">数量<input type="number" min="1" max="64" required
            :value="outputCount" :disabled="!slotResource(layout.output.value)" :aria-invalid="Boolean(countError || countIssue) || undefined"
            :data-check-field="countField?.key ?? layout.output.field" data-check-part="count" @input="setOutputCount" /></label>
          <p v-if="countError || countIssue" class="recipe-field-issue" data-level="error">{{ countError || countIssue?.message }}</p>
        </div>
      </div>
      <div v-if="layout.accessories.length" class="recipe-accessories">
        <div v-for="slot in layout.accessories" :key="slot.id" class="recipe-slot-wrap">
          <RecipeCell :slot="slot" :name="slotName(slot)" :icon="slotIcon(slot)" :issue="slotIssue(slot)"
            :selected="selected?.id === slot.id" :hover="hoverId === slot.id" @select="activateSlot(slot)" @clear="clear(slot)" />
          <div class="recipe-accessory-label">
            <span>{{ slot.label }}</span>
            <p v-if="slotIssue(slot)" class="recipe-field-issue" :data-level="slotIssue(slot)?.level">{{ slotIssue(slot)?.message }}</p>
          </div>
        </div>
      </div>
      <div v-if="selected" class="recipe-slot-summary">
        <span>{{ selected.label }}</span>
        <strong v-if="selected.value" :title="slotResource(selected.value)">{{ slotName(selected) || slotResource(selected.value) || '自定义原料' }}</strong>
        <span v-else>拖入资源或在右侧点选</span>
        <button v-if="selected.value" class="icon-button" type="button" aria-label="清空当前槽位" title="清空当前槽位" @click="clear(selected)"><X :size="15" /></button>
      </div>
      <p v-if="actionError" class="recipe-visual-error" role="alert">{{ actionError }}</p>
      <details v-if="parameters.length" class="recipe-parameters">
        <summary>加工参数</summary>
        <div class="recipe-param-fields">
          <label v-for="field in parameters" :key="field.key" :class="field.kind === 'boolean' ? 'editor-check' : 'editor-field'">
            {{ field.label }}
            <input v-if="field.kind === 'boolean'" type="checkbox" :data-check-field="field.key" :checked="modelValue[field.key] === true" @change="setParameter(field.key, ($event.target as HTMLInputElement).checked)" />
            <input v-else-if="field.kind === 'integer' || field.kind === 'decimal'" type="number" :step="field.kind === 'integer' ? 1 : 'any'" :data-check-field="field.key" :value="String(modelValue[field.key] ?? field.default ?? '')" @input="numericParameter(field.key, $event)" />
            <input v-else :value="String(modelValue[field.key] ?? '')" :data-check-field="field.key" spellcheck="false" @input="setParameter(field.key, ($event.target as HTMLInputElement).value.trim())" />
            <small v-if="parameterIssue(field.key)" class="recipe-field-issue" :data-level="parameterIssue(field.key)?.level">{{ parameterIssue(field.key)?.message }}</small>
          </label>
        </div>
      </details>
    </section>

    <aside class="recipe-palette" aria-label="配方资源库">
      <div class="recipe-palette-header"><h3>资源库</h3><div class="recipe-palette-kinds" aria-label="资源类型"><button v-for="type in resourceKinds" :key="type.id" type="button" :aria-pressed="selectedKind === type.id" @click="changeKind(type.id)">{{ type.label }}</button></div></div>
      <div class="palette-filter-row">
        <label class="palette-search"><Search :size="15" aria-hidden="true" /><input v-model="query" type="search" aria-label="搜索配方资源" placeholder="名称、拼音、ID 或 #标签" spellcheck="false" @keydown.enter="acceptSearchMatch" /></label>
        <select v-model="source" class="palette-source" aria-label="资源来源"><option value="">全部来源</option><option v-for="value in sourceOptions" :key="value" :value="value">{{ nameForSource(value) }}</option></select>
      </div>
      <div v-if="filtered.length" ref="paletteGrid" class="palette-grid" :class="{ 'text-palette': selectedKind === 'tag' }"
        role="region" aria-label="资源列表" tabindex="0">
        <button v-for="entry in filtered" :key="entry.id" v-memo="[entry, iconFor(entry.id, entry.kind), floating?.entry.id === entry.id]"
          type="button" class="palette-tile" :class="{ 'tile-grabbing': floating?.entry.id === entry.id }"
          :data-resource-id="entry.id"
          :aria-label="entry.name" :title="`${entry.name}\n${entry.id}`" @click="chooseEntry($event, entry)" @pointerdown="startDrag($event, entry)">
          <img v-if="iconFor(entry.id, entry.kind)" :src="iconFor(entry.id, entry.kind)" alt="" draggable="false" />
          <Tag v-else-if="entry.kind === 'tag'" :size="15" :stroke-width="1.6" />
          <Droplet v-else-if="entry.kind === 'fluid'" :size="18" :stroke-width="1.6" />
          <span v-else class="palette-tile-initial">{{ entry.name.slice(0, 2) }}</span>
          <span v-if="entry.kind === 'tag'" class="palette-tag-id">{{ entry.id }}</span>
        </button>
      </div>
      <p v-else class="palette-empty" role="status">{{ loading ? '正在读取本机游戏资源' : '暂无匹配资源' }}</p>
      <div v-if="loadError" class="palette-error" role="alert"><span :title="loadError">读取游戏资源失败</span><button type="button" class="text-button" @click="loadPalette">重试</button></div>
      <button v-if="manualID" type="button" class="outline-button palette-manual" @click="placeManual">使用 {{ manualID }}</button>
      <p class="palette-count">{{ filtered.length }} 项</p>
    </aside>
    <div v-if="floating" class="palette-float" :style="{ left: `${floating.x}px`, top: `${floating.y}px` }" aria-hidden="true">
      <img v-if="iconFor(floating.entry.id, floating.entry.kind)" :src="iconFor(floating.entry.id, floating.entry.kind)" alt="" /><span v-else>{{ floating.entry.name.slice(0, 2) }}</span>
    </div>
  </div>
</template>
