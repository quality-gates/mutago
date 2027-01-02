from pathlib import Path
import subprocess, sys, os, tempfile

root = Path(__file__).resolve().parent
with tempfile.TemporaryDirectory(dir=root) as tmp:
    d = Path(tmp)
    src = d / "f.go"
    initial = "package p\nfunc f(x int) {\n\tx++\n\tx++\n}\n"
    (d / "f_test.go").write_text(
        'package p\nimport "testing"\nfunc TestF(t *testing.T) { f(1) }\n'
    )
    (d / "go.mod").write_text("module example.com/duplicate\n\ngo 1.26.12\n")
    src.write_text(initial)
    block = d / "block.txt"
    block.write_text("23d79057fac9fba630e3147ea3c83bf3\n")
    for build in sys.argv[1:]:
        for mode, flags, want in [
            (
                "selected",
                ["--run-mutant-id", "9c14ae67699c34490be6a403e1d5e4c6"],
                "\tx++\n\t_ = x",
            ),
            ("blacklisted", ["--blacklist", str(block)], "\t_ = x\n\tx++"),
        ]:
            with tempfile.TemporaryDirectory(dir=root) as scratch:
                p = subprocess.run(
                    [
                        str(root / build),
                        "--config",
                        str(root / "fixtures/statement.yml"),
                        "--workers=1",
                        "--exec-timeout=120",
                        "--match",
                        "^f$",
                        "--no-exec",
                        "--do-not-remove-tmp-folder",
                    ]
                    + flags
                    + ["."],
                    capture_output=True,
                    text=True,
                    cwd=d,
                    env=dict(os.environ, GOMAXPROCS="1", TMPDIR=scratch),
                )
                assert (
                    p.returncode == 0
                    and "Cannot do a mutation testing summary" in p.stdout + p.stderr
                ), p
                rows = [
                    f.read_text()
                    for f in Path(scratch).rglob("f.go.*")
                    if f.suffix[1:].isdigit()
                ]
                assert src.read_text() == initial and rows == [
                    initial.replace("\tx++\n\tx++", want)
                ], (build, mode, rows, p)
                print(build, mode, "PASS", flush=True)
