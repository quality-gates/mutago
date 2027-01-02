from pathlib import Path
import shutil, json, subprocess, os, sys

D = Path(__file__).resolve().parent
for st in ("same", "unflat", "empty"):
    folder = D / f"fixtures/{st}-800"
    folder.mkdir(exist_ok=True)
    for name in ("go.mod", "fixture_test.go"):
        shutil.copy(D / "fixtures/tabs-800" / name, folder / name)
    src = (D / "fixtures/tabs-800/fixture.go").read_text()
    if st == "unflat":
        src = src.replace("x += 400\n", "x += 400\n\n")
    else:
        for i in range(800, 0, -1):
            src = src.replace(
                f"x += {i}\n", f"println({i-1})\n" if st == "empty" else "x += 1\n"
            )
    (folder / "fixture.go").write_text(src)
for n in (100, 200, 400):
    p = D / f"fixtures/spaces-{n}"
    p.mkdir(exist_ok=True)
    s = (D / "fixtures/spaces-800/fixture.go").read_text().splitlines(True)
    (p / "fixture.go").write_text("".join(s[: 4 + n] + s[-3:]))
for name, src in zip(sys.argv[1::2], sys.argv[2::2]):
    paths = {}
    root = D / src
    for file in ("physics_test.go", "bounds_test.go"):
        dst = D / (name + "-" + file)
        paths[str(root / "internal/engine" / file)] = str(dst)
    ov = D / (name + ".overlay.json")
    ov.write_text(json.dumps({"Replace": paths}))
    subprocess.run(
        [
            "go",
            "test",
            "-overlay=" + str(ov),
            "-c",
            "-o",
            str(D / (name + ".t")),
            "./internal/engine",
        ],
        cwd=root,
        check=True,
    )
