package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestProjectImportName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		id      string
		want    string
		wantErr bool
	}{
		{name: "uid addresses the project", id: "prj-01jd8x4q2m7a", want: "projects/prj-01jd8x4q2m7a"},
		{name: "resource name is used as given", id: "projects/payments-api", want: "projects/payments-api"},
		{name: "short name becomes a resource name", id: "payments-api", want: "projects/payments-api"},
		{name: "a deeper name is refused", id: "projects/a/environments/b", wantErr: true},
		{name: "an organization name is refused", id: "organizations/acme", wantErr: true},
		{name: "empty is refused", id: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := projectImportName(tt.id)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Fatalf("projectImportName(%q) = %q, %v; want %q, error %v", tt.id, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestEnvironmentImportName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		id      string
		want    string
		wantErr bool
	}{
		{name: "uid reads under any project", id: "env-01je3n6r1k8w", want: "projects/-/environments/env-01je3n6r1k8w"},
		{name: "resource name is used as given", id: "projects/payments-api/environments/dev", want: "projects/payments-api/environments/dev"},
		{name: "short name is refused", id: "dev", wantErr: true},
		{name: "project resource name is refused", id: "projects/payments-api", wantErr: true},
		{name: "empty segment is refused", id: "projects//environments/dev", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := environmentImportName(tt.id)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Fatalf("environmentImportName(%q) = %q, %v; want %q, error %v", tt.id, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestShortName(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"projects/payments-api":                  "payments-api",
		"projects/payments-api/environments/dev": "dev",
	} {
		if got := shortName(name); got != want {
			t.Fatalf("shortName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestEnvironmentLookupName(t *testing.T) {
	t.Parallel()

	null := types.StringNull()
	str := types.StringValue

	tests := []struct {
		name      string
		id        types.String
		projectID types.String
		short     types.String
		want      string
		wantErr   bool
	}{
		{name: "uid reads under any project", id: str("env-01je3n6r1k8w"), projectID: null, short: null, want: "projects/-/environments/env-01je3n6r1k8w"},
		{name: "name reads under the project uid", id: null, projectID: str("prj-01jd8x4q2m7a"), short: str("dev"), want: "projects/prj-01jd8x4q2m7a/environments/dev"},
		{name: "name alone is refused", id: null, projectID: null, short: str("dev"), wantErr: true},
		{name: "id with name is refused", id: str("env-01je3n6r1k8w"), projectID: null, short: str("dev"), wantErr: true},
		{name: "nothing is refused", id: null, projectID: null, short: null, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var diags diag.Diagnostics

			got, ok := environmentLookupName(tt.id, tt.projectID, tt.short, &diags)
			if ok == tt.wantErr || got != tt.want || diags.HasError() != tt.wantErr {
				t.Fatalf("environmentLookupName = %q, %v, %v; want %q, error %v", got, ok, diags, tt.want, tt.wantErr)
			}
		})
	}
}

func TestProjectLookupName(t *testing.T) {
	t.Parallel()

	null := types.StringNull()
	str := types.StringValue

	tests := []struct {
		name    string
		id      types.String
		short   types.String
		want    string
		wantErr bool
	}{
		{name: "uid", id: str("prj-01jd8x4q2m7a"), short: null, want: "projects/prj-01jd8x4q2m7a"},
		{name: "name", id: null, short: str("payments-api"), want: "projects/payments-api"},
		{name: "both are refused", id: str("prj-01jd8x4q2m7a"), short: str("payments-api"), wantErr: true},
		{name: "neither is refused", id: null, short: null, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var diags diag.Diagnostics

			got, ok := projectLookupName(tt.id, tt.short, &diags)
			if ok == tt.wantErr || got != tt.want {
				t.Fatalf("projectLookupName = %q, %v, %v; want %q, error %v", got, ok, diags, tt.want, tt.wantErr)
			}
		})
	}
}
