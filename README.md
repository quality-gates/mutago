# Mutago development image

The Linux ARM64 image fell from 915,110,959 to 859,602,822 bytes. Docker reports the local size of all layers, including the Go base. The saved 55.5 MB is 6.07% of the starting size. Network transfer and disk space shared with other images differ.

## Reproduce the comparison

Save this evidence in a directory outside the Mutago checkout. Run these commands from that directory with Docker BuildKit and internet access. Set REPO to the checkout path. The context script uses a temporary local clone and checks both candidate tree IDs before it builds the archives.

The log label **final** refers to the first lean image, before the fix for slow source rebuilds. **deps** is the proposed image.

```sh
REPO=/path/to/mutago sh contexts.sh
for variant in base final deps
do
  docker build --no-cache -f dev.Dockerfile -t "mutago-hill:$variant" - < "cold-$variant.tar"
done
python3 rebuild.py base final deps
python3 bench.py mutago-hill:base mutago-hill:deps
sh gate.sh mutago-hill:deps
docker run --rm --cpus=2 --memory=2g mutago-hill:deps
```

The floating Go image and Alpine packages can change. See the two cold build logs for the base digest and package versions tested.

## Reading the results

Each benchmark round alternates fresh offline containers. Every container must run the CLI and both Go packages. The exploratory runs overlapped other sandbox jobs. Use their times only to screen for regressions.

The rebuild test changes whitespace in the CLI source five times. It measures the BuildKit step that installs the CLI after each edit. Its median was 1.6 seconds on the baseline, 4.4 on the first lean image and 1.5 on the proposed image. The final change moved the parser dependency into a reusable layer. The baseline and proposed ranges overlap. The test shows recovery of the regression. It cannot establish a speedup over the baseline.

Only the three hook binaries omit debug symbols. They compile in a stage without a C compiler. All three were already statically linked. The development environment retains cgo. The Mutago binary has identical bytes in the two images.

The Java experiment broke startup when the JVM required the alternate shared archive. Excluding all optional Python bytecode slowed the Python tests. Running those tests at build time cached the standard library modules they use. The build mounts only the scripts directory for that step.

[Final verification and isolated timings](verification.md) cover the proposed tree. Run `python3 verify-evidence.py` to check the recorded results.
