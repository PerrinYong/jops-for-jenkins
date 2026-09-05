"""Validate registered commands and real acceptance output with Draft 2020-12.

Dev-only dependency: python -m pip install jsonschema==4.26.0
Usage: python scripts/validate-contracts.py [path/to/contracts.jsonl ...]
"""

import json
import pathlib
import sys

from jsonschema import Draft202012Validator

root = pathlib.Path(__file__).resolve().parents[1]
registry = json.loads((root / "capabilities/registry.json").read_text(encoding="utf-8"))
registry_schema = json.loads((root / "schemas/capability-registry.schema.json").read_text(encoding="utf-8"))
schema = json.loads((root / "schemas/workflows.schema.json").read_text(encoding="utf-8"))
Draft202012Validator.check_schema(registry_schema)
Draft202012Validator.check_schema(schema)
Draft202012Validator(registry_schema).validate(registry)
ids = [item["id"] for item in registry["capabilities"]]
assert len(ids) == len(set(ids)), "duplicate capability id"
count = 0
validator = Draft202012Validator(schema)
for evidence_path in sys.argv[1:]:
    with pathlib.Path(evidence_path).open(encoding="utf-8") as source:
        for line in source:
            validator.validate(json.loads(line))
            count += 1
print(f"Validated {len(ids)} capabilities, workflow schema and {count} acceptance records")
