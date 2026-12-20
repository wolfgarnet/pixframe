package shell

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplit(t *testing.T) {
	cases := []struct {
		command string
		words   []string
	}{
		{"docker image ls", []string{"docker", "image", "ls"}},
		{"docker image ls --format '{{json .}}'", []string{"docker", "image", "ls", "--format", "{{json .}}"}},
		{`podman  save "my image"`, []string{"podman", "save", "my image"}},
		{`a 'b'"c" ''`, []string{"a", "bc", ""}},
		{"\ttool\t", []string{"tool"}},
	}
	for _, test := range cases {
		t.Run(test.command, func(t *testing.T) {
			words, err := Split(test.command)
			require.NoError(t, err)
			assert.Equal(t, test.words, words)
		})
	}
	for _, broken := range []string{"", "  ", "docker 'save"} {
		_, err := Split(broken)
		assert.Error(t, err, broken)
	}
}
