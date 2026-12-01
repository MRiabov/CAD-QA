package run

import (
	"fmt"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// topUpPlan is the controller's `--add-tasks` decision. Needed is false when the
// current plan already carries the requested target; that repeat is a no-op
// (run-contract.md#911-dev-sample-mode-and-top-up).
type topUpPlan struct {
	Needed            bool
	Target            int
	Version           int
	ParentPlanVersion int
}

// prepareTopUp computes the plan revision a top-up asks for. The base is the
// run's original plan target, so repeating the same --add-tasks N is a no-op
// instead of compounding; a target below the current plan never lowers it.
func (e *environment) prepareTopUp() error {
	if e.options.AddTasks <= 0 {
		return nil
	}
	plans, err := e.planRevisions()
	if err != nil {
		return err
	}
	if len(plans) == 0 {
		return &UsageError{Message: "--add-tasks raises an existing plan; run once without it before adding tasks"}
	}
	base := plans[0].ReleaseTaskCount
	latest := plans[len(plans)-1]
	target := base + e.options.AddTasks
	if latest.ReleaseTaskCount >= target {
		e.topUp = &topUpPlan{Needed: false, Target: latest.ReleaseTaskCount}
		return nil
	}
	e.topUp = &topUpPlan{
		Needed:            true,
		Target:            target,
		Version:           latest.PlanVersion + 1,
		ParentPlanVersion: latest.PlanVersion,
	}
	return nil
}

// planRevisions reads the plan parts in revision order. The first row is the
// run's original target; the last is the current work list.
func (e *environment) planRevisions() ([]iocontracts.TaskQuotaPlan, error) {
	parts, err := e.successParts(iocontracts.Stem03aAllocateTaskQuotas)
	if err != nil {
		return nil, err
	}
	plans := make([]iocontracts.TaskQuotaPlan, 0, len(parts))
	for _, path := range parts {
		rows, err := shared.ReadParquet[iocontracts.TaskQuotaPlan](path)
		if err != nil {
			return nil, fmt.Errorf("read plan %s: %w", path, err)
		}
		plans = append(plans, rows...)
	}
	sort.Slice(plans, func(left, right int) bool {
		return plans[left].PlanVersion < plans[right].PlanVersion
	})
	return plans, nil
}

// planOverride is one plan revision's absolute target and parent. The slow
// loop passes the current plan's target; a top-up passes the raised one.
type planOverride struct {
	ReleaseTaskCount  int
	ParentPlanVersion int
	// TopUp starts the plan's expansion budget afresh. A slow-loop replan keeps
	// the round, because one plan's budget bounds that loop.
	TopUp bool
}

// topUpOverride is the override the 03a pipeline stage uses, or nil for the
// initial plan.
func (e *environment) topUpOverride() *planOverride {
	if e.topUp == nil || !e.topUp.Needed {
		return nil
	}
	return &planOverride{
		ReleaseTaskCount:  e.topUp.Target,
		ParentPlanVersion: e.topUp.ParentPlanVersion,
		TopUp:             true,
	}
}
