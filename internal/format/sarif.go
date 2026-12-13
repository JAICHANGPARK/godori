package format

import (
	"io"
	"path/filepath"
	"strings"

	"github.com/JAICHANGPARK/godori/internal/guidelines"
	"github.com/JAICHANGPARK/godori/internal/i18n"
	"github.com/JAICHANGPARK/godori/internal/model"
)

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules,omitempty"`
}

type sarifRule struct {
	ID               string             `json:"id"`
	Name             string             `json:"name,omitempty"`
	ShortDescription sarifMessage       `json:"shortDescription"`
	FullDescription  *sarifMessage      `json:"fullDescription,omitempty"`
	Help             *sarifMessage      `json:"help,omitempty"`
	DefaultConfig    *sarifDefaultLevel `json:"defaultConfiguration,omitempty"`
}

type sarifDefaultLevel struct {
	Level string `json:"level"`
}

type sarifResult struct {
	RuleID    string          `json:"ruleId"`
	Level     string          `json:"level"`
	Message   sarifMessage    `json:"message"`
	Locations []sarifLocation `json:"locations,omitempty"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
	Region           sarifRegion           `json:"region"`
}

type sarifArtifactLocation struct {
	URI string `json:"uri"`
}

type sarifRegion struct {
	StartLine int `json:"startLine"`
}

func writeScanSARIF(w io.Writer, r *model.ScanReport, lang i18n.Lang) error {
	findings := r.Findings
	if lang != i18n.LangEN {
		findings = localizeFindings(lang, findings)
	}

	seenRules := make(map[string]bool)
	var rules []sarifRule
	results := make([]sarifResult, 0, len(findings))

	for _, f := range findings {
		lvl := sarifLevel(f.Severity)
		if !seenRules[f.RuleID] {
			seenRules[f.RuleID] = true
			sr := sarifRule{
				ID:               f.RuleID,
				Name:             f.RuleID,
				ShortDescription: sarifMessage{Text: f.Title},
				DefaultConfig:    &sarifDefaultLevel{Level: lvl},
			}
			if items, err := guidelines.Explain([]string{f.RuleID}); err == nil && len(items) == 1 {
				sr.FullDescription = &sarifMessage{Text: items[0].Why}
				sr.Help = &sarifMessage{Text: f.Suggestion}
			} else if f.Suggestion != "" {
				sr.Help = &sarifMessage{Text: f.Suggestion}
			}
			rules = append(rules, sr)
		}

		msg := f.Title
		if f.Message != "" {
			msg = f.Title + ": " + f.Message
		}
		if f.Suggestion != "" {
			msg += " Fix: " + f.Suggestion
		}

		uri := filepath.ToSlash(f.RelFile)
		if uri == "" {
			uri = filepath.ToSlash(f.File)
		}
		res := sarifResult{
			RuleID:  f.RuleID,
			Level:   lvl,
			Message: sarifMessage{Text: msg},
		}
		if uri != "" {
			res.Locations = []sarifLocation{
				{
					PhysicalLocation: sarifPhysicalLocation{
						ArtifactLocation: sarifArtifactLocation{URI: uri},
						Region:           sarifRegion{StartLine: max(1, f.Line)},
					},
				},
			}
		}
		results = append(results, res)
	}

	doc := sarifLog{
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Version: "2.1.0",
		Runs: []sarifRun{
			{
				Tool: sarifTool{
					Driver: sarifDriver{
						Name:           "godori",
						InformationURI: "https://github.com/JAICHANGPARK/godori",
						Rules:          rules,
					},
				},
				Results: results,
			},
		},
	}
	return WriteJSON(w, doc)
}

func sarifLevel(sev string) string {
	switch strings.ToLower(strings.TrimSpace(sev)) {
	case "high":
		return "error"
	case "medium":
		return "warning"
	default:
		return "note"
	}
}
