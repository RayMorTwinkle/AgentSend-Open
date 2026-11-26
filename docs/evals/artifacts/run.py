#!/usr/bin/env python3
"""Run the identical synthetic log reader contracts and benchmarks in a fresh module."""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

p = argparse.ArgumentParser(description=__doc__)
p.add_argument("phase", choices=["before", "after"])
p.add_argument("--root", type=Path, help="Checkout root (optional for the archived baseline).")
args = p.parse_args()
assets = Path(__file__).resolve().parent
root = args.root.resolve() if args.root else assets.parents[2]
env = {**os.environ, "GOMAXPROCS": "2", "GOWORK": "off", "GOFLAGS": "", "GOEXPERIMENT": ""}
with tempfile.TemporaryDirectory(prefix="agentsend-logview-") as folder:
    work = Path(folder)
    reader = work / "reader"
    reader.mkdir()
    (work / "go.mod").write_text("module fixture\n\ngo 1.27.1\n")
    shutil.copyfile(assets / "contract_test.go.txt", work / "contract_test.go")
    if args.phase == "before":
        archived = assets / "legacy-tail.go.txt"
        source = root / "release/internal/service/tail.go" if args.root else archived
        if source.read_bytes() != archived.read_bytes():
            raise SystemExit("baseline differs from archived source")
        shutil.copyfile(source, reader / "tail.go")
        shutil.copyfile(assets / "legacy-adapter.go.txt", reader / "adapter.go")
    else:
        candidates = [root / "release/internal/logview", root / "internal/logview"]
        directory = next((path for path in candidates if path.is_dir()), None)
        if directory is None:
            raise SystemExit("pass --root with an AgentSend checkout containing internal/logview")
        for source in directory.glob("*.go"):
            if not source.name.endswith("_test.go"):
                shutil.copyfile(source, reader / source.name)
    print(f"phase={args.phase} GOMAXPROCS=2 GOWORK=off", flush=True)
    for path in sorted([work / "contract_test.go", *reader.glob("*.go")]):
        print(f"sha256 {hashlib.sha256(path.read_bytes()).hexdigest()} {path.relative_to(work)}", flush=True)
    code = 0
    for command in [
        ["go", "version"],
        ["go", "test", "-count=1", "-v", "-run", "^TestSyntheticLogView$", "."],
        ["go", "test", "-count=5", "-benchtime=80x", "-benchmem", "-run", "^$", "-bench", ".", "."],
    ]:
        print("$ " + " ".join(command), flush=True)
        result = subprocess.run(command, env=env, cwd=work)
        print(f"exit={result.returncode}", flush=True)
        code = code or result.returncode
    raise SystemExit(code)
