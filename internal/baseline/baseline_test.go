package baseline

import "testing"

func TestFind(t *testing.T) {
	for in, want := range map[string]string{
		"claude-opus5.5": "claude-opus-5.5", "claude-opus-5-5": "claude-opus-5.5", "Claude Fable 5.2": "claude-fable-5.2",
		"chatgp-6.1-terra": "chatgpt-6.1-terra", "gpt-6.2-astra": "chatgpt-6.2-astra", "deepseek-flash": "deepseek-flash-1017",
		"gpt-6.2-sol": "chatgpt-6.2-sol",
	} {
		m := Find(in)
		if m == nil || m.ID != want {
			t.Errorf("%s: %v", in, m)
		}
	}
	if m := Find("gemini-3.5-flash"); m != nil {
		t.Errorf("gemini matched %s", m.ID)
	}
}

func TestEmbeddedLoad(t *testing.T) {
	bls, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if bls["deepseek-flash-1017"] == nil {
		t.Fatal("deepseek baseline missing")
	}
}
