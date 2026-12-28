"""mosaic_logger_reassign.py - move one agent's log to another agent_instance_id.

A move drains the agent's files one by one (each an atomic rename) into a private
store, rewrites them there, installs them in the target folder, carries the usage
state over and only then updates the agent map entry, which is the commit point. A
journal names the folders a move may have written to, so a call after a failure or
a dead process finds everything again. The rewrite gives the same result when it is
applied again.
"""

import contextlib
import json
import os
import time
from typing import Iterator

import mosaic_logger_core as core
import mosaic_logger_locked_append as locked_append
import mosaic_logger_reassign_content as content
import mosaic_logger_runstate as runstate
import mosaic_logger_usage as usage

REASSIGN_MOVED = "moved"
REASSIGN_UNCHANGED = "unchanged"
REASSIGN_CONFLICT = "conflict"
REASSIGN_SUPERSEDED = "superseded"
REASSIGN_FAILED = "failed"

# Longer than the stale limit of a lock, so a dead holder alone never causes a failure.
_GUARD_WAIT_SECONDS = 12.0
_RETRY_SECONDS = 0.02
_DRAIN_ROUNDS = 3

_EVENTS_PART = "events.part"
_JOURNAL_NAME = "journal.json"
_STORE_DIRNAME = "files"


# ---------------------------------------------------------------------------
# Guards
# ---------------------------------------------------------------------------

@contextlib.contextmanager
def _guard(target) -> Iterator[bool]:
    """Hold the lock of target, waiting up to the guard limit; yields True when held."""
    deadline = time.monotonic() + _GUARD_WAIT_SECONDS
    while True:
        attempt = locked_append.holding_lock(target)
        held = attempt.__enter__()
        if held or time.monotonic() >= deadline:
            break
        attempt.__exit__(None, None, None)
        time.sleep(_RETRY_SECONDS)
    if not held:
        core.debug_log(f"reassign: guard not obtained {target}")
    try:
        yield held
    finally:
        attempt.__exit__(None, None, None)


@contextlib.contextmanager
def holding_invocation(paths: "core.LogPaths", run_id: str, agent_id: str) -> Iterator[bool]:
    """Guard for everything written to one agent's invocation folder. Not reentrant."""
    with _guard(paths.invocation_guard_entry(run_id, agent_id)) as held:
        yield held


@contextlib.contextmanager
def holding_assignments(paths: "core.LogPaths", run_id: str) -> Iterator[bool]:
    """Guard for deciding who holds an ID in a run."""
    with _guard(paths.assignment_guard_entry(run_id)) as held:
        yield held


# ---------------------------------------------------------------------------
# Small helpers
# ---------------------------------------------------------------------------

def _folder_key(paths, run_id: str, instance_id: str) -> str:
    """Equal for two IDs that give the same invocation folder."""
    return os.path.normcase(str(paths.invocation_dir(run_id, instance_id)))


def _other_ids(paths, run_id: str, agent_id: str) -> list:
    """The IDs that the map entries of all other agents name."""
    directory = paths.agent_map_dir(run_id)
    own = paths.agent_map_entry(run_id, agent_id).name
    result = []
    for entry in directory.glob("*.json"):
        if entry.name == own:
            continue
        try:
            data = json.loads(entry.read_text(encoding="utf-8"))
        except (FileNotFoundError, ValueError):
            continue
        if isinstance(data, dict) and data.get("agent_instance_id"):
            result.append(data["agent_instance_id"])
    return result


# ---------------------------------------------------------------------------
# Journal
# ---------------------------------------------------------------------------

def _load_journal(move_dir) -> "dict | None":
    data = content.read_bytes(move_dir / _JOURNAL_NAME)
    if data is None:
        return None
    try:
        journal = json.loads(data.decode("utf-8"))
    except ValueError:
        return None
    return journal if isinstance(journal, dict) else None


def _save_journal(move_dir, source_id: str, targets: list) -> None:
    move_dir.mkdir(parents=True, exist_ok=True)
    text = json.dumps({"from": source_id, "targets": targets})
    content.replace_bytes(move_dir / _JOURNAL_NAME, text.encode("utf-8"))


def _drop_journal(move_dir) -> None:
    """Best effort: a journal left behind is recognised as finished later."""
    with contextlib.suppress(OSError):
        (move_dir / _JOURNAL_NAME).unlink()
    with contextlib.suppress(OSError):
        (move_dir / _STORE_DIRNAME).rmdir()
    with contextlib.suppress(OSError):
        move_dir.rmdir()


# ---------------------------------------------------------------------------
# Draining a folder into the store
# ---------------------------------------------------------------------------

def _absorb_part(store) -> None:
    """Append a set-aside events file to the stored events, exactly once."""
    part = store / _EVENTS_PART
    data = content.read_bytes(part)
    if data is None:
        return
    events = store / content.EVENTS_NAME
    base = content.read_bytes(events)
    if base is None:
        os.replace(part, events)
        return
    if not base.endswith(data):
        if base and not base.endswith(b"\n"):
            base += b"\n"
        content.replace_bytes(events, base + data)
    part.unlink()


def _drain(folder, store) -> None:
    """Move every file of folder into the store; newer files win over stored ones."""
    if not folder.is_dir():
        return
    for name in os.listdir(folder):
        source = folder / name
        if name.endswith(".lock"):
            continue
        if name.startswith("tmp"):
            source.unlink()
        elif name == content.EVENTS_NAME:
            # The append lock keeps a half-written line from being moved away.
            with locked_append.holding_lock(source, core.debug_log) as held:
                if not held:
                    raise OSError(f"events file busy: {source}")
                os.replace(source, store / _EVENTS_PART)
            _absorb_part(store)
        else:
            os.replace(source, store / name)


def _remove_stale_lock(lock) -> None:
    """Remove a dead writer's lock; a live one belongs to a writer about to append."""
    with contextlib.suppress(OSError):
        if time.time() - lock.stat().st_mtime > locked_append.STALE_AFTER_SECONDS:
            lock.unlink()


def _remove_folder(folder) -> None:
    """Remove a drained folder; it stays when something is still in it."""
    if not folder.is_dir():
        return
    for name in os.listdir(folder):
        if name.endswith(".lock"):
            _remove_stale_lock(folder / name)
    with contextlib.suppress(OSError):
        folder.rmdir()


# ---------------------------------------------------------------------------
# Installing and committing
# ---------------------------------------------------------------------------

def _install(store, target) -> bool:
    """Move the stored files into the target folder; False when another round is needed."""
    names = os.listdir(store)
    if not names:
        return True
    target.mkdir(parents=True, exist_ok=True)
    complete = True
    for name in names:
        if name.startswith("tmp"):
            (store / name).unlink()
        elif name == content.EVENTS_NAME and (target / name).exists():
            complete = False  # written meanwhile: drain again so the order is kept
        else:
            os.replace(store / name, target / name)
    return complete


def _move_files(move_dir, sources: list, target, to_id: str, prompt: "str | None") -> None:
    """Gather the files of all source folders (oldest first) and install them in target."""
    store = move_dir / _STORE_DIRNAME
    store.mkdir(parents=True, exist_ok=True)
    for _ in range(_DRAIN_ROUNDS):
        _absorb_part(store)
        for folder in sources:
            _drain(folder, store)
        content.rewrite_store(store, to_id, prompt)
        complete = _install(store, target)
        leftovers = [f for f in sources if f != target]
        for folder in leftovers:
            _remove_folder(folder)
        if complete and not any(f.is_dir() for f in leftovers):
            return
        time.sleep(_RETRY_SECONDS)  # let a writer that still holds a lock finish
    raise OSError(f"could not empty the folders of an earlier ID for {target}")


def _carry_usage_state(paths, run_id: str, source_ids: list, to_id: str) -> None:
    """Re-key the usage state of the earlier events files to the new one."""
    target_events = paths.invocation_events(run_id, to_id)
    target_key = usage.stream_key_for(target_events)
    found = []
    for source_id in source_ids:
        key = usage.stream_key_for(paths.invocation_events(run_id, source_id))
        if key != target_key and paths.usage_state_entry(run_id, key).exists():
            found.append(key)
    if not found:
        return
    merged = {}
    for key in [target_key] + found:
        state = usage.load_usage_state(paths, run_id, key)
        if state is None:
            raise OSError(f"usage state unreadable: {key}")
        merged.update(state)
    if not usage.save_usage_state(paths, run_id, target_key, merged,
                                  stream=str(target_events)):
        raise OSError("usage state not saved")
    for key in found:
        with contextlib.suppress(FileNotFoundError):
            paths.usage_state_entry(run_id, key).unlink()


def _write_mapping(paths, run_id: str, agent_id: str, mapping: dict, to_id: str,
                   dispatch_call_id: "str | None", confirmed: bool) -> None:
    updated = dict(mapping, agent_instance_id=to_id)
    updated.pop("dispatch_call_id", None)
    if dispatch_call_id is not None:
        updated["dispatch_call_id"] = dispatch_call_id
    if confirmed:
        updated["identity_confirmed"] = True
    if updated == mapping:
        return
    text = json.dumps(updated, ensure_ascii=False)
    content.replace_bytes(paths.agent_map_entry(run_id, agent_id), text.encode("utf-8"))


def _is_conflict(paths, run_id: str, others: list, current: str, to_id: str,
                 earlier: list) -> bool:
    other_keys = {_folder_key(paths, run_id, i) for i in others}
    target_key = _folder_key(paths, run_id, to_id)
    current_key = _folder_key(paths, run_id, current)
    if target_key in other_keys or current_key in other_keys:
        return True
    if target_key == current_key or not paths.invocation_dir(run_id, to_id).exists():
        return False
    return target_key not in {_folder_key(paths, run_id, i) for i in earlier}


def _reassign_guarded(paths, run_id: str, agent_id: str, from_id: str, to_id: str,
                      prompt: "str | None", dispatch_call_id: "str | None",
                      confirmed: bool) -> str:
    mapping = runstate.get_agent_mapping(paths, run_id, agent_id)
    if mapping is None:
        if paths.agent_map_entry(run_id, agent_id).exists():
            return REASSIGN_FAILED
        return REASSIGN_SUPERSEDED
    current = mapping.get("agent_instance_id")
    move_dir = paths.reassign_dir(run_id, agent_id)
    journal = _load_journal(move_dir)
    if journal is not None and journal.get("from") != current:
        _drop_journal(move_dir)  # that move was committed
        journal = None

    if journal is None:
        if current == to_id:
            _write_mapping(paths, run_id, agent_id, mapping, to_id,
                           dispatch_call_id, confirmed)
            return REASSIGN_UNCHANGED
        if current != from_id:
            return REASSIGN_SUPERSEDED
    elif current not in (from_id, to_id):
        return REASSIGN_SUPERSEDED

    others = _other_ids(paths, run_id, agent_id)
    earlier = journal.get("targets", []) if journal else []
    if to_id != current and _is_conflict(paths, run_id, others, current, to_id, earlier):
        return REASSIGN_CONFLICT

    # Folders this agent owns: earlier targets (oldest first), then the current one.
    taken = {_folder_key(paths, run_id, i) for i in others}
    owned = [i for i in earlier + [to_id] if _folder_key(paths, run_id, i) not in taken]
    ids = list(dict.fromkeys(i for i in owned if i != current)) + [current]
    sources = list(dict.fromkeys(paths.invocation_dir(run_id, i) for i in ids))
    current_dir = paths.invocation_dir(run_id, current)
    sources = [f for f in sources if f != current_dir] + [current_dir]

    _save_journal(move_dir, current, list(dict.fromkeys(earlier + [to_id])))
    _move_files(move_dir, sources, paths.invocation_dir(run_id, to_id), to_id, prompt)
    _carry_usage_state(paths, run_id, ids, to_id)
    # Abandoned targets are gone now; forget them before the commit, after which
    # another agent may take those IDs.
    _save_journal(move_dir, current, [to_id])
    _write_mapping(paths, run_id, agent_id, mapping, to_id, dispatch_call_id, confirmed)
    _drop_journal(move_dir)
    return REASSIGN_MOVED


def reassign_invocation(paths: "core.LogPaths", run_id: str, agent_id: str,
                        from_instance_id: str, to_instance_id: str,
                        prompt: "str | None" = None,
                        dispatch_call_id: "str | None" = None,
                        confirmed: bool = False) -> str:
    """Move an invocation from from_instance_id to to_instance_id.

    Takes both guards itself, so the caller must hold neither. Returns one of the
    REASSIGN_* results and never raises; after REASSIGN_FAILED nothing is lost and
    another call completes the move.
    """
    try:
        with holding_invocation(paths, run_id, agent_id) as held:
            if not held:
                return REASSIGN_FAILED
            with holding_assignments(paths, run_id) as assigned:
                if not assigned:
                    return REASSIGN_FAILED
                return _reassign_guarded(
                    paths, run_id, agent_id, from_instance_id, to_instance_id,
                    prompt or None, dispatch_call_id, confirmed)
    except Exception as exc:
        core.debug_log(
            f"reassign: failed agent_id={agent_id!r} from={from_instance_id!r} "
            f"to={to_instance_id!r}", exc)
        return REASSIGN_FAILED
