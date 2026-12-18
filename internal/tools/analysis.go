package tools

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"augur/internal/runner"
)

func handleEdil(ctx context.Context, env *Env, _ json.RawMessage) (string, error) {
	if env.Edil == "" {
		return "", errors.New("edil is not installed")
	}
	return env.vet(ctx, "-vettool="+env.Edil)
}

func handleVet(ctx context.Context, env *Env, _ json.RawMessage) (string, error) {
	return env.vet(ctx)
}

// vet runs go vet with JSON output and summarizes it, so a large repo does
// not flood the model's context.
func (env *Env) vet(ctx context.Context, extra ...string) (string, error) {
	err := requireTrusted(env)
	if err != nil {
		return "", err
	}
	args := append(append([]string{"vet", "-json"}, extra...), ALL_PACKAGES)
	result, err := runner.Run(ctx, runner.Request{
		Box:      env.Box,
		Binary:   runner.GO,
		Args:     args,
		Dir:      env.Scope.Root(),
		Env:      []string{GOTOOLCHAIN_LOCAL, VET_GOFLAGS},
		Timeout:  env.Config.Limits.AnalysisDuration(),
		MaxBytes: env.Config.Limits.OutputBytes() * VET_OUTPUT_FACTOR,
	})
	if err != nil {
		return "", err
	}
	if result.TimedOut {
		return describe(result, env.Config.Limits.AnalysisDuration()), nil
	}
	diagnostics, parseErr := parseVet(result.Output, env.Scope.Root())
	if parseErr != nil {
		// Not JSON: usually a build error. Show it as is.
		return describe(result, env.Config.Limits.AnalysisDuration()), nil
	}
	return summarize(diagnostics), nil
}

// parseVet reads go vet -json output: "# package" lines followed by JSON
// objects of package -> analyzer -> diagnostics.
func parseVet(output string, root string) ([]diagnostic, error) {
	var jsonPart strings.Builder
	for _, line := range strings.Split(output, NEWLINE) {
		if !strings.HasPrefix(line, VET_HEADER_PREFIX) {
			jsonPart.WriteString(line + NEWLINE)
		}
	}
	decoder := json.NewDecoder(strings.NewReader(jsonPart.String()))
	var found []diagnostic
	for {
		var packages map[string]map[string]json.RawMessage
		err := decoder.Decode(&packages)
		if errors.Is(err, io.EOF) {
			return found, nil
		}
		if err != nil {
			return nil, fmt.Errorf("parse vet output: %w", err)
		}
		found = append(found, flatten(packages, root)...)
	}
}

func flatten(packages map[string]map[string]json.RawMessage, root string) []diagnostic {
	var found []diagnostic
	for _, analyzers := range packages {
		for rule, raw := range analyzers {
			var items []struct {
				Posn    string `json:"posn"`
				Message string `json:"message"`
			}
			if json.Unmarshal(raw, &items) != nil {
				// An analyzer error object, not a list of findings.
				found = append(found, diagnostic{rule: rule, message: string(raw)})
				continue
			}
			for _, item := range items {
				posn := strings.TrimPrefix(item.Posn, root+SLASH)
				found = append(found, diagnostic{rule: rule, posn: posn, message: item.Message})
			}
		}
	}
	return found
}

func summarize(diagnostics []diagnostic) string {
	if len(diagnostics) == 0 {
		return "no findings"
	}
	counts := map[string]int{}
	for _, item := range diagnostics {
		counts[item.rule]++
	}
	rules := make([]string, 0, len(counts))
	for rule := range counts {
		rules = append(rules, rule)
	}
	slices.SortFunc(rules, func(left string, right string) int {
		return cmp.Or(cmp.Compare(counts[right], counts[left]), cmp.Compare(left, right))
	})
	slices.SortFunc(diagnostics, func(left diagnostic, right diagnostic) int {
		return cmp.Compare(left.posn, right.posn)
	})
	var out strings.Builder
	fmt.Fprintf(&out, "%d findings\n\nBy rule:\n", len(diagnostics))
	for _, rule := range rules {
		fmt.Fprintf(&out, "  %5d  %s\n", counts[rule], rule)
	}
	shown := min(len(diagnostics), MAX_SUMMARY)
	fmt.Fprintf(&out, "\nFirst %d:\n", shown)
	for _, item := range diagnostics[:shown] {
		fmt.Fprintf(&out, "  %s: [%s] %s\n", item.posn, item.rule, item.message)
	}
	return out.String()
}
