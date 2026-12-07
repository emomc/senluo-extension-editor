package project

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed all:forge1201
var forgeFiles embed.FS

func writeForgeTemplate(root string, metadata Metadata) error {
	template, err := fs.Sub(forgeFiles, "forge1201")
	if err != nil {
		return err
	}
	if err := fs.WalkDir(template, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == "." {
			return err
		}
		target := filepath.Join(root, filepath.FromSlash(path))
		if entry.IsDir() {
			return os.Mkdir(target, 0o755)
		}
		content, err := fs.ReadFile(template, path)
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if path == "gradlew" {
			mode = 0o755
		}
		return os.WriteFile(target, content, mode)
	}); err != nil {
		return err
	}

	packagePart := "mod_" + metadata.Namespace
	java := filepath.Join(root, "src", "main", "java", "senluo", packagePart)
	resources := filepath.Join(root, "src", "main", "resources")
	for _, directory := range []string{
		java,
		filepath.Join(resources, "META-INF"),
		filepath.Join(resources, "assets", metadata.Namespace),
		filepath.Join(resources, "data", metadata.Namespace),
	} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return err
		}
	}

	entrypoint := fmt.Sprintf(`package senluo.%s;

import net.minecraftforge.fml.common.Mod;

@Mod("%s")
public final class EmptyMod {
}
`, packagePart, metadata.Namespace)
	if err := os.WriteFile(filepath.Join(java, "EmptyMod.java"), []byte(entrypoint), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(resources, "META-INF", "mods.toml"), []byte(forgeModFile(metadata)), 0o644); err != nil {
		return err
	}
	pack := fmt.Sprintf("{\n  \"pack\": {\n    \"pack_format\": 15,\n    \"description\": %s\n  }\n}\n", quotedString(metadata.Name))
	return os.WriteFile(filepath.Join(resources, "pack.mcmeta"), []byte(pack), 0o644)
}

func forgeModFile(metadata Metadata) string {
	return fmt.Sprintf(`modLoader = "javafml"
loaderVersion = "[47,48)"
license = "All Rights Reserved"

[[mods]]
modId = %s
version = %s
displayName = %s
authors = %s
description = %s

[[dependencies.%s]]
modId = "forge"
mandatory = true
versionRange = "[47,48)"
ordering = "NONE"
side = "BOTH"

[[dependencies.%s]]
modId = "minecraft"
mandatory = true
versionRange = "[1.20.1]"
ordering = "NONE"
side = "BOTH"
`, quotedString(metadata.Namespace), quotedString(metadata.ModVersion), quotedString(metadata.Name),
		quotedString(metadata.Author), quotedString(metadata.Description), metadata.Namespace, metadata.Namespace)
}

func quotedString(value string) string {
	encoded, _ := json.Marshal(value)
	return strings.ReplaceAll(string(encoded), "\x7f", `\u007f`)
}
