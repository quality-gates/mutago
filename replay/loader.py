import json, resource, os, time, subprocess, tempfile, statistics
from pathlib import Path

root = Path(__file__).resolve().parent
cwd = root / "fixtures/spaces-800"
rows = []
for pair in range(6):
    for label in ["load", "emit"] if pair % 2 else ["emit", "load"]:
        with tempfile.TemporaryDirectory(dir=root) as tmp:
            cmd = [
                str(root / "candidate-cli"),
                "--config",
                str(root / "fixtures/statement.yml"),
                "--workers=1",
                "--exec-timeout=120",
                "--no-exec",
            ]
            if label == "load":
                cmd += ["--match", "^$"]
            if pair == 0:
                cmd += ["--do-not-remove-tmp-folder"]
            a = resource.getrusage(resource.RUSAGE_CHILDREN)
            t = time.perf_counter()
            p = subprocess.run(
                cmd + ["./..."],
                cwd=cwd,
                env=dict(os.environ, GOMAXPROCS="1", TMPDIR=tmp),
                text=True,
                capture_output=True,
            )
            wall = (time.perf_counter() - t) * 1e3
            b = resource.getrusage(resource.RUSAGE_CHILDREN)
            assert (
                p.returncode == 0
                and "Cannot do a mutation testing summary" in p.stdout + p.stderr
            ), p
            if pair == 0:
                fs = list(
                    f for f in Path(tmp).rglob("fixture.go.*") if f.suffix[1:].isdigit()
                )
                assert len(fs) == (0 if label == "load" else 800), len(fs)
            else:
                rows.append(
                    dict(
                        pair=pair,
                        label=label,
                        wall_ms=wall,
                        cpu_ms=(b.ru_utime + b.ru_stime - a.ru_utime - a.ru_stime)
                        * 1e3,
                        errors=0,
                    )
                )
(root / "load.json").write_text(json.dumps(rows, indent=1) + "\n")
for label in ["load", "emit"]:
    print(label, statistics.median(v["cpu_ms"] for v in rows if v["label"] == label))
