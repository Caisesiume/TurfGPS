package elevation

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLatitudeBands(t *testing.T) {
	t.Parallel()
	for north, want := range map[int]int{0: 3600, 49: 3600, 50: 2400, 59: 2400, 60: 1800, 69: 1800, 70: 1200, 79: 1200, 80: 720, 84: 720, 85: 360, 89: 360} {
		for _, south := range []int{north, -north - 1} {
			if got := (tile{south: south}).columns(); got != want {
				t.Errorf("south edge %d width %d want %d", south, got, want)
			}
		}
	}
}

func TestElevationManifest(t *testing.T) {
	t.Parallel()
	line := strings.Repeat("a", 64) + "  Copernicus_DSM_COG_10_N57_00_E011_00_DEM.tif"
	south := strings.NewReplacer("N57", "S90", "E011", "W180").Replace(line)
	files, err := parseManifest([]byte(line + "\n" + south + "\n"))
	if err != nil || len(files) != 2 || files[1].south != -90 || files[1].west != -180 || files[0].west != 11 || files[0].south != 57 {
		t.Fatal(files, err)
	}
	for _, bad := range []string{"", line + "\n" + line, south + "\n" + line, line[1:], line + "\r\n", strings.Replace(line, "N57", "N90", 1), strings.Replace(line, "E011", "W000", 1), strings.Replace(line, "  ", "  ../", 1)} {
		if _, err := parseManifest([]byte(bad)); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Load(ctx, nil, "", ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tile"), []byte(line), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(line)))
	if _, err := verified(root, "tile", digest, int64(len(line))); err != nil {
		t.Fatal(err)
	}
	if _, err := verified(root, "tile", digest, 5); err == nil {
		t.Fatal("oversized file")
	}
	if _, err := verified(root, "tile", strings.Repeat("a", 64), 1<<20); err == nil {
		t.Fatal("mismatched digest")
	}
}
