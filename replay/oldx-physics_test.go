package engine

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"fmt"
	"github.com/quality-gates/mutago/v2/mutator/statement"
	"go/ast"
	"go/printer"
	"hash"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

var sinkBytes []byte
var sinkHash [16]byte
var sinkIDs any

func cpuNow() int64 {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		panic(err)
	}
	return u.Utime.Nano() + u.Stime.Nano()
}
func cost(t *testing.T, label string, n int, bytes int, run func()) {
	run()
	runtime.GC()
	var m1, m2 runtime.MemStats
	runtime.ReadMemStats(&m1)
	start := time.Now()
	cpu := cpuNow()
	for range n {
		run()
	}
	cpu = cpuNow() - cpu
	wall := time.Since(start).Nanoseconds()
	runtime.ReadMemStats(&m2)
	fmt.Printf("cost %s %d %d %d %d %d %d\n", label, n, bytes, cpu/int64(n), wall/int64(n), (m2.TotalAlloc-m1.TotalAlloc)/uint64(n), (m2.Mallocs-m1.Mallocs)/uint64(n))
}
func TestPhysics(t *testing.T) {
	mode := os.Getenv("MODE")
	n, _ := strconv.Atoi(os.Getenv("N"))
	if n == 0 {
		n = 1
	}
	style := os.Getenv("STYLE")
	if style == "" {
		style = "spaces"
	}
	pkg, info, fs, file, src := makeBoundFixture(t, style)
	m := mutatorItem{Name: "statement/remove", Mutator: statement.MutatorRemoveStatement}
	walk := func(fn func(capturedMutation)) {
		i := 0
		visitEdits(context.Background(), pkg, info, file, fs, src, m, func(c capturedMutation) {
			if c.err != nil {
				t.Fatal(c.err)
			}
			fn(c)
			i++
		})
		if i != 800 {
			t.Fatal(i)
		}
	}
	ids := func() {
		v := mutantIdentities(pkg, info, fs, file, src, "fixture.go", m.Name, m.Mutator)
		if fmt.Sprint(len(v)) != os.Getenv("BLOCK") {
			t.Fatal(len(v))
		}
		sinkIDs = v
	}
	switch mode {
	case "ids":
		cost(t, "ids-"+style, n, 0, ids)
		return
	case "live":
		debug.SetGCPercent(-1)
		runtime.GC()
		var a, b runtime.MemStats
		runtime.ReadMemStats(&a)
		ids()
		runtime.GC()
		runtime.ReadMemStats(&b)
		runtime.KeepAlive(ids)
		fmt.Println("retained", style, os.Getenv("BLOCK"), int64(b.HeapAlloc)-int64(a.HeapAlloc))
		return
	case "walk":
		cost(t, "walk-"+style, n, 0, func() { walk(func(c capturedMutation) { runtime.KeepAlive(c) }) })
		return
	case "copy":
		a := bytes.Repeat([]byte{43}, 64<<20)
		b := make([]byte, len(a))
		cost(t, "copy", n, len(a), func() { copy(b, a); sinkBytes = b })
		return
	case "print":
		var block *ast.BlockStmt
		ast.Inspect(file, func(a ast.Node) bool {
			if b, ok := a.(*ast.BlockStmt); ok && len(b.List) == 800 {
				block = b
			}
			return true
		})
		if block == nil {
			t.Fatal()
		}
		cost(t, "print", n, 0, func() {
			if e := printer.Fprint(io.Discard, fs, block); e != nil {
				t.Fatal(e)
			}
			for _, stmt := range block.List {
				if e := printer.Fprint(io.Discard, fs, stmt); e != nil {
					t.Fatal(e)
				}
			}
		})
		return
	case "io", "emit", "checksums", "verify":
		dir := t.TempDir()
		root := filepath.Join(dir, "fixture.go.")
		paths := make([]string, 800)
		var data [][]byte
		total := 0
		hh := sha256.New()
		k := 0
		walk(func(c capturedMutation) {
			paths[k] = root + strconv.Itoa(k)
			buf, e := c.edit.materialize(src)
			if e != nil {
				t.Fatal(e)
			}
			data = append(data, buf)
			total += len(buf)
			fmt.Fprintf(hh, "%d:%s:%s\x00", k, stableMutationEditKey("fixture.go", src, c.edit), buf)
			k++
		})
		fmt.Printf("output %d %d %x\n", k, total, hh.Sum(nil))
		if mode == "verify" {
			return
		}
		if mode == "checksums" {
			cost(t, mode, n, total, func() {
				walk(func(c capturedMutation) {
					s := stableMutationEditKey("fixture.go", src, c.edit)
					if len(s) != 32 {
						t.Fatal(s)
					}
				})
			})
			return
		}
		cost(t, mode, n, total, func() {
			i := 0
			write := func(p []byte) {
				if e := os.WriteFile(paths[i], p, 0666); e != nil {
					t.Fatal(e)
				}
				i++
			}
			if mode == "io" {
				for _, d := range data {
					write(d)
				}
			} else {
				walk(func(c capturedMutation) {
					s := stableMutationEditKey("fixture.go", src, c.edit)
					if len(s) != 32 {
						t.Fatal(s)
					}
					buf, e := c.edit.materialize(src)
					if e != nil {
						t.Fatal(e)
					}
					write(buf)
				})
			}
			for _, p := range paths {
				if e := os.Remove(p); e != nil {
					t.Fatal(e)
				}
			}
		})
		return
	case "hash":
		if style != "spaces" {
			t.Fatal(style)
		}
		var keys [][]byte
		var last []byte
		var prefix []int
		blocks, unique, full := 0, 0, 0
		var expect [][16]byte
		walk(func(c capturedMutation) {
			rm, add := editChangedLines(src, c.edit)
			if len(rm) != 800 || len(add) != 800 {
				t.Fatal(len(rm), len(add))
			}
			key := []byte("fixture.go\x00statement/remove\x00" + strings.Join(rm, "\n") + "\n\x00" + strings.Join(add, "\n") + "\n")
			l := 0
			for l < len(last) && l < len(key) && key[l] == last[l] {
				l++
			}
			l -= l % 64
			prefix = append(prefix, l)
			keys = append(keys, key)
			expect = append(expect, md5.Sum(key))
			blocks += (len(key) + 9 + 63) / 64
			unique += (len(key)+9+63)/64 - l/64
			full += len(key)
			last = key
		})
		fmt.Println("streams", len(keys), full, blocks*64, unique*64)
		a := bytes.Repeat([]byte{'a'}, unique*64)
		cost(t, "core", n, len(a), func() { sinkHash = md5.Sum(a) })
		cost(t, "full", n, blocks*64, func() {
			for i, k := range keys {
				if md5.Sum(k) != expect[i] {
					t.Fatal(i)
				}
			}
		})
		cost(t, "fork", n, unique*64, func() {
			base := md5.New().(hash.Cloner)
			pos := 0
			for i, k := range keys {
				l := pos
				if i+1 < len(keys) {
					l = prefix[i+1]
				}
				if l < pos {
					t.Fatal("order")
				}
				base.Write(k[pos:l])
				pos = l
				h, _ := base.Clone()
				h.Write(k[l:])
				var got [16]byte
				h.Sum(got[:0])
				if got != expect[i] {
					t.Fatal(i)
				}
			}
		})
		return
	case "sparsemove", "boundary", "skew", "skewrev":
		var a, b []string
		if mode == "sparsemove" || mode == "boundary" {
			width := 1250
			if mode == "boundary" {
				width = 6250
			}
			for i := range 100000 {
				a = append(a, strconv.Itoa(i%width))
			}
			b = append(b, a...)
			x := strings.Fields(strings.Repeat("Z ", 17))
			a = append(x, a...)
			b = append(b, x...)
		} else {
			a = strings.Fields(strings.Repeat("a ", 250000) + strings.Repeat("b ", 250000))
			b = strings.Fields(strings.Repeat("b a ", 500))
			if mode == "skewrev" {
				a, b = b, a
			}
		}
		cost(t, mode, n, 0, func() {
			rm, ad := walkLineDiff(a, b)
			if mode == "sparsemove" || mode == "boundary" {
				if len(rm) != 17 || len(ad) != 17 || strings.Join(rm, "") != strings.Repeat("Z", 17) || strings.Join(ad, "") != strings.Repeat("Z", 17) {
					t.Fatal(len(rm), len(ad))
				}
			} else if len(rm) != len(a)-500 || len(ad) != len(b)-500 {
				t.Fatal(len(rm), len(ad))
			}
		})
		return
	case "reverse", "dense", "near", "interleaved", "rotate":
		var a, b []string
		size, _ := strconv.Atoi(os.Getenv("SIZE"))
		for i := range size {
			v := i
			if mode == "dense" {
				v = i * 4 / size
			}
			if mode == "rotate" {
				v = i % 64
			}
			if mode == "near" {
				v = i % 2
			}
			if mode == "interleaved" {
				v = i % 8
			}
			a = append(a, strconv.Itoa(v))
		}
		for i := range size {
			b = append(b, a[size-i-1])
		}
		if mode == "rotate" {
			b = append(append([]string{}, a[17:]...), a[:17]...)
		}
		if mode == "near" {
			copy(b, a)
			b[0] = "1"
			b[size-2] = "1"
		}
		cost(t, fmt.Sprint(mode, size), n, 0, func() {
			rm, add := walkLineDiff(a, b)
			want := size - 1
			if mode == "dense" {
				want = size * 3 / 4
			}
			if mode == "rotate" {
				want = 17
			}
			if mode == "near" {
				want = 2
			}
			if mode == "interleaved" {
				want = size - size/4 + 1
			}
			if len(rm) != want || len(add) != want {
				t.Fatal(len(rm), len(add))
			}
		})
		return
	default:
		t.Fatal(mode)
	}
}
