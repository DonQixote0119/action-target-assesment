package main

import (
	"reflect"
	"testing"
)

func TestParseHosts(t *testing.T) {
	cases := []struct {
		in  string
		out []string
	}{
		{"", nil},
		{"1.1.1.1", []string{"1.1.1.1"}},
		{"1.1.1.1,8.8.8.8", []string{"1.1.1.1", "8.8.8.8"}},
		{" 1.1.1.1 , 8.8.8.8 , ", []string{"1.1.1.1", "8.8.8.8"}},
		{",,,", []string{}},
	}
	for _, c := range cases {
		got := parseHosts(c.in)
		if !reflect.DeepEqual(got, c.out) {
			t.Fatalf("parseHosts(%q) = %#v, want %#v", c.in, got, c.out)
		}
	}
}
