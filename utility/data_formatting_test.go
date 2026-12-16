package utility

import (
	"reflect"
	"testing"
)

func TestGetStringMap(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want map[string]string
	}{
		{
			name: "empty string",
			in:   "",
			want: map[string]string{},
		},
		{
			name: "single entry",
			in:   "ip:10.0.0.1",
			want: map[string]string{"ip": "10.0.0.1"},
		},
		{
			name: "multiple entries",
			in:   "ip:10.0.0.1,source-port:80,target-port:443",
			want: map[string]string{"ip": "10.0.0.1", "source-port": "80", "target-port": "443"},
		},
		{
			name: "spaces are trimmed",
			in:   " ip : 10.0.0.1 , source-port : 80 ",
			want: map[string]string{"ip": "10.0.0.1", "source-port": "80"},
		},
		{
			name: "entry without colon is skipped",
			in:   "ip:10.0.0.1,bogus,target-port:443",
			want: map[string]string{"ip": "10.0.0.1", "target-port": "443"},
		},
		{
			name: "trailing comma is skipped",
			in:   "ip:10.0.0.1,",
			want: map[string]string{"ip": "10.0.0.1"},
		},
		{
			name: "value containing colon is preserved",
			in:   "endpoint:10.0.0.1:8080",
			want: map[string]string{"endpoint": "10.0.0.1:8080"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GetStringMap(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GetStringMap(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
