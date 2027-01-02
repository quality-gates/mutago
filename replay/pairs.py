import json, os, sys, subprocess, statistics as s, pathlib

D = pathlib.Path(__file__).resolve().parent
out, builds, configs = sys.argv[1:4]
data = {}
rows = []
for task in configs.split(","):
    mode, n, style, size = (task + ":::").split(":")[:4]
    size = size or "800"
    style = style or "spaces"
    for i in range(5):
        names = builds.split(",")
        for name in names if i % 2 == 0 else reversed(names):
            cmd = [str(D / (name + ".t")), "-test.run", "^TestPhysics$"]
            proc = subprocess.run(
                cmd,
                env=dict(os.environ, MODE=mode, N=n, STYLE=style, SIZE=size),
                capture_output=True,
                text=True,
                cwd=D,
            )
            assert proc.returncode == 0 and "PASS" in proc.stdout, proc
            for l in proc.stdout.splitlines():
                if not l.startswith("cost "):
                    continue
                _, label, k, b, cpu, wall, alloc, malloc = l.split()
                item = dict(
                    build=name,
                    label=label,
                    pair=i + 1,
                    runs=int(k),
                    bytes=int(b),
                    cpu_ms=int(cpu) / 1e6,
                    wall_ms=int(wall) / 1e6,
                    alloc=int(alloc),
                    malloc=int(malloc),
                    errors=0,
                )
                rows.append(item)
                data.setdefault((label, name), []).append(item)
            assert "cost " in proc.stdout, proc
    (D / (out + ".json")).write_text(json.dumps(rows, indent=1) + "\n")
    for (label, name), vs in data.items():
        if len(vs) != 5 or vs[0].get("done"):
            continue

        def ms(field):
            vals = [v[field] for v in vs]
            return "%.3f [%.3f,%.3f]" % (s.median(vals), min(vals), max(vals))

        print(
            label,
            name,
            "cpu",
            ms("cpu_ms"),
            "wall",
            ms("wall_ms"),
            "alloc",
            s.median(v["alloc"] for v in vs),
            "bytes",
            vs[0]["bytes"],
            "err=0",
            flush=True,
        )
    data.clear()
