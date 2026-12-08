package filestore

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

const (
	targetEqualsTemporaryDiagnostic = "filestore target equals its temporary path"
	crossDirectoryDiagnostic        = "filestore target and temporary must share a directory"
	createModeDiagnostic            = "create"
)

// Location names one path through one real OS root capability.
type Location struct {
	Root *os.Root
	Path core.RelativePath
}

// SymbolicLinkTarget is opaque target text admitted by its parser or observed
// without following a native symbolic link. The value alone is not proof of a
// filesystem observation. Its bytes are not interpreted as a filesystem path.
// Go materializes the complete target string; the caller owns that value.
// Filestore imposes no target-size policy.
type SymbolicLinkTarget struct{ value string }

// Validate rejects an absent or NUL-carrying link target.
func (t SymbolicLinkTarget) Validate() error {
	if len(t.value) == 0 || strings.IndexByte(t.value, 0) >= 0 {
		return contractError(errors.New("filestore symbolic-link target is invalid"))
	}
	return nil
}

// String returns the exact observed target, or empty text for an invalid value.
func (t SymbolicLinkTarget) String() string {
	if t.Validate() != nil {
		return ""
	}
	return t.value
}

// Validate rejects an unset root or path.
func (l Location) Validate() error {
	if l.Root == nil {
		return contractError(errors.New("filestore root is missing"))
	}
	if err := l.Path.Validate(); err != nil {
		return contractError(err)
	}
	return nil
}

// InstallMode declares whether activation must create or may replace a target.
type InstallMode uint8

const (
	// InstallUnknown is the invalid zero state.
	InstallUnknown InstallMode = iota
	// InstallCreate requires the target to be absent.
	InstallCreate
	// InstallReplace atomically replaces an existing target and also admits an
	// absent target.
	InstallReplace
	installModeLimit
)

func installModeDiagnostics() [installModeLimit]string {
	return [...]string{
		InstallCreate:  createModeDiagnostic,
		InstallReplace: "replace",
	}
}

// Validate rejects values outside the closed install domain.
func (m InstallMode) Validate() error {
	if !m.IsValid() {
		return contractError(errors.New("filestore install mode is invalid"))
	}
	return nil
}

// IsValid reports membership in the closed install-mode domain.
func (m InstallMode) IsValid() bool {
	return m > InstallUnknown && m < installModeLimit && installModeDiagnostics()[m] != ""
}

// OffWireEnum declares InstallMode as filesystem execution policy rather than
// a wire encoding.
func (InstallMode) OffWireEnum() {}

// String returns the compiler-owned diagnostic label for m.
func (m InstallMode) String() string {
	if !m.IsValid() {
		return core.UnknownEnumDiagnostic
	}
	return installModeDiagnostics()[m]
}

// DirectoryRequest prepares one rooted directory chain with an exact final
// permission mode.
type DirectoryRequest struct {
	Location Location
	Mode     fs.FileMode
}

// PermissionRequest changes one rooted entry through a native Go handle to the
// requested permission mode, then requires Go to synchronize that handle.
type PermissionRequest struct {
	Location Location
	Mode     fs.FileMode
}

func (r PermissionRequest) Validate() error {
	if err := r.Location.Validate(); err != nil {
		return err
	}
	if err := validateMutablePath(r.Location.Path); err != nil {
		return err
	}
	return validatePermissionMode(r.Mode)
}

// Validate rejects an invalid location or permission mode.
func (r DirectoryRequest) Validate() error {
	if err := r.Location.Validate(); err != nil {
		return err
	}
	if err := validateMutablePath(r.Location.Path); err != nil {
		return err
	}
	return validatePermissionMode(r.Mode)
}

// ReadRequest streams one regular file without an extent ceiling into Destination.
type ReadRequest struct {
	Destination io.Writer
	Location    Location
	// Buffer is optional scratch borrowed exclusively for this call. Its length
	// controls the copy window, never the stream extent. Empty uses Go allocation.
	// The caller may reuse it after return; source and destination must not alias it.
	Buffer []byte
}

// Validate rejects every unset read boundary.
func (r ReadRequest) Validate() error {
	if core.WriterIsNil(r.Destination) {
		return contractError(errors.New("filestore read destination is missing"))
	}
	if err := r.Location.Validate(); err != nil {
		return err
	}
	return nil
}

// ReadHandleRequest names one existing regular file to open for reading.
type ReadHandleRequest struct {
	Location Location
}

// Validate rejects an invalid location.
func (r ReadHandleRequest) Validate() error {
	return r.Location.Validate()
}

// MatchedReadHandleRequest separates the location whose fresh no-follow
// observation admits a regular file from the location that opens it, such as
// the same file named through a held child root.
type MatchedReadHandleRequest struct {
	Observation Location
	Source      Location
}

// Validate rejects an invalid observation or source location.
func (r MatchedReadHandleRequest) Validate() error {
	if err := r.Observation.Validate(); err != nil {
		return err
	}
	return r.Source.Validate()
}

// ChildRootRequest names one existing directory beneath a held root.
type ChildRootRequest struct {
	Location Location
}

// Validate rejects an invalid location.
func (r ChildRootRequest) Validate() error {
	return r.Location.Validate()
}

// UpdateHandleRequest names one existing regular file to open for bounded
// caller-owned read/update work. The caller chooses the byte transformation;
// Filestore owns only the rooted namespace acquisition and regular-file gate.
type UpdateHandleRequest struct {
	Location Location
}

// Validate rejects an invalid or non-mutable location.
func (r UpdateHandleRequest) Validate() error {
	if err := r.Location.Validate(); err != nil {
		return err
	}
	return validateMutablePath(r.Location.Path)
}

// TouchRequest stamps one existing regular file with a custody instant.
type TouchRequest struct {
	Location   Location
	ModifiedAt temporal.Instant
}

// Validate rejects an invalid location or an unset custody instant. The Go
// zero instant is refused rather than read as "now", because a custody record
// nobody chose the time for is not a custody record. The Unix epoch is a
// chosen instant and is accepted: temporal.Instant already separates "unset"
// from "zero", so this gate delegates instead of restating the rule.
func (r TouchRequest) Validate() error {
	if err := r.Location.Validate(); err != nil {
		return err
	}
	if err := validateMutablePath(r.Location.Path); err != nil {
		return err
	}
	if err := r.ModifiedAt.Validate(); err != nil {
		return contractError(err)
	}
	return nil
}

// DurabilityRequest names one already-written regular file whose name must be
// proven durable.
type DurabilityRequest struct {
	Location Location
}

// Validate rejects an invalid location or one naming the rooted entry itself,
// which has no parent inside the capability to prove anything runprotocol.
func (r DurabilityRequest) Validate() error {
	if err := r.Location.Validate(); err != nil {
		return err
	}
	return validateMutablePath(r.Location.Path)
}

// LockFileRequest names one rooted file to open or create as a lock carrier.
type LockFileRequest struct {
	Location Location
	Mode     fs.FileMode
}

// Validate rejects an invalid location or permission mode.
func (r LockFileRequest) Validate() error {
	if err := r.Location.Validate(); err != nil {
		return err
	}
	if err := validateMutablePath(r.Location.Path); err != nil {
		return err
	}
	return validatePermissionMode(r.Mode)
}

// RenameRequest moves the entry at Location to Target under the same rooted
// capability. Target and source may occupy different directories within that
// capability.
type RenameRequest struct {
	Location Location
	Target   core.RelativePath
}

// Validate rejects an invalid location, a root-naming source or target, or a
// rename onto itself.
func (r RenameRequest) Validate() error {
	if err := r.Location.Validate(); err != nil {
		return err
	}
	if err := validateMutablePath(r.Location.Path); err != nil {
		return err
	}
	if err := validateMutablePath(r.Target); err != nil {
		return err
	}
	if r.Location.Path == r.Target {
		return contractError(errors.New("filestore rename target equals its source"))
	}
	return nil
}

// WriteRequest streams Source into one caller-named same-directory temporary
// before atomic activation.
type WriteRequest struct {
	Source    io.Reader
	Location  Location
	Temporary core.RelativePath
	// Buffer is optional scratch borrowed exclusively for this call. Its length
	// controls the copy window, never the stream extent. Empty uses Go allocation.
	// The caller may reuse it after return; source and destination must not alias it.
	Buffer  []byte
	Mode    fs.FileMode
	Install InstallMode
}

// Validate rejects every unset write boundary.
func (r WriteRequest) Validate() error {
	if core.ReaderIsNil(r.Source) {
		return contractError(errors.New("filestore write source is missing"))
	}
	if err := r.Location.Validate(); err != nil {
		return err
	}
	if err := validateMutablePath(r.Location.Path); err != nil {
		return err
	}
	if err := validateTemporary(r.Location.Path, r.Temporary); err != nil {
		return err
	}
	if err := validatePermissionMode(r.Mode); err != nil {
		return err
	}
	if err := r.Install.Validate(); err != nil {
		return err
	}
	return nil
}

// StageRequest streams Source into one exact caller-owned temporary name.
type StageRequest struct {
	Source    io.Reader
	Temporary Location
	// Buffer is optional scratch borrowed exclusively for this call. Its length
	// controls the copy window, never the stream extent. Empty uses Go allocation.
	// The caller may reuse it after return; source and destination must not alias it.
	Buffer []byte
	Mode   fs.FileMode
}

// Validate rejects every unset staging boundary.
func (r StageRequest) Validate() error {
	if core.ReaderIsNil(r.Source) {
		return contractError(errors.New("filestore stage source is missing"))
	}
	if err := r.Temporary.Validate(); err != nil {
		return err
	}
	if err := validateMutablePath(r.Temporary.Path); err != nil {
		return err
	}
	if err := validatePermissionMode(r.Mode); err != nil {
		return err
	}
	return nil
}

// StageDestinationRequest exclusively creates one temporary that an external
// standard-library writer fills. ExpectedBytes is optional: nil observes the
// final native file extent; a supplied value requires exact equality, including
// zero. OpenStageDestination copies the supplied value before returning.
type StageDestinationRequest struct {
	ExpectedBytes *core.ByteLength
	Temporary     Location
	Mode          fs.FileMode
}

// ActivationRequest is one completely prevalidated external-stage and atomic
// activation plan. It lets a cross-package streaming producer validate every
// local filesystem effect before the temporary is created.
type ActivationRequest struct {
	ExpectedBytes *core.ByteLength
	Temporary     Location
	Target        core.RelativePath
	Mode          fs.FileMode
	Install       InstallMode
}

// Validate closes the temporary, target, exact extent, permissions, and
// activation intent at the pre-effect boundary owned by Filestore.
func (r ActivationRequest) Validate() error {
	stage := r.StageDestination()
	if err := stage.Validate(); err != nil {
		return err
	}
	if err := validateMutablePath(r.Target); err != nil {
		return err
	}
	if r.Target == r.Temporary.Path {
		return contractError(errors.New(targetEqualsTemporaryDiagnostic))
	}
	return r.Install.Validate()
}

// StageDestination projects the exact external-stage ingress.
func (r ActivationRequest) StageDestination() StageDestinationRequest {
	return StageDestinationRequest{
		Temporary: r.Temporary, ExpectedBytes: r.ExpectedBytes, Mode: r.Mode,
	}
}

// CommitRequest binds one completed stage to this prevalidated activation.
func (r ActivationRequest) CommitRequest(staged StagedFile) (CommitRequest, error) {
	if err := r.Validate(); err != nil {
		return CommitRequest{}, err
	}
	request := CommitRequest{Target: r.Target, Staged: staged, Install: r.Install}
	if err := request.Validate(); err != nil {
		return CommitRequest{}, err
	}
	if staged.root != r.Temporary.Root || staged.Path() != r.Temporary.Path ||
		(r.ExpectedBytes != nil && staged.BytesWritten() != *r.ExpectedBytes) || staged.info.Mode().Perm() != r.Mode {
		return CommitRequest{}, contractError(errors.New("filestore completed stage differs from activation plan"))
	}
	return request, nil
}

// Validate rejects every unset external-stage boundary.
func (r StageDestinationRequest) Validate() error {
	if err := r.Temporary.Validate(); err != nil {
		return err
	}
	if err := validateMutablePath(r.Temporary.Path); err != nil {
		return err
	}
	if err := validatePermissionMode(r.Mode); err != nil {
		return err
	}
	if r.ExpectedBytes != nil {
		if err := r.ExpectedBytes.Validate(); err != nil {
			return contractError(err)
		}
	}
	return nil
}

// CommitRequest names the target selected for one completed stage. Target and
// stage may occupy different directories within the same rooted capability.
type CommitRequest struct {
	Target  core.RelativePath
	Staged  StagedFile
	Install InstallMode
}

// Validate rejects an invalid stage, target, or activation mode.
func (r CommitRequest) Validate() error {
	if err := r.Staged.Validate(); err != nil {
		return err
	}
	if err := validateMutablePath(r.Target); err != nil {
		return err
	}
	if r.Target == r.Staged.path {
		return contractError(errors.New(targetEqualsTemporaryDiagnostic))
	}
	return r.Install.Validate()
}

// AppendMode declares which namespace state an append open admits.
type AppendMode uint8

const (
	// AppendUnknown is the invalid zero state.
	AppendUnknown AppendMode = iota
	// AppendCreate requires the target to be absent and creates it exclusively.
	AppendCreate
	// AppendExisting requires the target to be an existing regular file.
	AppendExisting
	// AppendCreateOrOpen creates an absent target or opens an existing regular
	// file without truncating it.
	AppendCreateOrOpen
	appendModeLimit
)

func appendModeDiagnostics() [appendModeLimit]string {
	return [...]string{
		AppendCreate:       createModeDiagnostic,
		AppendExisting:     "existing",
		AppendCreateOrOpen: "create-or-open",
	}
}

const appendModeInvalidReason = "filestore append mode is invalid"

// Validate rejects values outside the closed append domain.
func (m AppendMode) Validate() error {
	if !m.IsValid() {
		return contractError(errors.New(appendModeInvalidReason))
	}
	return nil
}

// IsValid reports membership in the closed append-mode domain.
func (m AppendMode) IsValid() bool {
	return m > AppendUnknown && m < appendModeLimit && appendModeDiagnostics()[m] != ""
}

// OffWireEnum declares AppendMode as filesystem execution policy rather than
// a wire encoding.
func (AppendMode) OffWireEnum() {}

// String returns the compiler-owned diagnostic label for m.
func (m AppendMode) String() string {
	if !m.IsValid() {
		return core.UnknownEnumDiagnostic
	}
	return appendModeDiagnostics()[m]
}

// AppendRequest opens one real OS file for append below a rooted boundary.
type AppendRequest struct {
	Location Location
	Mode     fs.FileMode
	Append   AppendMode
	Access   AppendAccess
}

// Validate rejects an invalid location, permission mode, or append intent.
func (r AppendRequest) Validate() error {
	if err := r.Location.Validate(); err != nil {
		return err
	}
	if err := validateMutablePath(r.Location.Path); err != nil {
		return err
	}
	if err := validatePermissionMode(r.Mode); err != nil {
		return err
	}
	return errors.Join(r.Append.Validate(), r.Access.Validate())
}

// RotationRequest transfers Outgoing to the append-rotation operation and
// names the exclusively created incoming generation.
type RotationRequest struct {
	Outgoing *os.File
	Incoming AppendRequest
}

// Validate rejects a missing outgoing handle or an incoming request that does
// not exclusively create the next generation.
func (r RotationRequest) Validate() error {
	if r.Outgoing == nil {
		return contractError(errors.New("filestore rotation outgoing handle is missing"))
	}
	if err := r.Incoming.Validate(); err != nil {
		return err
	}
	if r.Incoming.Append != AppendCreate {
		return contractError(errors.New("filestore rotation incoming append mode must create"))
	}
	return nil
}

// RemovalRequest names one rooted entry and its required durability.
type RemovalRequest struct {
	Location   Location
	Durability RemovalDurability
}

// Validate rejects invalid durability and invalid or root-naming locations.
func (r RemovalRequest) Validate() error {
	if err := r.Durability.Validate(); err != nil {
		return err
	}
	if err := r.Location.Validate(); err != nil {
		return err
	}
	return validateMutablePath(r.Location.Path)
}

// TreeRemovalRequest names one rooted tree to remove durably. Symlinks are
// removed as entries and are never traversed outside the rooted namespace.
type TreeRemovalRequest struct {
	Location Location
}

// Validate rejects an invalid or root-naming tree location.
func (r TreeRemovalRequest) Validate() error {
	if err := r.Location.Validate(); err != nil {
		return err
	}
	return validateMutablePath(r.Location.Path)
}

// WalkDirective controls descent after one streamed directory entry.
type WalkDirective uint8

const (
	// WalkDirectiveUnknown is the invalid zero directive.
	WalkDirectiveUnknown WalkDirective = iota
	// WalkContinue visits a directory's descendants.
	WalkContinue
	// WalkSkipDirectory omits a directory's descendants.
	WalkSkipDirectory
	walkDirectiveLimit
)

func walkDirectiveDiagnostics() [walkDirectiveLimit]string {
	return [walkDirectiveLimit]string{
		WalkContinue:      "continue",
		WalkSkipDirectory: "skip-directory",
	}
}

// Validate closes the walk-directive domain.
func (d WalkDirective) Validate() error {
	if !d.IsValid() {
		return contractError(errors.New("filestore walk directive is invalid"))
	}
	return nil
}

// IsValid reports membership in the closed walk-directive domain.
func (d WalkDirective) IsValid() bool {
	return d > WalkDirectiveUnknown && d < walkDirectiveLimit &&
		walkDirectiveDiagnostics()[d] != ""
}

// OffWireEnum declares WalkDirective as traversal control rather than a wire
// encoding.
func (WalkDirective) OffWireEnum() {}

// String returns the compiler-owned diagnostic label for d.
func (d WalkDirective) String() string {
	if !d.IsValid() {
		return core.UnknownEnumDiagnostic
	}
	return walkDirectiveDiagnostics()[d]
}

// WalkEntry is one entry observed from a rooted streaming traversal.
type WalkEntry struct {
	Entry fs.DirEntry
	Path  core.RelativePath
}

// Validate rejects an unset path or directory entry.
func (e WalkEntry) Validate() error {
	if err := e.Path.Validate(); err != nil {
		return contractError(err)
	}
	if e.Entry == nil {
		return contractError(errors.New("filestore walk entry is missing"))
	}
	return nil
}

// WalkRequest streams descendants in native directory order to Visit.
// Visit owns any ordering or aggregation its consumer requires.
type WalkRequest struct {
	Visit    func(WalkEntry) (WalkDirective, error)
	Location Location
	// OnInvalidName observes one entry that cannot be represented as a path
	// component. A nil callback keeps the walk strict. A nil result skips
	// that entry without opening it or descending into it.
	OnInvalidName func() error
}

// Validate rejects an unset root, path, or visitor.
func (r WalkRequest) Validate() error {
	if err := r.Location.Validate(); err != nil {
		return err
	}
	if r.Visit == nil {
		return contractError(errors.New("filestore walk visitor is missing"))
	}
	return nil
}

func validatePermissionMode(mode fs.FileMode) error {
	if mode == 0 || mode != mode.Perm() {
		return contractError(errors.New("filestore permission mode is invalid"))
	}
	return nil
}

func validateMutablePath(path core.RelativePath) error {
	if err := path.Validate(); err != nil {
		return contractError(err)
	}
	if path.String() == "." {
		return contractError(errors.New("filestore mutation cannot name the root entry"))
	}
	return nil
}

func validateTemporary(target, temporary core.RelativePath) error {
	if err := validateMutablePath(temporary); err != nil {
		return err
	}
	if target == temporary {
		return contractError(errors.New(targetEqualsTemporaryDiagnostic))
	}
	if filepath.Dir(target.String()) != filepath.Dir(temporary.String()) {
		return contractError(errors.New(crossDirectoryDiagnostic))
	}
	return nil
}

var (
	_ core.Validatable = Location{}
	_ core.Validatable = SymbolicLinkTarget{}
	_ core.Validatable = InstallMode(0)
	_ core.Validatable = DirectoryRequest{}
	_ core.Validatable = ReadRequest{}
	_ core.Validatable = ReadHandleRequest{}
	_ core.Validatable = UpdateHandleRequest{}
	_ core.Validatable = RenameRequest{}
	_ core.Validatable = WriteRequest{}
	_ core.Validatable = StageRequest{}
	_ core.Validatable = StageDestinationRequest{}
	_ core.Validatable = ActivationRequest{}
	_ core.Validatable = CommitRequest{}
	_ core.Validatable = AppendMode(0)
	_ core.Validatable = AppendRequest{}
	_ core.Validatable = RotationRequest{}
	_ core.Validatable = RemovalRequest{}
	_ core.Validatable = TreeRemovalRequest{}
	_ core.Validatable = WalkDirective(0)
	_ core.Validatable = WalkEntry{}
	_ core.Validatable = WalkRequest{}
)
