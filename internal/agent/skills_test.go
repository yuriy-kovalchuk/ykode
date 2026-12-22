package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/yuriy-kovalchuk/ykode/internal/skills"
)

func testSkill() skills.Skill {
	return skills.Skill{
		Name:        "release",
		Description: "Run the release checklist.",
		Path:        "/home/me/.ykode/skills/release/SKILL.md",
		Body:        "# Release\n\nRun ./scripts/release.sh",
	}
}

func TestASkillIsExpandedOnlyWhenItIsInvoked(t *testing.T) {
	stub := &stubServer{scripts: []string{sse("", "done", "", nil, "stop")}}
	a, done := newAgent(t, stub,
		Options{MaxTurns: 2, MaxTokens: 128, Skills: []skills.Skill{testSkill()}}, &captureSink{})
	defer done()

	if err := a.Ask(context.Background(), "/skill:release publish report.pdf"); err != nil {
		t.Fatal(err)
	}
	messages := stub.lastRequest(t)["messages"].([]any)
	system := messages[0].(map[string]any)["content"].(string)
	if strings.Contains(system, testSkill().Body) || strings.Contains(system, "available_skills") {
		t.Errorf("the skill was added to the cached system prompt:\n%.300s", system)
	}
	if !hasVoice(messages, "user", "Run ./scripts/release.sh") ||
		!hasVoice(messages, "user", "publish report.pdf") {
		t.Errorf("the expanded skill did not reach the model: %+v", messages)
	}
	for _, raw := range messages {
		message := raw.(map[string]any)
		if message["role"] == "user" && strings.Contains(message["content"].(string), "/skill:release") {
			t.Errorf("the raw skill command was sent instead of its body: %+v", message)
		}
	}
}

func TestSkillCatalogDoesNotChangeTheSystemPrompt(t *testing.T) {
	withSkills := New(nil, nil, "m", Options{Skills: []skills.Skill{testSkill()}}, nil)
	withoutSkills := New(nil, nil, "m", Options{}, nil)
	if withSkills.history[0].Content != withoutSkills.history[0].Content {
		t.Error("loading a catalog changed the fixed system prompt")
	}
}

func TestAnUnknownSkillDoesNotStartARequest(t *testing.T) {
	stub := &stubServer{scripts: []string{sse("", "should not answer", "", nil, "stop")}}
	a, done := newAgent(t, stub, Options{Skills: []skills.Skill{testSkill()}}, &captureSink{})
	defer done()

	if err := a.Ask(context.Background(), "/skill:missing"); err == nil ||
		!strings.Contains(err.Error(), "unknown skill") {
		t.Fatalf("Ask error = %v, want an unknown-skill error", err)
	}
	if len(stub.requests) != 0 {
		t.Errorf("an unknown skill sent %d requests", len(stub.requests))
	}
}

func TestASteeredSkillIsExpandedBeforeItJoinsTheTurn(t *testing.T) {
	a := New(nil, nil, "m", Options{Skills: []skills.Skill{testSkill()}}, nil)
	a.Steer("/skill:release check the artifacts")
	messages := a.takeWaiting()
	if len(messages) != 1 || !strings.Contains(messages[0].Content, "Run ./scripts/release.sh") ||
		!strings.Contains(messages[0].Content, "check the artifacts") {
		t.Fatalf("steered messages = %+v", messages)
	}
}

func TestTheSkillsCommandListsNamesNotBodies(t *testing.T) {
	a := New(nil, nil, "m", Options{Skills: []skills.Skill{
		{Name: "zeta", Description: "Last.", Body: "zeta secret body"},
		{Name: "alpha", Description: "First.", Body: "alpha secret body"},
	}}, nil)
	text, quit, err := a.Command(context.Background(), "/skills")
	if err != nil || quit {
		t.Fatalf("Command(/skills) = quit %v, err %v", quit, err)
	}
	if strings.Index(text, "/skill:alpha") > strings.Index(text, "/skill:zeta") {
		t.Errorf("skills are not sorted:\n%s", text)
	}
	for _, body := range []string{"alpha secret body", "zeta secret body"} {
		if strings.Contains(text, body) {
			t.Errorf("/skills exposed a body %q:\n%s", body, text)
		}
	}
}
