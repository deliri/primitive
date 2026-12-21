package hostfacts

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/deliri/primitive/v2027/contextstate"
	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/filestore"
)

const (
	cgroupV2LimitName      = "memory.max"
	cgroupV1LimitName      = "memory.limit_in_bytes"
	cgroupMemoryController = "memory"
	cgroupV2HierarchyToken = "0"
	cgroupV2Filesystem     = "cgroup2"
	cgroupV1Filesystem     = "cgroup"
	mountInfoSeparator     = "-"
	cgroupV2MaxToken       = "max"
	cgroupV1UnlimitedMin   = uint64(1 << 62)

	virtualFileMaximumBytes = 1 << 20
	procLineMaximumBytes    = 64 << 10
	limitValueMaximumBytes  = 128
	streamBufferBytes       = 4 << 10
)

func cgroupV2LimitComponent() (core.PathComponent, error) {
	return core.ParsePathComponent(cgroupV2LimitName)
}

func cgroupV1LimitComponent() (core.PathComponent, error) {
	return core.ParsePathComponent(cgroupV1LimitName)
}

type cgroupMembership struct {
	path   string
	source WorkloadMemoryLimitSource
	scope  cgroupMembershipScope
}

// The kernel may name a process cgroup outside the reader's namespace. That
// observation is unavailable, rather than an invalid path to normalize/open.
type cgroupMembershipScope uint8

const (
	cgroupMembershipInside cgroupMembershipScope = iota
	cgroupMembershipOutside
	cgroupMembershipScopeLimit
)

func (s cgroupMembershipScope) Validate() error {
	if s >= cgroupMembershipScopeLimit {
		return core.ErrHostFactsObservation
	}
	return nil
}
func (s cgroupMembershipScope) IsValid() bool { return s.Validate() == nil }
func (cgroupMembershipScope) OffWireEnum()    {}
func (s cgroupMembershipScope) String() string {
	if !s.IsValid() {
		return core.UnknownEnumDiagnostic
	}
	return [...]string{"inside namespace", "outside namespace"}[s]
}

func (m cgroupMembership) Validate() error {
	if m.source != WorkloadMemoryLimitSourceCgroupV1 &&
		m.source != WorkloadMemoryLimitSourceCgroupV2 {
		return core.ErrHostFactsObservation
	}
	if err := m.scope.Validate(); err != nil {
		return err
	}
	if m.scope == cgroupMembershipOutside {
		if !cgroupPathOutsideNamespace(m.path) {
			return core.ErrHostFactsObservation
		}
		return nil
	}
	if !validCgroupPath(m.path) {
		return core.ErrHostFactsObservation
	}
	return nil
}

type cgroupMount struct {
	root       string
	mountPoint core.AbsolutePath
	source     WorkloadMemoryLimitSource
}

func (m cgroupMount) Validate() error {
	if !validCgroupPath(m.root) || m.mountPoint.Validate() != nil ||
		(m.source != WorkloadMemoryLimitSourceCgroupV1 &&
			m.source != WorkloadMemoryLimitSourceCgroupV2) {
		return core.ErrHostFactsObservation
	}
	return nil
}

type cgroupMountSelection struct {
	selected cgroupMount
}

func (s *cgroupMountSelection) consider(
	candidate cgroupMount,
	membership cgroupMembership,
) error {
	if err := errors.Join(candidate.Validate(), membership.Validate()); err != nil {
		return err
	}
	if candidate.source != membership.source || membership.scope != cgroupMembershipInside {
		return core.ErrHostFactsObservation
	}
	if !cgroupRootContains(candidate.root, membership.path) {
		return nil
	}
	if s.selected.source == WorkloadMemoryLimitSourceUnknown || len(candidate.root) > len(s.selected.root) {
		s.selected = candidate
	}
	// Equal canonical roots name the same hierarchy. Keep the first mount;
	// a second bind mount does not introduce another memory authority.
	return nil
}

func cgroupRootContains(root, membership string) bool {
	return root == "/" || membership == root || strings.HasPrefix(membership, root+"/")
}

type cgroupLevelLimitState uint8

const (
	cgroupLevelLimitStateUnknown cgroupLevelLimitState = iota
	cgroupLevelLimitAbsent
	cgroupLevelLimitFinite
	cgroupLevelLimitUnlimited
	cgroupLevelLimitStateLimit
)

func cgroupLevelLimitStateLabels() [cgroupLevelLimitStateLimit]string {
	return [cgroupLevelLimitStateLimit]string{
		cgroupLevelLimitStateUnknown: "unknown",
		cgroupLevelLimitAbsent:       "limit absent",
		cgroupLevelLimitFinite:       "finite",
		cgroupLevelLimitUnlimited:    "unlimited",
	}
}

func (s cgroupLevelLimitState) IsValid() bool {
	labels := cgroupLevelLimitStateLabels()
	return s > cgroupLevelLimitStateUnknown &&
		s < cgroupLevelLimitStateLimit &&
		labels[s] != ""
}

func (s cgroupLevelLimitState) Validate() error {
	if !s.IsValid() {
		return core.ErrHostFactsObservation
	}
	return nil
}

func (s cgroupLevelLimitState) String() string {
	labels := cgroupLevelLimitStateLabels()
	if s < cgroupLevelLimitStateLimit && labels[s] != "" {
		return labels[s]
	}
	return labels[cgroupLevelLimitStateUnknown]
}

func (cgroupLevelLimitState) OffWireEnum() {}

// cgroupLevelLimit is one cgroup level's memory declaration. The discriminator
// makes absence, a finite ceiling, and an unlimited declaration mutually
// exclusive.
type cgroupLevelLimit struct {
	value uint64
	state cgroupLevelLimitState
}

func (l cgroupLevelLimit) Validate() error {
	if err := l.state.Validate(); err != nil {
		return err
	}
	switch l.state {
	case cgroupLevelLimitAbsent, cgroupLevelLimitUnlimited:
		if l.value != 0 {
			return core.ErrHostFactsObservation
		}
		return nil
	case cgroupLevelLimitFinite:
		return nil
	default:
		return core.ErrHostFactsObservation
	}
}

var (
	_ core.Validatable = cgroupLevelLimitStateUnknown
	_ core.OffWireEnum = cgroupLevelLimitStateUnknown
)

// cgroupLimitFold folds the finite ceilings declared from the current cgroup
// through its mounted ancestors.
//
// It records the deepest level that declared an interface at all, because a
// hierarchy where no level declares one carries no observable limit fact, and
// under cgroup v2 that is the normal shape of the mount root: the kernel exposes
// memory.max only on non-root cgroups, so the topmost level walked almost always
// declares nothing.
type cgroupLimitFold struct {
	closest core.AbsolutePath
	path    core.AbsolutePath
	minimum uint64
}

func (f *cgroupLimitFold) consider(
	interfacePath core.AbsolutePath,
	level cgroupLevelLimit,
) error {
	if err := errors.Join(interfacePath.Validate(), level.Validate()); err != nil {
		return errors.Join(core.ErrHostFactsObservation, err)
	}
	if level.state == cgroupLevelLimitAbsent {
		return nil
	}
	if f.closest == (core.AbsolutePath{}) {
		f.closest = interfacePath
	}
	if level.state == cgroupLevelLimitFinite &&
		(f.path == (core.AbsolutePath{}) || level.value < f.minimum) {
		f.path, f.minimum = interfacePath, level.value
	}
	return nil
}

// close projects the fold. The interface path reported for an unlimited result
// is the closest present declaration, not the topmost level the walk happened
// to end on.
func (f cgroupLimitFold) close(
	source WorkloadMemoryLimitSource,
) (WorkloadMemoryLimit, error) {
	if f.closest == (core.AbsolutePath{}) {
		return unavailableWorkloadMemoryLimit()
	}
	if f.path != (core.AbsolutePath{}) {
		limit, err := core.NewByteLength(f.minimum)
		if err != nil {
			return WorkloadMemoryLimit{}, errors.Join(core.ErrHostFactsObservation, err)
		}
		return validateWorkloadMemoryLimit(WorkloadMemoryLimit{
			state: WorkloadMemoryLimitLimited, source: source,
			limit: limit, path: f.path,
		})
	}
	return validateWorkloadMemoryLimit(WorkloadMemoryLimit{
		state: WorkloadMemoryLimitUnlimited, source: source, path: f.closest,
	})
}

type virtualFileRequest struct {
	Path         core.AbsolutePath
	MaximumBytes uint64
}

func (r virtualFileRequest) Validate() error {
	if err := r.Path.Validate(); err != nil {
		return errors.Join(core.ErrHostFactsContract, err)
	}
	if r.MaximumBytes == 0 || r.MaximumBytes > virtualFileMaximumBytes {
		return core.ErrHostFactsContract
	}
	return nil
}

// parseCgroupMembershipLine projects one /proc/self/cgroup line. The membership's
// own source discriminates the outcome, so a line that names no memory-capable
// hierarchy returns the zero membership with an unknown source rather than a pair
// of parallel booleans that could both be set at once.
func parseCgroupMembershipLine(line []byte) (cgroupMembership, error) {
	if len(line) == 0 || len(line) > procLineMaximumBytes {
		return cgroupMembership{}, core.ErrHostFactsObservation
	}
	hierarchy, rest, found := bytes.Cut(line, []byte{':'})
	if !found {
		return cgroupMembership{}, core.ErrHostFactsObservation
	}
	controllers, groupPath, found := bytes.Cut(rest, []byte{':'})
	if !found || len(groupPath) == 0 {
		return cgroupMembership{}, core.ErrHostFactsObservation
	}
	var membership cgroupMembership
	switch {
	case string(hierarchy) == cgroupV2HierarchyToken && len(controllers) == 0:
		membership.source = WorkloadMemoryLimitSourceCgroupV2
	case commaByteTokenContains(controllers, cgroupMemoryController):
		membership.source = WorkloadMemoryLimitSourceCgroupV1
	default:
		return cgroupMembership{}, nil
	}
	membership.path = string(groupPath)
	if cgroupPathOutsideNamespace(membership.path) {
		membership.scope = cgroupMembershipOutside
	}
	if err := membership.Validate(); err != nil {
		return cgroupMembership{}, err
	}
	return membership, nil
}

func parseMountInfoLine(line []byte, source WorkloadMemoryLimitSource) (cgroupMount, bool, error) {
	if len(line) == 0 || len(line) > procLineMaximumBytes {
		return cgroupMount{}, false, core.ErrHostFactsObservation
	}
	rootField, mountPointField, filesystem, superOptions, err := projectMountInfoLine(line)
	if err != nil {
		return cgroupMount{}, false, core.ErrHostFactsObservation
	}
	if !mountFilesystemMatches(filesystem, superOptions, source) {
		return cgroupMount{}, false, nil
	}
	root, err := decodeMountInfoPath(string(rootField))
	if err != nil || !validCgroupPath(root) {
		return cgroupMount{}, false, errors.Join(core.ErrHostFactsObservation, err)
	}
	mountPointText, err := decodeMountInfoPath(string(mountPointField))
	if err != nil {
		return cgroupMount{}, false, errors.Join(core.ErrHostFactsObservation, err)
	}
	mountPoint, err := core.ParseAbsolutePath(mountPointText)
	if err != nil {
		return cgroupMount{}, false, errors.Join(core.ErrHostFactsObservation, err)
	}
	mount := cgroupMount{root: root, mountPoint: mountPoint, source: source}
	if err := mount.Validate(); err != nil {
		return cgroupMount{}, false, errors.Join(core.ErrHostFactsObservation, err)
	}
	return mount, true, nil
}

func projectMountInfoLine(line []byte) ([]byte, []byte, []byte, []byte, error) {
	const (
		rootFieldIndex       = 3
		mountPointFieldIndex = 4
		separatorMinimum     = 6
	)
	var root, mountPoint, filesystem, superOptions []byte
	fieldIndex, separatorIndex, postSeparator := 0, -1, 0
	// The kernel separates fields with one space and escapes spaces inside
	// them, so two adjacent spaces are an empty field: a mount with no source.
	for field := range bytes.SplitSeq(line, []byte{' '}) {
		if separatorIndex >= 0 {
			postSeparator++
			switch postSeparator {
			case 1:
				filesystem = field
			case 3:
				superOptions = field
			}
			continue
		}
		switch fieldIndex {
		case rootFieldIndex:
			root = field
		case mountPointFieldIndex:
			mountPoint = field
		}
		if string(field) == mountInfoSeparator {
			separatorIndex = fieldIndex
		}
		fieldIndex++
	}
	if separatorIndex < separatorMinimum || postSeparator < 3 {
		return nil, nil, nil, nil, core.ErrHostFactsObservation
	}
	return root, mountPoint, filesystem, superOptions, nil
}

func mountFilesystemMatches(filesystem, superOptions []byte, source WorkloadMemoryLimitSource) bool {
	if source == WorkloadMemoryLimitSourceCgroupV2 {
		return string(filesystem) == cgroupV2Filesystem
	}
	if source == WorkloadMemoryLimitSourceCgroupV1 {
		return string(filesystem) == cgroupV1Filesystem &&
			commaByteTokenContains(superOptions, cgroupMemoryController)
	}
	return false
}

func commaByteTokenContains(value []byte, token string) bool {
	if token == "" {
		return false
	}
	for item := range bytes.SplitSeq(value, []byte(",")) {
		if string(item) == token {
			return true
		}
	}
	return false
}

func foldCgroupLimits(
	ctx context.Context,
	membership cgroupMembership,
	mount cgroupMount,
) (WorkloadMemoryLimit, error) {
	if err := errors.Join(membership.Validate(), mount.Validate()); err != nil {
		return WorkloadMemoryLimit{}, err
	}
	if membership.source != mount.source {
		return WorkloadMemoryLimit{}, core.ErrHostFactsObservation
	}
	current, err := resolveCgroupDirectory(membership.path, mount)
	if err != nil {
		return WorkloadMemoryLimit{}, err
	}
	component, err := limitComponent(membership.source)
	if err != nil {
		return WorkloadMemoryLimit{}, err
	}
	var folded cgroupLimitFold
	for {
		if err = foldOneCgroupLevel(ctx, &folded, cgroupLevelRequest{
			directory: current, component: component, source: membership.source,
		}); err != nil {
			return WorkloadMemoryLimit{}, err
		}
		if current == mount.mountPoint {
			return folded.close(membership.source)
		}
		var parent core.AbsolutePath
		parent, err = current.Parent()
		if err != nil {
			return WorkloadMemoryLimit{}, errors.Join(core.ErrHostFactsObservation, err)
		}
		if parent == current {
			return WorkloadMemoryLimit{}, core.ErrCgroupContainment
		}
		current = parent
	}
}

// cgroupLevelRequest binds one cgroup directory to the interface it is read
// through.
type cgroupLevelRequest struct {
	directory core.AbsolutePath
	component core.PathComponent
	source    WorkloadMemoryLimitSource
}

func foldOneCgroupLevel(
	ctx context.Context,
	folded *cgroupLimitFold,
	request cgroupLevelRequest,
) error {
	interfacePath, err := request.directory.Join(request.component)
	if err != nil {
		return err
	}
	level, err := readCgroupLevelLimit(ctx, interfacePath, request.source)
	if err != nil {
		return err
	}
	return folded.consider(interfacePath, level)
}

// readCgroupLevelLimit reads one level's declaration. A missing interface file is
// the kernel reporting that this level declares no memory ceiling, so it folds in
// as an absent declaration. Failure to acquire its directory is an observation
// failure; it cannot prove the absence of a declaration.
func readCgroupLevelLimit(
	ctx context.Context,
	interfacePath core.AbsolutePath,
	source WorkloadMemoryLimitSource,
) (level cgroupLevelLimit, err error) {
	location, err := filestore.OpenParent(ctx, interfacePath)
	if err != nil {
		return cgroupLevelLimit{}, err
	}
	defer func() {
		if closeErr := location.Root.Close(); closeErr != nil {
			level = cgroupLevelLimit{}
			err = errors.Join(err, closeErr)
		}
	}()
	return readCgroupLevelAt(ctx, location, source)
}

func readCgroupLevelAt(ctx context.Context, location filestore.Location, source WorkloadMemoryLimitSource) (cgroupLevelLimit, error) {
	file, err := filestore.OpenRead(ctx, filestore.ReadHandleRequest{Location: location})
	if errors.Is(err, fs.ErrNotExist) {
		return cgroupLevelLimit{state: cgroupLevelLimitAbsent}, nil
	}
	if err != nil {
		return cgroupLevelLimit{}, err
	}
	data, err := readVirtualFile(ctx, file, limitValueMaximumBytes)
	if err != nil {
		return cgroupLevelLimit{}, err
	}
	value, unlimited, err := parseCgroupLimit(data, source)
	if err != nil {
		return cgroupLevelLimit{}, err
	}
	state := cgroupLevelLimitFinite
	if unlimited {
		state = cgroupLevelLimitUnlimited
	}
	return cgroupLevelLimit{value: value, state: state}, nil
}

func resolveCgroupDirectory(membershipPath string, mount cgroupMount) (core.AbsolutePath, error) {
	relative := ""
	if mount.root == "/" {
		relative = strings.TrimPrefix(membershipPath, "/")
	} else if membershipPath == mount.root {
		relative = ""
	} else if after, ok := strings.CutPrefix(membershipPath, mount.root+"/"); ok {
		relative = after
	} else {
		return core.AbsolutePath{}, core.ErrCgroupContainment
	}
	resolved := filepath.Join(mount.mountPoint.String(), filepath.FromSlash(relative))
	return core.ParseAbsolutePath(resolved)
}

func limitComponent(source WorkloadMemoryLimitSource) (core.PathComponent, error) {
	switch source {
	case WorkloadMemoryLimitSourceCgroupV2:
		return cgroupV2LimitComponent()
	case WorkloadMemoryLimitSourceCgroupV1:
		return cgroupV1LimitComponent()
	default:
		return core.PathComponent{}, core.ErrHostFactsContract
	}
}

func parseCgroupLimit(data []byte, source WorkloadMemoryLimitSource) (uint64, bool, error) {
	token, err := canonicalVirtualValueToken(data)
	if err != nil {
		return 0, false, err
	}
	if source == WorkloadMemoryLimitSourceCgroupV2 && token == cgroupV2MaxToken {
		return 0, true, nil
	}
	value, err := strconv.ParseUint(token, 10, 64)
	if err != nil || strconv.FormatUint(value, 10) != token {
		return 0, false, errors.Join(core.ErrHostFactsObservation, err)
	}
	if source == WorkloadMemoryLimitSourceCgroupV1 && value >= cgroupV1UnlimitedMin {
		return 0, true, nil
	}
	return value, false, nil
}

// canonicalVirtualValueToken admits one single-token virtual-file value:
// the whole content, one optional trailing newline removed, with no other
// whitespace anywhere. Cgroup limit interfaces and block-device queue
// interfaces both publish exactly this shape.
func canonicalVirtualValueToken(data []byte) (string, error) {
	token := strings.TrimSuffix(string(data), "\n")
	if token == "" || strings.ContainsAny(token, cgroupWhitespace) {
		return "", core.ErrHostFactsObservation
	}
	return token, nil
}

type boundedLineScan struct {
	reader  io.Reader
	visit   func([]byte) error
	maximum uint64
}

func (s boundedLineScan) run(ctx context.Context) error {
	var readBuffer [streamBufferBytes]byte
	// Lines wholly inside one read are visited in place. Only a line split
	// across reads is assembled here, so storage grows with the longest split
	// line actually observed, never beyond procLineMaximumBytes.
	var line []byte
	total, emptyReads := uint64(0), 0
	for {
		if err := contextstate.Validate(ctx); err != nil {
			return err
		}
		count, readErr := s.reader.Read(readBuffer[:])
		if err := validateReadCount(count, len(readBuffer)); err != nil {
			return err
		}
		countBytes, err := core.CheckedUint64FromInt64(int64(count))
		if err != nil {
			return err
		}
		total += countBytes
		if total > s.maximum {
			return core.ErrHostFactsObservation
		}
		var consumeErr error
		line, consumeErr = consumeLines(line, readBuffer[:count], s.visit)
		if consumeErr != nil {
			return consumeErr
		}
		emptyReads = nextEmptyReads(emptyReads, count)
		if done, err := finishLineRead(line, s.visit, readErr); done {
			return err
		}
		if emptyReads >= core.ReaderConsecutiveEmptyReadMaximum {
			return io.ErrNoProgress
		}
	}
}

func validateReadCount(count, maximum int) error {
	if count < 0 || count > maximum {
		return core.ErrHostFactsObservation
	}
	return nil
}

func nextEmptyReads(current, count int) int {
	if count != 0 {
		return 0
	}
	return current + 1
}

func finishLineRead(
	line []byte,
	visit func([]byte) error,
	readErr error,
) (bool, error) {
	if errors.Is(readErr, io.EOF) {
		return true, finishLines(line, visit)
	}
	if readErr != nil {
		return true, readErr
	}
	return false, nil
}

func consumeLines(line, data []byte, visit func([]byte) error) ([]byte, error) {
	for len(data) > 0 {
		newline := bytes.IndexByte(data, '\n')
		if newline < 0 {
			if len(line)+len(data) > procLineMaximumBytes {
				return line, core.ErrHostFactsObservation
			}
			return append(line, data...), nil
		}
		if len(line)+newline > procLineMaximumBytes {
			return line, core.ErrHostFactsObservation
		}
		// The capacity cap keeps a visitor's append from overwriting unread
		// bytes that follow the line in the read buffer.
		current := data[:newline:newline]
		if len(line) > 0 {
			line = append(line, current...)
			current = line
		}
		if len(current) == 0 {
			return line, core.ErrHostFactsObservation
		}
		if err := visit(current); err != nil {
			return line, err
		}
		line = line[:0]
		data = data[newline+1:]
	}
	return line, nil
}

func finishLines(line []byte, visit func([]byte) error) error {
	if len(line) == 0 {
		return nil
	}
	return visit(line)
}

// readVirtualFile consumes and closes an already acquired file. Path absence is
// classified only at acquisition; read and close failures remain failures.
func readVirtualFile(ctx context.Context, file *os.File, maximum uint64) (data []byte, err error) {
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	return readBoundedValue(ctx, file, maximum)
}

func readBoundedValue(ctx context.Context, reader io.Reader, maximum uint64) ([]byte, error) {
	// The ceiling is an admission limit, not a reservation. Grow with the
	// observed bytes and keep one spare to prove a ceiling violation.
	if maximum > virtualFileMaximumBytes {
		return nil, core.ErrHostFactsObservation
	}
	maximumInt := int(maximum)
	storage := make([]byte, min(maximumInt+1, streamBufferBytes))
	written, emptyReads := 0, 0
	for {
		if err := contextstate.Validate(ctx); err != nil {
			return nil, err
		}
		if written == len(storage) {
			next := min(len(storage)*2, maximumInt+1)
			grown := make([]byte, next)
			copy(grown, storage)
			storage = grown
		}
		count, readErr := reader.Read(storage[written:])
		if err := validateReadCount(count, len(storage)-written); err != nil {
			return nil, err
		}
		written += count
		// Validated read counts and the package ceiling keep written nonnegative
		// and bounded by maximum+1, so this conversion cannot narrow.
		// #nosec G115 -- written starts at zero and only adds validated counts within remaining slice capacity.
		if uint64(written) > maximum {
			return nil, core.ErrHostFactsObservation
		}
		emptyReads = nextEmptyReads(emptyReads, count)
		if done, err := finishValueRead(readErr); done {
			if err != nil {
				return nil, err
			}
			return storage[:written], nil
		}
		if emptyReads >= core.ReaderConsecutiveEmptyReadMaximum {
			return nil, io.ErrNoProgress
		}
	}
}

func finishValueRead(readErr error) (bool, error) {
	if errors.Is(readErr, io.EOF) {
		return true, nil
	}
	if readErr != nil {
		return true, readErr
	}
	return false, nil
}

func validCgroupPath(value string) bool {
	return value != "" && utf8.ValidString(value) && strings.HasPrefix(value, "/") &&
		path.Clean(value) == value && !strings.ContainsRune(value, '\x00') &&
		!strings.HasSuffix(value, " (deleted)")
}

func cgroupPathOutsideNamespace(value string) bool {
	relative, ok := strings.CutPrefix(value, "/")
	return ok && (relative == ".." || strings.HasPrefix(relative, "../")) &&
		utf8.ValidString(value) && path.Clean(relative) == relative &&
		!strings.ContainsRune(value, '\x00') && !strings.HasSuffix(value, " (deleted)")
}

func decodeMountInfoPath(value string) (string, error) {
	if len(value) > procLineMaximumBytes {
		return "", core.ErrHostFactsObservation
	}
	if !strings.ContainsRune(value, '\\') {
		if !utf8.ValidString(value) {
			return "", core.ErrHostFactsObservation
		}
		return value, nil
	}
	return decodeEscapedMountInfoPath(value)
}

func decodeEscapedMountInfoPath(value string) (string, error) {
	var decodedStorage [procLineMaximumBytes]byte
	decoded := decodedStorage[:0]
	for index := 0; index < len(value); {
		if value[index] != '\\' {
			decoded = append(decoded, value[index])
			index++
			continue
		}
		if index+3 >= len(value) {
			return "", core.ErrHostFactsObservation
		}
		octal := value[index+1 : index+4]
		var decodedByte byte
		switch octal {
		case "040":
			decodedByte = ' '
		case "011":
			decodedByte = '\t'
		case "012":
			decodedByte = '\n'
		case "134":
			decodedByte = '\\'
		default:
			return "", core.ErrHostFactsObservation
		}
		decoded = append(decoded, decodedByte)
		index += 4
	}
	if !utf8.Valid(decoded) {
		return "", core.ErrHostFactsObservation
	}
	return string(decoded), nil
}

const procCgroupMaximumBytes = 64 << 10

func observeCgroupMembership(ctx context.Context, procPath core.AbsolutePath) (cgroupMembership, bool, error) {
	var v2, v1 cgroupMembership
	v2Count, v1Count := 0, 0
	err := scanVirtualLines(ctx, virtualFileRequest{Path: procPath, MaximumBytes: procCgroupMaximumBytes}, func(line []byte) error {
		membership, parseErr := parseCgroupMembershipLine(line)
		if parseErr != nil {
			return parseErr
		}
		switch membership.source {
		case WorkloadMemoryLimitSourceCgroupV2:
			v2, v2Count = membership, v2Count+1
		case WorkloadMemoryLimitSourceCgroupV1:
			v1, v1Count = membership, v1Count+1
		}
		return nil
	})
	if err != nil {
		return cgroupMembership{}, false, errors.Join(core.ErrHostFactsObservation, err)
	}
	if v2Count > 1 || v1Count > 1 {
		return cgroupMembership{}, false, core.ErrCgroupMembershipDuplicate
	}
	// An explicitly attached v1 memory controller owns memory on a hybrid
	// host. Go's internal/runtime/cgroup applies this same ownership rule.
	if v1Count == 1 {
		return v1, v1.scope == cgroupMembershipInside, v1.Validate()
	}
	if v2Count == 1 {
		return v2, v2.scope == cgroupMembershipInside, v2.Validate()
	}
	return cgroupMembership{}, false, nil
}

func scanVirtualLines(
	ctx context.Context,
	request virtualFileRequest,
	visit func([]byte) error,
) error {
	if err := request.Validate(); err != nil {
		return err
	}
	location, err := filestore.OpenParent(ctx, request.Path)
	if err != nil {
		return err
	}
	closedRoot := false
	defer func() {
		if !closedRoot {
			_ = location.Root.Close()
		}
	}()
	file, err := filestore.OpenRead(ctx, filestore.ReadHandleRequest{Location: location})
	if err != nil {
		return errors.Join(err, location.Root.Close())
	}
	closedFile := false
	defer func() {
		if !closedFile {
			_ = file.Close()
		}
	}()
	scanErr := (boundedLineScan{
		reader: file, maximum: request.MaximumBytes, visit: visit,
	}).run(ctx)
	fileCloseErr := file.Close()
	closedFile = true
	rootCloseErr := location.Root.Close()
	closedRoot = true
	return errors.Join(scanErr, fileCloseErr, rootCloseErr)
}

const cgroupWhitespace = " \t\r\n"
