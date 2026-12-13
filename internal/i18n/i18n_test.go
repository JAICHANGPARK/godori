package i18n

import (
	"testing"

	"github.com/JAICHANGPARK/godori/internal/model"
)

func TestParseAndDetectLang(t *testing.T) {
	cases := []struct {
		in   string
		want Lang
	}{
		{"en", LangEN},
		{"ko", LangKO},
		{"ko_KR.UTF-8", LangKO},
		{"zh", LangZH},
		{"zh-CN", LangZH},
		{"ja", LangJA},
		{"ja_JP.UTF-8", LangJA},
	}
	for _, tc := range cases {
		got, err := ParseLang(tc.in)
		if err != nil {
			t.Fatalf("ParseLang(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ParseLang(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	if _, err := ParseLang("fr"); err == nil {
		t.Fatal("expected error for unsupported language")
	}

	t.Setenv("GODORI_LANG", "ko")
	if got := DetectLang(); got != LangKO {
		t.Fatalf("expected DetectLang()=ko, got %q", got)
	}
	if got := NextLang(LangEN); got != LangKO {
		t.Fatalf("expected NextLang(en)=ko, got %q", got)
	}
	if got := NextLang(LangJA); got != LangEN {
		t.Fatalf("expected NextLang(ja)=en, got %q", got)
	}
}

func TestAllUIKeysAndRulesTranslated(t *testing.T) {
	enKeys := messages[LangEN]
	for _, lang := range []Lang{LangKO, LangZH, LangJA} {
		for k := range enKeys {
			if _, ok := messages[lang][k]; !ok {
				t.Errorf("missing UI key %q for lang %q", k, lang)
			}
		}
	}

	allRules := []string{
		"GOROUTINE_UNBOUNDED_LOOP",
		"GOROUTINE_NO_CANCEL",
		"GOROUTINE_MISSING_CANCEL",
		"GOROUTINE_WG_ADD_IN_GO",
		"MEMORY_TIME_AFTER_IN_LOOP",
		"MEMORY_DEFER_IN_LOOP",
		"RESOURCE_UNCLOSED_TICKER",
		"MEMORY_LOOP_STRING_CONCAT",
		"MEMORY_LOOP_SLICE_APPEND_NO_CAP",
		"MEMORY_UNBOUNDED_READALL",
		"RESOURCE_UNCLOSED_HTTP_BODY",
		"MEMORY_SUBSLICE_RETENTION",
		"MEMORY_UNBOUNDED_MAP_GROWTH",
		"OOM_MISSING_MEMLIMIT",
	}

	for _, lang := range []Lang{LangKO, LangZH, LangJA} {
		for _, rule := range allRules {
			title, msg, sug := LocalizeFinding(lang, model.Finding{
				RuleID:     rule,
				Title:      "en-title",
				Message:    "en-msg",
				Suggestion: "en-sug",
			})
			if title == "" || msg == "" || sug == "" || title == "en-title" {
				t.Errorf("missing translation for rule %s in lang %s", rule, lang)
			}
		}
	}
}
