package imagefs

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// The engine's commands by default: Docker's.
const (
	DefaultList = "docker image ls --format '{{json .}}'"
	DefaultSave = "docker save {image}"
)

// Engine reaches a local Docker or Podman through its command line, so
// Podman, a remote context or a wrapper work by changing the commands.
// A command is split into words as a shell does, '…' and "…" kept
// together, and run without a shell.
type Engine struct {
	// List prints the local images, as JSON: an object a line, or an
	// array. DefaultList by default.
	List string `json:"list,omitempty"`
	// Save writes an image as an archive to its output, {image} replaced
	// by the image's reference, or the reference added at the end when
	// the command has no {image}. DefaultSave by default.
	Save string `json:"save,omitempty"`
}

// Local is an image the engine has.
type Local struct {
	Repository string
	Tag        string
	ID         string
	// Created says when it was made, as the engine says it.
	Created string
	// Size is as the engine says it; Bytes is that read as a number, 0
	// when it can't be.
	Size  string
	Bytes int64
}

// Reference names the image to the engine: repository:tag, or the ID
// for an image with no name.
func (local Local) Reference() string {
	if local.Repository == "" || local.Repository == "<none>" {
		return local.ID
	}
	if local.Tag == "" || local.Tag == "<none>" {
		return local.Repository
	}
	return local.Repository + ":" + local.Tag
}

// Images lists the images the engine has.
func (engine Engine) Images(ctx context.Context) ([]Local, error) {
	words, err := splitCommand(orDefault(engine.List, DefaultList))
	if err != nil {
		return nil, fmt.Errorf("listing images: %w", err)
	}
	command := exec.CommandContext(ctx, words[0], words[1:]...)
	var problems bytes.Buffer
	command.Stderr = &problems
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("listing images%s: %w", said(problems.String()), err)
	}
	images, err := parseImages(output)
	if err != nil {
		return nil, fmt.Errorf("listing images: %w", err)
	}
	return images, nil
}

// Saving starts the engine writing an image; what it writes is read from
// what Saving gives back, as it comes. Closing it waits for the command,
// stopping it if it wasn't read to the end, and says why it failed.
func (engine Engine) Saving(ctx context.Context, reference string) (io.ReadCloser, error) {
	words, err := splitCommand(orDefault(engine.Save, DefaultSave))
	if err != nil {
		return nil, fmt.Errorf("saving %s: %w", reference, err)
	}
	named := false
	for index, word := range words {
		if strings.Contains(word, "{image}") {
			words[index] = strings.ReplaceAll(word, "{image}", reference)
			named = true
		}
	}
	if !named {
		words = append(words, reference)
	}
	command := exec.CommandContext(ctx, words[0], words[1:]...)
	// A child the command started may hold the output open: don't wait
	// for it for ever once the command is stopped.
	command.WaitDelay = time.Second
	saving := &saving{command: command, reference: reference}
	command.Stderr = &saving.problems
	saving.output, err = command.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("saving %s: %w", reference, err)
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("saving %s: %w", reference, err)
	}
	return saving, nil
}

// saving is an image as the engine writes it.
type saving struct {
	command   *exec.Cmd
	reference string
	output    io.ReadCloser
	problems  bytes.Buffer
	// ended says the output was read to its end, and waited says the
	// command was waited for, failed the error it ended with.
	ended  bool
	waited bool
	failed error
}

// Read reads what the command writes. At the end, a command that failed
// is an error, not the end, so what was read isn't taken for the image.
func (image *saving) Read(buffer []byte) (int, error) {
	read, err := image.output.Read(buffer)
	if errors.Is(err, io.EOF) {
		image.ended = true
		if failed := image.wait(); failed != nil {
			return read, failed
		}
	}
	return read, err
}

// wait waits for the command, once.
func (image *saving) wait() error {
	if !image.waited {
		image.waited = true
		if err := image.command.Wait(); err != nil {
			image.failed = fmt.Errorf("saving %s%s: %w", image.reference, said(image.problems.String()), err)
		}
	}
	return image.failed
}

// Close waits for the command; one not read to the end is stopped, as it
// would wait for ever to write the rest, and is no failure.
func (image *saving) Close() error {
	if !image.ended && !image.waited {
		image.command.Process.Kill()
		image.wait()
		return nil
	}
	return image.wait()
}

// said is what a command wrote to its error output, as a part of an
// error's message: its last line, which says what went wrong.
func said(problems string) string {
	lines := strings.Split(strings.TrimSpace(problems), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if last == "" {
		return ""
	}
	return ": " + last
}

// orDefault is the first of two strings that isn't empty.
func orDefault(given string, otherwise string) string {
	if strings.TrimSpace(given) == "" {
		return otherwise
	}
	return given
}

// splitCommand splits a command into words as a shell does: spaces part
// them, and '…' or "…" keep spaces in.
func splitCommand(command string) ([]string, error) {
	var words []string
	var word strings.Builder
	quote := rune(0)
	inWord := false
	for _, character := range command {
		switch {
		case quote != 0 && character == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(character)
		case character == '\'' || character == '"':
			quote, inWord = character, true
		case character == ' ' || character == '\t':
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(character)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("command %q: a quote isn't closed", command)
	}
	if inWord {
		words = append(words, word.String())
	}
	if len(words) == 0 {
		return nil, errors.New("no command")
	}
	return words, nil
}

// listed is an image as an engine lists it. Docker and Podman name the
// fields alike, but for case, which JSON's matching ignores; Podman's
// size is a number, Docker's a string.
type listed struct {
	Repository   string
	Repositories []string `json:"Names"`
	Tag          string
	ID           string
	CreatedSince string
	CreatedAt    json.RawMessage
	Size         json.RawMessage
}

// parseImages reads images listed as JSON: an object a line, or an
// array.
func parseImages(output []byte) ([]Local, error) {
	var all []listed
	trimmed := bytes.TrimSpace(output)
	if bytes.HasPrefix(trimmed, []byte("[")) {
		if err := json.Unmarshal(trimmed, &all); err != nil {
			return nil, fmt.Errorf("reading the list: %w", err)
		}
	} else {
		lines := bufio.NewScanner(bytes.NewReader(trimmed))
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			line := bytes.TrimSpace(lines.Bytes())
			if len(line) == 0 {
				continue
			}
			var one listed
			if err := json.Unmarshal(line, &one); err != nil {
				return nil, fmt.Errorf("reading the list: %w", err)
			}
			all = append(all, one)
		}
		if err := lines.Err(); err != nil {
			return nil, fmt.Errorf("reading the list: %w", err)
		}
	}
	images := make([]Local, 0, len(all))
	for _, one := range all {
		local := Local{Repository: one.Repository, Tag: one.Tag, ID: one.ID, Created: one.CreatedSince}
		if local.Repository == "" && len(one.Repositories) > 0 {
			// Podman's array names an image "repository:tag".
			name := one.Repositories[0]
			if colon := strings.LastIndex(name, ":"); colon > strings.LastIndex(name, "/") {
				local.Repository, local.Tag = name[:colon], name[colon+1:]
			} else {
				local.Repository = name
			}
		}
		if local.Created == "" {
			local.Created = rawText(one.CreatedAt)
		}
		local.Size = rawText(one.Size)
		local.Bytes = parseSize(local.Size)
		if number, err := strconv.ParseInt(local.Size, 10, 64); err == nil {
			local.Size = sizeText(number)
		}
		images = append(images, local)
	}
	return images, nil
}

// rawText is a JSON string's text, or a number's digits.
func rawText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	return strings.TrimSpace(string(raw))
}

// sizeUnits are the units an engine writes sizes in, as Docker does: in
// thousands, not 1024s.
var sizeUnits = []struct {
	suffix string
	bytes  float64
}{
	{"kib", 1 << 10}, {"mib", 1 << 20}, {"gib", 1 << 30}, {"tib", 1 << 40},
	{"kb", 1e3}, {"mb", 1e6}, {"gb", 1e9}, {"tb", 1e12}, {"b", 1},
}

// parseSize reads a size as "77.9MB", "5.85 MB" or "1234"; 0 for one it
// can't.
func parseSize(size string) int64 {
	size = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(size), " ", ""))
	for _, unit := range sizeUnits {
		if number, found := strings.CutSuffix(size, unit.suffix); found {
			value, err := strconv.ParseFloat(number, 64)
			if err != nil {
				return 0
			}
			return int64(value * unit.bytes)
		}
	}
	value, err := strconv.ParseInt(size, 10, 64)
	if err != nil {
		return 0
	}
	return value
}

// sizeText writes a number of bytes as Docker does.
func sizeText(bytes int64) string {
	switch {
	case bytes >= 1e9:
		return strconv.FormatFloat(float64(bytes)/1e9, 'f', 3, 64) + "GB"
	case bytes >= 1e6:
		return strconv.FormatFloat(float64(bytes)/1e6, 'f', 1, 64) + "MB"
	case bytes >= 1e3:
		return strconv.FormatFloat(float64(bytes)/1e3, 'f', 1, 64) + "kB"
	}
	return strconv.FormatInt(bytes, 10) + "B"
}
