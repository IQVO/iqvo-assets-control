#!/usr/bin/env python3
"""mutation_groups.py: split a MUTATION_FAST_PKGS package into file groups for the `mutation-fast` CI matrix.

    python3 scripts/mutation_groups.py legs PKG...            # the matrix: one leg per package, or per file group
    python3 scripts/mutation_groups.py legs --lines PKG...    # the same legs as `<pkg> <group>` lines (`make mutation`)
    python3 scripts/mutation_groups.py exclude PKG GROUP      # the --exclude-files regex that keeps a run to GROUP
    python3 scripts/mutation_groups.py check PKG...           # every source file of a grouped package in exactly one group
    python3 scripts/mutation_groups.py check --dry-run PKG... # also: gremlins dry runs, group mutants disjoint + union = package
    python3 scripts/mutation_groups.py suggest PKG N < dry-run.log   # a balanced N-group split from a dry-run log
    python3 scripts/mutation_groups.py suggest --by-time PKG N < legs.log   # balanced by measured seconds (CI logs)

The groups live in `.gremlins-groups.json` at the module root:
`{"packages": {"./internal/domain/fleet": [["a.go", ...], ["b.go", ...], ...]}}`. A package listed there runs as one
leg per group, each gated on its own by the unchanged `.gremlins.yaml` thresholds (stricter than one package-level
score: a weak group cannot hide behind a strong one); a package not listed runs whole, as before.

Why: gremlins v0.6.0 mutates one package per call and re-runs that package's tests for every mutant, so the biggest
package (fleet, about 1100 mutants) is the whole check's wall time. `--exclude-files` (Go regexps over file paths
RELATIVE TO THE PACKAGE DIR: `^systems\\.go$` excludes that file, `internal/domain/fleet/...` matches nothing) cuts a
run down to one group of files, and since every mutant belongs to exactly one file, a file partition is a mutant
partition.

Guard (`check`, run by the plan job and by scripts/test_mutation_groups.py): every non-test `.go` file of a grouped
package (gremlins also walks sub-directories, so those count too) must sit in exactly one group, every listed file
must exist and no group may be empty. A run excludes only the files of the OTHER groups, so even before the guard
fails, a new unlisted file is mutated by every group instead of by none.
"""
from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
from collections.abc import Mapping

CONFIG = ".gremlins-groups.json"
MUTANT_RE = re.compile(r"\b(RUNNABLE|NOT COVERED|KILLED|LIVED|TIMED OUT|NOT VIABLE)\s+([A-Z_]+) at (\S+?\.go):(\d+):(\d+)")


def root() -> str:
    return os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def load(base: str) -> dict[str, list[list[str]]]:
    path = os.path.join(base, CONFIG)
    with open(path, encoding="utf-8") as f:
        data = json.load(f)
    pkgs = data.get("packages")
    if not isinstance(pkgs, dict):
        raise ValueError(f"{CONFIG}: want a `packages` object")
    for pkg, groups in pkgs.items():
        if not isinstance(groups, list) or len(groups) < 2 or not all(isinstance(g, list) for g in groups):
            raise ValueError(f"{CONFIG}: {pkg} wants a list of 2 or more file lists")
    return pkgs


def norm(pkg: str) -> str:
    p = pkg.rstrip("/")
    return p if p.startswith("./") else "./" + p


def source_files(base: str, pkg: str) -> list[str]:
    """Every non-test .go file under the package dir, relative to it (what gremlins can mutate)."""
    top = os.path.join(base, norm(pkg)[2:])
    out = []
    for d, dirs, files in os.walk(top):
        dirs[:] = sorted(x for x in dirs if x != "testdata" and not x.startswith((".", "_")))
        for f in files:
            if f.endswith(".go") and not f.endswith("_test.go"):
                out.append(os.path.relpath(os.path.join(d, f), top).replace(os.sep, "/"))
    return sorted(out)


def problems(base: str, pkg: str, groups: list[list[str]]) -> list[str]:
    errs = []
    seen: dict[str, int] = {}
    for i, g in enumerate(groups, 1):
        if not g:
            errs.append(f"{pkg}: group {i} is empty")
        for f in g:
            if f in seen:
                errs.append(f"{pkg}: {f} is in group {seen[f]} and group {i}")
            seen.setdefault(f, i)
    files = set(source_files(base, pkg))
    for f in sorted(files - seen.keys()):
        errs.append(f"{pkg}: {f} is in no group: add it to the lightest group of {CONFIG} "
                    f"(`suggest` prints a balanced split)")
    for f in sorted(seen.keys() - files):
        errs.append(f"{pkg}: {f} is listed in {CONFIG} but is not a source file of the package")
    return errs


def legs(base: str, pkgs: list[str]) -> list[dict[str, str]]:
    cfg = load(base)
    out = []
    for raw in pkgs:
        pkg = norm(raw)
        groups = cfg.get(pkg)
        if groups is None:
            out.append({"pkg": pkg, "group": "", "name": pkg})
            continue
        for i in range(1, len(groups) + 1):
            out.append({"pkg": pkg, "group": str(i), "name": f"{pkg} {i}/{len(groups)}"})
    unknown = sorted(set(cfg) - {norm(p) for p in pkgs})
    if unknown:
        raise ValueError(f"{CONFIG} groups packages that are not in MUTATION_FAST_PKGS: {unknown}")
    return out


def exclude(base: str, pkg: str, group: int) -> str:
    groups = load(base).get(norm(pkg))
    if groups is None:
        raise ValueError(f"{pkg} has no groups in {CONFIG}")
    if not 1 <= group <= len(groups):
        raise ValueError(f"{pkg} has groups 1..{len(groups)}, not {group}")
    others = sorted(f for i, g in enumerate(groups, 1) if i != group for f in g)
    return "^(" + "|".join(re.escape(f) for f in others) + ")$"


def mutants(text: str) -> list[tuple[str, str, int, int]]:
    """(file, mutator, line, col) of every mutant a gremlins report lists, duplicates kept."""
    return [(m[2], m[1], int(m[3]), int(m[4])) for m in MUTANT_RE.findall(text) if m[0] != "NOT VIABLE"]


def dry_run(base: str, pkg: str, regex: str | None) -> list[tuple[str, str, int, int]]:
    cmd = [os.environ.get("GREMLINS", "gremlins"), "unleash", "--dry-run", norm(pkg)]
    if regex:
        cmd += ["--exclude-files", regex]
    res = subprocess.run(cmd, cwd=base, capture_output=True, text=True, check=False)
    if res.returncode != 0:
        raise RuntimeError(f"{' '.join(cmd)} exited {res.returncode}:\n{res.stdout}{res.stderr}")
    return mutants(res.stdout + res.stderr)


def check_dry_run(base: str, pkg: str, n: int) -> tuple[list[str], list[int], int]:
    whole = dry_run(base, pkg, None)
    parts = [dry_run(base, pkg, exclude(base, pkg, i)) for i in range(1, n + 1)]
    errs = []
    union: list[tuple[str, str, int, int]] = []
    for p in parts:
        union += p
    if len(set(union)) != len(union):
        errs.append(f"{pkg}: the groups' mutant sets overlap ({len(union) - len(set(union))} mutants in two groups)")
    if sorted(union) != sorted(whole):
        errs.append(f"{pkg}: the groups hold {len(union)} mutants, the whole package {len(whole)}")
    return errs, [len(p) for p in parts], len(whole)


STAMP_RE = re.compile(r"^\ufeff?(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?)Z?\s")


def seconds_per_file(text: str) -> dict[str, float]:
    """Wall seconds per file from timestamped gremlins logs (GitHub job logs of the legs, concatenated): each
    mutant's time is the gap since the previous mutant line, the first since `Gathering coverage... done`."""
    from datetime import datetime
    out: dict[str, float] = {}
    prev = None
    for raw in text.splitlines():
        line = re.sub(r"\x1b\[[0-9;]*m", "", raw)
        m = STAMP_RE.match(line)
        if not m:
            continue
        t = datetime.fromisoformat(m[1][:26])
        if "Gathering coverage" in line and "done" in line:
            prev = t
            continue
        found = mutants(line)
        if found and prev is not None and not re.search(r"\b(RUNNABLE|NOT COVERED)\b", line):
            out[found[0][0]] = out.get(found[0][0], 0.0) + (t - prev).total_seconds()
            prev = t
    return out


def suggest(counts: Mapping[str, float], files: list[str], n: int) -> list[list[str]]:
    """Deterministic longest-first split: the heaviest file (mutants, or seconds) goes to the lightest group."""
    groups: list[list[str]] = [[] for _ in range(n)]
    load_ = [0.0] * n
    for f in sorted(files, key=lambda f: (-counts.get(f, 0), f)):
        i = min(range(n), key=lambda k: (load_[k], len(groups[k]), k))
        groups[i].append(f)
        load_[i] += counts.get(f, 0)
    return [sorted(g) for g in groups]


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n", 1)[0])
    sub = ap.add_subparsers(dest="cmd", required=True)
    p_legs = sub.add_parser("legs")
    p_legs.add_argument("--lines", action="store_true")
    p_legs.add_argument("pkgs", nargs="+")
    p_ex = sub.add_parser("exclude")
    p_ex.add_argument("pkg")
    p_ex.add_argument("group", type=int)
    p_chk = sub.add_parser("check")
    p_chk.add_argument("--dry-run", action="store_true")
    p_chk.add_argument("pkgs", nargs="+")
    p_sug = sub.add_parser("suggest")
    p_sug.add_argument("pkg")
    p_sug.add_argument("n", type=int)
    p_sug.add_argument("--by-time", action="store_true",
                       help="weigh files by the seconds their mutants took in timestamped CI leg logs")
    a = ap.parse_args(argv)
    base = root()
    try:
        if a.cmd == "legs":
            out = legs(base, a.pkgs)
            if a.lines:
                print("\n".join(f"{x['pkg']} {x['group']}".rstrip() for x in out))
            else:
                print(json.dumps(out))
        elif a.cmd == "exclude":
            print(exclude(base, a.pkg, a.group))
        elif a.cmd == "check":
            cfg = load(base)
            legs(base, a.pkgs)
            errs = []
            for pkg, groups in sorted(cfg.items()):
                errs += problems(base, pkg, groups)
                if a.dry_run and not errs:
                    e, sizes, total = check_dry_run(base, pkg, len(groups))
                    errs += e
                    print(f"{pkg}: {total} mutants = " + " + ".join(map(str, sizes)) + " (groups disjoint)"
                          if not e else f"{pkg}: dry-run check failed")
            for e in errs:
                print(f"::error::mutation_groups: {e}", file=sys.stderr)
            if errs:
                return 1
            for pkg, groups in sorted(cfg.items()):
                print(f"{pkg}: {sum(map(len, groups))} source files in {len(groups)} groups "
                      f"({', '.join(str(len(g)) for g in groups)} files), each in exactly one group")
        elif a.cmd == "suggest":
            text = sys.stdin.read()
            counts: dict[str, float] = {}
            for f, *_ in mutants(text):
                counts[f] = counts.get(f, 0) + 1
            weights = seconds_per_file(text) if a.by_time else counts
            if not weights:
                raise ValueError("no mutants (or, with --by-time, no timestamped mutant lines) on stdin")
            groups = suggest(weights, source_files(base, a.pkg), a.n)
            unit = "s" if a.by_time else " mutants"
            for i, g in enumerate(groups, 1):
                print(f"# group {i}: {round(sum(weights.get(f, 0) for f in g))}{unit}, {len(g)} files", file=sys.stderr)
            print(json.dumps({norm(a.pkg): groups}, indent=2))
    except (ValueError, RuntimeError, OSError) as e:
        print(f"::error::mutation_groups: {e}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
