package e2e

// The wiring of the lasting world: the scripted harness, a deployer that copies
// catalogue files, the file system of `store` and `summary`, and the command
// line run as a process of its own so that it can be killed.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/fixtures"
	"mosaic-agent-test/internal/harness/fake"
	"mosaic-agent-test/internal/launch"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/resultstore"
	"mosaic-agent-test/internal/resultsummary"
	"mosaic-agent-test/internal/runner"
	"mosaic-agent-test/internal/sideeffects"
	"mosaic-agent-test/internal/suitesession"
	"mosaic-agent-test/internal/workspace"
	commonharness "mosaic-common/harness"
)

const (
	cliHelperEnv  = "MOSAIC_E2E_CLI"
	cliWorldEnv   = "MOSAIC_E2E_CLI_WORLD"
	cliArgsEnv    = "MOSAIC_E2E_CLI_ARGS"
	subjectSource = "v9.0.0"
)

// runCLIProcess is this test binary acting as the command line.
func runCLIProcess() int {
	os.Unsetenv(cliHelperEnv) // the stand-ins it spawns inherit the environment
	var w lasting
	var args []string
	if err := errors.Join(
		json.Unmarshal([]byte(os.Getenv(cliWorldEnv)), &w),
		json.Unmarshal([]byte(os.Getenv(cliArgsEnv)), &args),
	); err != nil {
		fmt.Fprintln(os.Stderr, "cli process:", err)
		return cli.ExitFailure
	}
	var stdout, stderr bytes.Buffer
	code := cli.Execute(context.Background(), args, w.options(&stdout, &stderr))
	os.Stderr.Write(stderr.Bytes())
	os.Stdout.Write(stdout.Bytes())
	return code
}

// harness binds a saved suite's configuration to the scripted harness.
func (w *lasting) harness(c suitesession.HarnessConfig) (suitesession.Harness, error) {
	fixtureRoot := c.FixtureRoot
	if fixtureRoot == "" {
		fixtureRoot = w.SuiteDir
	}
	resolver, err := fixtures.NewResolver(fixtureRoot)
	if err != nil {
		return suitesession.Harness{}, err
	}
	root := c.WorkspaceRoot
	if root == "" {
		root = w.Workspace
	}
	deps := runner.Deps{
		Workspaces: workspace.NewManager(root, standinClock{}),
		Adapter: lastingAdapter{
			Adapter:  fake.New(fake.Options{SubjectTurns: w.Turns}),
			failTest: w.FailSpawnFor,
		},
		Launcher:       launch.New(lastingDecoder),
		Fixtures:       resolver,
		Effects:        sideeffects.NewApplier(resolver),
		Cost:           zeroCostProvider{},
		Clock:          standinClock{},
		Progress:       c.Progress,
		Deploy:         copyDeployer{catalog: w.Catalog},
		CatalogFolder:  w.Catalog,
		ObservedModels: selectedModelEvidence{model: scenarioSubjectModel},
	}
	return suitesession.Harness{
		Runner: scenarioTestRunner{deps: deps},
		Preflight: func(in preflight.Input) (preflight.Plan, authoring.Report) {
			if in.CatalogFolder == "" {
				in.CatalogFolder = w.Catalog
			}
			return preflight.Validate(in)
		},
	}, nil
}

// lastingDecoder keeps the error output, which names why a launch failed.
func lastingDecoder(res commonharness.Response, runErr error) (domain.SubjectResult, error) {
	sr, err := standinDecoder(res, runErr)
	sr.Stderr = res.Stderr
	return sr, err
}

// lastingAdapter is the scripted adapter that can also read back a deployed
// model, and fail to set up the runs of one test.
type lastingAdapter struct {
	*fake.Adapter
	failTest string
}

func (a lastingAdapter) SpawnPlan(ctx context.Context, s domain.SubjectUnderTest, p domain.Provisioning) (domain.SpawnPlan, error) {
	if a.failTest != "" && p.Sandbox.Key.TestName == a.failTest {
		return domain.SpawnPlan{}, errors.New("the harness cannot be set up for this test")
	}
	return a.Adapter.SpawnPlan(ctx, s, p)
}

func (a lastingAdapter) DefinitionModel(path string) (domain.DefinitionModelField, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return domain.DefinitionModelField{}, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if value, ok := strings.CutPrefix(line, "model: "); ok {
			return domain.DefinitionModelField{Present: true, Value: value}, nil
		}
	}
	return domain.DefinitionModelField{}, nil
}

// copyDeployer renders an agent by copying its catalogue file.
type copyDeployer struct{ catalog string }

func (c copyDeployer) Render(_ context.Context, req domain.RenderAgentRequest) (domain.RenderAgentResult, error) {
	key, body := req.CatalogAgentKey, []byte("A stand-in collaborator.\n")
	if key == "" {
		key = strings.TrimSuffix(filepath.Base(req.SourcePath), ".md")
	} else {
		var err error
		if body, err = os.ReadFile(filepath.Join(c.catalog, key+".md")); err != nil {
			return domain.RenderAgentResult{}, err
		}
	}
	content := "---\nmodel: " + req.Model + "\n---\n" + string(body)
	destination := filepath.Join(req.WorkspaceRoot, ".claude", "agents", key+".md")
	if err := (lastingFiles{}).WriteFile(destination, []byte(content)); err != nil {
		return domain.RenderAgentResult{}, err
	}
	return domain.RenderAgentResult{DestinationPath: destination, AgentKey: key, SourceVersion: subjectSource}, nil
}

func (c copyDeployer) Deploy(context.Context, domain.DeployRequest) (domain.DeployResult, error) {
	return domain.DeployResult{}, errors.New("no scenario deploys a catalogue orchestrator")
}

// lastingFiles is the real file system, as `store` and `summary` need it.
type lastingFiles struct{}

func (lastingFiles) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

func (lastingFiles) WriteFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func (lastingFiles) Stat(path string) (resultstore.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return resultstore.FileInfo{}, err
	}
	return resultstore.FileInfo{Name: info.Name(), IsDir: info.IsDir()}, nil
}

func (lastingFiles) MkdirAll(path string) error           { return os.MkdirAll(path, 0o755) }
func (lastingFiles) Rename(oldPath, newPath string) error { return os.Rename(oldPath, newPath) }
func (lastingFiles) Remove(path string) error             { return os.Remove(path) }

func (lastingFiles) ListDir(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}

func storeReports(req resultstore.StoreFromPathsRequest) (resultstore.StoreResult, error) {
	return resultstore.StoreFromPaths(lastingFiles{}, req)
}

func summarise(req resultsummary.SummaryRequest) (resultsummary.SummaryResult, error) {
	return resultsummary.Generate(lastingFiles{}, req)
}

func repetitionName(test string, number int) string {
	return fmt.Sprintf("%s/%d", test, number)
}
