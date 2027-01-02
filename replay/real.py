import argparse, resource
import hashlib
import json
import os
import pathlib
import statistics
import subprocess
import tempfile
import time

here = pathlib.Path(__file__).resolve().parent
p = argparse.ArgumentParser()
p.add_argument("binaries", nargs="+")
p.add_argument("--samples", type=int, default=5)
p.add_argument("--cases", default="spaces-800,tabs-800,tree")
p.add_argument("--output", required=True)
a = p.parse_args()


def fixture(case):
    d = here / "fixtures" / case
    d.mkdir(parents=True, exist_ok=True)
    (d / "go.mod").write_text("module example.com/blocks\n\ngo 1.26.12\n")
    (d / "fixture_test.go").write_text(
        'package fixture\nimport "testing"\nfunc TestZero(t *testing.T) { if Sum(0) != 0 { t.Fatal("zero") } }\n'
    )
    indent, size = case.split("-")
    tab = "  " if indent == "spaces" else "\t"
    src = "package fixture\n\nfunc Sum(x int) int {\n" + f"{tab}if x > 0 {{\n"
    for i in range(int(size)):
        inner = (
            "    "
            if indent in ("mixed", "repeated") and (i % 2 == 0 or i == int(size) - 1)
            else tab * 2
        )
        val = (i % 3 if indent == "repeated" else i) + 1
        src += f"{inner}x += {val}\n"
    src += f"{tab}}}\n{tab}return x\n}}\n"
    (d / "fixture.go").write_text(src)
    return d, int(size)


def measure(binary, d, config, preserve=False):
    with tempfile.TemporaryDirectory(dir=here) as tmp:
        env = dict(os.environ, GOMAXPROCS="1", TMPDIR=tmp)
        cmd = [
            str(binary),
            "--workers=1",
            "--exec-timeout=120",
            "--config",
            str(config),
            "--no-exec",
        ]
        if preserve:
            cmd += ["--do-not-remove-tmp-folder"]
        source = d / "fixture.go"
        before = source.read_bytes() if source.exists() else None
        cpu0 = resource.getrusage(resource.RUSAGE_CHILDREN)
        start = time.monotonic()
        r = subprocess.run(
            cmd + ["./..."], cwd=d, env=env, capture_output=True, text=True
        )
        elapsed = time.monotonic() - start
        if (
            r.returncode
            or "Cannot do a mutation testing summary" not in r.stdout + r.stderr
            or "Cannot write mutation" in r.stderr
        ):
            raise RuntimeError(f"{r.returncode}\n{r.stdout}\n{r.stderr}")
        if before is not None and before != source.read_bytes():
            raise RuntimeError("source not restored")
        cpu = resource.getrusage(resource.RUSAGE_CHILDREN)
        result = {
            "elapsed_s": elapsed,
            "cpu_s": cpu.ru_utime + cpu.ru_stime - cpu0.ru_utime - cpu0.ru_stime,
            "exit": r.returncode,
        }
        if preserve:
            import re

            mutants = sorted(
                x
                for x in pathlib.Path(tmp).glob("mutago-*/**/*")
                if x.is_file() and re.search(r"\.go\.\d+$", x.name)
            )
            h = hashlib.sha256()
            for m in mutants:
                h.update(m.name.encode() + b"\0" + m.read_bytes() + b"\0")
            result |= {"generated": len(mutants), "sha256": h.hexdigest()}
        return result


rows = []
configs = here / "fixtures"
configs.mkdir(exist_ok=True)
statement = configs / "statement.yml"
statement.write_text("json_output: false\nenable_mutators: [statement/remove]\n")
all_mutators = configs / "all.yml"
all_mutators.write_text("json_output: false\n")
for case in a.cases.split(","):
    if case == "tree":
        d, n, config = here / "released", None, all_mutators
    else:
        d, n = fixture(case)
        config = statement
    checked = {}
    for name in a.binaries:
        r = measure(here / name, d, config, preserve=True)
        if (n is not None and n != r["generated"]) or r["generated"] == 0:
            raise RuntimeError((case, n, r))
        checked[name] = r
    expected = {(r["generated"], r["sha256"]) for r in checked.values()}
    assert len(expected) == 1, (case, checked)
    cpus = {name: [] for name in a.binaries}
    data = {name: [] for name in a.binaries}
    for i in range(a.samples):
        names = a.binaries if i % 2 == 0 else list(reversed(a.binaries))
        for name in names:
            trial = measure(here / name, d, config)
            data[name].append(trial["elapsed_s"])
            cpus[name].append(trial["cpu_s"])
    for name, vals in data.items():
        summary = {
            "case": case,
            "binary": name,
            "cpu_s": cpus[name],
            "cpu_median_s": statistics.median(cpus[name]),
            "samples_s": vals,
            "median_s": statistics.median(vals),
            "range_s": [min(vals), max(vals)],
            "errors": 0,
            "generated": checked[name]["generated"],
            "sha256": checked[name]["sha256"],
        }
        print(json.dumps(summary), flush=True)
        rows.append(summary)
    (here / a.output).write_text(json.dumps(rows, indent=2) + "\n")
