package imagefs

import (
	"bufio"
	"bytes"
	"strconv"
	"strings"
)

// Regular users' IDs, as Linux distributions give them: below are the
// system's, above is nobody.
const (
	firstRegularID = 1000
	lastRegularID  = 65533
)

// HomeFolder is the home of the user an image or a container runs as,
// as its /etc/passwd gives it: user is a name or a number, maybe with
// ":group". For root, or no user, it is the only regular user's home
// when there is one, else root's. "" when passwd doesn't say.
func HomeFolder(passwd []byte, user string) string {
	name, _, _ := strings.Cut(strings.TrimSpace(user), ":")
	type account struct {
		name string
		id   int
		home string
	}
	var accounts []account
	lines := bufio.NewScanner(bytes.NewReader(passwd))
	for lines.Scan() {
		fields := strings.Split(lines.Text(), ":")
		if len(fields) < 7 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		id, err := strconv.Atoi(fields[2])
		if err != nil {
			continue
		}
		accounts = append(accounts, account{name: fields[0], id: id, home: fields[5]})
	}
	root := name == "" || name == "root" || name == "0"
	var regular []account
	rootHome := ""
	for _, one := range accounts {
		if !root && (one.name == name || strconv.Itoa(one.id) == name) {
			return one.home
		}
		if one.id == 0 && rootHome == "" {
			rootHome = one.home
		}
		if one.id >= firstRegularID && one.id <= lastRegularID && one.home != "/" && one.home != "/nonexistent" {
			regular = append(regular, one)
		}
	}
	if !root {
		return ""
	}
	if len(regular) == 1 {
		return regular[0].home
	}
	return rootHome
}
