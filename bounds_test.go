package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/quality-gates/mutago/v2"
	"github.com/quality-gates/mutago/v2/mutator/statement"
	"go/ast"
	goparser "go/parser"
	"go/printer"
	"go/token"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func makeBoundFixture(t testing.TB, style string) (*types.Package, *types.Info, *token.FileSet, *ast.File, []byte) {
	src, err := os.ReadFile(os.Getenv("D") + "/fixtures/" + style + "-800/fixture.go")
	if err != nil {
		t.Fatal(err)
	}
	fs := token.NewFileSet()
	f, err := goparser.ParseFile(fs, "fixture.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Scopes: map[ast.Node]*types.Scope{}}
	pkg, err := new(types.Config).Check("fixture", fs, []*ast.File{f}, info)
	if err != nil {
		t.Fatal(err)
	}
	return pkg, info, fs, f, src
}
func TestBoundParity(t *testing.T) {
	for _, style := range []string{"spaces", "mixed", "tabs", "repeated"} {
		pkg, info, fs, f, src := makeBoundFixture(t, style)
		ids := mutantIdentities(pkg, info, fs, f, src, "fixture.go", "statement/remove", statement.MutatorRemoveStatement)
		h := sha256.New()
		n := 0
		total := 0
		selected := ""
		err := mutago.VisitMutations(context.Background(), pkg, info, f, statement.MutatorRemoveStatement, func(m mutago.PositionedMutation) error {
			e, err := captureMutationEdit(fs, m.Node, m.Start, m.End, src)
			if err != nil {
				return err
			}
			data, err := e.materialize(src)
			if err != nil {
				return err
			}
			id := ids[e.key()]
			if id == "" {
				t.Fatal("empty ID")
			}
			if n == 399 {
				selected = id
			}
			fmt.Fprintf(h, "%d:%s:%s:%s\x00", n, id, stableMutationEditKey("fixture.go", src, e), data)
			total += len(data)
			n++
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("%s: %d edits, %d bytes, %x, selected %s\n", style, n, total, h.Sum(nil), selected)
	}
}
func BenchmarkBounds(b *testing.B) {
	pkg, info, fs, f, src := makeBoundFixture(b, "spaces")
	for _, mode := range []string{"walk", "printer", "capture"} {
		b.Run(mode, func(b *testing.B) {
			for b.Loop() {
				n := 0
				err := mutago.VisitMutations(context.Background(), pkg, info, f, statement.MutatorRemoveStatement, func(m mutago.PositionedMutation) error {
					n++
					switch mode {
					case "printer":
						return printer.Fprint(io.Discard, fs, m.Node)
					case "capture":
						_, err := captureMutationEdit(fs, m.Node, m.Start, m.End, src)
						return err
					}
					return nil
				})
				if err != nil || n != 800 {
					b.Fatal(n, err)
				}
			}
		})
	}
	b.Run("copy", func(b *testing.B) {
		data := bytes.Repeat([]byte{55}, 64<<20)
		dst := make([]byte, len(data))
		copy(dst, data)
		b.SetBytes(int64(len(data)))
		for b.Loop() {
			copy(dst, data)
		}
	})
	b.Run("write", func(b *testing.B) {
		d := b.TempDir()
		names := make([]string, 800)
		for i := range names {
			names[i] = filepath.Join(d, fmt.Sprintf("fixture.go.%d", i))
		}
		b.SetBytes(int64(len(names) * len(src)))
		for b.Loop() {
			for _, name := range names {
				if err := os.WriteFile(name, src, 0666); err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			for _, name := range names {
				if err := os.Remove(name); err != nil {
					b.Fatal(err)
				}
			}
			b.StartTimer()
		}
	})
}
