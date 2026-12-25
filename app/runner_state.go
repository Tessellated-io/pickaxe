package app

import (
	"fmt"
)

// Runner lifecycle state
type runnerState uint8

const (
	runnerStateReady runnerState = iota
	runnerStateRunning
	runnerStateStopRequested // stop has been called
	runnerStateStopping      // stop has been called, and the internal stop call has been completed
	runnerStateStopped       // stop has been called, and the internal stop call has been completed, and the task has finished
	runnerStateCleaningUp
	runnerStateCleanedUp
)

var runnerStateToText = map[runnerState]string{
	runnerStateReady:         "runner_state_ready",
	runnerStateRunning:       "runner_state_running",
	runnerStateStopRequested: "runner_state_stop_requested",
	runnerStateStopping:      "runner_state_stopping",
	runnerStateStopped:       "runner_state_stopped",
	runnerStateCleaningUp:    "runner_state_cleaning_up",
	runnerStateCleanedUp:     "runnerStateCleanedUp",
}

// fmt.Stringer

func (r runnerState) String() string {
	str, ok := runnerStateToText[r]
	if ok {
		return str
	}
	return fmt.Sprintf("unknown runner state: %d", r)
}
