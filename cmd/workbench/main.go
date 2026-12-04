package main

import (
	"fmt"
	"os"

	"local/lenticular-press/internal/product"
	"local/lenticular-press/internal/webkit"
)

func main() {
	groups, checks := webkit.Multi(product.Routes(), product.DiagnosisRoutes())
	if err := webkit.Run(os.Args[1:], groups, checks); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
