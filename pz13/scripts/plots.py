"""Render the two measured implementations; input is make profile output."""
import json, re, statistics, sys
from pathlib import Path
import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt

root=Path(sys.argv[1] if len(sys.argv)>1 else "results")
data=json.loads((root/"measurement.json").read_text())
text=(root/"bench.txt").read_text()
benches=[statistics.median(float(x) for x in re.findall(r"(?m)^"+name+r"-\d+\s+\d+\s+([\d.]+) ns/op",text)) for name in ["BenchmarkFib","BenchmarkFibFast"]]
fig,axes=plt.subplots(1,2,figsize=(8.6,3.35),layout="constrained")
for ax,values,title,unit in [(axes[0],benches,"Время функции · n=30","нс/операцию, логарифмическая шкала"),(axes[1],[data[m]["p95_ms"] for m in ("slow","fast")],"HTTP /work · n=38","p95, мс")]:
    bars=ax.bar(["Рекурсия","Итерация"],values,color=["#54697a","#00766e"],width=.55)
    if ax is axes[0]:ax.set_yscale("log");ax.set_ylim(1,max(values)*6)
    else:ax.set_ylim(0,max(values)*1.22)
    ax.bar_label(bars,labels=[f"{v:,.2f}".replace(","," ") for v in values],padding=3,fontsize=9)
    ax.set_title(title,loc="left",fontsize=12);ax.set_ylabel(unit,fontsize=9);ax.spines[["top","right"]].set_visible(False);ax.grid(axis="y",alpha=.15)
fig.savefig(root/"before-after.png",dpi=180)
