package store

import "fmt"

// DeleteBlockedError indicates a delete operation is prevented by related data
// that still references the target record.
type DeleteBlockedError struct {
	Resource string
	Detail   string
}

func (e *DeleteBlockedError) Error() string {
	resource := e.Resource
	if resource == "" {
		resource = "resource"
	}
	if e.Detail == "" {
		return fmt.Sprintf("cannot delete %s because related records still reference it", resource)
	}
	return fmt.Sprintf("cannot delete %s: %s", resource, e.Detail)
}
