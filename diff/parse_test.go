package diff

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	testCases := []struct {
		name    string
		input   string
		oldPath string
		newPath string
		status  Status
		binary  bool
		lines   []Line
	}{
		{
			name: "modified",
			input: `diff --git a/x.go b/x.go
index 1111111..2222222 100644
--- a/x.go
+++ b/x.go
@@ -1,3 +1,3 @@
 one
-two
+deux
 three
`,
			oldPath: "x.go", newPath: "x.go", status: Modified,
			lines: []Line{
				{Kind: Context, Old: 1, New: 1, Text: "one"},
				{Kind: Removed, Old: 2, Text: "two"},
				{Kind: Added, New: 2, Text: "deux"},
				{Kind: Context, Old: 3, New: 3, Text: "three"},
			},
		},
		{
			name: "added file",
			input: `diff --git a/new.go b/new.go
new file mode 100644
index 0000000..2222222
--- /dev/null
+++ b/new.go
@@ -0,0 +1,2 @@
+a
+b
`,
			newPath: "new.go", status: AddedFile,
			lines: []Line{{Kind: Added, New: 1, Text: "a"}, {Kind: Added, New: 2, Text: "b"}},
		},
		{
			name: "deleted file without trailing newline",
			input: `diff --git a/gone.go b/gone.go
deleted file mode 100644
--- a/gone.go
+++ /dev/null
@@ -1 +0,0 @@
-bye
\ No newline at end of file
`,
			oldPath: "gone.go", status: DeletedFile,
			lines: []Line{{Kind: Removed, Old: 1, Text: "bye"}},
		},
		{
			name: "pure rename",
			input: `diff --git a/old name.go b/new name.go
similarity index 100%
rename from old name.go
rename to new name.go
`,
			oldPath: "old name.go", newPath: "new name.go", status: Renamed,
		},
		{
			name: "binary",
			input: `diff --git a/a.png b/a.png
index 1111111..2222222 100644
Binary files a/a.png and b/a.png differ
`,
			oldPath: "a.png", newPath: "a.png", status: Modified, binary: true,
		},
		{
			name: "removed line that looks like a header",
			input: `diff --git a/x.md b/x.md
--- a/x.md
+++ b/x.md
@@ -1,2 +1,1 @@
--- not a header
 keep
`,
			oldPath: "x.md", newPath: "x.md", status: Modified,
			lines: []Line{
				{Kind: Removed, Old: 1, Text: "-- not a header"},
				{Kind: Context, Old: 2, New: 1, Text: "keep"},
			},
		},
		{
			name:    "path with spaces gets a trailing tab from git",
			input:   "diff --git a/a b.go b/a b.go\n--- a/a b.go\t\n+++ b/a b.go\t\n@@ -1 +1 @@\n-x\n+y\n",
			oldPath: "a b.go", newPath: "a b.go", status: Modified,
			lines: []Line{{Kind: Removed, Old: 1, Text: "x"}, {Kind: Added, New: 1, Text: "y"}},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			files, err := Parse(strings.NewReader(testCase.input))
			require.NoError(t, err)
			require.Len(t, files, 1)
			file := files[0]
			assert.Equal(t, testCase.oldPath, file.OldPath)
			assert.Equal(t, testCase.newPath, file.NewPath)
			assert.Equal(t, testCase.status, file.Status)
			assert.Equal(t, testCase.binary, file.Binary)
			assert.Equal(t, testCase.lines, file.Lines)
		})
	}
}

func TestParseSeveralFiles(t *testing.T) {
	input := `diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1 +1 @@
-a
+A
diff --git a/b.go b/b.go
--- a/b.go
+++ b/b.go
@@ -1 +1 @@
-b
+B
`
	files, err := Parse(strings.NewReader(input))
	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.Equal(t, "a.go", files[0].Path())
	assert.Equal(t, "b.go", files[1].Path())
	assert.Len(t, files[1].Lines, 2)
}

func TestParseOtherToolsDiffs(t *testing.T) {
	input := "--- old/a.txt\t2026-01-01\n+++ new/a.txt\t2026-01-02\n@@ -1,2 +1 @@\n-gone\n kept\n" +
		"--- /dev/null\n+++ b/b.txt\n@@ -0,0 +1 @@\n+fresh\n"
	files, err := Parse(strings.NewReader(input))
	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.Equal(t, "new/a.txt", files[0].Path())
	assert.Len(t, files[0].Lines, 2)
	assert.Equal(t, AddedFile, files[1].Status)
	assert.Equal(t, "b.txt", files[1].Path())
}

func TestParseRefuses(t *testing.T) {
	head := "diff --git a/x b/x\n--- a/x\n+++ b/x\n"
	for name, input := range map[string]string{
		"lines left out before":  head + "@@ -8,1 +8,1 @@\n-a\n+b\n",
		"lines left out between": head + "@@ -1,1 +1,1 @@\n-a\n+b\n@@ -9,1 +9,1 @@\n-a\n+b\n",
		"none around":            head + "@@ -5,0 +6 @@\n+b\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(input))
			assert.ErrorIs(t, err, ErrShort)
			assert.ErrorContains(t, err, "x: ")
		})
	}
	for name, input := range map[string]string{
		"a header that is none": head + "@@ what @@\n",
		"a line that is none":   head + "@@ -1,2 +1,2 @@\n a\nwhat\n",
		"cut off":               head + "@@ -1,2 +1,2 @@\n a\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(input))
			assert.Error(t, err)
			assert.NotErrorIs(t, err, ErrShort)
		})
	}
	files, err := Parse(strings.NewReader("no diff at all\n"))
	assert.NoError(t, err)
	assert.Empty(t, files)
	_, err = Parse(strings.NewReader(head + "@@ -1,1 +1,1 @@\n-a\n+b\n@@ -2,1 +2,1 @@\n-c\n+d\n"))
	assert.NoError(t, err, "a hunk that goes on where the last ended leaves nothing out")
}
