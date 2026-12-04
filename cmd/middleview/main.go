package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"local/lenticular-press/internal/middle"
)

func main() {
	workorderPath := flag.String("workorder", "", "path to a middle-view work order JSON; defaults to the built-in pillar verification order")
	outDir := flag.String("out", "output/middle-view", "directory for reconstructed images and reports")
	checkOnly := flag.Bool("check", false, "run acceptance checks without writing the full artifact set")
	flag.Parse()

	var order *middle.Order
	if *workorderPath != "" {
		data, err := os.ReadFile(*workorderPath)
		if err != nil {
			fatal(err)
		}
		order = &middle.Order{}
		if err := json.Unmarshal(data, order); err != nil {
			fatal(fmt.Errorf("parse work order: %w", err))
		}
	} else {
		var err error
		order, err = middle.DefaultOrder()
		if err != nil {
			fatal(err)
		}
	}

	if *checkOnly {
		report, err := middle.Verify(order)
		if err != nil {
			fatal(err)
		}
		b, _ := json.MarshalIndent(report, "", "  ")
		fmt.Println(string(b))
		if !report.Pass {
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "middle-view verification passed")
		return
	}

	result, err := middle.WriteOrder(order, *outDir)
	if err != nil {
		fatal(err)
	}
	fmt.Printf("middle-view artifacts written to %s\n", result.Dir)
	fmt.Printf("acceptance pass=%v pairs=%d max coverage conservation error=%.3g\n",
		result.Report.Pass, result.Report.PairCount, result.Report.MaxCoverageConservationErr)
	for _, name := range result.Files {
		fmt.Println(" -", name)
	}
	if !result.Report.Pass {
		os.Exit(1)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "middleview:", err)
	os.Exit(1)
}
