package split

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteDemoArtifactsAndDiskRecheck(t *testing.T) {
	dir := t.TempDir()
	if err := WriteDemo(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	required := []string{
		"work-order.json",
		"verification-summary.json",
		"sheet-1.png",
		"sheet-2.png",
		"sheet-3.png",
		"proof-nominal.png",
		"proof-gap-base.png",
		"proof-overlap-top.png",
		"placement-gap.json",
		"placement-overlap.json",
	}
	for _, name := range required {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("缺少产物 %s：%v", name, err)
		}
		if info.Size() == 0 {
			t.Fatalf("产物 %s 为空", name)
		}
	}
}
