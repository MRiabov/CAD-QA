"""Sandbox adapters for the ``shell`` tool."""

from eval.sandbox.base import Sandbox
from eval.sandbox.fake import FakeSandbox
from eval.sandbox.llm_sandbox import LlmSandbox

__all__ = ["FakeSandbox", "LlmSandbox", "Sandbox"]
