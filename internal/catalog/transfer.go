package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"html/template"
	"path/filepath"
	"strings"
)

type catalogDocument struct {
	Catalog
	Textures map[string][]byte `json:"textures,omitempty"`
}

func Import(root, namespace, path string, current Catalog) (Catalog, error) {
	data, err := readLimit(path, maxDocument)
	if err != nil {
		return Catalog{}, err
	}
	var header struct {
		Version int    `json:"version"`
		Type    string `json:"type"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return Catalog{}, fmt.Errorf("导入文件不是有效的 JSON：%w", err)
	}
	document := catalogDocument{Catalog: Empty()}
	if header.Version != 0 {
		if err := json.Unmarshal(data, &document); err != nil {
			return Catalog{}, err
		}
	} else if resourceID(header.Type) {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			return Catalog{}, err
		}
		id := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		document.Recipes = []Recipe{{Namespace: namespace, ID: id, Name: id, Machine: header.Type, Fields: fields}}
	} else {
		return Catalog{}, errors.New("请选择编辑器导出的模板 JSON 或原生配方 JSON")
	}
	if err := Validate(&document.Catalog); err != nil {
		return Catalog{}, err
	}
	merged, err := merge(current, document.Catalog)
	if err != nil {
		return Catalog{}, err
	}
	for id, texture := range document.Textures {
		if id != fmt.Sprintf("%x", sha256.Sum256(texture)) {
			return Catalog{}, errors.New("导入模板的纹理校验失败")
		}
		if _, err := storeTexture(root, texture); err != nil {
			return Catalog{}, err
		}
	}
	return Save(root, namespace, current, merged)
}

func ImportExample(root, namespace string, current Catalog) (Catalog, error) {
	merged, err := merge(current, Example(namespace))
	if err != nil {
		return Catalog{}, err
	}
	return Save(root, namespace, current, merged)
}

func merge(current Catalog, extra Catalog) (Catalog, error) {
	merged := current
	merged.Items = append(append([]Item{}, current.Items...), extra.Items...)
	merged.Recipes = append(append([]Recipe{}, current.Recipes...), extra.Recipes...)
	merged.Folders = append(append([]Folder{}, current.Folders...), extra.Folders...)
	return merged, Validate(&merged)
}

func Example(namespace string) Catalog {
	content := Empty()
	content.Folders = []Folder{
		{ID: "example_items", Kind: "items", Name: "田园食材"},
		{ID: "example_recipes", Kind: "recipes", Name: "田园配方"},
	}
	content.Items = []Item{
		{Namespace: namespace, ID: "garden_herb", Kind: "ingredient", Chinese: "田园香草", English: "Garden Herb", Stack: 64, Tab: "minecraft:ingredients", Folder: "example_items", Oil: true},
		{Namespace: namespace, ID: "garden_soup", Kind: "dish", Chinese: "田园香草汤", English: "Garden Herb Soup", Stack: 16, Tab: "minecraft:food_and_drinks", Folder: "example_items", Container: "minecraft:bowl", Servings: 4, Food: &Food{
			Nutrition: 6, Saturation: 0.65, Ticks: 32, Sound: "minecraft:entity.generic.eat",
			Effects: []Effect{{ID: Cookery + ":flatulence", Duration: 240, Amplifier: 0, Probability: 1}},
		}},
	}
	content.Recipes = []Recipe{
		{Namespace: namespace, ID: "garden_herb", Name: "田园香草", Folder: "example_recipes", Machine: "minecraft:crafting_shapeless", Fields: recipeFields(map[string]any{
			"ingredients": []any{map[string]string{"item": "minecraft:wheat"}},
			"result":      map[string]string{"item": namespace + ":garden_herb"},
		})},
		{Namespace: namespace, ID: "garden_soup", Name: "田园香草汤", Folder: "example_recipes", Machine: Cookery + ":stockpot", Fields: recipeFields(map[string]any{
			"ingredients": []any{map[string]string{"item": namespace + ":garden_herb"}, map[string]string{"item": "minecraft:carrot"}},
			"result":      map[string]string{"item": namespace + ":garden_soup"},
		})},
		{Namespace: namespace, ID: "garden_juice", Name: "香草榨汁", Folder: "example_recipes", Machine: Tavern + ":pressing_tub", Fields: recipeFields(map[string]any{
			"ingredient": map[string]string{"item": namespace + ":garden_herb"}, "fluid": Tavern + ":grape_juice",
		})},
	}
	return content
}

func recipeFields(fields map[string]any) map[string]json.RawMessage {
	values := make(map[string]json.RawMessage, len(fields))
	for key, value := range fields {
		values[key], _ = json.Marshal(value)
	}
	return values
}

func Export(root, projectName, destination, format string, content Catalog) error {
	var data []byte
	var err error
	switch format {
	case "json":
		document := catalogDocument{Catalog: content, Textures: make(map[string][]byte)}
		document.Revision = 0
		for _, item := range content.Items {
			if item.Texture == "" || document.Textures[item.Texture] != nil {
				continue
			}
			document.Textures[item.Texture], err = readLimit(texturePath(root, item.Texture), maxTexture)
			if err != nil {
				return err
			}
		}
		data, err = json.MarshalIndent(document, "", "  ")
		if len(data) > maxDocument {
			return errors.New("模板导出超过 32 MiB，请缩小纹理后重试")
		}
	case "md":
		data = []byte(markdown(projectName, content))
	case "html":
		var buffer bytes.Buffer
		err = catalogHTML.Execute(&buffer, tableData(projectName, content))
		data = buffer.Bytes()
	default:
		return errors.New("无法识别导出格式")
	}
	if err != nil {
		return err
	}
	return writeAtomic(destination, data)
}

type contentTables struct {
	Name          string
	ItemHeaders   []string
	RecipeHeaders []string
	Items         [][]string
	Recipes       [][]string
}

func tableData(name string, content Catalog) contentTables {
	tables := contentTables{
		Name: name, ItemHeaders: []string{"注册名", "中文名", "英文名", "类型", "文件夹", "堆叠", "食物属性"},
		RecipeHeaders: []string{"配方 ID", "名称", "加工方式", "文件夹", "配方数据"},
	}
	folderNames := map[string]string{"": "未分类"}
	for _, folder := range content.Folders {
		folderNames[folder.ID] = folder.Name
	}
	kinds := map[string]string{"ingredient": "食材", "dish": "菜品", "tool": "厨具"}
	containers := map[string]string{}
	for _, item := range content.Items {
		containers[item.Key()] = item.Container
		food := ""
		if item.Food != nil {
			food = fmt.Sprintf("饥饿值 %d，饱和度 %g，食用 %d 刻", item.Food.Nutrition, item.Food.Saturation, item.Food.Ticks)
		}
		tables.Items = append(tables.Items, []string{item.Key(), item.Chinese, item.English, kinds[item.Kind], folderNames[item.Folder], fmt.Sprint(item.Stack), food})
	}
	for _, recipe := range content.Recipes {
		machine := machineFor(recipe.Machine)
		label := machine.Name
		if label == "" {
			label = recipe.Machine
		}
		native, _ := json.Marshal(nativeRecipe(recipe, containers))
		tables.Recipes = append(tables.Recipes, []string{recipe.Key(), recipe.Name, label, folderNames[recipe.Folder], string(native)})
	}
	return tables
}

func markdown(name string, content Catalog) string {
	tables := tableData(name, content)
	var text strings.Builder
	clean := strings.NewReplacer("|", "\\|", "\n", " ", "\r", " ", "[", "\\[", "]", "\\]", "`", "\\`")
	row := func(cells []string) {
		text.WriteString("|")
		for _, cell := range cells {
			fmt.Fprintf(&text, " %s |", clean.Replace(html.EscapeString(cell)))
		}
		text.WriteString("\n")
	}
	writeTable := func(title string, headers []string, rows [][]string) {
		fmt.Fprintf(&text, "\n## %s\n\n", title)
		row(headers)
		text.WriteString("|" + strings.Repeat(" --- |", len(headers)) + "\n")
		for _, cells := range rows {
			row(cells)
		}
	}
	fmt.Fprintf(&text, "# %s\n", clean.Replace(html.EscapeString(name)))
	writeTable("物品", tables.ItemHeaders, tables.Items)
	writeTable("配方", tables.RecipeHeaders, tables.Recipes)
	return text.String()
}

var catalogHTML = template.Must(template.New("catalog").Parse(`<!doctype html>
<html lang="zh-CN"><meta charset="utf-8"><title>{{.Name}}</title>
<style>body{margin:36px auto;padding:0 20px;max-width:1200px;font:15px system-ui;color:#253329}table{border-collapse:collapse;width:100%}td,th{border-bottom:1px solid #dce5de;padding:8px;text-align:left;vertical-align:top;overflow-wrap:anywhere}th{background:#edf4ee}td:last-child{max-width:420px}</style>
<h1>{{.Name}}</h1>
<h2>物品</h2><table><thead><tr>{{range .ItemHeaders}}<th>{{.}}</th>{{end}}</tr></thead><tbody>{{range .Items}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</tbody></table>
<h2>配方</h2><table><thead><tr>{{range .RecipeHeaders}}<th>{{.}}</th>{{end}}</tr></thead><tbody>{{range .Recipes}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</tbody></table>
</html>`))
