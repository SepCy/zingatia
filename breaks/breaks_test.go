package breaks

import (
	"maps"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	standard := map[string]string{"ZINGATIA_AWAY": "5m", "ZINGATIA_BREAKS": "away,commit,push,test", "ZINGATIA_DIGEST": "12:00,17:00"}
	tests := []struct {
		name    string
		env     map[string]string
		want    map[string]string
		wantErr bool
	}{
		{"defaults", nil, standard, false},
		{"empty values", map[string]string{"ZINGATIA_AWAY": " ", "ZINGATIA_BREAKS": ""}, standard, false},
		{"own values", map[string]string{"ZINGATIA_AWAY": "1h", "ZINGATIA_BREAKS": "push, away", "ZINGATIA_DIGEST": "9:30"},
			map[string]string{"ZINGATIA_AWAY": "60m", "ZINGATIA_BREAKS": "away,push", "ZINGATIA_DIGEST": "09:30"}, false},
		{"all off", map[string]string{"ZINGATIA_BREAKS": "off", "ZINGATIA_DIGEST": "off"},
			map[string]string{"ZINGATIA_AWAY": "5m", "ZINGATIA_BREAKS": "off", "ZINGATIA_DIGEST": "off"}, false},
		{"unknown break", map[string]string{"ZINGATIA_BREAKS": "commit,lunch"}, nil, true},
		{"wrong time", map[string]string{"ZINGATIA_DIGEST": "noon"}, nil, true},
		{"too short", map[string]string{"ZINGATIA_AWAY": "30s"}, nil, true},
		{"part of a minute", map[string]string{"ZINGATIA_AWAY": "90s"}, nil, true},
		{"no unit", map[string]string{"ZINGATIA_AWAY": "5"}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Parse(func(key string) string { return tt.env[key] })
			if (err != nil) != tt.wantErr {
				t.Fatalf("Parse error = %v, want an error: %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if got := s.Values(); !maps.Equal(got, tt.want) {
				t.Errorf("Values = %v, want %v", got, tt.want)
			}
			again, err := Parse(func(key string) string { return s.Values()[key] })
			if err != nil || !maps.Equal(again.Values(), tt.want) {
				t.Errorf("Parse of Values = %v, %v, want the same settings", again, err)
			}
		})
	}
}

func TestWithKeepsTheOldSettings(t *testing.T) {
	old := Settings{Away: time.Minute, On: map[Kind]bool{Commit: true}}
	if got := old.With(Commit, false); got.On[Commit] || !old.On[Commit] {
		t.Errorf("With gave %v and left %v", got.On, old.On)
	}
}
