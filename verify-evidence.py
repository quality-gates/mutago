import csv, statistics
from pathlib import Path

def read(name):
    return Path(name).read_text()

sizes = {k: int(b) for k, _, b in (x.split() for x in read('sizes.txt').splitlines())}
assert sizes['base'] == sizes['cold-base'] and sizes['deps'] == sizes['cold-deps']
assert sizes['deps'] < .95 * sizes['base']
assert sizes['deps'] - sizes['final'] == 32811 < sizes['final'] * .001
assert sizes['final'] - sizes['combined'] == 168
assert 'mutago-hill:cold-deps done' in read('build-cold-deps.log')
assert 'PASS: the real scripts' in read('gate-deps.log')
assert 'OK: type-dependent mutators' in read('gate-deps.log')
assert 'FAIL' not in read('full-deps.log')
assert len({line.split()[1] for line in read('full-deps.log').splitlines() if line.startswith('ok ')}) == 32
for name, count in [('pair.log', 10), ('pair-clean.log', 10), ('round1.log', 20), ('round2.log', 20), ('round3.log', 15)]:
    rows = list(csv.reader(read(name).splitlines()[1:count+1]))
    assert len(rows) == count
    for image,run,size,secs,pkgs,errors in rows:
        assert sizes[image.split(':')[1]] == int(size) and pkgs == '2' and errors == '0'
    for image in {row[0] for row in rows}:
        group = [r for r in rows if r[0] == image]
        assert [int(r[1]) for r in group] == [1,2,3,4,5]
        if name == 'pair-clean.log':
            print(image,statistics.median(float(r[3]) for r in group))
rows = list(csv.reader(read('rebuild.log').splitlines()[1:16]))
medians = {}
for image in ['base','final','deps']:
    group = [r for r in rows if r[0] == image]
    assert [int(r[1]) for r in group] == [1,2,3,4,5]
    medians[image] = statistics.median(float(r[2]) for r in group)
assert medians['deps'] <= min(medians['base'], medians['final'] * .8)
print(medians)
