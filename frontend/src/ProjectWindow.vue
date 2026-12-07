<script setup lang="ts">
import { Copy, Gamepad2, Hammer, Package, Play } from '@lucide/vue'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import CraftEditor from './CraftEditor.vue'
import RecipeTestPanel from './RecipeTestPanel.vue'
import { entryKey } from './catalog'
import type { Machine, Recipe } from './catalog'
import { copyText, getProject, getProjectTasks, startProjectTask, startRecipeTest } from './desktop'
import type { ProjectDetails, ProjectTask, ProjectTaskKind, ProjectTasks, TestTaskKind } from './desktop'
import { recipeProduct } from './recipeLinks'

const sections = [
  { id: 'make', label: '制作', icon: Hammer },
  { id: 'test', label: '测试', icon: Gamepad2 },
  { id: 'package', label: '打包', icon: Package },
] as const
const section = ref<(typeof sections)[number]['id']>('make')
const project = ref<ProjectDetails>()
const tasks = ref<ProjectTasks>()
const loadError = ref('')
type TaskKind = ProjectTaskKind | 'recipeTest'
const taskError = ref<Partial<Record<TaskKind, string>>>({})
const starting = ref(false)
const logPanel = ref<HTMLPreElement>()
const testRecipe = ref<Recipe>()
const savedRecipes = ref<Recipe[]>([])
const machines = ref<Machine[]>([])
const checkedRecipes = ref<string[]>([])
const lastTest = ref<TestTaskKind>()
const testProduct = computed(() => testRecipe.value ? recipeProduct(testRecipe.value) : undefined)
const copiedMessage = ref('')
let active = true
let refreshTimer: ReturnType<typeof setTimeout> | undefined

const displayedTask = computed<ProjectTask>(() => {
  const kind = section.value === 'test'
    ? (tasks.value?.test.status === 'running' ? 'test' : lastTest.value ?? (tasks.value?.recipeTest?.recipeTest ? 'recipeTest' : 'test'))
    : section.value
  return (kind === 'make' ? undefined : tasks.value?.[kind]) ?? { status: 'idle', log: '' }
})
const running = computed(() => Object.values(tasks.value ?? {}).some(task => task.status === 'running'))
const target = computed(() => {
  const metadata = project.value?.metadata
  return [metadata?.minecraftVersion && `Minecraft ${metadata.minecraftVersion}`,
    metadata?.forgeVersion && `Forge ${metadata.forgeVersion}`].filter(Boolean).join(' · ')
})
const taskStatus = computed(() => {
  const isTest = section.value === 'test'
  return {
    idle: isTest ? '待启动' : '待打包',
    running: isTest ? '测试进行中' : '正在打包',
    finished: isTest ? '测试已结束' : '打包完成',
    failed: isTest ? '测试失败' : '打包失败',
  }[displayedTask.value.status]
})

function messageFor(problem: unknown) {
  return problem instanceof Error ? problem.message : String(problem)
}

function openRecipeTest(recipe: Recipe) {
  testRecipe.value = recipe
  const id = entryKey(recipe)
  if (!checkedRecipes.value.includes(id)) checkedRecipes.value = [...checkedRecipes.value, id]
  copiedMessage.value = ''
  section.value = 'test'
}

function updateRecipeList(recipes: Recipe[], types: Machine[]) {
  savedRecipes.value = recipes
  machines.value = types
  const keys = new Set(recipes.map(entryKey))
  checkedRecipes.value = checkedRecipes.value.filter(id => keys.has(id))
}

async function copyTestProduct() {
  const product = testProduct.value
  if (!product) return
  try {
    await copyText(product.id)
    copiedMessage.value = '已复制，可粘贴到 JEI 搜索框'
  } catch (problem) {
    copiedMessage.value = messageFor(problem)
  }
}

async function refreshTasks() {
  clearTimeout(refreshTimer)
  try {
    tasks.value = await getProjectTasks()
    if (active && running.value) refreshTimer = setTimeout(() => void refreshTasks(), 800)
  } catch (problem) {
    loadError.value = messageFor(problem)
  }
}

async function runTask(kind: TaskKind) {
  if (starting.value || running.value) return
  starting.value = true
  taskError.value[kind] = ''
  try {
    if (kind === 'recipeTest') await startRecipeTest(checkedRecipes.value)
    else await startProjectTask(kind)
    if (kind !== 'package') lastTest.value = kind
    await refreshTasks()
  } catch (problem) {
    taskError.value[kind] = messageFor(problem)
  } finally {
    starting.value = false
  }
}

watch([section, () => displayedTask.value.log], async () => {
  const panel = logPanel.value
  const follow = !panel || panel.scrollHeight - panel.scrollTop - panel.clientHeight < 24
  await nextTick()
  if (follow && logPanel.value) logPanel.value.scrollTop = logPanel.value.scrollHeight
})

onMounted(async () => {
  try {
    project.value = await getProject()
    await refreshTasks()
  } catch (problem) {
    loadError.value = messageFor(problem)
  }
})
onUnmounted(() => {
  active = false
  clearTimeout(refreshTimer)
})
</script>

<template>
  <div class="project-window">
    <aside class="project-sidebar">
      <nav class="project-stages" aria-label="项目阶段">
        <button v-for="item in sections" :key="item.id" type="button"
          :aria-current="section === item.id ? 'page' : undefined" @click="section = item.id">
          <component :is="item.icon" :size="17" :stroke-width="1.8" aria-hidden="true" />
          {{ item.label }}
        </button>
      </nav>
      <span v-if="project?.metadata.minecraftVersion" class="project-target">Forge {{ project.metadata.minecraftVersion }}</span>
    </aside>

    <p v-if="loadError" class="project-error" role="alert">{{ loadError }}</p>
    <template v-else-if="project">
      <CraftEditor v-show="section === 'make'" :namespace="project.metadata.namespace" @test-recipe="openRecipeTest" @recipe-list="updateRecipeList" />
      <main v-if="section !== 'make'" class="project-main task-view">
        <header class="project-heading">
          <div>
            <h1>{{ section === 'test' ? '客户端测试' : '打包模组' }}</h1>
            <p class="task-status" :data-status="displayedTask.status" role="status">{{ taskStatus }}</p>
          </div>
          <button :class="section === 'test' ? 'outline-button manual-test' : 'solid-button task-button'" type="button" :disabled="starting || running" @click="runTask(section)">
            <component :is="section === 'test' ? Play : Package" :size="17" :stroke-width="1.8" aria-hidden="true" />
            {{ section === 'test' ? '启动 Minecraft' : '生成 JAR' }}
          </button>
        </header>
        <p v-if="taskError[section]" class="project-error" role="alert">{{ taskError[section] }}</p>

        <RecipeTestPanel v-if="section === 'test'" v-model="checkedRecipes"
          :recipes="savedRecipes" :machines="machines" :task="tasks?.recipeTest" :disabled="starting || running"
          :error="taskError.recipeTest" @run="runTask('recipeTest')" />

        <section v-if="section === 'test' && testRecipe" class="task-card test-recipe">
          <div>
            <h2>{{ testRecipe.name }}</h2>
            <p class="output-path">{{ testProduct?.id || entryKey(testRecipe) }}</p>
            <p v-if="copiedMessage" role="status">{{ copiedMessage }}</p>
          </div>
          <button v-if="testProduct" type="button" class="outline-button copy-product" @click="copyTestProduct"><Copy :size="15" /> 复制产物 ID</button>
        </section>
        <section v-if="section === 'test'" class="task-card">
          <h2>测试环境</h2>
          <p>{{ target }}</p>
          <p>保存的物品和配方会在下次启动测试时加载。</p>
        </section>
        <section v-if="section === 'test'" class="task-card test-mods">
          <h2>测试模组</h2>
          <ul>
            <li><Package :size="17" :stroke-width="1.6" aria-hidden="true" /><span>当前项目</span><span>{{ project.metadata.name }}</span></li>
            <li v-for="mod in project.testMods" :key="mod.name">
              <Package :size="17" :stroke-width="1.6" aria-hidden="true" /><span>{{ mod.name }}</span>
              <span :class="{ 'missing-mod': !mod.available && !mod.optional }">{{ mod.available ? mod.version : mod.optional ? '可选 · 未安装' : `缺少 ${mod.version}` }}</span>
            </li>
          </ul>
        </section>

        <section v-else class="task-card">
          <h2>输出位置</h2>
          <p class="output-path">{{ displayedTask.artifact || `${project.root}\\build\\libs` }}</p>
        </section>

        <section class="task-card task-log">
          <h2>运行日志</h2>
          <pre ref="logPanel" tabindex="0" aria-label="运行日志">{{ displayedTask.log || (section === 'test' ? '启动后显示日志' : '打包后显示日志') }}</pre>
        </section>
      </main>
    </template>
    <p v-else class="project-loading" role="status">正在读取项目</p>
  </div>
</template>

<style scoped>
.project-window {
  --work-green: #225e40;
  --work-border: #e2e7e3;
  display: grid;
  height: 100vh;
  min-height: 0;
  grid-template-columns: clamp(110px, 13vw, 152px) minmax(0, 1fr);
  grid-template-rows: minmax(0, 1fr);
}

.project-sidebar {
  display: flex;
  min-height: 0;
  flex-direction: column;
  justify-content: space-between;
  gap: 16px;
  padding: 14px 10px 12px;
  overflow: auto;
  background: #f0f4f0;
  border-right: 1px solid var(--work-border);
}

.project-stages { display: grid; gap: 4px; }

.project-stages button {
  display: flex;
  min-height: 41px;
  align-items: center;
  gap: 9px;
  padding: 0 10px;
  text-align: left;
  background: transparent;
  border: 0;
  border-radius: 6px;
  font-size: 14px;
}

.project-stages button svg { flex: none; }
.project-stages button:hover { background: #e9efea; }
.project-stages button[aria-current] { color: var(--work-green); background: #e0ebe2; font-weight: 650; }
.project-target { padding: 10px 6px 1px; color: #56685c; border-top: 1px solid #dce5de; font-size: 12px; white-space: nowrap; }

.project-main { min-width: 0; padding: 22px clamp(18px, 2.65vw, 32px); overflow: auto; }
.project-heading { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.project-heading h1 { font-size: 24px; font-weight: 670; }

.task-view { display: flex; min-height: 0; flex: 1; flex-direction: column; gap: 13px; }
.task-button { display: inline-flex; align-items: center; gap: 7px; color: #fff; background: var(--work-green); border-color: var(--work-green); }
.task-button:not(:disabled):hover { background: #194a31; }
.manual-test { display: inline-flex; align-items: center; gap: 7px; }
.task-status { margin: 6px 0 1px; color: var(--muted); font-size: 13px; }
.task-status[data-status='running'], .task-status[data-status='finished'] { color: var(--work-green); }
.task-status[data-status='failed'], .missing-mod { color: #943d26; }
.task-card { flex: none; padding: 12px 15px; border: 1px solid var(--work-border); border-radius: 6px; }
.task-card h2 { font-size: 14px; font-weight: 650; }
.task-card p { margin: 6px 0 0; color: var(--muted); font-size: 13px; }
.test-recipe { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.test-recipe > div { min-width: 0; }
.copy-product { display: inline-flex; align-items: center; gap: 6px; flex: none; }
.test-mods ul { margin: 6px 0 -6px; padding: 0; list-style: none; }
.test-mods li { display: grid; min-height: 35px; grid-template-columns: auto 1fr auto; align-items: center; gap: 9px; font-size: 13px; }
.test-mods li + li { border-top: 1px solid var(--line); }
.test-mods li svg { color: #526359; }
.test-mods li span:last-child { color: var(--muted); font-variant-numeric: tabular-nums; }
.test-mods li span.missing-mod { color: #943d26; }
.task-log { display: flex; min-height: 138px; flex: 1; flex-direction: column; padding: 0; overflow: hidden; }
.task-log h2 { flex: none; padding: 10px 15px; border-bottom: 1px solid var(--work-border); }
.task-log pre { min-height: 0; flex: 1; margin: 0; padding: 11px 15px; overflow: auto; color: #48564d; background: #fafbf9; font: 12px/1.6 'Cascadia Mono', Consolas, monospace; overflow-wrap: anywhere; white-space: pre-wrap; }
.task-log pre:focus-visible { outline: 2px solid #5c7366; outline-offset: -2px; }
.output-path { user-select: text; overflow-wrap: anywhere; }
.project-window > .project-error, .project-loading { align-self: start; }
.project-error, .project-loading { margin: 12px 18px; color: var(--muted); font-size: 13px; }
.project-error { padding: 8px 10px; color: #84391f; background: #fdf6f2; border-radius: 5px; }
.task-view > .project-error { margin: 0; }
</style>
