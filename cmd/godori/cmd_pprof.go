package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/JAICHANGPARK/godori/internal/analyzer"
	"github.com/JAICHANGPARK/godori/internal/format"
	"github.com/JAICHANGPARK/godori/internal/i18n"
	"github.com/JAICHANGPARK/godori/internal/model"
)

func cmdPprof(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("pprof", flag.ContinueOnError)
	heapFile := fs.String("heap", "", "path to offline heap.pprof file")
	goroutineFile := fs.String("goroutine", "", "path to offline goroutine (?debug=2) dump file")
	diffDur := fs.Duration("diff", 0, "optional interval for live snapshot diff (e.g. 3s)")
	samples := fs.Int("samples", 2, "number of live snapshots when --diff is set (>2 enables regression trend)")
	memLimitStr := fs.String("mem-limit", "", "memory limit for OOM risk assessment (e.g. 512MiB, 1GiB)")
	forceGC := fs.Bool("gc", false, "force GC (?gc=1) before capturing live heap profiles")
	failOnLeak := fs.Bool("fail-on-leak", false, "exit code 3 on confirmed goroutineleak, critical OOM risk, or simultaneous heap+goroutine growth")
	maxGoroutines := fs.Int("max-goroutines", 0, "exit code 3 if total goroutines exceed this threshold")
	maxHeapMB := fs.Int64("max-heap-mb", 0, "exit code 3 if live heap usage exceeds this threshold in MiB")
	watch := fs.Bool("watch", false, "continuously poll live pprof endpoint and auto-dump on OOM/leak risk")
	interval := fs.Duration("interval", 5*time.Second, "polling interval in --watch mode")
	dumpDir := fs.String("dump-dir", "", "directory to auto-save heap/goroutine dumps on risk or gate trigger")
	cooldown := fs.Duration("cooldown", 2*time.Minute, "minimum interval between auto-dumps in --watch mode")
	maxPolls := fs.Int("max-polls", 0, "optional maximum number of polls in --watch mode (0 = unlimited)")
	outFmt := fs.String("format", "text", "output format: text, json, md")
	outFile := fs.String("out", "", "optional output file path (defaults to stdout)")
	langStr := fs.String("lang", "", "output language: en, ko, zh, ja (default auto/en)")
	if err := parseFlagsPermissive(fs, args); err != nil {
		return err
	}
	f, err := format.ParseFormat(*outFmt)
	if err != nil {
		return err
	}
	lang, err := i18n.ParseLang(*langStr)
	if err != nil {
		return err
	}
	memLimitBytes, err := analyzer.ParseByteSize(*memLimitStr)
	if err != nil {
		return err
	}
	opts := analyzer.PprofOptions{
		ForceGC:       *forceGC,
		MemLimitBytes: memLimitBytes,
	}

	if *heapFile != "" || *goroutineFile != "" {
		rep, err := analyzer.AnalyzeOfflinePprof(*heapFile, *goroutineFile)
		if err != nil {
			return err
		}
		rep.OOMRisk = analyzer.EvaluateOOMRisk(rep, memLimitBytes)
		if err := writeToOutput(*outFile, func(w io.Writer) error {
			return format.WritePprofReportWithLang(w, rep, f, lang)
		}); err != nil {
			return err
		}
		return checkPprofGate(rep, *failOnLeak, *maxGoroutines, *maxHeapMB)
	}

	rest := fs.Args()
	if len(rest) == 0 {
		return fmt.Errorf("provide a pprof URL (e.g. http://localhost:6060) or --heap / --goroutine file")
	}
	url := rest[0]
	if *watch {
		return runPprofWatch(ctx, url, opts, *interval, *dumpDir, *cooldown, *maxPolls, f, lang, *failOnLeak, *maxGoroutines, *maxHeapMB)
	}
	if *diffDur > 0 {
		var diffRep *model.PprofDiffReport
		var err error
		if *samples > 2 {
			diffRep, err = analyzer.TrendLivePprof(ctx, url, *samples, *diffDur, opts)
		} else {
			diffRep, err = analyzer.DiffLivePprofWithOptions(ctx, url, *diffDur, opts)
		}
		if err != nil {
			return err
		}
		if err := writeToOutput(*outFile, func(w io.Writer) error {
			return format.WritePprofDiffReportWithLang(w, diffRep, f, lang)
		}); err != nil {
			return err
		}
		return checkPprofDiffGate(diffRep, *failOnLeak, *maxGoroutines, *maxHeapMB)
	}

	rep, err := analyzer.AnalyzeLivePprofWithOptions(ctx, url, opts)
	if err != nil {
		return err
	}
	if err := writeToOutput(*outFile, func(w io.Writer) error {
		return format.WritePprofReportWithLang(w, rep, f, lang)
	}); err != nil {
		return err
	}
	return checkPprofGate(rep, *failOnLeak, *maxGoroutines, *maxHeapMB)
}

func runPprofWatch(
	ctx context.Context,
	url string,
	opts analyzer.PprofOptions,
	interval time.Duration,
	dumpDir string,
	cooldown time.Duration,
	maxPolls int,
	f format.Format,
	lang i18n.Lang,
	failOnLeak bool,
	maxGoroutines int,
	maxHeapMB int64,
) error {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	if cooldown <= 0 {
		cooldown = 2 * time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var lastDump time.Time
	polls := 0
	for {
		polls++
		rep, err := analyzer.AnalyzeLivePprofWithOptions(ctx, url, opts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[%s] pprof poll error: %v\n", time.Now().Format("15:04:05"), err)
		} else {
			if f == format.FormatJSON {
				_ = format.WritePprofReportWithLang(os.Stdout, rep, format.FormatJSON, lang)
			} else {
				riskLvl := "ok"
				if rep.OOMRisk != nil && rep.OOMRisk.Level != "" {
					riskLvl = rep.OOMRisk.Level
				}
				fmt.Printf("[%s] goroutines=%d inuse=%s alloc=%s leaks=%d risk=%s\n",
					rep.Timestamp.Format("15:04:05"),
					rep.TotalGoroutines,
					format.HumanBytes(rep.TotalInuseBytes),
					format.HumanBytes(rep.TotalAllocBytes),
					len(rep.ConfirmedLeaks),
					strings.ToUpper(riskLvl),
				)
			}

			gateErr := checkPprofGate(rep, failOnLeak, maxGoroutines, maxHeapMB)
			shouldDump := dumpDir != "" && (gateErr != nil || len(rep.ConfirmedLeaks) > 0 || (rep.OOMRisk != nil && rep.OOMRisk.Level != "ok"))
			if shouldDump && (lastDump.IsZero() || time.Since(lastDump) >= cooldown || gateErr != nil) {
				if hp, gp, dErr := analyzer.SaveLivePprofDump(ctx, url, dumpDir, opts.ForceGC); dErr == nil {
					lastDump = time.Now()
					fmt.Fprintf(os.Stderr, "[%s] saved pre-OOM dumps: heap=%s goroutine=%s\n",
						time.Now().Format("15:04:05"), hp, gp)
				}
			}
			if gateErr != nil {
				return gateErr
			}
		}

		if maxPolls > 0 && polls >= maxPolls {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func checkPprofGate(rep *model.PprofReport, failOnLeak bool, maxGoroutines int, maxHeapMB int64) error {
	if rep == nil {
		return nil
	}
	var reasons []string
	if failOnLeak {
		if len(rep.ConfirmedLeaks) > 0 {
			reasons = append(reasons, fmt.Sprintf("%d confirmed goroutineleak cluster(s)", len(rep.ConfirmedLeaks)))
		}
		if rep.OOMRisk != nil && rep.OOMRisk.Level == "critical" {
			reasons = append(reasons, "OOM risk level is critical")
		}
	}
	if maxGoroutines > 0 && rep.TotalGoroutines > maxGoroutines {
		reasons = append(reasons, fmt.Sprintf("goroutines %d > max %d", rep.TotalGoroutines, maxGoroutines))
	}
	if maxHeapMB > 0 {
		effBytes := analyzer.EffectiveMemoryBytes(rep)
		maxBytes := maxHeapMB * 1024 * 1024
		if effBytes > maxBytes {
			reasons = append(reasons, fmt.Sprintf("heap %s > max %d MiB", format.HumanBytes(effBytes), maxHeapMB))
		}
	}
	if len(reasons) > 0 {
		return &exitError{code: 3, msg: strings.Join(reasons, "; ")}
	}
	return nil
}

func checkPprofDiffGate(diff *model.PprofDiffReport, failOnLeak bool, maxGoroutines int, maxHeapMB int64) error {
	if diff == nil {
		return nil
	}
	if err := checkPprofGate(diff.After, failOnLeak, maxGoroutines, maxHeapMB); err != nil {
		return err
	}
	if failOnLeak && diff.TotalGoroutineDelta > 0 && diff.TotalInuseBytesDelta > 0 {
		return &exitError{
			code: 3,
			msg:  fmt.Sprintf("simultaneous goroutine (%+d) and heap (%+d B) growth", diff.TotalGoroutineDelta, diff.TotalInuseBytesDelta),
		}
	}
	return nil
}
