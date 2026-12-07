package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

const FileName = "project.json"
const schemaVersion = 1
const minecraftVersion = "1.20.1"
const forgeVersion = "47.4.29"
const forgeLoader = "forge"

var forgeModIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)

type Metadata struct {
	Name             string `json:"name"`
	ModVersion       string `json:"modVersion"`
	Namespace        string `json:"namespace"`
	MinecraftVersion string `json:"minecraftVersion"`
	Loader           string `json:"loader"`
	ForgeVersion     string `json:"forgeVersion"`
	Author           string `json:"author,omitempty"`
	Description      string `json:"description,omitempty"`
}

type Manifest struct {
	SchemaVersion int `json:"schemaVersion"`
	Metadata
}

func CheckName(input string) (string, error) {
	name := strings.TrimSpace(input)
	if !filepath.IsLocal(name) || strings.HasSuffix(name, ".") || strings.ContainsAny(name, `<>:"/\|?*`) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", errors.New("请输入可用作 Windows 文件夹名称的项目名")
	}
	return name, nil
}

func CheckMetadata(input Metadata) (Metadata, error) {
	name, err := CheckName(input.Name)
	if err != nil {
		return Metadata{}, err
	}
	input.Name = name
	input.ModVersion = strings.TrimSpace(input.ModVersion)
	if input.ModVersion == "" || strings.ContainsAny(input.ModVersion, `<>:"/\|?*`) || strings.IndexFunc(input.ModVersion, unicode.IsControl) >= 0 {
		return Metadata{}, errors.New("请输入有效的模组版本，例如 1.0.0")
	}
	input.Namespace = strings.TrimSpace(input.Namespace)
	if !forgeModIDPattern.MatchString(input.Namespace) {
		return Metadata{}, errors.New("模组命名空间（Mod ID）须以小写字母开头，共 2–64 位，只能包含小写字母、数字和下划线")
	}
	if _, err := CheckName(input.Namespace); err != nil {
		return Metadata{}, errors.New("请输入可用作资源文件夹名称的模组命名空间")
	}
	if input.Namespace == "minecraft" || input.Namespace == "forge" {
		return Metadata{}, errors.New("请使用自定义的模组命名空间")
	}
	input.MinecraftVersion = strings.TrimSpace(input.MinecraftVersion)
	input.Loader = strings.ToLower(strings.TrimSpace(input.Loader))
	input.ForgeVersion = strings.TrimSpace(input.ForgeVersion)
	if (input.MinecraftVersion != "" && input.MinecraftVersion != minecraftVersion) ||
		(input.Loader != "" && input.Loader != forgeLoader) ||
		(input.ForgeVersion != "" && input.ForgeVersion != forgeVersion) {
		return Metadata{}, errors.New("当前模板仅支持 Minecraft 1.20.1 和 Forge 47.4.29")
	}
	input.MinecraftVersion = minecraftVersion
	input.Loader = forgeLoader
	input.ForgeVersion = forgeVersion
	input.Author = strings.TrimSpace(input.Author)
	input.Description = strings.TrimSpace(input.Description)
	return input, nil
}

func Create(parent string, input Metadata) (string, error) {
	metadata, err := CheckMetadata(input)
	if err != nil {
		return "", err
	}

	directory := filepath.Join(parent, metadata.Name)
	if _, err := os.Lstat(directory); err == nil {
		return "", errors.New("所选位置已有同名文件或文件夹")
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("无法检查项目位置：%w", err)
	}

	staging, err := os.MkdirTemp(parent, ".senluo-project-")
	if err != nil {
		return "", fmt.Errorf("无法创建项目文件夹：%w", err)
	}
	published := false
	defer func() {
		if !published {
			_ = os.RemoveAll(staging)
		}
	}()

	if err := writeForgeTemplate(staging, metadata); err != nil {
		return "", fmt.Errorf("无法生成 Forge 模组框架：%w", err)
	}

	if err := writeManifest(filepath.Join(staging, FileName), Manifest{SchemaVersion: schemaVersion, Metadata: metadata}); err != nil {
		return "", fmt.Errorf("无法保存项目清单：%w", err)
	}
	if err := os.Rename(staging, directory); err != nil {
		return "", fmt.Errorf("无法提交项目文件夹：%w", err)
	}
	published = true
	return filepath.Join(directory, FileName), nil
}

func writeManifest(path string, manifest Manifest) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := errors.Join(encoder.Encode(manifest), file.Close()); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func Read(path string) (Manifest, error) {
	var manifest Manifest
	data, err := os.ReadFile(path)
	if err != nil {
		return manifest, fmt.Errorf("无法读取项目清单：%w", err)
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return manifest, errors.New("所选文件无法解析为森罗工程清单")
	}
	if manifest.SchemaVersion != schemaVersion || strings.TrimSpace(manifest.Name) == "" {
		return manifest, errors.New("项目清单缺少有效的名称或版本信息")
	}
	return manifest, nil
}
