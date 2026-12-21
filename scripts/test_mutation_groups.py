#!/usr/bin/env python3
"""Tests for scripts/mutation_groups.py (the mutation-fast file groups).

    python3 scripts/test_mutation_groups.py

The first test runs against the REAL repository: every non-test .go file of every grouped MUTATION_FAST_PKGS
package must sit in exactly one group of .gremlins-groups.json, so a new file can never be left un-mutated (the
guide-lint CI job runs this file, the mutation-fast-plan job runs `mutation_groups.py check`).
"""
from __future__ import annotations

import json
import os
import re
import subprocess
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import mutation_groups as mg  # noqa: E402

ROOT = os.path.dirname(HERE)


def fast_pkgs() -> list[str]:
    out = subprocess.run(["make", "-s", "print-mutation-pkgs"], cwd=ROOT, capture_output=True, text=True, check=True)
    return json.loads(out.stdout)


class RealRepo(unittest.TestCase):
    def test_every_source_file_in_exactly_one_group(self):
        cfg = mg.load(ROOT)
        self.assertTrue(cfg, "no grouped package in .gremlins-groups.json")
        for pkg, groups in cfg.items():
            self.assertEqual(mg.problems(ROOT, pkg, groups), [], pkg)
            listed = sorted(f for g in groups for f in g)
            self.assertEqual(listed, mg.source_files(ROOT, pkg), pkg)

    def test_grouped_packages_are_fast_packages(self):
        pkgs = fast_pkgs()
        legs = mg.legs(ROOT, pkgs)
        self.assertEqual(sorted({x["pkg"] for x in legs}), sorted(mg.norm(p) for p in pkgs))
        for pkg, groups in mg.load(ROOT).items():
            self.assertEqual([x["group"] for x in legs if x["pkg"] == pkg],
                             [str(i) for i in range(1, len(groups) + 1)])

    def test_check_command_passes(self):
        self.assertEqual(mg.main(["check", *fast_pkgs()]), 0)


class Fake(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.base = self.tmp.name
        self.pkg = "./internal/domain/big"
        self.dir = os.path.join(self.base, "internal/domain/big")
        os.makedirs(os.path.join(self.dir, "testdata"))
        for f in ["a.go", "b.go", "c.go", "a_test.go", "testdata/x.go"]:
            open(os.path.join(self.dir, f), "w").close()
        self.write([["a.go"], ["b.go", "c.go"]])

    def tearDown(self):
        self.tmp.cleanup()

    def write(self, groups):
        with open(os.path.join(self.base, mg.CONFIG), "w") as f:
            json.dump({"packages": {self.pkg: groups}}, f)

    def add(self, name):
        path = os.path.join(self.dir, name)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        open(path, "w").close()

    def errs(self):
        return mg.problems(self.base, self.pkg, mg.load(self.base)[self.pkg])

    def test_clean_partition(self):
        self.assertEqual(self.errs(), [])
        self.assertEqual(mg.source_files(self.base, self.pkg), ["a.go", "b.go", "c.go"])

    def test_new_file_is_reported(self):
        self.add("d.go")
        self.assertEqual(len(self.errs()), 1)
        self.assertIn("d.go is in no group", self.errs()[0])

    def test_new_file_in_sub_directory_is_reported(self):
        self.add("sub/e.go")
        self.assertIn("sub/e.go is in no group", self.errs()[0])

    def test_file_in_two_groups_is_reported(self):
        self.write([["a.go", "b.go"], ["b.go", "c.go"]])
        self.assertIn("b.go is in group 1 and group 2", self.errs()[0])

    def test_stale_and_empty_entries_are_reported(self):
        self.write([["a.go", "b.go", "c.go", "gone.go"], []])
        e = self.errs()
        self.assertTrue(any("group 2 is empty" in x for x in e), e)
        self.assertTrue(any("gone.go is listed" in x for x in e), e)

    def test_single_group_is_refused(self):
        self.write([["a.go", "b.go", "c.go"]])
        with self.assertRaises(ValueError):
            mg.load(self.base)

    def test_exclude_keeps_a_run_to_its_group(self):
        self.add("d.go")  # unlisted: must stay mutated by every group, never by none
        for g, own in [(1, {"a.go"}), (2, {"b.go", "c.go"})]:
            rx = re.compile(mg.exclude(self.base, self.pkg, g))
            for f in ["a.go", "b.go", "c.go", "d.go"]:
                self.assertEqual(bool(rx.search(f)), f not in own | {"d.go"}, (g, f))
            self.assertIsNone(rx.search("xa.go"))
            self.assertIsNone(rx.search("a.go.bak"))
        with self.assertRaises(ValueError):
            mg.exclude(self.base, self.pkg, 3)

    def test_legs(self):
        legs = mg.legs(self.base, ["./internal/domain/small", "internal/domain/big/"])
        self.assertEqual(legs, [
            {"pkg": "./internal/domain/small", "group": "", "name": "./internal/domain/small"},
            {"pkg": self.pkg, "group": "1", "name": f"{self.pkg} 1/2"},
            {"pkg": self.pkg, "group": "2", "name": f"{self.pkg} 2/2"},
        ])
        with self.assertRaises(ValueError):
            mg.legs(self.base, ["./internal/domain/small"])  # grouped package dropped from MUTATION_FAST_PKGS


class Pure(unittest.TestCase):
    def test_mutants_parse(self):
        text = ("    RUNNABLE CONDITIONALS_NEGATION at systems.go:39:17\n"
                "  NOT COVERED ARITHMETIC_BASE at graph.go:33:26\n"
                "      LIVED CONDITIONALS_BOUNDARY at sub/p.go:1:2\n"
                " NOT VIABLE ARITHMETIC_BASE at x.go:1:1\n")
        self.assertEqual(mg.mutants(text), [("systems.go", "CONDITIONALS_NEGATION", 39, 17),
                                            ("graph.go", "ARITHMETIC_BASE", 33, 26),
                                            ("sub/p.go", "CONDITIONALS_BOUNDARY", 1, 2)])

    def test_seconds_per_file_from_ci_logs(self):
        log = ("\ufeff2026-12-20T22:48:57.1000000Z ##[group]Run ulimit -v 4000000\n"
               "2026-12-20T22:49:00.0000000Z Gathering coverage... done in 5.9s\n"
               "2026-12-20T22:49:02.5000000Z       \x1b[32mKILLED\x1b[0m CONDITIONALS_NEGATION at a.go:1:2\n"
               "2026-12-20T22:52:02.5000000Z    TIMED OUT CONDITIONALS_BOUNDARY at b.go:3:4\n"
               "2026-12-20T22:52:04.0000000Z        LIVED ARITHMETIC_BASE at a.go:5:6\n"
               "2026-12-20T22:53:00.0000000Z Gathering coverage... done in 5.9s\n"  # the next leg's log
               "2026-12-20T22:53:01.0000000Z       KILLED ARITHMETIC_BASE at c.go:1:1\n"
               "    RUNNABLE ARITHMETIC_BASE at d.go:1:1\n")
        self.assertEqual(mg.seconds_per_file(log), {"a.go": 4.0, "b.go": 180.0, "c.go": 1.0})

    def test_suggest_is_balanced_complete_and_deterministic(self):
        counts = {"a.go": 9, "b.go": 5, "c.go": 4, "d.go": 3, "e.go": 2, "f.go": 1}
        files = sorted([*counts, "zero.go"])
        groups = mg.suggest(counts, files, 3)
        self.assertEqual(sorted(f for g in groups for f in g), files)
        # longest first, each file to the lightest group: loads 9 / 8 / 7
        self.assertEqual(groups, [["a.go"], ["b.go", "e.go", "f.go"], ["c.go", "d.go", "zero.go"]])
        self.assertEqual(groups, mg.suggest(counts, list(reversed(files)), 3))


if __name__ == "__main__":
    unittest.main(verbosity=2)
