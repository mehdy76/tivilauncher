package assistant

import (
	"context"
	"encoding/json"
	"errors"
)

// Tool is something that a model may ask for.
type Tool struct {
	Name        string
	Description string
	Parameters  map[string]any // a JSON schema
	Advice      string         // when to call it, of a module
}

// Toolbox carries out what a model asks for. Its methods are called one at a time.
type Toolbox interface {
	Tools() []Tool
	// Context is what the model should know to understand the question. It may be
	// empty.
	Context() string
	Call(ctx context.Context, name string, arguments json.RawMessage) Result
	// Rescue does something about a question that the model answered without looking
	// for anything. Done is empty when there is nothing to do.
	Rescue(ctx context.Context) Result
	// Found is what the calls found and that nothing was done with.
	Found() []Choice
}

// Result is what a call gives.
type Result struct {
	Text   string // for the model
	Failed bool
	// Done, unless empty, is the answer to the question: the model is not asked
	// for more, which spares the user a wait.
	Done     string
	Choices  []Choice // goes with Done
	Launched string   // the same
}

// Choice is something to watch that the user may choose.
type Choice struct {
	Source string `json:"source"` // one of the Source constants
	ID     string `json:"id"`
	Title  string `json:"title"`
	By     string `json:"by"`      // the channel, the game of a stream, or which episode
	Year   int    `json:"year"`    // 0 when unknown
	Length int    `json:"seconds"` // 0 when unknown or live
	Live   bool   `json:"live"`
	Image  string `json:"image"`

	// Only for the model.
	Series    bool   `json:"-"`
	Published string `json:"-"` // a date
}

const (
	maxRounds   = 5 // of calls for a question
	maxCalls    = 4 // in a round
	maxToolText = 6000
)

// call is one that a model made.
type call struct {
	id        string // empty with Ollama
	name      string
	arguments json.RawMessage
}

// chat is a question being answered by an engine, in one or more requests.
type chat interface {
	// next asks the model to go on, gives its words to the writer, and returns
	// what it wants to call.
	next(ctx context.Context, w *writer) ([]call, error)
	// give tells the model what its calls gave, in the same order.
	give(calls []call, results []Result)
}

// converse goes on until the model answers or a call ends the question.
func converse(ctx context.Context, c chat, tools Toolbox, w *writer) error {
	for range maxRounds {
		calls, err := c.next(ctx, w)
		if err != nil {
			return err
		}
		if tools == nil {
			return nil
		}
		if len(calls) == 0 {
			w.wait()
			if saved := tools.Rescue(ctx); saved.Done != "" && ctx.Err() == nil {
				w.choices, w.truncated = saved.Choices, false
				w.show(saved.Done)
				return nil
			}
			// The user may still want what was found.
			w.choices = tools.Found()
			return nil
		}
		w.restart() // what precedes a call is not the answer
		results := make([]Result, len(calls))
		for i, made := range calls {
			if i >= maxCalls {
				results[i] = Result{Text: "Too many calls at once.", Failed: true}
				continue
			}
			w.wait()
			result := tools.Call(ctx, made.name, made.arguments)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if result.Done != "" {
				w.choices, w.launched = result.Choices, result.Launched
				w.show(result.Done)
				return nil
			}
			result.Text = clip(result.Text, maxToolText)
			results[i] = result
		}
		c.give(calls, results)
		w.wait()
	}
	return &Error{Failed, errors.New("the model keeps calling tools")}
}
