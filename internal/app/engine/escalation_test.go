// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/store"
)

func TestTheTextsOfAnEscalation(t *testing.T) {
	g := store.GroupDetails{
		ID: "g1", Title: "Disk full", Severity: "critical", Labels: map[string]string{"b": "2", "a": "1"}, Service: "db", Team: "Core", Policy: "Night",
		StartedAt: time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC), Events: 3, At: escalation.Position{Loop: 2, Step: 1}, Steps: 3, Loops: 2,
	}
	skipped := []store.Skip{
		{At: escalation.Position{Loop: 1, Step: 3}, People: []string{"Dan"}, Failed: true},
		{At: escalation.Position{Loop: 2, Step: 1}, Kind: escalation.Schedule, Target: "Primary"},
		{At: escalation.Position{Loop: 2, Step: 2}, Kind: escalation.Team, Target: "Core"},
		{At: escalation.Position{Loop: 2, Step: 3}, Kind: escalation.Team, Target: "Core", People: []string{"Ann", "Bob"}},
		{At: escalation.Position{Loop: 2, Step: 3}, Kind: escalation.User, Target: "Ann", People: []string{"Ann"}},
	}
	const reasons = "Step 3 of 3, loop 1 of 2: delivery to Dan failed on every channel\n" +
		"Step 1 of 3, loop 2 of 2: nobody is on call in schedule Primary\n" +
		"Step 2 of 3, loop 2 of 2: nobody is in team Core\n" +
		"Step 3 of 3, loop 2 of 2: Ann, Bob have no usable paging channel\n" +
		"Step 3 of 3, loop 2 of 2: Ann has no usable paging channel\n"
	const about = "Service: db\nTeam: Core\nStarted: 2027-01-04 09:00:00 UTC\nEvents: 3\n"
	deleted := g
	deleted.Policy = ""
	later, snoozed, acknowledged := g, g, g
	later.Waited = 5 * time.Minute
	snoozed.TimeZone = "Asia/Ho_Chi_Minh"
	snoozed.Returned = &store.Return{From: "snoozed", Person: "Ann", At: g.StartedAt.Add(time.Hour)}
	acknowledged.Returned = &store.Return{From: "acknowledged", At: g.StartedAt.Add(time.Hour)}
	const page = "Labels: a=1, b=2\nEscalation: step 1 of 3, loop 2 of 2\nAlert group: g1"
	for _, tt := range []struct{ got, want string }{
		{texts{}.Page(later), "FIRING critical\nDisk full\n\nNot acknowledged for 5 min.\n\n" + about + page},
		{
			texts{}.Page(snoozed), "FIRING critical\nDisk full\n\nSnooze by Ann ended at 2027-01-04 17:00:00 UTC+07:00.\n\n" +
				strings.Replace(about, "09:00:00 UTC", "16:00:00 UTC+07:00", 1) + page,
		},
		{texts{}.Page(acknowledged), "FIRING critical\nDisk full\n\nAcknowledgement by somebody expired at 2027-01-04 10:00:00 UTC.\n\n" + about + page},
		{texts{}.Page(g), "FIRING critical\nDisk full\n\n" + about + "Labels: a=1, b=2\nEscalation: step 1 of 3, loop 2 of 2\nAlert group: g1"},
		{texts{}.Skipped(g, skipped), "STEP SKIPPED\nDisk full\n\n" + reasons + "Service: db\nAlert group: g1"},
		{texts{}.Unclaimed(g, skipped), "UNCLAIMED critical\nDisk full\n\nNobody acknowledged. Policy Night ended in loop 2 of 2.\n" + reasons + about + "Alert group: g1"},
		{texts{}.Unclaimed(deleted, nil), "UNCLAIMED critical\nDisk full\n\nNo escalation policy pages anybody for this alert.\n" + about + "Alert group: g1"},
		{
			texts{}.Gaps(store.GapDetails{Schedule: "Primary", Team: "Core", TimeZone: "Asia/Ho_Chi_Minh", Gaps: []store.Gap{
				{Start: g.StartedAt, End: g.StartedAt.Add(time.Hour)}, {Start: g.StartedAt.Add(2 * time.Hour), Open: true},
			}}), "NOBODY ON CALL\nSchedule Primary\n\nFrom 2027-01-04 16:00:00 UTC+07:00 to 2027-01-04 17:00:00 UTC+07:00.\n" +
				"From 2027-01-04 18:00:00 UTC+07:00 on, for at least 7 days.\n\n" +
				"An escalation skips the steps of this schedule then. An override or another layer can cover it.\nTeam: Core",
		},
	} {
		if got := notify.Decode(tt.got).Text(); got != tt.want {
			t.Errorf("text:\n%s\nwant\n%s", got, tt.want)
		}
	}
}
