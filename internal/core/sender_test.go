package core

import "testing"

func TestIsAutomatic(t *testing.T) {
	tests := []struct {
		author string
		want   bool
	}{
		{"Shop <no-reply@shop.example>", true},
		{"noreply@shop.example", true},
		{"Shop <NoReply@shop.example>", true},
		{"do_not_reply@shop.example", true},
		{"donotreply-7f3@shop.example", true},
		{"invitations-noreply@shop.example", true},
		{"Host <notifications@host.example>", true},
		{"Host <system@host.example>", true},
		{"alert+42@host.example", true},
		{"mailer-daemon@host.example", true},
		{"Ana <ana@example.com>", false},
		{"No-Reply <ana@example.com>", false},
		{"Billing <billing@shop.example>", false},
		{"support@shop.example", false},
		{"systems.lead@example.com", false},
		{"norah.replyson@example.com", false},
		{"system", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := (Item{Author: tt.author, Kind: KindMessage}).IsAutomatic(); got != tt.want {
			t.Errorf("IsAutomatic(%q) = %v, want %v", tt.author, got, tt.want)
		}
	}
	if (Item{Author: "no-reply@shop.example", Kind: KindIssue}).IsAutomatic() {
		t.Error("an issue is an automatic mail")
	}
}
