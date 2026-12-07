package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
)

const Version = 1

var namespacePattern = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)
var pathPattern = regexp.MustCompile(`^[a-z0-9_][a-z0-9_./-]{0,159}$`)
var textureHash = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Catalog struct {
	Version  int      `json:"version"`
	Revision uint64   `json:"revision"`
	Items    []Item   `json:"items"`
	Recipes  []Recipe `json:"recipes"`
	Folders  []Folder `json:"folders"`
}

type Folder struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type Item struct {
	Namespace   string `json:"namespace"`
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Chinese     string `json:"chinese"`
	English     string `json:"english"`
	Folder      string `json:"folder"`
	Stack       int    `json:"stack"`
	Tab         string `json:"tab"`
	TexturePath string `json:"texturePath"`
	Texture     string `json:"texture,omitempty"`
	Food        *Food  `json:"food"`
	Container   string `json:"container"`
	Oil         bool   `json:"oil"`
	Servings    int    `json:"servings"`
}

func (item Item) Key() string { return item.Namespace + ":" + item.ID }

type Food struct {
	Nutrition  int      `json:"nutrition"`
	Saturation float64  `json:"saturation"`
	Ticks      int      `json:"ticks"`
	Sound      string   `json:"sound"`
	Effects    []Effect `json:"effects"`
}

type Effect struct {
	ID          string  `json:"id"`
	Duration    int     `json:"duration"`
	Amplifier   int     `json:"amplifier"`
	Probability float64 `json:"probability"`
}

type Recipe struct {
	Namespace string                     `json:"namespace"`
	ID        string                     `json:"id"`
	Name      string                     `json:"name"`
	Folder    string                     `json:"folder"`
	Machine   string                     `json:"machine"`
	Fields    map[string]json.RawMessage `json:"fields"`
	Requires  []string                   `json:"requires,omitempty"`
}

func (recipe Recipe) Key() string { return recipe.Namespace + ":" + recipe.ID }

func Empty() Catalog {
	return Catalog{Version: Version, Items: []Item{}, Recipes: []Recipe{}, Folders: []Folder{}}
}

func localPath(value string) bool {
	if !pathPattern.MatchString(value) || !fs.ValidPath(value) {
		return false
	}
	for _, segment := range strings.Split(value, "/") {
		if !filepath.IsLocal(segment) || strings.HasSuffix(segment, ".") {
			return false
		}
	}
	return true
}

func resourceID(value string) bool {
	namespace, id, ok := strings.Cut(value, ":")
	return ok && namespacePattern.MatchString(namespace) && filepath.IsLocal(namespace) && localPath(id)
}

func Validate(content *Catalog) error {
	if content.Version != Version {
		return errors.New("无法读取此版本的项目内容")
	}
	if content.Items == nil {
		content.Items = []Item{}
	}
	if content.Recipes == nil {
		content.Recipes = []Recipe{}
	}
	if content.Folders == nil {
		content.Folders = []Folder{}
	}
	folders := make(map[string]string, len(content.Folders))
	folderNames := make(map[string]bool, len(content.Folders))
	for index := range content.Folders {
		folder := &content.Folders[index]
		folder.Name = strings.TrimSpace(folder.Name)
		key := folder.Kind + "\x00" + strings.ToLower(folder.Name)
		if !namespacePattern.MatchString(folder.ID) || folders[folder.ID] != "" ||
			(folder.Kind != "items" && folder.Kind != "recipes") || folder.Name == "" ||
			folder.Name == "未分类" || folderNames[key] {
			return fmt.Errorf("文件夹名称或标识无效，或分类下已有同名文件夹：%s", folder.Name)
		}
		folders[folder.ID] = folder.Kind
		folderNames[key] = true
	}
	items := make(map[string]bool, len(content.Items))
	for index := range content.Items {
		item := &content.Items[index]
		if err := normalizeItem(item); err != nil {
			return fmt.Errorf("物品 %s：%w", item.Key(), err)
		}
		if item.Folder != "" && folders[item.Folder] != "items" {
			return fmt.Errorf("物品 %s 的文件夹不存在", item.Key())
		}
		if items[item.Key()] {
			return fmt.Errorf("物品注册名重复：%s", item.Key())
		}
		items[item.Key()] = true
	}
	for _, item := range content.Items {
		if item.Servings > 0 && items[item.Key()+"_platter"] {
			return fmt.Errorf("%s_platter 已用于摆盘成品", item.Key())
		}
	}
	recipes := make(map[string]bool, len(content.Recipes))
	for index := range content.Recipes {
		recipe := &content.Recipes[index]
		if err := normalizeRecipe(recipe); err != nil {
			return fmt.Errorf("配方 %s：%w", recipe.Key(), err)
		}
		if recipe.Folder != "" && folders[recipe.Folder] != "recipes" {
			return fmt.Errorf("配方 %s 的文件夹不存在", recipe.Key())
		}
		if recipes[recipe.Key()] {
			return fmt.Errorf("配方 ID 重复：%s", recipe.Key())
		}
		recipes[recipe.Key()] = true
	}
	for _, item := range content.Items {
		if item.Servings > 0 && recipes[item.Key()+"_platter"] {
			return fmt.Errorf("%s_platter 已用于摆盘配方", item.Key())
		}
	}
	return nil
}

func normalizeItem(item *Item) error {
	item.Namespace = strings.TrimSpace(item.Namespace)
	item.ID = strings.TrimSpace(item.ID)
	item.Chinese = strings.TrimSpace(item.Chinese)
	item.English = strings.TrimSpace(item.English)
	if !resourceID(item.Key()) || reservedNamespace(item.Namespace) {
		return errors.New("请输入自己的命名空间和有效的物品 ID")
	}
	if item.Chinese == "" || item.English == "" {
		return errors.New("请填写中文名和英文名")
	}
	if item.Kind != "ingredient" && item.Kind != "dish" && item.Kind != "tool" {
		return errors.New("请选择物品类型")
	}
	if item.Stack < 1 || item.Stack > 64 {
		return errors.New("堆叠上限须为 1–64")
	}
	if item.Tab != "" && !resourceID(item.Tab) || item.Container != "" && !resourceID(item.Container) {
		return errors.New("创造标签页或容器 ID 格式无效")
	}
	if item.TexturePath == "" {
		item.TexturePath = "textures/item/" + item.ID + ".png"
	}
	if !strings.HasPrefix(item.TexturePath, "textures/item/") || !strings.HasSuffix(item.TexturePath, ".png") || !localPath(item.TexturePath) {
		return errors.New("纹理路径须为 textures/item/ 下的 PNG 资源路径")
	}
	if item.Texture != "" && !textureHash.MatchString(item.Texture) {
		return errors.New("纹理记录无效，请重新导入 PNG")
	}
	if item.Servings < 0 || item.Servings > 8 || item.Servings > 0 && item.Food == nil {
		return errors.New("摆盘仅用于可食用物品，份数须为 1–8")
	}
	if food := item.Food; food != nil {
		if food.Effects == nil {
			food.Effects = []Effect{}
		}
		if food.Nutrition < 0 || food.Nutrition > 20 || food.Saturation < 0 || food.Saturation > 20 || food.Ticks < 1 || food.Ticks > 12000 {
			return errors.New("请检查食物回复值、饱和度和食用时长")
		}
		if food.Sound != "" && !resourceID(food.Sound) {
			return errors.New("食用音效须为有效的资源 ID")
		}
		for _, effect := range food.Effects {
			if !resourceID(effect.ID) || effect.Duration < 1 || effect.Duration > 1728000 || effect.Amplifier < 0 || effect.Amplifier > 255 || effect.Probability < 0 || effect.Probability > 1 {
				return fmt.Errorf("状态效果 %s 的 ID、持续时间、等级或概率无效", effect.ID)
			}
		}
	}
	return nil
}

func reservedNamespace(namespace string) bool {
	switch namespace {
	case "minecraft", "forge", "jei", "kaleidoscope_cookery", "kaleidoscope_tavern":
		return true
	}
	return false
}
