<script setup lang="ts">
import { CircleAlert, Droplet, Layers3, Plus, Tag } from '@lucide/vue'
import { computed } from 'vue'
import type { RecipeIssue } from './catalog'
import { jsonObject, slotResource } from './recipeVisual'
import type { RecipeSlot } from './recipeVisual'

const props = defineProps<{ slot: RecipeSlot; name?: string; icon?: string; selected: boolean; hover: boolean; issue?: RecipeIssue }>()
const emit = defineEmits<{ select: []; clear: [] }>()
const id = computed(() => slotResource(props.slot.value))
const count = computed(() => jsonObject(props.slot.value)?.count)
const description = computed(() => `${props.slot.label}，${props.name || id.value || (props.slot.value ? '自定义原料' : '空')}${props.issue ? `，${props.issue.message}` : ''}`)
</script>

<template>
  <button class="recipe-cell" :class="{ 'is-picked': selected, 'is-drop': hover, 'is-filled': slot.value, 'is-invalid': issue?.level === 'error', 'has-warning': issue?.level === 'warning' }" type="button"
    :data-check-field="slot.field" :data-check-index="slot.index" :data-check-symbol="slot.symbol" :aria-invalid="issue?.level === 'error' || undefined"
    :data-recipe-slot="slot.id" :aria-label="description" :aria-pressed="selected" :title="description + (slot.value ? ' · 右键清空' : '')"
    @click="emit('select')" @contextmenu.stop.prevent="emit('clear')" @keydown.delete.prevent="emit('clear')">
    <img v-if="icon" :src="icon" alt="" draggable="false" />
    <Tag v-else-if="id.startsWith('#')" :size="19" :stroke-width="1.65" aria-hidden="true" />
    <Droplet v-else-if="slot.accepts === 'fluid'" :size="19" :stroke-width="1.65" aria-hidden="true" />
    <Layers3 v-else-if="slot.value" :size="19" :stroke-width="1.65" aria-hidden="true" />
    <Plus v-else :size="16" :stroke-width="1.5" aria-hidden="true" />
    <CircleAlert v-if="issue" class="recipe-cell-issue" :size="13" aria-hidden="true" />
    <span v-if="typeof count === 'number' && count > 1" class="recipe-cell-count">{{ count }}</span>
    <span v-else-if="Array.isArray(slot.value) && slot.value.length > 1" class="recipe-cell-count">{{ slot.value.length }} 种</span>
  </button>
</template>
