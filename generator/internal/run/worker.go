package run

import (
	"os"
	"path/filepath"

	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// pythonWorker returns a worker configured for the repository layout. An
// explicit CADQA_PYTHON wins; otherwise the project virtual environment is used
// when it exists, and the generator Python package is put on PYTHONPATH.
func (e *environment) pythonWorker(pipelineStage string) *shared.PythonWorker {
	worker := shared.NewPythonWorker(pipelineStage)
	// Stable hashing is part of the execution environment: a worker must not
	// observe a different dict order between runs.
	worker.Env = append(worker.Env, "PYTHONHASHSEED=0")
	root, ok := repositoryRoot()
	if !ok {
		return worker
	}
	if os.Getenv("PYTHONPATH") == "" {
		worker.Env = append(worker.Env, "PYTHONPATH="+filepath.Join(root, "generator", "python"))
	}
	if os.Getenv("CADQA_PYTHON") == "" {
		candidate := filepath.Join(root, ".venv", "bin", "python")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			worker.Python = candidate
		}
	}
	return worker
}

func repositoryRoot() (string, bool) {
	dir, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "pyproject.toml")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
