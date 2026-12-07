package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"senluo.local/editor/internal/catalog"
	"senluo.local/editor/internal/project"
)

const maxTaskLog = 96 * 1024

type TestMod struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Available bool   `json:"available"`
	Optional  bool   `json:"optional,omitempty"`
	artifact  string
}

func (mod TestMod) id() string { return strings.ReplaceAll(mod.artifact, "-", "_") }

func testMods(environment string) []TestMod {
	mods := []TestMod{
		{Name: "JEI", Version: "15.20.0.133", artifact: "jei"},
		{Name: "森罗物语：厨房", Version: "1.4.1", artifact: "kaleidoscope-cookery"},
		{Name: "森罗物语：酒馆", Version: "1.2.0", Optional: true, artifact: "kaleidoscope-tavern"},
	}
	if environment == "" {
		return mods
	}
	for i := range mods {
		mod := &mods[i]
		info, err := os.Stat(mod.jarPath(environment))
		mod.Available = err == nil && info.Mode().IsRegular()
	}
	return mods
}

func (mod TestMod) jarPath(environment string) string {
	return filepath.Join(environment, "gradle-user-home", "senluo-test-mods", "senluo", "test", mod.artifact, mod.Version, mod.artifact+"-"+mod.Version+".jar")
}

type TaskStatus struct {
	Status     string            `json:"status"`
	Log        string            `json:"log"`
	Artifact   string            `json:"artifact,omitempty"`
	RecipeTest *RecipeTestStatus `json:"recipeTest,omitempty"`
}

type gradleTask struct {
	mu       sync.Mutex
	status   string
	log      bytes.Buffer
	artifact string
	testRun  *recipeTestRun
}

func (task *gradleTask) Write(chunk []byte) (int, error) {
	task.mu.Lock()
	defer task.mu.Unlock()
	if len(chunk) >= maxTaskLog {
		task.log.Reset()
		_, _ = task.log.Write(chunk[len(chunk)-maxTaskLog:])
		return len(chunk), nil
	}
	if over := task.log.Len() + len(chunk) - maxTaskLog; over > 0 {
		task.log.Next(over)
	}
	return task.log.Write(chunk)
}

func (task *gradleTask) snapshot() TaskStatus {
	if task == nil {
		return TaskStatus{Status: "idle"}
	}
	task.mu.Lock()
	defer task.mu.Unlock()
	status := TaskStatus{
		Status: task.status, Log: strings.ToValidUTF8(task.log.String(), "�"), Artifact: task.artifact,
	}
	if task.testRun != nil {
		status.RecipeTest = task.testRun.snapshot(task.status == "running")
	}
	return status
}

func forgeEnvironment() (string, error) {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		return "", errors.New("无法定位 Windows 本地运行环境")
	}
	return filepath.Join(localAppData, "Programs", "SenluoExtensionEditor", "forge-1.20.1"), nil
}

func (launcher *Launcher) ProjectTasks(ctx context.Context) (map[string]TaskStatus, error) {
	workspace, err := launcher.workspace(ctx)
	if err != nil {
		return nil, err
	}
	workspace.mu.Lock()
	defer workspace.mu.Unlock()
	return map[string]TaskStatus{
		"test":       workspace.tasks["test"].snapshot(),
		"package":    workspace.tasks["package"].snapshot(),
		"recipeTest": workspace.tasks["recipeTest"].snapshot(),
	}, nil
}

func (launcher *Launcher) StartProjectTask(ctx context.Context, kind string) error {
	if kind != "test" && kind != "package" {
		return errors.New("无法运行此项目任务")
	}
	return launcher.startProjectTask(ctx, kind, nil)
}

func (launcher *Launcher) StartRecipeTest(ctx context.Context, recipeIDs []string) error {
	if len(recipeIDs) == 0 {
		return errors.New("请至少勾选一条配方")
	}
	return launcher.startProjectTask(ctx, "recipeTest", recipeIDs)
}

func (launcher *Launcher) startProjectTask(ctx context.Context, kind string, recipeIDs []string) error {
	workspace, err := launcher.workspace(ctx)
	if err != nil {
		return err
	}
	manifest, err := project.Read(workspace.manifest)
	if err != nil {
		return err
	}
	metadata, err := project.CheckMetadata(manifest.Metadata)
	if err != nil {
		return fmt.Errorf("项目清单需要有效的 Forge 1.20.1 配置：%w", err)
	}
	root := filepath.Dir(workspace.manifest)
	if _, err := os.Stat(filepath.Join(root, "build.gradle")); err != nil {
		return errors.New("此项目缺少 Forge 构建文件 build.gradle")
	}
	workspace.mu.Lock()
	defer workspace.mu.Unlock()
	for _, task := range workspace.tasks {
		task.mu.Lock()
		running := task.status == "running"
		task.mu.Unlock()
		if running {
			return errors.New("此项目已有正在运行的任务")
		}
	}
	snapshot, targets, err := workspace.prepareBuildContent(root, metadata.Namespace, recipeIDs)
	if err != nil {
		return fmt.Errorf("无法准备项目的物品和配方：%w", err)
	}
	command, artifact, err := projectCommand(root, metadata, kind, snapshot)
	if err != nil {
		return err
	}
	task := &gradleTask{status: "running"}
	if kind == "recipeTest" {
		task.testRun, err = prepareRecipeTest(root, metadata.Namespace, targets)
		if err != nil {
			return fmt.Errorf("无法准备自动测试：%w", err)
		}
		// Keep the Gradle task name as the last argument.
		command.Args = append(command.Args[:len(command.Args)-1], task.testRun.gradleArgs()...)
		command.Args = append(command.Args, "runClient")
		_, _ = fmt.Fprintf(task, "正在启动 Forge，准备为 %d 条配方截图。\n", len(targets))
	}
	command.Stdout = task
	command.Stderr = task
	if err := command.Start(); err != nil {
		if task.testRun != nil {
			_ = os.RemoveAll(task.testRun.scratch)
		}
		return fmt.Errorf("无法启动 Forge 构建进程：%w", err)
	}
	workspace.tasks[kind] = task
	go task.wait(command, artifact)
	return nil
}

func (workspace *projectWorkspace) prepareBuildContent(root, namespace string, recipeIDs []string) (string, []recipeTestTarget, error) {
	workspace.contentMu.Lock()
	defer workspace.contentMu.Unlock()
	if len(recipeIDs) == 0 {
		if _, err := os.Stat(filepath.Join(root, catalog.Directory, "catalog.json")); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return "", nil, nil
			}
			return "", nil, err
		}
	}
	content, err := catalog.Load(root)
	if err != nil {
		return "", nil, err
	}
	targets, err := recipeTestTargets(content, namespace, recipeIDs)
	if err != nil {
		return "", nil, err
	}
	if _, err := catalog.PrepareForge(root, namespace, content); err != nil {
		return "", nil, err
	}
	snapshot, err := catalog.BuildSnapshot(root)
	return snapshot, targets, err
}

func projectCommand(root string, metadata project.Metadata, kind, snapshot string) (*exec.Cmd, string, error) {
	environment, err := forgeEnvironment()
	if err != nil {
		return nil, "", err
	}
	java := filepath.Join(environment, "jdk-17")
	gradle := filepath.Join(environment, "gradle-8.12.1", "lib")
	executable := filepath.Join(java, "bin", "java.exe")
	launcher := filepath.Join(gradle, "gradle-gradle-cli-main-8.12.1.jar")
	agent := filepath.Join(gradle, "agents", "gradle-instrumentation-agent-8.12.1.jar")
	for _, path := range []string{executable, launcher, agent} {
		if _, err := os.Stat(path); err != nil {
			return nil, "", fmt.Errorf("内置 Java 或 Gradle 环境缺少 %s", filepath.Base(path))
		}
	}
	// The offline runtime already has its dependencies. Skip ForgeGradle's Maven connectivity probe.
	args := []string{"-Xmx64m", "-Xms64m", "-Dfile.encoding=UTF-8", "-javaagent:" + agent, "-classpath", launcher,
		"org.gradle.launcher.GradleMain", "--no-daemon", "--offline", "--console=plain", "-Dnet.minecraftforge.gradle.check.certs=false"}
	if snapshot != "" {
		args = append(args, "--init-script", filepath.Join(root, catalog.Directory, "content-init.gradle"), "-PsenluoCatalog="+snapshot)
	}
	var artifact string
	if kind == "test" || kind == "recipeTest" {
		for _, mod := range testMods(environment) {
			if !mod.Optional && !mod.Available {
				return nil, "", fmt.Errorf("内置测试环境缺少 %s %s", mod.Name, mod.Version)
			}
		}
		initScript := filepath.Join(environment, "forge-test-client.gradle")
		for _, path := range []string{initScript, filepath.Join(environment, "minecraft-1.20.1.json")} {
			if _, err := os.Stat(path); err != nil {
				return nil, "", errors.New("内置 Forge 客户端测试环境尚未准备完成")
			}
		}
		args = append(args, "--init-script", initScript, "runClient")
	} else {
		args = append(args, "build")
		artifact = filepath.Join(root, "build", "libs", metadata.Namespace+"-"+metadata.ModVersion+".jar")
	}
	command := exec.Command(executable, args...)
	command.Dir = root
	command.Env = append(os.Environ(), "JAVA_HOME="+java, "GRADLE_USER_HOME="+filepath.Join(environment, "gradle-user-home"))
	hideProcessWindow(command)
	return command, artifact, nil
}

func (task *gradleTask) wait(command *exec.Cmd, artifact string) {
	err := command.Wait()
	if task.testRun != nil {
		_ = os.RemoveAll(task.testRun.scratch)
	}
	if err == nil && artifact != "" {
		if info, statErr := os.Stat(artifact); statErr != nil || !info.Mode().IsRegular() {
			err = fmt.Errorf("打包结束后找不到 %s", artifact)
		}
	}
	if err != nil {
		_, _ = fmt.Fprintf(task, "\n%s\n", err)
	}
	task.mu.Lock()
	defer task.mu.Unlock()
	if err != nil || (task.testRun != nil && !task.testRun.complete()) {
		task.status = "failed"
		return
	}
	task.status = "finished"
	task.artifact = artifact
}
