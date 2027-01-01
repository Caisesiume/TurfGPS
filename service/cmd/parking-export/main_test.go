package parkingexportcmd

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/parkingexport"
)

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func fixture(t *testing.T) ([]string, string) {
	t.Helper()
	dir := t.TempDir()
	extract, partition := strings.Repeat("a", 64), strings.Repeat("b", 64)
	header := "\t42\t" + extract + "\tcar\ttiles\t" + partition + "\t2\n"
	const a = "10\t0\t1\t2\t0\t1\t1"
	const b = "20\t1\t2\t3\t0\t1\t2"
	const private = "\tprivate-reviewer\tprivate-source\n"
	engine := "engine-v1" + header + "1\t" + a + "\t2\n2\t" + b + "\t-\n"
	review := "review-input-v1" + header + "entry\t" + a + private + "exit\t" + b + private
	out := filepath.Join(dir, "publication")
	args := []string{"-load", "42", "-extract", extract, "-profile", "car", "-tiles", "tiles", "-partition", partition, "-out", out}
	for _, input := range []struct{ name, data string }{{"engine", engine}, {"review", review}} {
		path := filepath.Join(dir, input.name)
		if err := os.WriteFile(path, []byte(input.data), 0600); err != nil {
			t.Fatal(err)
		}
		args = append(args, "-"+input.name, path, "-"+input.name+"-sha256", digest([]byte(input.data)))
	}
	return args, out
}

func value(args []string, flag string) int {
	return slices.Index(args, flag) + 1
}

func TestPublication(t *testing.T) {
	args, out := fixture(t)
	if err := Run(args); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(out)
	if err != nil || len(files) != 3 {
		t.Fatalf("files %v, %v", files, err)
	}
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil || len(data) == 0 || strings.Contains(string(data), "private-") {
			t.Fatalf("invalid or unredacted %s: %v", name, err)
		}
		return data
	}
	turns, review := read("turns.tsv"), read("review.tsv")
	if !strings.HasPrefix(string(turns), "turns-v1\t") || !strings.HasPrefix(string(review), "review-v1\t") {
		t.Fatal("wrong artifacts")
	}
	want := map[string]any{"load": int64(42), "extract": args[value(args, "-extract")], "profile": "car", "tiles": "tiles", "partition": args[value(args, "-partition")],
		"engine_sha256": args[value(args, "-engine-sha256")], "review_input_sha256": args[value(args, "-review-sha256")],
		"turns_sha256": digest(turns), "review_sha256": digest(review)}
	canonical, err := json.Marshal(want)
	if err != nil || !bytes.Equal(read("publication.json"), append(canonical, '\n')) {
		t.Fatalf("manifest byte mismatch: %v", err)
	}
	if err := Run(args); err == nil {
		t.Fatal("republished over existing target")
	}
}

func TestRefusal(t *testing.T) {
	for _, name := range []string{"missing pin", "missing output", "uppercase", "short", "nonhex", "wrong engine", "wrong review", "missing file", "stale load", "existing directory", "existing file", "extra argument"} {
		t.Run(name, func(t *testing.T) {
			args, out := fixture(t)
			var err error
			switch name {
			case "missing pin":
				args = args[:len(args)-2]
			case "missing output":
				args[value(args, "-out")] = ""
			case "uppercase":
				args[value(args, "-engine-sha256")] = strings.ToUpper(args[value(args, "-engine-sha256")])
			case "short":
				args[value(args, "-review-sha256")] = args[value(args, "-review-sha256")][2:]
			case "nonhex":
				args[value(args, "-engine-sha256")] = strings.Repeat("z", 64)
			case "wrong engine":
				args[value(args, "-engine-sha256")] = args[value(args, "-review-sha256")]
			case "wrong review":
				args[value(args, "-review-sha256")] = args[value(args, "-engine-sha256")]
			case "missing file":
				args[value(args, "-review")] = out
			case "stale load":
				args[value(args, "-load")] = "43"
			case "existing directory":
				err = os.Mkdir(out, 0700)
			case "existing file":
				err = os.WriteFile(out, []byte("keep"), 0600)
			case "extra argument":
				args = append(args, "private-reviewer")
			}
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Dir(out)
			before, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := Run(args); err == nil || strings.Contains(err.Error(), "private-") {
				t.Fatal("expected redacted failure")
			}
			after, err := os.ReadDir(dir)
			if err != nil || len(before) != len(after) {
				t.Fatal("output or staging directory leaked")
			}
			if name == "existing directory" {
				files, err := os.ReadDir(out)
				if err != nil || len(files) != 0 {
					t.Fatal("modified existing directory")
				}
			}
			if name == "existing file" {
				data, err := os.ReadFile(out)
				if err != nil || string(data) != "keep" {
					t.Fatal("modified existing file")
				}
			}
		})
	}
}

func TestPrivateReviewDrift(t *testing.T) {
	args, out := fixture(t)
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if err := Run(args); err != nil {
		t.Fatal(err)
	}
	v := parkingexport.Version{Load: 42, Extract: args[value(args, "-extract")], Profile: "car", Tiles: "tiles", Partition: args[value(args, "-partition")]}
	path := args[value(args, "-review")]
	original := read(path)
	p := parkingexport.Pins{
		Engine:      sha256.Sum256(read(args[value(args, "-engine")])),
		ReviewInput: sha256.Sum256(original),
		Turns:       sha256.Sum256(read(filepath.Join(out, "turns.tsv"))),
		Review:      sha256.Sum256(read(filepath.Join(out, "review.tsv"))),
	}
	if !parkingexport.VerifyManifest(read(filepath.Join(out, "publication.json")), v, p) {
		t.Fatal("original publication rejected")
	}
	for _, field := range []string{"reviewer", "source"} {
		changed := bytes.ReplaceAll(original, []byte("private-"+field), []byte("private-new-"+field))
		if err := os.WriteFile(path, changed, 0600); err != nil {
			t.Fatal(err)
		}
		next := out + "-" + field
		args[value(args, "-out")] = next
		args[value(args, "-review-sha256")] = digest(changed)
		if err := Run(args); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"turns.tsv", "review.tsv"} {
			if !bytes.Equal(read(filepath.Join(out, name)), read(filepath.Join(next, name))) {
				t.Fatalf("%s changed %s", field, name)
			}
		}
		data := read(filepath.Join(next, "publication.json"))
		updated := p
		updated.ReviewInput = sha256.Sum256(changed)
		if parkingexport.VerifyManifest(data, v, p) || !parkingexport.VerifyManifest(data, v, updated) {
			t.Fatalf("%s drift not bound to input digest", field)
		}
	}
}
