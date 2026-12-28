"""mosaic_logger_settle.py - decides which ID an agent must have, and applies it.

register_start writes the map entry of a newly started agent; settled_invocation
is the way a handler writes for an agent after its start. An identity is
confirmed once the harness link of the agent has been applied; until then every
event tries again, so an interrupted move is completed by a later event.
"""

import contextlib
import datetime
import json
import os
from typing import Iterator

import mosaic_logger_core as core
import mosaic_logger_dispatch_link as dispatch_link
import mosaic_logger_pending_dispatch as pending
import mosaic_logger_reassign as reassign
import mosaic_logger_runstate as runstate
import mosaic_logger_start_identity as start_identity


# ---------------------------------------------------------------------------
# Who holds an ID
# ---------------------------------------------------------------------------

def _folder_key(paths, run_id: str, instance_id: str) -> str:
    """Equal for two IDs that give the same invocation folder."""
    return os.path.normcase(str(paths.invocation_dir(run_id, instance_id)))


def _other_holders(paths, run_id: str, agent_id: str, instance_id: str) -> list:
    """The map entries of all other agents of the run that hold instance_id."""
    wanted = _folder_key(paths, run_id, instance_id)
    own = paths.agent_map_entry(run_id, agent_id).name
    holders = []
    for entry in paths.agent_map_dir(run_id).glob("*.json"):
        if entry.name == own:
            continue
        try:
            data = json.loads(entry.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        if not isinstance(data, dict) or not data.get("agent_instance_id"):
            continue
        if _folder_key(paths, run_id, data["agent_instance_id"]) == wanted:
            holders.append(data)
    return holders


# ---------------------------------------------------------------------------
# Registration at start
# ---------------------------------------------------------------------------

def _is_owned_by_another(ctx, identity) -> bool:
    """True when another agent holds the ID through the same dispatch call."""
    if not identity.dispatch_call_id:
        return False
    holders = _other_holders(
        ctx.paths, identity.run_id, ctx.agent_id, identity.agent_instance_id)
    return any(h.get("dispatch_call_id") == identity.dispatch_call_id for h in holders)


def _write_new_mapping(ctx, identity) -> None:
    now = datetime.datetime.now(datetime.timezone.utc)
    data = {
        "agent_id": ctx.agent_id,
        "agent_instance_id": identity.agent_instance_id,
        "agent_type": start_identity.started_agent_type(ctx),
        "created_at": now.strftime("%Y-%m-%dT%H:%M:%S.") + f"{now.microsecond // 1000:03d}Z",
    }
    if identity.dispatch_call_id:
        data["dispatch_call_id"] = identity.dispatch_call_id
    path = ctx.paths.agent_map_entry(identity.run_id, ctx.agent_id)
    path.parent.mkdir(parents=True, exist_ok=True)
    if not core.atomic_replace(path, json.dumps(data, ensure_ascii=False).encode("utf-8")):
        core.debug_log(f"settle: map entry not written for agent_id={ctx.agent_id!r}")


def register_start(ctx: "core.HookContext",
                   identity: "start_identity.StartIdentity") -> "start_identity.StartIdentity":
    """Write the map entry of a newly started agent; return the identity to log under.

    The caller holds the agent's invocation guard. When another agent already
    holds the ID through the same dispatch call, that agent is its owner and the
    started one is registered under a placeholder. Never raises.
    """
    try:
        with reassign.holding_assignments(ctx.paths, identity.run_id):
            try:
                if _is_owned_by_another(ctx, identity):
                    identity = start_identity.StartIdentity(
                        start_identity.placeholder_instance_id(
                            start_identity.started_agent_type(ctx)),
                        identity.run_id,
                        start_identity.task_message(ctx),
                        start_identity.SOURCE_FALLBACK,
                    )
            except Exception as exc:
                core.debug_log("settle: owner check failed", exc)
            _write_new_mapping(ctx, identity)
    except Exception as exc:
        core.debug_log(f"settle: registration failed for agent_id={ctx.agent_id!r}", exc)
    return identity


# ---------------------------------------------------------------------------
# Settling
# ---------------------------------------------------------------------------

def _confirm(ctx, run_id: str, mapping: dict, call_id: "str | None") -> None:
    """Keep the current ID and mark it confirmed."""
    current = mapping["agent_instance_id"]
    reassign.reassign_invocation(
        ctx.paths, run_id, ctx.agent_id, current, current,
        dispatch_call_id=call_id, confirmed=True)


def _move_to_placeholder(ctx, run_id: str, agent_id: str, mapping: dict,
                         confirmed: bool = False) -> None:
    """Move an agent off its ID; the placeholder has no prompt and no call."""
    agent_type = mapping.get("agent_type") or start_identity.started_agent_type(ctx)
    reassign.reassign_invocation(
        ctx.paths, run_id, agent_id, mapping["agent_instance_id"],
        start_identity.placeholder_instance_id(agent_type), confirmed=confirmed)


def _holds_wrong_hash_id(mapping: dict, linked_call_id: str) -> bool:
    """True for a '#' ID known to come from another call than the linked one."""
    call_id = mapping.get("dispatch_call_id")
    return ("#" in mapping["agent_instance_id"]
            and bool(call_id) and call_id != linked_call_id)


def _apply_captured(ctx, run_id: str, mapping: dict, link) -> None:
    """Settle under the ID of the captured dispatch the link names."""
    dispatch = link.dispatch
    current = mapping["agent_instance_id"]
    target = dispatch.agent_instance_id
    if _folder_key(ctx.paths, run_id, current) == _folder_key(ctx.paths, run_id, target):
        _confirm(ctx, run_id, mapping, link.call_id)
        return

    holders = _other_holders(ctx.paths, run_id, ctx.agent_id, target)
    if all(not h.get("identity_confirmed") and h.get("dispatch_call_id") == link.call_id
           for h in holders):
        # A call starts only one agent, so these holders took the ID wrongly.
        # The ID is freed first; while it is not, the move below is refused.
        for holder in holders:
            _move_to_placeholder(ctx, run_id, holder["agent_id"], holder)
        reassign.reassign_invocation(
            ctx.paths, run_id, ctx.agent_id, current, target,
            prompt=dispatch.prompt, dispatch_call_id=link.call_id, confirmed=True)
    elif _holds_wrong_hash_id(mapping, link.call_id):
        _move_to_placeholder(ctx, run_id, ctx.agent_id, mapping)


def _settle(ctx, run_id: str, mapping: dict) -> None:
    """Apply the agent's harness link to its current ID."""
    link = dispatch_link.lookup_dispatch(
        ctx.paths, ctx.session_id, ctx.transcript_path, ctx.agent_id)
    if link.status == dispatch_link.LINK_CAPTURED:
        pending.discard_pending_dispatch(ctx.paths, ctx.session_id, link.call_id)
        _apply_captured(ctx, run_id, mapping, link)
    elif link.status == dispatch_link.LINK_UNCAPTURED:
        if _holds_wrong_hash_id(mapping, link.call_id):
            _move_to_placeholder(ctx, run_id, ctx.agent_id, mapping, confirmed=True)
        else:
            _confirm(ctx, run_id, mapping, mapping.get("dispatch_call_id"))


@contextlib.contextmanager
def settled_invocation(ctx: "core.HookContext") -> Iterator[tuple]:
    """Settle the agent's identity, then hold its guard for the block.

    Yields (agent_instance_id, mapped) as runstate.resolve_invocation does,
    resolved under the guard. Nothing is looked up, written or created for an
    unmapped agent. Blocks must not be nested.
    """
    agent_id = ctx.agent_id
    if not agent_id:
        yield None, False
        return

    run_id = core.effective_run_id(ctx)
    mapping = runstate.get_agent_mapping(ctx.paths, run_id, agent_id)
    if mapping is None or not mapping.get("agent_instance_id"):
        yield runstate.resolve_invocation(ctx.paths, run_id, agent_id)
        return

    if not mapping.get("identity_confirmed"):
        try:
            _settle(ctx, run_id, mapping)
        except Exception as exc:
            core.debug_log(f"settle: failed for agent_id={agent_id!r}", exc)

    # The block runs without the guard too: losing an event is worse.
    with reassign.holding_invocation(ctx.paths, run_id, agent_id):
        yield runstate.resolve_invocation(ctx.paths, run_id, agent_id)
