package scope

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// New locks a scope to root, which must be an existing directory.
func New(root string) (*Scope, error) {
	resolved, err := resolveDir(root)
	if err != nil {
		return nil, err
	}
	return &Scope{root: resolved}, nil
}

// Root is the resolved repo root.
func (scope *Scope) Root() string {
	return scope.root
}

// Grant allows an extra directory for this run. The denylist still applies.
func (scope *Scope) Grant(dir string) error {
	resolved, err := resolveDir(dir)
	if err != nil {
		return err
	}
	scope.grants = append(scope.grants, resolved)
	return nil
}

// Grants are the directories readable besides the root.
func (scope *Scope) Grants() []string {
	return slices.Clone(scope.grants)
}

// Resolve turns a path from the model, relative to the root or absolute,
// into an existing absolute path inside the scope. Symlinks are followed
// before checking, so a link cannot escape.
func (scope *Scope) Resolve(input string) (string, error) {
	candidate := input
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(scope.root, candidate)
	}
	candidate = filepath.Clean(candidate)
	if IsDenied(candidate) {
		return "", fmt.Errorf(DENIED_MESSAGE, input)
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", fmt.Errorf("cannot open %s: %w", input, err)
	}
	if !scope.allows(resolved) {
		return "", fmt.Errorf(OUTSIDE_FORMAT, input)
	}
	if IsDenied(resolved) {
		return "", fmt.Errorf(DENIED_MESSAGE, input)
	}
	return resolved, nil
}

// Rel shows an absolute path relative to the root when it is inside it.
func (scope *Scope) Rel(absolute string) string {
	rel, err := filepath.Rel(scope.root, absolute)
	if err != nil || !isInside(rel) {
		return absolute
	}
	return rel
}

func (scope *Scope) allows(resolved string) bool {
	bases := append([]string{scope.root}, scope.grants...)
	return slices.ContainsFunc(bases, func(base string) bool {
		rel, err := filepath.Rel(base, resolved)
		return err == nil && isInside(rel)
	})
}

func isInside(rel string) bool {
	return rel != PARENT && !strings.HasPrefix(rel, PARENT+string(filepath.Separator))
}

// IsDenied reports whether a path is a secret file or inside a .git
// directory. It looks at every component, so a secret's parent folder name
// does not matter but a .git anywhere on the way does.
func IsDenied(target string) bool {
	parts := strings.Split(filepath.ToSlash(target), "/")
	if slices.Contains(parts, GIT_DIR) {
		return true
	}
	return isSecret(filepath.Base(target))
}

func isSecret(name string) bool {
	if name == ENV_EXAMPLE {
		return false
	}
	if matches(ENV_PATTERN, name) {
		return true
	}
	return slices.ContainsFunc(secretPatterns(), func(pattern string) bool {
		return matches(pattern, name)
	})
}

// matches treats a malformed pattern as no match; the patterns are constants.
func matches(pattern string, name string) bool {
	hit, err := filepath.Match(pattern, name)
	return err == nil && hit
}

func resolveDir(dir string) (string, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf(RESOLVE_FAILED, dir, err)
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", fmt.Errorf(RESOLVE_FAILED, dir, err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("stat %s: %w", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", dir)
	}
	return resolved, nil
}
