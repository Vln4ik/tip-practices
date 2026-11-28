"""Build the HTTP and pg_stat_statements figures from a completed experiment."""
import json, sys
from pathlib import Path
import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
root=Path(sys.argv[1] if len(sys.argv)>1 else "results")
v=json.loads((root/"measurement.json").read_text())
labels=["Список","По ID","Пакет 20 ID"]; keys=["list","id","batch"]
for kind,filename in [("latency","http-p95.png"),("calls","sql-calls.png"),("total","sql-time.png")]:
    fig,axes=plt.subplots(1,3,figsize=(9,3.1),layout="constrained")
    for ax,label,key in zip(axes,labels,keys):
        vals=[]
        for phase in ("baseline","optimized"):
            group=phase+"-"+key;meas=v["workload"][group];stmts=v["statements"][group]
            if kind=="latency":value=meas["p95_ms"]
            else:value=sum(float(row["calls" if kind=="calls" else "total_ms"]) for row in stmts)
            vals.append(value)
        bars=ax.bar(["До","После"],vals,color=["#54697a","#00766e"],width=.57)
        ax.set_ylim(0,max(vals)*1.24 or 1)
        ax.bar_label(bars,labels=[f"{x:g}" if kind!="total" else f"{x:.1f}" for x in vals],fontsize=9,padding=3)
        ax.set_title(label,loc="left");ax.spines[["top","right"]].set_visible(False);ax.grid(axis="y",alpha=.14)
    axes[0].set_ylabel({"calls":"Число вызовов SQL","latency":"p95, мс","total":"Суммарное время SQL, мс"}[kind])
    fig.savefig(root/filename,dpi=180);plt.close(fig)
