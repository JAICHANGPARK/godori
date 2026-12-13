//go:build notui

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/JAICHANGPARK/godori/internal/analyzer"
	"github.com/JAICHANGPARK/godori/internal/i18n"
)

func runProjectTUI(_ context.Context, _, _ string, _ i18n.Lang) error {
	return fmt.Errorf("TUI is disabled in this lightweight `notui` build; use `godori scan`, `godori padding`, `godori goroutines`, `godori bench`, or `godori pprof`")
}

func runLivePprofTUIWithOptions(_ context.Context, _ string, _ time.Duration, _ analyzer.PprofOptions, _ i18n.Lang) error {
	return fmt.Errorf("TUI is disabled in this lightweight `notui` build; use `godori pprof <url> --diff 3s`")
}
