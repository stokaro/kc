package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// otherModel is a model of another type than Panel.
type otherModel struct{}

func (otherModel) Init() tea.Cmd                       { return nil }
func (otherModel) Update(tea.Msg) (tea.Model, tea.Cmd) { return otherModel{}, nil }
func (otherModel) View() tea.View                      { return tea.NewView("") }

func TestUpdatedModel(t *testing.T) {
	current := NewPanel("current")
	next := NewPanel("next")
	tests := []struct {
		name string
		next tea.Model
		want *Panel
	}{
		{name: "same type", next: next, want: next},
		{name: "other type", next: otherModel{}, want: current},
		{name: "nil", next: nil, want: current},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := updatedModel(current, tc.next); got != tc.want {
				t.Fatalf("updatedModel = %p, want %p", got, tc.want)
			}
		})
	}
}
