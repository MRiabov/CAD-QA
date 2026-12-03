"""The dataset browser's read-only store over the generator's control ledgers.

The ledger readers and page models live in ``task_ledgers``; this wrapper holds
the paths the browser was given and turns a missing path into an unavailable
page instead of an error.

This is a manual-verification devtool. The generator never imports it.
"""

from __future__ import annotations

from pathlib import Path

from task_ledgers import (
    AbsenceLedgerPage,
    AbsenceLedgerRow,
    ReleaseSelection,
    ReleaseSelectionPage,
    ResidualLedgerPage,
    ResidualLedgerRow,
    TargetLedgerPage,
    TargetLedgerRow,
    absence_page,
    load_absence_ledger,
    load_release_selection,
    load_residual_ledger,
    load_target_ledger,
    release_selection_page,
    residual_page,
    target_ledger_page,
)


class LedgerStore:
    """The read-only control records the browser shows."""

    def __init__(
        self,
        absence_path: Path | None,
        residual_path: Path | None,
        target_ledger_path: Path | None = None,
        selection_path: Path | None = None,
    ) -> None:
        self.absence_path = absence_path
        self.residual_path = residual_path
        self.target_ledger_path = target_ledger_path
        self.selection_path = selection_path
        self.absence_rows: list[AbsenceLedgerRow] | None = (
            load_absence_ledger(absence_path) if absence_path is not None else None
        )
        self.residual_rows: list[ResidualLedgerRow] | None = (
            load_residual_ledger(residual_path) if residual_path is not None else None
        )
        self.target_ledger_rows: list[TargetLedgerRow] | None = (
            load_target_ledger(target_ledger_path)
            if target_ledger_path is not None
            else None
        )
        self.selection: ReleaseSelection | None = (
            load_release_selection(selection_path)
            if selection_path is not None
            else None
        )

    def absence(self, *, offset: int, limit: int) -> AbsenceLedgerPage:
        if self.absence_path is None:
            return AbsenceLedgerPage(
                available=False,
                path="",
                reason="the derived ledgers are unavailable in gold mode",
                total=0,
                offset=offset,
                limit=limit,
            )
        return absence_page(
            self.absence_path, self.absence_rows, offset=offset, limit=limit
        )

    def residual(self, *, offset: int, limit: int) -> ResidualLedgerPage:
        if self.residual_path is None:
            return ResidualLedgerPage(
                available=False,
                path="",
                reason="the derived ledgers are unavailable in gold mode",
                total=0,
                offset=offset,
                limit=limit,
            )
        return residual_page(
            self.residual_path, self.residual_rows, offset=offset, limit=limit
        )

    def target_ledger(self, *, offset: int, limit: int) -> TargetLedgerPage:
        if self.target_ledger_path is None:
            return TargetLedgerPage(
                available=False,
                path="",
                reason="the target ledger is unavailable outside a release run",
                total=0,
                offset=offset,
                limit=limit,
            )
        return target_ledger_page(
            self.target_ledger_path,
            self.target_ledger_rows,
            offset=offset,
            limit=limit,
        )

    def release_selection(self, *, offset: int, limit: int) -> ReleaseSelectionPage:
        if self.selection_path is None:
            return ReleaseSelectionPage(
                available=False,
                path="",
                reason="the release selection is unavailable outside a release run",
                total=0,
                offset=offset,
                limit=limit,
            )
        return release_selection_page(
            self.selection_path, self.selection, offset=offset, limit=limit
        )
