package core

import (
	"errors"
	"slices"
)

const unknownErrorIdentityText = "unknown primitive error identity"

const (
	// errorIdentityMaximumParents is the compile-time parent arity of an identity.
	errorIdentityMaximumParents = 2
	errorIdentityVisitWordBits  = 64
	// errorIdentityVisitWords sizes the traversal's visited set from the closed
	// domain instead of fixing it. A hand-written word count is a ceiling
	// somebody eventually reaches, and reaching it is a compile error in a file
	// nobody was editing; deriving it means adding an identity can never
	// outgrow the set that has to track it.
	errorIdentityVisitWords = (int(errorIdentityLimit) + errorIdentityVisitWordBits - 1) /
		errorIdentityVisitWordBits
)

// errorIdentityVisitSet marks which identities a single Matches traversal has
// already enqueued. It is a value on the stack, sized by the compiler, so the
// traversal allocates nothing and cannot outlive the call.
type errorIdentityVisitSet [errorIdentityVisitWords]uint64

// mark records identity and reports whether this call was the one that first
// visited it. Returning that fact is what keeps a duplicate parent from
// consuming stack capacity in the traversal below.
func (v *errorIdentityVisitSet) mark(identity ErrorIdentity) bool {
	index := uint(identity)
	word := index / errorIdentityVisitWordBits
	if word >= uint(len(v)) {
		return false
	}
	mask := uint64(1) << (index % errorIdentityVisitWordBits)
	wasUnvisited := v[word]&mask == 0
	v[word] |= mask
	return wasUnvisited
}

type errorIdentityParentSet struct {
	values [errorIdentityMaximumParents]ErrorIdentity
	count  uint8
}

// ErrorIdentity is a stable, closed error identity usable with errors.Is.
type ErrorIdentity uint16

const (
	// ErrUnknown is the invalid zero identity.
	ErrUnknown ErrorIdentity = iota
	// ErrPrimitiveContract identifies a shared Primitive contract violation.
	ErrPrimitiveContract
	// ErrJSONContract identifies strict JSON boundary failure.
	ErrJSONContract
	// ErrNumericOverflow identifies a checked numeric overflow.
	ErrNumericOverflow
	// ErrSecretMaterialAllZero identifies secret material whose bytes are all
	// zero. Core owns this rejection, so a caller that must distinguish a failed
	// entropy source from a structural violation asks Core through errors.Is
	// instead of re-deriving the rule over the same buffer.
	ErrSecretMaterialAllZero

	// ErrAttestContract identifies an attest input or state violation.
	ErrAttestContract
	// ErrAttestVerification identifies failed attestation verification.
	ErrAttestVerification

	// ErrContextStateContract identifies a context-state contract violation.
	ErrContextStateContract
	// ErrNilContext identifies a required context that is nil.
	ErrNilContext
	// ErrContextObservation identifies failed context observation.
	ErrContextObservation

	// ErrLineIOContract identifies a bounded line-scanner contract violation.
	ErrLineIOContract
	// ErrLineIOScan identifies failure while advancing a bounded line stream.
	ErrLineIOScan
	// ErrManualContract identifies invalid shared manual facts or requests.
	ErrManualContract
	// ErrManualWrite identifies failed human or machine manual output.
	ErrManualWrite
	// ErrRunProtocolContract identifies an invalid independent-run agreement.
	ErrRunProtocolContract
	// ErrRunProtocolConflict identifies individually valid run facts that contradict.
	ErrRunProtocolConflict
	// ErrSourceClaimContract identifies an invalid human-authored source claim.
	ErrSourceClaimContract
	// ErrSourceClaimConflict identifies individually valid source claims that
	// contradict or collide inside one authored set.
	ErrSourceClaimConflict
	// ErrSourceObservationContract identifies invalid compiler-derived source facts.
	ErrSourceObservationContract
	// ErrSourceObservationConflict identifies individually valid observations
	// that disagree about one source subject or membership edge.
	ErrSourceObservationConflict
	// ErrSourceProofContract identifies an invalid claim-to-observation proof.
	ErrSourceProofContract
	// ErrSourceProofConflict identifies proof facts that disagree with their
	// claim, revision, requirement, or derived outcome.
	ErrSourceProofConflict

	// ErrCurrencyContract identifies a currency contract violation.
	ErrCurrencyContract
	// ErrCurrencyMismatch identifies incompatible currencies.
	ErrCurrencyMismatch
	// ErrCurrencyOverflow identifies currency conversion or arithmetic overflow.
	ErrCurrencyOverflow
	// ErrCurrencyDecimal identifies rejected decimal currency input.
	ErrCurrencyDecimal

	// ErrKeygenContract identifies a key-generation contract violation.
	ErrKeygenContract
	// ErrKeygenEntropy identifies failed key-generation entropy acquisition.
	ErrKeygenEntropy

	// ErrTestIsolationContract identifies a test-isolation violation.
	ErrTestIsolationContract

	// ErrFilestoreContract identifies a file-store contract violation.
	ErrFilestoreContract
	// ErrFilestoreSize identifies a rejected file-store size.
	ErrFilestoreSize
	// ErrFilestoreSource identifies a file-store source failure.
	ErrFilestoreSource
	// ErrFilestoreDestination identifies a file-store destination failure.
	ErrFilestoreDestination
	// ErrFilestoreConflict identifies a file-store namespace conflict.
	ErrFilestoreConflict
	// ErrFilestoreActivation identifies failed file-store activation.
	ErrFilestoreActivation
	// ErrFilestoreActivationIndeterminate identifies uncertain activation state.
	ErrFilestoreActivationIndeterminate
	// ErrFilestoreCleanup identifies failed file-store cleanup.
	ErrFilestoreCleanup

	// ErrHostFacts identifies the neutral host-facts error family.
	ErrHostFacts
	// ErrHostFactsContract identifies a host-facts contract violation.
	ErrHostFactsContract
	// ErrHostFactsObservation identifies a failed host observation.
	ErrHostFactsObservation
	// ErrHostFactsUnsupported identifies an unsupported host observation.
	ErrHostFactsUnsupported
	// ErrHostFactsPressure identifies a reached caller-supplied pressure policy.
	ErrHostFactsPressure
	// ErrHostFactsEvidence identifies invalid persisted host evidence.
	ErrHostFactsEvidence
	// ErrCgroupMembershipDisappeared identifies cgroup membership disappeared.
	ErrCgroupMembershipDisappeared
	// ErrCgroupMembershipChanged identifies cgroup membership changed.
	ErrCgroupMembershipChanged
	// ErrCgroupMembershipDuplicate identifies cgroup membership is duplicated.
	ErrCgroupMembershipDuplicate
	// ErrCgroupMountMissing identifies cgroup mount is missing.
	ErrCgroupMountMissing
	// ErrCgroupMountAmbiguous identifies cgroup mount is ambiguous.
	ErrCgroupMountAmbiguous
	// ErrCgroupContainment identifies cgroup walk escaped its mount.
	ErrCgroupContainment
	// ErrDiskCapacityUnsupported identifies unsupported disk-capacity observation.
	ErrDiskCapacityUnsupported
	// ErrDiskFloorReached identifies insufficient available disk capacity.
	ErrDiskFloorReached
	// ErrMemoryLimitReached identifies reached Go-managed-memory pressure.
	ErrMemoryLimitReached

	// ErrTemporalContract identifies a temporal contract violation.
	ErrTemporalContract
	// ErrTemporalOverflow identifies temporal arithmetic outside its exact
	// representable domain.
	ErrTemporalOverflow

	// ErrExchangeContract identifies an exchange contract violation.
	ErrExchangeContract
	// ErrExchangeRequest identifies a rejected exchange request.
	ErrExchangeRequest
	// ErrExchangeResponse identifies a rejected exchange response.
	ErrExchangeResponse
	// ErrExchangeBodyLimit identifies an exceeded exchange body limit.
	ErrExchangeBodyLimit
	// ErrExchangeContentType identifies a rejected exchange content type.
	ErrExchangeContentType
	// ErrExchangeIdempotencyBinding identifies divergent HTTP and body replay
	// identities.
	ErrExchangeIdempotencyBinding
	// ErrExchangeCancelled identifies exchange cancellation.
	ErrExchangeCancelled
	// ErrExchangeRedirect identifies a rejected redirect.
	ErrExchangeRedirect
	// ErrExchangeTransport identifies a transport failure.
	ErrExchangeTransport
	// ErrExchangeRetryExhausted identifies exhausted retry policy.
	ErrExchangeRetryExhausted
	// ErrExchangeWrite identifies an exchange write failure.
	ErrExchangeWrite
	// ErrExchangeAuthentication identifies a provider authentication refusal.
	ErrExchangeAuthentication
	// ErrExchangeRateLimited identifies a provider rate-limit refusal.
	ErrExchangeRateLimited
	// ErrExchangeUnavailable identifies a provider unavailable response.
	ErrExchangeUnavailable
	// ErrExchangeRejected identifies a provider request rejection.
	ErrExchangeRejected
	// ErrExchangeResponseHeaders identifies malformed observed HTTP headers.
	ErrExchangeResponseHeaders
	// ErrExchangeCallbackPanic identifies a panicking exchange scope consumer.
	ErrExchangeCallbackPanic
	// ErrExchangeCallbackExit identifies an exchange callback that exits its
	// goroutine instead of returning to its lifetime owner.
	ErrExchangeCallbackExit

	// ErrFuzzArtifactContract identifies a fuzz-artifact contract violation.
	ErrFuzzArtifactContract
	// ErrFuzzArtifactFormat identifies an unsupported Go fuzz-artifact format.
	ErrFuzzArtifactFormat
	// ErrFuzzArtifactObservation identifies failed fuzz-artifact observation.
	ErrFuzzArtifactObservation

	// ErrLeaseContract identifies a lease contract violation.
	ErrLeaseContract
	// ErrLeaseVerification identifies failed lease verification.
	ErrLeaseVerification
	// ErrLeaseRollback identifies rejected lease rollback.
	ErrLeaseRollback
	// ErrLeaseConflict identifies a lease identity conflict.
	ErrLeaseConflict
	// ErrLeaseScope identifies a verified lease for a different subject.
	ErrLeaseScope
	// ErrLeaseClock identifies a local clock contradiction.
	ErrLeaseClock

	// ErrProcessContract identifies a process contract violation.
	ErrProcessContract
	// ErrProcessStart identifies failure to start a process.
	ErrProcessStart
	// ErrProcessStream identifies a process stream failure.
	ErrProcessStream
	// ErrProcessOutputLimit identifies a reached process output bound.
	ErrProcessOutputLimit
	// ErrProcessWait identifies failure while waiting for a process.
	ErrProcessWait
	// ErrProcessObservation identifies a failed process observation.
	ErrProcessObservation
	// ErrProcessUnsupported identifies an unsupported process operation.
	ErrProcessUnsupported

	// ErrCompassContract identifies a rejected project configuration declaration.
	ErrCompassContract
	// ErrReleaseContract identifies a release contract violation.
	ErrReleaseContract
	// ErrReleaseManifest identifies a rejected release manifest.
	ErrReleaseManifest
	// ErrReleaseVerification identifies failed release verification.
	ErrReleaseVerification
	// ErrReleaseLatest identifies a rejected latest-release decision.
	ErrReleaseLatest
	// ErrReleaseRollback identifies rejected release rollback.
	ErrReleaseRollback
	// ErrReleaseConflict identifies a release identity conflict.
	ErrReleaseConflict
	// ErrDeployContract identifies a release-deployment contract violation.
	ErrDeployContract
	// ErrDistributionContract identifies an authenticated software-distribution
	// agreement violation.
	ErrDistributionContract
	// ErrDistributionVerification identifies a distribution document or nested
	// release authority that failed authentication.
	ErrDistributionVerification
	// ErrDistributionBinding identifies a valid distribution fact attached to
	// the wrong request, capability, release, or lifetime.
	ErrDistributionBinding

	// ErrShutdownContract identifies a shutdown contract violation.
	ErrShutdownContract
	// ErrShutdownStepFailure identifies a cleanup step that returned failure.
	ErrShutdownStepFailure
	// ErrShutdownStepTimeout identifies a cleanup step whose budget expired.
	ErrShutdownStepTimeout
	// ErrShutdownStepPanic identifies a cleanup step whose panic was contained.
	ErrShutdownStepPanic
	// ErrShutdownTotalTimeout identifies cleanup work stopped or skipped by
	// total budget expiry.
	ErrShutdownTotalTimeout
	// ErrShutdownSignalSource identifies failed signal observation.
	ErrShutdownSignalSource
	// ErrShutdownSignalReceived identifies authentic observed shutdown signal.
	ErrShutdownSignalReceived

	// ErrObjectStoreContract identifies an object-store contract violation.
	ErrObjectStoreContract
	// ErrObjectStoreExpired identifies an expired object-store target.
	ErrObjectStoreExpired
	// ErrObjectStoreIntegrity identifies failed object integrity.
	ErrObjectStoreIntegrity
	// ErrObjectStoreSource identifies an object-store source failure.
	ErrObjectStoreSource
	// ErrObjectStoreDestination identifies an object-store destination failure.
	ErrObjectStoreDestination
	// ErrObjectStoreConflict identifies an object-store write conflict.
	ErrObjectStoreConflict
	// ErrObjectStoreSize identifies a rejected object size.
	ErrObjectStoreSize
	// ErrObjectStoreAbsent identifies an absent object.
	ErrObjectStoreAbsent

	// ErrTimeProofContract identifies a time-proof contract violation.
	ErrTimeProofContract
	// ErrTimeProofRefused identifies a valid authority refusal.
	ErrTimeProofRefused
	// ErrTimeProofInvalid identifies evidence that failed verification.
	ErrTimeProofInvalid
	// ErrGoogleIdentityContract identifies a Google identity violation.
	ErrGoogleIdentityContract
	// ErrAWSIdentityContract identifies an AWS identity violation.
	ErrAWSIdentityContract
	// ErrUpgradeContract identifies an upgrade contract violation.
	ErrUpgradeContract
	// ErrUpgradeDownload identifies a candidate download failure.
	ErrUpgradeDownload
	// ErrUpgradeCapacity identifies insufficient admitted candidate capacity.
	ErrUpgradeCapacity
	// ErrUpgradeVerification identifies candidate or primary bytes that do not
	// match their authenticated Release artifact.
	ErrUpgradeVerification
	// ErrUpgradeTrial identifies a candidate rejected by its product-owned
	// trial.
	ErrUpgradeTrial
	// ErrUpgradePromotion identifies a rejected primary-selection change.
	ErrUpgradePromotion
	// ErrUpgradePersistence identifies unreadable or uncommitted upgrade
	// metadata.
	ErrUpgradePersistence
	// ErrUpgradeCleanup identifies an obsolete slot that could not be removed.
	ErrUpgradeCleanup
	// ErrUpgradeConflict identifies concurrent or stale upgrade authority.
	ErrUpgradeConflict

	// ErrLifecycleIdentityContract identifies an invalid lifecycle identity.
	ErrLifecycleIdentityContract
	// ErrReceiptContract identifies a Receipt contract violation.
	ErrReceiptContract
	// ErrReceiptVerification identifies evidence that failed authentication.
	ErrReceiptVerification
	// ErrReceiptScope identifies authentic evidence for a different expected scope.
	ErrReceiptScope
	// ErrReceiptRollback identifies a rejected watermark rollback.
	ErrReceiptRollback
	// ErrReceiptConflict identifies incompatible watermark histories or scopes.
	ErrReceiptConflict
	// ErrChitContract identifies an invalid customer custody ticket, manifest,
	// catalog snapshot, or selection.
	ErrChitContract
	// ErrChitVerification identifies a chit or catalog fact that failed
	// authority authentication.
	ErrChitVerification
	// ErrChitConflict identifies contradictory collection versions, manifest
	// ordering, catalog pagination, or custody state.
	ErrChitConflict
	// ErrRetrievalContract identifies a download authorization contract failure.
	ErrRetrievalContract
	// ErrRetrievalBinding identifies a signed retrieval grant that does not bind
	// its exact request, object, capability, or lifetime.
	ErrRetrievalBinding
	// ErrPaymentContract identifies an invalid payment-history fact or catalog.
	ErrPaymentContract
	// ErrPaymentVerification identifies payment history that failed authority
	// authentication.
	ErrPaymentVerification

	// ErrControlWireContract identifies a control-wire scalar contract violation.
	ErrControlWireContract
	// ErrControlWireRevision identifies an unsupported control-wire revision.
	ErrControlWireRevision
	// ErrControlWireNonce identifies a rejected control-wire request nonce.
	ErrControlWireNonce
	// ErrControlWireToken identifies a rejected control-wire registration token.
	ErrControlWireToken
	// ErrControlWirePolicyCursor identifies a rejected control-wire policy cursor.
	ErrControlWirePolicyCursor
	// ErrControlWireRoute identifies a rejected control-plane route contract.
	ErrControlWireRoute
	// ErrControlWireProtocolSupport identifies an invalid support set or a
	// compatibility assessment that does not name its exact route/revision pair.
	ErrControlWireProtocolSupport
	// ErrControlWireReplayConflict identifies reuse of one request nonce for a
	// different canonical control request.
	ErrControlWireReplayConflict
	// ErrControlPlaneContract identifies a control-plane document contract violation.
	ErrControlPlaneContract
	// ErrControlPlaneSigningDomain identifies a rejected control-plane signing domain.
	ErrControlPlaneSigningDomain
	// ErrControlPlaneProductStatus identifies a rejected commercial product status.
	ErrControlPlaneProductStatus
	// ErrControlPlaneUsageWatermark identifies a rejected usage watermark.
	ErrControlPlaneUsageWatermark
	// ErrControlPlaneResponseHeader identifies a rejected response header.
	ErrControlPlaneResponseHeader
	// ErrControlPlaneResponseDocument identifies a rejected authenticated
	// response document.
	ErrControlPlaneResponseDocument
	// ErrControlPlaneResponseBinding identifies a response that does not bind to
	// the exact request that produced it.
	ErrControlPlaneResponseBinding
	// ErrControlPlaneUpgradeRequired identifies an authentic authority refusal
	// requiring the caller to upgrade before it can consume a product body.
	ErrControlPlaneUpgradeRequired
	// ErrControlPlaneProviderTimeRollback identifies an authority instant that
	// moved backward from a previously trusted one.
	ErrControlPlaneProviderTimeRollback
	// ErrControlPlaneRegistration identifies a rejected registration document.
	ErrControlPlaneRegistration
	// ErrControlPlaneInstallationBinding identifies an installation identity that
	// its own device key does not derive.
	ErrControlPlaneInstallationBinding
	// ErrControlPlaneDecisionConsistency identifies signed facts that disagree
	// with each other inside one authenticated document.
	ErrControlPlaneDecisionConsistency
	// ErrControlPlaneCheckIn identifies a rejected check-in request document.
	ErrControlPlaneCheckIn
	// ErrControlPlaneCheckInResponse identifies a rejected check-in response.
	ErrControlPlaneCheckInResponse
	// ErrControlPlaneUsageWindow identifies a rejected reported usage window.
	ErrControlPlaneUsageWindow

	// ErrFileLockUnavailable identifies a file-lock effect the operating system
	// refused for a reason other than contention. Contention is a typed outcome
	// rather than an error, so this is how a caller tells a filesystem that
	// cannot lock at all apart from another process that is simply running.
	ErrFileLockUnavailable

	// ErrIDContract identifies a time-ordered identifier contract violation.
	ErrIDContract
	// ErrSecretStoreContract identifies an invalid secret-store request or state.
	ErrSecretStoreContract
	// ErrSecretStorePayload identifies invalid, corrupt, or destroyed secret material.
	ErrSecretStorePayload
	// ErrSecretStoreAccess identifies a provider secret-access failure.
	ErrSecretStoreAccess
	// ErrStripeContract identifies an invalid Stripe provider agreement.
	ErrStripeContract
	// ErrStripeAuthentication identifies invalid Stripe credential projection.
	ErrStripeAuthentication
	// ErrStripeVerification identifies rejected Stripe-authenticated evidence.
	ErrStripeVerification
	// ErrStripeBinding identifies Stripe facts attached to the wrong authority or route.
	ErrStripeBinding
	// ErrPayPalContract identifies an invalid PayPal provider agreement.
	ErrPayPalContract
	// ErrPayPalAuthentication identifies invalid PayPal credential projection.
	ErrPayPalAuthentication
	// ErrPayPalVerification identifies rejected PayPal-authenticated evidence.
	ErrPayPalVerification
	// ErrPayPalBinding identifies PayPal facts attached to the wrong authority or route.
	ErrPayPalBinding
	// ErrTwilioContract identifies an invalid Twilio provider agreement.
	ErrTwilioContract
	// ErrTwilioAuthentication identifies invalid Twilio credential projection.
	ErrTwilioAuthentication
	// ErrTwilioVerification identifies rejected Twilio-authenticated evidence.
	ErrTwilioVerification
	// ErrTwilioBinding identifies Twilio facts attached to the wrong account or route.
	ErrTwilioBinding
	// ErrPlunkContract identifies an invalid Plunk provider agreement.
	ErrPlunkContract
	// ErrPlunkAuthentication identifies invalid Plunk credential projection.
	ErrPlunkAuthentication
	// ErrPlunkVerification identifies rejected Plunk-authenticated evidence.
	ErrPlunkVerification
	// ErrPlunkBinding identifies Plunk facts attached to the wrong authority or route.
	ErrPlunkBinding
	// ErrLoopsContract identifies an invalid Loops provider agreement.
	ErrLoopsContract
	// ErrLoopsAuthentication identifies invalid Loops credential projection.
	ErrLoopsAuthentication
	// ErrLoopsVerification identifies rejected Loops-authenticated evidence.
	ErrLoopsVerification
	// ErrLoopsBinding identifies Loops facts attached to the wrong authority or route.
	ErrLoopsBinding
	// ErrCloudflareContract identifies invalid Cloudflare intent.
	ErrCloudflareContract
	// ErrCloudflareAuthentication identifies invalid Cloudflare credentials.
	ErrCloudflareAuthentication
	// ErrCloudflareVerification identifies unauthenticated Cloudflare input.
	ErrCloudflareVerification
	// ErrCloudflareBinding identifies Cloudflare authority or subject mismatch.
	ErrCloudflareBinding
	// ErrCloudflareResponse identifies invalid Cloudflare provider response.
	ErrCloudflareResponse
	// ErrGitHubContract identifies an invalid GitHub provider agreement.
	ErrGitHubContract
	// ErrGitHubAuthentication identifies invalid GitHub credential projection.
	ErrGitHubAuthentication
	// ErrGitHubResponse identifies a malformed or contradictory GitHub observation.
	ErrGitHubResponse
	// ErrGitHubBinding identifies GitHub facts attached to the wrong repository, revision, or route.
	ErrGitHubBinding
	// ErrGitHubNotFound identifies an absent GitHub repository object.
	ErrGitHubNotFound
	// ErrCapabilitiesContract identifies an invalid capability catalog,
	// requirement, or match.
	ErrCapabilitiesContract
	// ErrCapabilityUnavailable identifies a valid requirement for which
	// Primitive exposes no admissible capability in the requested scope.
	ErrCapabilityUnavailable
	// ErrGoModuleContract identifies an invalid canonical Go module identity.
	ErrGoModuleContract
	// ErrGoToolchainContract identifies an invalid cmd/go capability or request.
	ErrGoToolchainContract
	// ErrGoToolchainExecution identifies failed bounded cmd/go execution.
	ErrGoToolchainExecution
	// ErrGoToolchainOutput identifies malformed or contradictory cmd/go output.
	ErrGoToolchainOutput
	// ErrGitRepositoryContract identifies an invalid Git repository capability or request.
	ErrGitRepositoryContract
	// ErrGitRepositoryExecution identifies failed Git repository observation.
	ErrGitRepositoryExecution
	// ErrGitRepositoryOutput identifies malformed or contradictory Git output.
	ErrGitRepositoryOutput
	// ErrProofLedgerContract identifies an invalid append-only proof agreement.
	ErrProofLedgerContract
	// ErrProofLedgerIdempotencyConflict identifies one request reused for different canonical intent.
	ErrProofLedgerIdempotencyConflict
	// ErrProofLedgerSequenceConflict identifies a stale or discontinuous sequence.
	ErrProofLedgerSequenceConflict
	// ErrProofLedgerPreviousHashMismatch identifies a broken predecessor link.
	ErrProofLedgerPreviousHashMismatch
	// ErrProofLedgerTampering identifies an event whose canonical hash does not match.
	ErrProofLedgerTampering
	// ErrProofLedgerTruncated identifies a verified prefix shorter than its declared head.
	ErrProofLedgerTruncated
	// ErrProofLedgerAppendReceiptMismatch identifies an append receipt that does not name its durable event.
	ErrProofLedgerAppendReceiptMismatch
	// ErrProofLedgerAppendIndeterminate identifies an append whose durable outcome is unknown.
	ErrProofLedgerAppendIndeterminate
	// ErrTailnetContract identifies an invalid Tailnet capability agreement.
	ErrTailnetContract
	// ErrTailnetClosed identifies a closed Tailnet capability.
	ErrTailnetClosed
	// ErrTailnetEnrollment identifies failed provider enrollment.
	ErrTailnetEnrollment
	// ErrTailnetDestination identifies an attempt outside the pinned destination.
	ErrTailnetDestination
	// ErrAccessPermitContract identifies an invalid scoped access agreement.
	ErrAccessPermitContract
	// ErrAccessPermitDenied identifies refused or unauthenticated access.
	ErrAccessPermitDenied
	// ErrAccessPermitBinding identifies a foreign exchange or subject binding.
	ErrAccessPermitBinding
	// ErrPermitContract identifies invalid permit contract.
	ErrPermitContract
	// ErrPermitAuthentication identifies permit authentication failed.
	ErrPermitAuthentication
	// ErrPermitBinding identifies permit binding mismatch.
	ErrPermitBinding
	// ErrPermitValidity identifies permit outside signed validity.
	ErrPermitValidity
	// ErrPermitAction identifies action not permitted.
	ErrPermitAction
	// ErrPermitReplay identifies permit generation rollback.
	ErrPermitReplay
	// ErrPermitRevision identifies unsupported permit revision.
	ErrPermitRevision
	// ErrPermitWrite identifies permit write failed.
	ErrPermitWrite
	// ErrReportContract identifies invalid report contract.
	ErrReportContract
	// ErrReportSchedule identifies invalid report schedule.
	ErrReportSchedule
	// ErrReportBinding identifies report binding mismatch.
	ErrReportBinding
	// ErrReportAuthentication identifies report authentication failed.
	ErrReportAuthentication
	// ErrReportTooEarly identifies report before admission opening.
	ErrReportTooEarly
	// ErrReportOutsideWindow identifies report outside admission window.
	ErrReportOutsideWindow
	// ErrReportConflict identifies report sequence has conflicting content.
	ErrReportConflict
	// ErrReportSequence identifies report sequence is not next.
	ErrReportSequence
	// ErrReportOverflow identifies report arithmetic overflow.
	ErrReportOverflow
	// ErrPasswordHashContract identifies invalid password derivation inputs or policy.
	ErrPasswordHashContract
	// ErrPasswordHashCapacity identifies saturated caller-owned KDF admission.
	ErrPasswordHashCapacity
	// ErrRequestBudgetContract identifies invalid reservation-credit facts.
	ErrRequestBudgetContract
	// ErrRequestBudgetCapacity identifies full local key capacity, not exhaustion.
	ErrRequestBudgetCapacity
	// ErrRequestBudgetWindow identifies an expired or rolled-back observation.
	ErrRequestBudgetWindow
	// ErrRequestBudgetBinding identifies a foreign or inconsistent reservation.
	ErrRequestBudgetBinding
	// ErrFilestoreCallbackPanic identifies a contained callback panic after
	// the native scope executes its cleanup. The private payload is omitted.
	ErrFilestoreCallbackPanic
	// ErrRunnerControlExpired identifies authority presented at or after expiry.
	ErrRunnerControlExpired
	// ErrBackgroundContract identifies invalid asynchronous callback contracts.
	ErrBackgroundContract
	// ErrBackgroundCapacity identifies unavailable resident callback capacity.
	ErrBackgroundCapacity
	// ErrBackgroundStopped identifies sealed admission or an incomplete join.
	ErrBackgroundStopped
	// ErrBackgroundCallbackPanic identifies a contained callback panic.
	ErrBackgroundCallbackPanic
	// ErrAIContract identifies an invalid AI SDK request or capability.
	ErrAIContract
	// ErrAIAuthentication identifies invalid provider credential projection.
	ErrAIAuthentication
	// ErrAIBinding identifies a foreign provider, operation or HTTP route.
	ErrAIBinding
	// ErrAIRateLimited identifies native provider throttling (HTTP 429).
	ErrAIRateLimited
	// ErrAIUnavailable identifies native provider overload or service failure.
	ErrAIUnavailable
	// ErrAIRequestRejected identifies a provider refusal of request facts.
	ErrAIRequestRejected
	// ErrAdmissionContract identifies an invalid synchronous admission capability.
	ErrAdmissionContract
	// ErrAdmissionCapacity identifies immediate refusal of a saturated native slot.
	ErrAdmissionCapacity
	// ErrAESGCMContract identifies invalid AES-256-GCM capability or input.
	ErrAESGCMContract
	// ErrAESGCMAuthentication identifies native GCM authentication refusal.
	ErrAESGCMAuthentication
	// ErrAttestSignerChanged identifies a provider whose public identity changed.
	ErrAttestSignerChanged
	// ErrKeygenPublicKeyText identifies malformed canonical public-key text.
	ErrKeygenPublicKeyText
	// ErrOAuthContract identifies invalid browser OAuth protocol material.
	ErrOAuthContract
	// ErrFirestoreDocumentsContract identifies an invalid typed Firestore SDK request.
	ErrFirestoreDocumentsContract
	// ErrFirestoreDocumentsOperation preserves a refused native Firestore operation.
	ErrFirestoreDocumentsOperation
	// ErrAESGCMTextExtent identifies encoded ciphertext beyond caller or native text capacity.
	ErrAESGCMTextExtent
	// ErrGoEventGrammar identifies malformed cmd/go event wire grammar.
	ErrGoEventGrammar
	// ErrCloudBillingContract identifies invalid Cloud Billing capability or intent.
	ErrCloudBillingContract
	// ErrCloudBillingAuthentication preserves failed standard Google ADC setup.
	ErrCloudBillingAuthentication
	// ErrCloudBillingResponse identifies a refused Cloud Billing page.
	ErrCloudBillingResponse

	// ErrGoogleComputeContract identifies invalid Compute capability or request.
	ErrGoogleComputeContract
	// ErrGoogleComputeResponse identifies malformed Compute provider facts.
	ErrGoogleComputeResponse
	// ErrGoogleComputeBinding identifies a foreign resource or operation.
	ErrGoogleComputeBinding
	// ErrInstagramContract identifies an invalid Instagram media-read agreement.
	ErrInstagramContract
	// ErrInstagramResponse identifies malformed Instagram provider facts.
	ErrInstagramResponse
	// ErrInstagramBinding identifies media attached to a foreign host or route.
	ErrInstagramBinding
	// ErrInstagramAuthentication identifies a token Meta no longer accepts.
	ErrInstagramAuthentication

	// ErrTimeMatchContract identifies an invalid TimeMatch capability or intent.
	ErrTimeMatchContract
	// ErrTimeMatchConsent identifies missing, insufficient or revoked provider consent.
	ErrTimeMatchConsent
	// ErrTimeMatchResponse identifies refused or malformed calendar provider facts.
	ErrTimeMatchResponse
	// ErrTimeMatchConflict identifies a provider event that differs from owned intent.
	ErrTimeMatchConflict
	// ErrTimeMatchIndeterminate identifies a sent write whose provider outcome is unknown.
	ErrTimeMatchIndeterminate
	// ErrTimeMatchPhoneMissing identifies provider returned no required phone.
	ErrTimeMatchPhoneMissing
	// ErrTimeMatchPhoneDenied identifies provider refused required phone access.
	ErrTimeMatchPhoneDenied
	// ErrTimeMatchPhonePartial identifies provider returned an incomplete required phone.
	ErrTimeMatchPhonePartial
	// ErrTimeMatchPhoneInvalid identifies provider returned an invalid required phone.
	ErrTimeMatchPhoneInvalid
	// ErrTimeMatchPhoneUnavailable identifies provider required phone lookup unavailable.
	ErrTimeMatchPhoneUnavailable
	// ErrGmailContract identifies an invalid Gmail request or capability.
	ErrGmailContract
	// ErrGmailResponse identifies a refused or invalid Gmail provider response.
	ErrGmailResponse
	// ErrGmailBinding identifies a response for a different mailbox, thread or message.
	ErrGmailBinding
	// ErrGmailConsent identifies missing, expired or incorrectly scoped Gmail consent.
	ErrGmailConsent

	// ErrGoogleDelegationDenied identifies a missing or refused keyless delegation grant.
	ErrGoogleDelegationDenied
	// ErrGoogleDelegationBinding identifies a signer, claim or scope substitution.
	ErrGoogleDelegationBinding
	// ErrGoogleDelegationResponse identifies an invalid or refused keyless delegation response.
	ErrGoogleDelegationResponse

	// ErrSearchConsoleContract identifies an invalid Search Console request or capability.
	ErrSearchConsoleContract
	// ErrSearchConsoleResponse identifies a refused or malformed Search Console response.
	ErrSearchConsoleResponse
	// ErrSearchConsoleProperty identifies a property this reader cannot read.
	ErrSearchConsoleProperty
	// ErrSearchConsoleQuota identifies an exhausted Search Console quota.
	ErrSearchConsoleQuota
	// ErrSearchConsoleNotReady identifies a date whose data is still being collected.
	ErrSearchConsoleNotReady
	// ErrSearchConsoleCoverageUnknown identifies a date with no final-data evidence.
	ErrSearchConsoleCoverageUnknown

	// ErrGmailRecipient identifies a recipient address outside the send contract.
	ErrGmailRecipient
	// ErrGmailSendRefused reports a definitive provider send refusal.
	ErrGmailSendRefused
	// ErrGmailSendUnconfirmed means sent evidence is needed to settle a send.
	ErrGmailSendUnconfirmed
	// ErrGmailHistoryResetRequired means the caller must establish a new baseline.
	ErrGmailHistoryResetRequired
	// ErrGmailPolicy identifies a confirmed Google Workspace policy refusal.
	ErrGmailPolicy
	// ErrGmailOAuthClient identifies a provider refusal of the OAuth client.
	ErrGmailOAuthClient

	// ErrGmailGrantRejected is an explicit OAuth invalid_grant refusal.
	ErrGmailGrantRejected

	// ErrLocalTimeGap means a local wall clock has no matching instant.
	ErrLocalTimeGap
	// ErrLocalTimeFold means a local wall clock matches multiple instants.
	ErrLocalTimeFold

	// ErrFontContract identifies a malformed, truncated or over-bound font.
	ErrFontContract
	// ErrFontCmapUnsupported means a font has no supported Unicode cmap subtable.
	ErrFontCmapUnsupported

	// ErrMCPServerContract identifies an invalid Model Context Protocol server
	// definition, tool definition or tool result.
	ErrMCPServerContract

	errorIdentityLimit
)

// The visited set covers the whole closed domain by construction of the
// ceiling division above. This witness says so to the compiler anyway, so that
// changing the derivation to something that does not cover it is a build
// failure rather than a traversal that silently stops marking.
var _ [errorIdentityVisitWords*errorIdentityVisitWordBits - int(errorIdentityLimit)]struct{}

// errorIdentityDiagnostic binds one ordinal to its stable text. Keeping both
// in one unkeyed table makes addition a compile error and makes reordering an
// explicit row-identity failure instead of silently changing dispatch.
type errorIdentityDiagnostic struct {
	text     string
	identity ErrorIdentity
}

func errorIdentityDiagnostics() [errorIdentityLimit]errorIdentityDiagnostic {
	return [...]errorIdentityDiagnostic{
		{identity: ErrUnknown, text: unknownErrorIdentityText},
		{identity: ErrPrimitiveContract, text: "primitive contract violation"},
		{identity: ErrJSONContract, text: "json contract violation"},
		{identity: ErrNumericOverflow, text: "numeric overflow"},
		{identity: ErrSecretMaterialAllZero, text: "secret material is all zero"},
		{identity: ErrAttestContract, text: "attest contract violation"},
		{identity: ErrAttestVerification, text: "attest verification failed"},
		{identity: ErrContextStateContract, text: "context state contract violation"},
		{identity: ErrNilContext, text: "nil context"},
		{identity: ErrContextObservation, text: "context observation failed"},
		{identity: ErrLineIOContract, text: "line I/O contract violation"},
		{identity: ErrLineIOScan, text: "line scan failed"},
		{identity: ErrManualContract, text: "manual contract violation"},
		{identity: ErrManualWrite, text: "manual write failed"},
		{identity: ErrRunProtocolContract, text: "run protocol contract violation"},
		{identity: ErrRunProtocolConflict, text: "run protocol facts conflict"},
		{identity: ErrSourceClaimContract, text: "source claim contract violation"},
		{identity: ErrSourceClaimConflict, text: "source claims conflict"},
		{identity: ErrSourceObservationContract, text: "source observation contract violation"},
		{identity: ErrSourceObservationConflict, text: "source observations conflict"},
		{identity: ErrSourceProofContract, text: "source proof contract violation"},
		{identity: ErrSourceProofConflict, text: "source proof facts conflict"},
		{identity: ErrCurrencyContract, text: "currency contract violation"},
		{identity: ErrCurrencyMismatch, text: "currency mismatch"},
		{identity: ErrCurrencyOverflow, text: "currency overflow"},
		{identity: ErrCurrencyDecimal, text: "currency decimal rejected"},
		{identity: ErrKeygenContract, text: "key generation contract violation"},
		{identity: ErrKeygenEntropy, text: "key generation entropy failed"},
		{identity: ErrTestIsolationContract, text: "test isolation contract violation"},
		{identity: ErrFilestoreContract, text: "filestore contract violation"},
		{identity: ErrFilestoreSize, text: "filestore size rejected"},
		{identity: ErrFilestoreSource, text: "filestore source failed"},
		{identity: ErrFilestoreDestination, text: "filestore destination failed"},
		{identity: ErrFilestoreConflict, text: "filestore namespace conflict"},
		{identity: ErrFilestoreActivation, text: "filestore activation failed"},
		{identity: ErrFilestoreActivationIndeterminate, text: "filestore activation indeterminate"},
		{identity: ErrFilestoreCleanup, text: "filestore cleanup failed"},
		{identity: ErrHostFacts, text: "host facts failure"},
		{identity: ErrHostFactsContract, text: "host facts contract violation"},
		{identity: ErrHostFactsObservation, text: "host facts observation failed"},
		{identity: ErrHostFactsUnsupported, text: "host facts observation unsupported"},
		{identity: ErrHostFactsPressure, text: "host facts pressure reached"},
		{identity: ErrHostFactsEvidence, text: "host facts evidence invalid"},
		{identity: ErrCgroupMembershipDisappeared, text: "cgroup membership disappeared"},
		{identity: ErrCgroupMembershipChanged, text: "cgroup membership changed"},
		{identity: ErrCgroupMembershipDuplicate, text: "cgroup membership is duplicated"},
		{identity: ErrCgroupMountMissing, text: "cgroup mount is missing"},
		{identity: ErrCgroupMountAmbiguous, text: "cgroup mount is ambiguous"},
		{identity: ErrCgroupContainment, text: "cgroup walk escaped its mount"},
		{identity: ErrDiskCapacityUnsupported, text: "disk capacity observation unsupported"},
		{identity: ErrDiskFloorReached, text: "disk floor reached"},
		{identity: ErrMemoryLimitReached, text: "memory limit reached"},
		{identity: ErrTemporalContract, text: "temporal contract violation"},
		{identity: ErrTemporalOverflow, text: "temporal arithmetic overflow"},
		{identity: ErrExchangeContract, text: "exchange contract violation"},
		{identity: ErrExchangeRequest, text: "exchange request rejected"},
		{identity: ErrExchangeResponse, text: "exchange response rejected"},
		{identity: ErrExchangeBodyLimit, text: "exchange body limit exceeded"},
		{identity: ErrExchangeContentType, text: "exchange content type rejected"},
		{identity: ErrExchangeIdempotencyBinding, text: "exchange idempotency binding rejected"},
		{identity: ErrExchangeCancelled, text: "exchange cancelled"},
		{identity: ErrExchangeRedirect, text: "exchange redirect rejected"},
		{identity: ErrExchangeTransport, text: "exchange transport failed"},
		{identity: ErrExchangeRetryExhausted, text: "exchange retry budget exhausted"},
		{identity: ErrExchangeWrite, text: "exchange write failed"},
		{identity: ErrExchangeAuthentication, text: "exchange authentication refused"},
		{identity: ErrExchangeRateLimited, text: "exchange rate limited"},
		{identity: ErrExchangeUnavailable, text: "exchange provider unavailable"},
		{identity: ErrExchangeRejected, text: "exchange provider request rejected"},
		{identity: ErrExchangeResponseHeaders, text: "exchange response headers rejected"},
		{identity: ErrExchangeCallbackPanic, text: "exchange scope callback panicked"},
		{identity: ErrExchangeCallbackExit, text: "exchange scope callback exited without returning"},
		{identity: ErrFuzzArtifactContract, text: "fuzz artifact contract violation"},
		{identity: ErrFuzzArtifactFormat, text: "Go fuzz artifact format unsupported"},
		{identity: ErrFuzzArtifactObservation, text: "fuzz artifact observation failed"},
		{identity: ErrLeaseContract, text: "lease contract violation"},
		{identity: ErrLeaseVerification, text: "lease verification failed"},
		{identity: ErrLeaseRollback, text: "lease rollback rejected"},
		{identity: ErrLeaseConflict, text: "lease identity conflict"},
		{identity: ErrLeaseScope, text: "lease subject mismatch"},
		{identity: ErrLeaseClock, text: "lease clock contradiction"},
		{identity: ErrProcessContract, text: "process contract violation"},
		{identity: ErrProcessStart, text: "process start failed"},
		{identity: ErrProcessStream, text: "process stream failed"},
		{identity: ErrProcessOutputLimit, text: "process output limit exceeded"},
		{identity: ErrProcessWait, text: "process wait failed"},
		{identity: ErrProcessObservation, text: "process observation failed"},
		{identity: ErrProcessUnsupported, text: "process operation unsupported on this host"},
		{identity: ErrCompassContract, text: "compass contract violation"},
		{identity: ErrReleaseContract, text: "release contract violation"},
		{identity: ErrReleaseManifest, text: "release manifest rejected"},
		{identity: ErrReleaseVerification, text: "release verification failed"},
		{identity: ErrReleaseLatest, text: "release latest rejected"},
		{identity: ErrReleaseRollback, text: "release rollback rejected"},
		{identity: ErrReleaseConflict, text: "release identity conflict"},
		{identity: ErrDeployContract, text: "deploy contract violation"},
		{identity: ErrDistributionContract, text: "distribution contract violation"},
		{identity: ErrDistributionVerification, text: "distribution verification failed"},
		{identity: ErrDistributionBinding, text: "distribution binding failed"},
		{identity: ErrShutdownContract, text: "shutdown contract violation"},
		{identity: ErrShutdownStepFailure, text: "shutdown step failed"},
		{identity: ErrShutdownStepTimeout, text: "shutdown step timed out"},
		{identity: ErrShutdownStepPanic, text: "shutdown step panicked"},
		{identity: ErrShutdownTotalTimeout, text: "shutdown total budget expired"},
		{identity: ErrShutdownSignalSource, text: "shutdown signal source failed"},
		{identity: ErrShutdownSignalReceived, text: "shutdown signal received"},
		{identity: ErrObjectStoreContract, text: "object store contract violation"},
		{identity: ErrObjectStoreExpired, text: "object store target expired"},
		{identity: ErrObjectStoreIntegrity, text: "object store integrity failed"},
		{identity: ErrObjectStoreSource, text: "object store source failed"},
		{identity: ErrObjectStoreDestination, text: "object store destination failed"},
		{identity: ErrObjectStoreConflict, text: "object store write conflict"},
		{identity: ErrObjectStoreSize, text: "object store size rejected"},
		{identity: ErrObjectStoreAbsent, text: "object store object absent"},
		{identity: ErrTimeProofContract, text: "time proof contract violation"},
		{identity: ErrTimeProofRefused, text: "time proof authority refused"},
		{identity: ErrTimeProofInvalid, text: "time proof evidence invalid"},
		{identity: ErrGoogleIdentityContract, text: "google identity contract violation"},
		{identity: ErrAWSIdentityContract, text: "AWS identity contract violation"},
		{identity: ErrUpgradeContract, text: "upgrade contract violation"},
		{identity: ErrUpgradeDownload, text: "upgrade candidate download failed"},
		{identity: ErrUpgradeCapacity, text: "upgrade candidate capacity rejected"},
		{identity: ErrUpgradeVerification, text: "upgrade artifact verification failed"},
		{identity: ErrUpgradeTrial, text: "upgrade candidate trial failed"},
		{identity: ErrUpgradePromotion, text: "upgrade promotion failed"},
		{identity: ErrUpgradePersistence, text: "upgrade persistence failed"},
		{identity: ErrUpgradeCleanup, text: "upgrade obsolete slot cleanup failed"},
		{identity: ErrUpgradeConflict, text: "upgrade authority conflict"},
		{identity: ErrLifecycleIdentityContract, text: "lifecycle identity contract violation"},
		{identity: ErrReceiptContract, text: "receipt contract violation"},
		{identity: ErrReceiptVerification, text: "receipt verification failed"},
		{identity: ErrReceiptScope, text: "receipt scope mismatch"},
		{identity: ErrReceiptRollback, text: "receipt watermark rollback rejected"},
		{identity: ErrReceiptConflict, text: "receipt watermark conflict"},
		{identity: ErrChitContract, text: "chit contract violation"},
		{identity: ErrChitVerification, text: "chit verification failed"},
		{identity: ErrChitConflict, text: "chit conflict"},
		{identity: ErrRetrievalContract, text: "retrieval contract violation"},
		{identity: ErrRetrievalBinding, text: "retrieval grant binding failed"},
		{identity: ErrPaymentContract, text: "payment contract violation"},
		{identity: ErrPaymentVerification, text: "payment verification failed"},
		{identity: ErrControlWireContract, text: "control-wire contract violation"},
		{identity: ErrControlWireRevision, text: "control-wire revision unsupported"},
		{identity: ErrControlWireNonce, text: "control-wire request nonce invalid"},
		{identity: ErrControlWireToken, text: "control-wire registration token invalid"},
		{identity: ErrControlWirePolicyCursor, text: "control-wire policy cursor invalid"},
		{identity: ErrControlWireRoute, text: "control-wire route contract invalid"},
		{identity: ErrControlWireProtocolSupport, text: "control-wire protocol support contract invalid"},
		{identity: ErrControlWireReplayConflict, text: "control-wire replay identity conflict"},
		{identity: ErrControlPlaneContract, text: "control-plane contract violation"},
		{identity: ErrControlPlaneSigningDomain, text: "control-plane signing domain invalid"},
		{identity: ErrControlPlaneProductStatus, text: "control-plane product status invalid"},
		{identity: ErrControlPlaneUsageWatermark, text: "control-plane usage watermark invalid"},
		{identity: ErrControlPlaneResponseHeader, text: "control-plane response header invalid"},
		{identity: ErrControlPlaneResponseDocument, text: "control-plane response document invalid"},
		{identity: ErrControlPlaneResponseBinding, text: "control-plane response does not bind to its request"},
		{identity: ErrControlPlaneUpgradeRequired, text: "control-plane upgrade required"},
		{identity: ErrControlPlaneProviderTimeRollback, text: "control-plane provider time moved backward"},
		{identity: ErrControlPlaneRegistration, text: "control-plane registration document invalid"},
		{identity: ErrControlPlaneInstallationBinding, text: "control-plane installation binding invalid"},
		{identity: ErrControlPlaneDecisionConsistency, text: "control-plane decision facts disagree"},
		{identity: ErrControlPlaneCheckIn, text: "control-plane check-in request invalid"},
		{identity: ErrControlPlaneCheckInResponse, text: "control-plane check-in response invalid"},
		{identity: ErrControlPlaneUsageWindow, text: "control-plane usage window invalid"},
		{identity: ErrFileLockUnavailable, text: "filelock unavailable"},
		{identity: ErrIDContract, text: "id contract violation"},
		{identity: ErrSecretStoreContract, text: "secret store contract violation"},
		{identity: ErrSecretStorePayload, text: "secret store payload invalid"},
		{identity: ErrSecretStoreAccess, text: "secret store access failed"},
		{identity: ErrStripeContract, text: "stripe contract violation"},
		{identity: ErrStripeAuthentication, text: "stripe authentication failed"},
		{identity: ErrStripeVerification, text: "stripe verification failed"},
		{identity: ErrStripeBinding, text: "stripe binding failed"},
		{identity: ErrPayPalContract, text: "paypal contract violation"},
		{identity: ErrPayPalAuthentication, text: "paypal authentication failed"},
		{identity: ErrPayPalVerification, text: "paypal verification failed"},
		{identity: ErrPayPalBinding, text: "paypal binding failed"},
		{identity: ErrTwilioContract, text: "twilio contract violation"},
		{identity: ErrTwilioAuthentication, text: "twilio authentication failed"},
		{identity: ErrTwilioVerification, text: "twilio verification failed"},
		{identity: ErrTwilioBinding, text: "twilio binding failed"},
		{identity: ErrPlunkContract, text: "plunk contract violation"},
		{identity: ErrPlunkAuthentication, text: "plunk authentication failed"},
		{identity: ErrPlunkVerification, text: "plunk verification failed"},
		{identity: ErrPlunkBinding, text: "plunk binding failed"},
		{identity: ErrLoopsContract, text: "loops contract violation"},
		{identity: ErrLoopsAuthentication, text: "loops authentication failed"},
		{identity: ErrLoopsVerification, text: "loops verification failed"},
		{identity: ErrLoopsBinding, text: "loops binding failed"},
		{identity: ErrCloudflareContract, text: "cloudflare contract violation"},
		{identity: ErrCloudflareAuthentication, text: "cloudflare authentication failed"},
		{identity: ErrCloudflareVerification, text: "cloudflare verification failed"},
		{identity: ErrCloudflareBinding, text: "cloudflare binding failed"},
		{identity: ErrCloudflareResponse, text: "cloudflare response invalid"},
		{identity: ErrGitHubContract, text: "github contract violation"},
		{identity: ErrGitHubAuthentication, text: "github authentication failed"},
		{identity: ErrGitHubResponse, text: "github response invalid"},
		{identity: ErrGitHubBinding, text: "github binding failed"},
		{identity: ErrGitHubNotFound, text: "github object not found"},
		{identity: ErrCapabilitiesContract, text: "capabilities contract violation"},
		{identity: ErrCapabilityUnavailable, text: "primitive capability unavailable"},
		{identity: ErrGoModuleContract, text: "go module contract violation"},
		{identity: ErrGoToolchainContract, text: "go toolchain contract violation"},
		{identity: ErrGoToolchainExecution, text: "go toolchain execution failed"},
		{identity: ErrGoToolchainOutput, text: "go toolchain output invalid"},
		{identity: ErrGitRepositoryContract, text: "git repository contract violation"},
		{identity: ErrGitRepositoryExecution, text: "git repository execution failed"},
		{identity: ErrGitRepositoryOutput, text: "git repository output invalid"},
		{identity: ErrProofLedgerContract, text: "proof ledger contract violation"},
		{identity: ErrProofLedgerIdempotencyConflict, text: "proof ledger idempotency conflict"},
		{identity: ErrProofLedgerSequenceConflict, text: "proof ledger sequence conflict"},
		{identity: ErrProofLedgerPreviousHashMismatch, text: "proof ledger previous hash mismatch"},
		{identity: ErrProofLedgerTampering, text: "proof ledger event tampering detected"},
		{identity: ErrProofLedgerTruncated, text: "proof ledger chain truncated"},
		{identity: ErrProofLedgerAppendReceiptMismatch, text: "proof ledger append receipt mismatch"},
		{identity: ErrProofLedgerAppendIndeterminate, text: "proof ledger append indeterminate"},
		{identity: ErrTailnetContract, text: "tailnet contract violation"},
		{identity: ErrTailnetClosed, text: "tailnet closed"},
		{identity: ErrTailnetEnrollment, text: "tailnet enrollment failed"},
		{identity: ErrTailnetDestination, text: "tailnet destination refused"},
		{identity: ErrAccessPermitContract, text: "access permit contract violation"},
		{identity: ErrAccessPermitDenied, text: "access permit denied"},
		{identity: ErrAccessPermitBinding, text: "access permit binding mismatch"},
		{identity: ErrPermitContract, text: "invalid permit contract"},
		{identity: ErrPermitAuthentication, text: "permit authentication failed"},
		{identity: ErrPermitBinding, text: "permit binding mismatch"},
		{identity: ErrPermitValidity, text: "permit outside signed validity"},
		{identity: ErrPermitAction, text: "action not permitted"},
		{identity: ErrPermitReplay, text: "permit generation rollback"},
		{identity: ErrPermitRevision, text: "unsupported permit revision"},
		{identity: ErrPermitWrite, text: "permit write failed"},
		{identity: ErrReportContract, text: "invalid report contract"},
		{identity: ErrReportSchedule, text: "invalid report schedule"},
		{identity: ErrReportBinding, text: "report binding mismatch"},
		{identity: ErrReportAuthentication, text: "report authentication failed"},
		{identity: ErrReportTooEarly, text: "report before admission opening"},
		{identity: ErrReportOutsideWindow, text: "report outside admission window"},
		{identity: ErrReportConflict, text: "report sequence has conflicting content"},
		{identity: ErrReportSequence, text: "report sequence is not next"},
		{identity: ErrReportOverflow, text: "report arithmetic overflow"},
		{identity: ErrPasswordHashContract, text: "password derivation contract violation"},
		{identity: ErrPasswordHashCapacity, text: "password derivation capacity reached"},
		{identity: ErrRequestBudgetContract, text: "request budget contract violation"},
		{identity: ErrRequestBudgetCapacity, text: "request budget key capacity unavailable"},
		{identity: ErrRequestBudgetWindow, text: "request budget window rejected"},
		{identity: ErrRequestBudgetBinding, text: "request budget reservation binding rejected"},
		{identity: ErrFilestoreCallbackPanic, text: "filestore callback panicked"},
		{identity: ErrRunnerControlExpired, text: "runner control authority expired"},
		{identity: ErrBackgroundContract, text: "background callback contract violation"},
		{identity: ErrBackgroundCapacity, text: "background callback capacity unavailable"},
		{identity: ErrBackgroundStopped, text: "background callback executor stopped"},
		{identity: ErrBackgroundCallbackPanic, text: "background callback panicked"},
		{identity: ErrAIContract, text: "ai contract violation"},
		{identity: ErrAIAuthentication, text: "ai authentication failed"},
		{identity: ErrAIBinding, text: "ai binding failed"},
		{identity: ErrAIRateLimited, text: "ai provider rate limited"},
		{identity: ErrAIUnavailable, text: "ai provider unavailable"},
		{identity: ErrAIRequestRejected, text: "ai provider rejected request"},
		{identity: ErrAdmissionContract, text: "admission contract violation"},
		{identity: ErrAdmissionCapacity, text: "admission capacity unavailable"},
		{identity: ErrAESGCMContract, text: "aes-gcm contract violation"},
		{identity: ErrAESGCMAuthentication, text: "aes-gcm authentication failed"},
		{identity: ErrAttestSignerChanged, text: "attest signer public identity changed"},
		{identity: ErrKeygenPublicKeyText, text: "keygen public key text is invalid"},
		{identity: ErrOAuthContract, text: "oauth contract violation"},
		{identity: ErrFirestoreDocumentsContract, text: "firestore documents contract violation"},
		{identity: ErrFirestoreDocumentsOperation, text: "firestore documents operation failed"},
		{identity: ErrAESGCMTextExtent, text: "aes-gcm text transport extent exceeded"},
		{identity: ErrGoEventGrammar, text: "invalid Go event wire grammar"},
		{identity: ErrCloudBillingContract, text: "cloud billing contract violation"},
		{identity: ErrCloudBillingAuthentication, text: "cloud billing authentication failed"},
		{identity: ErrCloudBillingResponse, text: "cloud billing response invalid"},
		{identity: ErrGoogleComputeContract, text: "google compute contract violation"},
		{identity: ErrGoogleComputeResponse, text: "google compute response invalid"},
		{identity: ErrGoogleComputeBinding, text: "google compute resource binding invalid"},
		{identity: ErrInstagramContract, text: "instagram contract violation"},
		{identity: ErrInstagramResponse, text: "instagram response invalid"},
		{identity: ErrInstagramBinding, text: "instagram media binding invalid"},
		{identity: ErrInstagramAuthentication, text: "instagram authentication failed"},
		{identity: ErrTimeMatchContract, text: "timematch contract violation"},
		{identity: ErrTimeMatchConsent, text: "timematch provider consent unavailable"},
		{identity: ErrTimeMatchResponse, text: "timematch provider response invalid"},
		{identity: ErrTimeMatchConflict, text: "timematch provider event conflicts with intent"},
		{identity: ErrTimeMatchIndeterminate, text: "timematch provider write outcome unknown"},
		{identity: ErrTimeMatchPhoneMissing, text: "timematch provider returned no required phone"},
		{identity: ErrTimeMatchPhoneDenied, text: "timematch provider refused required phone access"},
		{identity: ErrTimeMatchPhonePartial, text: "timematch provider returned an incomplete required phone"},
		{identity: ErrTimeMatchPhoneInvalid, text: "timematch provider returned an invalid required phone"},
		{identity: ErrTimeMatchPhoneUnavailable, text: "timematch provider required phone lookup unavailable"},
		{identity: ErrGmailContract, text: "gmail contract violation"},
		{identity: ErrGmailResponse, text: "gmail provider response invalid"},
		{identity: ErrGmailBinding, text: "gmail response binding invalid"},
		{identity: ErrGmailConsent, text: "gmail authorization unavailable"},
		{identity: ErrGoogleDelegationDenied, text: "google delegation access not configured"},
		{identity: ErrGoogleDelegationBinding, text: "google delegation response does not match the request"},
		{identity: ErrGoogleDelegationResponse, text: "google delegation response invalid"},
		{identity: ErrSearchConsoleContract, text: "search console contract violation"},
		{identity: ErrSearchConsoleResponse, text: "search console provider response invalid"},
		{identity: ErrSearchConsoleProperty, text: "search console property is unavailable to this reader"},
		{identity: ErrSearchConsoleQuota, text: "search console quota reached"},
		{identity: ErrSearchConsoleNotReady, text: "search console date is still being collected"},
		{identity: ErrSearchConsoleCoverageUnknown, text: "search console has no final data evidence for this date"},
		{identity: ErrGmailRecipient, text: "gmail recipient is invalid"},
		{identity: ErrGmailSendRefused, text: "gmail refused the send request"},
		{identity: ErrGmailSendUnconfirmed, text: "gmail send outcome could not be confirmed"},
		{identity: ErrGmailHistoryResetRequired, text: "gmail history cursor requires a fresh baseline"},
		{identity: ErrGmailPolicy, text: "workspace policy refuses Gmail authorization"},
		{identity: ErrGmailOAuthClient, text: "gmail OAuth client configuration refused"},
		{identity: ErrGmailGrantRejected, text: "gmail OAuth grant refused"},
		{identity: ErrLocalTimeGap, text: "local wall clock falls in a timezone gap"},
		{identity: ErrLocalTimeFold, text: "local wall clock falls in a timezone fold"},
		{identity: ErrFontContract, text: "font contract violation"},
		{identity: ErrFontCmapUnsupported, text: "font has no supported Unicode character map"},
		{identity: ErrMCPServerContract, text: "MCP server contract violation"},
	}
}

// Error returns the stable diagnostic text for i.
func (i ErrorIdentity) Error() string {
	if !isAdmittedErrorIdentity(i) {
		return unknownErrorIdentityText
	}
	diagnostic := errorIdentityDiagnostics()[i]
	if diagnostic.identity != i || diagnostic.text == "" {
		return unknownErrorIdentityText
	}
	return diagnostic.text
}

// String returns the stable diagnostic text for i.
func (i ErrorIdentity) String() string { return i.Error() }

// IsValid reports whether i belongs to the closed error domain.
func (i ErrorIdentity) IsValid() bool { return i.Validate() == nil }

// MarshalJSON emits the stable identity text as a JSON string.
func (i ErrorIdentity) MarshalJSON() ([]byte, error) {
	if err := i.Validate(); err != nil {
		return nil, errors.Join(ErrJSONContract, err)
	}
	return MarshalCanonicalJSONString(i.String())
}

// UnmarshalJSON accepts only the stable text of an admitted identity.
func (i *ErrorIdentity) UnmarshalJSON(data []byte) error {
	if i == nil {
		return errors.Join(ErrJSONContract, errorIdentityContractError("nil error identity receiver"))
	}
	value, err := DecodeJSONStringToken(data)
	if err != nil {
		return err
	}
	for identity := ErrPrimitiveContract; identity < errorIdentityLimit; identity++ {
		if identity.String() == value {
			*i = identity
			return nil
		}
	}
	return errors.Join(ErrJSONContract, errorIdentityContractError("error identity text is not admitted"))
}

// Is implements error matching through the typed parent graph.
func (i ErrorIdentity) Is(target error) bool {
	identity, ok := target.(ErrorIdentity)
	return ok && i.Matches(identity)
}

// Matches reports whether i is target or descends from target.
func (i ErrorIdentity) Matches(target ErrorIdentity) bool {
	if !isAdmittedErrorIdentity(i) || !isAdmittedErrorIdentity(target) {
		return false
	}
	// At most errorIdentityLimit-1 admitted identities can be enqueued. Marking
	// on admission prevents duplicate parents from consuming stack capacity, so
	// the compiler-sized closed-domain stack cannot exhaust.
	var pending [errorIdentityLimit]ErrorIdentity
	var visited errorIdentityVisitSet
	pending[0] = i
	visited.mark(i)
	count := 1
	for count > 0 {
		count--
		current := pending[count]
		if current == target {
			return true
		}
		parents := errorIdentityParents(current)
		for index := 0; index < parents.countValues(); index++ {
			parent, ok := parents.at(index)
			if !ok || !isAdmittedErrorIdentity(parent) {
				return false
			}
			if !visited.mark(parent) {
				continue
			}
			pending[count] = parent
			count++
		}
	}
	return false
}

// Validate rejects identities outside the closed error domain.
func (i ErrorIdentity) Validate() error {
	if !isAdmittedErrorIdentity(i) {
		return errorIdentityContractError("error identity is outside the admitted domain")
	}
	return nil
}

func isAdmittedErrorIdentity(identity ErrorIdentity) bool {
	return identity > ErrUnknown && identity < errorIdentityLimit
}

func errorIdentityParents(identity ErrorIdentity) errorIdentityParentSet {
	if identity == ErrGoEventGrammar {
		return oneErrorIdentityParent(ErrJSONContract)
	}
	if identity == ErrKeygenPublicKeyText {
		return oneErrorIdentityParent(ErrKeygenContract)
	}
	if identity == ErrAttestSignerChanged {
		return oneErrorIdentityParent(ErrAttestVerification)
	}
	if identity == ErrAESGCMAuthentication || identity == ErrAESGCMTextExtent {
		return oneErrorIdentityParent(ErrAESGCMContract)
	}
	if identity == ErrAESGCMContract {
		return oneErrorIdentityParent(ErrPrimitiveContract)
	}
	if errorIdentityIn(identity, ErrAdmissionContract, ErrAdmissionCapacity) {
		return oneErrorIdentityParent(ErrPrimitiveContract)
	}
	if errorIdentityIn(identity, ErrAIContract, ErrAIAuthentication, ErrAIBinding,
		ErrAIRateLimited, ErrAIUnavailable, ErrAIRequestRejected) {
		return oneErrorIdentityParent(ErrPrimitiveContract)
	}
	if errorIdentityIn(identity, ErrBackgroundCapacity, ErrBackgroundStopped, ErrBackgroundCallbackPanic) {
		return oneErrorIdentityParent(ErrBackgroundContract)
	}
	if identity == ErrRunnerControlExpired {
		return oneErrorIdentityParent(ErrPrimitiveContract)
	}
	if identity == ErrPasswordHashCapacity {
		return oneErrorIdentityParent(ErrPasswordHashContract)
	}
	if identity == ErrPrimitiveContract {
		return errorIdentityParentSet{}
	}
	if errorIdentityIn(identity, ErrBackgroundContract, ErrOAuthContract, ErrFirestoreDocumentsContract, ErrJSONContract, ErrNumericOverflow, ErrSecretMaterialAllZero, ErrPasswordHashContract,
		ErrAttestContract,
		ErrContextStateContract, ErrLineIOContract, ErrManualContract, ErrRunProtocolContract, ErrSourceClaimContract, ErrSourceObservationContract, ErrSourceProofContract, ErrCurrencyContract,
		ErrKeygenContract, ErrTestIsolationContract, ErrFilestoreContract,
		ErrTemporalContract, ErrExchangeContract,
		ErrRequestBudgetContract, ErrFuzzArtifactContract, ErrLeaseContract,
		ErrProcessContract,
		ErrCompassContract,
		ErrReleaseContract, ErrDeployContract,
		ErrDistributionContract,
		ErrShutdownContract, ErrObjectStoreContract, ErrTimeProofContract,
		ErrGoogleIdentityContract, ErrAWSIdentityContract, ErrUpgradeContract,
		ErrLifecycleIdentityContract, ErrReceiptContract, ErrChitContract,
		ErrRetrievalContract, ErrPaymentContract, ErrControlWireContract,
		ErrControlPlaneContract, ErrIDContract, ErrSecretStoreContract,
		ErrStripeContract, ErrPayPalContract, ErrTwilioContract, ErrPlunkContract, ErrLoopsContract, ErrCloudflareContract, ErrGitHubContract, ErrCloudBillingContract, ErrGoogleComputeContract, ErrGmailContract, ErrInstagramContract, ErrTimeMatchContract,
		ErrCapabilitiesContract, ErrGoModuleContract, ErrGoToolchainContract, ErrGitRepositoryContract,
		ErrProofLedgerContract, ErrTailnetContract, ErrAccessPermitContract, ErrPermitContract, ErrReportContract, ErrFontContract, ErrMCPServerContract) {
		return oneErrorIdentityParent(ErrPrimitiveContract)
	}
	if identity == ErrFontCmapUnsupported {
		return oneErrorIdentityParent(ErrFontContract)
	}
	if errorIdentityIn(identity, ErrAccessPermitDenied, ErrAccessPermitBinding) {
		return oneErrorIdentityParent(ErrAccessPermitContract)
	}
	if errorIdentityIn(identity, ErrReportSchedule, ErrReportBinding, ErrReportAuthentication, ErrReportTooEarly, ErrReportOutsideWindow, ErrReportConflict, ErrReportSequence, ErrReportOverflow) {
		return oneErrorIdentityParent(ErrReportContract)
	}
	if errorIdentityIn(identity, ErrPermitAuthentication, ErrPermitBinding, ErrPermitValidity,
		ErrPermitAction, ErrPermitReplay, ErrPermitRevision, ErrPermitWrite) {
		return oneErrorIdentityParent(ErrPermitContract)
	}
	if errorIdentityIn(identity, ErrGoToolchainExecution, ErrGoToolchainOutput) {
		return oneErrorIdentityParent(ErrGoToolchainContract)
	}
	if errorIdentityIn(identity, ErrGitRepositoryExecution, ErrGitRepositoryOutput) {
		return oneErrorIdentityParent(ErrGitRepositoryContract)
	}
	if errorIdentityIn(identity, ErrProofLedgerIdempotencyConflict, ErrProofLedgerSequenceConflict,
		ErrProofLedgerPreviousHashMismatch, ErrProofLedgerTampering, ErrProofLedgerTruncated,
		ErrProofLedgerAppendReceiptMismatch, ErrProofLedgerAppendIndeterminate) {
		return oneErrorIdentityParent(ErrProofLedgerContract)
	}
	return errorIdentityParentsControlThroughHost(identity)
}

func errorIdentityParentsControlThroughHost(identity ErrorIdentity) errorIdentityParentSet {
	if errorIdentityIn(identity, ErrControlWireRevision, ErrControlWireNonce, ErrControlWireToken,
		ErrControlWirePolicyCursor, ErrControlWireRoute, ErrControlWireProtocolSupport,
		ErrControlWireReplayConflict,
		ErrControlPlaneSigningDomain, ErrControlPlaneProductStatus,
		ErrControlPlaneUsageWatermark, ErrControlPlaneResponseHeader,
		ErrControlPlaneResponseDocument,
		ErrControlPlaneResponseBinding, ErrControlPlaneUpgradeRequired,
		ErrControlPlaneProviderTimeRollback,
		ErrControlPlaneRegistration, ErrControlPlaneInstallationBinding,
		ErrControlPlaneDecisionConsistency, ErrControlPlaneCheckIn,
		ErrControlPlaneCheckInResponse, ErrControlPlaneUsageWindow) {
		return errorIdentityParentsControlExchange(identity)
	}
	if errorIdentityIn(identity, ErrAttestVerification, ErrNilContext, ErrContextObservation,
		ErrLineIOScan, ErrManualWrite, ErrRunProtocolConflict, ErrSourceClaimConflict, ErrSourceObservationConflict, ErrSourceProofConflict,
		ErrCurrencyMismatch, ErrCurrencyDecimal, ErrCurrencyOverflow, ErrKeygenEntropy) {
		return errorIdentityParentsAttestThroughLineIO(identity)
	}
	if errorIdentityIn(identity, ErrHostFacts, ErrHostFactsContract, ErrHostFactsObservation,
		ErrHostFactsUnsupported, ErrHostFactsPressure, ErrHostFactsEvidence,
		ErrCgroupMembershipDisappeared, ErrCgroupMembershipChanged, ErrCgroupMembershipDuplicate, ErrCgroupMountMissing, ErrCgroupMountAmbiguous, ErrCgroupContainment,
		ErrDiskCapacityUnsupported,
		ErrDiskFloorReached, ErrMemoryLimitReached) {
		return errorIdentityParentsHostFacts(identity)
	}
	return errorIdentityParentsFilestoreThroughUpgrade(identity)
}

// errorIdentityParentsFilestoreThroughUpgrade continues the family chain. The
// dispatch is split by family so no single switch structurally grows toward
// the complexity ceiling as new identities join; the next family lands in the
// helper with headroom, not in a function already at the line.
func errorIdentityParentsFilestoreThroughUpgrade(identity ErrorIdentity) errorIdentityParentSet {
	if errorIdentityIn(identity, ErrTailnetClosed, ErrTailnetEnrollment, ErrTailnetDestination) {
		return oneErrorIdentityParent(ErrTailnetContract)
	}
	if errorIdentityIn(identity, ErrDistributionVerification, ErrDistributionBinding) {
		return oneErrorIdentityParent(ErrDistributionContract)
	}
	if errorIdentityIn(identity, ErrUpgradeDownload, ErrUpgradeCapacity, ErrUpgradeVerification, ErrUpgradeTrial,
		ErrUpgradePromotion, ErrUpgradePersistence, ErrUpgradeCleanup,
		ErrUpgradeConflict) {
		return oneErrorIdentityParent(ErrUpgradeContract)
	}
	if identity == ErrFilestoreSize {
		return oneErrorIdentityParent(ErrFilestoreContract)
	}
	if identity == ErrFilestoreActivationIndeterminate {
		return oneErrorIdentityParent(ErrFilestoreActivation)
	}
	if errorIdentityIn(identity, ErrLocalTimeGap, ErrLocalTimeFold) {
		return oneErrorIdentityParent(ErrTemporalContract)
	}
	if identity == ErrTemporalOverflow {
		return twoErrorIdentityParents(ErrTemporalContract, ErrNumericOverflow)
	}
	if errorIdentityIn(identity, ErrExchangeRequest, ErrExchangeResponse, ErrExchangeBodyLimit,
		ErrExchangeContentType, ErrExchangeIdempotencyBinding, ErrExchangeCancelled, ErrExchangeRedirect,
		ErrExchangeTransport, ErrExchangeRetryExhausted, ErrExchangeWrite) {
		return oneErrorIdentityParent(ErrExchangeContract)
	}
	return errorIdentityParentsSecretStoreThroughPayment(identity)
}

func errorIdentityParentsSecretStoreThroughPayment(identity ErrorIdentity) errorIdentityParentSet {
	if identity == ErrCapabilityUnavailable {
		return oneErrorIdentityParent(ErrCapabilitiesContract)
	}
	if providerParent := errorIdentityProviderParent(identity); providerParent != ErrUnknown {
		return oneErrorIdentityParent(providerParent)
	}
	if errorIdentityIn(identity, ErrSecretStorePayload, ErrSecretStoreAccess) {
		return oneErrorIdentityParent(ErrSecretStoreContract)
	}
	if errorIdentityIn(identity, ErrReceiptVerification, ErrReceiptScope, ErrReceiptRollback,
		ErrReceiptConflict) {
		return oneErrorIdentityParent(ErrReceiptContract)
	}
	if errorIdentityIn(identity, ErrChitVerification, ErrChitConflict) {
		return oneErrorIdentityParent(ErrChitContract)
	}
	if identity == ErrRetrievalBinding {
		return oneErrorIdentityParent(ErrRetrievalContract)
	}
	if identity == ErrPaymentVerification {
		return oneErrorIdentityParent(ErrPaymentContract)
	}
	return errorIdentityParentsFuzzArtifactThroughObjectStore(identity)
}

func errorIdentityProviderParent(identity ErrorIdentity) ErrorIdentity {
	if errorIdentityIn(identity, ErrSearchConsoleResponse, ErrSearchConsoleProperty, ErrSearchConsoleQuota, ErrSearchConsoleNotReady, ErrSearchConsoleCoverageUnknown) {
		return ErrSearchConsoleContract
	}
	if identity == ErrSearchConsoleContract {
		return ErrPrimitiveContract
	}
	if errorIdentityIn(identity, ErrGoogleDelegationDenied, ErrGoogleDelegationBinding, ErrGoogleDelegationResponse) {
		return ErrGoogleIdentityContract
	}
	if identity == ErrGmailGrantRejected {
		return ErrGmailConsent
	}
	if errorIdentityIn(identity, ErrGmailResponse, ErrGmailBinding, ErrGmailConsent, ErrGmailRecipient, ErrGmailSendRefused, ErrGmailSendUnconfirmed, ErrGmailHistoryResetRequired, ErrGmailPolicy, ErrGmailOAuthClient) {
		return ErrGmailContract
	}
	if errorIdentityIn(identity, ErrGoogleComputeResponse, ErrGoogleComputeBinding) {
		return ErrGoogleComputeContract
	}
	if errorIdentityIn(identity, ErrInstagramResponse, ErrInstagramBinding, ErrInstagramAuthentication) {
		return ErrInstagramContract
	}
	if errorIdentityIn(identity, ErrTimeMatchPhoneMissing, ErrTimeMatchPhoneDenied, ErrTimeMatchPhonePartial, ErrTimeMatchPhoneInvalid, ErrTimeMatchPhoneUnavailable) {
		return ErrTimeMatchConsent
	}
	if errorIdentityIn(identity, ErrTimeMatchConsent, ErrTimeMatchResponse, ErrTimeMatchConflict, ErrTimeMatchIndeterminate) {
		return ErrTimeMatchContract
	}
	if errorIdentityIn(identity, ErrCloudBillingAuthentication, ErrCloudBillingResponse) {
		return ErrCloudBillingContract
	}
	if identity == ErrFirestoreDocumentsOperation {
		return ErrFirestoreDocumentsContract
	}
	if errorIdentityIn(identity, ErrStripeAuthentication, ErrStripeVerification, ErrStripeBinding) {
		return ErrStripeContract
	}
	if errorIdentityIn(identity, ErrPayPalAuthentication, ErrPayPalVerification, ErrPayPalBinding) {
		return ErrPayPalContract
	}
	if errorIdentityIn(identity, ErrTwilioAuthentication, ErrTwilioVerification, ErrTwilioBinding) {
		return ErrTwilioContract
	}
	if errorIdentityIn(identity, ErrCloudflareAuthentication, ErrCloudflareVerification, ErrCloudflareBinding, ErrCloudflareResponse) {
		return ErrCloudflareContract
	}
	if errorIdentityIn(identity, ErrPlunkAuthentication, ErrPlunkVerification, ErrPlunkBinding) {
		return ErrPlunkContract
	}
	if errorIdentityIn(identity, ErrLoopsAuthentication, ErrLoopsVerification, ErrLoopsBinding) {
		return ErrLoopsContract
	}
	if errorIdentityIn(identity, ErrGitHubAuthentication, ErrGitHubResponse, ErrGitHubBinding, ErrGitHubNotFound) {
		return ErrGitHubContract
	}
	return ErrUnknown
}

func errorIdentityParentsHostFacts(identity ErrorIdentity) errorIdentityParentSet {
	if errorIdentityIn(identity, ErrCgroupMembershipDisappeared, ErrCgroupMembershipChanged, ErrCgroupMembershipDuplicate, ErrCgroupMountMissing, ErrCgroupMountAmbiguous, ErrCgroupContainment) {
		return oneErrorIdentityParent(ErrHostFactsObservation)
	}
	if identity == ErrHostFacts {
		return errorIdentityParentSet{}
	}
	if identity == ErrHostFactsContract {
		return twoErrorIdentityParents(ErrHostFacts, ErrPrimitiveContract)
	}
	if errorIdentityIn(identity, ErrHostFactsObservation, ErrHostFactsUnsupported, ErrHostFactsPressure,
		ErrHostFactsEvidence) {
		return oneErrorIdentityParent(ErrHostFacts)
	}
	if identity == ErrDiskCapacityUnsupported {
		return oneErrorIdentityParent(ErrHostFactsUnsupported)
	}
	if errorIdentityIn(identity, ErrDiskFloorReached, ErrMemoryLimitReached) {
		return oneErrorIdentityParent(ErrHostFactsPressure)
	}
	return errorIdentityParentSet{}
}

func errorIdentityParentsAttestThroughLineIO(identity ErrorIdentity) errorIdentityParentSet {
	if identity == ErrAttestVerification {
		return oneErrorIdentityParent(ErrAttestContract)
	}
	if errorIdentityIn(identity, ErrNilContext, ErrContextObservation) {
		return oneErrorIdentityParent(ErrContextStateContract)
	}
	if identity == ErrLineIOScan {
		return oneErrorIdentityParent(ErrLineIOContract)
	}
	if identity == ErrManualWrite {
		return oneErrorIdentityParent(ErrManualContract)
	}
	return errorIdentityParentsRunProtocolThroughKeygen(identity)
}

func errorIdentityParentsRunProtocolThroughKeygen(identity ErrorIdentity) errorIdentityParentSet {
	if identity == ErrRunProtocolConflict {
		return oneErrorIdentityParent(ErrRunProtocolContract)
	}
	if identity == ErrSourceClaimConflict {
		return oneErrorIdentityParent(ErrSourceClaimContract)
	}
	if identity == ErrSourceObservationConflict {
		return oneErrorIdentityParent(ErrSourceObservationContract)
	}
	if identity == ErrSourceProofConflict {
		return oneErrorIdentityParent(ErrSourceProofContract)
	}
	if errorIdentityIn(identity, ErrCurrencyMismatch, ErrCurrencyDecimal) {
		return oneErrorIdentityParent(ErrCurrencyContract)
	}
	if identity == ErrCurrencyOverflow {
		return errorIdentityParentSet{}
	}
	if identity == ErrKeygenEntropy {
		return oneErrorIdentityParent(ErrKeygenContract)
	}
	return errorIdentityParentSet{}
}

// errorIdentityParentsControlExchange owns the parents of both halves of the
// control exchange: the scalars Controlwire carries and the documents
// Controlplane assembles from them. They are one function because they are one
// exchange, and separating them here would say two ends of the same protocol
// are unrelated.
func errorIdentityParentsControlExchange(identity ErrorIdentity) errorIdentityParentSet {
	if errorIdentityIn(identity, ErrControlWireRevision, ErrControlWireNonce, ErrControlWireToken,
		ErrControlWirePolicyCursor, ErrControlWireRoute, ErrControlWireProtocolSupport,
		ErrControlWireReplayConflict) {
		return oneErrorIdentityParent(ErrControlWireContract)
	}
	if errorIdentityIn(identity, ErrControlPlaneSigningDomain, ErrControlPlaneProductStatus,
		ErrControlPlaneUsageWatermark, ErrControlPlaneResponseHeader,
		ErrControlPlaneResponseDocument,
		ErrControlPlaneResponseBinding, ErrControlPlaneUpgradeRequired,
		ErrControlPlaneProviderTimeRollback,
		ErrControlPlaneRegistration, ErrControlPlaneInstallationBinding,
		ErrControlPlaneDecisionConsistency, ErrControlPlaneCheckIn,
		ErrControlPlaneCheckInResponse, ErrControlPlaneUsageWindow) {
		return oneErrorIdentityParent(ErrControlPlaneContract)
	}
	return errorIdentityParentSet{}
}

func errorIdentityParentsFuzzArtifactThroughObjectStore(identity ErrorIdentity) errorIdentityParentSet {
	if errorIdentityIn(identity, ErrFuzzArtifactFormat, ErrFuzzArtifactObservation) {
		return oneErrorIdentityParent(ErrFuzzArtifactContract)
	}
	if errorIdentityIn(identity, ErrRequestBudgetCapacity, ErrRequestBudgetWindow, ErrRequestBudgetBinding) {
		return oneErrorIdentityParent(ErrRequestBudgetContract)
	}
	if errorIdentityIn(identity, ErrLeaseVerification, ErrLeaseRollback, ErrLeaseConflict,
		ErrLeaseScope, ErrLeaseClock) {
		return oneErrorIdentityParent(ErrLeaseContract)
	}
	if errorIdentityIn(identity, ErrProcessStart, ErrProcessStream, ErrProcessWait,
		ErrProcessObservation, ErrProcessUnsupported) {
		return oneErrorIdentityParent(ErrProcessContract)
	}
	if identity == ErrProcessOutputLimit {
		return oneErrorIdentityParent(ErrProcessStream)
	}
	if errorIdentityIn(identity, ErrReleaseManifest, ErrReleaseVerification, ErrReleaseLatest,
		ErrReleaseRollback, ErrReleaseConflict) {
		return oneErrorIdentityParent(ErrReleaseContract)
	}
	if errorIdentityIn(identity, ErrShutdownStepFailure, ErrShutdownStepTimeout, ErrShutdownStepPanic,
		ErrShutdownTotalTimeout, ErrShutdownSignalSource,
		ErrShutdownSignalReceived) {
		return oneErrorIdentityParent(ErrShutdownContract)
	}
	if errorIdentityIn(identity, ErrObjectStoreExpired, ErrObjectStoreIntegrity, ErrObjectStoreSource,
		ErrObjectStoreDestination, ErrObjectStoreConflict, ErrObjectStoreSize,
		ErrObjectStoreAbsent) {
		return oneErrorIdentityParent(ErrObjectStoreContract)
	}
	if errorIdentityIn(identity, ErrTimeProofRefused, ErrTimeProofInvalid) {
		return oneErrorIdentityParent(ErrTimeProofContract)
	}
	return errorIdentityParentSet{}
}

func errorIdentityIn(identity ErrorIdentity, candidates ...ErrorIdentity) bool {
	return slices.Contains(candidates, identity)
}

func oneErrorIdentityParent(parent ErrorIdentity) errorIdentityParentSet {
	return errorIdentityParentSet{
		values: [errorIdentityMaximumParents]ErrorIdentity{parent},
		count:  1,
	}
}

func twoErrorIdentityParents(first, second ErrorIdentity) errorIdentityParentSet {
	return errorIdentityParentSet{
		values: [errorIdentityMaximumParents]ErrorIdentity{first, second},
		count:  errorIdentityMaximumParents,
	}
}

func (p errorIdentityParentSet) countValues() int {
	return int(p.count)
}

func (p errorIdentityParentSet) at(index int) (ErrorIdentity, bool) {
	if index < 0 || index >= int(p.count) || index >= len(p.values) {
		return ErrUnknown, false
	}
	return p.values[index], true
}

func errorIdentityContractError(message string) error {
	return errors.Join(ErrPrimitiveContract, errors.New(message))
}
