// Package share decides what an agent, and the language model behind it, can see of an item.
package share

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/core"
)

// PrivateTitle stands in for the title of an item whose text stays private.
const PrivateTitle = "Private message"

const all = "all"

// Mail and chat sources. Their text stays private until the user shares the source.
var private = []string{"gmail", "jmap", "outlook", "slack", "telegram"}

// Policy has the choices of the user. The zero value shares no mail and no chat.
type Policy struct {
	hidden []string
	shared []string
}

// New makes a policy. shared names sources, or "all". hidden names sources, containers, groups of containers or keys.
func New(shared, hidden []string) (Policy, error) {
	for _, s := range shared {
		if s != all && !slices.Contains(private, s) {
			return Policy{}, fmt.Errorf("%q is not a mail or chat source. Use one of these: %s, %s.", s, all, strings.Join(private, ", "))
		}
	}
	return Policy{hidden: hidden, shared: shared}, nil
}

// Items gives the items as an agent may see them, in the same order.
func (p Policy) Items(items []core.Item) []core.Item {
	out := make([]core.Item, 0, len(items))
	for _, it := range items {
		if it, ok := p.Item(it); ok {
			out = append(out, it)
		}
	}
	return out
}

// Item gives one item as an agent may see it. It gives false when the agent must not know about the item.
// The key stays, because it has only the ID of a chat or a mail, and an agent needs it to act on the item.
func (p Policy) Item(it core.Item) (core.Item, bool) {
	if p.hides(it) {
		return core.Item{}, false
	}
	if !p.readable(it) {
		it.Author, it.Body, it.Container, it.Facts, it.URL = "", "", "", nil, ""
		it.Title = PrivateTitle
		return it, true
	}
	it.Author = Redact(it.Author)
	it.Body = core.Untrusted(Redact(string(it.Body)))
	it.Container = Redact(it.Container)
	// A new slice, because the caller still shows the old one to the user.
	facts := make([]core.Fact, 0, len(it.Facts))
	for _, f := range it.Facts {
		facts = append(facts, core.Fact{Label: Redact(f.Label), Value: core.Untrusted(Redact(string(f.Value)))})
	}
	it.Facts = facts
	it.Title = Redact(it.Title)
	it.URL = Redact(it.URL)
	return it, true
}

// Readable tells whether an agent can read the text of the item.
func (p Policy) Readable(it core.Item) bool {
	return !p.hides(it) && p.readable(it)
}

func (p Policy) hides(it core.Item) bool {
	container := name(it.Container)
	for _, h := range p.hidden {
		h = name(h)
		if h == name(it.Source) || h == name(it.Key) || h == container || strings.HasPrefix(container, h+"/") {
			return true
		}
	}
	return false
}

// name makes "@Ana" and "ana", or "#ops" and "ops", the same.
func name(s string) string {
	return strings.ToLower(strings.TrimLeft(clean.Line(s), "@#"))
}

// Only an error and an issue are open by default, so a new kind of item stays private until this code knows it.
func (p Policy) readable(it core.Item) bool {
	open := (it.Kind == core.KindError || it.Kind == core.KindIssue) && !slices.Contains(private, it.Source)
	return open || slices.Contains(p.shared, all) || slices.Contains(p.shared, it.Source)
}
