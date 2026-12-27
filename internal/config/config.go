// Package config resolves ykode's settings: built-in defaults, then settings.yaml, then env, then flags.
package config

import (
	"flag"
	"fmt"
	"path/filepath"

	"github.com/yuriy-kovalchuk/ykode/internal/llm"
	"github.com/yuriy-kovalchuk/ykode/internal/theme"
	"time"
)

// Defaults used when no setting, env var or flag says otherwise.
const (
	defaultBaseURL       = "http://127.0.0.1:8080/v1"
	defaultReadLines     = 2000
	defaultExecTimeout   = 60 * time.Second
	defaultStreamIdle    = 2 * time.Minute // silence before a stream counts as dead; a cold prompt may need more
	defaultLogKeep       = 24 * time.Hour
	defaultSessionKeep   = 30 * 24 * time.Hour // a saved conversation lives this long
	defaultSafety        = 4096                // room left free for one reply when no cap was asked for
	defaultThinkingLevel = llm.DefaultThinkingLevel
)

// Config is the fully resolved set of settings.
type Config struct {
	BaseURL         string   // OpenAI-compatible base, no trailing slash
	APIKey          Secret   // user auth.json credential, then $LOCAL_LLM_API_KEY; never in project settings
	Args            []string // what Load was given, so the settings screen can read the file again
	Notices         []string // what startup found worth saying, which the full screen shows first
	EndpointSet     bool     // base_url came from a settings file, $LOCAL_LLM_URL or --base-url, not the built-in default
	Model           string   // empty means "whatever the server lists first"
	Root            string   // absolute project root
	MaxTurns        int
	MaxTokens       int    // tokens per model response; 0 asks for no cap and leaves it to the window
	CtxSize         int    // server context window; 0 = read it from the server
	SafetyMargin    int    // tokens kept free for the reply
	ThinkingLevel   string // off, minimal, low, medium, high, xhigh, max: how deeply, sent as reasoning_effort
	ThinkingBudget  int    // tokens the thinking phase may take; 0 leaves it what the reply can spare
	Theme           string // the palette the screen draws with; auto follows the terminal's background
	SaveServerCache bool   // llama.cpp keeps a conversation's cache on its disk between runs, for --continue
	ReadLines       int    // read_file window when the model does not ask for one
	ExecTimeout     time.Duration
	StreamIdle      time.Duration // how long a stream may stay silent
	CommandLogDir   string        // where a cut command's full output is saved
	Session         string        // this run's id, shared by the results and the conversations
	KeepCommandLogs time.Duration
	KeepSessions    time.Duration              // how long a saved conversation survives, and its saved results
	Prompt          string                     // one task to answer and exit; -p - reads it from stdin
	InputFile       string                     // read that task from a file instead of -p TASK
	JSON            bool                       // write one structured result for a noninteractive task
	TUI             bool                       // full-screen session instead of one task on stdout
	DisabledTools   []string                   // tools the model is not offered, decided when a session starts
	PassEnv         []string                   // variables commands get beside PATH, HOME, TERM and LANG
	Continue        string                     // resume a saved conversation: "last" or its id
	SessionDir      string                     // where conversations are saved
	ProjectSettings string                     // <root>/.ykode/settings.yaml, when the project ships one
	flagsGiven      map[string]bool            // which flags the command line actually typed
	HeldKeys        []string                   // what that file sets that only applies to a trusted project
	HeldValues      []string                   // the same keys with what they ask for, for the trust prompt
	ProjectHash     string                     // sha256 of the project file as read, so trust covers what was shown
	SessionFile     string                     // the conversation this run reads and writes
	Version         bool                       // print the version and exit
	modelSampling   map[string][2]llm.Sampling // per model: with thinking, without
}

// Load parses args (os.Args[1:]). flag.ErrHelp is returned for -h.
func Load(args []string) (Config, error) { return load(args, true) }

// load leaves --continue unresolved when resume is false: a running session already is its conversation
func load(args []string, resume bool) (Config, error) {
	var f flagValues
	fs := flag.NewFlagSet("ykode", flag.ContinueOnError)
	fs.Usage = func() {
		// a help text that cannot be written has nowhere to go and no result to change
		_, _ = fmt.Fprintln(fs.Output(), "usage: ykode [--base-url URL] [--model ID] [--root DIR] [--max-turns N] [--max-tokens N] [--ctx N] [--thinking LEVEL] [--thinking-budget N] [--no-think] [-p TASK] [--input FILE] [--json] [--continue ID] [--version]\n       ykode sessions search|branch|export ...")
		fs.PrintDefaults()
	}
	fs.StringVar(&f.BaseURL, "base-url", "", "base URL of an OpenAI-compatible server ($LOCAL_LLM_URL, default "+defaultBaseURL+")")
	fs.StringVar(&f.Model, "model", "", "model id; default is the first from /models ($LOCAL_LLM_MODEL)")
	fs.StringVar(&f.Root, "root", ".", "project root; every file tool is confined to it")
	fs.IntVar(&f.MaxTurns, "max-turns", 0, "max model round-trips per user request; 0, the default, is no limit")
	fs.IntVar(&f.MaxTokens, "max-tokens", 0, "tokens per model response; 0 leaves the reply the room the window has left (default)")
	fs.IntVar(&f.CtxSize, "ctx", 0, "server context window in tokens; 0 reads it from the server")
	fs.StringVar(&f.ThinkingLevel, "thinking", "", "how deeply the model thinks: off, minimal, low, medium, high, xhigh, max (default high)")
	fs.IntVar(&f.ThinkingCap, "thinking-budget", 0, "tokens the thinking phase may take; 0 leaves it what the reply can spare (default)")
	fs.BoolVar(&f.NoThink, "no-think", false, "shorthand for --thinking off")
	fs.StringVar(&f.Prompt, "p", "", "answer one task and exit instead of opening a session; use - for stdin")
	fs.StringVar(&f.InputFile, "input", "", "read one task from a file instead of -p TASK")
	fs.BoolVar(&f.JSON, "json", false, "write one structured JSON result for a noninteractive task")
	fs.StringVar(&f.Continue, "continue", "", "resume a saved conversation: last, or its id (enough of the id to be unique works); /sessions lists them")
	fs.BoolVar(&f.Version, "version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	cfg := defaults()
	cfg.Args = args
	root, err := filepath.Abs(f.Root)
	if err != nil {
		return Config{}, fmt.Errorf("--root %q: %w", f.Root, err)
	}
	cfg.Root = root
	if err := cfg.readSettings(); err != nil {
		return Config{}, err
	}
	cfg.flagsGiven = given(fs)
	cfg.applyEnv()
	cfg.applyFlags(f, cfg.flagsGiven)

	if err := cfg.normalize(resume); err != nil {
		return Config{}, err
	}
	if err := cfg.applyAuth(); err != nil { // last, as a saved key belongs to the server these settings chose
		return Config{}, err
	}
	return cfg, nil
}

func defaults() Config {
	return Config{
		BaseURL:         defaultBaseURL,
		MaxTurns:        0, // no limit: the ask runs until the model answers
		MaxTokens:       0, // no cap: the context window decides
		SafetyMargin:    defaultSafety,
		ThinkingLevel:   defaultThinkingLevel,
		ThinkingBudget:  0, // no cap of its own: the level decides the depth
		Theme:           theme.Auto,
		ReadLines:       defaultReadLines,
		ExecTimeout:     defaultExecTimeout,
		StreamIdle:      defaultStreamIdle,
		KeepCommandLogs: defaultLogKeep,
		KeepSessions:    defaultSessionKeep,
		TUI:             true, // -p answers one task on stdout instead
		modelSampling:   map[string][2]llm.Sampling{},
	}
}

// Reload reads the settings again, keeping what belongs to this run rather than to the file
func (c Config) Reload() (Config, error) {
	fresh, err := load(c.Args, false)
	if err != nil {
		return c, err
	}
	fresh.Session, fresh.SessionFile, fresh.Continue, fresh.Notices = c.Session, c.SessionFile, c.Continue, c.Notices
	return fresh, nil
}
