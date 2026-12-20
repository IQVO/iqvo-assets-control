//go:build integration

package postgres_test

import (
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/pgtest"
)

// TestDecisionRecordsRoundTripAndTheirTextsSurviveThePrune imports the fixture fleet twice: the
// records read back equal to the memory double's, their texts are stored once per digest, and a
// prune keeps the text a retained snapshot's decision row names while dropping what nothing names.
func TestDecisionRecordsRoundTripAndTheirTextsSurviveThePrune(t *testing.T) {
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	pool, err := postgres.NewPool(ctx, pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	repo := postgres.NewSnapshots(pool)
	pg := service(t, repo, postgres.NewBundles(pool), fake)
	ref := service(t, memory.NewStore(), &memory.Bundles{}, fake)

	first := importOnce(t, pg)
	importOnce(t, ref)
	got, err := pg.ListDecisions(ctx, first, usecases.DecisionFilter{})
	want, werr := ref.ListDecisions(ctx, "", usecases.DecisionFilter{})
	if err != nil || werr != nil || len(got.Items) != 7 || asJSON(t, got.Items) != asJSON(t, want.Items) {
		t.Fatalf("decisions differ from the memory double's: %d items, %v %v", len(got.Items), err, werr)
	}
	text, err := pg.GetDecisionText(ctx, first, "warehouse-planning:0003")
	if err != nil || !strings.HasPrefix(string(text.Content), "# 3. Capacity plans are versioned") {
		t.Fatalf("text = %q %v", text.Content, err)
	}

	docs := count(`SELECT count(*) FROM specification_documents`)
	rows := count(`SELECT count(*) FROM resources WHERE type = 'decision' AND snapshot_id = $1`, first)
	second := importOnce(t, pg)
	if rows != 7 || count(`SELECT count(*) FROM specification_documents`) != docs ||
		count(`SELECT count(*) FROM resources WHERE type = 'decision'`) != 2*rows {
		t.Fatalf("an unchanged record's text is stored once: %d rows, %d documents", rows, docs)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO specification_documents (sha256, size, content) VALUES ($1, 1, 'x')`, strings.Repeat("b", 64)); err != nil {
		t.Fatal(err)
	}
	if n, err := repo.Prune(ctx, 1); err != nil || n != 1 {
		t.Fatalf("pruned = %d %v", n, err)
	}
	if count(`SELECT count(*) FROM specification_documents`) != docs {
		t.Fatal("the prune drops the unreferenced document only, never a text a retained decision names")
	}
	if kept, err := pg.GetDecisionText(ctx, second, "warehouse-planning:0003"); err != nil || string(kept.Content) != string(text.Content) {
		t.Fatalf("the retained snapshot reads its text: %v", err)
	}
	if _, err := pg.GetDecisionText(ctx, first, "warehouse-planning:0003"); err == nil {
		t.Fatal("the pruned snapshot is gone")
	}
}
