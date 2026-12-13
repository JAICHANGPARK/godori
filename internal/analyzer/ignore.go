package analyzer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/JAICHANGPARK/godori/internal/model"
)

// Config holds project-level suppression and policy rules loaded from .godori.yaml.
type Config struct {
	DisableRules []string
	ExcludePaths []string
	FailOn       string
}

// LoadConfig loads .godori.yaml (or an explicit config path). When explicitPath
// is empty and .godori.yaml does not exist, an empty Config is returned.
func LoadConfig(targetDir, explicitPath string) (*Config, error) {
	cfg := &Config{}
	path := strings.TrimSpace(explicitPath)
	if path == "" {
		path = filepath.Join(targetDir, ".godori.yaml")
		if _, err := os.Stat(path); os.IsNotExist(err) {
			ymlPath := filepath.Join(targetDir, ".godori.yml")
			if _, err2 := os.Stat(ymlPath); os.IsNotExist(err2) {
				return cfg, nil
			}
			path = ymlPath
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	var section string
	for _, rawLine := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line := stripYAMLComment(rawLine)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		if strings.HasPrefix(trimmed, "- ") {
			item := unquoteYAML(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
			if item == "" {
				continue
			}
			switch section {
			case "disable_rules":
				cfg.DisableRules = append(cfg.DisableRules, strings.ToUpper(item))
			case "exclude_paths":
				cfg.ExcludePaths = append(cfg.ExcludePaths, filepath.ToSlash(item))
			}
			continue
		}

		key, val, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		section = key

		if val == "" {
			continue
		}
		// Handle inline YAML array: [A, B]
		if strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
			inner := strings.TrimSuffix(strings.TrimPrefix(val, "["), "]")
			for _, part := range strings.Split(inner, ",") {
				item := unquoteYAML(strings.TrimSpace(part))
				if item == "" {
					continue
				}
				switch key {
				case "disable_rules":
					cfg.DisableRules = append(cfg.DisableRules, strings.ToUpper(item))
				case "exclude_paths":
					cfg.ExcludePaths = append(cfg.ExcludePaths, filepath.ToSlash(item))
				}
			}
			continue
		}

		if key == "fail_on" {
			cfg.FailOn = strings.ToLower(unquoteYAML(val))
		}
	}
	return cfg, nil
}

func stripYAMLComment(line string) string {
	inSingle := false
	inDouble := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble {
				return line[:i]
			}
		}
	}
	return line
}

func unquoteYAML(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

// ParseInlineIgnores parses `//godori:ignore` (or `# godori:ignore`) directives
// in a file. A directive applies to its own line and the immediately following
// non-blank line.
func ParseInlineIgnores(filePath string) map[int]map[string]bool {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	ignores := make(map[int]map[string]bool)

	addRule := func(lineNum int, rule string) {
		m := ignores[lineNum]
		if m == nil {
			m = make(map[string]bool)
			ignores[lineNum] = m
		}
		m[rule] = true
	}

	for idx, line := range lines {
		lineNum := idx + 1
		markerIdx := strings.Index(line, "godori:ignore")
		if markerIdx < 0 {
			continue
		}
		// Ensure it's inside a comment (// or #).
		prefix := line[:markerIdx]
		if !strings.Contains(prefix, "//") && !strings.Contains(prefix, "#") {
			continue
		}

		rest := strings.TrimSpace(line[markerIdx+len("godori:ignore"):])
		// Strip optional "-- reason" suffix.
		if before, _, hasReason := strings.Cut(rest, "--"); hasReason {
			rest = strings.TrimSpace(before)
		}

		var rules []string
		if rest == "" {
			rules = []string{"*"}
		} else {
			for _, part := range strings.Split(rest, ",") {
				r := strings.ToUpper(strings.TrimSpace(part))
				if r != "" {
					rules = append(rules, r)
				}
			}
			if len(rules) == 0 {
				rules = []string{"*"}
			}
		}

		for _, r := range rules {
			addRule(lineNum, r)
		}

		// Also apply to the next non-blank line when the directive is on its own line.
		if strings.TrimSpace(strings.TrimSuffix(prefix, "//")) == "" || strings.TrimSpace(strings.TrimSuffix(prefix, "#")) == "" {
			for next := idx + 1; next < len(lines); next++ {
				if strings.TrimSpace(lines[next]) != "" {
					for _, r := range rules {
						addRule(next+1, r)
					}
					break
				}
			}
		}
	}
	return ignores
}

// ApplyFilters filters findings against .godori.yaml config and inline `//godori:ignore` directives.
func ApplyFilters(findings []model.Finding, cfg *Config) (kept []model.Finding, suppressed int) {
	if len(findings) == 0 {
		return findings, 0
	}
	disabled := make(map[string]bool)
	var excludePaths []string
	if cfg != nil {
		for _, r := range cfg.DisableRules {
			disabled[strings.ToUpper(strings.TrimSpace(r))] = true
		}
		excludePaths = cfg.ExcludePaths
	}

	ignoreCache := make(map[string]map[int]map[string]bool)
	kept = make([]model.Finding, 0, len(findings))

	for _, f := range findings {
		ruleUpper := strings.ToUpper(f.RuleID)
		if disabled[ruleUpper] {
			suppressed++
			continue
		}

		relSlash := filepath.ToSlash(f.RelFile)
		excluded := false
		for _, pat := range excludePaths {
			p := strings.TrimPrefix(pat, "./")
			if p != "" && (strings.HasPrefix(relSlash, p) || strings.Contains(relSlash, p)) {
				excluded = true
				break
			}
		}
		if excluded {
			suppressed++
			continue
		}

		if f.File != "" {
			ig, ok := ignoreCache[f.File]
			if !ok {
				ig = ParseInlineIgnores(f.File)
				ignoreCache[f.File] = ig
			}
			if lineRules := ig[f.Line]; lineRules != nil && (lineRules["*"] || lineRules[ruleUpper]) {
				suppressed++
				continue
			}
		}

		kept = append(kept, f)
	}
	return kept, suppressed
}
