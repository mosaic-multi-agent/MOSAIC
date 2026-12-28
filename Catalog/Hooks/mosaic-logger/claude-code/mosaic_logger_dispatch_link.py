"""mosaic_logger_dispatch_link.py - find the captured dispatch an agent came from.

Owns: keeping every captured dispatch of a session findable by the call ID of the
'Agent' call that made it, and resolving an agent to its dispatch through the
link file the harness writes beside the agent's transcript.
"""

import collections
import json
import os
import pathlib

import mosaic_logger_core as core
import mosaic_logger_locked_append as locked_append
import mosaic_logger_pending_dispatch as pending
import mosaic_logger_transcript as transcript

LINK_CAPTURED = "captured"
LINK_UNCAPTURED = "uncaptured"
LINK_UNREADABLE = "unreadable"

DispatchLink = collections.namedtuple("DispatchLink", ["status", "call_id", "dispatch"])

_LINK_SUFFIX = ".meta.json"


def _is_text(value: object) -> bool:
    return isinstance(value, str) and bool(value)


def record_dispatch(
    paths: "core.LogPaths",
    session_id: "str | None",
    call_id: "str | None",
    agent_instance_id: str,
    run_id: "str | None",
    prompt: "str | None" = None,
    agent_type: "str | None" = None,
) -> bool:
    """Keep a dispatch findable by its call ID for the whole session.

    Returns False, without raising, when nothing was stored: an unusable call_id,
    a lock timeout or an I/O error.
    """
    try:
        if not _is_text(call_id):
            return False
        entry = {
            "call_id": call_id,
            "agent_instance_id": agent_instance_id,
            "run_id": run_id,
        }
        if _is_text(agent_type):
            entry["agent_type"] = agent_type
        if prompt is not None:
            entry["prompt"] = prompt
        data = (json.dumps(entry) + "\n").encode("utf-8")
        return _append_record(paths.dispatch_calls_entry(session_id), data)
    except Exception as exc:
        core.debug_log("dispatch-link: record failed", exc)
        return False


def _append_record(store, data: bytes) -> bool:
    """Append one line under the store's lock; False when the lock was not obtained.

    A partial line left by an interrupted writer is ended first, so that it does
    not swallow this record.
    """
    with locked_append.holding_lock(store, core.debug_log) as held:
        if not held:
            return False
        with open(store, "a+b") as handle:
            if handle.seek(0, os.SEEK_END):
                handle.seek(-1, os.SEEK_END)
                if handle.read(1) != b"\n":
                    data = b"\n" + data
            handle.write(data)
    return True


def lookup_dispatch(
    paths: "core.LogPaths",
    session_id: "str | None",
    transcript_path: "str | None",
    agent_id: "str | None",
) -> DispatchLink:
    """Return the dispatch named by the agent's harness link file. Never raises."""
    call_id = None
    try:
        call_id = _read_link(transcript_path, agent_id)
        if call_id is None:
            return DispatchLink(LINK_UNREADABLE, None, None)
        dispatch = _find_record(paths.dispatch_calls_entry(session_id), call_id)
        if dispatch is None:
            return DispatchLink(LINK_UNCAPTURED, call_id, None)
        return DispatchLink(LINK_CAPTURED, call_id, dispatch)
    except Exception as exc:
        core.debug_log("dispatch-link: lookup failed", exc)
        return DispatchLink(LINK_UNREADABLE, call_id, None)


def _read_link(transcript_path, agent_id) -> "str | None":
    """The call ID named by the agent's link file, or None when it is not readable."""
    agent_transcript = transcript.derive_agent_transcript_path(transcript_path, agent_id)
    if agent_transcript is None:
        return None
    link = str(pathlib.Path(agent_transcript).with_suffix(_LINK_SUFFIX))
    try:
        with open(transcript._long_path_safe(link), "rb") as handle:
            data = json.loads(handle.read().decode("utf-8"))
    except (OSError, ValueError, RecursionError):
        return None
    if not isinstance(data, dict):
        return None
    call_id = data.get("toolUseId")
    return call_id if _is_text(call_id) else None


def _find_record(store, call_id: str) -> "pending.PendingDispatch | None":
    """The newest usable record of call_id, or None when the store has none.

    Damaged lines are skipped. An existing store that cannot be read raises OSError,
    so that it is not mistaken for a call that was never captured.
    """
    try:
        with open(store, "rb") as handle:
            lines = handle.read().splitlines()
    except FileNotFoundError:
        return None
    for line in reversed(lines):
        try:
            entry = json.loads(line.decode("utf-8"))
        except (ValueError, RecursionError):
            continue
        if not isinstance(entry, dict) or entry.get("call_id") != call_id:
            continue
        instance = entry.get("agent_instance_id")
        if not _is_text(instance):
            continue
        return pending.PendingDispatch(
            instance, entry.get("run_id"), entry.get("prompt"), call_id=call_id)
    return None
