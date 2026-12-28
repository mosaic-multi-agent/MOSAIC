"""mosaic_logger_reassign_content.py - rewrite one agent's log files for another ID.

Works on the files of a single folder that no writer touches. Applying a rewrite
again gives the same result.
"""

import json
import re
import types

import mosaic_logger_artifacts as artifacts
import mosaic_logger_core as core
import mosaic_logger_schema as schema

EVENTS_NAME = "03_events.jsonl"
INPUT_NAME = "01_input.md"
OUTPUT_NAME = "02_output.md"


# ---------------------------------------------------------------------------
# Small file helpers
# ---------------------------------------------------------------------------

def read_bytes(path) -> "bytes | None":
    try:
        return path.read_bytes()
    except FileNotFoundError:
        return None


def replace_bytes(path, data: bytes) -> None:
    if not core.atomic_replace(path, data):
        raise OSError(f"could not write {path}")


# ---------------------------------------------------------------------------
# Rewriting the stored files
# ---------------------------------------------------------------------------

def _parse_line(line: bytes) -> "dict | None":
    try:
        value = json.loads(line.decode("utf-8"))
    except ValueError:
        return None
    return value if isinstance(value, dict) else None


def _encode_event(event: dict) -> bytes:
    try:
        return json.dumps(event, ensure_ascii=False).encode("utf-8")
    except UnicodeEncodeError:
        return json.dumps(event).encode("utf-8")


def _encode_markdown(text: str) -> bytes:
    """UTF-8, with a character that has no encoding (a lone surrogate) replaced.

    Failing here would leave the move incomplete for as long as the same text is passed.
    """
    return text.encode("utf-8", "replace")


def _is_input_turn(event: "dict | None") -> bool:
    return bool(event) and event.get("event") == "turn" and event.get("role") == "user"


def _new_input_turn(start: dict, prompt: str) -> dict:
    turn = {"schema_version": schema.schema_version_for("turn"), "event": "turn"}
    for key in ("timestamp", "harness", "session_id", "run_id"):
        if key in start:
            turn[key] = start[key]
    turn.update(role="user", content=prompt)
    return turn


def _without_repeated_usage(records: list) -> list:
    """Drop usage records that repeat the values last logged for their record_id.

    A writer that looked up the old ID may find no usage state and log again.
    Such a line cannot be told apart from an earlier one, so a repeat that was
    in the log before the move is dropped too; the usage totals are the same.
    """
    last = {}
    result = []
    for line, event in records:
        if event and event.get("event") == "usage_record" and event.get("record_id"):
            values = json.dumps([event.get(k) for k in
                                 ("model", "token_usage", "effort", "requested_tools")],
                                sort_keys=True)
            if last.get(event["record_id"]) == values:
                continue
            last[event["record_id"]] = values
        result.append((line, event))
    return result


def _with_prompt(records: list, prompt: "str | None") -> list:
    """Make invocation_start and the input turn carry prompt, or nothing."""
    turns = [r for r in records if _is_input_turn(r[1])]
    start = next((e for _, e in records if e and e.get("event") == "invocation_start"), None)
    kept = None
    if prompt is not None:
        if turns:
            kept = turns[0]
            kept[1]["content"] = prompt
        elif start is not None:
            kept = (b"", _new_input_turn(start, prompt))
    result = []
    for line, event in records:
        if _is_input_turn(event):
            if start is None and kept is not None and event is kept[1]:
                result.append((line, event))
            continue
        result.append((line, event))
        if start is not None and event is start:
            start.pop("prompt", None)
            if prompt is not None:
                start["prompt"] = prompt
                result.append(kept)
    return result


def _rewrite_events(data: bytes, to_id: str, prompt: "str | None") -> tuple:
    """Return (new file content, the invocation_start event or None)."""
    records = []
    for line in data.split(b"\n"):
        if not line.strip():
            continue
        records.append((line, _parse_line(line)))
    originals = {id(e): json.dumps(e, sort_keys=True) for _, e in records if e is not None}
    for _, event in records:
        if event is not None and "agent_instance_id" in event:
            event["agent_instance_id"] = to_id
    records = _with_prompt(_without_repeated_usage(records), prompt)
    out = []
    start = None
    for line, event in records:
        if event is not None:
            if originals.get(id(event)) != json.dumps(event, sort_keys=True):
                line = _encode_event(event)
            if start is None and event.get("event") == "invocation_start":
                start = event
        out.append(line + b"\n")
    return b"".join(out), start


def _rename_header(text: str, to_id: str) -> str:
    """Set the ID in the heading and the metadata row, leaving the body alone."""
    head, marker, body = text.partition("\n## ")
    head = re.sub(r"\A(# Invocation (?:Input|Output): )[^\n]*",
                  lambda m: m.group(1) + to_id, head)
    head = re.sub(r"(?m)^(\| Agent Instance ID \| )[^\n]*( \|)$",
                  lambda m: m.group(1) + to_id + m.group(2), head, count=1)
    return head + marker + body


def _rewrite_input(store, to_id: str, prompt: "str | None", start: "dict | None") -> None:
    path = store / INPUT_NAME
    data = read_bytes(path)
    if data is not None:
        head = _rename_header(data.decode("utf-8"), to_id).partition("\n## Prompt\n")[0]
        if prompt is not None:
            head += "\n## Prompt\n\n" + prompt + "\n"
        text = head
    elif prompt is not None and start is not None:
        ctx = types.SimpleNamespace(**{key: start.get(key) for key in
                                       ("agent_type", "session_id", "run_id", "timestamp")})
        text = artifacts.render_input(ctx, to_id, prompt)
    else:
        return
    replace_bytes(path, _encode_markdown(text))


def rewrite_store(store, to_id: str, prompt: "str | None") -> None:
    start = None
    data = read_bytes(store / EVENTS_NAME)
    if data is not None:
        content, start = _rewrite_events(data, to_id, prompt)
        replace_bytes(store / EVENTS_NAME, content)
    _rewrite_input(store, to_id, prompt, start)
    output = read_bytes(store / OUTPUT_NAME)
    if output is not None:
        renamed = _rename_header(output.decode("utf-8"), to_id)
        replace_bytes(store / OUTPUT_NAME, _encode_markdown(renamed))
