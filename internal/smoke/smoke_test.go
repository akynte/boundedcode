package smoke

import "testing"

func TestSlug(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"Hello World", "hello-world"},
		{" foo bar ", "foo-bar"},
		{"abc123!@#def", "abc123-def"},
		{"", ""},
		{"!!!", ""},
		{"already-slug", "already-slug"},
		{"UPPER Case", "upper-case"},
	}
	for _, tt := range tests {
		if got := Slug(tt.in); got != tt.want {
			t.Errorf("Slug(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
