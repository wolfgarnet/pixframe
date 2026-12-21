package imagefs

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wolfgarnet/pixframe/shell"
)

// The container commands by default: Docker's.
const (
	DefaultContainers = "docker ps --format '{{json .}}'"
	DefaultExec       = "docker exec {container}"
	DefaultCopy       = "docker cp -L {container}:{path} -"
	DefaultInspect    = "docker inspect {container}"
	DefaultPut        = "docker cp -a - {container}:{folder}"
)

// ContainerCommands reach the engine's running containers. {container}
// is replaced by the container's name, or added at the end of a command
// without it; {path} by a path in the container.
type ContainerCommands struct {
	// List prints the running containers, as JSON: an object a line, or
	// an array. DefaultContainers by default.
	List string `json:"list,omitempty"`
	// Exec runs a command in a container, the command added at its end:
	// how a folder is listed. DefaultExec by default.
	Exec string `json:"exec,omitempty"`
	// Copy writes a file of a container as a tar to its output, a link
	// followed. DefaultCopy by default.
	Copy string `json:"copy,omitempty"`
	// Inspect prints a container's settings as JSON, its mounts among
	// them. DefaultInspect by default.
	Inspect string `json:"inspect,omitempty"`
	// Put unpacks a tar on its input into a folder of a container, the
	// files given to the container's user; {folder} is the folder.
	// DefaultPut by default.
	Put string `json:"put,omitempty"`
}

// Container is a running container, as the engine lists it.
type Container struct {
	ID     string
	Name   string
	Image  string
	Status string
	// Project and Service are a compose app's and its service's names,
	// from the container's labels; empty for a container compose didn't
	// make.
	Project string
	Service string
}

// Label names the container as the user knows it: a compose app's
// service as "project/service", else its name.
func (container Container) Label() string {
	if container.Service != "" {
		return container.Project + "/" + container.Service
	}
	return container.Name
}

// Mount is a folder mounted into a container: a volume, a folder of the
// host (bind) or memory (tmpfs).
type Mount struct {
	Destination string
	Source      string
	Kind        string
	ReadOnly    bool
}

// ErrNoLister says a container has neither find nor ls, so its folders
// can't be listed; its files can still be read by path.
var ErrNoLister = errors.New("the container has neither find nor ls to list its folders")

// Containers lists the running containers.
func (engine Engine) Containers(ctx context.Context) ([]Container, error) {
	output, problems, err := run(ctx, orDefault(engine.ContainerCommands.List, DefaultContainers), nil, nil)
	if err != nil {
		return nil, fmt.Errorf("listing containers%s: %w", said(problems), err)
	}
	containers, err := parseContainers(output)
	if err != nil {
		return nil, fmt.Errorf("listing containers: %w", err)
	}
	return containers, nil
}

// Live opens a running container, by its name or ID, to read its files
// as they are now. Nothing is run until asked for.
func (engine Engine) Live(container string) *Live {
	return &Live{commands: engine.ContainerCommands, container: container}
}

// run runs a command, its placeholders replaced and extra words added,
// and gives what it wrote, and the last of its errors.
func run(ctx context.Context, written string, replace map[string]string, extra []string) ([]byte, string, error) {
	words, err := commandWords(written, replace, extra)
	if err != nil {
		return nil, "", err
	}
	command := exec.CommandContext(ctx, words[0], words[1:]...)
	var problems bytes.Buffer
	command.Stderr = &problems
	output, err := command.Output()
	return output, problems.String(), err
}

// commandWords splits a command, replaces its placeholders, the
// container added at the end where it names none, and adds extra.
func commandWords(written string, replace map[string]string, extra []string) ([]string, error) {
	words, err := shell.Split(written)
	if err != nil {
		return nil, err
	}
	container, wanted := replace["{container}"]
	named := false
	for index, word := range words {
		for placeholder, value := range replace {
			if strings.Contains(word, placeholder) {
				word = strings.ReplaceAll(word, placeholder, value)
				named = named || placeholder == "{container}"
			}
		}
		words[index] = word
	}
	if wanted && !named {
		words = append(words, container)
	}
	return append(words, extra...), nil
}

// listedContainer is a container as an engine lists it: Docker writes
// its names and labels as text, Podman as an array and an object.
type listedContainer struct {
	ID     string `json:"ID"`
	Names  json.RawMessage
	Image  string
	Status string
	State  json.RawMessage
	Labels json.RawMessage
}

// parseContainers reads containers listed as JSON: an object a line, or
// an array.
func parseContainers(output []byte) ([]Container, error) {
	var all []listedContainer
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
			var one listedContainer
			if err := json.Unmarshal(line, &one); err != nil {
				return nil, fmt.Errorf("reading the list: %w", err)
			}
			all = append(all, one)
		}
		if err := lines.Err(); err != nil {
			return nil, fmt.Errorf("reading the list: %w", err)
		}
	}
	containers := make([]Container, 0, len(all))
	for _, one := range all {
		container := Container{ID: one.ID, Image: one.Image, Status: one.Status}
		var names []string
		if json.Unmarshal(one.Names, &names) != nil {
			names = strings.Split(rawText(one.Names), ",")
		}
		if len(names) > 0 {
			container.Name = strings.TrimPrefix(names[0], "/")
		}
		if container.Status == "" {
			container.Status = rawText(one.State)
		}
		labels := map[string]string{}
		if json.Unmarshal(one.Labels, &labels) != nil {
			for _, pair := range strings.Split(rawText(one.Labels), ",") {
				if key, value, ok := strings.Cut(pair, "="); ok {
					labels[key] = value
				}
			}
		}
		container.Project = labels["com.docker.compose.project"]
		container.Service = labels["com.docker.compose.service"]
		containers = append(containers, container)
	}
	return containers, nil
}

// lister is how a container's folders are listed, told by the first.
type lister int

const (
	unknownLister lister = iota
	findLister
	fullTimeLister
	oldBusyboxLister
	noLister
)

// findFormat writes an entry's kind, size, mode, owner by number and by
// name, time, link target and name, the name last as it may hold a tab,
// each entry ended by a zero byte as no name holds one.
const findFormat = `%y\t%s\t%m\t%U\t%G\t%u\t%g\t%T@\t%l\t%f\0`

// Live is a running container's files, read as they are asked for.
// Safe from any goroutine.
type Live struct {
	commands  ContainerCommands
	container string

	mutex  sync.Mutex
	lister lister
}

// Container is the container's name or ID, as it was opened.
func (live *Live) Container() string { return live.container }

// exec runs a command in the container.
func (live *Live) exec(ctx context.Context, command ...string) ([]byte, string, error) {
	return run(ctx, orDefault(live.commands.Exec, DefaultExec), map[string]string{"{container}": live.container}, command)
}

// List lists a folder of the container, by its path from the root, by
// name. The first listing tells which way the container can be listed:
// GNU find, ls with full times (GNU's, and busybox's since 1.3x), or an
// older busybox's ls -e.
func (live *Live) List(ctx context.Context, folder string) ([]*Entry, error) {
	folder = cleanName(folder)
	live.mutex.Lock()
	known := live.lister
	live.mutex.Unlock()
	ways := []lister{known}
	if known == unknownLister {
		ways = []lister{findLister, fullTimeLister, oldBusyboxLister}
	}
	var lastErr error
	for _, way := range ways {
		if way == noLister {
			return nil, fmt.Errorf("listing /%s: %w", strings.TrimPrefix(folder, "."), ErrNoLister)
		}
		entries, err := live.listWith(ctx, way, folder)
		if err == nil {
			live.mutex.Lock()
			live.lister = way
			live.mutex.Unlock()
			sortEntries(entries)
			return entries, nil
		}
		var missing errWayMissing
		if !errors.As(err, &missing) || known != unknownLister {
			return nil, err
		}
		lastErr = err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	live.mutex.Lock()
	live.lister = noLister
	live.mutex.Unlock()
	return nil, fmt.Errorf("listing /%s: %w (%w)", strings.TrimPrefix(folder, "."), ErrNoLister, lastErr)
}

func sortEntries(entries []*Entry) {
	slices.SortFunc(entries, func(left *Entry, right *Entry) int { return strings.Compare(left.Path, right.Path) })
}

// errWayMissing says a way to list isn't in the container, or can't
// write what is asked: the next is tried.
type errWayMissing struct{ problem string }

func (missing errWayMissing) Error() string { return missing.problem }

// listWith lists a folder one way.
func (live *Live) listWith(ctx context.Context, way lister, folder string) ([]*Entry, error) {
	// A trailing slash lists what a link to a folder points to.
	target := "/" + strings.TrimPrefix(folder, ".")
	if target != "/" {
		target += "/"
	}
	var command []string
	switch way {
	case findLister:
		command = []string{"find", target, "-mindepth", "1", "-maxdepth", "1", "-printf", findFormat}
	case fullTimeLister:
		command = []string{"ls", "-lnA", "--full-time", target}
	case oldBusyboxLister:
		command = []string{"ls", "-lnAe", target}
	}
	output, problems, err := live.exec(ctx, command...)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if wayMissing(way, problems) {
			return nil, errWayMissing{problem: strings.TrimSpace(said(problems))}
		}
		return nil, fmt.Errorf("listing %s%s: %w", target, said(problems), err)
	}
	if way == findLister {
		return parseFind(output, folder)
	}
	return parseList(output, folder, way == oldBusyboxLister)
}

// wayMissing says whether a listing failed as the way isn't there, or
// can't take its options, rather than for the folder.
func wayMissing(way lister, problems string) bool {
	lower := strings.ToLower(problems)
	for _, sign := range []string{"executable file not found", "not found in $path", "no such file or directory: unknown",
		"unrecognized", "unknown option", "invalid option", "unknown predicate", "illegal option", "applet not found"} {
		if strings.Contains(lower, sign) {
			return true
		}
	}
	// busybox's find says only "find: -printf: …" of an option it lacks.
	return way == findLister && strings.Contains(lower, "printf")
}

// parseFind reads what findFormat wrote.
func parseFind(output []byte, folder string) ([]*Entry, error) {
	var entries []*Entry
	for _, record := range bytes.Split(output, []byte{0}) {
		if len(bytes.TrimSpace(record)) == 0 {
			continue
		}
		fields := strings.SplitN(strings.TrimPrefix(string(record), "\n"), "\t", 10)
		if len(fields) != 10 {
			return nil, fmt.Errorf("listing /%s: %q read as no entry", strings.TrimPrefix(folder, "."), record)
		}
		size, _ := strconv.ParseInt(fields[1], 10, 64)
		permissions, err := strconv.ParseUint(fields[2], 8, 32)
		if err != nil {
			return nil, fmt.Errorf("listing /%s: the mode %q: %w", strings.TrimPrefix(folder, "."), fields[2], err)
		}
		uid, _ := strconv.Atoi(fields[3])
		gid, _ := strconv.Atoi(fields[4])
		entry := &Entry{Path: path.Join(folder, fields[9]), Size: size, UID: uid, GID: gid,
			User: fields[5], Group: fields[6], Modified: unixTime(fields[7]), Target: fields[8]}
		entry.Kind, entry.Mode = findKind(fields[0]), modeBits(permissions)
		entry.Mode |= entry.typeBits()
		if entry.Kind != File {
			entry.Size = 0
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// findKind is a kind as find's %y writes it.
func findKind(letter string) Kind {
	switch letter {
	case "d":
		return Folder
	case "l":
		return Symlink
	case "b", "c":
		return Device
	case "p", "s":
		return Pipe
	}
	return File
}

// modeBits are permissions in octal as fs's mode: setuid, setgid and
// sticky its own bits.
func modeBits(octal uint64) fs.FileMode {
	mode := fs.FileMode(octal & 0o777)
	if octal&0o4000 != 0 {
		mode |= fs.ModeSetuid
	}
	if octal&0o2000 != 0 {
		mode |= fs.ModeSetgid
	}
	if octal&0o1000 != 0 {
		mode |= fs.ModeSticky
	}
	return mode
}

// unixTime is seconds since 1970, with a fraction, as a time.
func unixTime(text string) time.Time {
	whole, fraction, _ := strings.Cut(text, ".")
	seconds, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return time.Time{}
	}
	fraction = (fraction + "000000000")[:9]
	nanoseconds, _ := strconv.ParseInt(fraction, 10, 64)
	return time.Unix(seconds, nanoseconds).UTC()
}

// parseList reads `ls -lnA` with full times: three words of date
// (2026-12-14 16:56:12.000000000 +0000, busybox's without the
// fraction), or an older busybox's five (Thu Dec 14 16:56:12 2026). The name is the rest of the line, a link's target
// after " -> ".
func parseList(output []byte, folder string, busybox bool) ([]*Entry, error) {
	dateWords, layout := 3, "2006-01-02 15:04:05.999999999 -0700"
	if busybox {
		dateWords, layout = 5, "Mon Jan _2 15:04:05 2006"
	}
	var entries []*Entry
	for _, line := range strings.Split(string(output), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "total ") {
			continue
		}
		// mode, links, owner, group, size; a device's size is two words,
		// "1, 3".
		words, rest := cutWords(line, 5)
		if len(words) < 5 || len(words[0]) < 10 {
			return nil, fmt.Errorf("listing /%s: %q read as no entry", strings.TrimPrefix(folder, "."), line)
		}
		var size int64
		if strings.HasSuffix(words[4], ",") {
			_, rest = cutWords(rest, 1)
		} else {
			size, _ = strconv.ParseInt(words[4], 10, 64)
		}
		dates, name := cutWords(rest, dateWords)
		modified, err := time.Parse(layout, strings.Join(dates, " "))
		if err != nil {
			// busybox pads the day with a space, which the words lost.
			modified, _ = time.Parse("Mon Jan 2 15:04:05 2006", strings.Join(dates, " "))
		}
		uid, _ := strconv.Atoi(words[2])
		gid, _ := strconv.Atoi(words[3])
		entry := &Entry{Size: size, UID: uid, GID: gid, Modified: modified.UTC()}
		entry.Kind, entry.Mode = listMode(words[0])
		if entry.Kind == Symlink {
			name, entry.Target, _ = strings.Cut(name, " -> ")
		}
		entry.Path = path.Join(folder, name)
		if entry.Kind != File {
			entry.Size = 0
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// cutWords takes the first count words of a line, and gives the rest
// with its spaces kept.
func cutWords(line string, count int) ([]string, string) {
	var words []string
	rest := strings.TrimLeft(line, " ")
	for len(words) < count && rest != "" {
		word, after, _ := strings.Cut(rest, " ")
		words = append(words, word)
		rest = strings.TrimLeft(after, " ")
	}
	return words, rest
}

// listMode reads ls's "drwxr-sr-x" as a kind and a mode.
func listMode(text string) (Kind, fs.FileMode) {
	kind := File
	switch text[0] {
	case 'd':
		kind = Folder
	case 'l':
		kind = Symlink
	case 'b', 'c':
		kind = Device
	case 'p', 's':
		kind = Pipe
	}
	var mode fs.FileMode
	for index, allowed := range "rwxrwxrwx" {
		character := rune(text[1+index])
		if character == allowed || character == 's' || character == 't' {
			mode |= 1 << (8 - index)
		}
		switch {
		case index == 2 && (character == 's' || character == 'S'):
			mode |= fs.ModeSetuid
		case index == 5 && (character == 's' || character == 'S'):
			mode |= fs.ModeSetgid
		case index == 8 && (character == 't' || character == 'T'):
			mode |= fs.ModeSticky
		}
	}
	entry := Entry{Kind: kind}
	return kind, mode | entry.typeBits()
}

// Read reads a file of the container, a link followed, through the
// engine's copy, which needs nothing in the container. Close the reader
// to stop the copy; reading it to its end, the entry says what the file
// is.
func (live *Live) Read(ctx context.Context, name string) (*Entry, io.ReadCloser, error) {
	name = cleanName(name)
	words, err := commandWords(orDefault(live.commands.Copy, DefaultCopy),
		map[string]string{"{container}": live.container, "{path}": "/" + strings.TrimPrefix(name, ".")}, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("reading /%s: %w", name, err)
	}
	copying, cancel := context.WithCancel(ctx)
	command := exec.CommandContext(copying, words[0], words[1:]...)
	command.WaitDelay = time.Second
	reading := &copied{command: command, cancel: cancel, name: name}
	command.Stderr = &reading.problems
	output, err := command.StdoutPipe()
	if err == nil {
		err = command.Start()
	}
	if err != nil {
		cancel()
		return nil, nil, fmt.Errorf("reading /%s: %w", name, err)
	}
	archive := tar.NewReader(output)
	header, err := archive.Next()
	if err != nil {
		// The copy wrote no file: what it said is why.
		io.Copy(io.Discard, output)
		waited := reading.wait()
		reading.Close()
		if waited != nil {
			return nil, nil, waited
		}
		return nil, nil, fmt.Errorf("reading /%s: %w", name, err)
	}
	entry := &Entry{Path: name, Size: header.Size, Mode: header.FileInfo().Mode(), UID: header.Uid, GID: header.Gid,
		User: header.Uname, Group: header.Gname, Modified: header.ModTime.UTC(), Target: header.Linkname}
	switch header.Typeflag {
	case tar.TypeReg:
		entry.Kind = File
	case tar.TypeDir:
		reading.Close()
		return nil, nil, fmt.Errorf("reading /%s: it is a folder: %w", name, fs.ErrInvalid)
	default:
		reading.Close()
		return nil, nil, fmt.Errorf("reading /%s: it is no file: %w", name, fs.ErrInvalid)
	}
	reading.reader = archive
	return entry, reading, nil
}

// Put writes a file into a folder of the container, through the
// engine's put, which needs nothing in the container: a tar of the one
// file, by name, mode 0644, of size bytes read from content, made here.
// A file by the name is replaced; the engine refuses a folder by it.
// Content shorter or longer than size fails, the engine stopped.
func (live *Live) Put(ctx context.Context, folder string, name string, content io.Reader, size int64, modified time.Time) error {
	folder = cleanName(folder)
	target := "/" + path.Join(strings.TrimPrefix(folder, "."), name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return fmt.Errorf("putting %q: %w", name, fs.ErrInvalid)
	}
	words, err := commandWords(orDefault(live.commands.Put, DefaultPut),
		map[string]string{"{container}": live.container, "{folder}": "/" + strings.TrimPrefix(folder, ".")}, nil)
	if err != nil {
		return fmt.Errorf("putting %s: %w", target, err)
	}
	putting, cancel := context.WithCancel(ctx)
	defer cancel()
	reader, writer := io.Pipe()
	written := make(chan error, 1)
	go func() {
		err := writeOne(writer, name, content, size, modified)
		if err != nil {
			// The engine is stopped before the tar ends, so it isn't
			// taken whole.
			cancel()
		}
		writer.CloseWithError(err)
		written <- err
	}()
	command := exec.CommandContext(putting, words[0], words[1:]...)
	command.WaitDelay = time.Second
	command.Stdin = reader
	var problems bytes.Buffer
	command.Stderr = &problems
	err = command.Run()
	reader.Close()
	// The engine that stopped reading says why better than the closed
	// pipe the tar was written to.
	if writeErr := <-written; writeErr != nil && (err == nil || !errors.Is(writeErr, io.ErrClosedPipe)) {
		return fmt.Errorf("putting %s: %w", target, writeErr)
	}
	if err != nil {
		return fmt.Errorf("putting %s%s: %w", target, said(problems.String()), err)
	}
	return nil
}

// writeOne writes a tar of one file: its name, mode 0644, size bytes of
// content, made then; content shorter or longer than size fails.
func writeOne(writer io.Writer, name string, content io.Reader, size int64, modified time.Time) error {
	archive := tar.NewWriter(writer)
	header := &tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o644, Size: size, ModTime: modified, Format: tar.FormatPAX}
	if err := archive.WriteHeader(header); err != nil {
		return fmt.Errorf("writing %s's tar: %w", name, err)
	}
	if _, err := io.CopyN(archive, content, size); err != nil {
		return fmt.Errorf("reading %s: %w", name, err)
	}
	if extra, _ := io.CopyN(io.Discard, content, 1); extra > 0 {
		return fmt.Errorf("reading %s: it grew while it was read: %w", name, fs.ErrInvalid)
	}
	if err := archive.Close(); err != nil {
		return fmt.Errorf("writing %s's tar: %w", name, err)
	}
	return nil
}

// copied is a file as the engine's copy writes it.
type copied struct {
	command  *exec.Cmd
	cancel   context.CancelFunc
	reader   io.Reader
	name     string
	problems bytes.Buffer
	waited   bool
	failed   error
}

func (file *copied) Read(buffer []byte) (int, error) {
	read, err := file.reader.Read(buffer)
	if errors.Is(err, io.EOF) {
		if failed := file.wait(); failed != nil {
			return read, failed
		}
	}
	return read, err
}

// wait waits for the copy, once; it fails with what the engine said.
func (file *copied) wait() error {
	if !file.waited {
		file.waited = true
		if err := file.command.Wait(); err != nil && file.failed == nil {
			file.failed = fmt.Errorf("reading /%s%s: %w", file.name, said(file.problems.String()), err)
		}
	}
	return file.failed
}

// Close stops the copy, read to its end or not.
func (file *copied) Close() error {
	if !file.waited {
		file.cancel()
		file.waited = true
		file.command.Wait()
	}
	file.cancel()
	return nil
}

// Inspected is what the engine says of a container that is read here:
// who it runs as, where, and what is mounted into it.
type Inspected struct {
	// User is who the container runs as, and so who exec runs as: a
	// name or a number, maybe with ":group"; "" for root.
	User string
	// WorkingDir is the folder exec starts in, "" for the root.
	WorkingDir string
	// Mounts are by where they are in the container.
	Mounts []Mount
}

// inspected is inspect's JSON, what is read of it.
type inspected struct {
	Config struct {
		User       string
		WorkingDir string
	}
	Mounts []struct {
		Type        string
		Source      string
		Destination string
		RW          bool
	}
}

// Inspect says who the container runs as, where, and its mounts.
func (live *Live) Inspect(ctx context.Context) (Inspected, error) {
	output, problems, err := run(ctx, orDefault(live.commands.Inspect, DefaultInspect),
		map[string]string{"{container}": live.container}, nil)
	if err != nil {
		return Inspected{}, fmt.Errorf("inspecting %s%s: %w", live.container, said(problems), err)
	}
	var all []inspected
	if err := json.Unmarshal(output, &all); err != nil {
		return Inspected{}, fmt.Errorf("inspecting %s: %w", live.container, err)
	}
	var result Inspected
	for _, one := range all {
		result.User, result.WorkingDir = one.Config.User, one.Config.WorkingDir
		for _, mount := range one.Mounts {
			result.Mounts = append(result.Mounts, Mount{Destination: cleanName(mount.Destination), Source: mount.Source,
				Kind: mount.Type, ReadOnly: !mount.RW})
		}
	}
	slices.SortFunc(result.Mounts, func(left Mount, right Mount) int { return strings.Compare(left.Destination, right.Destination) })
	return result, nil
}

// Mounts are the folders mounted into the container, by where they are
// in it.
func (live *Live) Mounts(ctx context.Context) ([]Mount, error) {
	result, err := live.Inspect(ctx)
	return result.Mounts, err
}
