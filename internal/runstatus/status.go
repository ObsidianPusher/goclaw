package runstatus

import (
	"context"
)

type Status string

const (
	Completed Status = "completed"
	Blocked   Status = "blocked"
	Cancelled Status = "cancelled"
	Failed    Status = "failed"
	TimedOut  Status = "timed_out"
)

func FromContextErr(err error) Status {
	switch err {
	case nil:
		return Completed
	case context.Canceled:
		return Cancelled
	case context.DeadlineExceeded:
		return TimedOut
	default:
		return Failed
	}
}

func IsFailure(status Status) bool {
	return status == Failed || status == TimedOut
}
