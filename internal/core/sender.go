package core

import (
	"net/mail"
	"regexp"
	"strings"
)

// These names of a mailbox send receipts, codes and alerts, and nobody reads an answer. Names such as "billing" or
// "support" are not here, because a person can write from them.
var automaticName = regexp.MustCompile(`(^|[._+-])(no|do[._-]?not)[._-]?reply([._+-]|$)|` +
	`^(alerts?|automated|bounces?|mailer([._-]daemon)?|newsletters?|notifications?|notify|postmaster|system|updates?)([._+-]|$)`)

// IsAutomatic tells if a program sent the mail. It reads only the address, never the text.
func (it Item) IsAutomatic() bool {
	if it.Kind != KindMessage {
		return false
	}
	// The sender of a chat has a name and no address, so it gives an error here.
	a, err := mail.ParseAddress(it.Author)
	if err != nil {
		return false
	}
	name, _, _ := strings.Cut(strings.ToLower(a.Address), "@")
	return automaticName.MatchString(name)
}
