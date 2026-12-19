"""Render tables from the directory printed by research-pairs.sh."""

from pathlib import Path
from statistics import median
import sys

root = Path(sys.argv[1])
rows = {}
for layout, modes in (
    ("crowd", "indexed share lazy owner combo"),
    ("grid", "bins share owner"),
    ("burst", "indexed owner"),
    ("far", "indexed owner"),
):
    for mode in modes.split():
        samples = []
        for i in range(1, 7):
            lines = (root / f"{layout}-{i}-{mode}").read_text().splitlines()
            mc, phases, status = lines
            assert status == "PASS" and mc.split()[2] == f"mixed/{layout}/{mode}"
            samples.append([float(x) for x in mc.split()[3:] + phases.split()[2:7]])
        rows[layout, mode] = list(zip(*samples))

print("| Layout | Mode | p50 | p95 | p99 | Paired p99 % | CPU | Paired CPU % | B | Allocs | GC | Misses |")
print("|---" * 12 + "|")
for (layout, mode), cols in rows.items():
    base = rows[layout, "bins" if layout == "grid" else "indexed"]

    def delta(k):
        if cols is base:
            return "—"
        return f"{median(100*(a/b-1) for a,b in zip(cols[k],base[k])):+.1f}"

    p50, p95, p99, _, cpu, size, alloc = map(median, cols[:7])
    print(f"| {layout} | {mode} | {p50:.1f} | {p95:.1f} | {p99:.1f} | {delta(2)} "
          f"| {cpu:.1f} | {delta(4)} | {size:.1f} | {alloc:.2f} | {sum(cols[7]):.0f} | {sum(cols[3]):.0f} |")

print("\n| Layout | Mode | Individual p99 in run order | Input | Movement | Discovery | Projection | Publish and deliver |")
print("|---" * 8 + "|")
for (layout, mode), cols in rows.items():
    tails = ", ".join(f"{x:.0f}" for x in cols[2])
    phases = " | ".join(f"{median(x):.1f}" for x in cols[8:])
    print(f"| {layout} | {mode} | {tails} | {phases} |")
