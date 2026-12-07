package desktop

import (
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"senluo.local/editor/internal/catalog"
)

func TestRecipeTestTargetsUseSavedKeysAndOrder(t *testing.T) {
	content := catalog.Catalog{Recipes: []catalog.Recipe{
		{Namespace: "test_food", ID: "mill/wheat", Name: "磨粉"},
		{Namespace: "test_food", ID: "shawarma", Machine: catalog.Shawarma, Name: "烤肉"},
	}}
	first, second := content.Recipes[0].Key(), content.Recipes[1].Key()
	targets, err := recipeTestTargets(content, "test_food", []string{second, first, second})
	if err != nil || len(targets) != 2 {
		t.Fatalf("targets = %+v, error = %v", targets, err)
	}
	if targets[0].ID != second || targets[0].Category != "test_food:shawarma" ||
		targets[1].ID != first || targets[1].File != "0002-test_food-mill-wheat.png" {
		t.Fatalf("selection changed order, IDs, or recipe category: %+v", targets)
	}
	if _, err := recipeTestTargets(content, "test_food", []string{first, "test_food:deleted"}); err == nil {
		t.Fatal("deleted recipe was not reported")
	}
}

func TestRecipeTestMarksMissingScreenshotWithoutStoppingFollowingResults(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "status"), 0o755); err != nil {
		t.Fatal(err)
	}
	run := &recipeTestRun{directory: dir, targets: []recipeTestTarget{
		{ID: "test_food:first", File: "first.png"},
		{ID: "test_food:second", File: "second.png"},
		{ID: "test_food:later", File: "later.png"},
	}}
	for _, target := range run.targets[:2] {
		data, err := json.Marshal(recipeTestOutcome{ID: target.ID, Category: "minecraft:crafting"})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "status", target.File+".json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	file, err := os.Create(filepath.Join(dir, "second.png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(file, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	if closeErr := file.Close(); err != nil || closeErr != nil {
		t.Fatalf("writing fixture PNG: %v / %v", err, closeErr)
	}
	results := run.snapshot(true).Results
	if results[0].Status != "failed" || results[1].Status != "passed" || results[2].Status != "running" {
		t.Fatalf("unexpected batch status: %+v", results)
	}
	if run.complete() || run.snapshot(false).Results[2].Status != "failed" {
		t.Fatal("interrupted batch reported success")
	}
}
