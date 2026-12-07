import { entryKey } from './catalog'
import type { CatalogItem, Json, Recipe } from './catalog'
import { jsonObject, slotResource } from './recipeVisual'

const inputFields = ['ingredient', 'ingredients', 'input', 'template', 'base', 'addition', 'carrier']
const pressingTub = 'kaleidoscope_tavern:pressing_tub'

export function recipeProduct(recipe: Recipe) {
  if (recipe.machine === pressingTub || recipe.fields.type === pressingTub) {
    const id = slotResource(recipe.fields.fluid)
    return id ? { id, kind: 'fluid' as const } : undefined
  }
  const id = slotResource(recipe.fields.result)
  return id && !id.startsWith('#') ? { id, kind: 'item' as const } : undefined
}

function matchesIngredient(value: Json | undefined, item: CatalogItem, id: string): boolean {
  if (typeof value === 'string') return value === id || (item.oil && value === '#kaleidoscope_cookery:oil')
  if (Array.isArray(value)) return value.some(entry => matchesIngredient(entry, item, id))
  const ingredient = jsonObject(value)
  if (ingredient?.type === 'forge:intersection' && Array.isArray(ingredient.children)) {
    return ingredient.children.length > 0 && ingredient.children.every(entry => matchesIngredient(entry, item, id))
  }
  if (ingredient?.type === 'forge:difference') {
    return matchesIngredient(ingredient.base, item, id) && !matchesIngredient(ingredient.subtracted, item, id)
  }
  return Boolean(ingredient && (
    ingredient.item === id || (item.oil && ingredient.tag === 'kaleidoscope_cookery:oil') ||
    matchesIngredient(ingredient.children, item, id) || matchesIngredient(ingredient.base, item, id)
  ))
}

export function recipeUsesItem(recipe: Recipe, item: CatalogItem) {
  const id = entryKey(item)
  const shapedInputs = Object.values(jsonObject(recipe.fields.key) ?? {})
  const inputs = [...inputFields.map(field => recipe.fields[field]), ...shapedInputs]
  return inputs.some(value => matchesIngredient(value, item, id))
}
