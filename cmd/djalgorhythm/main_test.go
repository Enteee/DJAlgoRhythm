package main

import (
	"slices"
	"testing"
)

func TestScreenLanguagesFromTheFlagOrTheEnvironment(t *testing.T) {
	cases := []struct {
		name          string
		values        []string
		want, unknown []string
	}{
		{"flag", []string{"fr", "de-ch"}, []string{"de-ch", "fr"}, nil},
		{"environment", []string{"de_CH, fr ,en"}, []string{"en", "de-ch", "fr"}, nil},
		{"misspelled", []string{"fr,klingon"}, []string{"fr"}, []string{"klingon"}},
		{"nothing", nil, nil, nil},
	}

	for _, tc := range cases {
		languages, unknown := screenLanguages(tc.values)
		if !slices.Equal(languages, tc.want) || !slices.Equal(unknown, tc.unknown) {
			t.Errorf("%s: screenLanguages(%q) = %v, %v; want %v, %v",
				tc.name, tc.values, languages, unknown, tc.want, tc.unknown)
		}
	}
}
