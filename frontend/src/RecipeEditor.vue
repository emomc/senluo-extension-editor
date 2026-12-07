<script setup lang="ts">
import { ChevronDown, Code2, Grid2X2, List, Search, X } from '@lucide/vue'
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import RecipeCanvas from './RecipeCanvas.vue'
import { copyContent, entryKey, errorText } from './catalog'
import type { CatalogItem, Folder, ItemKind, Json, Machine, MachineField, Recipe, RecipeIssue } from './catalog'
import { checkRecipe } from './desktop'
import { fillRecipeDefaults, finishVisualFields, jsonObject as asObject } from './recipeVisual'

const props = defineProps<{
  initial: Recipe
  editing: boolean
  folders: Folder[]
  machines: Machine[]
  items: CatalogItem[]
  previews: Record<string, string>
  icons: Record<ItemKind, string>
  save: (recipe: Recipe, openTest: boolean) => Promise<void>
}>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement>()
const draft = ref(copyContent(props.initial))
const form = ref<Record<string, string | number>>({})
const counts = ref<Record<string, number>>({})
const checks = ref<Record<string, boolean>>({})
const raw = ref('')
const requires = ref(draft.value.requires?.join(', ') ?? '')
const error = ref('')
const checkFailure = ref('')
const issues = ref<RecipeIssue[]>([])
const saving = ref(false)
const machinePicker = ref<HTMLElement>()
const machineButton = ref<HTMLButtonElement>()
const searchMachines = ref<HTMLInputElement>()
const machineOpen = ref(false)
const machineQuery = ref('')
const machine = computed(() => props.machines.find(type => type.id === draft.value.machine))
const rawOnly = computed(() => draft.value.machine === 'senluo:custom' || !machine.value?.fields.length)
type Mode = 'visual' | 'form' | 'json'
const mode = ref<Mode>(rawOnly.value ? 'json' : 'visual')
const groups = computed(() => {
  const term = machineQuery.value.trim().toLocaleLowerCase()
  const matches = props.machines.filter(type => `${type.name} ${type.id} ${type.group}`.toLocaleLowerCase().includes(term))
  return Array.from(new Set(matches.map(type => type.group))).map(label => ({ label, machines: matches.filter(type => type.group === label) }))
})

function formatIngredient(value: Json | undefined): string {
  if (value === undefined || value === null) return ''
  const ingredient = asObject(value)
  if (ingredient && Object.keys(ingredient).length === 1) {
    if (typeof ingredient.item === 'string') return ingredient.item
    if (typeof ingredient.tag === 'string') return `#${ingredient.tag}`
  }
  return JSON.stringify(value)
}

function loadFields(values: Recipe['fields']) {
  const next: Record<string, string | number> = {}
  const amounts: Record<string, number> = {}
  const flags: Record<string, boolean> = {}
  for (const field of machine.value?.fields ?? []) {
    const value = values[field.key] ?? field.default
    switch (field.kind) {
      case 'ingredient': next[field.key] = formatIngredient(value); break
      case 'ingredients': next[field.key] = Array.isArray(value) ? value.map(formatIngredient).join('\n') : ''; break
      case 'stack': {
        const output = asObject(value)
        next[field.key] = typeof output?.item === 'string' ? output.item : ''
        amounts[field.key] = typeof output?.count === 'number' ? output.count : 1
        break
      }
      case 'pattern': next[field.key] = Array.isArray(value) ? value.join('\n') : ''; break
      case 'key': next[field.key] = Object.entries(asObject(value) ?? {}).map(([key, ingredient]) => `${key} = ${formatIngredient(ingredient)}`).join('\n'); break
      case 'boolean': flags[field.key] = value === true; break
      default: next[field.key] = typeof value === 'number' || typeof value === 'string' ? value : ''
    }
  }
  form.value = next
  counts.value = amounts
  checks.value = flags
}

function parseIngredient(value: string): Json {
  if (value.startsWith('{') || value.startsWith('[')) return JSON.parse(value) as Json
  return value.startsWith('#') ? { tag: value.slice(1) } : { item: value }
}

function inputs(value: string) { return value.split(/\r?\n/).map(line => line.trim()).filter(Boolean) }

function readForm(validate: boolean): Recipe['fields'] {
  const fields = copyContent(draft.value.fields)
  for (const field of machine.value?.fields ?? []) {
    if (field.kind === 'boolean') {
      fields[field.key] = checks.value[field.key] ?? false
      continue
    }
    const rawValue = form.value[field.key]
    const value = String(rawValue ?? '').trim()
    if (!value) {
      delete fields[field.key]
      if (validate && !field.optional && field.default === undefined) throw new Error(`请填写${field.label}`)
      continue
    }
    try {
      switch (field.kind) {
        case 'ingredient': fields[field.key] = parseIngredient(value); break
        case 'ingredients': fields[field.key] = inputs(value).map(parseIngredient); break
        case 'stack': fields[field.key] = { ...asObject(fields[field.key]), item: value, count: counts.value[field.key] ?? 1 }; break
        case 'pattern': fields[field.key] = String(rawValue).replace(/\r/g, '').replace(/\n+$/, '').split('\n'); break
        case 'key': fields[field.key] = Object.fromEntries(inputs(value).map(line => {
          const equals = line.indexOf('=')
          if (equals < 1) throw new Error('每行请输入一个符号和对应原料，例如 A = minecraft:wheat')
          return [line.slice(0, equals).trim(), parseIngredient(line.slice(equals + 1).trim())]
        })); break
        case 'integer':
        case 'decimal': fields[field.key] = Number(value); break
        default: fields[field.key] = value
      }
    } catch (problem) { throw new Error(`${field.label} ${errorText(problem)}`) }
  }
  return fields
}

function parsedJSON(): Recipe['fields'] {
  const value = asObject(JSON.parse(raw.value) as Json)
  if (!value) throw new Error('配方 JSON 须为一个对象')
  return value
}

function chooseMachine(id: string) {
  machineOpen.value = false
  machineButton.value?.focus()
  if (id === draft.value.machine) return
  draft.value.machine = id
  draft.value.fields = fillRecipeDefaults({}, machine.value)
  error.value = ''
  mode.value = rawOnly.value ? 'json' : 'visual'
  loadFields(draft.value.fields)
  raw.value = JSON.stringify({ type: machine.value?.serializer ?? draft.value.machine }, null, 2)
}

async function toggleMachines() {
  machineOpen.value = !machineOpen.value
  if (machineOpen.value) {
    machineQuery.value = ''
    await nextTick()
    searchMachines.value?.focus()
  }
}

function selectFirstMachine(event: KeyboardEvent) {
  if (event.isComposing) return
  event.preventDefault()
  const first = groups.value[0]?.machines[0]
  if (first) chooseMachine(first.id)
}

function closeMachinesWithEscape(event: KeyboardEvent) {
  if (!machineOpen.value || event.isComposing) return
  event.stopPropagation()
  event.preventDefault()
  machineOpen.value = false
  machineButton.value?.focus()
}

function closeMachinesOutside(event: PointerEvent) {
  if (machineOpen.value && event.target instanceof Node && !machinePicker.value?.contains(event.target)) {
    machineOpen.value = false
  }
}

function readFields(validate: boolean) {
  if (mode.value === 'json') return parsedJSON()
  if (mode.value === 'form') return readForm(validate)
  return finishVisualFields(draft.value.fields, machine.value)
}

const inspection = computed(() => {
  try {
    const recipe = copyContent(draft.value)
    const visual = mode.value === 'visual'
    if (!visual) recipe.fields = readFields(false)
    recipe.requires = requires.value.split(/[\s,，]+/).filter(Boolean)
    return { recipe, visual }
  } catch (problem) {
    return { error: errorText(problem) }
  }
})

const additionalIssues = computed(() => issues.value.filter(issue => !['namespace', 'id', 'machine', 'requires', 'dependency'].includes(issue.field)))
const dependencyIssues = computed(() => issues.value.filter(issue => issue.field === 'dependency'))
function fieldIssue(key: string) { return issues.value.find(issue => issue.field === key) }

function focusProblem(issue: RecipeIssue) {
  const controls = Array.from(dialog.value?.querySelectorAll<HTMLElement>('[data-check-field]') ?? [])
  const relevant = controls.filter(control => control.dataset.checkField === issue.field ||
    (issue.field === 'key' && control.dataset.checkField === 'pattern'))
  const precise = relevant.find(control => (!issue.part || control.dataset.checkPart === issue.part) &&
    (issue.index === undefined || control.dataset.checkIndex === String(issue.index)) &&
    (!issue.symbol || control.dataset.checkSymbol === issue.symbol))
  const control = precise ?? relevant[0] ?? dialog.value?.querySelector<HTMLElement>('[aria-label="原生配方 JSON"]')
  if (control) {
    const container = control.closest('details')
    if (container) container.open = true
    control.focus()
  }
}

function changeMode(next: Mode) {
  if (mode.value === next || rawOnly.value) return
  error.value = ''
  try {
    draft.value.fields = fillRecipeDefaults(readFields(false), machine.value)
    if (next === 'json') raw.value = JSON.stringify({ ...draft.value.fields, type: machine.value?.serializer }, null, 2)
    if (next === 'form') loadFields(draft.value.fields)
    mode.value = next
  } catch (problem) { error.value = errorText(problem) }
}

function promptFor(field: MachineField): string {
  if (field.kind === 'ingredients') return '每行一个物品 ID 或 #标签'
  if (field.kind === 'ingredient') return '例如 minecraft:carrot 或 #forge:crops/carrot'
  if (field.kind === 'pattern') return '例如 A A\n B '
  if (field.kind === 'key') return '例如 A = minecraft:wheat'
  return field.optional ? '可选' : ''
}

async function submit(event: SubmitEvent) {
  if (saving.value) return
  const snapshot = inspection.value
  if (!snapshot.recipe) {
    error.value = snapshot.error
    return
  }
  const openTest = (event.submitter as HTMLButtonElement | null)?.value === 'test'
  saving.value = true
  error.value = ''
  try {
    const checked = await checkRecipe(snapshot.recipe, snapshot.visual)
    if (snapshot !== inspection.value) throw new Error('配方已修改，请再次保存')
    issues.value = checked
    checkFailure.value = ''
    const first = checked.find(issue => issue.level === 'error')
    if (first) {
      error.value = first.message
      await nextTick()
      focusProblem(first)
      return
    }
    const next = { ...snapshot.recipe, fields: readFields(true) }
    await props.save(next, openTest)
  } catch (problem) { error.value = errorText(problem) }
  finally { saving.value = false }
}

draft.value.fields = fillRecipeDefaults(draft.value.fields, machine.value)
loadFields(draft.value.fields)
raw.value = JSON.stringify(draft.value.fields, null, 2)
watch(inspection, (snapshot, _, onCleanup) => {
  checkFailure.value = ''
  if (!snapshot.recipe) {
    issues.value = []
    return
  }
  const { recipe, visual } = snapshot
  let current = true
  const timer = window.setTimeout(async () => {
    try {
      const checked = await checkRecipe(recipe, visual)
      if (current) issues.value = checked
    } catch (problem) {
      if (current) checkFailure.value = errorText(problem)
    }
  }, 150)
  onCleanup(() => {
    window.clearTimeout(timer)
    current = false
  })
}, { immediate: true })
onMounted(() => dialog.value?.showModal())
</script>

<template>
  <dialog ref="dialog" class="content-dialog recipe-dialog" aria-labelledby="recipe-heading" @close="emit('close')" @cancel.prevent="!saving && dialog?.close()" @pointerdown="closeMachinesOutside">
    <form @submit.prevent="submit">
      <header><h2 id="recipe-heading">{{ editing ? '编辑配方' : '新建配方' }}</h2><button type="button" class="icon-button" aria-label="关闭" :disabled="saving" @click="dialog?.close()"><X :size="19" /></button></header>
      <div class="content-dialog-body">
        <div class="editor-fields recipe-metadata">
          <label class="editor-field">配方名称<input v-model.trim="draft.name" autofocus /></label>
          <label class="editor-field">所在文件夹<select v-model="draft.folder"><option value="">未分类</option><option v-for="entry in folders" :key="entry.id" :value="entry.id">{{ entry.name }}</option></select></label>
          <label class="editor-field">命名空间<input v-model.trim="draft.namespace" data-check-field="namespace" required pattern="[a-z0-9_]{1,64}" spellcheck="false" :aria-invalid="Boolean(fieldIssue('namespace')) || undefined" />
            <small v-if="fieldIssue('namespace')" class="recipe-field-issue" data-level="error">{{ fieldIssue('namespace')?.message }}</small>
          </label>
          <label class="editor-field">配方 ID<input v-model.trim="draft.id" data-check-field="id" required placeholder="garden_soup" spellcheck="false" :aria-invalid="Boolean(draft.id && fieldIssue('id')) || undefined" />
            <small v-if="draft.id && fieldIssue('id')" class="recipe-field-issue" data-level="error">{{ fieldIssue('id')?.message }}</small>
          </label>
          <div ref="machinePicker" class="editor-field wide-field machine-picker" @keydown.esc="closeMachinesWithEscape">
            <span id="machine-label">加工方式</span>
            <button ref="machineButton" type="button" class="machine-selection" data-check-field="machine" aria-labelledby="machine-label machine-choice" :aria-controls="machineOpen ? 'machine-options' : undefined" :aria-expanded="machineOpen" @click="toggleMachines">
              <span id="machine-choice">{{ machine?.name || draft.machine }}</span><ChevronDown :size="16" aria-hidden="true" />
            </button>
            <small v-if="fieldIssue('machine')" class="recipe-field-issue" data-level="error">{{ fieldIssue('machine')?.message }}</small>
            <div v-if="machineOpen" id="machine-options" class="machine-popover">
              <label class="palette-search"><Search :size="15" aria-hidden="true" /><input ref="searchMachines" v-model="machineQuery" aria-label="搜索加工方式" placeholder="搜索工作台、石磨、酒桶等设备" @keydown.enter="selectFirstMachine" /></label>
              <div class="machine-list">
                <div v-for="group in groups" :key="group.label" class="machine-group"><strong>{{ group.label }}</strong><button v-for="type in group.machines" :key="type.id" type="button" :aria-current="draft.machine === type.id ? 'true' : undefined" @click="chooseMachine(type.id)">{{ type.name }}</button></div>
                <p v-if="!groups.length">暂无匹配设备</p>
              </div>
            </div>
          </div>
        </div>
        <p v-for="(issue, index) in dependencyIssues" :key="index" class="recipe-dependency-warning" data-level="warning">{{ issue.message }}</p>
        <div class="editor-subheading">
          <h3>配方数据</h3>
          <div v-if="!rawOnly" class="editor-mode" aria-label="配方编辑方式">
            <button type="button" :aria-pressed="mode === 'visual'" @click="changeMode('visual')"><Grid2X2 :size="15" /> 可视化</button>
            <button type="button" :aria-pressed="mode === 'form'" @click="changeMode('form')"><List :size="15" /> 表单</button>
            <button type="button" :aria-pressed="mode === 'json'" @click="changeMode('json')"><Code2 :size="15" /> JSON</button>
          </div>
        </div>
        <datalist id="recipe-items"><option v-for="item in items" :key="entryKey(item)" :value="entryKey(item)">{{ item.chinese }}</option><option value="minecraft:bowl">碗</option><option value="minecraft:water">水</option><option value="minecraft:lava">熔岩</option></datalist>
        <RecipeCanvas v-if="mode === 'visual' && machine" :key="machine.id" v-model="draft.fields" :machine="machine" :items="items" :previews="previews" :icons="icons" :issues="issues" />
        <div v-else-if="mode === 'form'" class="editor-fields two-columns">
          <label v-for="field in machine?.fields" :key="field.key" :class="[field.kind === 'boolean' ? 'editor-check' : 'editor-field', { 'wide-field': ['ingredients', 'ingredient', 'stack', 'pattern', 'key'].includes(field.kind) }]">
            {{ field.label }}
            <input v-if="field.kind === 'boolean'" v-model="checks[field.key]" :data-check-field="field.key" type="checkbox" />
            <textarea v-else-if="['ingredients', 'pattern', 'key'].includes(field.kind)" v-model="form[field.key]" :data-check-field="field.key" :placeholder="promptFor(field)" :required="!field.optional" rows="3" spellcheck="false" />
            <span v-else-if="field.kind === 'stack'" class="stack-fields"><input v-model.trim="form[field.key]" :data-check-field="field.key" list="recipe-items" placeholder="namespace:item_id" :required="!field.optional" spellcheck="false" /><input v-model.number="counts[field.key]" :data-check-field="field.key" data-check-part="count" aria-label="产出数量" type="number" min="1" max="64" required /></span>
            <input v-else v-model="form[field.key]" :data-check-field="field.key" :type="field.kind === 'integer' || field.kind === 'decimal' ? 'number' : 'text'" :step="field.kind === 'decimal' ? 'any' : field.kind === 'integer' ? '1' : undefined" :list="field.kind === 'id' || field.kind === 'ingredient' ? 'recipe-items' : undefined" :required="!field.optional" :placeholder="promptFor(field)" spellcheck="false" />
            <small v-if="fieldIssue(field.key)" class="recipe-field-issue" :data-level="fieldIssue(field.key)?.level">{{ fieldIssue(field.key)?.message }}</small>
          </label>
        </div>
        <label v-else class="editor-field"><span>{{ machine?.serializer || draft.machine }}</span><textarea v-model="raw" class="raw-recipe" aria-label="原生配方 JSON" rows="10" spellcheck="false" required /></label>
        <ul v-if="mode === 'json' && additionalIssues.length" class="recipe-issue-list">
          <li v-for="(issue, index) in additionalIssues" :key="index" class="recipe-field-issue" :data-level="issue.level">{{ issue.message }}</li>
        </ul>
        <p v-if="inspection.error || checkFailure" class="recipe-field-issue" data-level="error">{{ inspection.error || checkFailure }}</p>
        <details class="recipe-deps recipe-parameters" :open="Boolean(fieldIssue('requires')) || undefined"><summary>额外依赖</summary>
          <label class="editor-field">依赖模组 ID<input v-model.trim="requires" data-check-field="requires" placeholder="可选，用逗号分隔" spellcheck="false" />
            <small v-if="fieldIssue('requires')" class="recipe-field-issue" data-level="error">{{ fieldIssue('requires')?.message }}</small>
          </label>
        </details>
      </div>
      <p v-if="error" class="content-error dialog-error" role="alert">{{ error }}</p>
      <footer>
        <button type="button" class="outline-button" :disabled="saving" @click="dialog?.close()">取消</button>
        <button class="solid-button" type="submit" :disabled="saving">{{ saving ? '处理中' : '保存配方' }}</button>
        <button class="outline-button" type="submit" value="test" :disabled="saving">保存并进入测试</button>
      </footer>
    </form>
  </dialog>
</template>
