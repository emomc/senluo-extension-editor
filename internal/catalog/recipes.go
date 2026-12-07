package catalog

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"strings"
)

const (
	Cookery  = "kaleidoscope_cookery"
	Tavern   = "kaleidoscope_tavern"
	Shawarma = "senluo:shawarma"
	Brewing  = "senluo:brewing"
	Custom   = "senluo:custom"
)

type Field struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	Optional bool   `json:"optional,omitempty"`
	Default  any    `json:"default,omitempty"`
}

type Machine struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Group      string  `json:"group"`
	Dependency string  `json:"dependency,omitempty"`
	Serializer string  `json:"serializer"`
	Fields     []Field `json:"fields"`
}

func field(key, label, kind string) Field {
	return Field{Key: key, Label: label, Kind: kind}
}

func defaultField(key, label, kind string, value any) Field {
	return Field{Key: key, Label: label, Kind: kind, Default: value}
}

func optionalField(key, label, kind string) Field {
	return Field{Key: key, Label: label, Kind: kind, Optional: true}
}

func machines() []Machine {
	input := field("ingredient", "原料", "ingredient")
	inputs := field("ingredients", "原料", "ingredients")
	result := field("result", "产出", "stack")
	carrier := optionalField("carrier", "盛放容器", "ingredient")
	stir := defaultField("stir_fry_count", "翻炒次数", "integer", 3)
	potTime := defaultField("time", "烹饪时间（刻）", "integer", 200)
	stockpot := []Field{
		inputs, result, carrier,
		optionalField("empty_carrier", "无需容器取出", "boolean"),
		defaultField("soup_base", "汤底", "id", "minecraft:water"),
		defaultField("time", "烹饪时间（刻）", "integer", 300),
		defaultField("cooking_texture", "烹饪中汤面", "id", Cookery+":stockpot/default_cooking"),
		defaultField("finished_texture", "完成后汤面", "id", Cookery+":stockpot/default_finished"),
		defaultField("cooking_bubble_color", "烹饪中气泡颜色（RGB）", "integer", 16772291),
		defaultField("finished_bubble_color", "完成后气泡颜色（RGB）", "integer", 16034443),
	}
	cooking := func(ticks int) []Field {
		return []Field{input, field("result", "产出物品", "id"), defaultField("experience", "经验", "decimal", 0.0), defaultField("cookingtime", "烹饪时间（刻）", "integer", ticks)}
	}
	return []Machine{
		{"minecraft:crafting_shaped", "工作台 · 有序", "原版", "", "minecraft:crafting_shaped", []Field{field("pattern", "合成图案", "pattern"), field("key", "图案中的原料", "key"), result}},
		{"minecraft:crafting_shapeless", "工作台 · 无序", "原版", "", "minecraft:crafting_shapeless", []Field{inputs, result}},
		{"minecraft:smelting", "熔炉", "原版", "", "minecraft:smelting", cooking(200)},
		{"minecraft:blasting", "高炉", "原版", "", "minecraft:blasting", cooking(100)},
		{"minecraft:smoking", "烟熏炉", "原版", "", "minecraft:smoking", cooking(100)},
		{"minecraft:campfire_cooking", "营火", "原版", "", "minecraft:campfire_cooking", cooking(600)},
		{Brewing, "酿造台", "原版", "", Brewing, []Field{field("input", "底料", "ingredient"), input, result}},
		{"minecraft:stonecutting", "切石机", "原版", "", "minecraft:stonecutting", []Field{input, field("result", "产出物品", "id"), defaultField("count", "产出数量", "integer", 1)}},
		{"minecraft:smithing_transform", "锻造台", "原版", "", "minecraft:smithing_transform", []Field{field("template", "锻造模板", "ingredient"), field("base", "基底", "ingredient"), field("addition", "添加材料", "ingredient"), result}},
		{Cookery + ":pot", "炒锅", "森罗物语：厨房", Cookery, Cookery + ":pot", []Field{inputs, result, carrier, stir, potTime}},
		{Cookery + ":flex_pot", "炒锅 · 弹性配方", "森罗物语：厨房", Cookery, Cookery + ":flex_pot", []Field{inputs, result, carrier, stir, potTime}},
		{Cookery + ":stockpot", "汤锅", "森罗物语：厨房", Cookery, Cookery + ":stockpot", stockpot},
		{Cookery + ":flex_stockpot", "汤锅 · 弹性配方", "森罗物语：厨房", Cookery, Cookery + ":flex_stockpot", stockpot},
		{Cookery + ":steamer", "蒸笼", "森罗物语：厨房", Cookery, Cookery + ":steamer", []Field{input, result, defaultField("cook_tick", "蒸制时间（刻）", "integer", 1200)}},
		{Cookery + ":teapot", "茶壶", "森罗物语：厨房", Cookery, Cookery + ":teapot", []Field{input, result, defaultField("tea_fluid", "茶汤流体", "id", "minecraft:water"), defaultField("ingredient_count", "投料数量", "integer", 1), defaultField("time", "煮茶时间（刻）", "integer", 240)}},
		{Cookery + ":millstone", "石磨", "森罗物语：厨房", Cookery, Cookery + ":millstone", []Field{input, result}},
		{Cookery + ":chopping_board", "菜板", "森罗物语：厨房", Cookery, Cookery + ":chopping_board", []Field{input, result, defaultField("cut_count", "切制次数", "integer", 4), optionalField("model_id", "切制时模型 ID", "id")}},
		{Shawarma, "旋风烤肉塔", "森罗物语：厨房", Cookery, "minecraft:campfire_cooking", cooking(600)},
		{Cookery + ":rice_bowl", "盖饭", "森罗物语：厨房", Cookery, Cookery + ":rice_bowl", []Field{input, result, defaultField("category", "合成分类", "text", "misc")}},
		{Tavern + ":pressing_tub", "果盆", "森罗物语：酒馆", Tavern, Tavern + ":pressing_tub", []Field{input, field("fluid", "产出流体", "id"), defaultField("fluid_amount", "产出流体量（mB）", "integer", 125)}},
		{Tavern + ":barrel", "酒桶 · 分阶段发酵", "森罗物语：酒馆", Tavern, Tavern + ":barrel", []Field{optionalField("ingredients", "添加材料", "ingredients"), field("fluid", "发酵液", "id"), defaultField("carrier", "取酒容器", "ingredient", map[string]string{"item": Tavern + ":empty_bottle"}), result, defaultField("unit_time", "每阶段时间（刻）", "integer", 2400)}},
		{Tavern + ":shaker", "雪克杯", "森罗物语：酒馆", Tavern, Tavern + ":shaker", []Field{inputs, result}},
		{Custom, "原生配方 JSON", "自定义", "", Custom, []Field{field("type", "配方序列化器 ID", "id")}},
	}
}

// Machines appends new serializers discovered in the installed mod JARs. Known serializers keep their typed forms.
func Machines(jars []string) []Machine {
	result := machines()
	known := make(map[string]bool, len(result))
	for _, machine := range result {
		known[machine.ID] = true
	}
	for _, jar := range jars {
		archive, err := zip.OpenReader(jar)
		if err != nil {
			continue
		}
		for _, entry := range archive.File {
			path := strings.Split(entry.Name, "/")
			if len(path) < 4 || path[0] != "data" || path[2] != "recipes" || !strings.HasSuffix(entry.Name, ".json") || entry.UncompressedSize64 > 64*1024 {
				continue
			}
			file, err := entry.Open()
			if err != nil {
				continue
			}
			var native struct {
				Type string `json:"type"`
			}
			err = json.NewDecoder(io.LimitReader(file, 64*1024)).Decode(&native)
			file.Close()
			if err != nil || !resourceID(native.Type) || known[native.Type] {
				continue
			}
			mod, name, _ := strings.Cut(native.Type, ":")
			if mod != Cookery && mod != Tavern {
				continue
			}
			known[native.Type] = true
			result = append(result, Machine{ID: native.Type, Name: name, Group: "已安装的原生配方", Dependency: mod, Serializer: native.Type, Fields: []Field{}})
		}
		archive.Close()
	}
	return result
}

func machineFor(id string) Machine {
	for _, machine := range machines() {
		if machine.ID == id {
			return machine
		}
	}
	mod, _, _ := strings.Cut(id, ":")
	return Machine{ID: id, Serializer: id, Dependency: mod}
}

func normalizeRecipe(recipe *Recipe) error {
	if issues := normalizeRecipeFields(recipe, false); len(issues) != 0 {
		return errors.New(issues[0].Message)
	}
	return nil
}

func normalizeRecipeFields(recipe *Recipe, visualDraft bool) []RecipeIssue {
	recipe.Namespace = strings.TrimSpace(recipe.Namespace)
	recipe.ID = strings.TrimSpace(recipe.ID)
	recipe.Name = strings.TrimSpace(recipe.Name)
	if recipe.Name == "" {
		recipe.Name = recipe.ID
	}
	var issues []RecipeIssue
	if !resourceID(recipe.Namespace+":recipe") || reservedNamespace(recipe.Namespace) {
		issues = append(issues, recipeProblem("namespace", "请填写有效的项目命名空间"))
	}
	if !localPath(recipe.ID) {
		issues = append(issues, recipeProblem("id", "请填写有效的配方 ID"))
	}
	if !resourceID(recipe.Machine) {
		issues = append(issues, recipeProblem("machine", "请选择有效的加工方式"))
	}
	if recipe.Fields == nil {
		return append(issues, recipeProblem("", "请填写配方字段"))
	}
	for _, dependency := range recipe.Requires {
		if !namespacePattern.MatchString(dependency) {
			issues = append(issues, recipeProblem("requires", fmt.Sprintf("依赖模组 ID 无效：%s", dependency)))
		}
	}
	machine := machineFor(recipe.Machine)
	badShape := false
	for _, field := range machine.Fields {
		value := recipe.Fields[field.Key]
		if missingRecipeValue(value) {
			if field.Default != nil {
				value, _ = json.Marshal(field.Default)
				recipe.Fields[field.Key] = value
			} else if field.Optional {
				delete(recipe.Fields, field.Key)
				continue
			} else {
				issues = append(issues, recipeProblem(field.Key, "请填写"+field.Label))
				badShape = badShape || field.Kind == "pattern" || field.Kind == "key"
				continue
			}
		}
		if field.Kind == "ingredients" {
			issues = append(issues, recipeIngredientListProblems(machine.ID, field, value, visualDraft)...)
			continue
		}
		if !validField(field, value) {
			issue := recipeProblem(field.Key, fmt.Sprintf("%s的格式或数值无效", field.Label))
			if field.Kind == "stack" {
				issue = recipeStackProblem(field, value)
			} else if field.Key == "count" {
				issue.Part = "count"
				issue.Message = "产出数量须为 1–64 的整数"
			}
			issues = append(issues, issue)
		}
	}
	if recipe.Machine == "minecraft:crafting_shaped" && !badShape && !validShaped(recipe.Fields) {
		issues = append(issues, recipeProblem("pattern", "合成图案须有原料，且为 1–3 行等宽字符"))
	}
	return issues
}

func recipeIngredientListProblems(machine string, field Field, value json.RawMessage, visualDraft bool) []RecipeIssue {
	var list []json.RawMessage
	if json.Unmarshal(value, &list) != nil {
		return []RecipeIssue{recipeProblem(field.Key, field.Label+"须为原料列表")}
	}
	var issues []RecipeIssue
	filled := 0
	for index, ingredient := range list {
		if visualDraft && missingRecipeValue(ingredient) {
			continue
		}
		filled++
		if !validIngredient(ingredient) {
			issue := recipeProblem(field.Key, fmt.Sprintf("第 %d 格的物品或标签 ID 无效", index+1))
			issue.Index = &index
			issues = append(issues, issue)
		}
	}
	if filled == 0 && !field.Optional {
		issues = append(issues, recipeProblem(field.Key, "至少放入一个原料"))
	}
	if machine == "minecraft:crafting_shapeless" && filled > 9 {
		issues = append(issues, recipeProblem(field.Key, "工作台的无序配方最多使用 9 格材料"))
	} else if filled > 64 {
		issues = append(issues, recipeProblem(field.Key, field.Label+"最多可有 64 项"))
	}
	return issues
}

func recipeStackProblem(field Field, value json.RawMessage) RecipeIssue {
	var stack struct {
		Item string `json:"item"`
	}
	if json.Unmarshal(value, &stack) != nil || !resourceID(stack.Item) {
		return recipeProblem(field.Key, field.Label+"的物品 ID 无效")
	}
	issue := recipeProblem(field.Key, "产出数量须为 1–64 的整数")
	issue.Part = "count"
	return issue
}

func validField(field Field, value json.RawMessage) bool {
	switch field.Kind {
	case "id", "text":
		var s string
		return json.Unmarshal(value, &s) == nil && (field.Kind == "id" && resourceID(s) || field.Kind == "text" && strings.TrimSpace(s) != "")
	case "ingredient":
		return validIngredient(value)
	case "stack":
		var result struct {
			Item  string `json:"item"`
			Count *int   `json:"count"`
		}
		return json.Unmarshal(value, &result) == nil && resourceID(result.Item) && (result.Count == nil || *result.Count > 0 && *result.Count <= 64)
	case "integer":
		var i int
		if json.Unmarshal(value, &i) != nil {
			return false
		}
		switch field.Key {
		case "count", "ingredient_count":
			return i >= 1 && i <= 64
		case "cooking_bubble_color", "finished_bubble_color":
			return i >= 0 && i <= 0xffffff
		case "stir_fry_count":
			return i >= 0
		default:
			return i > 0
		}
	case "decimal":
		var number float64
		return json.Unmarshal(value, &number) == nil && number >= 0 && number <= 10000
	case "boolean":
		return string(value) == "true" || string(value) == "false"
	default:
		return json.Valid(value)
	}
}

func validIngredient(value json.RawMessage) bool {
	var single map[string]json.RawMessage
	if json.Unmarshal(value, &single) == nil && len(single) > 0 {
		for _, key := range []string{"item", "tag", "type"} {
			var id string
			if raw, ok := single[key]; ok {
				return json.Unmarshal(raw, &id) == nil && resourceID(id)
			}
		}
		return false
	}
	var options []json.RawMessage
	if json.Unmarshal(value, &options) != nil || len(options) == 0 {
		return false
	}
	for _, option := range options {
		if len(option) == 0 || option[0] != '{' || !validIngredient(option) {
			return false
		}
	}
	return true
}

func validShaped(fields map[string]json.RawMessage) bool {
	var pattern []string
	var keys map[string]json.RawMessage
	if json.Unmarshal(fields["pattern"], &pattern) != nil || json.Unmarshal(fields["key"], &keys) != nil || len(pattern) == 0 || len(pattern) > 3 || len(pattern[0]) == 0 || len(pattern[0]) > 3 {
		return false
	}
	used := make(map[string]bool)
	for _, row := range pattern {
		if len(row) != len(pattern[0]) {
			return false
		}
		for _, character := range row {
			if character != ' ' {
				used[string(character)] = true
			}
		}
	}
	if len(used) == 0 || len(used) != len(keys) {
		return false
	}
	for symbol := range used {
		if !validIngredient(keys[symbol]) {
			return false
		}
	}
	return true
}

func nativeRecipe(recipe Recipe, itemContainers map[string]string) map[string]json.RawMessage {
	native := maps.Clone(recipe.Fields)
	machine := machineFor(recipe.Machine)
	if machine.ID != Custom {
		native["type"], _ = json.Marshal(machine.Serializer)
	}
	if machine.ID == Cookery+":chopping_board" && native["model_id"] == nil {
		var input struct {
			Item string `json:"item"`
		}
		_ = json.Unmarshal(native["ingredient"], &input)
		if input.Item == "" {
			input.Item = "minecraft:air"
		}
		native["model_id"], _ = json.Marshal(input.Item)
	}
	switch machine.ID {
	case Cookery + ":pot", Cookery + ":flex_pot", Cookery + ":stockpot", Cookery + ":flex_stockpot":
		if native["carrier"] != nil || string(native["empty_carrier"]) == "true" {
			break
		}
		var output struct {
			Item string `json:"item"`
		}
		_ = json.Unmarshal(native["result"], &output)
		if container := itemContainers[output.Item]; container != "" {
			native["carrier"], _ = json.Marshal(map[string]string{"item": container})
		}
	}
	return native
}
