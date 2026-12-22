package config

import "testing"

func TestTheAPIKeyComesFromTheEnvironment(t *testing.T) {
	fakeHome(t)
	t.Setenv("LOCAL_LLM_API_KEY", "sk-test")

	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKey != "sk-test" {
		t.Error("API key did not come from LOCAL_LLM_API_KEY")
	}
}
