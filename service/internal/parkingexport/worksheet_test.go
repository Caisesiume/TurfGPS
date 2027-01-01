package parkingexport

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

func TestWorksheet(t *testing.T) {
	v := Version{3, strings.Repeat("a", 64), "auto", "tile42", "cut3"}
	const a = "12\t0\t10\t11\t0\t1\t1"
	const b = "12\t0\t10\t11\t0\t1\t2"
	const c = "12\t0\t11\t10\t0\t1\t1"
	engine := v.prefix("engine-v1") + "3\n3\t" + c + "\t-\n2\t" + b + "\t-\n1\t" + a + "\t3\n"
	pin := sha256.Sum256([]byte(engine))
	got, err := Worksheet(v, strings.NewReader(engine), pin)
	want := v.prefix("review-worksheet-v1") + fmt.Sprintf("3\t%x\n", pin) +
		"state_id\tway\tsegment\tfrom\tto\tlo\thi\thistory\tpublic_entry\tpublic_exit\treviewer\tsource\n" +
		"1\t" + a + "\t\t\t\t\n2\t" + b + "\t\t\t\t\n3\t" + c + "\t\t\t\t\n"
	if err != nil || string(got) != want {
		t.Fatalf("%q %v", got, err)
	}
	compile := func(review []byte) (Bundle, error) {
		return Compile(v, strings.NewReader(engine), bytes.NewReader(review), pin, sha256.Sum256(review))
	}
	if _, err := compile(got); err == nil {
		t.Fatal("worksheet accepted as evidence")
	}
	rows := strings.Split(string(got), "\n")
	state := func(row int) string { return strings.Join(strings.Split(rows[row], "\t")[1:8], "\t") }
	review := v.prefix("review-input-v1") + "2\nentry\t" + state(3) + "\tfixture\tref1\nexit\t" + state(4) + "\tfixture\tref2\n"
	bundle, err := compile([]byte(review))
	if err != nil || string(bundle.Review) != v.prefix("review-v1")+"2\nentry\t"+b+"\nexit\t"+c+"\n" {
		t.Fatalf("transfer: %q %v", bundle.Review, err)
	}
	for _, bad := range []string{engine + "\n", strings.Replace(engine, "cut3", "cut4", 1), strings.Replace(engine, "\t-", "\t99", 1)} {
		if data, err := Worksheet(v, strings.NewReader(bad), sha256.Sum256([]byte(bad))); err == nil || data != nil {
			t.Fatal("accepted invalid inventory")
		}
	}
}
