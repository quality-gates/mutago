import hashlib, os, pathlib, subprocess, sys, tempfile

here = pathlib.Path(__file__).resolve().parent
source = """package sample

type Counter struct { N int }
func apply(f func()) { f() }
func sum(c Counter, x int) int {
	if x > 0 {
		apply(func() { x++ })
		c.N += x
		println(Counter{N: x}.N, c.N)
		println(42)
		println(`a`, x) // trailing
		x += c.N
	}
    if x > 3 {
        c.N += x
        x += c.N
        x, c.N = c.N, x
        x++
    }
	return x
}
"""


def generated(cli, path, select):
    src = path / "fixture.go"
    original = src.read_bytes()
    with tempfile.TemporaryDirectory(dir=here) as tmp:
        command = [
            str(here / cli),
            "--no-exec",
            "--do-not-remove-tmp-folder",
            "--workers=1",
            "--exec-timeout=120",
            "--config",
            str(here / "fixtures/statement.yml"),
        ]
        if select:
            command.extend(["--run-mutant-id", select])
        p = subprocess.run(
            command + ["."],
            cwd=path,
            env=dict(os.environ, GOMAXPROCS="1", TMPDIR=tmp),
            capture_output=True,
            text=True,
        )
        assert (
            p.returncode == 0
            and "Cannot do a mutation testing summary" in p.stdout + p.stderr
        ), p
        files = sorted(
            f
            for f in pathlib.Path(tmp).rglob("fixture.go.*")
            if f.name.split(".")[-1].isdigit()
        )
        assert files and src.read_bytes() == original
        return [(f.name, f.read_bytes()) for f in files]


def check(case, path, select=None):
    a, b = [generated(cli, path, select) for cli in sys.argv[1:]]
    assert a == b, (case, [fa[0] for fa, fb in zip(a, b) if fa != fb])
    assert len(a) == 1 if select else len(a) > 1
    print(
        case,
        len(a),
        hashlib.sha256(
            b"".join(k.encode() + b"\0" + d + b"\0" for k, d in a)
        ).hexdigest(),
        "PASS",
        flush=True,
    )


with tempfile.TemporaryDirectory(dir=here) as tmp:
    d = pathlib.Path(tmp)
    (d / "go.mod").write_text("module example.com/flat\n\ngo 1.26.12\n")
    (d / "fixture_test.go").write_text(
        'package sample\nimport "testing"\nfunc TestSum(t *testing.T) { sum(Counter{}, 0) }\n'
    )
    for name, newline in [("lf", "\n"), ("crlf", "\r\n")]:
        (d / "fixture.go").write_text(source.replace("\n", newline))
        check(name, d)
