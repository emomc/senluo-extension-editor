package catalog

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestRecipeCheckLocatesDraftProblems(t *testing.T) {
	palette := OpenPalette([]PalettePack{{Namespace: "minecraft", Items: map[string]string{"wheat": ""}}}, nil)
	recipe := Recipe{Namespace: "check_test", ID: "mix", Machine: "minecraft:crafting_shapeless",
		Requires: []string{"external_mod"}, Fields: map[string]json.RawMessage{
			"ingredients": json.RawMessage(`[null,{"item":"minecraft:not_wheat"},null,{"item":"minecraft:wheat"}]`),
			"result":      json.RawMessage(`{"item":"check_test:flour","count":65}`),
		}}
	items := []Item{{Namespace: "check_test", ID: "flour"}}
	issues := InspectRecipe(recipe, true, "check_test", items, palette, nil)
	if len(issues) != 3 {
		t.Fatalf("unexpected problems: %#v", issues)
	}
	if !slices.ContainsFunc(issues, func(issue RecipeIssue) bool {
		return issue.Field == "ingredients" && issue.Index != nil && *issue.Index == 1 && issue.Level == "error"
	}) {
		t.Fatalf("missing original slot index: %#v", issues)
	}
	if !slices.ContainsFunc(issues, func(issue RecipeIssue) bool {
		return issue.Field == "result" && issue.Part == "count" && issue.Level == "error"
	}) || !slices.ContainsFunc(issues, func(issue RecipeIssue) bool {
		return issue.Field == "dependency" && issue.Level == "warning" && strings.Contains(issue.Message, "external_mod")
	}) {
		t.Fatalf("missing output quantity or dependency problem: %#v", issues)
	}

	recipe.Fields["ingredients"] = json.RawMessage(`[null,null,{"item":"minecraft:wheat"}]`)
	recipe.Fields["result"] = json.RawMessage(`{"item":"check_test:flour","count":2}`)
	recipe.Requires = nil
	if issues := InspectRecipe(recipe, true, "check_test", items, palette, nil); len(issues) != 0 {
		t.Fatalf("unused grid cells must not be reported: %#v", issues)
	}
	if err := normalizeRecipe(&recipe); err == nil {
		t.Fatal("the saved recipe must still contain a compact ingredient list")
	}
}

func TestRecipeCheckUsesGeneratedPlatterAndWarnsForExternalIDs(t *testing.T) {
	palette := OpenPalette(nil, nil)
	recipe := Recipe{Namespace: "check_test", ID: "mix", Machine: "minecraft:crafting_shapeless", Fields: map[string]json.RawMessage{
		"ingredients": json.RawMessage(`[{"item":"my_other_mod:flour"}]`),
		"result":      json.RawMessage(`{"item":"check_test:dish_platter"}`),
	}}
	items := []Item{{Namespace: "check_test", ID: "dish", Servings: 2}}
	issues := InspectRecipe(recipe, false, "check_test", items, palette, nil)
	if len(issues) != 1 || issues[0].Level != "warning" || !strings.Contains(issues[0].Message, "my_other_mod:flour") {
		t.Fatalf("unexpected problems for external ingredient and generated platter: %#v", issues)
	}
}
