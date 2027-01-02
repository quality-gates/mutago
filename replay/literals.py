import json, random, subprocess, sys, difflib
from pathlib import Path as P

r = random.Random(350)
lines = []
for i in range(3000):
    n = r.randrange(2, 9)
    body = r.choice(["", "\n"])
    has = False
    for k in range(n):
        st = r.choice(
            [
                'x = "a"',
                '_ = "a"',
                '_ = "\f"',
                'x = "\f"',
                "x = `\f`",
                "println(1)",
                "println(1)",
                "println(x)",
                'x = "a" // comment',
                'x = "\f\f"',
                'println("\f")',
                "println(`\f`)",
                'x += "foo"',
                "x = `\f\n`",
            ]
        )
        has |= not st.startswith("_")
        body += (
            r.choice(["\t", "    ", ""])
            + st
            + r.choice(["\n"] * 6 + ["\n\n", "\n\n\n"])
        )
    if has:
        lines.append(json.dumps("package p\nfunc f(x string) {\n" + body + "}\n"))
for run in ["literals", "singletons"]:
    paths = []
    for name in sys.argv[1:]:
        base = P(name).resolve()
        go = P(name + "." + run + ".go").resolve()
        overlay = P(name + "." + run + ".json").resolve()
        source = (
            P(name + "." + run + ".tmpl")
            .read_text()
            .replace("// CASES", ",\n".join(lines) + ",")
        )
        go.write_text(source)
        overlay.write_text(
            json.dumps(
                {"Replace": {str(base / "internal/engine/literal_test.go"): str(go)}}
            )
        )
        p = subprocess.run(
            [
                "go",
                "test",
                "-overlay",
                str(overlay),
                "-run",
                "^TestLiteralParity$",
                "-count=1",
                "-v",
                "./internal/engine",
            ],
            cwd=base,
            capture_output=True,
            text=True,
        )
        assert p.returncode == 0, (p.stdout[-500:], p.stderr[:500])
        rows = [row for row in p.stdout.splitlines() if row and row[0].isdigit()]
        print(name, len(lines), len(rows), flush=True)
        assert len(rows) == (2987 if run == "singletons" else 12767)
        paths.append(rows)
    assert len(paths) == 2 and paths[0] == paths[1]
    print(run.upper() + "_OK")
