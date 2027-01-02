from pathlib import Path
import json, os, sys, subprocess, tempfile, hashlib

D = Path(__file__).resolve().parent
for row in json.loads((D / "seven.json").read_text()):
    d = D / "fixtures" / (row["style"] + "-800")
    f = d / "fixture.go"
    orig = f.read_bytes()
    for selected in (False, True):
        results = []
        for cli in sys.argv[1:]:
            args = [
                str(D / cli),
                "--workers=1",
                "--exec-timeout=120",
                "--config",
                str(D / "fixtures/statement.yml"),
            ]
            if selected:
                args += ["--run-mutant-id", row["selected_id"]]
            with tempfile.TemporaryDirectory(dir=D) as tmp:

                def run(flags):
                    p = subprocess.run(
                        args + flags + ["."],
                        cwd=d,
                        env=dict(os.environ, TMPDIR=tmp, GOMAXPROCS="1"),
                        capture_output=True,
                        text=True,
                    )
                    msg = p.stdout + p.stderr
                    assert p.returncode == 0 and orig == f.read_bytes(), p
                    return msg

                if not selected:
                    msg = run(["--dry-run"])
                    assert "Total: 800 mutation(s)" in msg, msg
                msg = run(["--no-exec", "--do-not-remove-tmp-folder"])
                assert "Cannot do a mutation testing summary" in msg, msg
                files = sorted(
                    path
                    for path in Path(tmp).rglob("fixture.go.*")
                    if path.suffix[1:].isdigit()
                )
                assert len(files) == (1 if selected else 800), len(files)
                if selected:
                    assert (
                        files[0].name == row["selected_file"]
                        and hashlib.sha256(files[0].read_bytes()).hexdigest()
                        == row["selected_sha256"]
                    )
                results.append(
                    hashlib.sha256(
                        b"".join(
                            path.name.encode() + b"\0" + path.read_bytes() + b"\0"
                            for path in files
                        )
                    ).hexdigest()
                )
        assert len(set(results)) == 1, results
        print(
            row["style"],
            "selected" if selected else "full+dry",
            len(files),
            results[0],
            "PASS",
            flush=True,
        )
