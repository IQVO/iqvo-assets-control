package a2a

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/a2aproject/a2a-go/v2/a2asrv"

	"github.com/IQVO/iqvo-assets-control/config"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/github"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
)

const testAgentURL = "http://iqvo-assets-control-a2a.warehouse-systems.svc.cluster.local:8093/"

// snakeCaseKeys are the REST/MCP argument names this surface does NOT accept; no answer or card text
// may teach them.
var snakeCaseKeys = []string{"max_authority", "snapshot_id", "message_id"}

// newReads is one import of the fixture fleet (the fakegithub bundles of warehouse-planning, product-master,
// slotting-optimization, ...) into the memory store, read through the SAME usecases.Reader cmd/a2a wires.
func newReads(t *testing.T) *usecases.Reader {
	t.Helper()
	fake := fakegithub.New(fakegithub.Dir())
	t.Cleanup(fake.Close)
	reg, err := appconfig.Parse(config.Applications)
	if err != nil {
		t.Fatal(err)
	}
	store := memory.NewStore()
	svc, err := usecases.New(usecases.DefaultConfig(), usecases.Deps{Snapshots: store, Models: store,
		Fetcher: github.New(github.Config{APIBaseURL: fake.URL, RawBaseURL: fake.RawURL()}), Registry: reg,
		Bundles: &memory.Bundles{}, Decoder: github.Decoder{}, Clock: system.Clock{}, IDs: system.IDs{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.RequestImport(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunNextImport(context.Background()); err != nil {
		t.Fatal(err)
	}
	r, err := usecases.NewReader(store, store)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// wireEnvelope is a TEST-LOCAL copy of the answer contract. If the adapter's envelope drifts, this
// suite fails instead of silently following it.
type wireEnvelope struct {
	Skill string `json:"skill"`
	Data  struct {
		Capability *struct {
			Snapshot string `json:"snapshot"`
			Query    string `json:"query"`
			Total    int    `json:"total"`
			Matches  []struct {
				ID          string `json:"id"`
				Name        string `json:"name"`
				Kind        string `json:"kind"`
				Authority   string `json:"authority"`
				System      string `json:"system"`
				Release     string `json:"release"`
				Endpoint    string `json:"endpoint"`
				Description string `json:"description"`
			} `json:"matches"`
		} `json:"capability"`
		Impact *struct {
			Snapshot string `json:"snapshot"`
			Target   string `json:"target"`
			Depth    int    `json:"depth"`
			Affected []struct {
				Type         string   `json:"type"`
				ID           string   `json:"id"`
				Name         string   `json:"name"`
				Distance     int      `json:"distance"`
				Technologies []string `json:"technologies"`
				Path         []string `json:"path"`
			} `json:"affected"`
		} `json:"impact"`
		Briefing *struct {
			Snapshot    string           `json:"snapshot"`
			Subject     map[string]any   `json:"subject"`
			Summary     string           `json:"summary"`
			Downstream  []map[string]any `json:"downstream"`
			Suggestions []struct {
				Skill     string         `json:"skill"`
				Arguments map[string]any `json:"arguments"`
			} `json:"suggestions"`
		} `json:"briefing"`
		Paths *struct {
			Snapshot  string `json:"snapshot"`
			Connected bool   `json:"connected"`
			Direct    bool   `json:"direct"`
			Paths     []struct {
				Length int `json:"length"`
				Hops   []struct {
					From      map[string]any `json:"from"`
					To        map[string]any `json:"to"`
					Direction string         `json:"direction"`
				} `json:"hops"`
			} `json:"paths"`
			Summary string `json:"summary"`
		} `json:"paths"`
		Integration *struct {
			Snapshot        string           `json:"snapshot"`
			Provider        map[string]any   `json:"provider"`
			Existing        map[string]any   `json:"existing"`
			Events          []map[string]any `json:"events"`
			Recommendations []string         `json:"recommendations"`
			Summary         string           `json:"summary"`
		} `json:"integration"`
		Search *struct {
			Snapshot string `json:"snapshot"`
			Query    string `json:"query"`
			Type     string `json:"type"`
			Total    int    `json:"total"`
			Hits     []struct {
				Type  string `json:"type"`
				ID    string `json:"id"`
				Label string `json:"label"`
			} `json:"hits"`
		} `json:"search"`
	} `json:"data"`
	Problem *struct {
		Type   string `json:"type"`
		Title  string `json:"title"`
		Detail string `json:"detail"`
		Status int    `json:"status"`
	} `json:"problem"`
}

type wire struct {
	client *a2aclient.Client
	// seen collects every text an agent could read, for the vocabulary-leak check.
	seen []string
}

func newWire(t *testing.T, deps Deps) *wire {
	t.Helper()
	srv := httptest.NewServer(Handler(NewExecutor(deps)))
	t.Cleanup(srv.Close)
	client, err := a2aclient.NewFromCard(context.Background(), Card(Config{AgentURL: srv.URL + "/", Version: "test"}))
	if err != nil {
		t.Fatalf("NewFromCard: %v", err)
	}
	return &wire{client: client}
}

// call sends one message part and returns the decoded envelope and the one-line text summary.
func (w *wire) call(t *testing.T, part *a2a.Part) (wireEnvelope, string) {
	t.Helper()
	resp, err := w.client.SendMessage(context.Background(), &a2a.SendMessageRequest{Message: a2a.NewMessage(a2a.MessageRoleUser, part)})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	msg, ok := resp.(*a2a.Message)
	if !ok || len(msg.Parts) < 2 {
		t.Fatalf("reply = %T, want a message with a data and a text part", resp)
	}
	data, ok := msg.Parts[0].Content.(a2a.Data)
	if !ok {
		t.Fatalf("first reply part is %T, want data", msg.Parts[0].Content)
	}
	raw, _ := json.Marshal(data.Value)
	var env wireEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("reply is not the skill envelope: %v (%s)", err, raw)
	}
	text, _ := msg.Parts[1].Content.(a2a.Text)
	w.seen = append(w.seen, string(text))
	if env.Problem != nil {
		w.seen = append(w.seen, env.Problem.Title, env.Problem.Detail)
	}
	return env, string(text)
}

func (w *wire) skill(t *testing.T, skill string, args map[string]any) (wireEnvelope, string) {
	t.Helper()
	return w.call(t, a2a.NewDataPart(map[string]any{"skill": skill, "arguments": args}))
}

func wantProblem(t *testing.T, env wireEnvelope, status int, slug string) {
	t.Helper()
	if env.Problem == nil {
		t.Fatalf("expected a %d problem, got data: %+v", status, env.Data)
	}
	if env.Problem.Status != status || env.Problem.Type != problemBaseURI+slug {
		t.Fatalf("problem = %+v, want %d %s", env.Problem, status, slug)
	}
}

// serve mounts the handler and the card the way cmd/a2a does and returns the server.
func serve(t *testing.T, deps Deps) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("/", Handler(NewExecutor(deps)))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(Card(Config{AgentURL: srv.URL + "/", Version: "test"})))
	return srv
}
