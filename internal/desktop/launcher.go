package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"senluo.local/editor/internal/catalog"
	"senluo.local/editor/internal/project"
)

const (
	AppName    = "森罗物语扩展编辑器"
	WindowName = "senluo-launcher"
)

type Launcher struct {
	history     *history
	projectMu   sync.RWMutex
	projects    map[string]*projectWorkspace
	paletteOnce sync.Once
	palette     *catalog.Palette
	paletteErr  error
}

type OpenResult struct {
	Item    RecentItem        `json:"item"`
	Project *project.Metadata `json:"project,omitempty"`
	Warning string            `json:"warning,omitempty"`
}

func NewLauncher() (*Launcher, error) {
	history, err := newHistory()
	if err != nil {
		return nil, err
	}
	return &Launcher{history: history, projects: make(map[string]*projectWorkspace)}, nil
}

func (launcher *Launcher) ListRecent() ([]RecentItem, error) {
	return launcher.history.list()
}

func (launcher *Launcher) PickItem(kind string) (*OpenResult, error) {
	dialog := fileDialog()
	switch kind {
	case "project":
		dialog.SetTitle("打开森罗项目").AddFilter("森罗工程清单 (*.json)", "*.json")
	case "folder":
		dialog.SetTitle("打开文件夹").CanChooseDirectories(true).CanChooseFiles(false)
	case "workspace":
		dialog.SetTitle("选择工作区目录").CanChooseDirectories(true).CanChooseFiles(false)
	case "extension":
		dialog.SetTitle("选择森罗扩展包").AddFilter("所有文件", "*.*")
	default:
		return nil, errors.New("无法打开该类型的项目")
	}

	path, err := choosePath(dialog)
	if path == "" || err != nil {
		return nil, err
	}
	return launcher.OpenRecent(kind, path)
}

func (launcher *Launcher) CreateProject(input project.Metadata) (*OpenResult, error) {
	metadata, err := project.CheckMetadata(input)
	if err != nil {
		return nil, err
	}
	parent, err := choosePath(fileDialog().SetTitle("选择新项目的保存位置").CanChooseDirectories(true).CanChooseFiles(false))
	if parent == "" || err != nil {
		return nil, err
	}
	path, err := project.Create(parent, metadata)
	if err != nil {
		return nil, err
	}
	result := launcher.record(RecentItem{Name: metadata.Name, Path: path, Kind: "project"})
	result.Project = &metadata
	launcher.showProject(path, metadata.Name)
	return result, nil
}

func (launcher *Launcher) OpenRecent(kind, path string) (*OpenResult, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("请选择有效的本地路径")
	}
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("无法打开此位置：%w", err)
	}
	name := info.Name()
	var metadata *project.Metadata
	switch kind {
	case "project":
		manifest, err := project.Read(path)
		if err != nil {
			return nil, err
		}
		name = manifest.Name
		metadata = &manifest.Metadata
	case "folder", "workspace":
		if !info.IsDir() {
			return nil, errors.New("请选择一个目录")
		}
		if name == "" || name == string(os.PathSeparator) {
			name = path
		}
	case "extension":
		if !info.Mode().IsRegular() {
			return nil, errors.New("请选择一个扩展文件")
		}
	default:
		return nil, errors.New("无法打开该类型的项目")
	}
	result := launcher.record(RecentItem{Name: name, Path: path, Kind: kind})
	result.Project = metadata
	if metadata != nil {
		launcher.showProject(path, metadata.Name)
	}
	return result, nil
}

func fileDialog() *application.OpenFileDialogStruct {
	app := application.Get()
	dialog := app.Dialog.OpenFile()
	if window, found := app.Window.GetByName(WindowName); found {
		dialog.AttachToWindow(window)
	}
	return dialog
}

func choosePath(dialog interface{ PromptForSingleSelection() (string, error) }) (string, error) {
	path, err := dialog.PromptForSingleSelection()
	if err != nil && err.Error() == "cancelled by user" {
		// Wails keeps its Windows dialog cancellation sentinel internal.
		return "", nil
	}
	return path, err
}

func (launcher *Launcher) record(item RecentItem) *OpenResult {
	item.OpenedAt = time.Now().UnixMilli()
	result := &OpenResult{Item: item}
	if err := launcher.history.remember(item); err != nil {
		result.Warning = fmt.Sprintf("无法保存最近项目记录：%v", err)
	}
	return result
}
