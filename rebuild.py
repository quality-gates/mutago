from pathlib import Path
import io,tarfile,subprocess,statistics,re,sys
images=sys.argv[1:]
samples={k:[] for k in images}
print('variant,edit,install_seconds',flush=True)
for i in range(1,6):
    for k in images:
        context=io.BytesIO()
        with tarfile.open(f'cold-{k}.tar') as src,tarfile.open(fileobj=context,mode='w:gz',format=tarfile.GNU_FORMAT) as dst:
            for m in src:
                data=src.extractfile(m).read() if m.isfile() else b''
                if m.name=='cmd/mutago/main.go':
                    data+=b'\n'*(i+1)
                    m.size=len(data)
                dst.addfile(m,io.BytesIO(data))
        log=subprocess.run(['docker','build','--progress=plain','-f','dev.Dockerfile','-'],input=context.getvalue(),capture_output=True,check=True).stderr.decode()
        Path(f'run-{k}-{i}.log').write_text(log)
        step=re.search(r'^(#\d+) .*RUN go install ./cmd/mutago',log,re.M)[1]
        seconds=float(re.search('^'+step+r' DONE ([0-9.]+)s',log,re.M)[1])
        samples[k].append(seconds)
        print(k,i,seconds,sep=',',flush=True)
for k,values in samples.items():
    print(k,'median/min/max',statistics.median(values),min(values),max(values))
print('builds',len(images)*5,'errors 0')
