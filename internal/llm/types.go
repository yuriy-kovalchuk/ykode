package llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Message is one chat entry; reasoning goes back to the server, since Qwen templates re-read their thinking
type Message struct {
	Role        string       `json:"role"`
	Content     string       `json:"content"`
	ToolCalls   []ToolCall   `json:"tool_calls,omitempty"`
	ToolCallID  string       `json:"tool_call_id,omitempty"` // set on role:"tool" replies
	Name        string       `json:"name,omitempty"`         // tool name, echoed for role:"tool"
	CallID      string       `json:"call_id,omitempty"`      // ykode's own id for this result: r1, r2, ...
	Reasoning   string       `json:"reasoning_content,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"` // non-text parts, sent beside the text
}

// ModalityImage is the only non-text input this client writes; the server's list decides what is sent
const ModalityImage = "image"

// Attachment is a non-text part: base64 without the data URL, so the session file keeps one field
type Attachment struct {
	Modality string `json:"modality"` // ModalityImage, or whatever else the server said it takes
	MIME     string `json:"mime"`     // what the server is told the bytes are, e.g. "image/png"
	Data     string `json:"data"`
}

// ToolCall is a function call the model asked for.
type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

type FunctionCall struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// ArgsJSON normalises arguments to object bytes: the wire format nests a string, some servers send an object.
func (f FunctionCall) ArgsJSON() (json.RawMessage, error) {
	raw := bytes.TrimSpace(f.Arguments)
	if len(raw) == 0 {
		return json.RawMessage("{}"), nil
	}
	if raw[0] == '"' { // wrapped in a string: unwrap once
		var nested string
		if err := json.Unmarshal(raw, &nested); err != nil {
			return nil, fmt.Errorf("arguments string: %w", err)
		}
		raw = bytes.TrimSpace([]byte(nested))
		if len(raw) == 0 {
			return json.RawMessage("{}"), nil
		}
	}
	if !json.Valid(raw) {
		return nil, fmt.Errorf("arguments are not valid JSON: %s", preview(string(raw)))
	}
	return raw, nil
}

// ChatRequest is the POST /chat/completions body. It is always streamed.
type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	// Modalities is what this model takes as input; it is never sent, it only decides which attachments go
	Modalities         []string       `json:"-"`
	Tools              []ToolSpec     `json:"tools,omitempty"`
	ToolChoice         string         `json:"tool_choice,omitempty"`
	MaxTokens          int            `json:"max_tokens,omitempty"`
	ReasoningEffort    string         `json:"reasoning_effort,omitempty"`        // how deeply to think: the level's word
	ThinkingBudget     int            `json:"thinking_budget_tokens,omitempty"`  // radiance's cap on the thinking phase, inside MaxTokens
	ReasoningBudget    int            `json:"reasoning_budget_tokens,omitempty"` // the same cap as strata and llama.cpp spell it
	ChatTemplateKwargs map[string]any `json:"chat_template_kwargs,omitempty"`
	TimingsPerToken    bool           `json:"timings_per_token,omitempty"` // llama.cpp: speeds in every chunk, not only the last
	ReturnProgress     bool           `json:"return_progress,omitempty"`   // llama.cpp: how far it has read a long prompt, while it reads
	Stream             bool           `json:"stream"`
	StreamOptions      *StreamOptions `json:"stream_options,omitempty"`
	Sampling
}

// CapThinking sets the thinking cap under both names engines read it by; 0 sends neither
func (r *ChatRequest) CapThinking(tokens int) { r.ThinkingBudget, r.ReasoningBudget = tokens, tokens }

// StreamOptions asks for the request count in the last chunk: without it the screen has no prompt size
type StreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

// Sampling is what a model card recommends; a nil field leaves the server's default.
type Sampling struct {
	Temperature     *float64 `json:"temperature,omitempty" yaml:"temperature,omitempty"`
	TopP            *float64 `json:"top_p,omitempty" yaml:"top_p,omitempty"`
	TopK            *int     `json:"top_k,omitempty" yaml:"top_k,omitempty"`
	MinP            *float64 `json:"min_p,omitempty" yaml:"min_p,omitempty"`
	PresencePenalty *float64 `json:"presence_penalty,omitempty" yaml:"presence_penalty,omitempty"`
}

// ModelCard is one model's sampling, so a model switch picks up the new model's numbers
type ModelCard struct {
	Thinking Sampling
	NoThink  Sampling
}

// ToolSpec advertises one tool to the model.
type ToolSpec struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

// Delta is one streamed piece, thinking and answer kept apart so they can render differently.
type Delta struct {
	Reasoning string
	Content   string
	Call      *CallDelta // a piece of a tool call, so a screen can show a long one being written
	Timings   *Timings   // the server's speeds so far, on servers that send them while streaming
	Progress  *PromptProgress
}

// PromptProgress is llama.cpp's count of a prompt being read: of Total, Cache came from its cache
type PromptProgress struct {
	Total     int `json:"total"`
	Cache     int `json:"cache"`
	Processed int `json:"processed"` // the cached share included, so Processed == Total is all read
}

// CallDelta is one fragment of a tool call's arguments; Name is known from the first fragment on.
type CallDelta struct {
	Index int
	Name  string
	Args  string
}

// Timings is llama.cpp's per-turn accounting in the last chunk; other servers leave it zero.
type Timings struct {
	CacheN             int     `json:"cache_n"`
	PromptN            int     `json:"prompt_n"`
	PredictedN         int     `json:"predicted_n"`
	PromptMS           float64 `json:"prompt_ms"`
	PredictedMS        float64 `json:"predicted_ms"`
	PromptPerSecond    float64 `json:"prompt_per_second"`
	PredictedPerSecond float64 `json:"predicted_per_second"`
	DraftN             int     `json:"draft_n"`          // tokens a draft model proposed
	DraftNAccepted     int     `json:"draft_n_accepted"` // of those, what the big model kept
}

// PromptTokens is the full prompt size, including whatever the server cached.
func (t Timings) PromptTokens() int { return t.CacheN + t.PromptN }

// Turn is a complete model reply, reassembled from the stream.
type Turn struct {
	Message      Message
	FinishReason string // "stop", "tool_calls" or "length"
	Timings      Timings
	Unfinished   bool // the stream ended with no [DONE] and no finish reason: the reply may be cut short
}

// ModelInfo is one entry from GET /models.
type ModelInfo struct {
	ID      string
	CtxSize int  // 0 when the server does not report it
	Vision  bool // it takes images as input, so an image part of a message means something to it
}

// serverProps is the part of llama.cpp's GET /props a session is shaped by.
type serverProps struct {
	Defaults struct {
		CtxSize int `json:"n_ctx"` // one slot's window, which is what a request gets
	} `json:"default_generation_settings"`
	Modalities struct {
		Vision bool `json:"vision"`
	} `json:"modalities"`
	Slots int `json:"total_slots"`
}

// fill takes the window and the eyes from /props: a slot's window is never more than the model's
func (p serverProps) fill(m ModelInfo) ModelInfo {
	if n := p.Defaults.CtxSize; n > 0 && (m.CtxSize == 0 || n < m.CtxSize) {
		m.CtxSize = n
	}
	m.Vision = m.Vision || p.Modalities.Vision
	return m
}

// modelsResponse is the GET /models body.
type modelsResponse struct {
	Data []struct {
		ID string `json:"id"`
		// the model's own limit, as OpenRouter and Strata (context_length), Baseten and vLLM name it
		ContextLength    int `json:"context_length"`
		MaxContextLength int `json:"max_context_length"`
		MaxModelLen      int `json:"max_model_len"`
		MaxInputTokens   int `json:"max_input_tokens"` // the loaded model's input window
		Meta             struct {
			CtxSize       int      `json:"n_ctx"`
			InputModality []string `json:"input_modalities"` // some servers put the modalities here
		} `json:"meta"`
		Architecture struct {
			InputModality []string `json:"input_modalities"` // others, Strata among them, follow the OpenRouter shape
		} `json:"architecture"`
		Capabilities *struct {
			Image bool `json:"image"` // radiance's own list; a parked model answers null
		} `json:"capabilities"`
		Status struct {
			Args []string `json:"args"` // llama.cpp: the server's own command line
		} `json:"status"`
	} `json:"data"`
}

// flagValue reads a count from a llama.cpp argument list, under any of its names, spaced or with =
func flagValue(args []string, names ...string) (int, bool) {
	for i, a := range args {
		for _, name := range names {
			value := ""
			switch {
			case a == name && i+1 < len(args):
				value = args[i+1]
			case strings.HasPrefix(a, name+"="):
				value = strings.TrimPrefix(a, name+"=")
			default:
				continue
			}
			if n, err := strconv.Atoi(value); err == nil && n > 0 {
				return n, true
			}
		}
	}
	return 0, false
}

// hasFlag says a llama.cpp server was started with this switch.
func hasFlag(args []string, name string) bool { return slices.Contains(args, name) }

// takesImages says this list of input modalities includes images.
func takesImages(modes []string) bool { return slices.Contains(modes, ModalityImage) }

// chatChunk is one SSE data payload.
type chatChunk struct {
	Choices []struct {
		Delta struct {
			Role             string             `json:"role"`
			Content          string             `json:"content"`
			ReasoningContent string             `json:"reasoning_content"`
			Reasoning        looseText          `json:"reasoning"` // the same thinking under the name other servers use
			ToolCalls        []toolCallFragment `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Timings  *Timings        `json:"timings"`
	Progress *PromptProgress `json:"prompt_progress"`
	Usage    *usage          `json:"usage"`
	Error    *apiError       `json:"error"`
}

// looseText is a string field another server may fill with something else, which then reads as empty
type looseText string

func (t *looseText) UnmarshalJSON(raw []byte) error {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		*t = looseText(text)
	}
	return nil
}

// usage is the OpenAI-style count of a request, sent in the last chunk of a stream.
type usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	Details          struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

// toolCallFragment is a piece of a call: only the first carries id and name, keyed by index.
type toolCallFragment struct {
	Index    *int   `json:"index"` // nil from a server that leaves it out
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type apiError struct {
	Message string `json:"message"`
	Code    any    `json:"code"`
}

func (e apiError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("code %v", e.Code)
}

// UnmarshalJSON takes an error as an object or a bare string, since servers are not consistent about it
func (e *apiError) UnmarshalJSON(raw []byte) error {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		e.Message = text
		return nil
	}
	type asObject apiError // a different type: unmarshalling into apiError here would recurse
	return json.Unmarshal(raw, (*asObject)(e))
}

// preview keeps a diagnostic short and on one line.
func preview(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 120 {
		return cutBytes(s, 120) + "..."
	}
	return s
}

// cutBytes keeps at most n bytes of s, ending on a whole character so the quote stays valid UTF-8
func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// wireMessage is one message as the chat API takes it: a string, or parts once an attachment is in it
type wireMessage struct {
	Role       string     `json:"role"`
	Content    any        `json:"content"`
	ToolCalls  []wireCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
	Reasoning  string     `json:"reasoning_content,omitempty"`
}

// wireCall carries its arguments as a string, the one shape every server of this API takes
type wireCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

func wireCalls(calls []ToolCall) []wireCall {
	out := make([]wireCall, len(calls))
	for i, c := range calls {
		out[i].ID, out[i].Type = c.ID, c.Type
		out[i].Function.Name, out[i].Function.Arguments = c.Function.Name, wireArguments(c.Function)
	}
	return out
}

// wireArguments spells arguments one way, so a call read back from a session file sends the same bytes
func wireArguments(f FunctionCall) string {
	raw, err := f.ArgsJSON()
	if err != nil {
		return string(f.Arguments)
	}
	var tight bytes.Buffer
	if json.Compact(&tight, raw) != nil {
		return string(raw)
	}
	return unescapeHTML(tight.String())
}

// htmlEscapes are the characters Go's encoder spells as escapes when a session is saved
var htmlEscapes = map[string]string{`\u003c`: "<", `\u003e`: ">", `\u0026`: "&", `\u2028`: "\u2028", `\u2029`: "\u2029"}

// unescapeHTML undoes those spellings in JSON text, stepping over an escaped backslash before one
func unescapeHTML(s string) string {
	if !strings.Contains(s, `\u`) {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			out.WriteByte(s[i])
			continue
		}
		if i+6 <= len(s) {
			if plain, ok := htmlEscapes[strings.ToLower(s[i:i+6])]; ok {
				out.WriteString(plain)
				i += 5
				continue
			}
		}
		out.WriteString(s[i : i+2])
		i++
	}
	return out.String()
}

type wirePart struct {
	Type     string   `json:"type"`
	Text     string   `json:"text,omitempty"`
	ImageURL *wireURL `json:"image_url,omitempty"`
}

type wireURL struct {
	URL string `json:"url"`
}

const (
	partText  = "text"
	partImage = "image_url"

	// imagesNote heads the message carrying a tool run's pictures: no room for one inside a tool reply
	imagesNote = "Images from the tool results above:"
)

// MarshalJSON writes the conversation as the chat API takes it, dropping ykode's own result ids
func (r ChatRequest) MarshalJSON() ([]byte, error) {
	type request ChatRequest // a different type: marshalling a ChatRequest here would recurse
	return json.Marshal(struct {
		request
		Messages []wireMessage `json:"messages"` // shallower than the embedded one, so it is what goes out
	}{request: request(r), Messages: offTheWire(r)})
}

// offTheWire is the conversation as the server should see it: text as said, attachments it can take
func offTheWire(req ChatRequest) []wireMessage {
	var out []wireMessage
	for i := 0; i < len(req.Messages); i++ {
		m := req.Messages[i]
		if m.Role != "tool" {
			out = append(out, wireOf(m, partsOf(m, req.Modalities)))
			continue
		}
		// tool replies stay one run's answers, so what they read follows the run once, not inside each reply
		end, read := i, []wirePart{}
		for end < len(req.Messages) && req.Messages[end].Role == "tool" {
			read = append(read, attachmentsOf(req.Messages[end].Attachments, req.Modalities)...)
			end++
		}
		for j := i; j < end; j++ {
			out = append(out, wireOf(req.Messages[j], req.Messages[j].Content))
		}
		if len(read) > 0 {
			out = append(out, wireMessage{Role: "user", Content: append([]wirePart{{Type: partText, Text: imagesNote}}, read...)})
		}
		i = end - 1
	}
	return out
}

// wireOf is one message with its content already decided and ykode's own result id left out.
func wireOf(m Message, content any) wireMessage {
	return wireMessage{Role: m.Role, Content: content, ToolCalls: wireCalls(m.ToolCalls),
		ToolCallID: m.ToolCallID, Name: m.Name, Reasoning: m.Reasoning}
}

// partsOf is plain text whenever nothing but text goes with it, and the parts list only with an attachment
func partsOf(m Message, modes []string) any {
	read := attachmentsOf(m.Attachments, modes)
	if len(read) == 0 {
		return m.Content
	}
	if m.Content != "" {
		read = append([]wirePart{{Type: partText, Text: m.Content}}, read...)
	}
	return read
}

// attachmentsOf is what this request's model can take; what cannot travel is left out, not deleted
func attachmentsOf(atts []Attachment, modes []string) []wirePart {
	var out []wirePart
	for _, a := range atts {
		if a.Modality != ModalityImage || !slices.Contains(modes, a.Modality) {
			continue
		}
		out = append(out, wirePart{Type: partImage, ImageURL: &wireURL{URL: "data:" + a.MIME + ";base64," + a.Data}})
	}
	return out
}
