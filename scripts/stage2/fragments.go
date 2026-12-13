// Command fragments indexes production Go declarations in detached source trees.
// Usage: go run scripts/stage2/fragments.go path/to/commitA path/to/commitB > fragments.csv
// Digests cover syntax, not imported implementations, runtime reachability or timings.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"go/ast"
	"go/build"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func name(v ast.Expr) string {
	switch n := v.(type) {
	case *ast.Ident:
		return n.Name
	case *ast.StarExpr:
		return name(n.X)
	case *ast.IndexExpr:
		return name(n.X)
	}
	return "?"
}

func main() {
	if len(os.Args) < 2 {
		log.Fatal("expected source root(s) with src/{core,mailstream,native}")
	}
	out := csv.NewWriter(os.Stdout)
	out.Write([]string{"revision", "platform", "module", "symbol", "source", "line", "last", "sha256"})
	for _, dir := range os.Args[1:] {
		for _, pkg := range []string{"mailstream", "core", "native"} {
			src := filepath.Join(dir, "src")
			err := filepath.WalkDir(filepath.Join(src, pkg), func(f string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if entry.IsDir() {
					switch entry.Name() {
					case "third_party", "testdata", "vendor":
						return filepath.SkipDir
					}
					return nil
				}
				if !strings.HasSuffix(f, ".go") || strings.HasSuffix(f, "_test.go") {
					return nil
				}
				sub, err := filepath.Rel(src, filepath.Dir(f))
				if err != nil {
					return err
				}
				root := filepath.Dir(f)
				platforms := []string{}
				for _, pair := range [][2]string{{"linux", "amd64"}, {"android", "arm64"}} {
					b := build.Default
					b.GOOS, b.GOARCH = pair[0], pair[1]
					ok, err := b.MatchFile(root, filepath.Base(f))
					if err != nil {
						panic(err)
					}
					if ok {
						platforms = append(platforms, pair[0])
					}
				}
				if len(platforms) == 0 {
					return nil
				}
				fs := token.NewFileSet()
				tree, err := parser.ParseFile(fs, f, nil, 0)
				if err != nil {
					panic(err)
				}
				for _, d := range tree.Decls {
					id := ""
					switch t := d.(type) {
					case *ast.FuncDecl:
						id = t.Name.Name
						if t.Recv != nil {
							id = name(t.Recv.List[0].Type) + "." + id
						}
						if id == "init" {
							id += filepath.Base(f)
						}
					case *ast.GenDecl:
						if t.Tok == token.IMPORT {
							continue
						}
						for _, spec := range t.Specs {
							switch z := spec.(type) {
							case *ast.TypeSpec:
								id += " " + z.Name.Name
							case *ast.ValueSpec:
								for _, e := range z.Names {
									id += " " + e.Name
								}
							}
						}
						id = t.Tok.String() + id
					}
					var text bytes.Buffer
					if err := format.Node(&text, token.NewFileSet(), d); err != nil {
						panic(err)
					}
					out.Write([]string{filepath.Base(dir), strings.Join(platforms, "+"), sub, id, filepath.Join("src", sub, filepath.Base(f)), fmt.Sprint(fs.Position(d.Pos()).Line), fmt.Sprint(fs.Position(d.End()).Line), fmt.Sprintf("%x", sha256.Sum256(text.Bytes()))})
				}
				return nil
			})
			if err != nil {
				log.Fatal(err)
			}
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		log.Fatal(err)
	}
}
