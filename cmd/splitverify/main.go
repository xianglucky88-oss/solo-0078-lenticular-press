package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"local/lenticular-press/internal/split"
)

func main() {
	out := flag.String("out", "examples/split-verification", "分幅核对产物输出目录")
	checkOnly := flag.Bool("check", false, "只运行确定性断言，不写产物")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "多余参数：", flag.Args())
		os.Exit(2)
	}
	ctx := context.Background()
	if *checkOnly {
		if _, err := split.RunDemo(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "split 核对失败：", err)
			os.Exit(1)
		}
		fmt.Println("通过 split 确定性核对")
		return
	}
	if err := split.WriteDemo(ctx, *out); err != nil {
		fmt.Fprintln(os.Stderr, "split 产物生成失败：", err)
		os.Exit(1)
	}
	fmt.Printf("已写入分幅核对产物：%s\n", *out)
}
