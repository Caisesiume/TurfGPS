package parkingexportcmd

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestInventory2911511(t *testing.T) {
	dir := t.TempDir()
	input, out := filepath.Join(dir, "private-expansions"), filepath.Join(dir, "private-engine")
	extract := strings.Repeat("a", 64)
	header := "\t42\t" + extract + "\tcar\ttiles\tcuts\t3\n"
	const a = "1\t1298044815\t1\t504394601\t314759192\t0\t1\t1\t"
	const b = "2\t220168920\t0\t314759192\t25599379\t0\t1\t1\t"
	const c = "3\t28638795\t0\t314759192\t1759742085\t0\t1\t1\t"
	data := "expansions-v1" + header + a + "3\t2\t0\n" + b + "-\t-\t1\n" + c + "-\t-\t1\n"
	want := "engine-v1" + header + a + "3\n" + b + "-\n" + c + "-\n"
	args := []string{
		"inventory", "-load", "42", "-extract", extract, "-profile", "car", "-tiles", "tiles",
		"-partition", "cuts", "-out", out, "-expansions", input, "-expansions-sha256", digest([]byte(data)),
	}
	refuse := func(bad []string) {
		t.Helper()
		if err := Run(bad); err == nil || strings.Contains(err.Error(), "private-") {
			t.Fatal("expected redacted refusal")
		}
		if _, err := os.Lstat(out); !os.IsNotExist(err) {
			t.Fatal("unexpected output")
		}
	}
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(input, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Repin the incomplete record to exercise coverage, independently of digest checks.
	missing := strings.Replace(data, a+"3\t2", a+"3\t-", 1)
	write(missing)
	bad := slices.Clone(args)
	bad[value(args, "-expansions-sha256")] = digest([]byte(missing))
	refuse(bad)
	write(data)
	pin := args[value(args, "-expansions-sha256")]
	for flag, wrong := range map[string]string{
		"-load": "43", "-extract": strings.Repeat("b", 64), "-profile": "auto",
		"-tiles": "old", "-partition": "other",
		"-expansions":        input + "-missing",
		"-expansions-sha256": strings.ToUpper(pin), "-out": filepath.Join(out, "absent"),
	} {
		bad := slices.Clone(args)
		bad[value(args, flag)] = wrong
		refuse(bad)
	}
	refuse(args[:len(args)-2])
	refuse(append(slices.Clone(args), "-review", "private-review"))
	refuse(append(slices.Clone(args), "-engine", "private-engine"))
	write(strings.TrimSuffix(data, "\n"))
	refuse(args)
	write(data)
	if err := Run(args); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil || string(got) != want {
		t.Fatalf("inventory %q, %v", got, err)
	}
	if info, err := os.Stat(out); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		t.Fatal("expected private engine file")
	}
	if err := os.WriteFile(out, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run(args); err == nil || strings.Contains(err.Error(), "private-") {
		t.Fatal("expected redacted refusal of existing path")
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != "keep" {
		t.Fatal("changed existing output")
	}
}
