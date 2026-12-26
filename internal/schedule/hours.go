// SPDX-License-Identifier: Apache-2.0

package schedule

import "time"

// Hours are the working hours of a team. The clock changes move them as they
// move the windows of a layer.
type Hours struct {
	TimeZone string   `json:"time_zone"` // IANA name; the windows are local to it
	Windows  []Window `json:"windows"`   // none for all the time
}

// horizon is how far Next looks ahead. A window comes back after a week,
// and a change of the clock can swallow it once.
const horizon = 15 * 24 * time.Hour

// Next returns the first instant within the hours that is not before at. It
// is at itself during the hours, and zero if no hours come.
func (h Hours) Next(at time.Time) (time.Time, error) {
	zone, err := Zone(h.TimeZone)
	if err != nil {
		return time.Time{}, err
	}
	at = at.UTC()
	for _, open := range (Layer{Windows: h.Windows}).windows(at, at.Add(horizon), zone) {
		if open.end.After(at) {
			return later(open.start, at).UTC(), nil
		}
	}
	return time.Time{}, nil
}
