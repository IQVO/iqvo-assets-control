//go:build integration

package postgres_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/pgtest"
)

// TestSpecificationDocumentsAreStoredOncePerDigest imports the fixture fleet twice: every bundle
// document reads back byte for byte, the second snapshot adds references but no document, the
// answers equal the memory double's, and a prune drops exactly the documents nothing references.
func TestSpecificationDocumentsAreStoredOncePerDigest(t *testing.T) {
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	url := pgtest.URL(t)
	pool, err := postgres.NewPool(ctx, url)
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
	mem := memory.NewStore()
	ref := service(t, mem, &memory.Bundles{}, fake)

	first := importOnce(t, pg)
	importOnce(t, ref)
	refs, err := repo.ListSpecifications(ctx, first, "warehouse-planning")
	if err != nil || len(refs) != 5 {
		t.Fatalf("references = %v %v", refs, err)
	}
	for _, r := range refs {
		doc, found, err := repo.ReadDocument(ctx, r.SHA256)
		want, rerr := os.ReadFile(filepath.Join(fakegithub.Dir(), "IQVO", "warehouse-planning", r.Path)) //nolint:gosec // a fixture path
		if err != nil || rerr != nil || !found || string(doc.Content) != string(want) || fleet.Digest(doc.Content) != r.SHA256 ||
			r.Integrity != fleet.IntegrityVerified || r.Size != len(want) {
			t.Fatalf("%s: found %v, %v %v, integrity %s", r.Path, found, err, rerr, r.Integrity)
		}
	}
	if _, found, err := repo.ReadDocument(ctx, strings.Repeat("0", 64)); found || err != nil {
		t.Fatalf("an unknown digest = %v %v", found, err)
	}
	for _, sys := range []string{"warehouse-planning", "product-master", "slotting-optimization"} {
		a, errA := pg.ListSpecifications(ctx, "", sys)
		b, errB := ref.ListSpecifications(ctx, "", sys)
		if errA != nil || errB != nil || asJSON(t, a) != asJSON(t, b) {
			t.Fatalf("%s lists differ: %v %v", sys, errA, errB)
		}
	}
	got, err := pg.GetSpecification(ctx, "", "product-master", usecases.SpecificationQuery{Kind: fleet.SpecAsyncAPI})
	want, _ := ref.GetSpecification(ctx, "", "product-master", usecases.SpecificationQuery{Kind: fleet.SpecAsyncAPI})
	if err != nil || string(got.Content) != string(want.Content) || len(got.Content) < 100_000 {
		t.Fatalf("documents differ: %v", err)
	}

	docs := count(`SELECT count(*) FROM specification_documents`)
	rows := count(`SELECT count(*) FROM specifications`)
	second := importOnce(t, pg)
	if count(`SELECT count(*) FROM specification_documents`) != docs || count(`SELECT count(*) FROM specifications`) != 2*rows {
		t.Fatal("an unchanged document is stored once: the second snapshot only adds references")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO specification_documents (sha256, size, content) VALUES ($1, 1, 'x')`, strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	if n, err := repo.Prune(ctx, 1); err != nil || n != 1 {
		t.Fatalf("pruned = %d %v", n, err)
	}
	if count(`SELECT count(*) FROM specifications WHERE snapshot_id = $1`, first) != 0 ||
		count(`SELECT count(*) FROM specifications WHERE snapshot_id = $1`, second) != rows ||
		count(`SELECT count(*) FROM specification_documents`) != docs {
		t.Fatal("the prune drops the pruned snapshot's references and the unreferenced document only")
	}

	ro, err := postgres.NewReadOnlyPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	reader := postgres.NewSnapshots(ro)
	if refs, err := reader.ListSpecifications(ctx, second, "warehouse-planning"); err != nil || len(refs) != 5 {
		t.Fatalf("read-only list = %d %v", len(refs), err)
	}
	if _, found, err := reader.ReadDocument(ctx, refs[0].SHA256); !found || err != nil {
		t.Fatalf("read-only document = %v %v", found, err)
	}
}
