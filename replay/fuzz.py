from pathlib import Path as P
import random, subprocess, json

r = random.Random(11)
src = P("work/internal/engine/blockedit_test.go").read_text()
start = src.index("for _, body :=")
stop = src.index("\n\t} {", start)
cases = []
for i in range(2400):
    n = r.randint(2, 15)
    body = ""
    ng = r.random() < 0.18
    for k in range(n):
        indent = r.choice(["  \t", "    ", "\t\t", ""])
        stmt = r.choice(
            [
                "x++",
                "x += 1",
                "x += 1",
                "y--",
                "x += y",
                "x,y = y,x",
                "println(1)",
                "println(2)",
                "println(`1`)",
                "println(x)",
                "println(1) // hi",
                "x++ // y",
                "_ = x",
            ]
        )
        body += indent + stmt + ("\n\n" if ng and r.random() < 0.3 else "\n")
    cases.append(
        json.dumps(
            body
            if any(s.strip() != "_ = x" for s in body.splitlines() if s.strip())
            else body + "x++\n"
        )
    )
src = (
    src[:start]
    + "for _, body := range []string{\n"
    + ",\n".join(cases)
    + ","
    + src[stop:]
)
src = src.replace('"strings"', "")
P("varied.go").write_text(src)
root = P("work").resolve()
ov = P("varied.overlay.json").resolve()
ov.write_text(
    json.dumps(
        {
            "Replace": {
                str(root / "internal/engine/blockedit_test.go"): str(
                    P("varied.go").resolve()
                )
            }
        }
    )
)
subprocess.run(
    [
        "go",
        "test",
        "-overlay=" + str(ov),
        "-run",
        "^TestStatementEdits",
        "-count=1",
        "./internal/engine",
    ],
    cwd=root,
    check=True,
)
print("VARIED_OK")
