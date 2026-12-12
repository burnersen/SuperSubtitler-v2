package job

import (
	"testing"

	"github.com/burnersen/SuperSubtitler-v2/internal/engine"
)

func TestAnEchoOfThePromptIsDropped(t *testing.T) {
	seg := func(text string, p float64) engine.Segment {
		return engine.Segment{Text: text, Tokens: []engine.Token{{P: p}, {P: p}}}
	}
	prompt := "Hello, welcome. How are you? I'm fine, thanks."
	got := dropPromptEcho([]engine.Segment{
		seg(" I'm fine, thanks.", 0.68),  // echo in the music before the first words
		seg(" I'm fine, thanks.", 0.95),  // really said
		seg(" Fine, thanks a lot.", 0.5), // not the prompt's end
		seg(" How are you?", 0.5),        // not its end either
	}, prompt)
	if len(got) != 3 || got[0].Tokens[0].P != 0.95 {
		t.Errorf("kept %v", got)
	}
}
