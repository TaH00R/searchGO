package persistence

import "testing"

func TestResolveIndexFormat(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		requested string
		want      IndexFormat
		wantError bool
	}{
		{
			"Default",
			"index",
			"",
			FormatSGIDX,
			false,
		},
		{
			"AutoSGIDX",
			"index.sgidx",
			"auto",
			FormatSGIDX,
			false,
		},
		{
			"AutoGOB",
			"index.gob",
			"auto",
			FormatGOB,
			false,
		},
		{
			"UppercaseExtension",
			"index.SGIDX",
			"auto",
			FormatSGIDX,
			false,
		},
		{
			"ExplicitGOB",
			"index",
			"gob",
			FormatGOB,
			false,
		},
		{
			"ExplicitSGIDX",
			"index",
			"sgidx",
			FormatSGIDX,
			false,
		},
		{
			"UnknownExtension",
			"index.bin",
			"auto",
			FormatSGIDX,
			false,
		},
		{
			"CaseInsensitiveFormat",
			"index.sgidx",
			"SGIDX",
			FormatSGIDX,
			false,
		},
		{
			"Conflict",
			"index.gob",
			"sgidx",
			"",
			true,
		},
		{
			"ReverseConflict",
			"index.sgidx",
			"gob",
			"",
			true,
		},
		{
			"Unsupported",
			"index.bin",
			"invalid",
			"",
			true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveIndexFormat(
				tt.path,
				tt.requested,
			)

			if (err != nil) != tt.wantError {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != tt.want {
				t.Fatalf(
					"expected %q, got %q",
					tt.want,
					got,
				)
			}
		})
	}
}
