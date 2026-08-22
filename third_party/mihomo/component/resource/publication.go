package resource

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
)

var (
	ErrPublicationTargetChanged = errors.New("resource publication target changed")
	ErrPublicationClosed        = errors.New("resource publication is closed")
	ErrPublicationFailed        = errors.New("resource publication has failed")
)

// All writers using Publication share this lock. Filesystems do not provide a
// portable compare-and-rename operation: uncoordinated external writers can
// still race a final check and rename. Control-plane writers must use the same
// publication owner, including runtime refreshes, to obtain serialization.

// PublicationTarget is an immutable version captured by the original shared
// read, or before a request for replacement data starts. Preparing later must
// use that version, rather than silently accepting a newer preparation-era file.
// The zero value is invalid. Targets must be regular files or absent, and their
// parent directories must already exist.
type PublicationTarget struct {
	path, parent     string
	anchor, relative string
	missing          []string
	parentInfo, info os.FileInfo
	valid            bool
	exists           bool
	hash             [32]byte
}

func (t PublicationTarget) Path() string { return t.path }
func (t PublicationTarget) Exists() bool { return t.exists }
func (t PublicationTarget) Mode() os.FileMode {
	if t.info != nil {
		return t.info.Mode()
	}
	return 0
}
func (t PublicationTarget) ModTime() time.Time {
	if t.info != nil {
		return t.info.ModTime()
	}
	return time.Time{}
}

// ReadPublicationTarget reads through an anchored directory and one opened
// file, checking the directory and file identities again after reading. It does
// not repair, touch, create, or otherwise publish a shared resource.
func ReadPublicationTarget(path string) (PublicationTarget, []byte, error) {
	return readPublicationTarget(path, false)
}

// ReadPublicationTargetWithParents additionally captures a cold directory plan.
// No directory is created until the transaction's first visible commit phase.
func ReadPublicationTargetWithParents(path string) (PublicationTarget, []byte, error) {
	return readPublicationTarget(path, true)
}

func readPublicationTarget(path string, allowMissingParents bool) (PublicationTarget, []byte, error) {
	var target PublicationTarget
	abs, err := filepath.Abs(path)
	if err != nil {
		return target, nil, err
	}
	target.path = filepath.Clean(abs)
	desired := filepath.Dir(target.path)
	ancestor := desired
	for {
		_, statErr := os.Stat(ancestor)
		if statErr == nil {
			break
		}
		if !os.IsNotExist(statErr) {
			return target, nil, statErr
		}
		if !allowMissingParents {
			return target, nil, statErr
		}
		next := filepath.Dir(ancestor)
		if next == ancestor {
			return target, nil, statErr
		}
		target.missing = append([]string{filepath.Base(ancestor)}, target.missing...)
		ancestor = next
	}
	target.anchor, err = filepath.EvalSymlinks(ancestor)
	if err != nil {
		return target, nil, err
	}
	target.parent = filepath.Join(append([]string{target.anchor}, target.missing...)...)
	target.relative = filepath.Join(append(append([]string{}, target.missing...), filepath.Base(target.path))...)
	root, err := os.OpenRoot(target.anchor)
	if err != nil {
		return target, nil, err
	}
	defer root.Close()
	target.parentInfo, err = root.Stat(".")
	if err != nil {
		return target, nil, err
	}
	if err := target.checkParent(); err != nil {
		return target, nil, err
	}
	version, data, err := readPublicationFile(root, target.relative)
	if err != nil {
		return target, nil, err
	}
	if err := target.checkParent(); err != nil {
		return target, nil, err
	}
	target.exists, target.info, target.hash = version.exists, version.info, version.hash
	target.valid = true
	return target, data, nil
}

func (t PublicationTarget) checkParent() error {
	if len(t.missing) > 0 {
		parent, err := filepath.EvalSymlinks(filepath.Join(filepath.Dir(t.path), strings.Repeat("../", len(t.missing))))
		info, statErr := os.Stat(t.anchor)
		if err != nil || statErr != nil || parent != t.anchor || !os.SameFile(t.parentInfo, info) {
			return fmt.Errorf("%w: ancestor of %s", ErrPublicationTargetChanged, t.path)
		}
		_, err = os.Lstat(filepath.Join(t.anchor, t.missing[0]))
		if !os.IsNotExist(err) {
			return fmt.Errorf("%w: missing parent of %s", ErrPublicationTargetChanged, t.path)
		}
		return nil
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(t.path))
	if err != nil {
		return fmt.Errorf("%w: parent of %s: %v", ErrPublicationTargetChanged, t.path, err)
	}
	info, err := os.Stat(parent)
	if err != nil || parent != t.parent || !os.SameFile(t.parentInfo, info) {
		return fmt.Errorf("%w: parent of %s", ErrPublicationTargetChanged, t.path)
	}
	return nil
}

type publicationFileVersion struct {
	exists bool
	info   os.FileInfo
	hash   [32]byte
}

func readPublicationFile(root *os.Root, name string) (publicationFileVersion, []byte, error) {
	var version publicationFileVersion
	info, err := root.Lstat(name)
	if os.IsNotExist(err) {
		return version, nil, nil
	}
	if err != nil {
		return version, nil, err
	}
	if !info.Mode().IsRegular() {
		return version, nil, fmt.Errorf("publication target must be a regular file: %s", name)
	}
	file, err := root.Open(name)
	if err != nil {
		return version, nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return version, nil, err
	}
	if !samePublicationInfo(info, opened) {
		return version, nil, fmt.Errorf("%w: %s", ErrPublicationTargetChanged, name)
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return version, nil, err
	}
	afterOpen, err := file.Stat()
	if err != nil {
		return version, nil, err
	}
	afterPath, err := root.Lstat(name)
	if err != nil || !samePublicationInfo(opened, afterOpen) || !samePublicationInfo(afterOpen, afterPath) || int64(len(data)) != afterOpen.Size() {
		return version, nil, fmt.Errorf("%w: %s", ErrPublicationTargetChanged, name)
	}
	version.exists, version.info, version.hash = true, afterPath, sha256.Sum256(data)
	return version, data, nil
}

func samePublicationInfo(a, b os.FileInfo) bool {
	return a != nil && b != nil && a.Mode().IsRegular() && b.Mode().IsRegular() &&
		os.SameFile(a, b) && a.Mode() == b.Mode() && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func (v publicationFileVersion) same(other publicationFileVersion) bool {
	return v.exists == other.exists && (!v.exists || (samePublicationInfo(v.info, other.info) && v.hash == other.hash))
}

func (t PublicationTarget) fileVersion() publicationFileVersion {
	return publicationFileVersion{exists: t.exists, info: t.info, hash: t.hash}
}

type publicationStage struct {
	name     string
	version  publicationFileVersion
	retained bool
}

type publicationEntry struct {
	target      PublicationTarget
	root        *os.Root
	next, old   publicationStage
	postimage   publicationFileVersion
	write       bool
	written     bool
	parentReady bool
	parents     []publicationDirectory
}

type publicationDirectory struct {
	root *os.Root
	name string
	info os.FileInfo
}

// Publication owns only its private next/recovery files. Prepare never writes
// or changes timestamps at final paths. Commit checks the entire file plan
// before the first visible replacement. A partial failure only restores files
// that still match this transaction's actual postimages, preserving newer data.
// Visibility across multiple files is not atomic to independent file watchers;
// a configuration owner must admit the new configuration only after Commit.
type Publication struct {
	mu          sync.Mutex
	entries     []*publicationEntry
	committed   bool
	failed      bool
	closed      bool
	closeErr    error
	directories []publicationDirectory
}

func NewPublication() *Publication { return &Publication{} }

// PublicationHooks joins other control-plane effects to the same serialized
// owner. Hooks must not reenter this or another Publication. Validate runs after
// all file preconditions pass, before an authority change. BeforeVisible can
// begin that change and return its end function, which runs on success or failure
// after any rollback. ApplyEffects must make its own failure atomic; file
// rollback cannot undo partially applied external effects. Finalize cannot fail
// and admits ownership only after files and effects have succeeded.
type PublicationHooks struct {
	Validate      func() error
	BeforeVisible func() (end func(), err error)
	ApplyEffects  func() error
	Finalize      func()
}

// Observe includes a read-only target in the same commit preflight.
func (p *Publication) Observe(target PublicationTarget) error {
	return p.prepare(target, nil, 0, false)
}

// Prepare stages replacement bytes. Existing permission and special mode bits
// are preserved; createMode is used only for a previously absent target.
func (p *Publication) Prepare(target PublicationTarget, data []byte, createMode os.FileMode) error {
	return p.prepare(target, data, createMode, true)
}

func (p *Publication) prepare(target PublicationTarget, data []byte, createMode os.FileMode, write bool) (err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return ErrPublicationClosed
	}
	if p.failed {
		return ErrPublicationFailed
	}
	if p.committed {
		return errors.New("resource publication is already committed")
	}
	defer func() {
		if err != nil {
			p.failed = true
		}
	}()
	if !target.valid || target.path == "" || target.parentInfo == nil {
		return errors.New("publication target must come from ReadPublicationTarget")
	}
	for _, entry := range p.entries {
		if os.SameFile(target.parentInfo, entry.target.parentInfo) && target.relative == entry.target.relative {
			if !write && !entry.write && target.fileVersion().same(entry.target.fileVersion()) {
				// Independent consumers may observe the same cache version. Keep
				// each entry so every original parent/path alias is checked again
				// at Commit; do not collapse observers or admit duplicate writers.
				continue
			}
			return fmt.Errorf("duplicate publication target: %s", target.path)
		}
	}
	if err := target.checkParent(); err != nil {
		return err
	}
	root, err := os.OpenRoot(target.anchor)
	if err != nil {
		return err
	}
	info, err := root.Stat(".")
	if err != nil || !os.SameFile(target.parentInfo, info) {
		_ = root.Close()
		return fmt.Errorf("%w: parent of %s", ErrPublicationTargetChanged, target.path)
	}
	entry := &publicationEntry{target: target, root: root, write: write}
	p.entries = append(p.entries, entry)
	current, old, err := entry.current()
	if err != nil {
		return err
	}
	if !target.fileVersion().same(current) {
		return fmt.Errorf("%w: %s", ErrPublicationTargetChanged, target.path)
	}
	if !write {
		return nil
	}
	mode := createMode
	if target.exists {
		mode = target.info.Mode()
		entry.old, err = stagePublicationFile(root, old, mode, target.info.ModTime(), false)
		if err != nil {
			return err
		}
	}
	entry.next, err = stagePublicationFile(root, data, mode, time.Time{}, !target.exists)
	return err
}

func stagePublicationFile(root *os.Root, data []byte, mode os.FileMode, mtime time.Time, create bool) (publicationStage, error) {
	stage := publicationStage{name: ".mihomo-resource-" + rand.Text()}
	openMode := os.FileMode(0o600)
	if create {
		openMode = mode
	}
	file, err := root.OpenFile(stage.name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, openMode)
	if err != nil {
		return publicationStage{}, err
	}
	created, statErr := file.Stat()
	if statErr != nil {
		return stage, errors.Join(statErr, file.Close())
	}
	if create {
		// Capture the kernel's effective creation mode (including umask), then
		// make the empty stage private before writing any candidate bytes.
		mode = created.Mode()
		if err := file.Chmod(0o600); err != nil {
			return stage, errors.Join(err, file.Close())
		}
	}
	written, err := file.Write(data)
	if err == nil {
		err = file.Chmod(mode)
	}
	if err == nil {
		err = file.Sync()
	}
	info, statErr := file.Stat()
	if statErr == nil {
		stage.version = publicationFileVersion{exists: true, info: info, hash: sha256.Sum256(data[:written])}
	}
	err = errors.Join(err, statErr)
	err = errors.Join(err, file.Close())
	if err == nil && !mtime.IsZero() {
		current, _, checkErr := readPublicationFile(root, stage.name)
		if checkErr != nil || !stage.version.same(current) {
			err = fmt.Errorf("%w: private recovery stage %s: %v", ErrPublicationTargetChanged, stage.name, checkErr)
		} else {
			err = root.Chtimes(stage.name, mtime, mtime)
		}
	}
	if err == nil {
		current, _, readErr := readPublicationFile(root, stage.name)
		if readErr != nil || !os.SameFile(created, current.info) || current.hash != sha256.Sum256(data) || current.info.Mode() != mode {
			err = fmt.Errorf("%w: private stage %s: %v", ErrPublicationTargetChanged, stage.name, readErr)
		} else {
			stage.version = current
		}
	}
	if err != nil {
		return stage, fmt.Errorf("prepare private resource stage %s: %w", filepath.Join(root.Name(), stage.name), err)
	}
	return stage, err
}

func (e *publicationEntry) current() (publicationFileVersion, []byte, error) {
	if len(e.target.missing) > 0 && e.parentReady {
		ancestor := filepath.Join(filepath.Dir(e.target.path), strings.Repeat("../", len(e.target.missing)))
		resolved, resolveErr := filepath.EvalSymlinks(ancestor)
		if resolveErr != nil || resolved != e.target.anchor {
			return publicationFileVersion{}, nil, ErrPublicationTargetChanged
		}
		info, err := os.Stat(e.target.anchor)
		if err != nil || !os.SameFile(e.target.parentInfo, info) {
			return publicationFileVersion{}, nil, ErrPublicationTargetChanged
		}
		for _, parent := range e.parents {
			info, err := e.root.Lstat(parent.name)
			if err != nil || !info.IsDir() || !os.SameFile(parent.info, info) || parent.info.Mode() != info.Mode() {
				return publicationFileVersion{}, nil, ErrPublicationTargetChanged
			}
		}
		return readPublicationFile(e.root, e.target.relative)
	}
	if err := e.target.checkParent(); err != nil {
		return publicationFileVersion{}, nil, err
	}
	version, data, err := readPublicationFile(e.root, e.target.relative)
	if err != nil {
		return version, nil, err
	}
	if err := e.target.checkParent(); err != nil {
		return version, nil, err
	}
	return version, data, nil
}

func (p *Publication) Commit() error {
	return p.CommitWithHooks(PublicationHooks{})
}

func (p *Publication) CommitWithHooks(hooks PublicationHooks) error {
	ruleauthority.ControlWriter.Lock()
	defer ruleauthority.ControlWriter.Unlock()
	return p.CommitWithHooksLocked(hooks)
}

// CommitWithHooksLocked requires ruleauthority.ControlWriter. It joins file,
// metadata and actual owner admission without recursively acquiring the writer.
func (p *Publication) CommitWithHooksLocked(hooks PublicationHooks) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return ErrPublicationClosed
	}
	if p.failed {
		return ErrPublicationFailed
	}
	if p.committed {
		return nil
	}
	// Reject stale preparation without restoring any prepare-era image.
	for _, entry := range p.entries {
		current, _, err := entry.current()
		if err != nil || !entry.target.fileVersion().same(current) {
			p.failed = true
			return fmt.Errorf("%w: %s: %v", ErrPublicationTargetChanged, entry.target.path, err)
		}
		if entry.write {
			current, _, err := readPublicationFile(entry.root, entry.next.name)
			if err != nil || !entry.next.version.same(current) {
				p.failed = true
				return fmt.Errorf("%w: private stage for %s: %v", ErrPublicationTargetChanged, entry.target.path, err)
			}
		}
	}
	if hooks.Validate != nil {
		if err := hooks.Validate(); err != nil {
			p.failed = true
			return err
		}
	}
	if hooks.BeforeVisible != nil {
		end, err := hooks.BeforeVisible()
		if end != nil {
			defer end()
		}
		if err != nil {
			p.failed = true
			return err
		}
	}
	for _, entry := range p.entries {
		if len(entry.target.missing) == 0 || !entry.write {
			continue
		}
		name := ""
		for _, component := range entry.target.missing {
			name = filepath.Join(name, component)
			owned := false
			for _, dir := range p.directories {
				if dir.name == name && dir.root.Name() == entry.root.Name() {
					info, err := entry.root.Lstat(name)
					if err != nil || !os.SameFile(dir.info, info) {
						return p.fail(ErrPublicationTargetChanged)
					}
					owned = true
					entry.parents = append(entry.parents, dir)
					break
				}
			}
			if owned {
				continue
			}
			if err := entry.root.Mkdir(name, 0o755); err != nil {
				return p.fail(fmt.Errorf("create publication parent %s: %w", filepath.Join(entry.target.anchor, name), err))
			}
			info, err := entry.root.Lstat(name)
			if err != nil {
				return p.fail(err)
			}
			p.directories = append(p.directories, publicationDirectory{root: entry.root, name: name, info: info})
			entry.parents = append(entry.parents, p.directories[len(p.directories)-1])
		}
		entry.parentReady = true
	}
	for _, entry := range p.entries {
		if !entry.write {
			continue
		}
		// A second check narrows the gap against writers outside this owner and
		// catches modifications that followed preflight of an earlier file.
		current, _, err := entry.current()
		if err != nil || !entry.target.fileVersion().same(current) {
			return p.fail(fmt.Errorf("%w: %s: %v", ErrPublicationTargetChanged, entry.target.path, err))
		}
		current, _, err = readPublicationFile(entry.root, entry.next.name)
		if err != nil || !entry.next.version.same(current) {
			return p.fail(fmt.Errorf("%w: private stage for %s: %v", ErrPublicationTargetChanged, entry.target.path, err))
		}
		if err := entry.root.Rename(entry.next.name, entry.target.relative); err != nil {
			return p.fail(fmt.Errorf("publish resource %s: %w", entry.target.path, err))
		}
		entry.written, entry.postimage = true, entry.next.version
		entry.next.name = ""
		current, _, err = entry.current()
		if err != nil || !entry.postimage.same(current) {
			return p.fail(fmt.Errorf("%w: published %s: %v", ErrPublicationTargetChanged, entry.target.path, err))
		}
	}
	if hooks.ApplyEffects != nil {
		if err := hooks.ApplyEffects(); err != nil {
			return p.fail(err)
		}
	}
	p.committed = true
	if hooks.Finalize != nil {
		hooks.Finalize()
	}
	return nil
}

// fail is called only after visible mutation may have happened. It checks the
// opened directory, not a possibly redirected path, before restoring postimages.
func (p *Publication) fail(failure error) error {
	p.failed = true
	for index := len(p.entries) - 1; index >= 0; index-- {
		entry := p.entries[index]
		if !entry.written {
			continue
		}
		name := entry.target.relative
		current, _, err := readPublicationFile(entry.root, name)
		if err != nil || !entry.postimage.same(current) {
			entry.old.retained = entry.old.name != ""
			failure = errors.Join(failure, fmt.Errorf("%w: will not restore changed %s (recovery copy %s): %v", ErrPublicationTargetChanged, entry.target.path, entry.recoveryPath(), err))
			continue
		}
		if entry.target.exists {
			recovery, _, readErr := readPublicationFile(entry.root, entry.old.name)
			if readErr != nil || !entry.old.version.same(recovery) {
				err = fmt.Errorf("recovery copy changed: %v", readErr)
			} else {
				err = entry.root.Rename(entry.old.name, name)
			}
			if err == nil {
				entry.old.name = ""
			}
		} else {
			err = entry.root.Remove(name)
		}
		if err != nil {
			entry.old.retained = entry.old.name != ""
			failure = errors.Join(failure, fmt.Errorf("restore resource %s (recovery copy %s): %w", entry.target.path, entry.recoveryPath(), err))
		}
	}
	for index := len(p.directories) - 1; index >= 0; index-- {
		dir := p.directories[index]
		info, err := dir.root.Lstat(dir.name)
		if err == nil {
			if os.SameFile(dir.info, info) && dir.info.Mode() == info.Mode() {
				err = dir.root.Remove(dir.name)
			} else {
				err = ErrPublicationTargetChanged
			}
		}
		if err != nil {
			failure = errors.Join(failure, fmt.Errorf("retain publication parent %s: %w", filepath.Join(dir.root.Name(), dir.name), err))
		}
	}
	return failure
}

func (e *publicationEntry) recoveryPath() string {
	if e.old.name == "" {
		return "none"
	}
	return filepath.Join(e.target.anchor, e.old.name)
}

// Close reclaims exactly the private files still owned by this transaction. A
// failed rollback keeps its recovery copy and reports its exact path. Cleanup
// never removes a replacement placed at a formerly private stage name.
func (p *Publication) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return p.closeErr
	}
	p.closed = true
	var failure error
	for _, entry := range p.entries {
		for _, stage := range []*publicationStage{&entry.next, &entry.old} {
			if stage.name == "" {
				continue
			}
			path := filepath.Join(entry.target.anchor, stage.name)
			if stage.retained {
				failure = errors.Join(failure, fmt.Errorf("resource recovery copy retained: %s", path))
				continue
			}
			current, _, err := readPublicationFile(entry.root, stage.name)
			if err == nil && !current.exists {
				continue
			}
			if err != nil || !stage.version.same(current) {
				failure = errors.Join(failure, fmt.Errorf("%w: will not remove changed private stage %s: %v", ErrPublicationTargetChanged, path, err))
				continue
			}
			if err := entry.root.Remove(stage.name); err != nil {
				failure = errors.Join(failure, fmt.Errorf("remove private resource stage %s: %w", path, err))
			}
		}
		failure = errors.Join(failure, entry.root.Close())
	}
	p.entries = nil
	p.closeErr = failure
	return p.closeErr
}
