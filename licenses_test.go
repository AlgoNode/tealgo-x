package x

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// TestLicenses keeps LICENSES.tsv complete: every file and every Go module has
// a license, and work of others has the text of its license beside it.
func TestLicenses(t *testing.T) {
	for _, problem := range unlicensed(t, os.DirFS(".")) {
		t.Error(problem)
	}

	// Planted gaps.
	const derived = "// Derived from X, Copyright (c) 2026 Y.\npackage x\n"
	for name, c := range map[string]struct {
		file, text, want string
	}{
		"complete":       {"a/own.go", "package x\n", ""},
		"unknown file":   {"b.go", "package x\n", "b.go: no license"},
		"other work":     {"a/own.go", derived, "a/own.go: derives from other work"},
		"notice":         {"c/other.go", derived, ""},
		"no such text":   {"LICENSES.tsv", "*\tMIT\tNONE\n", "LICENSES.tsv: no text NONE"},
		"unknown module": {"go.mod", "module x\n\nrequire example.com/m v1.0.0\n", "go.mod: no license for example.com/m"},
	} {
		tree := fstest.MapFS{"LICENSE": {}, "c/LICENSE": {}, "LICENSES.tsv": {Data: []byte("*.tsv\tMIT\tLICENSE\nLICENSE\tMIT\tLICENSE\ngo.mod\tMIT\tLICENSE\na/*\tMIT\tLICENSE\nc/*\tMIT, Y\tc/LICENSE\n")}}
		tree[c.file] = &fstest.MapFile{Data: []byte(c.text)}
		if got := strings.Join(unlicensed(t, tree), "; "); (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func unlicensed(t *testing.T, tree fs.FS) (problems []string) {
	t.Helper()
	list, err := fs.ReadFile(tree, "LICENSES.tsv")
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ pattern, license, text string }
	var rows []row
	for _, line := range strings.Split(strings.TrimSpace(string(list)), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		cells := strings.Split(line, "\t")
		if len(cells) != 3 || cells[1] == "" {
			t.Fatalf("LICENSES.tsv: %q", line)
		}
		rows = append(rows, row{cells[0], cells[1], cells[2]})
		if _, err := fs.Stat(tree, cells[2]); err != nil && !strings.HasPrefix(line, "go ") {
			problems = append(problems, "LICENSES.tsv: no text "+cells[2])
		}
	}
	find := func(name string) *row {
		for i := range rows {
			if ok, _ := path.Match(rows[i].pattern, name); ok {
				return &rows[i]
			}
		}
		return nil
	}
	modules := regexp.MustCompile(`(?m)^(?:require )?\s*([a-z0-9.-]+\.[a-z]+/[^\s]+) v\S+`)
	err = fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		base := path.Base(name)
		if d.IsDir() && (base == ".git" || base == "node_modules" || base == "venv" || name == "out") {
			return fs.SkipDir
		} else if d.IsDir() {
			return nil // it has no license of its own
		}
		r := find(name)
		if r == nil {
			problems = append(problems, name+": no license")
			return nil
		}
		data, err := fs.ReadFile(tree, name)
		if err != nil {
			return err
		}
		if head, _, _ := strings.Cut(string(data), "\n\n"); strings.HasPrefix(head, "// Derived from ") && r.text == "LICENSE" {
			problems = append(problems, name+": derives from other work and has our license")
		}
		if path.Base(name) == "go.mod" {
			for _, m := range modules.FindAllStringSubmatch(string(data), -1) {
				if !strings.HasPrefix(m[1], "github.com/AlgoNode/tealgo") && m[1] != "tealgo.dev/x" && find("go "+m[1]) == nil {
					problems = append(problems, name+": no license for "+m[1])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return problems
}
