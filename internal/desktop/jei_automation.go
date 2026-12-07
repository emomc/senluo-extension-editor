package desktop

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"senluo.local/editor/internal/catalog"
)

//go:embed jei-runner
var jeiRunner embed.FS

type recipeTestTarget struct {
	ID       string                     `json:"id"`
	Name     string                     `json:"name"`
	File     string                     `json:"file"`
	Category string                     `json:"category,omitempty"`
	Brewing  map[string]json.RawMessage `json:"brewing,omitempty"`
	Requires []string                   `json:"requires,omitempty"`
}

type recipeTestOutcome struct {
	ID       string `json:"id"`
	Category string `json:"category,omitempty"`
	Error    string `json:"error,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

type RecipeTestResult struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Category string `json:"category,omitempty"`
	Image    string `json:"image,omitempty"`
	Message  string `json:"message,omitempty"`
}

type RecipeTestStatus struct {
	Directory string             `json:"directory"`
	Results   []RecipeTestResult `json:"results"`
}

// Access to results is serialized by the Gradle task's mutex.
type recipeTestRun struct {
	directory string
	scratch   string
	targets   []recipeTestTarget
	results   []RecipeTestResult
}

func recipeTestTargets(content catalog.Catalog, namespace string, ids []string) ([]recipeTestTarget, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	saved := make(map[string]catalog.Recipe, len(content.Recipes))
	for _, recipe := range content.Recipes {
		saved[recipe.Key()] = recipe
	}
	seen := make(map[string]bool, len(ids))
	var targets []recipeTestTarget
	for _, id := range ids {
		if seen[id] {
			continue
		}
		recipe, ok := saved[id]
		if !ok {
			return nil, fmt.Errorf("已保存的配方中找不到 %s", id)
		}
		seen[id] = true
		basename := strings.NewReplacer(":", "-", "/", "-").Replace(id)
		basename = strings.TrimRight(basename[:min(len(basename), 56)], ".")
		target := recipeTestTarget{
			ID: id, Name: recipe.Name, Requires: recipe.Requires,
			File: fmt.Sprintf("%04d-%s.png", len(targets)+1, basename),
		}
		switch recipe.Machine {
		case catalog.Shawarma:
			target.Category = namespace + ":shawarma"
		case catalog.Brewing:
			target.Brewing = recipe.Fields
		}
		targets = append(targets, target)
	}
	return targets, nil
}

func prepareRecipeTest(root, namespace string, targets []recipeTestTarget) (*recipeTestRun, error) {
	request, err := json.MarshalIndent(targets, "", "  ")
	if err != nil {
		return nil, err
	}
	scratch, err := os.MkdirTemp("", "senluo-jei-client-")
	if err != nil {
		return nil, err
	}
	parent := filepath.Join(root, "test-results", "jei")
	run := &recipeTestRun{scratch: scratch, targets: targets}
	modID := "senluo_jei_test"
	if namespace == modID {
		modID = "senluo_jei_test_runner"
	}
	if err := run.prepareFiles(parent, modID, request); err != nil {
		_ = os.RemoveAll(scratch)
		return nil, err
	}
	return run, nil
}

func (run *recipeTestRun) prepareFiles(parent, modID string, request []byte) error {
	files := []string{"test-init.gradle", "java/senluo/jeitest/RecipeTestClient.java", "resources/pack.mcmeta", "resources/META-INF/mods.toml", "client/options.txt"}
	for _, name := range files {
		data, err := jeiRunner.ReadFile("jei-runner/" + name)
		if err != nil {
			return err
		}
		path := filepath.Join(run.scratch, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		data = []byte(strings.ReplaceAll(string(data), "__RUNNER_MOD_ID__", modID))
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	directory, err := os.MkdirTemp(parent, time.Now().Format("2006-01-02_15-04-05")+"-")
	if err != nil {
		return err
	}
	run.directory = directory
	return os.WriteFile(filepath.Join(directory, "request.json"), request, 0o644)
}

func (run *recipeTestRun) gradleArgs() []string {
	return []string{
		"--init-script", filepath.Join(run.scratch, "test-init.gradle"),
		"-PsenluoJeiRunner=" + run.scratch, "-PsenluoJeiRequest=" + filepath.Join(run.directory, "request.json"),
	}
}

func (run *recipeTestRun) readResults() {
	for _, target := range run.targets[len(run.results):] {
		bytes, err := os.ReadFile(filepath.Join(run.directory, "status", target.File+".json"))
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		result := RecipeTestResult{ID: target.ID, Name: target.Name, Status: "failed"}
		var outcome recipeTestOutcome
		if err != nil || json.Unmarshal(bytes, &outcome) != nil || outcome.ID != target.ID {
			result.Message = "无法读取游戏返回的测试结果"
		} else if outcome.Error != "" {
			result.Message = recipeTestMessage(outcome)
		} else if outcome.Category == "" || !validScreenshot(filepath.Join(run.directory, target.File)) {
			result.Message = "游戏返回的截图无效"
		} else {
			result.Status = "passed"
			result.Category = outcome.Category
			result.Image = target.File
		}
		run.results = append(run.results, result)
	}
}

func recipeTestMessage(outcome recipeTestOutcome) string {
	message := map[string]string{
		"not_loaded":       "游戏未加载这条配方，请查看依赖或运行日志",
		"not_in_jei":       "游戏已加载配方，JEI 中找不到对应页面",
		"brewing_unlisted": "JEI 未列出匹配该原料和产物的酿造方式",
		"dependency":       "缺少配方依赖",
		"startup_timeout":  "等待测试世界或 JEI 就绪超时",
		"screen_timeout":   "等待 JEI 配方画面渲染超时",
		"render":           "打开配方或保存截图失败",
	}[outcome.Error]
	if message == "" {
		message = "自动测试失败"
	}
	if outcome.Detail != "" {
		message += " · " + outcome.Detail
	}
	return message
}

func validScreenshot(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	image, err := png.DecodeConfig(file)
	return err == nil && image.Width > 0 && image.Height > 0
}

func (run *recipeTestRun) complete() bool {
	run.readResults()
	if len(run.results) != len(run.targets) {
		return false
	}
	for _, result := range run.results {
		if result.Status != "passed" {
			return false
		}
	}
	return true
}

func (run *recipeTestRun) snapshot(running bool) *RecipeTestStatus {
	run.readResults()
	results := append(make([]RecipeTestResult, 0, len(run.targets)), run.results...)
	for _, target := range run.targets[len(run.results):] {
		result := RecipeTestResult{ID: target.ID, Name: target.Name, Status: "pending"}
		if !running {
			result.Status = "failed"
			result.Message = "游戏已退出，这条配方尚未完成测试"
		} else if len(results) == len(run.results) {
			result.Status = "running"
		}
		results = append(results, result)
	}
	return &RecipeTestStatus{Directory: run.directory, Results: results}
}

func (launcher *Launcher) OpenRecipeTestResult(ctx context.Context, recipeID string) error {
	workspace, err := launcher.workspace(ctx)
	if err != nil {
		return err
	}
	workspace.mu.Lock()
	task := workspace.tasks["recipeTest"]
	workspace.mu.Unlock()
	test := task.snapshot().RecipeTest
	if test == nil {
		return errors.New("目前还没有配方测试记录")
	}
	if recipeID == "" {
		if info, err := os.Stat(test.Directory); err != nil || !info.IsDir() {
			return errors.New("截图目录已移除或无法读取")
		}
		return application.Get().Browser.OpenFile(test.Directory)
	}
	for _, result := range test.Results {
		if result.ID == recipeID && result.Image != "" {
			path := filepath.Join(test.Directory, result.Image)
			if !validScreenshot(path) {
				return errors.New("截图文件已移除或无法读取")
			}
			return application.Get().Browser.OpenFile(path)
		}
	}
	return errors.New("这条配方还没有可查看的截图")
}
