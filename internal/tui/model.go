package tui

import (
	"context"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/yuriy-kovalchuk/ykode/internal/agent"
	"github.com/yuriy-kovalchuk/ykode/internal/config"
	"github.com/yuriy-kovalchuk/ykode/internal/theme"
)

// defaultSize is what the screen assumes until the terminal reports its own.
const (
	defaultWidth  = 80
	defaultHeight = 24
)

type model struct {
	ctx       context.Context
	hub       *Hub // what a run reports to, including that it finished
	agent     *agent.Agent
	root      string    // the project the footer names
	branch    string    // what HEAD points at there, read again with each prompt
	head      headWatch // where that project's HEAD file is, and how it looked when last seen
	input     textarea.Model
	view      window
	log       transcript
	decode    float64 // tokens per second of the last answer
	prefill   float64 // tokens per second the last prompt was read at
	estimated bool    // the speeds above were measured here while the reply streamed, not reported by the server
	read      int     // how much of the prompt the server has read, while a long one is read
	readTotal int     // what it has to read; 0 when it is not reading or never said
	started   time.Time
	took      time.Duration // how long the last prompt took
	spin      spinner.Model
	width     int
	height    int
	running   bool
	cancel    context.CancelFunc
	pending   []*question // questions waiting for an answer, oldest first
	err       string
	// suggest is what the line could become, and suggestFor the line that list came from
	suggest    []agent.CommandSpec
	suggestFor string
	cfg        config.Config // what this run reads, which /settings shows and changes
	history    []string
	pastes     pastes // long pastes, held out of the box and put back when the ask is sent
	histIdx    int
	unsent     string // what is in the box while the earlier prompts are being read
	planFolded bool   // ctrl+o folds the plan to its heading
	compacting bool   // /compact is writing its summary: running, but with no reply to stop
	showKeys   bool   // ? lists the keys above the prompt
	unseen     bool   // output arrived below while the reader was scrolled up
	bottom     string // what sits under the session this message; "" until someone asks for it

	// what streams draws at frame pace: undrawn waits, drawn says when, frameDue says a frame is due
	undrawn  bool
	drawn    time.Time
	frameDue bool

	probe     probeFunc                             // how the modal asks a server for its models; tests put a fake here
	clipboard func(context.Context) ([]byte, error) // the picture on the clipboard, as png; a test hands in its own
	copyText  func(context.Context, string) error   // hands a copy to the system's clipboard; a test hands in its own
	screen    *settingsScreen                       // the list of every setting /settings opens over the session; nil when closed
	picker    overlay                               // the conversations /sessions opens over the session, to continue one; nil when closed
	modal     *setupModel                           // the server and model screen /settings opens over the session; nil when closed

	jobsGen   int  // counts the openings of /jobs, so an earlier one's timer stops
	quitGen   int  // counts the ctrl+c presses that asked to quit, so an old one's timer changes nothing
	quitAsked bool // ctrl+c was pressed once at an idle prompt: a second one leaves

	altScreen bool // the frame takes the whole terminal; a test's fake terminal draws inline

	theme   string        // the theme setting: auto, or a palette's name
	dark    bool          // the terminal's background as it reported it; dark until it says
	painted theme.Palette // the palette drawing now, whose background and text colour the terminal takes

	boxLook  boxLook // what the box showed when it was last drawn
	boxDrawn string  // that drawing, reused while the look is the same
	boxFade  boxFade // the shades of its edge
	boxSize  boxSize // how much the prompt in it carries

	sel      selection // what the pointer marked in the session
	flash    string    // a passing word in the footer, such as what a copy did; "" when none
	flashBad bool      // that word is a failure, drawn as one
	flashGen int       // which flash is showing, so an older one's timer does not clear a newer one
}

func newModel(ctx context.Context, a *agent.Agent, hub *Hub, cfg config.Config) *model {
	input := textarea.New()
	input.Placeholder = ""
	input.Prompt = ""
	input.ShowLineNumbers = false
	// the box sizes itself to its wrapped rows, so its count and its drawing can never disagree
	input.DynamicHeight, input.MinHeight, input.MaxHeight = true, 1, maxInputLines
	input.MaxContentHeight = maxInputRows // without it MaxHeight would also cap the lines that can be typed
	input.SetHeight(1)
	input.Focus() // an unfocused box swallows every keystroke, so nothing can be typed
	// enter sends, so a newline must be asked for: shift+enter where the terminal says so, ctrl+j in every one
	input.KeyMap.InsertNewline.SetKeys("shift+enter", "ctrl+j", "alt+enter")

	spin := spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(styleWorking))

	// a terminal that will not say its size still gets a screen
	m := &model{
		spin:      spin,
		ctx:       ctx,
		hub:       hub,
		agent:     a,
		cfg:       cfg,
		root:      a.Root(),
		branch:    a.Branch(), // the branch the prompt was built on; the next ask refreshes it
		head:      watchHead(a.Root()),
		input:     input,
		probe:     probeServer,
		clipboard: clipboardPicture,
		copyText:  clipboardText,
		view:      window{height: defaultHeight},
		width:     defaultWidth,
		height:    defaultHeight,
	}
	m.theme, m.dark = cfg.Theme, true
	m.setPalette()        // before anything is drawn, so even the first rows carry the chosen colours
	m.log.root = a.Root() // a call names its file from where the project starts
	for _, note := range cfg.Notices {
		m.log.notice(note) // what startup decided for the user is the first thing on the screen
	}
	m.history = append(m.history, resume(&m.log, cfg.Session, a.Conversation())...)
	m.histIdx = len(m.history)
	if len(m.history) > 0 {
		m.refresh() // a carried-over conversation is on the screen before the first keystroke
	}
	return m
}

// Init asks the terminal for its background, since the palette that reads on it depends on the answer
func (m *model) Init() tea.Cmd { return tea.Batch(m.watchBranch(), tea.RequestBackgroundColor) }

// frameInterval is the least time between draws: thirty frames a second reads as typing
const frameInterval = time.Second / 30

// frameMsg is a frame that was put off arriving.
type frameMsg struct{}

// paint draws what streamed since the last frame or waits; the first piece of a reply is now
func (m *model) paint() tea.Cmd {
	if !m.undrawn {
		return nil
	}
	wait := frameInterval - time.Since(m.drawn)
	if wait <= 0 {
		m.refresh()
		return nil
	}
	if m.frameDue {
		return nil
	}
	m.frameDue = true
	return tea.Tick(wait, func(time.Time) tea.Msg { return frameMsg{} })
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.bottom = "" // the screen under the session is rebuilt for this message, whoever asks first
	if pointer, isMouse := msg.(tea.MouseMsg); isMouse {
		// a pointer report answers before overlays: it scrolls or marks the transcript, never types into a box
		return m, m.pointer(pointer)
	}
	if _, woken := msg.(wakeMsg); woken {
		// what the run reported since the last look, each message handled as if it had come alone
		var cmds []tea.Cmd
		for _, queued := range m.hub.take() {
			_, cmd := m.Update(queued)
			cmds = append(cmds, cmd)
		}
		return m, tea.Batch(cmds...)
	}
	if press, ok := msg.(tea.KeyPressMsg); ok && press.String() == "ctrl+z" {
		// before any overlay: the terminal goes back to the shell as it would from any program, and fg returns
		return m, tea.Suspend
	}
	if _, resumed := msg.(tea.ResumeMsg); resumed {
		m.refresh() // the shell drew over the screen meanwhile
		return m, nil
	}
	if m.modal != nil {
		if cmd, taken := m.modalMsg(msg); taken {
			return m, cmd
		}
	} else if m.screen != nil {
		if cmd, taken := m.screenMsg(msg); taken {
			return m, cmd
		}
	} else if m.picker != nil {
		if cmd, taken := m.pickerMsg(msg); taken {
			return m, cmd
		}
	}
	if m.overlaid() && isPaste(msg) {
		return m, nil // a paste an overlay did not take would land in the box hidden under it
	}
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.useBackground(msg.IsDark())
		return m, nil
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.sel = selection{}                                                 // the rows are laid out again, so the cells marked are no longer the ones meant
		m.input.SetWidth(m.width - lipgloss.Width(promptMark) - boxEdges*2) // inside the card's sides
		m.refresh()
		return m, nil
	case eventMsg:
		m.handle(msg.ev)
		return m, m.paint()
	case frameMsg:
		m.frameDue = false
		if m.undrawn {
			m.refresh()
		}
		return m, nil
	case branchTickMsg:
		m.checkBranch()
		return m, m.watchBranch()
	case askMsg:
		// the model asked in words; the box under the bar is where they come back
		m.pending = append(m.pending, &question{text: msg.ev.Text, options: msg.ev.Options, words: msg.reply})
		m.refresh()
		return m, nil
	case sessionsFoundMsg:
		cmd := m.sessionsFound(msg)
		m.refresh()
		return m, cmd
	case peekMsg:
		if s, open := m.picker.(*sessionsScreen); open && s.shown() == msg.id {
			return m, s.readFile(msg.id)
		}
		return m, nil
	case peekedMsg:
		if s, open := m.picker.(*sessionsScreen); open {
			s.peeked(msg)
		}
		return m, nil
	case jobsTickMsg:
		return m, m.jobsTick(msg)
	case modelsFoundMsg:
		// the server answered the list a bare /model opened: the box fills in where it stands
		if s, ok := m.picker.(*modelScreen); ok {
			s.found(msg.models, msg.err)
			m.refresh()
		}
		return m, nil
	case spinner.TickMsg:
		if !m.running {
			return m, nil // the spinner stops with the run, and so does the timer it redraws
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case compactDoneMsg:
		m.running, m.compacting = false, false
		m.took = time.Since(m.started)
		m.cancel = nil
		m.log.notice(strings.TrimSuffix(agent.CompactReport(msg.freed), "\n"))
		cmd := m.startWaiting() // typed while the fold ran, so it goes now, as after a turn
		m.refresh()
		return m, cmd
	case runDoneMsg:
		m.running = false
		m.took = time.Since(m.started)
		m.log.done(time.Now(), m.took)
		m.cancel = nil
		if msg.err != nil {
			m.err = msg.err.Error()
		}
		cmd := m.startWaiting()
		m.refresh()
		return m, cmd
	case driftMsg:
		return m, m.drift()
	case copiedMsg:
		said, ok := copiedSaid(msg)
		return m, m.say(said, !ok)
	case flashDoneMsg:
		if msg.gen == m.flashGen {
			m.flash = ""
		}
		return m, nil
	case quitLapsedMsg:
		if msg.gen == m.quitGen {
			m.quitAsked = false
		}
		return m, nil
	case pastedMsg:
		return m, m.pasted(msg)
	case tea.PasteMsg:
		return m.handleKey(msg)
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

// overlaid says a screen is drawn over the session, so the typing box under it is out of sight
func (m *model) overlaid() bool { return m.modal != nil || m.screen != nil || m.picker != nil }

// useBackground keeps the shade the terminal reported, which only auto draws by
func (m *model) useBackground(dark bool) {
	m.dark = dark
	if _, named := theme.Named(m.theme); !named {
		m.applyTheme()
	}
}

// useTheme draws with the theme a setting names, from the next frame on.
func (m *model) useTheme(name string) {
	m.theme = name
	m.applyTheme()
}

// applyTheme switches to the chosen palette and draws the session again in it.
func (m *model) applyTheme() {
	m.setPalette()
	m.refresh() // rows already built carry the old palette's colours, so every one is built again
}

// setPalette makes the chosen theme the palette; auto, or a name no longer known, follows the background
func (m *model) setPalette() {
	p := paletteFor(m.theme, m.dark)
	m.painted = p
	usePalette(p)
	m.input.SetStyles(boxStyles(p))
	m.spin.Style = styleWorking
}
