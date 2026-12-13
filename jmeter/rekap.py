"""Merangkum file .jtl di folder hasil menjadi rekap.csv. Jalankan: python rekap.py"""
import csv
import glob
import math
import os
import sys

folder = sys.argv[1] if len(sys.argv) > 1 else "hasil"


def persentil(data, p):
    return data[max(0, math.ceil(p / 100 * len(data)) - 1)]


hasil = [["uji", "skenario", "jumlah", "per_detik", "rata_ms", "median_ms", "p95_ms", "p99_ms", "error_persen"]]
for path in sorted(glob.glob(os.path.join(folder, "*.jtl")), key=os.path.getmtime):
    with open(path, encoding="utf-8") as f:
        rows = [r for r in csv.DictReader(f) if not r["label"].startswith("Persiapan")]
    if not rows:
        continue
    lama = (max(int(r["timeStamp"]) + int(r["elapsed"]) for r in rows)
            - min(int(r["timeStamp"]) for r in rows)) / 1000
    for label in ["Login", "Pencarian", "Laporan", "Checkout", "SEMUA"]:
        pilih = [r for r in rows if label in ("SEMUA", r["label"])]
        if not pilih:
            continue
        t = sorted(int(r["elapsed"]) for r in pilih)
        gagal = sum(r["success"] != "true" for r in pilih)
        hasil.append([os.path.basename(path)[:-4], label, len(t), round(len(t) / lama, 2),
                      round(sum(t) / len(t)), persentil(t, 50), persentil(t, 95), persentil(t, 99),
                      round(100 * gagal / len(t), 2)])

with open("rekap.csv", "w", newline="") as f:
    csv.writer(f).writerows(hasil)
for row in hasil:
    print("".join(str(x).ljust(13) for x in row))
