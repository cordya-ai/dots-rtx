package catalog

import "testing"

func TestUpdateSteps(t *testing.T) {
	c, _ := Load()
	n := 0
	for _, it := range c.Items {
		steps := it.UpdateSteps()
		if len(steps) == 0 {
			continue
		}
		n++
		for _, s := range steps {
			if err := CheckStep(s); err != nil {
				t.Errorf("%s: %v", it.ID, err)
			}
		}
	}
	if n < 200 {
		t.Errorf("only %d applications can be updated", n)
	}
	for id, want := range map[string]bool{"git": true, "microsoft-copilot": true, "numba": true, "hf": true, "vercel-cli": true, "calibre": true, "wsl-gdb": true, "fastlane": true,
		"cuda": false, "llama-cpp": false, "nvidia-driver": false, "ct-vllm": false, "nvidia-skills": false} {
		if got := len(c.Get(id).UpdateSteps()) > 0; got != want {
			t.Errorf("%s: %v", id, got)
		}
	}
	if s := c.Get("hf").UpdateSteps()[0].Script; s != "uv tool upgrade huggingface_hub" {
		t.Error(s)
	}
	if p := c.Get("pytorch").Pinned(); p != "2.14.0+cu134" {
		t.Error(p)
	}
	if p := c.Get("numba").Pinned(); p != "" {
		t.Error(p)
	}
}
