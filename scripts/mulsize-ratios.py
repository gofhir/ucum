# Razón entre el tiempo de big.Rat y el de la cancelación cruzada, por forma y
# por tamaño en palabras, a partir de la salida de BenchmarkMulSize; más de 1 es
# que gana la cancelación cruzada (docs/plans/019-exact-cost.md, 3a.2).
# Uso: python3 scripts/mulsize-ratios.py salida-del-benchmark.txt
import re,sys,collections
d=collections.defaultdict(dict)
for l in open(sys.argv[1]):
    m=re.match(r'BenchmarkMulSize/(\w+)/(\w+)/(\w+)/w=(\d+)/(\w+)-\d+\s+\d+\s+([\d.]+) ns/op',l)
    if m:
        op,shape,kind,w,path,ns=m.groups(); d[(op,shape,kind)].setdefault(int(w),{})[path]=float(ns)
for k,v in sorted(d.items()):
    print(k, " ".join(f"{w}:{x['rat']/x['cross']:.2f}" for w,x in sorted(v.items()) if len(x)==2))
