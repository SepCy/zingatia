package core

import "strings"

var sourceNames = map[string]string{
	"github":   "GitHub",
	"gitlab":   "GitLab",
	"gmail":    "Gmail",
	"jmap":     "Fastmail",
	"outlook":  "Outlook",
	"reminder": "Reminder",
	"sentry":   "Sentry",
	"slack":    "Slack",
	"telegram": "Telegram",
}

// SourceName gives the name of a tool as people write it.
func SourceName(source string) string {
	if name, ok := sourceNames[source]; ok {
		return name
	}
	return source
}

func (it Item) ChangeName() string {
	if it.Source == "github" {
		return "pull request"
	}
	return "merge request"
}

// IsChange tells a merge request from an issue. GitHub uses one form of key for both, so only the link tells them apart.
func (it Item) IsChange() bool {
	return strings.Contains(it.Key, "!") || it.Source == "github" && strings.Contains(it.URL, "/pull/")
}
