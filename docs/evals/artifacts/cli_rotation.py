#!/usr/bin/env python3
"""Check the private CLI's real service logs -f entry point, using a disposable home."""
import os
from pathlib import Path
import select
import subprocess
import sys
import tempfile

root = Path(sys.argv[1]).resolve()
with tempfile.TemporaryDirectory(prefix="agentsend-cli-eval-") as folder:
    work = Path(folder)
    binary = work / "agentsend"
    subprocess.run(["go", "build", "-o", binary, "./cmd/agentsend"], cwd=root / "release", check=True)
    home = work / "test-home"
    log = home / "logs" / "serve.log"
    log.parent.mkdir(parents=True)
    log.write_bytes(b"old\n")
    replacement = work / "next"
    replacement.write_bytes(b"new\n")
    env = {**os.environ, "HOME": str(work), "AGENTSEND_HOME": str(home)}
    print("$ agentsend service logs -f (synthetic home, equal-length rename)", flush=True)
    with subprocess.Popen([binary, "service", "logs", "-f"], env=env, stdout=subprocess.PIPE,
                          stderr=subprocess.PIPE, bufsize=0) as proc:
        try:
            if not select.select([proc.stdout], [], [], 5)[0]:
                raise SystemExit("initial snapshot timed out")
            seen = os.read(proc.stdout.fileno(), 1024)
            if seen != b"old\n":
                raise SystemExit(f"unexpected initial snapshot: {seen!r}")
            replacement.replace(log)
            if select.select([proc.stdout], [], [], 2)[0]:
                seen += os.read(proc.stdout.fileno(), 1024)
            expected = b"old\nnew\n"
            print(f"observed={seen!r} expected={expected!r}")
            passed = seen == expected
            print("PASS" if passed else "FAIL")
        finally:
            proc.terminate()
    raise SystemExit(0 if passed else 1)
