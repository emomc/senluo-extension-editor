package catalog

import (
	"bytes"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed forge/*
var forgeSupport embed.FS

type ForgePlan struct {
	Documents map[string]json.RawMessage `json:"documents"`
	Textures  map[string]string          `json:"textures"`
}

type storedCatalog struct {
	Catalog
	Forge ForgePlan `json:"forge"`
}

func PrepareForge(root, namespace string, content Catalog) (string, error) {
	if err := Validate(&content); err != nil {
		return "", err
	}
	plan, err := buildPlan(namespace, content)
	if err != nil {
		return "", err
	}
	directory := filepath.Join(root, Directory)
	for _, name := range []string{"content.gradle", "content-init.gradle", "GenerateContent.java", "ProjectContent.java", "ProjectJeiPlugin.java", "provider.toml"} {
		data, err := forgeSupport.ReadFile("forge/" + name)
		if err != nil {
			return "", err
		}
		target := filepath.Join(directory, name)
		switch name {
		case "ProjectContent.java":
			data = bytes.ReplaceAll(data, []byte("__MOD_ID__"), []byte(namespace))
			target = filepath.Join(directory, "sources", "senluo", "mod_"+namespace, "generated", name)
		case "ProjectJeiPlugin.java":
			data = bytes.ReplaceAll(data, []byte("__MOD_ID__"), []byte(namespace))
			target = filepath.Join(directory, "jei", "senluo", "mod_"+namespace, "generated", name)
		case "GenerateContent.java":
			target = filepath.Join(directory, "provider", "senluo", "datagen", name)
		case "provider.toml":
			target = filepath.Join(directory, "provider-resources", "META-INF", "mods.toml")
		}
		if err := writeChanged(target, data); err != nil {
			return "", err
		}
	}
	data, err := json.MarshalIndent(storedCatalog{Catalog: content, Forge: plan}, "", "  ")
	if err != nil {
		return "", err
	}
	if len(data) > maxDocument {
		return "", fmt.Errorf("生成的项目内容超过 32 MiB")
	}
	if err := writeChanged(filepath.Join(directory, "catalog.json"), data); err != nil {
		return "", err
	}
	return filepath.Join(directory, "content-init.gradle"), nil
}

func writeChanged(path string, data []byte) error {
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(data, existing) {
		return nil
	}
	return writeAtomic(path, data)
}

func buildPlan(namespace string, content Catalog) (ForgePlan, error) {
	plan := ForgePlan{Documents: make(map[string]json.RawMessage), Textures: make(map[string]string)}
	translations := make(map[string]map[string]string)
	containers := make(map[string]string)
	var brewing []map[string]json.RawMessage
	var shawarma []string
	var oil []string
	itemOutputs := make(map[string]bool)
	fluidOutputs := make(map[string]bool)
	for _, item := range content.Items {
		assets := "assets/" + item.Namespace + "/"
		translationKey := "item." + item.Namespace + "." + strings.ReplaceAll(item.ID, "/", ".")
		for language, name := range map[string]string{"zh_cn": item.Chinese, "en_us": item.English} {
			path := assets + "lang/" + language + ".json"
			if translations[path] == nil {
				translations[path] = make(map[string]string)
			}
			translations[path][translationKey] = name
			if item.Servings > 0 {
				suffix := " Platter"
				if language == "zh_cn" {
					suffix = "拼盘"
				}
				translations[path]["block."+strings.TrimPrefix(translationKey, "item.")+"_platter"] = name + suffix
			}
		}
		if item.Oil {
			oil = append(oil, item.Key())
		}
		containers[item.Key()] = item.Container
		texture := item.Texture
		if texture == "" {
			texture = "data:" + defaultIcons[item.Kind]
		}
		textureFile := assets + item.TexturePath
		if previous := plan.Textures[textureFile]; previous != "" && previous != texture {
			return ForgePlan{}, fmt.Errorf("纹理 %s 被不同图片占用", item.TexturePath)
		}
		plan.Textures[textureFile] = texture
		modelTexture := item.Namespace + ":" + strings.TrimSuffix(strings.TrimPrefix(item.TexturePath, "textures/"), ".png")
		plan.add(assets+"models/item/"+item.ID+".json", map[string]any{
			"parent": "minecraft:item/generated", "textures": map[string]string{"layer0": modelTexture},
		})
		if item.Servings > 0 {
			plan.addPlatter(item, modelTexture)
		}
	}
	if len(oil) > 0 {
		plan.add("data/"+Cookery+"/tags/items/oil.json", map[string]any{"replace": false, "values": oil})
	}
	for _, recipe := range content.Recipes {
		native := nativeRecipe(recipe, containers)
		if id := recipeItemID(native["result"]); resourceID(id) {
			itemOutputs[id] = true
		}
		var recipeType string
		_ = json.Unmarshal(native["type"], &recipeType)
		if recipeType == Tavern+":pressing_tub" {
			var fluid string
			if json.Unmarshal(native["fluid"], &fluid) == nil && resourceID(fluid) {
				fluidOutputs[fluid] = true
			}
		}
		requires := dependencies(recipe, native, namespace)
		if recipe.Machine == Brewing {
			encoded, _ := json.Marshal(requires)
			native["requires"] = encoded
			brewing = append(brewing, native)
			continue
		}
		if recipe.Machine == Shawarma {
			shawarma = append(shawarma, recipe.Key())
		}
		plan.addRecipe("data/"+recipe.Namespace+"/recipes/"+recipe.ID+".json", native, requires)
	}
	if len(shawarma) > 0 {
		for language, labels := range map[string][]string{"zh_cn": {"旋风烤肉塔", "%s 刻"}, "en_us": {"Shawarma Spit", "%s ticks"}} {
			path := "assets/" + namespace + "/lang/" + language + ".json"
			if translations[path] == nil {
				translations[path] = make(map[string]string)
			}
			translations[path]["senluo."+namespace+".jei.shawarma"] = labels[0]
			translations[path]["senluo."+namespace+".jei.duration"] = labels[1]
		}
	}
	for path, translation := range translations {
		plan.add(path, translation)
	}
	plan.add("assets/"+namespace+"/senluo_content.json", map[string]any{
		"items": content.Items, "brewing": brewing, "shawarma": shawarma,
		"jei_item_outputs": slices.Sorted(maps.Keys(itemOutputs)), "jei_fluid_outputs": slices.Sorted(maps.Keys(fluidOutputs)),
	})
	return plan, nil
}

func (plan ForgePlan) add(path string, value any) {
	// All values come from validated structs, raw JSON, and built-in resource definitions.
	plan.Documents[path], _ = json.Marshal(value)
}

func dependencies(recipe Recipe, native map[string]json.RawMessage, namespace string) []string {
	required := append([]string{}, recipe.Requires...)
	if machine := machineFor(recipe.Machine); machine.Dependency != "" && machine.Dependency != "minecraft" && machine.Dependency != "forge" && machine.Dependency != namespace {
		required = append(required, machine.Dependency)
	}
	if recipe.Machine == Custom {
		var serializer string
		_ = json.Unmarshal(native["type"], &serializer)
		mod, _, _ := strings.Cut(serializer, ":")
		if mod != "minecraft" && mod != "forge" && mod != namespace {
			required = append(required, mod)
		}
	}
	// Vanilla recipes can also reference an optional mod's materials or result.
	for _, mod := range []string{Cookery, Tavern} {
		for _, value := range native {
			if bytes.Contains(value, []byte(`"`+mod+":")) || bytes.Contains(value, []byte(`"#`+mod+":")) {
				required = append(required, mod)
				break
			}
		}
	}
	slices.Sort(required)
	return slices.Compact(required)
}

func (plan ForgePlan) addRecipe(path string, native any, requires []string) {
	if len(requires) == 0 {
		plan.add(path, native)
		return
	}
	conditions := make([]map[string]string, 0, len(requires))
	for _, mod := range requires {
		conditions = append(conditions, map[string]string{"type": "forge:mod_loaded", "modid": mod})
	}
	plan.add(path, map[string]any{"type": "forge:conditional", "recipes": []any{map[string]any{
		"conditions": conditions, "recipe": native,
	}}})
}

func (plan ForgePlan) addPlatter(item Item, texture string) {
	key := item.Key() + "_platter"
	assets := "assets/" + item.Namespace + "/"
	model := item.Namespace + ":block/" + item.ID + "_platter"
	plan.add(assets+"blockstates/"+item.ID+"_platter.json", map[string]any{"variants": map[string]any{"": map[string]string{"model": model}}})
	plan.add(assets+"models/item/"+item.ID+"_platter.json", map[string]string{"parent": model})
	faces := func(texture string) map[string]any {
		result := make(map[string]any)
		for _, direction := range []string{"up", "down", "north", "south", "east", "west"} {
			result[direction] = map[string]string{"texture": texture}
		}
		return result
	}
	plan.add(assets+"models/block/"+item.ID+"_platter.json", map[string]any{
		"parent": "minecraft:block/block", "textures": map[string]string{"food": texture, "plate": "minecraft:block/quartz_block_top", "particle": texture},
		"elements": []any{
			map[string]any{"from": []int{2, 0, 2}, "to": []int{14, 1, 14}, "faces": faces("#plate")},
			map[string]any{"from": []int{4, 1, 4}, "to": []int{12, 4, 12}, "faces": faces("#food")},
		},
	})
	ingredients := []any{map[string]string{"item": "minecraft:bowl"}}
	for range item.Servings {
		ingredients = append(ingredients, map[string]string{"item": item.Key()})
	}
	plan.addRecipe("data/"+item.Namespace+"/recipes/"+item.ID+"_platter.json", map[string]any{
		"type": "minecraft:crafting_shapeless", "ingredients": ingredients, "result": map[string]string{"item": key},
	}, []string{Cookery})
}

var defaultIcons = map[string]string{
	"ingredient": pixelIcon([]string{
		".....xx.........", "....xllx...xx...", "....xllx..xlx...", ".....xlx.xlx....",
		"......xxxxxx....", ".....xooox......", "....xooooox.....", "...xooyoox......",
		"...xooyox.......", "..xooyox........", "..xoyox.........", "..xoox..........",
		"..xox...........", "...x............", "................", "................",
	}),
	"dish": pixelIcon([]string{
		"................", "................", "......l...l.....", ".......l.l......",
		".....xxxxxx.....", "...xxyyyyyyxx...", "..xyyllyoooyyx..", ".xyyyoyoyyooyyx.",
		".xxxxxxxxxxxxxx.", "..xccccccccccx..", "..xccccccccccx..", "...xccccccccx...",
		"....xxxxxxxx....", "................", "................", "................",
	}),
	"tool": pixelIcon([]string{
		".............xx.", "............xcx.", "..........xxccx.", ".........xcccxx.",
		"........xccccx..", ".......xccccx...", "......xccccx....", ".....xccccx.....",
		"....xccccx......", "...xxccxx.......", "..xooxx.........", ".xoox...........",
		".xox............", ".xx.............", "................", "................",
	}),
}

func pixelIcon(rows []string) string {
	palette := map[rune]color.NRGBA{
		'x': {41, 46, 39, 255}, 'l': {100, 150, 81, 255}, 'o': {214, 119, 55, 255},
		'y': {242, 169, 81, 255}, 'c': {194, 210, 198, 255},
	}
	icon := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y, row := range rows {
		for x, pixel := range row {
			icon.SetNRGBA(x, y, palette[pixel])
		}
	}
	var buffer bytes.Buffer
	_ = png.Encode(&buffer, icon)
	return base64.StdEncoding.EncodeToString(buffer.Bytes())
}

func DefaultPreviews() map[string]string {
	previews := make(map[string]string, len(defaultIcons))
	for kind, image := range defaultIcons {
		previews[kind] = "data:image/png;base64," + image
	}
	return previews
}
