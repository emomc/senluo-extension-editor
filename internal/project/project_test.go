package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateSavesProjectMetadata(t *testing.T) {
	parent := t.TempDir()
	input := Metadata{
		Name:        " 林间生态 ",
		ModVersion:  " 1.2.0-beta.1 ",
		Namespace:   " forest_world ",
		Author:      " 作者 ",
		Description: " 第一行\n第二行 ",
	}
	want := Metadata{
		Name:             "林间生态",
		ModVersion:       "1.2.0-beta.1",
		Namespace:        "forest_world",
		MinecraftVersion: minecraftVersion,
		Loader:           forgeLoader,
		ForgeVersion:     forgeVersion,
		Author:           "作者",
		Description:      "第一行\n第二行",
	}

	path, err := Create(parent, input)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(parent, want.Name, FileName) {
		t.Fatalf("unexpected manifest path: %q", path)
	}
	root := filepath.Dir(path)
	resources := filepath.Join(root, "src", "main", "resources")
	if info, err := os.Stat(filepath.Join(resources, "assets", want.Namespace)); err != nil || !info.IsDir() {
		t.Fatalf("namespace directory was not created: %v", err)
	}

	input.ModVersion = "2.0.0"
	if _, err := Create(parent, input); err == nil {
		t.Fatal("creating the same project twice must not replace the existing manifest")
	}
	manifest, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.SchemaVersion != schemaVersion || manifest.Metadata != want {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	for _, filename := range []string{
		"build.gradle", "settings.gradle", "build-mod.cmd", "run-test.cmd", "gradlew.bat", "gradle/wrapper/gradle-wrapper.jar",
		"src/main/java/senluo/mod_forest_world/EmptyMod.java",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(filename))); err != nil {
			t.Fatal(err)
		}
	}
	toml, err := os.ReadFile(filepath.Join(resources, "META-INF", "mods.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{`modId = "forest_world"`, `version = "1.2.0-beta.1"`, `versionRange = "[1.20.1]"`, `description = "第一行\n第二行"`} {
		if !strings.Contains(string(toml), content) {
			t.Errorf("missing Forge metadata: %s", content)
		}
	}
}

func TestCreateRejectsInvalidNamespaceBeforeWriting(t *testing.T) {
	parent := t.TempDir()
	for _, namespace := range []string{"", "../other", "forest:tree", "Forest", "forest-world", "x", "1forest", "forge"} {
		input := Metadata{Name: "示例项目", ModVersion: "1.0.0", Namespace: namespace}
		if _, err := Create(parent, input); err == nil {
			t.Errorf("accepted invalid namespace %q", namespace)
		}
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatal("an invalid project attempt left files behind")
	}
}

func TestCheckMetadataRejectsUnsupportedTargets(t *testing.T) {
	for _, target := range []Metadata{
		{MinecraftVersion: "1.21.1", Loader: "forge"},
		{MinecraftVersion: "1.20.1", Loader: "fabric"},
	} {
		target.Name = "示例项目"
		target.ModVersion = "1.0.0"
		target.Namespace = "example_mod"
		if _, err := CheckMetadata(target); err == nil {
			t.Errorf("accepted unsupported target: %+v", target)
		}
	}
}

func TestReadLegacyManifest(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(`{"schemaVersion":1,"name":"旧工程"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Metadata != (Metadata{Name: "旧工程"}) {
		t.Fatalf("unexpected legacy metadata: %+v", manifest.Metadata)
	}
}
