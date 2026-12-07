package catalog

import (
	"archive/zip"
	"encoding/json"
	"image"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
)

type PalettePack struct {
	File      string
	Namespace string
	Items     map[string]string // Registered item paths and their translation keys.
}

type PaletteEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	English string `json:"english,omitempty"`
	Source  string `json:"source"`
	Kind    string `json:"kind"`
}

type paletteKey struct {
	id, kind string
}

type Palette struct {
	entries         []PaletteEntry
	byKey           map[paletteKey]PaletteEntry
	assets          map[string]string
	icons           sync.Map
	millstoneInputs map[string]string
}

func OpenPalette(packs []PalettePack, vanillaChinese map[string]string) *Palette {
	palette := &Palette{byKey: make(map[paletteKey]PaletteEntry), assets: make(map[string]string), millstoneInputs: make(map[string]string)}
	for _, pack := range packs {
		palette.indexPack(pack, vanillaChinese)
	}
	palette.add(PaletteEntry{ID: "minecraft:water", Name: "水", English: "Water", Source: "minecraft", Kind: "fluid"})
	palette.add(PaletteEntry{ID: "minecraft:lava", Name: "熔岩", English: "Lava", Source: "minecraft", Kind: "fluid"})
	palette.entries = slices.Collect(maps.Values(palette.byKey))
	slices.SortFunc(palette.entries, func(a, b PaletteEntry) int {
		if a.ID == b.ID {
			return strings.Compare(a.Kind, b.Kind)
		}
		return strings.Compare(a.ID, b.ID)
	})
	return palette
}

func (palette *Palette) Entries() []PaletteEntry { return palette.entries }

func (palette *Palette) add(entry PaletteEntry) {
	if resourceID(strings.TrimPrefix(entry.ID, "#")) {
		palette.byKey[paletteKey{entry.ID, entry.Kind}] = entry
	}
}

func (palette *Palette) indexPack(pack PalettePack, vanillaChinese map[string]string) {
	var files []*zip.File
	if archive, err := zip.OpenReader(pack.File); err == nil {
		defer archive.Close()
		files = archive.File
	}
	assets := "assets/" + pack.Namespace + "/"
	var english, chinese map[string]string
	for _, file := range files {
		if strings.HasPrefix(file.Name, assets) && (strings.HasSuffix(file.Name, ".png") || strings.HasSuffix(file.Name, ".json") || strings.HasSuffix(file.Name, ".png.mcmeta")) {
			palette.assets[file.Name] = pack.File
		}
		switch file.Name {
		case assets + "lang/en_us.json":
			decodeArchive(file, 1<<20, &english)
		case assets + "lang/zh_cn.json":
			decodeArchive(file, 1<<20, &chinese)
		}
	}
	if pack.Namespace == "minecraft" && len(vanillaChinese) > 0 {
		chinese = vanillaChinese
	}
	translation := func(keys ...string) (string, string) {
		for _, key := range keys {
			if localized := chinese[key]; localized != "" {
				return localized, english[key]
			}
			if name := english[key]; name != "" {
				return name, name
			}
		}
		return "", ""
	}
	for path, key := range pack.Items {
		// Air is the empty stack and cannot be selected as a recipe item.
		if pack.Namespace == "minecraft" && path == "air" {
			continue
		}
		languageID := pack.Namespace + "." + strings.ReplaceAll(path, "/", ".")
		label, en := translation(key, "item."+languageID, "block."+languageID)
		if label == "" {
			label = strings.ReplaceAll(path, "_", " ")
		}
		if key == "block."+Tavern+".painting" {
			if title, _ := translation("tooltip." + languageID); title != "" {
				label += " · " + title
			}
			if title := english["tooltip."+languageID]; title != "" {
				en = strings.TrimSpace(en + " " + title)
			}
		}
		palette.add(PaletteEntry{ID: pack.Namespace + ":" + path, Name: label, English: en, Source: pack.Namespace, Kind: "item"})
	}
	for _, file := range files {
		if !strings.HasSuffix(file.Name, ".json") {
			continue
		}
		dataPath, ok := strings.CutPrefix(file.Name, "data/")
		if !ok {
			continue
		}
		namespace, path, _ := strings.Cut(dataPath, "/")
		if name, ok := strings.CutPrefix(path, "tags/items/"); ok {
			id := "#" + namespace + ":" + strings.TrimSuffix(name, ".json")
			palette.add(PaletteEntry{ID: id, Name: id, Source: namespace, Kind: "tag"})
		}
		if pack.Namespace != Cookery && pack.Namespace != Tavern || !strings.HasPrefix(path, "recipes/") {
			continue
		}
		var recipe struct {
			Type       string          `json:"type"`
			Ingredient json.RawMessage `json:"ingredient"`
			Fluid      string          `json:"fluid"`
			Tea        string          `json:"tea_fluid"`
			Soup       string          `json:"soup_base"`
		}
		if !decodeArchive(file, 64<<10, &recipe) {
			continue
		}
		if recipe.Type == Cookery+":millstone" {
			var ingredient struct {
				Item string `json:"item"`
			}
			if json.Unmarshal(recipe.Ingredient, &ingredient) == nil && resourceID(ingredient.Item) {
				palette.millstoneInputs[ingredient.Item] = namespace + ":" + strings.TrimSuffix(strings.TrimPrefix(path, "recipes/"), ".json")
			}
		}
		for _, fluid := range []string{recipe.Fluid, recipe.Tea, recipe.Soup} {
			fluidNamespace, fluidPath, ok := strings.Cut(fluid, ":")
			if !ok || fluidNamespace != pack.Namespace {
				continue
			}
			key := fluidNamespace + "." + strings.ReplaceAll(fluidPath, "/", ".")
			label, en := translation("fluid."+key, "block."+key, "item."+key, "item."+key+"_bucket", "block."+key+"_bucket")
			if label == "" {
				label = fluidPath
			}
			palette.add(PaletteEntry{ID: fluid, Name: label, English: en, Source: fluidNamespace, Kind: "fluid"})
		}
	}
}

func decodeArchive(file *zip.File, limit uint64, to any) bool {
	if file == nil || file.UncompressedSize64 > limit {
		return false
	}
	reader, err := file.Open()
	if err != nil {
		return false
	}
	defer reader.Close()
	return json.NewDecoder(io.LimitReader(reader, int64(limit))).Decode(to) == nil
}

type paletteFiles struct {
	palette  *Palette
	open     map[string]*zip.ReadCloser
	textures map[string]*image.NRGBA
}

func (files *paletteFiles) find(name string) *zip.File {
	path := files.palette.assets[name]
	if path == "" {
		return nil
	}
	archive, exists := files.open[path]
	if !exists {
		archive, _ = zip.OpenReader(path)
		files.open[path] = archive
	}
	if archive == nil {
		return nil
	}
	for _, file := range archive.File {
		if file.Name == name {
			return file
		}
	}
	return nil
}

func (palette *Palette) Icons(ids []string) map[string]string {
	icons := make(map[string]string)
	files := paletteFiles{palette: palette, open: make(map[string]*zip.ReadCloser), textures: make(map[string]*image.NRGBA)}
	defer func() {
		for _, archive := range files.open {
			if archive != nil {
				archive.Close()
			}
		}
	}()
	for _, id := range ids[:min(len(ids), 96)] {
		entry, ok := palette.byKey[paletteKey{id, "item"}]
		if !ok {
			entry, ok = palette.byKey[paletteKey{id, "fluid"}]
		}
		if !ok {
			continue
		}
		cached, ok := palette.icons.Load(id)
		if ok {
			icons[id] = cached.(string)
			continue
		}
		preview := files.preview(entry)
		palette.icons.Store(id, preview)
		icons[id] = preview
	}
	return icons
}

func (files *paletteFiles) preview(entry PaletteEntry) string {
	namespace, path, _ := strings.Cut(entry.ID, ":")
	model := files.itemModel(namespace + ":item/" + path)
	if entry.Kind == "item" && len(model.Elements) != 0 {
		if preview := files.renderBlockPreview(entry.ID, model); preview != nil {
			if icon, err := pngPreview(preview); err == nil {
				return icon
			}
		}
	}
	textures := model.Textures
	candidates := []string{textures["layer0"], namespace + ":item/" + path}
	if entry.Kind == "fluid" {
		candidates = append([]string{namespace + ":item/" + path + "_bucket", namespace + ":block/" + path + "_still"}, candidates...)
	}
	for _, key := range []string{"all", "front", "side", "top", "texture", "particle"} {
		candidates = append(candidates, textures[key])
	}
	candidates = append(candidates, namespace+":block/"+path)
	for _, key := range slices.Sorted(maps.Keys(textures)) {
		candidates = append(candidates, textures[key])
	}
	for _, candidate := range candidates {
		if data := files.textureData(resolveModelTexture(candidate, textures)); data != nil {
			if icon, err := texturePreview(data); err == nil {
				return icon
			}
		}
	}
	return ""
}

func assetName(ref, directory, suffix string) string {
	if ref == "" || strings.HasPrefix(ref, "#") {
		return ""
	}
	namespace, path, found := strings.Cut(ref, ":")
	if !found {
		namespace, path = "minecraft", namespace
	}
	if !resourceID(namespace + ":" + path) {
		return ""
	}
	return "assets/" + namespace + "/" + directory + "/" + path + suffix
}
