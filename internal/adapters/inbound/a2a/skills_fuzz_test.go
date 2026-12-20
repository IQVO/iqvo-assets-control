package a2a

import (
	"context"
	"net/http"
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
)

var fuzzSkills = []string{skillFindCapability, skillAssessChangeImpact, skillExplainElement, skillTraceConnection, skillPlanIntegration,
	skillSearchCatalog, "no_such_skill", ""}

// FuzzParseSkillRequest: whatever text a caller sends as the first message part, the request is either
// a skill request with a skill id or a 400 request-shape problem, never a panic or another outcome.
func FuzzParseSkillRequest(f *testing.F) {
	for _, s := range []string{``, `{}`, `{"skill":"find_capability","arguments":{"q":"x"}}`, `{"skill":"x"} {}`, `{"skill":"x"}}`, `{"skill":1}`, `[]`, `{"skill":"x","extra":1}`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		ec := &a2asrv.ExecutorContext{Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart(text))}
		req, prob := parseSkillRequest(ec)
		switch {
		case prob == nil && req.Skill == "":
			t.Fatalf("parseSkillRequest(%q) accepted a request without a skill", text)
		case prob != nil && prob.Status != http.StatusBadRequest:
			t.Fatalf("parseSkillRequest(%q) = problem %+v, want a 400", text, prob)
		}
	})
}

// FuzzSkillArguments: any skill id with any argument bytes, over the real reader of the fixture fleet, answers
// a result or a client-side problem (400 invalid argument, 404 not found, 409 not completed): never a panic and
// never a 500, and a result always has its one-line summary.
func FuzzSkillArguments(f *testing.F) {
	reads := newReads(f)
	deps := Deps{Reads: reads}
	f.Add(0, `{"q":"capacity plan","limit":3}`)
	f.Add(1, `{"target":"system:alpha","depth":2}`)
	f.Add(2, `{"target":"event:x:y"}`)
	f.Add(3, `{"from":"system:a","to":"system:b","maxHops":99}`)
	f.Add(4, `{"provider":"warehouse-planning"}`)
	f.Add(5, `{"q":"item","type":"message","limit":-1}`)
	f.Add(0, `{"q":"x"} extra`)
	f.Add(6, `{}`)
	f.Fuzz(func(t *testing.T, which int, args string) {
		skill := fuzzSkills[(which%len(fuzzSkills)+len(fuzzSkills))%len(fuzzSkills)]
		dto, prob := run(context.Background(), deps, skillRequest{Skill: skill, Arguments: []byte(args)})
		if prob != nil {
			if prob.Status < 400 || prob.Status > 499 {
				t.Fatalf("skill %q with %q answered %+v, want a client problem", skill, args, prob)
			}
			return
		}
		if dto.Summary() == "" {
			t.Fatalf("skill %q with %q answered a result without a summary", skill, args)
		}
	})
}
