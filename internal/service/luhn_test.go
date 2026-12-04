package service

import "testing"

func Test_validLuhn(t *testing.T) {
	tests := []struct {
		number string
		want   bool
	}{
		{"79927398713", true},
		{"12345678903", true},
		{"4561261212345467", true},
		{"79927398710", false},
		{"", false},
		{"12a45", false},
		{"0", true},
	}
	for _, tt := range tests {
		t.Run(tt.number, func(t *testing.T) {
			if got := validLuhn(tt.number); got != tt.want {
				t.Errorf("validLuhn() = %v, want %v", got, tt.want)
			}
		})
	}
}
