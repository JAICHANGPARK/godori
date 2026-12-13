//go:build notui

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/JAICHANGPARK/godori/internal/analyzer"
)

func runProjectTUI(_ context.Context, _, _ string) error {
	return fmt.Errorf("TUI is disabled in this lightweight `notui` build; use `godori scan`, `godori padding`, `godori goroutines`, `godori bench`, or `godori pprof`")
}

func runLivePprofTUIWithOptions(_ context.Context, _ string, _ time.Duration, _ analyzer.PprofOptions) error {
	return fmt.Errorf("TUI is disabled in this lightweight `notui` build; use `godori pprof <url> --diff 3s`")
}
