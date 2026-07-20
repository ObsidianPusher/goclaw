package backup

import "sync/atomic"

// operationInProgress prevents concurrent backup/restore runs across handlers.
var operationInProgress atomic.Bool

// TryStartOperation attempts to acquire the global backup/restore lock.
func TryStartOperation() bool {
	return operationInProgress.CompareAndSwap(false, true)
}

// EndOperation releases the global backup/restore lock.
func EndOperation() {
	operationInProgress.Store(false)
}

