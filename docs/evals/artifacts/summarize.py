#!/usr/bin/env python3
"""Summarize completed run.py logs; prints JSON to stdout."""
import json
from pathlib import Path
import re
from statistics import median

assets = Path(__file__).resolve().parent
result = {}
fingerprints = set()
case_pattern = re.compile(r"^    --- (PASS|FAIL): TestSyntheticLogView/(\w+) ", re.M)
sample_pattern = re.compile(
    r"^Benchmark(\w+)-2\s+80\s+\d+ ns/op\s+(\d+) B/op\s+(\d+) allocs/op$", re.M
)
for phase in ["before", "after"]:
    log = (assets / f"{phase}.log").read_text()
    fingerprints.add(re.search(r"sha256 (\w+) contract_test.go", log).group(1))
    cases = {name: outcome for outcome, name in case_pattern.findall(log)}
    if len(cases) != 9:
        raise SystemExit(f"incomplete contract run in {phase}")
    benches = {}
    for name, size, count in sample_pattern.findall(log):
        benches.setdefault(name, []).append((int(size), int(count)))
    if set(benches) != {"Snapshot", "LatestError", "NoError"} or any(len(v) != 5 for v in benches.values()):
        raise SystemExit(f"incomplete benchmark runs in {phase}")
    result[phase] = {
        "cases": cases, "passed": list(cases.values()).count("PASS"),
        "total": len(cases),
        "medians": {name: {"B/op": median(v[0] for v in values),
                           "allocs/op": median(v[1] for v in values)}
                    for name, values in benches.items()},
    }
if len(fingerprints) != 1:
    raise SystemExit("input contract changed between phases")
print(json.dumps({"fixture_sha256": fingerprints.pop(), **result}, indent=2))
