package version

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Version
		wantErr bool
	}{
		{name: "plain", input: "0.1.0", want: Version{Major: 0, Minor: 1, Patch: 0}},
		{name: "leading v", input: "v1.2.3", want: Version{Major: 1, Minor: 2, Patch: 3}},
		{name: "surrounding spaces", input: " 1.2.3\n", want: Version{Major: 1, Minor: 2, Patch: 3}},
		{name: "two components", input: "1.2", wantErr: true},
		{name: "four components", input: "1.2.3.4", wantErr: true},
		{name: "non numeric", input: "1.2.x", wantErr: true},
		{name: "empty component", input: "1..3", wantErr: true},
		{name: "leading zero", input: "01.2.3", wantErr: true},
		{name: "prerelease", input: "1.2.3-alpha.1", wantErr: true},
		{name: "empty", input: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Parse(%q) error = nil, want error", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q) error = %v", tt.input, err)
			}
			if got != tt.want {
				t.Errorf("Parse(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestBump(t *testing.T) {
	tests := []struct {
		current Version
		part    string
		want    Version
		wantErr bool
	}{
		{current: Version{Major: 0, Minor: 1, Patch: 0}, part: "patch", want: Version{Major: 0, Minor: 1, Patch: 1}},
		{current: Version{Major: 0, Minor: 1, Patch: 0}, part: "minor", want: Version{Major: 0, Minor: 2, Patch: 0}},
		{current: Version{Major: 0, Minor: 1, Patch: 0}, part: "major", want: Version{Major: 1, Minor: 0, Patch: 0}},
		{current: Version{Major: 1, Minor: 9, Patch: 9}, part: "patch", want: Version{Major: 1, Minor: 9, Patch: 10}},
		{current: Version{Major: 1, Minor: 9, Patch: 9}, part: "minor", want: Version{Major: 1, Minor: 10, Patch: 0}},
		{current: Version{Major: 1, Minor: 9, Patch: 9}, part: "major", want: Version{Major: 2, Minor: 0, Patch: 0}},
		{current: Version{Major: 1, Minor: 0, Patch: 0}, part: "build", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.part+" "+tt.current.String(), func(t *testing.T) {
			got, err := tt.current.Bump(tt.part)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Bump(%q) error = nil, want error", tt.part)
				}
				return
			}
			if err != nil {
				t.Fatalf("Bump(%q) error = %v", tt.part, err)
			}
			if got != tt.want {
				t.Errorf("Bump(%q) = %v, want %v", tt.part, got, tt.want)
			}
		})
	}
}

func TestCompare(t *testing.T) {
	tests := []struct {
		a    Version
		b    Version
		want int
	}{
		{a: Version{Major: 0, Minor: 1, Patch: 0}, b: Version{Major: 0, Minor: 1, Patch: 0}, want: 0},
		{a: Version{Major: 0, Minor: 1, Patch: 0}, b: Version{Major: 0, Minor: 1, Patch: 1}, want: -1},
		{a: Version{Major: 0, Minor: 2, Patch: 0}, b: Version{Major: 0, Minor: 1, Patch: 9}, want: 1},
		{a: Version{Major: 1, Minor: 0, Patch: 0}, b: Version{Major: 0, Minor: 9, Patch: 9}, want: 1},
	}

	for _, tt := range tests {
		if got := tt.a.Compare(tt.b); got != tt.want {
			t.Errorf("%s.Compare(%s) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}
