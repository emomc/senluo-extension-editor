export type ContentKind = 'items' | 'recipes'
export type ItemKind = 'ingredient' | 'dish' | 'tool'

export interface Folder {
  id: string
  kind: ContentKind
  name: string
}

export interface Effect {
  id: string
  duration: number
  amplifier: number
  probability: number
}

export interface Food {
  nutrition: number
  saturation: number
  ticks: number
  sound: string
  effects: Effect[]
}

export interface CatalogItem {
  namespace: string
  id: string
  kind: ItemKind
  chinese: string
  english: string
  folder: string
  stack: number
  tab: string
  texturePath: string
  texture?: string
  food: Food | null
  container: string
  oil: boolean
  servings: number
}

export type Json = null | boolean | string | number | Json[] | { [name: string]: Json }

export interface Recipe {
  namespace: string
  id: string
  name: string
  folder: string
  machine: string
  fields: Record<string, Json>
  requires?: string[]
}

export interface RecipeIssue {
  field: string
  part?: string
  index?: number
  symbol?: string
  level: 'error' | 'warning'
  message: string
}

export interface Catalog {
  version: number
  revision: number
  items: CatalogItem[]
  recipes: Recipe[]
  folders: Folder[]
}

export interface MachineField {
  key: string
  label: string
  kind: 'id' | 'text' | 'ingredient' | 'ingredients' | 'stack' | 'pattern' | 'key' | 'integer' | 'decimal' | 'boolean'
  optional?: boolean
  default?: Json
}

export interface Machine {
  id: string
  name: string
  group: string
  dependency?: string
  serializer: string
  fields: MachineField[]
}

export interface CatalogDetails {
  content: Catalog
  machines: Machine[]
  previews: Record<string, string>
  icons: Record<ItemKind, string>
}

export interface TextureSelection { id: string; preview: string }

export interface PaletteEntry {
  id: string
  name: string
  english?: string
  source: string
  kind: 'item' | 'tag' | 'fluid'
}

export const itemKinds: Record<ItemKind, string> = { ingredient: '食材', dish: '菜品', tool: '厨具' }
export const entryKey = (entry: CatalogItem | Recipe) => `${entry.namespace}:${entry.id}`
export const errorText = (err: unknown) => err instanceof Error ? err.message : String(err)

export const newFood = (): Food => ({ nutrition: 4, saturation: 0.6, ticks: 32, sound: '', effects: [] })

export function newItem(namespace: string, folder: string): CatalogItem {
  return { namespace, folder, id: '', kind: 'ingredient', chinese: '', english: '', stack: 64,
    tab: 'minecraft:ingredients', texturePath: '', food: null, container: '', oil: false, servings: 0 }
}

export function newRecipe(namespace: string, folder: string): Recipe {
  return { namespace, folder, id: '', name: '', machine: 'minecraft:crafting_shapeless', fields: {}, requires: [] }
}

export function copyContent<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T
}
