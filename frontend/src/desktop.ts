import type { Catalog, CatalogDetails, PaletteEntry, Recipe, RecipeIssue, TextureSelection } from './catalog'

export type ItemKind = 'project' | 'folder' | 'workspace' | 'extension'

export interface RecentItem {
  name: string
  path: string
  kind: ItemKind
  openedAt: number
}

export interface ProjectMetadata {
  name: string
  modVersion: string
  namespace: string
  minecraftVersion: string
  loader: string
  forgeVersion?: string
  author?: string
  description?: string
}

interface OpenResult {
  item: RecentItem
  project?: ProjectMetadata
  warning?: string
}

export interface ProjectDetails {
  metadata: ProjectMetadata
  root: string
  testMods: { name: string; version: string; available: boolean; optional?: boolean }[]
}

export type ProjectTaskKind = 'test' | 'package'
export type TestTaskKind = 'test' | 'recipeTest'

export interface RecipeTestResult {
  id: string
  name: string
  status: 'pending' | 'running' | 'passed' | 'failed'
  category?: string
  image?: string
  message?: string
}

export interface RecipeTestStatus {
  directory: string
  results: RecipeTestResult[]
}

export interface ProjectTask {
  status: 'idle' | 'running' | 'finished' | 'failed'
  log: string
  artifact?: string
  recipeTest?: RecipeTestStatus
}

export type ProjectTasks = Record<ProjectTaskKind | 'recipeTest', ProjectTask>

const webview = (window as Window & { chrome?: { webview?: unknown } }).chrome?.webview
export const desktopAvailable = Boolean(webview)

async function call<TResult>(method: string, ...args: unknown[]): Promise<TResult> {
  const { Call } = await import('@wailsio/runtime')
  return await Call.ByName(`senluo.local/editor/internal/desktop.Launcher.${method}`, ...args) as TResult
}

export const listRecent = () => call<RecentItem[]>('ListRecent')
export const pickItem = (kind: ItemKind) => call<OpenResult | null>('PickItem', kind)
export const openRecent = (item: RecentItem) => call<OpenResult>('OpenRecent', item.kind, item.path)
export const createProject = (metadata: ProjectMetadata) => call<OpenResult | null>('CreateProject', metadata)
export const getProject = () => call<ProjectDetails>('GetProject')
export const getProjectTasks = () => call<ProjectTasks>('ProjectTasks')
export const startProjectTask = (kind: ProjectTaskKind) => call<void>('StartProjectTask', kind)
export const startRecipeTest = (ids: string[]) => call<void>('StartRecipeTest', ids)
export const openRecipeTestResult = (id = '') => call<void>('OpenRecipeTestResult', id)
export const getCatalog = () => call<CatalogDetails>('GetCatalog')
export const saveCatalog = (catalog: Catalog) => call<Catalog>('SaveCatalog', catalog)
export const checkRecipe = (recipe: Recipe, visualDraft: boolean) => call<RecipeIssue[]>('CheckRecipe', recipe, visualDraft)
export const chooseTexture = () => call<TextureSelection | null>('ChooseTexture')
export const importCatalog = (mode: 'example' | 'file') => call<CatalogDetails | null>('ImportCatalog', mode)
export const exportCatalog = (format: 'md' | 'html' | 'json') => call<string>('ExportCatalog', format)

let paletteRequest: Promise<PaletteEntry[]> | undefined
export function getRecipePalette() {
  return paletteRequest ??= call<PaletteEntry[]>('RecipePalette').catch(problem => {
    paletteRequest = undefined
    throw problem
  })
}
export const getRecipePaletteIcons = (ids: string[]) => call<Record<string, string>>('RecipePaletteIcons', ids)

export async function copyText(text: string) {
  const { Clipboard } = await import('@wailsio/runtime')
  await Clipboard.SetText(text)
}
