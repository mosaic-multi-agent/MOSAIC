"""Fail or cut off a reassignment at its n-th change to the file system.

Every call that changes files is counted (rename, replace, delete, create, open
for writing, each write). At the chosen one an OSError is raised once, or, to
simulate the death of the process, a BaseException is raised there and at every
later change, so that no clean-up can happen.
"""

import builtins
import contextlib
import io
import os
from unittest import mock

_WRITE_FLAGS = os.O_WRONLY | os.O_RDWR | os.O_CREAT


class Killed(BaseException):
    """The process is gone."""


class Fault:
    def __init__(self, at, kill):
        self.at = at
        self.kill = kill
        self.count = 0
        self.triggered = False

    def point(self):
        if self.kill and self.triggered:
            raise Killed()
        self.count += 1
        if self.count == self.at:
            self.triggered = True
            if self.kill:
                raise Killed()
            raise OSError("injected I/O error")


class _Handle:
    """A file opened for writing whose writes are fault points."""

    def __init__(self, handle, fault):
        self._handle = handle
        self._fault = fault

    def write(self, data):
        self._fault.point()
        return self._handle.write(data)

    def writelines(self, lines):
        self._fault.point()
        return self._handle.writelines(lines)

    def __getattr__(self, name):
        return getattr(self._handle, name)

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        return self._handle.__exit__(*exc)

    def __iter__(self):
        return iter(self._handle)


def _counted(real, fault):
    def call(*args, **kwargs):
        fault.point()
        return real(*args, **kwargs)
    return call


@contextlib.contextmanager
def injected(at, kill):
    """Inject the fault for the block; yields the Fault (see `triggered`)."""
    fault = Fault(at, kill)
    real_open, real_os_open = io.open, os.open

    def open_(file, mode="r", *args, **kwargs):
        if not set(mode) & set("wax+"):
            return real_open(file, mode, *args, **kwargs)
        # A descriptor was already counted when it was created.
        if not isinstance(file, int):
            fault.point()
        return _Handle(real_open(file, mode, *args, **kwargs), fault)

    def os_open(path, flags, *args, **kwargs):
        if flags & _WRITE_FLAGS:
            fault.point()
        return real_os_open(path, flags, *args, **kwargs)

    patches = [mock.patch("io.open", open_), mock.patch("builtins.open", open_),
               mock.patch("os.open", os_open)]
    for name in ("replace", "rename", "unlink", "remove", "rmdir", "mkdir", "link"):
        patches.append(mock.patch.object(os, name, _counted(getattr(os, name), fault)))
    for patch in patches:
        patch.start()
    try:
        yield fault
    finally:
        for patch in reversed(patches):
            patch.stop()
