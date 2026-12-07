package desktop

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"senluo.local/editor/internal/project"
)

type projectWorkspace struct {
	manifest  string
	mu        sync.Mutex
	contentMu sync.Mutex
	tasks     map[string]*gradleTask
}

type ProjectDetails struct {
	Metadata project.Metadata `json:"metadata"`
	Root     string           `json:"root"`
	TestMods []TestMod        `json:"testMods"`
}

func (launcher *Launcher) showProject(path, title string) {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	name := fmt.Sprintf("senluo-project-%x", sha256.Sum256([]byte(strings.ToLower(path))))
	application.InvokeAsync(func() {
		app := application.Get()
		if window, found := app.Window.GetByName(name); found {
			window.Show()
			window.UnMinimise()
			window.Focus()
			return
		}

		launcher.projectMu.Lock()
		if launcher.projects[name] == nil {
			launcher.projects[name] = &projectWorkspace{manifest: path, tasks: make(map[string]*gradleTask)}
		}
		launcher.projectMu.Unlock()

		window := app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name: name, Title: title + " · " + AppName,
			URL: "/?view=project", Width: 1100, Height: 720, MinWidth: 740, MinHeight: 530,
			BackgroundColour:           application.NewRGB(255, 255, 255),
			DefaultContextMenuDisabled: true,
			Windows:                    application.WindowsWindow{Theme: application.Light},
		})
		window.Center()
		window.Show()
		window.Focus()
	})
}

func (launcher *Launcher) workspace(ctx context.Context) (*projectWorkspace, error) {
	window, ok := ctx.Value(application.WindowKey).(application.Window)
	if !ok {
		return nil, errors.New("请从项目窗口执行此操作")
	}
	launcher.projectMu.RLock()
	workspace := launcher.projects[window.Name()]
	launcher.projectMu.RUnlock()
	if workspace == nil {
		return nil, errors.New("此窗口尚未打开项目")
	}
	return workspace, nil
}

func (launcher *Launcher) GetProject(ctx context.Context) (*ProjectDetails, error) {
	workspace, err := launcher.workspace(ctx)
	if err != nil {
		return nil, err
	}
	manifest, err := project.Read(workspace.manifest)
	if err != nil {
		return nil, err
	}
	environment, _ := forgeEnvironment()
	return &ProjectDetails{
		Metadata: manifest.Metadata,
		Root:     filepath.Dir(workspace.manifest),
		TestMods: testMods(environment),
	}, nil
}
