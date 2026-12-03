"""CAD-QA evaluation runner.

The runner is a consumer tool: it reads the prompt-only view and the release
table, invokes an LLM model, and writes responses for ``generator eval grade``.
It never imports generator code and never owns release state.
"""

__version__ = "0.1.0"
