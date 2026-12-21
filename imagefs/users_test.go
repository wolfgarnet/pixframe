package imagefs

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHomeFolder(t *testing.T) {
	const one = `root:x:0:0:root:/root:/bin/bash
daemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin
nobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin
dev:x:1000:1000::/home/dev:/bin/bash
`
	const two = one + "sam:x:1001:1001::/home/sam:/bin/bash\n"
	tests := []struct {
		name   string
		passwd string
		user   string
		home   string
	}{
		{"the user by name", two, "sam", "/home/sam"},
		{"the user by number", two, "1001", "/home/sam"},
		{"the user with a group", two, "sam:staff", "/home/sam"},
		{"a system user", two, "daemon", "/usr/sbin"},
		{"root, the only regular user", one, "", "/home/dev"},
		{"root named, the only regular user", one, "root", "/home/dev"},
		{"root, two regular users", two, "0", "/root"},
		{"a user not there", two, "ghost", ""},
		{"no passwd", "", "", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.home, HomeFolder([]byte(test.passwd), test.user))
		})
	}
}
