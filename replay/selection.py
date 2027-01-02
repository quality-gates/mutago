from pathlib import Path
import hashlib, json, os, resource, statistics, subprocess, tempfile, time

root = Path(__file__).resolve().parent
out = []
for case in json.loads((root / "seven.json").read_text()):
    if case["style"] not in ("spaces", "repeated"):
        continue
    folder = root / "fixtures" / (case["style"] + "-800")
    source = folder / "fixture.go"
    original = source.read_bytes()
    builds = ["base-cli", "candidate-cli"]
    for pair in range(6):
        for build in builds if pair % 2 else reversed(builds):
            with tempfile.TemporaryDirectory(dir=root) as tmp:
                cmd = [
                    str(root / build),
                    "--workers=1",
                    "--exec-timeout=120",
                    "--config",
                    str(root / "fixtures/statement.yml"),
                    "--no-exec",
                    "--run-mutant-id",
                    case["selected_id"],
                    "--do-not-remove-tmp-folder",
                    ".",
                ]
                env = dict(os.environ, TMPDIR=tmp, GOMAXPROCS="1")
                a = resource.getrusage(resource.RUSAGE_CHILDREN)
                start = time.perf_counter()
                p = subprocess.run(
                    cmd, cwd=folder, env=env, text=True, capture_output=True
                )
                wall = time.perf_counter() - start
                b = resource.getrusage(resource.RUSAGE_CHILDREN)
                cpu = b.ru_utime + b.ru_stime - a.ru_utime - a.ru_stime
                assert (
                    p.returncode == 0
                    and "Cannot do a mutation testing summary" in p.stdout + p.stderr
                ), p
                files = [
                    f for f in Path(tmp).rglob("fixture.go.*") if f.suffix[1:].isdigit()
                ]
                assert (
                    source.read_bytes() == original
                    and len(files) == 1
                    and files[0].name == case["selected_file"]
                )
                digest = hashlib.sha256(files[0].read_bytes()).hexdigest()
                assert digest == case["selected_sha256"]
                if pair:
                    out.append(
                        dict(
                            style=case["style"],
                            build=build,
                            pair=pair,
                            cpu_ms=cpu * 1000,
                            wall_ms=wall * 1000,
                            sha256=digest,
                            errors=0,
                        )
                    )
    for build in builds:
        for key in ("cpu_ms", "wall_ms"):
            series = sorted(
                row[key]
                for row in out
                if row["style"] == case["style"] and row["build"] == build
            )
            print(
                case["style"], build, key, statistics.median(series), series, flush=True
            )
(root / "selection.json").write_text(json.dumps(out, indent=1) + "\n")
print("SELECTION_OK")
