package desktop

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"senluo.local/editor/internal/catalog"
	"senluo.local/editor/internal/project"
)

type CatalogDetails struct {
	Content  catalog.Catalog   `json:"content"`
	Machines []catalog.Machine `json:"machines"`
	Previews map[string]string `json:"previews"`
	Icons    map[string]string `json:"icons"`
}

func (launcher *Launcher) GetCatalog(ctx context.Context) (*CatalogDetails, error) {
	workspace, err := launcher.workspace(ctx)
	if err != nil {
		return nil, err
	}
	root := filepath.Dir(workspace.manifest)
	workspace.contentMu.Lock()
	content, err := catalog.Load(root)
	workspace.contentMu.Unlock()
	if err != nil {
		return nil, err
	}
	environment, _ := forgeEnvironment()
	var jars []string
	for _, mod := range testMods(environment) {
		if mod.Available && mod.artifact != "jei" {
			jars = append(jars, mod.jarPath(environment))
		}
	}
	return &CatalogDetails{Content: content, Machines: catalog.Machines(jars), Previews: catalog.Previews(root, content), Icons: catalog.DefaultPreviews()}, nil
}

func (launcher *Launcher) SaveCatalog(ctx context.Context, updated catalog.Catalog) (catalog.Catalog, error) {
	workspace, err := launcher.workspace(ctx)
	if err != nil {
		return catalog.Catalog{}, err
	}
	metadata, err := workspace.catalogMetadata()
	if err != nil {
		return catalog.Catalog{}, err
	}
	root := filepath.Dir(workspace.manifest)
	workspace.contentMu.Lock()
	defer workspace.contentMu.Unlock()
	current, err := catalog.Load(root)
	if err != nil {
		return catalog.Catalog{}, err
	}
	return catalog.Save(root, metadata.Namespace, current, updated)
}

func (launcher *Launcher) CheckRecipe(ctx context.Context, recipe catalog.Recipe, visualDraft bool) ([]catalog.RecipeIssue, error) {
	workspace, err := launcher.workspace(ctx)
	if err != nil {
		return nil, err
	}
	metadata, err := workspace.catalogMetadata()
	if err != nil {
		return nil, err
	}
	workspace.contentMu.Lock()
	content, err := catalog.Load(filepath.Dir(workspace.manifest))
	workspace.contentMu.Unlock()
	if err != nil {
		return nil, err
	}
	palette, err := launcher.installedPalette()
	if err != nil {
		return nil, err
	}
	environment, _ := forgeEnvironment()
	loaded := make(map[string]bool)
	for _, mod := range testMods(environment) {
		loaded[mod.id()] = mod.Available
	}
	return catalog.InspectRecipe(recipe, visualDraft, metadata.Namespace, content.Items, palette, loaded), nil
}

func (workspace *projectWorkspace) catalogMetadata() (project.Metadata, error) {
	input, err := project.Read(workspace.manifest)
	if err != nil {
		return project.Metadata{}, err
	}
	return project.CheckMetadata(input.Metadata)
}

func (launcher *Launcher) ChooseTexture(ctx context.Context) (*catalog.Texture, error) {
	workspace, err := launcher.workspace(ctx)
	if err != nil {
		return nil, err
	}
	dialog := application.Get().Dialog.OpenFile().SetTitle("导入物品贴图").AddFilter("PNG 图片 (*.png)", "*.png")
	dialog.AttachToWindow(ctx.Value(application.WindowKey).(application.Window))
	path, err := choosePath(dialog)
	if path == "" || err != nil {
		return nil, err
	}
	root := filepath.Dir(workspace.manifest)
	texture, err := catalog.ImportTexture(root, path)
	return &texture, err
}

func (launcher *Launcher) ImportCatalog(ctx context.Context, mode string) (*CatalogDetails, error) {
	workspace, err := launcher.workspace(ctx)
	if err != nil {
		return nil, err
	}
	metadata, err := workspace.catalogMetadata()
	if err != nil {
		return nil, err
	}
	var path string
	if mode == "file" {
		dialog := application.Get().Dialog.OpenFile().SetTitle("导入模板或配方").AddFilter("JSON 文件 (*.json)", "*.json")
		dialog.AttachToWindow(ctx.Value(application.WindowKey).(application.Window))
		path, err = choosePath(dialog)
		if path == "" || err != nil {
			return nil, err
		}
	} else if mode != "example" {
		return nil, errors.New("无法识别导入方式")
	}
	root := filepath.Dir(workspace.manifest)
	workspace.contentMu.Lock()
	current, err := catalog.Load(root)
	if err == nil {
		if mode == "file" {
			_, err = catalog.Import(root, metadata.Namespace, path, current)
		} else {
			_, err = catalog.ImportExample(root, metadata.Namespace, current)
		}
	}
	workspace.contentMu.Unlock()
	if err != nil {
		return nil, err
	}
	return launcher.GetCatalog(ctx)
}

func (launcher *Launcher) ExportCatalog(ctx context.Context, format string) (string, error) {
	workspace, err := launcher.workspace(ctx)
	if err != nil {
		return "", err
	}
	labels := map[string]string{"md": "Markdown 文档", "html": "HTML 文档", "json": "编辑器模板"}
	label, ok := labels[format]
	if !ok {
		return "", errors.New("无法识别导出格式")
	}
	metadata, err := workspace.catalogMetadata()
	if err != nil {
		return "", err
	}
	dialog := application.Get().Dialog.SaveFile()
	dialog.SetOptions(&application.SaveFileDialogOptions{
		Title: "导出" + label, Filename: metadata.Namespace + "-catalog." + format,
		CanCreateDirectories: true, Window: ctx.Value(application.WindowKey).(application.Window),
		Filters: []application.FileFilter{{DisplayName: label, Pattern: "*." + format}},
	})
	path, err := choosePath(dialog)
	if path == "" || err != nil {
		return "", err
	}
	if filepath.Ext(path) == "" {
		path += "." + format
	}
	root := filepath.Dir(workspace.manifest)
	workspace.contentMu.Lock()
	content, err := catalog.Load(root)
	workspace.contentMu.Unlock()
	if err != nil {
		return "", err
	}
	return path, catalog.Export(root, metadata.Name, path, format, content)
}
