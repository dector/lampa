package gradle

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Application describes an Android application module's base ID, not a variant
// ID. An empty ApplicationID means defaultConfig did not declare an ID.
type Application struct {
	Module        string `json:"module"`
	ApplicationID string `json:"applicationId"`
}

// DetectApplications evaluates the project at projectDir using its executable
// gradlew and a temporary init script. It executes project code (only use trusted
// projects), requires Java, and may download Gradle/plugins on first use. No app
// build tasks are requested. All projects are evaluated, including submodules;
// included builds are not searched. Context cancellation terminates the wrapper.
// Temporary files are removed on success and failure. Results travel through a
// private JSON file, never through Gradle's potentially noisy console output.
func DetectApplications(ctx context.Context, projectDir string) ([]Application, error) {
	root, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, fmt.Errorf("resolve Gradle project: %w", err)
	}
	if err := In(root).EnsureExistsAndIsAFile(); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "lampa-application-")
	if err != nil {
		return nil, fmt.Errorf("create Gradle detection temp directory: %w", err)
	}
	defer os.RemoveAll(dir)
	// Unique task names avoid colliding with tasks declared by the project.
	task := "lampaDetectApplications" + strings.TrimPrefix(filepath.Base(dir), "lampa-application-")
	script := strings.ReplaceAll(applicationInitScript, "TASK_NAME", task)
	scriptPath := filepath.Join(dir, "detect.init.gradle")
	resultPath := filepath.Join(dir, "applications.json")
	if err := os.WriteFile(scriptPath, []byte(script), 0600); err != nil {
		return nil, fmt.Errorf("write Gradle detection script: %w", err)
	}
	cmd := exec.CommandContext(ctx, filepath.Join(root, gradlew),
		":"+task, "--init-script", scriptPath,
		"-Dlampa.applicationDetection.output="+resultPath,
		"--no-daemon", "--console", "plain", "--quiet",
		"--no-configure-on-demand", "--no-configuration-cache")
	cmd.Dir = root
	// A wrapper may spawn processes which inherit its output pipes. Bound the
	// wait for those pipes after cancellation instead of hanging indefinitely.
	cmd.WaitDelay = time.Second
	logs, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("Gradle application detection canceled: %w", ctx.Err())
		}
		return nil, fmt.Errorf("Gradle application detection failed: %w\n%s", err, strings.TrimSpace(string(logs)))
	}
	data, err := os.ReadFile(resultPath)
	if err != nil {
		return nil, fmt.Errorf("read Gradle application detection results: %w", err)
	}
	return parseApplications(data)
}

func parseApplications(data []byte) ([]Application, error) {
	var result struct {
		Version      int           `json:"version"`
		Applications []Application `json:"applications"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("invalid Gradle application detection results: %w", err)
	}
	if result.Version != 1 || result.Applications == nil {
		return nil, fmt.Errorf("invalid Gradle application detection results: missing applications or unsupported version")
	}
	seen := make(map[string]bool)
	for _, app := range result.Applications {
		if !strings.HasPrefix(app.Module, ":") || seen[app.Module] {
			return nil, fmt.Errorf("invalid Gradle application detection module %q", app.Module)
		}
		seen[app.Module] = true
	}
	sort.Slice(result.Applications, func(i, j int) bool { return result.Applications[i].Module < result.Applications[j].Module })
	return result.Applications, nil
}

// DetectApplicationID searches from startDir for the nearest Gradle root, queries
// its application modules, then selects module (an exact Gradle path, e.g. :app).
// An empty module auto-selects only when exactly one application module exists.
// Missing/blank base IDs are errors; namespace and variant IDs are not fallbacks.
func DetectApplicationID(ctx context.Context, startDir, module string) (string, error) {
	root, err := FindProjectRoot(startDir)
	if err != nil {
		return "", err
	}
	apps, err := DetectApplications(ctx, root)
	if err != nil {
		return "", err
	}
	return selectApplicationID(apps, module)
}

func selectApplicationID(apps []Application, module string) (string, error) {
	if len(apps) == 0 {
		return "", fmt.Errorf("no com.android.application modules found; use --package-id to specify an ID explicitly")
	}
	modules := make([]string, len(apps))
	for i, app := range apps {
		modules[i] = app.Module
	}
	if module == "" && len(apps) != 1 {
		return "", fmt.Errorf("multiple Android application modules: %s; select one with --module", strings.Join(modules, ", "))
	}
	for _, app := range apps {
		if module == "" || app.Module == module {
			if strings.TrimSpace(app.ApplicationID) == "" {
				return "", fmt.Errorf("Android application module %s has no defaultConfig.applicationId; use --package-id", app.Module)
			}
			return app.ApplicationID, nil
		}
	}
	return "", fmt.Errorf("module %q is not an Android application module; available modules: %s", module, strings.Join(modules, ", "))
}

// Registration after evaluation and disabling configure-on-demand ensure all
// modules are configured before inspecting the Android DSL. No dependencies on
// Android tasks, applicationVariants, flavors, or build types are introduced.
const applicationInitScript = `import groovy.json.JsonOutput

gradle.projectsEvaluated {
    gradle.rootProject.tasks.register('TASK_NAME') {
        doLast {
            def apps = gradle.rootProject.allprojects.findAll {
                it.plugins.hasPlugin('com.android.application')
            }.collect { p ->
                def id = p.extensions.getByName('android').defaultConfig.applicationId
                [module: p.path, applicationId: id == null ? '' : id.toString()]
            }.sort { a, b -> a.module <=> b.module }
            new File(System.getProperty('lampa.applicationDetection.output')).setText(
                JsonOutput.toJson([version: 1, applications: apps]), 'UTF-8')
        }
    }
}
`
