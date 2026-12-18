package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Load reads the config named by AUGUR_CONFIG. Without it Augur runs on the
// defaults: nothing trusted, nothing allowed on the network.
func Load() (Config, error) {
	cfg := Config{}
	source := os.Getenv(CONFIG_ENV)
	if source != "" {
		data, err := os.ReadFile(source)
		if err != nil {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
		err = json.Unmarshal(data, &cfg)
		if err != nil {
			return Config{}, fmt.Errorf("parse config %s: %w", source, err)
		}
	}
	cfg = WithDefaults(cfg)
	invalid := cfg.Validate()
	if invalid != nil {
		return Config{}, invalid
	}
	return cfg, nil
}

// WithDefaults fills every unset field.
func WithDefaults(cfg Config) Config {
	if cfg.Model.BaseURL == "" {
		cfg.Model.BaseURL = DEFAULT_BASE_URL
	}
	if cfg.Git.Aliases == nil {
		cfg.Git.Aliases = []string{ALIAS_LOG, ALIAS_LOG_GRAPH, ALIAS_STATUS_SHORT, ALIAS_STATUS, ALIAS_BRANCH, ALIAS_REMOTE}
	}
	cfg.Limits.Steps = orDefault(cfg.Limits.Steps, DEFAULT_STEPS)
	cfg.Limits.ToolOutputLines = orDefault(cfg.Limits.ToolOutputLines, DEFAULT_OUTPUT_LINES)
	cfg.Limits.ToolOutputKB = orDefault(cfg.Limits.ToolOutputKB, DEFAULT_OUTPUT_KB)
	cfg.Limits.ModelTimeoutS = orDefault(cfg.Limits.ModelTimeoutS, DEFAULT_MODEL_TIMEOUT)
	cfg.Limits.ToolTimeoutS = orDefault(cfg.Limits.ToolTimeoutS, DEFAULT_TOOL_TIMEOUT)
	cfg.Limits.Tokens = orDefault(cfg.Limits.Tokens, DEFAULT_TOKENS)
	cfg.Limits.AnalysisTimeout = orDefault(cfg.Limits.AnalysisTimeout, DEFAULT_ANALYSIS)
	cfg.Limits.RunTimeoutS = orDefault(cfg.Limits.RunTimeoutS, DEFAULT_RUN_TIMEOUT)
	cfg.Limits.Procs = orDefault(cfg.Limits.Procs, DEFAULT_PROCS)
	cfg.Limits.MemoryMB = orDefault(cfg.Limits.MemoryMB, DEFAULT_MEMORY_MB)
	cfg.Limits.CPUPercent = orDefault(cfg.Limits.CPUPercent, DEFAULT_CPU_PERCENT)
	cfg.SSH = sshDefaults(cfg.SSH)
	return cfg
}

func orDefault(value int, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}

// ModelTimeout is the limit for one model call.
func (limits Limits) ModelTimeout() time.Duration {
	return time.Duration(limits.ModelTimeoutS) * time.Second
}

// ToolTimeout is the limit for one tool call.
func (limits Limits) ToolTimeout() time.Duration {
	return time.Duration(limits.ToolTimeoutS) * time.Second
}

// AnalysisDuration is the limit for edil and vet, which compile the repo.
func (limits Limits) AnalysisDuration() time.Duration {
	return time.Duration(limits.AnalysisTimeout) * time.Second
}

// RunTimeout is the limit for a whole run, every step and tool included.
func (limits Limits) RunTimeout() time.Duration {
	return time.Duration(limits.RunTimeoutS) * time.Second
}

// OutputBytes is the most a tool may return.
func (limits Limits) OutputBytes() int {
	return limits.ToolOutputKB * BYTES_PER_KB
}

// HasAlias reports whether the user allowed a git alias.
func (cfg Config) HasAlias(alias string) bool {
	return slices.Contains(cfg.Git.Aliases, alias)
}

// IsTrusted reports whether target is listed exactly in Trusted. Local paths
// are compared after resolving symlinks; URLs after dropping a trailing slash
// or .git. There are no patterns.
func (cfg Config) IsTrusted(target string) (bool, error) {
	wanted, err := normalize(target)
	if err != nil {
		return false, err
	}
	for _, entry := range cfg.Trusted {
		listed, listErr := normalize(entry)
		if listErr != nil {
			continue
		}
		if listed == wanted {
			return true, nil
		}
	}
	return false, nil
}

func normalize(target string) (string, error) {
	if IsURL(target) {
		trimmed := strings.TrimSuffix(target, URL_SEPARATOR)
		return strings.TrimSuffix(trimmed, GIT_SUFFIX), nil
	}
	expanded, err := expandHome(target)
	if err != nil {
		return "", err
	}
	absolute, err := filepath.Abs(expanded)
	if err != nil {
		return "", fmt.Errorf(TRUST_RESOLVE_FAILURES, target, err)
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", fmt.Errorf(TRUST_RESOLVE_FAILURES, target, err)
	}
	return resolved, nil
}

// IsURL reports whether target is a remote repository rather than a path.
func IsURL(target string) bool {
	return strings.HasPrefix(target, HTTPS_PREFIX)
}

func expandHome(target string) (string, error) {
	if !strings.HasPrefix(target, HOME_PREFIX) {
		return target, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf(FIND_HOME_FAILED, err)
	}
	return filepath.Join(home, strings.TrimPrefix(target, HOME_PREFIX)), nil
}

// APIKey returns the key from AUGUR_API_KEY, the file in AUGUR_API_KEY_FILE,
// or the file written by augur init, in that order.
func APIKey() (string, error) {
	key := os.Getenv(KEY_ENV)
	if key != "" {
		return key, nil
	}
	source := os.Getenv(KEY_FILE_ENV)
	if source == "" {
		defaultPath, pathErr := KeyPath()
		if pathErr != nil {
			return "", pathErr
		}
		source = defaultPath
	}
	data, err := os.ReadFile(source)
	if errors.Is(err, os.ErrNotExist) {
		return "", errors.New(NO_KEY_MESSAGE)
	}
	if err != nil {
		return "", fmt.Errorf("read key file: %w", err)
	}
	key = strings.TrimRight(string(data), KEY_LINE_TERMINATORS)
	if key == "" {
		return "", errors.New(EMPTY_KEY_MESSAGE)
	}
	return key, nil
}

// KeyPath is where augur init stores the key.
func KeyPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf(FIND_HOME_FAILED, err)
	}
	return filepath.Join(home, KEY_DIR, KEY_FILE_NAME), nil
}

// SaveKey writes the key readable by its owner only.
func SaveKey(key string) (string, error) {
	if key == "" {
		return "", errors.New(EMPTY_KEY_MESSAGE)
	}
	target, err := KeyPath()
	if err != nil {
		return "", err
	}
	err = os.MkdirAll(filepath.Dir(target), KEY_DIR_MODE)
	if err != nil {
		return "", fmt.Errorf("create key dir: %w", err)
	}
	err = os.WriteFile(target, []byte(key), KEY_FILE_MODE)
	if err != nil {
		return "", fmt.Errorf("write key: %w", err)
	}
	// WriteFile keeps the mode of an existing file; force it.
	err = os.Chmod(target, KEY_FILE_MODE)
	if err != nil {
		return "", fmt.Errorf("restrict key file: %w", err)
	}
	return target, nil
}
