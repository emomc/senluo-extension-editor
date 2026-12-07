<script setup lang="ts">
import { ImagePlus, Plus, Trash2, X } from '@lucide/vue'
import { computed, onMounted, ref } from 'vue'
import { chooseTexture } from './desktop'
import { copyContent, errorText, itemKinds, newFood } from './catalog'
import type { CatalogItem, Folder, ItemKind, TextureSelection } from './catalog'

const props = defineProps<{
  initial: CatalogItem
  editing: boolean
  folders: Folder[]
  previews: Record<string, string>
  icons: Record<ItemKind, string>
  save: (item: CatalogItem) => Promise<void>
}>()
const emit = defineEmits<{ close: []; preview: [texture: TextureSelection] }>()
const dialog = ref<HTMLDialogElement>()
const draft = ref(copyContent(props.initial))
const saving = ref(false)
const error = ref('')
const selectedImage = computed(() => props.previews[draft.value.texture ?? ''] ?? props.icons[draft.value.kind])
const tabs = [
  ['minecraft:ingredients', '原材料'], ['minecraft:food_and_drinks', '食物与饮品'],
  ['minecraft:tools_and_utilities', '工具与实用物品'], ['minecraft:functional_blocks', '功能方块'],
  ['minecraft:combat', '战斗用品'], ['minecraft:building_blocks', '建筑方块'],
]
const effects = [
  ['minecraft:speed', '速度'], ['minecraft:regeneration', '生命恢复'], ['minecraft:strength', '力量'],
  ['minecraft:poison', '中毒'], ['minecraft:slow_falling', '缓降'],
  ['kaleidoscope_cookery:flatulence', '胀气'], ['kaleidoscope_cookery:mustard', '芥末驱赶苦力怕'],
  ['kaleidoscope_cookery:warmth', '温暖'], ['kaleidoscope_cookery:vigor', '活力'],
  ['kaleidoscope_cookery:satiated_shield', '饱腹代偿'], ['kaleidoscope_tavern:slightly_tipsy', '微醺'],
  ['kaleidoscope_tavern:upside_down', '倒立'],
]

function setKind() {
  if (!props.editing) {
    draft.value.tab = draft.value.kind === 'dish' ? 'minecraft:food_and_drinks' : draft.value.kind === 'tool' ? 'minecraft:tools_and_utilities' : 'minecraft:ingredients'
  }
  if (draft.value.kind === 'dish' && !draft.value.food) draft.value.food = newFood()
}

function setEdible(event: Event) {
  if ((event.target as HTMLInputElement).checked) {
    draft.value.food = newFood()
  } else {
    draft.value.food = null
    draft.value.servings = 0
  }
}

async function pickTexture() {
  saving.value = true
  error.value = ''
  try {
    const texture = await chooseTexture()
    if (texture) {
      draft.value.texture = texture.id
      emit('preview', texture)
    }
  } catch (problem) { error.value = errorText(problem) }
  finally { saving.value = false }
}

async function submit() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try { await props.save(copyContent(draft.value)) }
  catch (problem) { error.value = errorText(problem) }
  finally { saving.value = false }
}

onMounted(() => dialog.value?.showModal())
</script>

<template>
  <dialog ref="dialog" class="content-dialog" aria-labelledby="item-heading" @close="emit('close')" @cancel.prevent="!saving && dialog?.close()">
    <form @submit.prevent="submit">
      <header><h2 id="item-heading">{{ editing ? '编辑物品' : '新建物品' }}</h2><button type="button" class="icon-button" aria-label="关闭" :disabled="saving" @click="dialog?.close()"><X :size="19" /></button></header>
      <div class="content-dialog-body">
        <div class="editor-fields two-columns">
          <label class="editor-field">中文名<input v-model.trim="draft.chinese" required autofocus /></label>
          <label class="editor-field">英文名<input v-model.trim="draft.english" required /></label>
          <label class="editor-field">命名空间<input v-model.trim="draft.namespace" required pattern="[a-z0-9_]{1,64}" spellcheck="false" /></label>
          <label class="editor-field">物品 ID<input v-model.trim="draft.id" required placeholder="garden_herb" spellcheck="false" /></label>
          <label class="editor-field">物品类型<select v-model="draft.kind" @change="setKind"><option v-for="(label, kind) in itemKinds" :key="kind" :value="kind">{{ label }}</option></select></label>
          <label class="editor-field">堆叠上限<input v-model.number="draft.stack" type="number" min="1" max="64" required /></label>
          <label class="editor-field">创造标签页<input v-model.trim="draft.tab" list="creative-tabs" spellcheck="false" /><datalist id="creative-tabs"><option v-for="tab in tabs" :key="tab[0]" :value="tab[0]">{{ tab[1] }}</option></datalist></label>
          <label class="editor-field">所在文件夹<select v-model="draft.folder"><option value="">未分类</option><option v-for="folder in folders" :key="folder.id" :value="folder.id">{{ folder.name }}</option></select></label>
        </div>

        <div class="editor-texture">
          <span class="item-sprite"><img :src="selectedImage" alt="物品贴图预览" /></span>
          <label class="editor-field">纹理路径<input v-model.trim="draft.texturePath" :placeholder="`textures/item/${draft.id || 'item_id'}.png`" spellcheck="false" /></label>
          <button type="button" class="outline-button content-button" :disabled="saving" @click="pickTexture"><ImagePlus :size="16" /> 导入 PNG</button>
          <button v-if="draft.texture" type="button" class="icon-button" title="使用默认贴图" aria-label="使用默认贴图" :disabled="saving" @click="draft.texture = undefined"><X :size="17" /></button>
        </div>

        <section class="editor-section">
          <label class="editor-check"><input type="checkbox" :checked="Boolean(draft.food)" @change="setEdible" /> 可食用</label>
          <template v-if="draft.food">
            <div class="editor-fields two-columns">
              <label class="editor-field">饥饿值<input v-model.number="draft.food.nutrition" type="number" min="0" max="20" required /></label>
              <label class="editor-field">饱和度<input v-model.number="draft.food.saturation" type="number" min="0" max="20" step="0.01" required /></label>
              <label class="editor-field">食用时长（刻）<input v-model.number="draft.food.ticks" type="number" min="1" max="12000" required /></label>
              <label class="editor-field">食用音效<input v-model.trim="draft.food.sound" placeholder="minecraft:entity.generic.eat" spellcheck="false" /></label>
            </div>
            <div class="editor-subheading"><h3>状态效果</h3><button type="button" class="outline-button content-button" @click="draft.food.effects.push({ id: '', duration: 200, amplifier: 0, probability: 1 })"><Plus :size="15" /> 添加效果</button></div>
            <div v-for="(effect, index) in draft.food.effects" :key="index" class="effect-fields">
              <label class="editor-field">效果 ID<input v-model.trim="effect.id" list="item-effects" required spellcheck="false" /></label>
              <label class="editor-field">持续（刻）<input v-model.number="effect.duration" type="number" min="1" max="1728000" required /></label>
              <label class="editor-field">等级加成<input v-model.number="effect.amplifier" type="number" min="0" max="255" required /></label>
              <label class="editor-field">概率<input v-model.number="effect.probability" type="number" min="0" max="1" step="0.01" required /></label>
              <button type="button" class="icon-button" aria-label="移除效果" @click="draft.food.effects.splice(index, 1)"><Trash2 :size="16" /></button>
            </div>
            <datalist id="item-effects"><option v-for="effect in effects" :key="effect[0]" :value="effect[0]">{{ effect[1] }}</option></datalist>
          </template>
        </section>

        <section class="editor-section">
          <h3>森罗物语联动</h3>
          <label class="editor-check"><input v-model="draft.oil" type="checkbox" /> 可作为炒锅油脂</label>
          <div class="editor-fields two-columns">
            <label class="editor-field">盛放容器<input v-model.trim="draft.container" list="item-containers" placeholder="minecraft:bowl" spellcheck="false" /></label>
            <label v-if="draft.food" class="editor-field">3D 拼盘份数<input v-model.number="draft.servings" type="number" min="0" max="8" required /><small>填写 1–8 生成独立拼盘，0 表示关闭。</small></label>
          </div>
          <datalist id="item-containers"><option value="minecraft:bowl">碗</option><option value="minecraft:glass_bottle">玻璃瓶</option><option value="kaleidoscope_cookery:enamel_basin">搪瓷盆</option><option value="kaleidoscope_tavern:empty_bottle">酒瓶</option></datalist>
        </section>
      </div>
      <p v-if="error" class="content-error dialog-error" role="alert">{{ error }}</p>
      <footer><button class="outline-button" type="button" :disabled="saving" @click="dialog?.close()">取消</button><button class="solid-button" type="submit" :disabled="saving">{{ saving ? '处理中' : '保存物品' }}</button></footer>
    </form>
  </dialog>
</template>
