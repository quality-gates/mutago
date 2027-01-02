from pathlib import Path
import subprocess, sys, os, tempfile

root = Path(__file__).resolve().parent
with tempfile.TemporaryDirectory(dir=root) as tmp:
    d = Path(tmp)
    src = d / "f.go"
    (d / "f_test.go").write_text(
        'package p\nimport "testing"\nfunc TestF(t *testing.T) { f("") }\n'
    )
    (d / "go.mod").write_text("module example.com/literals\n\ngo 1.26.12\n")
    block = d / "block.txt"
    config = d / "config.yml"
    start = 'package p\nfunc f(x string) {\n\tx = "a"\n'
    for quote, mid, checksum in [
        ('"', "9cb9159ba756b71a9851f10ca5dc6892", "fef6ac76a9c834dd43cb35102fe1623f"),
        ("`", "6b69fef2e26204007b394dcf1ab35bd6", "9cb35ffb112d13527d07eb3faa28f4c1"),
    ]:
        initial = start + "\tx = " + quote + "\f" + quote + "\n\n}\n"
        src.write_text(initial)
        block.write_text(checksum + "\n")
        for mode, flags, want in [
            ("selected", ["--run-mutant-id", mid], [start + "\t_ = x\n}\n"]),
            ("filtered", [], [start + "\t_ = x\n\n}\n"]),
            ("blacklisted", ["--blacklist", str(block)], []),
            ("filtered-selection", ["--run-mutant-id", mid], []),
        ]:
            config.write_text(
                "json_output: false\nenable_mutators: [statement/remove]\n"
                + ("" if mode == "selected" else "ignore_source_lines: ['x = \"a\"']\n")
            )
            ref = None
            for build in sys.argv[1:]:
                with tempfile.TemporaryDirectory(dir=root) as scratch:
                    p = subprocess.run(
                        [
                            str(root / build),
                            "--config",
                            str(config),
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
                    rows = [
                        f.read_bytes().decode()
                        for f in Path(scratch).rglob("f.go.*")
                        if f.suffix[1:].isdigit()
                    ]
                    assert src.read_text() == initial and rows == want, (
                        build,
                        mode,
                        rows,
                        p,
                    )
                    assert (p.returncode != 0) == (mode == "filtered-selection"), (
                        build,
                        p,
                    )
                    if ref is None:
                        ref = p.returncode
                    assert p.returncode == ref
                    print(build, quote, mode, p.returncode, "PASS", flush=True)
