//go:build !notui

package main

import (
	"context"
	"time"

	"github.com/JAICHANGPARK/godori/internal/analyzer"
	"github.com/JAICHANGPARK/godori/internal/tui"
)

func runProjectTUI(ctx context.Context, targetDir, pattern string) error {
	return tui.RunProjectTUI(ctx, targetDir, pattern)
}

func runLivePprofTUIWithOptions(ctx context.Context, baseURL string, interval time.Duration, opts analyzer.PprofOptions) error {
	return tui.RunLivePprofTUIWithOptions(ctx, baseURL, interval, opts)
}
