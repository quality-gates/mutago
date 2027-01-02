import os, json, subprocess, statistics
from pathlib import Path

here = Path.cwd()
raw = {"oldx": [], "newx": []}
for name, root in [("oldx", "released"), ("newx", "work")]:
    settings = json.loads(Path(name + ".overlay.json").read_text())
    settings["Replace"][str(here / root / "internal/engine/alternating_test.go")] = str(
        here / "alternating.go"
    )
    output = here / (name + ".alternating.json")
    output.write_text(json.dumps(settings))
    subprocess.run(
        [
            "go",
            "test",
            "-overlay=" + str(output),
            "-c",
            "-o",
            str(here / (name + ".alternate")),
            "./internal/engine",
        ],
        cwd=root,
        check=True,
    )
for i in range(5):
    for name in list(raw) if i % 2 == 0 else list(reversed(raw)):
        stdout = subprocess.check_output(
            [str(here / (name + ".alternate")), "-test.run=^TestAlternating$"],
            text=True,
        )
        assert "PASS" in stdout
        _, label, n, size, cpu, wall, alloc, malloc = next(
            l.split() for l in stdout.splitlines() if l.startswith("cost ")
        )
        raw[name].append(
            dict(
                cpu_ms=int(cpu) / 1e6,
                wall_ms=int(wall) / 1e6,
                alloc=int(alloc),
                malloc=int(malloc),
            )
        )
Path("alternating.json").write_text(json.dumps(raw, indent=1) + "\n")
for name, rows in raw.items():
    print(name, {k: statistics.median(r[k] for r in rows) for k in rows[0]})
print("ALTERNATING_OK")
