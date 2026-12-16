package chunker

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseTemplate(t *testing.T) {
	got := ParseTemplate("UPDATE [TABLE]\n   SET a = 1\nWHERE id BETWEEN [START] AND [END]\n")
	want := Template("UPDATE [TABLE] SET a = 1 WHERE id BETWEEN [START] AND [END] ")
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLoadTemplate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.tsql")
	if err := os.WriteFile(path, []byte("DELETE FROM [TABLE]\nWHERE id IN ([FILE_IDS])"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := LoadTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := Template("DELETE FROM [TABLE] WHERE id IN ([FILE_IDS])"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	_, err = LoadTemplate("missing.tsql")
	if err == nil || err.Error() != "Could not open template: missing.tsql" {
		t.Errorf("missing file: got %v", err)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		sql      string
		fileMode bool
		want     string // "" means valid
	}{
		{"UPDATE [TABLE] SET a=1 WHERE id BETWEEN [START] AND [END]", false, ""},
		{"UPDATE foo SET a=1 WHERE id BETWEEN [START] AND [END]", false, "SQL template not contain [TABLE] variable."},
		{"UPDATE [TABLE] SET a=1 WHERE id <= [END]", false, "SQL template not contain [START] variable."},
		{"UPDATE [TABLE] SET a=1 WHERE id >= [START]", false, "SQL template not contain [END] variable."},
		{"UPDATE [TABLE] SET a=1 WHERE id IN ([FILE_IDS])", true, ""},
		{"UPDATE [TABLE] SET a=1 WHERE id BETWEEN [START] AND [END]", true, "SQL template not contain [FILE_IDS] variable."},
		{"UPDATE [TABLE] SET a=1 WHERE id IN ([FILE_IDS]) AND id > [START]", true, "SQL template has contain [START] variable, please remove it."},
		{"UPDATE [TABLE] SET a=1 WHERE id IN ([FILE_IDS]) AND id < [END]", true, "SQL template has contain [END] variable, please remove it."},
	}
	for _, tt := range tests {
		err := Template(tt.sql).Validate(tt.fileMode)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != tt.want {
			t.Errorf("Validate(%q, fileMode=%v) = %q, want %q", tt.sql, tt.fileMode, got, tt.want)
		}
	}
}

func TestRender(t *testing.T) {
	tpl := Template("UPDATE [TABLE] SET a=1 WHERE id BETWEEN [START] AND [END]")
	if got, want := tpl.Render("foo", Chunk{Start: 11, End: 20}), "UPDATE foo SET a=1 WHERE id BETWEEN 11 AND 20"; got != want {
		t.Errorf("range: got %q, want %q", got, want)
	}

	tpl = Template("DELETE FROM [TABLE] WHERE id IN ([FILE_IDS])")
	if got, want := tpl.Render("foo", Chunk{IDs: []string{"1", "+2", "3"}}), "DELETE FROM foo WHERE id IN (1,+2,3)"; got != want {
		t.Errorf("file: got %q, want %q", got, want)
	}
}
