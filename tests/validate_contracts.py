"""Validate real acceptance output with Draft 2020-12.

Dev-only dependency: python -m pip install jsonschema==4.26.0
Usage: python tests/validate_contracts.py [path/to/contracts.jsonl ...]
"""

import json
import pathlib
import sys

try:
    from jsonschema import Draft202012Validator
except ModuleNotFoundError as exc:
    raise SystemExit("Missing dev dependency: python -m pip install jsonschema==4.26.0") from exc

root = pathlib.Path(__file__).resolve().parents[1]
schema = json.loads((root / "tests/contracts/workflows.schema.json").read_text(encoding="utf-8"))
Draft202012Validator.check_schema(schema)
count = 0
validator = Draft202012Validator(schema)
for evidence_path in sys.argv[1:]:
    with pathlib.Path(evidence_path).open(encoding="utf-8") as source:
        for line in source:
            validator.validate(json.loads(line))
            count += 1
print(f"Validated workflow schema and {count} acceptance records")
