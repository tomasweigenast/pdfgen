#!/usr/bin/env python3
"""Compare pdfgen with other HTML-to-PDF tools on testdata/bench/*.html.

Usage: run.py [--runs N] [--only TOOL] tool=COMMAND ...

COMMAND is a shell-split command line where {in} and {out} stand for the input
and output files, for example:

  run.py 'pdfgen=pdfgen -q {in} {out}' \
         'WeasyPrint=weasyprint {in} {out}' \
         'Chromium=node chromium.js {in} {out}'

Each case runs once to warm caches (reported as cold) and then N times; the
median of wall time, CPU time (user+sys) and peak RSS is printed as a markdown
table with the PDF size. Uses /usr/bin/time -l (macOS) or -v (Linux).
"""
import argparse, re, shlex, statistics, subprocess, sys, tempfile
from pathlib import Path

CASES = ["text", "table", "pages", "svg", "layout", "images"]
ROOT = Path(__file__).resolve().parents[2] / "testdata" / "bench"
LINUX = sys.platform.startswith("linux")


def run(cmd):
    tm = ["/usr/bin/time", "-v" if LINUX else "-l"] + cmd
    r = subprocess.run(tm, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, text=True)
    if r.returncode:
        return None
    e = r.stderr
    if LINUX:
        wall = re.search(r"Elapsed.*?(?:(\d+):)?(\d+):([\d.]+)$", e, re.M)
        w = int(wall[1] or 0) * 3600 + int(wall[2]) * 60 + float(wall[3])
        cpu = float(re.search(r"User time \(seconds\): ([\d.]+)", e)[1]) + float(
            re.search(r"System time \(seconds\): ([\d.]+)", e)[1])
        rss = int(re.search(r"Maximum resident set size \(kbytes\): (\d+)", e)[1]) / 1024
    else:
        m = re.search(r"([\d.]+) real\s+([\d.]+) user\s+([\d.]+) sys", e)
        w, cpu = float(m[1]), float(m[2]) + float(m[3])
        rss = int(re.search(r"(\d+)\s+maximum resident set size", e)[1]) / 2**20
    return w, cpu, rss


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--runs", type=int, default=5)
    ap.add_argument("tools", nargs="+")
    a = ap.parse_args()
    tools = [t.split("=", 1) for t in a.tools]
    print("| case | tool | wall s | CPU s | RSS MiB | PDF KiB |\n|---|---|---|---|---|---|")
    for case in CASES:
        for name, tpl in tools:
            out = Path(tempfile.mkdtemp()) / "out.pdf"
            cmd = [x.replace("{in}", str(ROOT / f"{case}.html")).replace("{out}", str(out))
                   for x in shlex.split(tpl)]
            run(cmd)  # warm-up
            rs = [run(cmd) for _ in range(a.runs)]
            rs = [r for r in rs if r]
            if not rs:
                print(f"| {case} | {name} | failed | | | |")
                continue
            w, c, m = (statistics.median(x[i] for x in rs) for i in range(3))
            print(f"| {case} | {name} | {w:.2f} | {c:.2f} | {m:.0f} | {out.stat().st_size/1024:.0f} |",
                  flush=True)


main()
