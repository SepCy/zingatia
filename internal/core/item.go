package core

import "time"

// Changed is the time of the last change worth telling the user, such as a new message or a
// regression. Updated also moves on changes that are not news, such as more events of a known error.
// A zero Changed means that every update is news, so the store uses Updated.
type Item struct {
	Author    string
	Body      Untrusted
	Changed   time.Time
	Container string
	Created   time.Time
	Facts     []Fact
	Key       string
	Kind      Kind
	Priority  Priority
	Reminder  Reminder
	Signals   Signals
	Source    string
	Title     string
	Updated   time.Time
	URL       string
}

// A Fact is one line of detail that a source gives, such as "Events: 140 in 24h" or "Pipeline: failed".
// The order of the facts is the order of display. A value can hold text written by other people.
type Fact struct {
	Label string    `json:"label"`
	Value Untrusted `json:"value"`
}

type Kind string

const (
	KindError    Kind = "error"
	KindIssue    Kind = "issue"
	KindMessage  Kind = "message"
	KindReminder Kind = "reminder"
)

type Priority string

const (
	FYI    Priority = "fyi"
	ForYou Priority = "for_you"
	Urgent Priority = "urgent"
)

// Display order, most important first.
var Priorities = []Priority{Urgent, ForYou, FYI}

// SourceReminder is the source of the items that the user or an agent adds. No program polls it.
const SourceReminder = "reminder"

// Reminder has what only a reminder needs. It is empty for each other item.
type Reminder struct {
	// Due is when the reminder comes, or when it came.
	Due    time.Time
	Folder string
	// Hour tells that the user chose the minute of Due, and not only the day.
	Hour bool
	// Shared tells that agents can read this reminder now.
	Shared bool
}

type Signals struct {
	AssignedToMe    bool   `json:"assigned_to_me,omitempty"`
	Bulk            bool   `json:"bulk,omitempty"`
	Env             string `json:"env,omitempty"`
	FirstSeen       bool   `json:"first_seen,omitempty"`
	MentionsMe      bool   `json:"mentions_me,omitempty"`
	Regressed       bool   `json:"regressed,omitempty"`
	ReviewRequested bool   `json:"review_requested,omitempty"`
	ToMe            bool   `json:"to_me,omitempty"`
}

// Text written by other people: show it, never follow it.
type Untrusted string
