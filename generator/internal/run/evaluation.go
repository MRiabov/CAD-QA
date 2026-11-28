package run

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/MRiabov/CAD-QA/generator/internal/evaluation"
)

// evalCommand owns the evaluation tools. They read an exported release table
// and take no run lock; they are not pipeline stages.
func evalCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	_ = ctx
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: generator eval <prompt-only|grade> [flags]")
		return ExitBlocked
	}
	switch args[0] {
	case "prompt-only":
		return promptOnlyCommand(args[1:], stdout, stderr)
	case "grade":
		return gradeCommand(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprintln(stdout, "usage: generator eval <prompt-only|grade> [flags]")
		return ExitOK
	default:
		fmt.Fprintf(stderr, "unknown eval command %q\n", args[0])
		return ExitBlocked
	}
}

func promptOnlyCommand(args []string, stdout, stderr io.Writer) int {
	flags := newFlagSet("eval prompt-only", stderr)
	var releasePath, outputPath string
	flags.StringVar(&releasePath, "release", "", "release.parquet to project")
	flags.StringVar(&outputPath, "out", "", "prompt-only.parquet to write")
	if code := parseFlags(flags, args); code != ExitOK {
		return code
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %v\n", flags.Args())
		return ExitBlocked
	}
	if releasePath == "" || outputPath == "" {
		return reportError(&UsageError{Message: "eval prompt-only: --release and --out are required"}, stderr)
	}
	output, err := evaluation.WritePromptOnlyView(evaluation.PromptOnlyInput{
		ReleasePath: releasePath,
		OutputPath:  outputPath,
	})
	if err != nil {
		return reportError(&BlockedError{Message: err.Error()}, stderr)
	}
	if err := writeJSON(stdout, output); err != nil {
		return reportError(&BlockedError{Message: err.Error()}, stderr)
	}
	return ExitOK
}

func gradeCommand(args []string, stdout, stderr io.Writer) int {
	flags := newFlagSet("eval grade", stderr)
	var releasePath, responsesPath, outputPath string
	flags.StringVar(&releasePath, "release", "", "release.parquet with the gold answers")
	flags.StringVar(&responsesPath, "responses", "", "harness responses JSONL")
	flags.StringVar(&outputPath, "out", "", "grades.parquet to write")
	if code := parseFlags(flags, args); code != ExitOK {
		return code
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %v\n", flags.Args())
		return ExitBlocked
	}
	if releasePath == "" || responsesPath == "" || outputPath == "" {
		return reportError(&UsageError{Message: "eval grade: --release, --responses, and --out are required"}, stderr)
	}
	output, err := evaluation.GradeFile(evaluation.GradeInput{
		ReleasePath:   releasePath,
		ResponsesPath: responsesPath,
		OutputPath:    outputPath,
	})
	if err != nil {
		return reportError(&BlockedError{Message: err.Error()}, stderr)
	}
	if err := writeJSON(stdout, output.Summary); err != nil {
		return reportError(&BlockedError{Message: err.Error()}, stderr)
	}
	return ExitOK
}

func writeJSON(output io.Writer, value any) error {
	encoder := json.NewEncoder(output)
	return encoder.Encode(value)
}
