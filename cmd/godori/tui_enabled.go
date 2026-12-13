//go:build !notui

package main

import (
	"context"
	"time"

	"github.com/JAICHANGPARK/godori/internal/analyzer"
	"github.com/JAICHANGPARK/godori/internal/i18n"
	"github.com/JAICHANGPARK/godori/internal/tui"
)

func runProjectTUI(ctx context.Context, targetDir, pattern string, lang i18n.Lang) error {
	return tui.RunProjectTUIWithLang(ctx, targetDir, pattern, lang)
}

func runLivePprofTUIWithOptions(ctx context.Context, baseURL string, interval time.Duration, opts analyzer.PprofOptions, lang i18n.Lang) error {
	return tui.RunLivePprofTUIWithOptionsAndLang(ctx, baseURL, interval, opts, lang)
}
