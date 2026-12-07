import type { Json, Machine, MachineField, PaletteEntry, Recipe } from './catalog'

type Fields = Recipe['fields']

export interface RecipeSlot {
  id: string
  label: string
  field: string
  storage: 'shape' | 'list' | 'ingredient' | 'stack' | 'resource'
  accepts: 'ingredient' | 'item' | 'fluid'
  index?: number
  symbol?: string
  value?: Json
}

const containerFields = new Set(['carrier'])
const fluidFields = new Set(['fluid', 'tea_fluid', 'soup_base'])

export function jsonObject(value: Json | undefined): Record<string, Json> | undefined {
  return value && typeof value === 'object' && !Array.isArray(value) ? value : undefined
}

function shapeSymbol(fields: Fields, index: number) {
  const pattern = Array.isArray(fields.pattern) ? fields.pattern : []
  const row = pattern[Math.floor(index / 3)]
  return typeof row === 'string' ? row[index % 3] : undefined
}

function shapedIngredients(fields: Fields): (Json | null)[] {
  const keys = jsonObject(fields.key) ?? {}
  return Array.from({ length: 9 }, (_, index) => keys[shapeSymbol(fields, index) ?? ''] ?? null)
}

export function visualSlots(machine: Machine, fields: Fields) {
  const inputs: RecipeSlot[] = []
  const accessories: RecipeSlot[] = []
  const supplementary: MachineField[] = []
  let output: RecipeSlot | undefined
  const itemResult = machine.fields.some(field => field.key === 'result')

  for (const field of machine.fields) {
    const value = fields[field.key]
    if (field.kind === 'pattern') {
      shapedIngredients(fields).forEach((ingredient, index) => inputs.push({
        id: `shape-${index}`, label: `工作台第 ${Math.floor(index / 3) + 1} 行第 ${index % 3 + 1} 格`,
        field: 'pattern', storage: 'shape', accepts: 'ingredient', index, symbol: shapeSymbol(fields, index), value: ingredient,
      }))
    } else if (field.kind === 'ingredients') {
      const supplied = Array.isArray(value) ? value : []
      const size = machine.id === 'kaleidoscope_tavern:shaker' ? 3 : 9
      for (let index = 0; index < Math.max(size, supplied.length); index++) {
        inputs.push({ id: `${field.key}-${index}`, label: `${field.label} ${index + 1}`,
          field: field.key, storage: 'list', accepts: 'ingredient', index, value: supplied[index] })
      }
    } else if (field.key === 'result' || (field.key === 'fluid' && !itemResult)) {
      output = { id: field.key, label: field.label, field: field.key, storage: field.kind === 'stack' ? 'stack' : 'resource',
        accepts: field.key === 'fluid' ? 'fluid' : 'item', value }
    } else if (field.kind === 'ingredient' || fluidFields.has(field.key)) {
      const fluid = fluidFields.has(field.key)
      const slot: RecipeSlot = { id: field.key, label: field.label, field: field.key,
        storage: fluid ? 'resource' : 'ingredient', accepts: fluid ? 'fluid' : 'ingredient', value }
      const target = fluid || containerFields.has(field.key) ? accessories : inputs
      target.push(slot)
    } else if (field.kind !== 'key') {
      supplementary.push(field)
    }
  }
  return { inputs, accessories, output, supplementary }
}

export function slotResource(value: Json | undefined): string {
  if (typeof value === 'string') return value
  if (Array.isArray(value)) return slotResource(value[0])
  const object = jsonObject(value)
  if (typeof object?.item === 'string') return object.item
  if (typeof object?.tag === 'string') return `#${object.tag}`
  return ''
}

export function acceptsResource(slot: RecipeSlot, kind: PaletteEntry['kind']) {
  return slot.accepts === 'ingredient' ? kind === 'item' || kind === 'tag' : slot.accepts === kind
}

export function assignRecipeSlot(fields: Fields, slot: RecipeSlot, id?: string): Fields {
  const next = { ...fields }
  const ingredient: Json = id ? (id.startsWith('#') ? { tag: id.slice(1) } : { item: id }) : null

  if (slot.storage === 'shape' && slot.index !== undefined) {
    const cells = shapedIngredients(next)
    cells[slot.index] = ingredient
    const symbols = new Map<string, string>()
    const keys: Record<string, Json> = {}
    const pattern = cells.map(cell => {
      if (cell === null) return ' '
      const signature = JSON.stringify(cell)
      let key = symbols.get(signature)
      if (!key) {
        key = 'ABCDEFGHI'[symbols.size]
        symbols.set(signature, key)
        keys[key] = cell
      }
      return key
    })
    next.pattern = [pattern.slice(0, 3).join(''), pattern.slice(3, 6).join(''), pattern.slice(6, 9).join('')]
    next.key = keys
  } else if (slot.storage === 'list' && slot.index !== undefined) {
    const prior = next[slot.field]
    const cells = Array.isArray(prior) ? prior.slice() : []
    while (cells.length < slot.index) cells.push(null)
    cells[slot.index] = ingredient
    next[slot.field] = cells
  } else if (!id) {
    delete next[slot.field]
  } else if (slot.storage === 'stack') {
    const prior = jsonObject(next[slot.field])
    next[slot.field] = prior?.item === id ? prior : { item: id, count: prior?.count ?? 1 }
  } else {
    next[slot.field] = slot.storage === 'ingredient' ? ingredient : id
  }
  return next
}

export function fillRecipeDefaults(fields: Fields, machine?: Machine): Fields {
  const next = { ...fields }
  for (const field of machine?.fields ?? []) {
    if (next[field.key] == null && field.default !== undefined) next[field.key] = field.default
  }
  return next
}

export function finishVisualFields(fields: Fields, machine?: Machine): Fields {
  const next = { ...fields }
  for (const field of machine?.fields ?? []) {
    const value = next[field.key]
    if (field.kind === 'ingredients' && Array.isArray(value)) {
      const occupied = value.filter(ingredient => ingredient !== null)
      if (occupied.length || !field.optional) next[field.key] = occupied
      else delete next[field.key]
    }
  }
  return next
}
