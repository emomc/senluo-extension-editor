package catalog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

type RecipeIssue struct {
	Field   string `json:"field"`
	Part    string `json:"part,omitempty"`
	Index   *int   `json:"index,omitempty"`
	Symbol  string `json:"symbol,omitempty"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

func recipeProblem(field, message string) RecipeIssue {
	return RecipeIssue{Field: field, Level: "error", Message: message}
}

func missingRecipeValue(value json.RawMessage) bool {
	return len(value) == 0 || bytes.Equal(bytes.TrimSpace(value), []byte("null"))
}

// InspectRecipe uses the same field checks and dependency resolution as Forge export.
func InspectRecipe(recipe Recipe, visualDraft bool, namespace string, items []Item, palette *Palette, loadedMods map[string]bool) []RecipeIssue {
	recipe.Fields = maps.Clone(recipe.Fields)
	issues := append([]RecipeIssue{}, normalizeRecipeFields(&recipe, visualDraft)...)
	if recipe.Fields == nil {
		return issues
	}
	containers := make(map[string]string, len(items))
	for _, item := range items {
		containers[item.Key()] = item.Container
		if item.Servings > 0 {
			containers[item.Key()+"_platter"] = ""
		}
	}
	native := nativeRecipe(recipe, containers)
	for _, mod := range dependencies(recipe, native, namespace) {
		if namespacePattern.MatchString(mod) && mod != "minecraft" && mod != "forge" && mod != namespace && !loadedMods[mod] {
			issues = append(issues, RecipeIssue{Field: "dependency", Level: "warning",
				Message: fmt.Sprintf("测试环境缺少依赖模组 %s，此配方会跳过加载", mod)})
		}
	}
	if palette == nil {
		return issues
	}

	check := func(location RecipeIssue, kind, id string) {
		if !resourceID(id) {
			return // Already covered by the structural checks.
		}
		key := id
		if kind == "tag" {
			key = "#" + id
		}
		if _, exists := palette.byKey[paletteKey{key, kind}]; exists {
			return
		}
		if kind == "item" {
			if _, exists := containers[id]; exists {
				return
			}
		}
		mod, _, _ := strings.Cut(id, ":")
		location.Level = "warning"
		location.Message = "测试资源库中找不到 " + key
		if kind == "item" && (mod == "minecraft" || mod == Cookery || mod == Tavern) {
			location.Level = "error"
			location.Message = "未知物品 ID " + id
		}
		issues = append(issues, location)
	}
	for _, field := range machineFor(recipe.Machine).Fields {
		value := native[field.Key]
		location := RecipeIssue{Field: field.Key}
		switch field.Kind {
		case "ingredient":
			checkIngredientReferences(value, func(kind, id string) { check(location, kind, id) })
		case "ingredients":
			var list []json.RawMessage
			if json.Unmarshal(value, &list) == nil {
				for index, entry := range list {
					location.Index = &index
					checkIngredientReferences(entry, func(kind, id string) { check(location, kind, id) })
				}
			}
		case "key":
			var keys map[string]json.RawMessage
			if json.Unmarshal(value, &keys) == nil {
				for _, symbol := range slices.Sorted(maps.Keys(keys)) {
					location.Symbol = symbol
					checkIngredientReferences(keys[symbol], func(kind, id string) { check(location, kind, id) })
				}
			}
		case "stack":
			check(location, "item", recipeItemID(value))
		case "id":
			var id string
			if json.Unmarshal(value, &id) != nil {
				continue
			}
			switch field.Key {
			case "result":
				check(location, "item", id)
			case "fluid", "soup_base", "tea_fluid":
				check(location, "fluid", id)
			}
		}
	}
	if recipe.Machine == Cookery+":millstone" {
		conflicts := make(map[string]bool)
		checkIngredientReferences(native["ingredient"], func(kind, id string) {
			if other := palette.millstoneInputs[id]; kind == "item" && other != "" {
				conflicts[other] = true
			}
		})
		for _, other := range slices.Sorted(maps.Keys(conflicts)) {
			issues = append(issues, RecipeIssue{Field: "ingredient", Level: "warning", Message: "与内置石磨配方 " + other + " 的原料重叠，游戏可能选中其中一条"})
		}
	}
	return issues
}

func recipeItemID(value json.RawMessage) string {
	var id string
	if json.Unmarshal(value, &id) == nil {
		return id
	}
	var stack struct {
		Item string `json:"item"`
	}
	_ = json.Unmarshal(value, &stack)
	return stack.Item
}

func checkIngredientReferences(value json.RawMessage, visit func(kind, id string)) {
	var alternatives []json.RawMessage
	if json.Unmarshal(value, &alternatives) == nil {
		for _, ingredient := range alternatives {
			checkIngredientReferences(ingredient, visit)
		}
		return
	}
	var fields struct {
		Item       string            `json:"item"`
		Tag        string            `json:"tag"`
		Children   []json.RawMessage `json:"children"`
		Base       json.RawMessage   `json:"base"`
		Subtracted json.RawMessage   `json:"subtracted"`
	}
	if json.Unmarshal(value, &fields) != nil {
		return
	}
	visit("item", fields.Item)
	visit("tag", fields.Tag)
	for _, child := range fields.Children {
		checkIngredientReferences(child, visit)
	}
	checkIngredientReferences(fields.Base, visit)
	checkIngredientReferences(fields.Subtracted, visit)
}
