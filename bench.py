import statistics, subprocess, sys, time
from pathlib import Path
images=sys.argv[1:]
command="""test ! -e .git && test "$(go env CGO_ENABLED)" = 1 && test "$GOMAXPROCS" = 1 && mutago --version && go test -count=1 ./internal/parser ./internal/importing"""
errors=0
results={img:[] for img in images}
print("image,run,bytes,seconds,packages,errors", flush=True)
for i in range(5):
    for img in images:
        size=int(subprocess.check_output(['docker','image','inspect','--format','{{.Size}}',img]))
        start=time.monotonic()
        p=subprocess.run(['docker','run','--rm','--cpus=2','--memory=2g','--network=none',img,'sh','-ec',command],stdout=subprocess.PIPE,text=True)
        elapsed=time.monotonic()-start
        pkgs={r.split()[1].split('/')[-1] for r in p.stdout.splitlines() if r.startswith('ok ')}
        fail=int(p.returncode!=0 or pkgs!={'parser','importing'} or 'mutago dev' not in p.stdout or '(cached)' in p.stdout)
        errors+=fail
        print(f"{img},{i+1},{size},{elapsed:.3f},{len(pkgs)},{fail}",flush=True)
        if fail: print(p.stdout,file=sys.stderr)
        results[img].append((size,elapsed))
for img,values in results.items():
    sizes,seconds=zip(*values)
    print(img, 'bytes', statistics.median(sizes),min(sizes),max(sizes), 'seconds median/min/max',*[round(f(seconds),3) for f in (statistics.median,min,max)])
print('containers',5*len(images),'errors',errors)
sys.exit(bool(errors))
