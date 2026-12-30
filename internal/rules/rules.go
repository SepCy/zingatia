package rules

import (
	_ "embed"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/core"
	"go.yaml.in/yaml/v3"
)

const defaultFile = "the default rules"

// A rule reads the age of an item from this field, not from Fields: the age changes all the time.
const ageField = "updated_within"

//go:embed default.yaml
var defaultYAML []byte

type Rule struct {
	Line     int
	Name     string
	Priority core.Priority
	When     map[string]string
	Within   time.Duration
}

type Set struct {
	File  string
	Rules []Rule
}

func Default() Set {
	set, err := Parse(defaultFile, defaultYAML)
	if err != nil {
		// The file is part of the binary, and the tests parse it, so this is a bug.
		panic(err)
	}
	return set
}

// Fields gives the API fields that a rule can match. Never add the title or the body: other people write them.
func Fields(it core.Item) map[string]string {
	s := it.Signals
	return map[string]string{
		"assigned_to_me":   strconv.FormatBool(s.AssignedToMe),
		"author":           it.Author,
		"automatic":        strconv.FormatBool(it.IsAutomatic()),
		"bulk":             strconv.FormatBool(s.Bulk),
		"container":        it.Container,
		"env":              s.Env,
		"first_seen":       strconv.FormatBool(s.FirstSeen),
		"kind":             string(it.Kind),
		"mentions_me":      strconv.FormatBool(s.MentionsMe),
		"regressed":        strconv.FormatBool(s.Regressed),
		"review_requested": strconv.FormatBool(s.ReviewRequested),
		"source":           it.Source,
		"to_me":            strconv.FormatBool(s.ToMe),
	}
}

func Load(path string) (Set, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Set{}, fmt.Errorf("rules: %w", err)
	}
	return Parse(path, data)
}

func Parse(file string, data []byte) (Set, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return Set{}, fmt.Errorf("%s: %w", file, err)
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.SequenceNode || len(doc.Content[0].Content) == 0 {
		return Set{}, fmt.Errorf("%s: the file has no list of rules. Start each rule with %q.", file, "- name:")
	}
	set := Set{File: file}
	names := map[string]int{}
	for i, n := range doc.Content[0].Content {
		r, err := parseRule(file, i+1, n)
		if err != nil {
			return Set{}, err
		}
		if first, seen := names[r.Name]; seen {
			return Set{}, fmt.Errorf("%s, line %d: the rules on line %d and line %d have the name %q. Give each rule a different name.", file, r.Line, first, r.Line, r.Name)
		}
		names[r.Name] = r.Line
		set.Rules = append(set.Rules, r)
	}
	return set, nil
}

func (s Set) Apply(items []core.Item) {
	for i := range items {
		items[i].Priority = s.Prioritize(items[i])
	}
}

func (s Set) IsDefault() bool {
	return s.File == defaultFile
}

// Match gives the first rule that matches the item. No rule matches a reminder, because the user asked for it.
func (s Set) Match(it core.Item) (Rule, bool) {
	if it.Source == core.SourceReminder {
		return Rule{}, false
	}
	fields := Fields(it)
	age := time.Since(it.Updated)
	for _, r := range s.Rules {
		if r.matches(fields, age) {
			return r, true
		}
	}
	return Rule{}, false
}

func (s Set) Prioritize(it core.Item) core.Priority {
	if r, ok := s.Match(it); ok {
		return r.Priority
	}
	if it.Source == core.SourceReminder {
		return core.ForYou
	}
	return core.FYI
}

func parseRule(file string, number int, n *yaml.Node) (Rule, error) {
	if n.Kind != yaml.MappingNode {
		return Rule{}, fmt.Errorf("%s, line %d: rule %d is not a map. Give it a name, a priority and the fields in when.", file, n.Line, number)
	}
	r := Rule{Line: n.Line, Name: strings.TrimSpace(value(n, "name"))}
	if r.Name == "" {
		return Rule{}, fmt.Errorf("%s, line %d: rule %d has no name. Give each rule a short name.", file, n.Line, number)
	}
	at := func(n *yaml.Node) string {
		return fmt.Sprintf("%s, line %d, rule %q", file, n.Line, r.Name)
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		var err error
		switch k.Value {
		case "name":
		case "priority":
			r.Priority, err = parsePriority(at, v)
		case "when":
			r.When, r.Within, err = parseWhen(at, v)
		default:
			err = fmt.Errorf("%s: a rule has no field %q. Use name, priority and when.", at(k), k.Value)
		}
		if err != nil {
			return Rule{}, err
		}
	}
	if r.Priority == "" {
		return Rule{}, fmt.Errorf("%s: the rule has no priority. Use urgent, for_you or fyi.", at(n))
	}
	return r, nil
}

func value(n *yaml.Node, key string) string {
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1].Value
		}
	}
	return ""
}

func parsePriority(at func(*yaml.Node) string, v *yaml.Node) (core.Priority, error) {
	p := core.Priority(v.Value)
	if v.Kind != yaml.ScalarNode || !slices.Contains(core.Priorities, p) {
		return "", fmt.Errorf("%s: Zingatia has no priority %q. Use urgent, for_you or fyi.", at(v), v.Value)
	}
	return p, nil
}

func parseWhen(at func(*yaml.Node) string, v *yaml.Node) (map[string]string, time.Duration, error) {
	if v.Kind != yaml.MappingNode {
		return nil, 0, fmt.Errorf("%s: when is not a map. Write it as {field: value, field: value}.", at(v))
	}
	known := Fields(core.Item{})
	known[ageField] = ""
	when := map[string]string{}
	var within time.Duration
	for i := 0; i+1 < len(v.Content); i += 2 {
		k, val := v.Content[i], v.Content[i+1]
		empty, ok := known[k.Value]
		switch {
		case k.Value == "body" || k.Value == "title":
			return nil, 0, fmt.Errorf("%s: when cannot use %q. Other people write that text, so rules read only API fields.", at(k), k.Value)
		case !ok:
			return nil, 0, fmt.Errorf("%s: when has no field %q. Use one of these fields: %s.", at(k), k.Value, strings.Join(slices.Sorted(maps.Keys(known)), ", "))
		case val.Kind != yaml.ScalarNode || val.ShortTag() == "!!null":
			return nil, 0, fmt.Errorf("%s: the field %q has no value. Give one value.", at(val), k.Value)
		case k.Value == ageField:
			d, err := parseAge(val.Value)
			if err != nil {
				return nil, 0, fmt.Errorf("%s: %s cannot use %q. Use a time such as 12h or 3d.", at(val), ageField, val.Value)
			}
			within = d
		// On an empty item a flag is "false" and a text field is "".
		case empty == "false" && val.ShortTag() != "!!bool":
			return nil, 0, fmt.Errorf("%s: the field %q needs true or false, not %q.", at(val), k.Value, val.Value)
		case empty == "false":
			when[k.Value] = strings.ToLower(val.Value)
		default:
			when[k.Value] = val.Value
		}
	}
	return when, within, nil
}

// Go durations have no unit for days, so "3d" is read here.
func parseAge(text string) (time.Duration, error) {
	if number, isDays := strings.CutSuffix(text, "d"); isDays {
		days, err := strconv.Atoi(number)
		if err != nil || days <= 0 {
			return 0, fmt.Errorf("bad age %q", text)
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(text)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("bad age %q", text)
	}
	return d, nil
}

func (r Rule) matches(fields map[string]string, age time.Duration) bool {
	if r.Within > 0 && age > r.Within {
		return false
	}
	for k, v := range r.When {
		if fields[k] != v {
			return false
		}
	}
	return true
}
