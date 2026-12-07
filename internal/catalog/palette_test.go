package catalog

import (
	"archive/zip"
	"bytes"
	"io"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

func TestPaletteIncludesRegisteredItemsWithoutModels(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "cookery.jar")
	var file bytes.Buffer
	archive := zip.NewWriter(&file)
	for name, data := range map[string]string{
		"assets/kaleidoscope_cookery/lang/zh_cn.json":             `{"block.kaleidoscope_cookery.named":"测试器具","item.kaleidoscope_cookery.model_only":"模型配件"}`,
		"assets/kaleidoscope_cookery/models/item/model_only.json": `{}`,
		"data/kaleidoscope_cookery/tags/items/flour.json":         `{"values":[]}`,
	} {
		entry, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(entry, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, file.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	palette := OpenPalette([]PalettePack{
		{Namespace: Cookery, File: filename, Items: map[string]string{
			"cooking_tool":      "block.kaleidoscope_cookery.named",
			"untranslated_part": "item.kaleidoscope_cookery.untranslated_part",
		}},
		{Namespace: "minecraft", Items: map[string]string{
			"air": "block.minecraft.air", "debug_stick": "item.minecraft.debug_stick",
		}},
	}, map[string]string{"item.minecraft.debug_stick": "调试棒"})
	got := make(map[string]string)
	for _, entry := range palette.Entries() {
		if entry.Kind == "item" {
			got[entry.ID] = entry.Name
		}
	}
	want := map[string]string{
		Cookery + ":cooking_tool":      "测试器具",
		Cookery + ":untranslated_part": "untranslated part",
		"minecraft:debug_stick":        "调试棒",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("palette item names = %v, want %v", got, want)
	}
	if _, ok := palette.byKey[paletteKey{"#" + Cookery + ":flour", "tag"}]; !ok {
		t.Fatal("item tag was not indexed")
	}
}
