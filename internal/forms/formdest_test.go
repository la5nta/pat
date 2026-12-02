package forms

import "testing"

const testFormDest = "/api/form?template=form.txt&forminstance=42"

func TestReplaceFormDest(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "double-quoted FormServer and FormPort",
			input: `<form action="http://{FormServer}:{FormPort}"></form>`,
			want:  `<form action="` + testFormDest + `"></form>`,
		},
		{
			name:  "single-quoted https localhost and FormPort with path",
			input: `<form action='https://localhost:{FormPort}/submit'></form>`,
			want:  `<form action='` + testFormDest + `'></form>`,
		},
		{
			name:  "double-quoted 127.0.0.1:8001 with path and query",
			input: `<form action="http://127.0.0.1:8001/foo?bar=1"></form>`,
			want:  `<form action="` + testFormDest + `"></form>`,
		},
		{
			name:  "double-quoted FormServer with hardcoded port",
			input: `<form action="http://{FormServer}:8001"></form>`,
			want:  `<form action="` + testFormDest + `"></form>`,
		},
		{
			name:  "double-quoted localhost with hardcoded port",
			input: `<form action="http://localhost:8001"></form>`,
			want:  `<form action="` + testFormDest + `"></form>`,
		},
		{
			name:  "double-quoted 127.0.0.1 with FormPort",
			input: `<form action="http://127.0.0.1:{FormPort}"></form>`,
			want:  `<form action="` + testFormDest + `"></form>`,
		},
		{
			name:  "double-quoted JavaScript string",
			input: `<script>var url = "http://127.0.0.1:8001/api";</script>`,
			want:  `<script>var url = "` + testFormDest + `";</script>`,
		},
		{
			name:  "unquoted action",
			input: `<form action=http://127.0.0.1:8001/foo></form>`,
			want:  `<form action="` + testFormDest + `"></form>`,
		},
		{
			name:  "data-action is ignored",
			input: `<form data-action=http://127.0.0.1:8001/foo></form>`,
			want:  `<form data-action=http://127.0.0.1:8001/foo></form>`,
		},
		{
			name:  "backtick JavaScript string",
			input: "<script>var url = `http://{FormServer}:8001/path`;</script>",
			want:  "<script>var url = `" + testFormDest + "`;</script>",
		},
		{
			name:  "fallback FormServer and FormPort",
			input: `<p>http://{FormServer}:{FormPort}</p>`,
			want:  `<p>` + testFormDest + `</p>`,
		},
		{
			name:  "fallback localhost:8001",
			input: `<p>http://localhost:8001</p>`,
			want:  `<p>` + testFormDest + `</p>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := replaceFormDest(tt.input, testFormDest); got != tt.want {
				t.Errorf("replaceFormDest() = %q, want %q", got, tt.want)
			}
		})
	}
}
