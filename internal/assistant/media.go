package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"tivilauncher/internal/plain"
)

// Where a Choice comes from.
const (
	SourceJellyfin = "jellyfin"
	SourceYouTube  = "youtube"
	SourceTwitch   = "twitch"
)

const (
	searchLimit = 25 * time.Second // for all the sources
	maxPerFind  = 8                // results of a source given to the model
	maxFoundAll = 60               // in a question
	maxChoices  = 6                // what the screen shows at once
	maxTitle    = 120
)

// ErrUnavailable is why a source cannot be searched: the user has not set it up, or
// is signed out.
var ErrUnavailable = errors.New("assistant: this source is not available")

// App is an application that can be opened.
type App struct {
	ID   string
	Name string
}

// Media is what the tools act on.
type Media struct {
	Sources []string // those that can be searched
	Apps    []App
	// Search returns the best results first. With everywhere, YouTube is searched
	// beyond the subscriptions.
	Search func(ctx context.Context, source, text string, everywhere bool) ([]Choice, error)
	// Mine returns a list of the user: one of the List constants.
	Mine func(list string) []Choice
	// Named returns the subscriptions that a question seems to mention, even
	// misspelt: speech recognition does not know their names.
	Named  func(question string) []string
	Play   func(Choice) error
	Open   func(id string) error
	Memory *Memory
	World
}

// The lists of the user.
const (
	ListResume = "resume"
	ListNew    = "new"
	ListLive   = "live"
)

type mediaTools struct {
	Media
	question string
	french   bool
	looked   bool // a search or a list was asked for
	// strangers is set once the model has read what anybody can write.
	strangers bool
	found     []Choice // the model names them by their place, from 1
	seen      []Choice // the last ones, to offer if the model does nothing with them
}

// NewMediaTools returns the tools of one question.
func NewMediaTools(m Media, question, language string) Toolbox {
	if m.Memory == nil {
		m.Memory = &Memory{}
	}
	return &mediaTools{Media: m, question: question, french: language != "en"}
}

// Context implements Toolbox. The results it numbers can be played.
func (m *mediaTools) Context() string {
	request, results, played := m.Memory.recall()
	m.found = results
	var parts []string
	if played.ID != "" {
		parts = append(parts, m.say("Dernière lecture : ", "Last played: ")+describeChoice(played))
	}
	if len(results) > 0 {
		lines := m.say("Résultats de la demande précédente, ", "Results of the previous request, ") + strconv.Quote(oneLine(request)) + m.say(" :", ":")
		for i, c := range results {
			lines += fmt.Sprintf("\n%d. %s", i+1, describeChoice(c))
		}
		parts = append(parts, lines)
	}
	if len(parts) > 0 {
		parts = append(parts, m.say("« Encore », « la suite », « un autre » ou « le deuxième » parlent de cela : lance un de ces numéros, ou cherche le même nom.",
			"\"Again\", \"the next one\", \"another one\" or \"the second one\" are about these: play one of these numbers, or search the same name."))
	}
	if m.Named != nil {
		if names := m.Named(m.question); len(names) > 0 {
			for i, name := range names {
				names[i] = strconv.Quote(oneLine(name))
			}
			parts = append(parts, m.say("La demande parle sans doute de cette chaîne YouTube : ", "The request is probably about this YouTube channel: ")+strings.Join(names, ", "))
		}
	}
	return strings.Join(parts, "\n")
}

func (m *mediaTools) say(french, english string) string {
	if m.french {
		return french
	}
	return english
}

func object(required []string, properties map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}

// Tools implements Toolbox.
func (m *mediaTools) Tools() []Tool {
	var tools []Tool
	number := map[string]any{"type": "integer", "description": "The number of a result"}
	if len(m.Sources) > 0 {
		sources := append([]string{"all"}, m.Sources...)
		tools = append(tools,
			Tool{Name: "search", Description: "Search for something to watch or listen to. jellyfin holds the films and series of the " +
				"user, youtube holds videos and music, twitch holds live streams. Use all unless the user names a source or " +
				"clearly wants one kind. Results are numbered, the best first; those of a channel are the latest first.",
				Parameters: object([]string{"text", "source"}, map[string]any{
					"text":   map[string]any{"type": "string", "description": "Only the title, the name of the channel or a few keywords. No verb, no name of a source, no word like film or latest. If the user describes a film without naming it, the title that you think it is."},
					"source": map[string]any{"type": "string", "enum": sources},
					"everywhere": map[string]any{"type": "boolean", "description": "Leave it out at first. true searches YouTube beyond the subscriptions of the user, " +
						"when a first search gave nothing suitable."},
				})},
			Tool{Name: "my_list", Description: "What the user already has, to go on with something, to see what is new or who is live, or when they want something to watch without naming anything (then call choose): resume is what they started and did not finish, new is the latest " +
				"videos of their subscriptions and the latest films and series, live is who they follow and is live now. Results are numbered like those of search.",
				Parameters: object([]string{"list"}, map[string]any{"list": map[string]any{"type": "string", "enum": []string{ListResume, ListNew, ListLive}}})},
			Tool{Name: "play", Description: "Start a numbered result on the TV. Use it when one result is clearly what the user asked for.",
				Parameters: object([]string{"number"}, map[string]any{"number": number})},
			Tool{Name: "choose", Description: "Show 2 to 6 numbered results on the TV for the user to choose. Use it when several results may be what the user wants, or when the user asks for ideas.",
				Parameters: object([]string{"numbers"}, map[string]any{"numbers": map[string]any{"type": "array", "items": number}})},
		)
	}
	if len(m.Apps) > 0 {
		var ids, names []string
		for _, app := range m.Apps {
			ids = append(ids, app.ID)
			names = append(names, app.ID+" is "+app.Name)
		}
		tools = append(tools, Tool{Name: "open_app", Description: "Open an application, only when the user asks for the application itself: " + strings.Join(names, ", ") + ".",
			Parameters: object([]string{"app"}, map[string]any{"app": map[string]any{"type": "string", "enum": ids}})})
	}
	return append(tools, m.worldTools()...)
}

// Found implements Toolbox.
func (m *mediaTools) Found() []Choice { return m.seen[:min(len(m.seen), maxChoices)] }

// number is one that a small model may write as a text.
type number int

func (n *number) UnmarshalJSON(data []byte) error {
	value, err := strconv.ParseFloat(strings.Trim(string(data), `"# `), 64)
	*n = number(value)
	return err
}

// Call implements Toolbox.
func (m *mediaTools) Call(ctx context.Context, name string, arguments json.RawMessage) Result {
	var a struct {
		Text       string
		Source     string
		Everywhere bool
		Number     number
		Numbers    []number
		App        string
		List       string
		About      string
	}
	if err := json.Unmarshal(arguments, &a); err != nil {
		return Result{Text: "Unreadable arguments.", Failed: true}
	}
	switch name {
	case "search":
		return m.search(ctx, a.Text, a.Source, a.Everywhere)
	case "my_list":
		return m.list(a.List)
	case "play":
		return m.play(int(a.Number))
	case "choose":
		return m.choose(a.Numbers)
	case "open_app":
		return m.open(a.App)
	}
	if result, ok := m.callWorld(ctx, name, a.About, a.Text, arguments); ok {
		return result
	}
	return Result{Text: "There is no such tool.", Failed: true}
}

func (m *mediaTools) search(ctx context.Context, text, source string, everywhere bool) Result {
	if text = clip(text, maxFact); text == "" {
		return Result{Text: "text is missing.", Failed: true}
	}
	sources := m.Sources
	if source != "" && source != "all" {
		if !slices.Contains(m.Sources, source) {
			return Result{Text: "This source does not exist.", Failed: true}
		}
		sources = []string{source}
	}
	ctx, cancel := context.WithTimeout(ctx, searchLimit)
	defer cancel()
	seen, report := m.look(ctx, sources, text, everywhere)
	if len(seen) == 0 && len(sources) < len(m.Sources) {
		// A small model often picks the wrong source, then gives up.
		others := slices.DeleteFunc(slices.Clone(m.Sources), func(s string) bool { return s == source })
		more, elsewhere := m.look(ctx, others, text, everywhere)
		seen, report = more, report+elsewhere
	}
	m.looked = true
	if shorter := withoutNoise(text); len(seen) == 0 && shorter != "" {
		more, again := m.look(ctx, m.Sources, shorter, everywhere)
		seen, report = more, report+"With "+strconv.Quote(shorter)+":\n"+again
	}
	if len(seen) > 0 {
		m.keep(seen)
	} else {
		report += "If you know which title or name the user means, search it now without asking. Else tell the user that nothing was found.\n"
	}
	return Result{Text: report}
}

// noise is what small models leave in a search, and that no title has to have.
var noise = strings.Fields("film films movie serie series show video videos episode saison stream live chaine channel " +
	"dernier derniere derniers dernieres recent recente recents recentes nouveau nouvelle latest newest last plus most suite autre encore le la les un une the a an de du des of")

// withoutNoise returns a text without those words, or "" if that leaves nothing or
// changes nothing.
func withoutNoise(text string) string {
	words := strings.Fields(text)
	if kept := quiet(words); len(kept) < len(words) {
		return strings.Join(kept, " ")
	}
	return ""
}

func quiet(words []string) []string {
	return slices.DeleteFunc(slices.Clone(words), func(w string) bool { return slices.Contains(noise, plain.Letters(w)) })
}

var (
	// Said to have something played.
	orders = strings.Fields("lance lances lancer lancez mets mettre mettez met remets regarder regarde ecouter ecoute voir joue jouer " +
		"cherche chercher trouve trouver play watch start put find search")
	afterOrder = strings.Fields("moi nous en on me for")
	// Before an order, they make it a question: "qui joue dans…"
	asking = strings.Fields("qui quel quelle quels quelles comment pourquoi quand ou combien who what how why when where which")
)

// maxBefore is how many words, like "est-ce que tu peux me", may precede an order.
const maxBefore = 8

// wanted returns what a question orders to play, or "" if it is not an order.
func wanted(question string) string {
	words := strings.FieldsFunc(question, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("-.,!?", r) })
	for i, w := range words[:min(len(words), maxBefore)] {
		if slices.Contains(asking, plain.Letters(w)) || i == 0 && plain.Letters(w) == "que" {
			return ""
		}
		if !slices.Contains(orders, plain.Letters(w)) {
			continue
		}
		rest := words[i+1:]
		for len(rest) > 0 && slices.Contains(afterOrder, plain.Letters(rest[0])) {
			rest = rest[1:]
		}
		return strings.Join(quiet(rest), " ")
	}
	return ""
}

// Rescue implements Toolbox: a small model often says that it cannot play what it
// was asked for. What is found is only shown, since nobody checked that it suits.
func (m *mediaTools) Rescue(ctx context.Context) Result {
	text := clip(wanted(m.question), maxFact)
	if text == "" || m.looked || len(m.Sources) == 0 {
		return Result{}
	}
	ctx, cancel := context.WithTimeout(ctx, searchLimit)
	defer cancel()
	seen, _ := m.look(ctx, m.Sources, text, false)
	if len(seen) == 0 {
		return Result{}
	}
	m.keep(seen)
	return Result{Done: m.say("Que voulez-vous regarder ?", "What would you like to watch?"), Choices: m.Found()}
}

// keep holds the last results, to offer them and for the next question.
func (m *mediaTools) keep(seen []Choice) {
	m.seen = seen
	m.Memory.offered(m.question, seen[:min(len(seen), maxPerFind)])
}

func (m *mediaTools) list(name string) Result {
	if !slices.Contains([]string{ListResume, ListNew, ListLive}, name) {
		return Result{Text: "There is no such list.", Failed: true}
	}
	m.looked = true
	var choices []Choice
	if m.Mine != nil {
		choices = m.Mine(name)
	}
	seen, report := m.number(choices)
	if len(seen) == 0 {
		return Result{Text: "This list is empty. Tell the user."}
	}
	m.keep(seen)
	return Result{Text: report}
}

// number adds to the results that the model can name.
func (m *mediaTools) number(choices []Choice) (seen []Choice, report string) {
	for _, c := range choices[:min(len(choices), maxPerFind, maxFoundAll-min(len(m.found), maxFoundAll))] {
		m.found = append(m.found, c)
		seen = append(seen, c)
		report += fmt.Sprintf("%d. %s\n", len(m.found), describeChoice(c))
	}
	return seen, report
}

// look searches several sources at the same time, and tells the model about it.
func (m *mediaTools) look(ctx context.Context, sources []string, text string, everywhere bool) (seen []Choice, report string) {
	type outcome struct {
		choices []Choice
		err     error
	}
	outcomes := make([]chan outcome, len(sources))
	for i, name := range sources {
		outcomes[i] = make(chan outcome, 1)
		go func() {
			choices, err := m.Search(ctx, name, text, everywhere)
			outcomes[i] <- outcome{choices, err}
		}()
	}
	var b strings.Builder
	for i, name := range sources {
		o := <-outcomes[i]
		switch {
		case errors.Is(o.err, ErrUnavailable):
			fmt.Fprintf(&b, "%s: the user is not signed in there.\n", name)
		case o.err != nil:
			fmt.Fprintf(&b, "%s: the search failed.\n", name)
		case len(o.choices) == 0:
			fmt.Fprintf(&b, "%s: nothing found.\n", name)
		}
		more, lines := m.number(o.choices)
		seen = append(seen, more...)
		b.WriteString(lines)
	}
	return seen, b.String()
}

// describeChoice is a line for the model.
func describeChoice(c Choice) string {
	parts := []string{c.Source, strconv.Quote(oneLine(c.Title))}
	add := func(when bool, text string) {
		if when {
			parts = append(parts, text)
		}
	}
	add(c.Source == SourceJellyfin && c.Series, "series")
	add(c.Source == SourceJellyfin && !c.Series && c.By == "", "film")
	add(c.Year > 0, strconv.Itoa(c.Year))
	add(c.By != "" && c.Source == SourceJellyfin, oneLine(c.By))
	add(c.By != "" && c.Source != SourceJellyfin, "by "+strconv.Quote(oneLine(c.By)))
	add(c.Live, "live now")
	add(c.Length > 0, fmt.Sprintf("%d min", (c.Length+59)/60))
	add(c.Published != "", c.Published)
	return strings.Join(parts, ", ")
}

// oneLine keeps a title from looking like something else than a title.
func oneLine(s string) string { return clip(strings.Join(strings.Fields(s), " "), maxTitle) }

func (m *mediaTools) at(number int) (Choice, bool) {
	if number < 1 || number > len(m.found) {
		return Choice{}, false
	}
	return m.found[number-1], true
}

// unknown answers a wrong number. A small model may then claim that it plays
// something: showing the results leaves the user a way to go on.
func (m *mediaTools) unknown() Result {
	if len(m.found) == 0 {
		return Result{Text: "Nothing was started: there are no results yet. Call search first.", Failed: true}
	}
	m.seen = m.found
	return Result{Text: fmt.Sprintf("Nothing was started: the results are numbered from 1 to %d. Use one of these numbers, or call search.", len(m.found)), Failed: true}
}

func (m *mediaTools) play(number int) Result {
	c, ok := m.at(number)
	if !ok {
		return m.unknown()
	}
	if m.strangers {
		return refused
	}
	if err := m.Play(c); err != nil {
		return Result{Text: "It could not be started.", Failed: true}
	}
	m.Memory.Played(c)
	title := oneLine(c.Title)
	return Result{Done: m.say("Je lance « "+title+" ».", "Starting “"+title+"”."), Launched: c.Source}
}

func (m *mediaTools) choose(numbers []number) Result {
	var choices []Choice
	for _, n := range numbers {
		c, ok := m.at(int(n))
		same := func(o Choice) bool { return o.Source == c.Source && o.ID == c.ID }
		if ok && len(choices) < maxChoices && !slices.ContainsFunc(choices, same) {
			choices = append(choices, c)
		}
	}
	if len(choices) == 0 {
		return m.unknown()
	}
	m.Memory.offered(m.question, choices) // "the second one" is that of the screen
	return Result{Done: m.say("Que voulez-vous regarder ?", "What would you like to watch?"), Choices: choices}
}

func (m *mediaTools) open(id string) Result {
	i := slices.IndexFunc(m.Apps, func(a App) bool { return a.ID == id })
	if i < 0 {
		return Result{Text: "There is no such application.", Failed: true}
	}
	if m.strangers {
		return refused
	}
	if err := m.Open(id); err != nil {
		return Result{Text: "It could not be opened.", Failed: true}
	}
	name := m.Apps[i].Name
	return Result{Done: m.say("J’ouvre "+name+".", "Opening "+name+"."), Launched: id}
}
