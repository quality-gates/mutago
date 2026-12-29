#!/usr/bin/env python3
"""Check the workflow controls that guard documentation and Go supply chains."""

import argparse
import re
import shlex
from pathlib import Path

MINIMUM_GO = (1, 26, 12)


def fail(control, message):
    print(f"FAIL {control}: {message}")


def docs(root):
    failures = 0
    workflow = root / ".github/workflows/docs.yml"
    lines = workflow.read_text().splitlines()
    workflow_permissions = "\n".join(lines[: next((i for i, line in enumerate(lines) if line == "jobs:"), len(lines))])
    for line_no, line in enumerate(lines, 1):
        if line_no <= workflow_permissions.count("\n") + 1 and re.fullmatch(r"\s*contents:\s*write\s*", line):
            fail("docs", f"{workflow.relative_to(root)}:{line_no} grants contents: write at workflow scope")
            failures += 1

    checkout_line = next((i for i, line in enumerate(lines) if "uses: actions/checkout@" in line), None)
    if checkout_line is None:
        fail("docs", f"{workflow.relative_to(root)} has no checkout step")
        failures += 1
    elif not any(re.fullmatch(r"\s*persist-credentials:\s*false\s*", line) for line in lines[checkout_line + 1 : checkout_line + 8]):
        fail("docs", f"{workflow.relative_to(root)}:{checkout_line + 1} leaves checkout credentials persisted")
        failures += 1

    install_line = next((i for i, line in enumerate(lines) if "pip" in line and " install " in line), None)
    if install_line is None:
        fail("docs", f"{workflow.relative_to(root)} has no pip install step")
        return failures + 1

    install = lines[install_line].strip()
    if "--require-hashes" not in install or not re.search(r"(?:^|\s)-r\s+\S+", install):
        fail("docs", f"{workflow.relative_to(root)}:{install_line + 1} is not hash-enforced: {install}")
        return failures + 1

    tokens = shlex.split(re.sub(r"^\s*-\s*run:\s*", "", install))
    try:
        requirements = root / tokens[tokens.index("-r") + 1]
    except (ValueError, IndexError):
        fail("docs", f"{workflow.relative_to(root)}:{install_line + 1} has an unreadable requirements path")
        return failures + 1
    if not requirements.is_file():
        fail("docs", f"missing pinned requirements file: {requirements.relative_to(root)}")
        return failures + 1

    logical_lines = []
    pending = ""
    for line in requirements.read_text().splitlines():
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        pending = f"{pending} {stripped}".strip()
        if pending.endswith("\\"):
            pending = pending[:-1].rstrip()
            continue
        logical_lines.append(pending)
        pending = ""
    if pending:
        logical_lines.append(pending)

    entries = 0
    for entry in logical_lines:
        entries += 1
        if not re.match(r"^[A-Za-z0-9_.-]+==[^;\s]+(?:\s|$)", entry):
            fail("docs", f"{requirements.relative_to(root)} has a non-exact pin: {entry}")
            failures += 1
        if not re.search(r"(?:^|\s)--hash=sha256:[0-9a-f]{64}(?:\s|$)", entry):
            fail("docs", f"{requirements.relative_to(root)} lacks a SHA-256 hash for: {entry}")
            failures += 1
    if entries == 0:
        fail("docs", f"{requirements.relative_to(root)} has no dependencies")
        failures += 1

    if failures == 0:
        print("PASS docs: dependencies are exact, SHA-256 locked, and hash-enforced; checkout credentials are ephemeral")
    return failures


def parse_version(value):
    match = re.fullmatch(r"(\d+)\.(\d+)\.(\d+)", value)
    return tuple(map(int, match.groups())) if match else None


def go(root):
    failures = 0
    module_file = root / "go.mod"
    module_match = re.search(r"(?m)^go\s+(\d+\.\d+\.\d+)\s*$", module_file.read_text())
    if module_match is None:
        fail("go", f"{module_file.relative_to(root)} does not pin an exact patch toolchain")
        return 1

    module_version = module_match.group(1)
    parsed = parse_version(module_version)
    if parsed is None or parsed[:2] != (1, 26) or parsed < MINIMUM_GO:
        fail("go", f"{module_file.relative_to(root)}:3 selects {module_version}; expected patched Go 1.26.x at least 1.26.12")
        failures += 1

    workflows = {
        "security": root / ".github/workflows/security.yml",
        "release": root / ".github/workflows/release.yml",
    }
    for name, workflow in workflows.items():
        lines = workflow.read_text().splitlines()
        setup_lines = [i for i, line in enumerate(lines) if "uses: actions/setup-go@" in line]
        if not setup_lines:
            fail("go", f"{workflow.relative_to(root)} has no setup-go step")
            failures += 1
            continue
        for setup_line in setup_lines:
            block = lines[setup_line + 1 : setup_line + 6]
            if "go-version-file: go.mod" not in "\n".join(block):
                fail("go", f"{workflow.relative_to(root)}:{setup_line + 1} does not source the Go version from go.mod")
                failures += 1
        verification_lines = [i for i, line in enumerate(lines) if "scripts/verify-go-version.sh" in line]
        if name == "release":
            for setup_line in setup_lines:
                if not any(setup_line < verification_line < setup_line + 8 for verification_line in verification_lines):
                    fail("go", f"{workflow.relative_to(root)}:{setup_line + 1} is not followed by an explicit toolchain verification")
                    failures += 1
        else:
            action_line = next((i for i, line in enumerate(lines) if "uses: golang/govulncheck-action@" in line), None)
            if action_line is None:
                fail("go", f"{workflow.relative_to(root)} has no pinned govulncheck action")
                failures += 1
                continue
            action_block = lines[action_line + 1 : action_line + 8]
            inputs = "\n".join(line.strip() for line in action_block)
            if 'go-version-input: ""' not in inputs or "go-version-file: go.mod" not in inputs:
                fail("go", f"{workflow.relative_to(root)}:{action_line + 1} does not source the scanner toolchain from go.mod")
                failures += 1
            if "check-latest: false" not in inputs:
                fail("go", f"{workflow.relative_to(root)}:{action_line + 1} allows scanner toolchain patch drift")
                failures += 1
            if not any(setup_lines[0] < verification_line < action_line for verification_line in verification_lines):
                fail("go", f"{workflow.relative_to(root)} does not verify the outer toolchain before the scan")
                failures += 1
            if not any(verification_line > action_line for verification_line in verification_lines):
                fail("go", f"{workflow.relative_to(root)} does not verify the scanner toolchain after the scan")
                failures += 1

    if failures == 0:
        print(f"PASS go: go.mod, security, and release select and verify Go {module_version} from one source")
    return failures


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("control", choices=("all", "docs", "go"))
    parser.add_argument("--root", type=Path, default=Path.cwd())
    args = parser.parse_args()
    root = args.root.resolve()
    checks = {"docs": docs, "go": go}
    controls = checks if args.control == "all" else (args.control,)
    return 1 if sum(checks[name](root) for name in controls) else 0


if __name__ == "__main__":
    raise SystemExit(main())
