package util

import "time"

func NewDeadlineWatcher(ddl time.Duration, timeOut func()) (done func()) {
	timer := time.AfterFunc(ddl, timeOut)
	return func() { timer.Stop() }
}
