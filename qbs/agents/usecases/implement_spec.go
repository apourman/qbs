package usecases

import (
	"fmt"

	agents "github.com/apourman/qbs/qbs/agents/domain"
)

// ImplementSpecInput contains the concrete inputs needed to turn a spec's
// ticket graph into an approval artifact. It is the workflow boundary between
// implement-spec's ticket interpretation and the dispatch gate.
type ImplementSpecInput struct {
	Catalog           agents.Catalog
	Harness           agents.Harness
	Plan              agents.Plan
	Tickets           []agents.Ticket
	CustomAssignments map[string]agents.Assignment
	GlobalLimit       int
	RoleLimits        map[string]int
	ClassLimits       map[string]int
	WorkflowBudget    agents.WorkflowBudget
	OptionalRoles     []agents.OptionalRoleStatus
	ReviewScope       string
}

// ImplementSpecPreflight is the pending, rendered approval shown before any
// implementation ticket is dispatched.
type ImplementSpecPreflight struct {
	Approval agents.DispatchApproval
	Table    string
}

// PrepareImplementSpec resolves every known ticket, renders its approval
// table, and leaves the approval pending until the user accepts it.
func PrepareImplementSpec(input ImplementSpecInput) (ImplementSpecPreflight, error) {
	if input.GlobalLimit == 0 {
		input.GlobalLimit = 2
	}
	plan, err := input.Catalog.ResolveTicketPlanWithLimits(input.Tickets, input.Harness, input.Plan, input.CustomAssignments, input.GlobalLimit, input.RoleLimits, input.ClassLimits)
	if err != nil {
		return ImplementSpecPreflight{}, fmt.Errorf("prepare implement-spec: %w", err)
	}
	approval := agents.DispatchApproval{
		Plan:           input.Plan,
		TicketPlan:     plan,
		WorkflowBudget: input.WorkflowBudget,
		OptionalRoles:  append([]agents.OptionalRoleStatus(nil), input.OptionalRoles...),
		ReviewScope:    input.ReviewScope,
	}
	table, err := agents.FormatDispatchApproval(approval)
	if err != nil {
		return ImplementSpecPreflight{}, fmt.Errorf("prepare implement-spec approval: %w", err)
	}
	return ImplementSpecPreflight{Approval: approval, Table: table}, nil
}

// ApproveImplementSpec records the user's approval and snapshots the exact
// plan that later dispatch, merge, review, and handoff phases must use.
func ApproveImplementSpec(preflight ImplementSpecPreflight, eventName string) (agents.ImplementationContext, error) {
	approval := preflight.Approval
	approval.Approved = true
	return agents.NewImplementationContext(approval, eventName)
}

// AuthorizeImplementSpecDispatch is the workflow's single dispatch seam. It
// prevents callers from bypassing the approved row or changing invocation
// parameters between approval and harness execution.
func AuthorizeImplementSpecDispatch(context agents.ImplementationContext, request agents.TicketDispatchRequest, state agents.TicketDispatchState) (agents.TicketDispatchAuthorization, error) {
	return context.Current.AuthorizeTicketDispatchRequest(request, state)
}

// FormatImplementSpecHandoff renders the current approved plan for the final
// merger, review, fixes, integration, and postflight handoff.
func FormatImplementSpecHandoff(context agents.ImplementationContext, specPath, specBranch, finalRevision string, coverage []agents.RequirementResult, checks, conclusions, findings []agents.Evidence, gates, risks []string) (string, error) {
	return agents.FormatReviewHandoff(agents.ReviewHandoff{
		SpecPath:            specPath,
		SpecBranch:          specBranch,
		FinalRevision:       finalRevision,
		Context:             context,
		RequirementCoverage: coverage,
		VerifiedChecks:      checks,
		InferredConclusions: conclusions,
		ReviewFindings:      findings,
		RemainingGates:      gates,
		Risks:               risks,
	})
}
