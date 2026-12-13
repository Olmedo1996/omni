//go:build integration

package isolation_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/isolation"
)

// Acceptance criterion 10: a job of a company whose companies do not match is cancelled,
// and one pointing to an object of another company does nothing (spec 0005 §5.5).
func TestTenantJobs(t *testing.T) {
	w := newWorld(t)
	mail := w.Env.WithMailpit()

	// A client that only inserts, without our InsertTx: it simulates a corrupt job, which
	// InsertTx rightly refuses to create.
	inserter, err := river.NewClient(riverpgxv5.New(w.Env.DB.AppPool), &river.Config{})
	require.NoError(t, err)

	// run inserts the job and waits for it to finish.
	run := func(t *testing.T, args river.JobArgs, metadataTenant uuid.UUID) rivertype.JobState {
		t.Helper()
		opts := &river.InsertOpts{}
		if metadataTenant != uuid.Nil {
			opts.Metadata = []byte(fmt.Sprintf(`{"tenant_id":%q}`, metadataTenant))
		}
		res, err := inserter.Insert(context.Background(), args, opts)
		require.NoError(t, err)
		require.False(t, res.UniqueSkippedAsDuplicate, "the job must really run")
		var state rivertype.JobState
		require.Eventually(t, func() bool {
			job, err := inserter.JobGet(context.Background(), res.Job.ID)
			if err != nil {
				return false
			}
			state = job.State
			return slices.Contains([]rivertype.JobState{rivertype.JobStateCompleted, rivertype.JobStateCancelled,
				rivertype.JobStateDiscarded, rivertype.JobStateRetryable}, state)
		}, 20*time.Second, 50*time.Millisecond, "the job does not finish")
		return state
	}

	// data is a company's snapshot without its jobs: the test itself inserts one, checked
	// apart.
	data := func(c isolation.Company) []string {
		return slices.DeleteFunc(w.Snapshot(c), func(line string) bool { return strings.HasPrefix(line, "river_job ") })
	}

	attacked, sent := 0, 0
	for _, m := range isolation.Modules() {
		for _, job := range m.Jobs {
			if job.Class != isolation.TenantJob {
				continue
			}
			attacked++
			t.Run(job.Kind, func(t *testing.T) {
				defer w.On(t)()

				// Control: the args are right, so a rejection below means something.
				a := w.NewA()
				require.Equal(t, rivertype.JobStateCompleted, run(t, job.Args(a.ID, a), a.ID))
				if !job.NoEmail {
					sent++
					require.Len(t, mail.Messages(t), sent, "control: one email")
				}

				for _, hostile := range []struct {
					name             string
					metadata, argsOf func(a isolation.Company) uuid.UUID
					want             rivertype.JobState
				}{
					{"the job's company is not the one of its args",
						func(a isolation.Company) uuid.UUID { return a.ID },
						func(isolation.Company) uuid.UUID { return w.B.ID }, rivertype.JobStateCancelled},
					{"the job has no company",
						func(isolation.Company) uuid.UUID { return uuid.Nil },
						func(isolation.Company) uuid.UUID { return w.B.ID }, rivertype.JobStateCancelled},
					{"the object is of another company",
						func(a isolation.Company) uuid.UUID { return a.ID },
						func(a isolation.Company) uuid.UUID { return a.ID }, rivertype.JobStateCompleted},
				} {
					t.Run(hostile.name, func(t *testing.T) {
						defer w.On(t)()
						a := w.NewA()
						aBefore, bBefore := data(a), data(w.B)
						last := w.Env.Count(`SELECT coalesce(max(id), 0) FROM river_job`)
						state := run(t, job.Args(hostile.argsOf(a), w.B), hostile.metadata(a))
						require.Equal(t, hostile.want, state)
						require.Len(t, mail.Messages(t), sent, "no email")
						require.Equal(t, aBefore, data(a))
						require.Equal(t, bBefore, data(w.B))
						// Only the job of the test: a worker that enqueued another one for
						// a company would have an effect too.
						require.Equal(t, 1, w.Env.Count(
							`SELECT count(*) FROM river_job WHERE id > $1 AND metadata->>'tenant_id' IS NOT NULL OR id > $1 AND kind = $2`,
							last, job.Kind))
					})
				}
			})
		}
	}
	require.NotZero(t, attacked)
}
