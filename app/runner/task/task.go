package task

import "errors"

// Returned, wrapped, by Start on a single-use task that has already been started. The server tasks wrap resources that cannot be
// restarted once cleaned up (an http.Server after Shutdown, a grpc.Server after Stop), so they refuse a second Start up front rather
// than failing obscurely inside the server. Build a new task for each run.
var ErrAlreadyStarted = errors.New("task has already been started and cannot be started again")
