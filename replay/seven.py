import hashlib, json, os, pathlib, re, statistics, subprocess, tempfile, time

d = pathlib.Path(__file__).resolve().parent
orig = (d / "oldx.parity").read_text()
assert orig == (d / "newx.parity").read_text()
items = re.findall(
    r"^(\w+): (\d+) edits, (\d+) bytes, (\w+), selected (\w+)$", orig, re.M
)
assert len(items) == 7
rows = []
for style, count, nbytes, digest, id_ in items:
    cwd = d / "fixtures" / f"{style}-800"
    source = cwd / "fixture.go"
    initial = source.read_bytes()
    results = []
    for build in ["base-cli", "candidate-cli"]:
        args = [
            str(d / build),
            "--workers=1",
            "--exec-timeout=120",
            "--config",
            str(d / "fixtures/statement.yml"),
            "--run-mutant-id",
            id_,
        ]
        with tempfile.TemporaryDirectory(dir=d) as tmp:
            env = dict(os.environ, TMPDIR=tmp, GOMAXPROCS="1")
            proc = subprocess.run(
                args + ["--no-exec", "--do-not-remove-tmp-folder", "."],
                cwd=cwd,
                env=env,
                capture_output=True,
                text=True,
            )
            assert (
                proc.returncode == 0
                and "Cannot do a mutation testing summary" in proc.stdout + proc.stderr
            ), proc
            files = [
                f
                for f in pathlib.Path(tmp).rglob("fixture.go.*")
                if f.name.rsplit(".", 1)[1].isdigit()
            ]
            assert len(files) == 1, files
            assert source.read_bytes() == initial
            result = (files[0].name, hashlib.sha256(files[0].read_bytes()).hexdigest())
            results.append(result)
        print(style, build, *result, flush=True)
    assert results[0] == results[1]
    rows.append(
        dict(
            style=style,
            checked=int(count),
            bytes=int(nbytes),
            ordered_ids_checksums_and_source_sha256=digest,
            selected_id=id_,
            selected_file=results[0][0],
            selected_sha256=results[0][1],
        )
    )
(d / "seven.json").write_text(json.dumps(rows, indent=2) + "\n")
print("Selection parity: PASS")
