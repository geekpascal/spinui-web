package agent

import "context"

// ApprovalHandler is called before sensitive tools run. Return approved=false to skip.
type ApprovalHandler func(ctx context.Context, toolName, args string) (approved bool, modifiedArgs string, err error)
