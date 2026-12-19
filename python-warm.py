from statistics import median
import subprocess
for v in ['base','warm']:
    t=[]
    for i in range(5):
        p=subprocess.run(['docker','run','--rm','--cpus=2','--memory=2g','--network=none','mutago-hill:'+v,'sh','-ec','time python3 -B -m unittest discover -s scripts'],capture_output=True,text=True,check=True)
        assert 'Ran 3 tests' in p.stderr and 'OK' in p.stderr
        t.append(float(p.stderr.split('real')[1].split('m')[1].split('s')[0]))
    print(v, t, median(t), 'seconds')
