<script setup lang="ts">
import { Camera, FolderOpen, Image, Search } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { entryKey, errorText } from './catalog'
import type { Machine, Recipe } from './catalog'
import { openRecipeTestResult } from './desktop'
import type { ProjectTask, RecipeTestResult } from './desktop'
import { pinyinMatcher } from './pinyinSearch'

const props = defineProps<{
  recipes: Recipe[]
  machines: Machine[]
  task?: ProjectTask
  disabled: boolean
  error?: string
}>()
const checked = defineModel<string[]>({ required: true })
const emit = defineEmits<{ run: [] }>()
const query = ref('')
const openError = ref('')
const machineNames = computed(() => new Map(props.machines.map(machine => [machine.id, machine.name])))
const selection = computed(() => new Set(checked.value))
const filtered = computed(() => {
  const term = query.value.trim().toLocaleLowerCase()
  const matchesPinyin = pinyinMatcher(term)
  return props.recipes.filter(recipe => {
    const machine = machineNames.value.get(recipe.machine) ?? recipe.machine
    return `${recipe.name} ${entryKey(recipe)} ${machine}`.toLocaleLowerCase().includes(term) || matchesPinyin(recipe.name)
  })
})
const results = computed(() => props.task?.recipeTest?.results ?? [])
const passed = computed(() => results.value.filter(result => result.status === 'passed').length)
const failed = computed(() => results.value.filter(result => result.status === 'failed').length)
const statuses: Record<RecipeTestResult['status'], string> = {
  pending: '等待测试', running: '等待截图', passed: '截图已保存', failed: '失败',
}
watch(() => props.task?.recipeTest?.directory, () => { openError.value = '' })

function toggle(id: string) {
  checked.value = selection.value.has(id) ? checked.value.filter(value => value !== id) : [...checked.value, id]
}

function selectVisible() {
  checked.value = [...new Set([...checked.value, ...filtered.value.map(entryKey)])]
}

async function openResult(id?: string) {
  openError.value = ''
  try { await openRecipeTestResult(id) }
  catch (problem) { openError.value = errorText(problem) }
}
</script>

<template>
  <section class="recipe-test-panel" aria-labelledby="recipe-test-heading">
    <header class="batch-header">
      <div>
        <h2 id="recipe-test-heading">配方自动测试</h2>
        <p>逐条打开 JEI 并截图，完成后自动退出测试游戏。</p>
      </div>
      <button class="solid-button batch-start" type="button" :disabled="disabled || !checked.length" @click="emit('run')">
        <Camera :size="16" aria-hidden="true" /> {{ task?.status === 'running' ? '自动测试中' : '一键自动测试' }}
      </button>
    </header>

    <div v-if="recipes.length" class="batch-controls">
      <label class="batch-search">
        <Search :size="16" aria-hidden="true" />
        <input v-model="query" type="search" aria-label="搜索待测配方" placeholder="搜索配方名称、ID 或设备" />
      </label>
      <button class="outline-button compact" type="button" :disabled="disabled || !filtered.length" @click="selectVisible">
        {{ query.trim() ? '勾选搜索结果' : '全选' }}
      </button>
      <button class="outline-button compact" type="button" :disabled="disabled || !checked.length" @click="checked = []">清空</button>
      <span role="status" class="checked-count">已勾选 {{ checked.length }} 条</span>
    </div>
    <ul v-if="filtered.length" class="batch-list" aria-label="待测配方">
      <li v-for="recipe in filtered" :key="entryKey(recipe)">
        <label class="batch-row">
          <input type="checkbox" :checked="selection.has(entryKey(recipe))" :disabled="disabled" @change="toggle(entryKey(recipe))" />
          <span class="recipe-name">
            {{ recipe.name }}
            <small :title="entryKey(recipe)">{{ entryKey(recipe) }}</small>
          </span>
          <span class="machine-name">{{ machineNames.get(recipe.machine) ?? recipe.machine }}</span>
        </label>
      </li>
    </ul>
    <p v-else class="batch-empty">{{ recipes.length ? '未找到匹配的配方' : '保存配方后可在这里勾选。' }}</p>
    <p v-if="error" class="batch-error" role="alert">{{ error }}</p>

    <section v-if="results.length" class="batch-results" aria-labelledby="recipe-test-results">
      <header class="batch-header">
        <div class="batch-summary">
          <h3 id="recipe-test-results">本次测试</h3>
          <span role="status">已截图 {{ passed }} / {{ results.length }}<template v-if="failed"> · {{ failed }} 条失败</template></span>
        </div>
        <button class="outline-button compact result-button" type="button" @click="openResult()">
          <FolderOpen :size="15" aria-hidden="true" /> 打开截图目录
        </button>
      </header>
      <p v-if="openError" class="batch-error" role="alert">{{ openError }}</p>
      <ul class="result-list" aria-label="配方测试结果">
        <li v-for="result in results" :key="result.id" class="result-row">
          <span class="recipe-name">
            {{ result.name }}
            <small :title="result.id">{{ result.message || result.id }}</small>
          </span>
          <span class="result-status" :data-status="result.status">{{ statuses[result.status] }}</span>
          <button v-if="result.image" class="outline-button compact result-button" type="button"
            :aria-label="`查看${result.name}的截图`" @click="openResult(result.id)">
            <Image :size="15" aria-hidden="true" /> 查看截图
          </button>
        </li>
      </ul>
    </section>
  </section>
</template>

<style scoped>
.recipe-test-panel {
  flex: none;
  padding: 14px 15px;
  border: 1px solid var(--work-border);
  border-radius: 6px;
}

.batch-header, .batch-controls {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px 12px;
}

.batch-header h2, .batch-header h3 { font-size: 14px; font-weight: 650; }
.batch-header p, .batch-empty, .checked-count, .batch-summary span { color: var(--muted); font-size: 13px; }
.batch-header p { margin: 4px 0 0; }
.batch-start, .result-button { display: inline-flex; flex: none; align-items: center; gap: 6px; }
.batch-start { background: var(--work-green); border-color: var(--work-green); color: #fff; }
.batch-start:not(:disabled):hover { background: #194a31; }
.batch-controls { flex-wrap: wrap; margin: 12px 0 8px; }
.batch-search {
  display: flex;
  min-width: 170px;
  min-height: 34px;
  flex: 1;
  align-items: center;
  gap: 7px;
  padding: 0 9px;
  color: var(--muted);
  border: 1px solid var(--work-border);
  border-radius: 5px;
}
.batch-search:focus-within { border-color: var(--work-green); }
.batch-search input { min-width: 0; width: 100%; border: 0; outline: none; background: transparent; font: inherit; font-size: 13px; }
.compact { min-height: 30px; padding: 3px 9px; font-size: 12px; }
.checked-count { white-space: nowrap; }
.batch-list, .result-list { margin: 0; padding: 0; list-style: none; }
.batch-list { max-height: 220px; overflow-y: auto; border: 1px solid var(--work-border); border-radius: 5px; scrollbar-gutter: stable; }
.batch-list li + li, .result-list li + li { border-top: 1px solid var(--work-border); }
.batch-row, .result-row { display: flex; min-height: 44px; align-items: center; gap: 10px; padding: 5px 9px; font-size: 13px; }
.batch-row { cursor: pointer; }
.batch-row:hover, .batch-row:focus-within { background: #f5f8f5; }
.batch-row input { width: 15px; height: 15px; flex: none; margin: 0; accent-color: var(--work-green); }
.recipe-name { min-width: 0; flex: 1; overflow-wrap: anywhere; }
.recipe-name small { display: block; margin-top: 1px; color: var(--muted); font-size: 11px; }
.machine-name, .result-status { flex: none; color: var(--muted); font-size: 12px; }
.machine-name { max-width: 32%; text-align: right; overflow-wrap: anywhere; }
.batch-empty { margin: 12px 0 0; }
.batch-error { margin: 8px 0 0; color: #943d26; font-size: 13px; }
.batch-results { margin-top: 14px; padding-top: 11px; border-top: 1px solid var(--work-border); }
.batch-summary { display: flex; align-items: baseline; flex-wrap: wrap; gap: 3px 9px; }
.result-list { max-height: 240px; margin-top: 4px; overflow-y: auto; }
.result-row { padding-inline: 0; }
.result-status[data-status='passed'] { color: var(--work-green); }
.result-status[data-status='failed'] { color: #943d26; }
</style>
