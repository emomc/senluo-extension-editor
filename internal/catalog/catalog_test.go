package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveForgePlansNativeRecipesAndProtectsRevision(t *testing.T) {
	root := t.TempDir()
	initial := Empty()
	updated, err := Save(root, "garden_demo", initial, Example("garden_demo"))
	if err != nil {
		t.Fatal(err)
	}
	if updated.Revision != 1 {
		t.Fatalf("saved revision = %d", updated.Revision)
	}
	if _, err := Save(root, "garden_demo", updated, initial); err == nil {
		t.Fatal("a stale save must be rejected")
	}
	file, err := os.ReadFile(filepath.Join(root, Directory, "catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	var stored storedCatalog
	if err := json.Unmarshal(file, &stored); err != nil {
		t.Fatal(err)
	}
	if len(stored.Items) != 2 || len(stored.Recipes) != 3 || len(stored.Forge.Textures) != 2 {
		t.Fatalf("the stored content is incomplete: %#v", stored.Catalog)
	}
	var recipe struct {
		Type    string `json:"type"`
		Recipes []struct {
			Conditions []map[string]string `json:"conditions"`
			Recipe     struct {
				Type    string            `json:"type"`
				Carrier map[string]string `json:"carrier"`
			} `json:"recipe"`
		} `json:"recipes"`
	}
	if err := json.Unmarshal(stored.Forge.Documents["data/garden_demo/recipes/garden_soup.json"], &recipe); err != nil {
		t.Fatal(err)
	}
	if recipe.Type != "forge:conditional" || len(recipe.Recipes) != 1 || len(recipe.Recipes[0].Conditions) != 1 ||
		recipe.Recipes[0].Conditions[0]["modid"] != Cookery || recipe.Recipes[0].Recipe.Type != Cookery+":stockpot" || recipe.Recipes[0].Recipe.Carrier["item"] != "minecraft:bowl" {
		t.Fatalf("invalid optional stockpot recipe: %#v", recipe)
	}
}

func TestRejectInvalidIDsAndFolderReferences(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*Catalog)
	}{
		{"file traversal", func(content *Catalog) { content.Items[0].ID = "item/../another" }},
		{"duplicate item", func(content *Catalog) { content.Items = append(content.Items, content.Items[0]) }},
		{"cross-category folder", func(content *Catalog) { content.Recipes[0].Folder = "example_items" }},
		{"texture traversal", func(content *Catalog) { content.Items[0].TexturePath = "textures/item/../../pack.png" }},
		{"invalid ingredient", func(content *Catalog) { content.Recipes[0].Fields["ingredients"] = json.RawMessage(`[1]`) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			content := Example("garden_demo")
			test.edit(&content)
			if err := Validate(&content); err == nil {
				t.Fatal("invalid catalog was accepted")
			}
		})
	}
}

func TestTemplateRoundTripAndHTMLEscaping(t *testing.T) {
	root, target := t.TempDir(), t.TempDir()
	initial := Example("garden_demo")
	initial.Items[0].Chinese = `<script>alert("sample")</script>`
	saved, err := Save(root, "garden_demo", Empty(), initial)
	if err != nil {
		t.Fatal(err)
	}
	templatePath := filepath.Join(root, "template.json")
	if err := Export(root, "Example", templatePath, "json", saved); err != nil {
		t.Fatal(err)
	}
	imported, err := Import(target, "garden_demo", templatePath, Empty())
	if err != nil {
		t.Fatal(err)
	}
	if imported.Items[0].Chinese != saved.Items[0].Chinese {
		t.Fatal("the imported item name was modified")
	}
	path := filepath.Join(root, "catalog.html")
	if err := Export(root, "Example", path, "html", imported); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), "<script>") || !strings.Contains(string(page), "&lt;script&gt;") {
		t.Fatal("catalog text must be escaped as HTML")
	}
}
