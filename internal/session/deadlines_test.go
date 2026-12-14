package session

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/llm"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

// TestLLMDeadlines: the default deadlines grow with the input.
func TestLLMDeadlines(t *testing.T) {
	cfg := New(Config{}).cfg
	s := time.Second
	for _, c := range []struct {
		chars                    int
		floor                    time.Duration
		firstToken, stall, total time.Duration
	}{
		{0, cfg.LLMTimeout, 15 * s, 5 * s, 20 * s},
		{40, cfg.LLMTimeout, 15200 * time.Millisecond, 5 * s, 20 * s},
		{300, cfg.LLMTimeout, 16500 * time.Millisecond, 5 * s, 46500 * time.Millisecond},
		{366, cfg.LLMTimeout, 16830 * time.Millisecond, 5 * s, 53430 * time.Millisecond},
		{100, cfg.WriteTimeout, 15500 * time.Millisecond, 5 * s, 60 * s},
		{3000, cfg.WriteTimeout, 30 * s, 5 * s, 330 * s},
	} {
		req := cfg.llmDeadlines(llm.Request{}, c.chars, c.floor, false)
		if req.FirstTokenTimeout != c.firstToken || req.StallTimeout != c.stall || req.Timeout != c.total {
			t.Errorf("%d characters: first token %v, stall %v, total %v; want %v, %v, %v", c.chars,
				req.FirstTokenTimeout, req.StallTimeout, req.Timeout, c.firstToken, c.stall, c.total)
		}
		// Thinking: ThinkFactor times the first token and the whole, the
		// same stall.
		th := cfg.llmDeadlines(llm.Request{}, c.chars, c.floor, true)
		if th.FirstTokenTimeout != ThinkFactor*c.firstToken || th.StallTimeout != c.stall || th.Timeout != ThinkFactor*c.total {
			t.Errorf("%d characters, thinking: first token %v, stall %v, total %v", c.chars, th.FirstTokenTimeout, th.StallTimeout, th.Timeout)
		}
	}
}

// script is one answer of pacedLLM: its first delta after first (-1:
// never), then the text in deltas of two runes every pause, waiting
// stall (forever when -1) before delta stallAt (0: none).
type script struct {
	text         string
	first, pause time.Duration
	stallAt      int
	stall        time.Duration
}

// pacedLLM is a backend that answers each request with the next script
// (the last repeats), honouring its context.
type pacedLLM struct {
	scripts []script
	mu      sync.Mutex
	reqs    []llm.Request
}

func (p *pacedLLM) Info() llm.BackendInfo { return llm.BackendInfo{ID: "paced"} }

func (p *pacedLLM) Chat(ctx context.Context, req llm.Request) (llm.Response, error) {
	p.mu.Lock()
	p.reqs = append(p.reqs, req)
	s := p.scripts[min(len(p.reqs), len(p.scripts))-1]
	p.mu.Unlock()
	wait := func(d time.Duration) error {
		if d < 0 {
			<-ctx.Done()
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
			return nil
		}
	}
	if err := wait(s.first); err != nil {
		return llm.Response{}, err
	}
	rs := []rune(s.text)
	for i, n := 0, 0; i < len(rs); i, n = i+2, n+1 {
		pause := s.pause
		if n == 0 {
			pause = 0
		} else if s.stallAt > 0 && n == s.stallAt {
			pause = s.stall
		}
		if err := wait(pause); err != nil {
			return llm.Response{}, err
		}
		if req.OnDelta != nil {
			req.OnDelta(string(rs[i:min(i+2, len(rs))]))
		}
	}
	return llm.Response{Text: s.text, FinishReason: llm.FinishStop}, nil
}

// TestCleanupDeadlines: Transcribe's clean-up over llm.Client with the
// progress deadlines. A piece whose first token is late, or that stalls,
// keeps its text as recognised (a cut-off answer would lose words), and
// the next piece runs at once and is cleaned up; a slow but steady
// answer passes, however much longer than the first-token and stall
// deadlines it takes; a stream past the request's cap ends.
func TestCleanupDeadlines(t *testing.T) {
	ms := time.Millisecond
	pieces := compose.Pieces(longZH)
	if len(pieces) != 2 {
		t.Fatalf("%d pieces", len(pieces))
	}
	second := script{text: "讨论预算。", first: 10 * ms, pause: 10 * ms}
	steady := strings.Repeat("我们下周三开会。", 4) // 16 deltas
	for _, c := range []struct {
		name    string
		text    string // recognised
		llm     *pacedLLM
		cfg     func(*Config)
		result  string
		problem string // the logged warning ("" for none)
		most    time.Duration
	}{
		{"the first token is late", longZH, &pacedLLM{scripts: []script{{text: "x", first: -1}, second}}, nil,
			pieces[0].Text + "讨论预算。", "piece 1 of 2: no first token within", 4 * time.Second},
		{"a piece stalls", longZH, &pacedLLM{scripts: []script{{text: steady, pause: 10 * ms, stallAt: 3, stall: -1}, second}}, nil,
			pieces[0].Text + "讨论预算。", "piece 1 of 2: no new token for 500ms after 3 pieces", 3 * time.Second},
		{"slow but steady", longZH, &pacedLLM{scripts: []script{{text: steady, first: 800 * ms, pause: 150 * ms}, second}},
			func(c *Config) { c.LLMPerChar = 20 * ms },
			steady + "讨论预算。", "", 6 * time.Second},
		{"past the cap", "hello aura link", &pacedLLM{scripts: []script{{text: steady, pause: 100 * ms}}},
			func(c *Config) { c.LLMFirstToken, c.LLMTimeout = 200*ms, 600*ms }, "hello VoxtMini", "no answer within 600ms", 3 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, c.name != "past the cap", func(t *testing.T) {
				h := newHarness(t, &fakeFile{text: c.text}, &llm.Client{Backend: c.llm}, func(cfg *Config, _ *settings.Settings) {
					if c.cfg != nil {
						c.cfg(cfg)
					}
				})
				h.speak(h.start(), 5)
				end := h.rec.wait(t)
				if end.Result != c.result {
					t.Errorf("result %q, want %q", end.Result, c.result)
				}
				if c.problem == "" {
					if end.Problem != nil {
						t.Errorf("problem %+v", end.Problem)
					}
				} else if end.Problem == nil || end.Problem.Code != ProblemLLM || !end.Problem.Degraded || !h.logged(c.problem) {
					t.Errorf("problem %+v, logs %q", end.Problem, h.logs)
				}
				if end.Timings.LLM > c.most {
					t.Errorf("the clean-up took %v", end.Timings.LLM)
				}
				c.llm.mu.Lock()
				reqs := c.llm.reqs
				c.llm.mu.Unlock()
				for _, req := range reqs {
					if req.FirstTokenTimeout == 0 || req.StallTimeout != 500*ms || req.Timeout < req.FirstTokenTimeout {
						t.Errorf("deadlines %v, %v, %v", req.FirstTokenTimeout, req.StallTimeout, req.Timeout)
					}
				}
			})
		})
	}
}

// TestWriteDeadlines: Translate (and Rewrite, the same call) has the same
// progress deadlines: a slow but steady answer passes, a late first
// token fails the session with the reason.
func TestWriteDeadlines(t *testing.T) {
	ms := time.Millisecond
	steady := strings.Repeat("我们下周三开会。", 4)
	for _, c := range []struct {
		name string
		llm  *pacedLLM
		want string // the result, or the error's start
	}{
		{"slow but steady", &pacedLLM{scripts: []script{{text: steady, first: 300 * ms, pause: 120 * ms}}}, steady},
		{"the first token is late", &pacedLLM{scripts: []script{{text: "x", first: -1}}}, "no first token within 1.1s"},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, &fakeFile{text: "x"}, &llm.Client{Backend: c.llm}, func(cfg *Config, _ *settings.Settings) {
					cfg.Select = &fakeSelector{text: "Let's meet on Wednesday."}
					cfg.LLMStall, cfg.WriteTimeout = 200*ms, 5*time.Second
				})
				h.m.Start(StartRequest{Kind: store.KindTranslate, Target: slack})
				end := h.rec.wait(t)
				got := end.Result
				if end.Problem != nil {
					got = end.Problem.Err.Error()
				}
				if !strings.HasPrefix(got, c.want) {
					t.Errorf("got %q, want %q", got, c.want)
				}
			})
		})
	}
}

// inBubble runs f on synctest's fake clock when fake is set, else on the
// real one. "past the cap" stays real: its cap is both the session's
// context deadline and llm.Client's attempt timeout, which fire at the
// same instant of a fake clock in either order, and which one wins picks
// the error's words (on a real clock the session's, made first, wins).
func inBubble(t *testing.T, fake bool, f func(*testing.T)) {
	if fake {
		synctest.Test(t, f)
	} else {
		f(t)
	}
}

// TestThinkingDeadlines: a model that thinks (Model.Thinks) gets
// ThinkFactor times the deadlines: a clean-up whose first token comes
// after the usual first-token deadline is cleaned up, not left as
// recognised.
func TestThinkingDeadlines(t *testing.T) {
	ms := time.Millisecond
	inBubble(t, true, func(t *testing.T) {
		paced := &pacedLLM{scripts: []script{{text: "我们下周三开会。", first: 1800 * ms, pause: 10 * ms}}}
		h := newHarness(t, &fakeFile{text: "我们下周三开会"}, &llm.Client{Backend: paced}, func(cfg *Config, _ *settings.Settings) {
			resolve := cfg.Resolve
			cfg.Resolve = func(ctx context.Context, needs ModelNeeds, s settings.Settings) (Services, error) {
				svc, err := resolve(ctx, needs, s)
				svc.LLMInfo.Thinks = true
				return svc, err
			}
		})
		h.speak(h.start(), 5)
		end := h.rec.wait(t)
		if end.Result != "我们下周三开会。" || end.Problem != nil {
			t.Errorf("result %q, problem %+v", end.Result, end.Problem)
		}
		paced.mu.Lock()
		defer paced.mu.Unlock()
		if len(paced.reqs) == 0 || paced.reqs[0].FirstTokenTimeout < ThinkFactor*time.Second || paced.reqs[0].StallTimeout != 500*ms {
			t.Errorf("deadlines %+v", paced.reqs)
		}
	})
}
