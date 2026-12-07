package desktop

import (
	"context"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"senluo.local/editor/internal/catalog"
)

// Exported by Forge 47.4.29 after registering the bundled 1.20.1 mods.
//
//go:embed recipe-items-1.20.1.json
var recipeItems []byte

func (launcher *Launcher) RecipePalette(ctx context.Context) ([]catalog.PaletteEntry, error) {
	if _, err := launcher.workspace(ctx); err != nil {
		return nil, err
	}
	palette, err := launcher.installedPalette()
	if err != nil {
		return nil, err
	}
	return palette.Entries(), nil
}

func (launcher *Launcher) RecipePaletteIcons(ctx context.Context, ids []string) (map[string]string, error) {
	if _, err := launcher.workspace(ctx); err != nil {
		return nil, err
	}
	palette, err := launcher.installedPalette()
	if err != nil {
		return nil, err
	}
	return palette.Icons(ids), nil
}

func (launcher *Launcher) installedPalette() (*catalog.Palette, error) {
	launcher.paletteOnce.Do(func() {
		environment, _ := forgeEnvironment()
		launcher.palette, launcher.paletteErr = openRecipePalette(environment)
	})
	return launcher.palette, launcher.paletteErr
}

func openRecipePalette(environment string) (*catalog.Palette, error) {
	var registry map[string]struct {
		Items map[string]string `json:"items"`
	}
	if err := json.Unmarshal(recipeItems, &registry); err != nil {
		return nil, fmt.Errorf("无法读取内置物品注册表：%w", err)
	}

	packs := []catalog.PalettePack{{Namespace: "minecraft"}, {Namespace: "forge"}}
	var chinese map[string]string
	if environment != "" {
		cache := filepath.Join(environment, "gradle-user-home", "caches", "forge_gradle")
		client := filepath.Join(cache, "minecraft_repo", "versions", "1.20.1")
		packs[0].File = filepath.Join(client, "client-extra.jar")
		if _, err := os.Stat(packs[0].File); os.IsNotExist(err) {
			packs[0].File = filepath.Join(client, "client.jar")
		}
		packs[1].File = filepath.Join(cache, "maven_downloader", "net", "minecraftforge", "forge", "1.20.1-47.4.29", "forge-1.20.1-47.4.29-universal.jar")
		chinese = vanillaChinese(filepath.Join(cache, "assets"))
	}
	for _, mod := range testMods(environment) {
		if mod.artifact == "jei" {
			continue
		}
		pack := catalog.PalettePack{Namespace: mod.id()}
		if mod.Available {
			pack.File = mod.jarPath(environment)
		}
		packs = append(packs, pack)
	}
	for index := range packs {
		pack := &packs[index]
		source, ok := registry[pack.Namespace]
		if !ok || source.Items == nil {
			return nil, fmt.Errorf("内置物品注册表缺少 %s", pack.Namespace)
		}
		pack.Items = source.Items
	}
	return catalog.OpenPalette(packs, chinese), nil
}

func vanillaChinese(assets string) map[string]string {
	var index struct {
		Objects map[string]struct {
			Hash string `json:"hash"`
		} `json:"objects"`
	}
	data, err := os.ReadFile(filepath.Join(assets, "indexes", "5.json"))
	if err != nil || json.Unmarshal(data, &index) != nil {
		return nil
	}
	hash := index.Objects["minecraft/lang/zh_cn.json"].Hash
	bytes, err := hex.DecodeString(hash)
	if err != nil || len(bytes) != 20 {
		return nil
	}
	data, err = os.ReadFile(filepath.Join(assets, "objects", hash[:2], hash))
	if err != nil {
		return nil
	}
	var language map[string]string
	if json.Unmarshal(data, &language) != nil {
		return nil
	}
	return language
}
