package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestImageSpecUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  imageSpec
	}{
		{
			name:  "legacy entry with default destination",
			input: `["app:1", ""]`,
			want:  imageSpec{SrcSuffix: "app:1", RelaySuffix: "app:1", DestSuffix: "app:1"},
		},
		{
			name:  "legacy entry with renamed destination",
			input: `["worker:2", "jobs:2"]`,
			want:  imageSpec{SrcSuffix: "worker:2", RelaySuffix: "worker:2", DestSuffix: "jobs:2"},
		},
		{
			name:  "independent relay and destination",
			input: `["nginx:v1", "nginx-copy:test123", "nginx:test123"]`,
			want:  imageSpec{SrcSuffix: "nginx:v1", RelaySuffix: "nginx-copy:test123", DestSuffix: "nginx:test123"},
		},
		{
			name:  "empty optional suffixes default to source",
			input: `["app:1", "", ""]`,
			want:  imageSpec{SrcSuffix: "app:1", RelaySuffix: "app:1", DestSuffix: "app:1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got imageSpec
			if err := json.Unmarshal([]byte(tt.input), &got); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Unmarshal() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestImageSpecRejectsInvalidSuffixCount(t *testing.T) {
	for _, input := range []string{
		`["app:1"]`,
		`["app:1", "relay:1", "dest:1", "extra"]`,
	} {
		var spec imageSpec
		if err := json.Unmarshal([]byte(input), &spec); err == nil {
			t.Errorf("Unmarshal(%s) unexpectedly succeeded", input)
		}
	}
}
