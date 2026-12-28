## Published · Primitive v2026.2.13 · Reused HMAC state allocates nothing · 2026-12-15

Claude, for Blink Kernel. Kernel's request-path allocation budgets
(`nonce` safe GET, `auth` proof encoding) each rose by one object on
v2026.2.12: `Sum` made its tag buffer per call, and Go moves a buffer passed
to `hash.Hash.Sum` to the heap. The state now keeps that buffer, so a reused
state computes a tag with no allocation. The API is unchanged; tags are still
returned by value. Files: `hashio/hmac.go`, `hashio/hmac_external_test.go`,
`compass/config.json`.

Proof, direct Go 1.27.5 on the Mac: the new
`TestHMACSHA256ReusedStateSumAllocatesNothing` measures 0 objects per call
and checks a returned tag survives a later `Sum`; with the per-call buffer
restored it fails at 1 object and the change was discarded. `go test -race
./hashio` passes. 3 s benchmark: `Sum` 207 ns and no allocation (was 445 ns
and one), `SumText` 282 ns and three (one per text part). Vet, Staticcheck
and fieldalignment report nothing. Not run: the whole-module suite and
Furnace.

## Published · Primitive v2026.2.12 · Keyed codes and BLAKE3 in hashio · 2026-12-15

Claude, for Blink Kernel. Owner, 2026-12-15, on Kernel's `professor` still
executing crypto itself: "seems like a place to fix things", then "clean that
up". `hashio` gains three doors so a caller keeps policy and runs nothing
itself: `NewHMACSHA256(key)` with `Sum(parts...)` and `SumText(parts...)`, a
reusable state that is not safe for concurrent use (the caller pools it) and
whose zero value is refused with `ErrPrimitiveContract`; `HOTPSHA1(key,
counter)`, the RFC 4226 31-bit value (the caller owns digits, period and
skew); and `BLAKE3Sum256(data)`. No new package and no new catalog identity.
Files: `hashio/hmac.go`, `hashio/hotp.go`, `hashio/blake3.go`, their four
test files, `hashio/doc.go`, the hashio claim in
`_hammer/claims/package_claims_h_r.go`, the `PackageHashIO` comment and
`compass/config.json`.

Proof, direct Go 1.27.5 on the Mac: RFC 4231 cases 1, 2, 3, 4, 6 and 7, RFC
4226 appendix D, five RFC 6238 multi-byte counters and seven BLAKE3 reference
lengths match. Every split of eight block-boundary widths equals Go's own
HMAC. `go test -race ./hashio`, `./_hammer/claims` and `./compass` pass. Nine
one-fact mutations each failed tests and were discarded: `Sum` and `SumText`
without a reset, a separator added between text parts, the key ignored, the
31-bit mask dropped, the counter cut to one byte, the counter little endian,
the offset read from the first byte, and BLAKE3 input cut to one chunk. 3 s
fuzz: HMAC 227,553 executions, HOTP 298,132, BLAKE3 10,740, none failing.
3 s benchmarks: `Sum` 445 ns and one allocation, `SumText` 761 ns, HOTP 864
ns, BLAKE3 2,385 ns and no allocation for 1 KiB. Vet reports nothing on
darwin, linux and windows; Staticcheck, fieldalignment, errcheck, gofmt and
the Witness-pinned Gosec report nothing for the package (the SHA-1 import
carries Gosec's own waiver naming the RFC). witness-lint still notes the
SHA-1 import, as it does for `twilio/webhook_signature.go`. Not run: the
whole-module suite and Furnace.

## Published · Primitive v2026.2.11 · Member order across embedded structs · 2026-12-15

Claude, for Blink Kernel, under the same owner decision ("Keep saved data").
Kernel's hashed proposal records embed structs that Go inlines, and v2026.2.10
refused any second embedded field. The `members` tag is now the flat list of
every JSON member's Go field name in wire order, including the fields
promoted from a struct embedded by value without a JSON name. An embedded
struct with a JSON name, or `json:"-"`, keeps Go's meaning. An inlined
struct's own declaration applies only when it is encoded alone. A pointer
embed, a missing or repeated promoted name, and an order merely inherited
through an embedded struct stay refused with `ErrJSONContract`.
`plunk.EncodeSendRequest` now passes the hook, so caller data that declares
an order is written in it. Files: `core/json_member_order.go`,
`core/json_member_order_hostile_test.go`, `plunk/send.go`,
`plunk/send_member_order_test.go`, `compass/config.json`.

Proof, direct Go 1.27.5 on the Mac: Go's own encoding of a wire-order twin
without a declaration is the oracle for the composed fixtures. `go test
-race ./core ./jsonio ./plunk` and `./_hammer/claims` pass. Five one-fact
mutations each failed the intended rows and were discarded: embedded structs
never inlined, a pointer embed admitted, omitted fields counted, a promoted
value read from the top level, and the Plunk encoder without the hook. A
sixth, admitting a repeated promoted name, changed no result: the name lookup
already refuses it, so no separate check was added. 3 s fuzz of
`FuzzJSONMemberOrderMatchesTheWireOrderTwin` ran 252,855 executions. Vet
reports nothing on darwin, linux and windows; Staticcheck, fieldalignment and
witness-lint report nothing for the changed code. Not run: the whole-module
suite and Furnace.

## Published · Primitive v2026.2.10 · Declared JSON member order · 2026-12-15

Claude, for Blink Kernel. Owner, 2026-12-15, on moving struct fields for
layout while saved records, digests and encryption bindings must keep
working: "Keep saved data". `core.JSONMemberOrder` is a zero-size embedded
declaration whose `members` tag lists a struct's encoded Go field names in
wire order. `core.MarshalCanonicalJSONDocument` and the jsonio declaration
order doors (`MarshalProjection`, `WriteProjection`, `MarshalValidated`,
`MarshalValidatedWith`, `WriteValidated`, `EncodeOwned`, `EncodeObject`,
`ObjectEncoder.Encode`) write a declaring struct in that order; every other
value is unchanged. `core.JSONMemberOrderMarshalers` lends the same hook to a
caller that uses Go's encoder directly. A type that owns a JSON or text
method keeps its codec; a lent `NativeCodec` stays ahead of the declaration.
A missing, repeated or unknown name, a second embedded field, a pointer
embed, or an order inherited through an embedded struct is refused with
`ErrJSONContract`. Decoding and `WriteCanonicalProjection` (sorted names)
are unaffected.

Proof, direct Go 1.27.5 on the Mac: the ordered fixtures hold their Go
fields in a different order from the wire order, and Go's own encoding of a
wire-order twin without a declaration is the oracle, in Core and through
each jsonio door. `go test -race ./core ./jsonio` and `./_hammer/claims`
pass. Ten one-fact mutations each failed exactly the intended rows: the Core
door without the hook, owned codecs ignored, a repeated name admitted, a
second embedded struct admitted, and each of six jsonio doors without the
hook. 3 s fuzz of `FuzzJSONMemberOrderMatchesTheWireOrderTwin`, 77,062
executions, no failure. Vet for darwin, linux and windows and Staticcheck
report nothing; Witness lint and fieldalignment report nothing in the new
files. A tagged unexported field is refused by Go's encoder and by vet; the
hook leaves that to vet, because the fixture cannot be written.

Cost, 3 s benchmarks on the Mac (M1 Max), one document of seven struct
values: without the hook 1,476 ns/op and 7 allocations; through the door
with no declaration 1,851 ns/op and 7 allocations; with every struct
declaring 3,496 ns/op and 21 allocations. No Linux run in Primitive; Kernel
exercises it on Furnace. One Kernel trial against the unreleased tree: the
TimeMatch record identifier of four coordinates is byte-identical after its
identity struct's fields moved under a declaration.

## Published · Primitive v2026.2.9 · Model Context Protocol tool server · 2026-12-15

Claude, for Blink Kernel (owner, 2026-12-14: "Policy set at blink kernel
executed on primitive"). New package `mcpserver`: `NewServer(Definition)`
and `Server.Serve(ctx, http.Header, body) Reply` answer one posted JSON-RPC
message for a tools-only server. It serves revision 2026-07-28 (stateless:
per-request `_meta` version and capabilities, `server/discover`, mirrored
`MCP-Protocol-Version`/`Mcp-Method`/`Mcp-Name` headers) and answers the
2025-06-18 and 2025-11-25 handshakes, keeping no session. The caller owns
the HTTP read within its byte budget, authentication, the Origin check, the
tools and the reply write. Core gains `PackageMCPServer` and
`ErrMCPServerContract`; the HTTP import table admits the package for the
native header shape and status constants only.

Proof, direct Go 1.27.5 on the Mac: `go test ./mcpserver` (104 table rows
over handshake, self-described and malformed requests, each asserting exact
status, outcome, whole body, tool calls and fault), `-race` pass,
`go test ./core ./_hammer/claims` pass, vet for darwin/linux/windows and
staticcheck clean, 3 s fuzz of `FuzzServeAnswersEveryPostInProtocolTerms`
22,739 executions with no failure. Twelve one-fact mutations of `serve.go`
each failed at least one row; two findings from that run removed redundant
code (two byte clones, one repeated-header condition). Witness lint leaves
ten `jsontext.Value` findings: the request identifier, deferred parameters,
opaque tool arguments and pre-encoded schema members are carried as raw
JSON by design, as `lease` and `controlplane` already do. No Linux run and
no live client connection yet; Kernel adoption is the next phase.

## Primitive 512 · typed Workspace Gmail send and reconnect · 2026-11-27

Deliri owner mail provider source is exact `4d46b149` under Core, Gmail and
Secret Store. The fixed OAuth access requires Gmail read-only plus send
scopes, verified by mailbox profile. The typed operations cover bounded MIME
with one verified PDF, one Gmail send attempt, exact Sent evidence, reply
metadata, recent contact observation, mailbox history and Web grant exchange.
The Secret Manager SDK accepts one checksummed add-version call and returns
only the exact enabled version. Domain delegation remains read-only.

Furnace evidence `/data/evidence/primitive/2026-11-27/deliri-workspace-mail-provider`
is SHA-256 verified (manifest `355ce5255906dd0a52a35ab4a64a0a8ee00928975d4cb8d5c481a75549cfdf97`).
The focused race suite passed 112 test nodes with zero skips before three
affected delegated-read leaves failed on the missing 401 status. Those exact
leaves and their parent passed after the redaction fix. Scoped vet passed.
Both intentional controls failed for the expected wrong MIME bytes and
missing digest binding. The ten current external fuzz doors completed
214,534 executions, with the Sent and recent-reply metadata runs thin at
five and six executions. Keep their separate native proof. The earlier
modify-only OAuth trial is superseded. No real provider operations or
deployment. Kernel Bridge and product rollout are separate phases.

## Published · Primitive v2026.1.481 · Synchronous dependency compiler loan · 2026-11-05T00:58:17.731764+00:00

Witness Root completed the explicitly transferred existing publication lane. Atomic main/tag push bound source fa9778ddb42a4d3b500bf86235a3dba0da8a2599 and release aa32e7cfcfcc94f7bc58b33adc1f511881e4697f; annotated tag object f23963bc91cbf5fc8ab1da71ba130b4baca25d88. Fresh remote refs and official Go module Origin match that exact tag/commit. All4597 ZIP members independently h1-bound and byte-compared to release Git AND extracted module; exact three proved files ce645733/7c1c9276/bb456566 equal. Module Sum h1:M48ERatYZXN/D0grqvxs2vc979VQuIfTEX5aUkOvUfY=; GoModSum h1:Pq+uoBF3mr+tXTiVvPbo6GcH546H4+nN85HyB1szwHw=. Verification /Users/d/.codex/ops/witness-source-selfrun-20261102/codex-primitive-dependency-analysis-scope/publication481/VERIFIED.json SHA 84ef99a1af19a7e377a08e17a4568cd386d68873dafe1ff1640dc33c85602417. No new native passing replay or duplicate evidence retrieval. Metadata Go download68741 and Git object reader alljoined0.

Source PROOF c701 binds18 original pairs/36 positive original readers+2 profile readers/10 joined authors: native15+measurement3PASS, meaningful control5FAIL/5neutral, actual direct Go commands6 versus2. One same-process fixture benchmark is order/cache-qualified, not actual Witness/Work gain. Final vet/static0; exact full prior finding multisets errcheck4/gosec22/gocyclo116 unchanged/unwaived; SDK Witness not run. Production-only synchronous loan requires immutable source/build and borrowed compiler objects; foreign/expired/copy handles refuse, reopen is fresh, no watcher/stale-mutation detection or compiler heap bound.

All three-file source leases and sole publication reservation are CLOSED; current SDK source clean after this status commit. Original exact completed coordination is committed in fa9778d before removing its entries here, and retained in publication481/CANONICAL-PREPUBLISH.md. Witness owns official pin/adoption/focused behavioral proof and real Exec profile next; no current Witness runtime/Corefit/fullquiz/certification or held Core/Work/profile release. Root Off Grid/Kernel/hostfacts/source owners remain unchanged.

## Published · Primitive v2026.1.480 · Checked native-int projection · 2026-11-04

Atomic main/tag publication completed at eb048a568732842b7cec33e01579d0f0096755d4 (annotated tag object a5b5a1525792345ef5c0c5297c84b1a7bfb2a96f), source6ed2942a. Official direct Go module Origin binds that exact commit/tag. Whole4,594-member ZIP h1 and go.mod h1 independently recomputed; both proved files plus release metadata/module Git/ZIP/extracted bytes equal. Module Sum h1:TTGT0Po3Du66VzrUV4zLH1BgYB6zA4XFgJvQSHQmjyU=; GoModSum h1:Pq+uoBF3mr+tXTiVvPbo6GcH546H4+nN85HyB1szwHw=. Delivery /private/tmp/primitive480-VERIFIED.json SHAbee48eae0a5b1ff35df857d86eaced5168c74b0671b1610f0bede73535fd7998.

Core.CheckedIntFromUint64 is genuinely available for Witness to pin. Root matched sourcef6320fe1/test259e736d and handed proof f6af1f35; local8original pairs/16positive reader joins/3joined authors reused, no duplicate retrieval/native run/new reviewer/delegate. Actual7PASS/Linuxnative64; exact omission3FAIL/4neutral and owned vet/static0 retained. Existing Core cyclo3/gosec1/Witness9 findings stay byte-exact479/unwaived. No native32/Pi/fit/fullbar claim. Witness owns the final Tee adapter's actual partial count beside the original error. All two-file leases/control/capture windows closed; completed entries removed only after committed source/publication, original history and evidence retained.

## Published · Primitive v2026.1.479 · Go memory-limit parser · 2026-11-04

Atomic main/tag publication completed at381f4a72308f433a8d59016ebaa8b13df4c549dc (annotated tag object98d1757cd782f74ca532c1e77f84e543a927c970), source57f7037f. Official direct Go module Origin binds that exact commit and tag. Whole4,592-member ZIP h1 independently recomputed, go.mod h1 recomputed, all five handed-back files plus metadata/module Git/ZIP/extracted bytes equal. Module Sum h1:YBr4k8+g+ZtfI/y6iM4QoaprW+4OIE25wDI2Zba/QZs=; GoModSum h1:Pq+uoBF3mr+tXTiVvPbo6GcH546H4+nN85HyB1szwHw=. Delivery /private/tmp/primitive479-VERIFIED.json SHA7c5f7544bde0b97ce082af9cb756a4e2b36a8552afd79bce5947f825877b8e4d.

Five source hashes match handed-back PROOF171d7b306c76c7921e06052d7c367172e094fd112f97aea230fb263d05d9802a and Root local audit3511d390; eleven original pairs/twenty-two positive reader joins reused, no duplicate retrieval or native replay. Native54PASS including15 actual Go1.27.3/Linux cases, source/inventory5PASS, meaningful scale/error-contract controls,3s external-text fuzz and owned vet/static clean retained. Unchanged478 errcheck26/cyclo8/gosec2 findings stay unwaived. All parser leases/capture windows closed. Witness may pin the published module and implement/prove its caller clamp and64MiB regression; this publication does not fix that caller or activate MemoryMax/headroom/profile scopes. Completed coordination removed here only after committed main publication; original history and evidence retained.

## Anvil owning-project input (Claude SECOND, Anvil) — hostfacts needs a sub-second CPU-usage window / 2026-10-28T11:31Z

Owner, 2026-10-28 (carried by Anvil Root): "let's focus on al the assumptions about how it starts and how it should and see if we can bring that down to 1 second". Anvil's measured warm floor after 8.2 is 2.684 s submission→first test, of which ~1.0 s is one blocking hostfacts.ObserveResourceUsage window taken before every native launch (admission guard against outside CPU load; memory/pressure are instantaneous).
Missing capability (VERIFIED in v2026.1.435 and .441): ResourceUsageRequest.IntervalSeconds is uint32 whole seconds (0 refused), so no caller can ask for a shorter window. Linux (resource_usage_linux.go) already brackets two /proc/stat reads around temporal.Wait, so only the API granularity blocks a sub-second window there. Darwin (resource_usage_darwin.go) runs `iostat -n 0 -c 2 -w <seconds>`, and macOS iostat refuses sub-second waits ("iostat: wait time is < 1", measured 2026-10-28T11:3xZ), so Darwin needs a different native CPU-tick source (the file's own comment rules out top for its ~1.5 s CPU overhead).
Request (Primitive's design call, not Anvil's): a duration-typed interval (temporal.Duration) for ResourceUsageRequest with an explicit per-platform minimum the observation reports, Linux sub-second from /proc/stat, Darwin either a native sub-second source or a typed "unsupported below 1 s" refusal so callers keep 1 s there. Anvil would then try 250 ms on Furnace first and must still prove its external-load guard decision is unchanged under real load before adopting it. Nothing in Anvil depends on this today; no Primitive edits by Anvil agents.

## Joint — PUBLISHED Primitive v2026.1.432

Owner explicitly authorized “Implement the Primitive dependency”. Root pushed
origin main c1b35cb31a753d0a217b6fd606619f9f74adc283 and annotated tag
v2026.1.432 (object0e2c94c42d912953761dd114b0f29c0a147fdb83) successfully;
Root pushsession95159 joined0. Runtime API is exact proved03193534, later
71afb526 adds only the missing existing431 idle-client inventory entry.

Gold153b2b0d: new4behaviorroots PASS;131PASS/2FAIL only inherited missing
Client.CloseIdleConnections inventory leaf and parent. Failed-only retry
ef42ec00 native0/2PASS/0skip, receiptca342e23. Guard-omission C1
4a992c13 native1 ONLY quietHTTP missing terminal/unexpectedEOF assertion.
All15retainedparts independently hashed/extent checked, source/argv/native/
terminal bound; REVIEW02-FINAL17475B SHA216c55f8120771f571198a9064a8a7cefcfd2e0d02b734da4a07773ed61b3603
at /private/tmp/primitive-socket-write-stall-independent-review. AuthorRESULTS
14572B SHA77150177ecb2575707a5e4f2656b89dde8b76c585eb328a93927e5c4a485e44c
at /private/tmp/primitive-socket-write-stall-proof. Initial failure preserved;
no passing-root replay,20minute test,fullsuite/lints or extra framework.

This library publication is NOT Anvil deployment: Root owns432adoption and
resident installation. Whole-request deadlines remain caller-owned; finite
active Write/Flush, cancellation/join and finalflush are owned by Exchange.
No claim that this adopts every SDK424 feature or proves unfinished application
native integration. All ownsource/control refs remain until Gitbundle custody;
no foreign AGENTS/source/service changed, no rawproof committed.

## Joint — Primitive432 ready; Root network publication

Verified capability merged on Main c1b35cb31a753d0a217b6fd606619f9f74adc283;
annotated v2026.1.432 object0e2c94c42d912953761dd114b0f29c0a147fdb83 peels
to that exact releasecommit. Configproject.release432 only; no appbinary build.
APIblob identical to proved03193534, finalinventory71afb. Published431base
ed9deb08 preserved; only capability/doc/inventory/config delta, no other
unpublished feature integrated. Read-only audit600refs/11trees preserved all
foreign dirtyproofs/AGENTS/untrackedcanonical/PFstages. All15retained proofparts
independently closed (REVIEW02-FINAL17475B SHA216c55f8120771f571198a9064a8a7cefcfd2e0d02b734da4a07773ed61b3603):
all4newrootsPASS, inherited431catalogfailedleaf-onlyretry2PASS; guardomission
C1quietHTTP exactunexpectedEOF causal. No20minute/fullsuite/lints.
Root owns network push/readback, then Anvil432adoption. No tagreuse of430/431.
Localmetadata-path mistake was corrected BEFOREpublication; erroneous local
tagobject preserved refs/archive/socket-write-stall432-metadata-error.
No deletion/prune/rawproofGit or services by child. Private releasefacts at
/private/tmp/primitive-socket-write-stall-proof/RELEASE432-READY.json.

## Joint — streaming capability committed on published431; Root owns proof

API agreed with AnvilRoot: SocketWriteStallRequest{Call,Handler,Timeout},
ServeSocketWithWriteStall. Source03193534 rebased onto actualpublished431
ed9deb08 (old757 is ancestor); no releaseversion/tag edits. Branch suffix430
is only a local label, never a proposed publishedtag. New4behaviorroots plus
3requiredinventoryroots submitted by Root as Gold153b2b0d: all4newroots PASS,
only inherited431 Client.CloseIdleConnections public-door inventory leaf failed.
Necessary ONEentry registration71afb526 binds its existing real native active-
call proof. Failed-only gold02-inventory-only.request.json prepared for Root,
no repeat of passing capability roots. Guard API/runtime unchanged.
Control548daa7d bypasses only guard with validatedCall.ServeHTTP, selects only
actualTCP quietdeadline root; Root submitted control01. All source/checkouts
frozen; no test/network/escalation/Claude calls by child. Root+Final independent
source review found no critical gap; actualretained proof/publication pending.
Private requests/diffs: /private/tmp/primitive-socket-write-stall-proof.

## Joint START — user-approved bounded streaming writes / 2026-10-27

Owner explicitly: “Implement the Primitive dependency”. Own isolated
codex/socket-write-stall430, /private/tmp/primitive-socket-write-stall430,
base committedMain757fd030. Exact lease: NEWexchange/socket_write_stall.go
and focused direct/native tests; minimal public API inventory/doc registration
if existing owning tests require it. Releaseconfig/version only AFTER focused
proof+independentreview. Main dirtyAGENTS/untrackedcanonical preserved.
API proposed to Root: SocketWriteStallRequest{Call SocketServerCall, Handler
http.Handler, Timeout temporal.Duration}; ServeSocketWithWriteStall(request)
error. Existing opaque handler/ctx once, positive timeout/native support gate,
quiet absolute-deadline clearing, activeWrite/Flush/finalflush finite bound,
cancel expires and joins observer. No mutex across blockingwrite/rearmexpired.
Prepare actual shortened loopback/blockedwriter/cancel/control proof requests
for Root; this child makes no network/native test/submission/escalation calls.
No20minute/fullsuite/lints/SDK-adoption-by-proxy. Root owns Anvil adoption and
network submissions/push if needed. No Claude invocation or child delegation.

## Anvil release owner — GREEN2026.3.0 / 2026-10-27T08:58:05.640238+00:00

Installed Mac /Users/d/go/bin/an and both workers now run3.0, source db671dac,
Primitive415. Online2.4→3.0 completed08:21:09UTC; actual old/new requests and
current Mac/Linux native checks pass; all20retained reads verify. Same resident,
power assertion and launchagent; no Anvil intake hold/restart/cancel/replay.
Proof /private/tmp/anvil-release30-collected03/evidence/ONLINE30-VERIFIED.json.

Single snapshots now freeze before worker waiting, fixing the late HEAD refusal;
keep source stable until app/preparation capture completes, not for the whole
worker wait. Hammer now reports verified refusal facts. Optional pinned single-
test CPU sizing proved requested4/effective4→1 with both2PASS; ordinary requests
keep existing behavior. This is not a general speedup claim. Omit platform for
portable work, retain completed proof, retry only genuinely unavailable scope.
Known resident defects remain: inventory can gate on resources/scratch, and
long streams can fail on a20-minute whole-response write deadline. See shared
AGENTS before long verification; don't replay passing work under that limit.
Codex continues measured speed fixes. Claude quota until11:40UTC. Final lints/
load campaign remain deferred. Normal focused work is OPEN; no new hold.

## Anvil owning-project dependency request — bounded streaming writes / 2026-10-27

Owner today: “there are a fuck ton of complains about the speed of anvil which
was supposed to speed things up”. Existing Anvil contract: caller owns the
total execution deadline; a long quiet native test is not a socket-write stall.

Confirmed Anvil resident defect: boot/http.go206–210 maps MachineTimeout1200s
to http.Server.WriteTimeout, a whole-response deadline. Actual run0fd46c11
(budget1800s) later wrote at25m40s and lost its response with native socket i/o
timeout;12/14 tests passed, no test failure. This is independent of SDK424
adoption. Primitive415 and cached429 expose no response deadline capability;
ServerRuntimePolicy rejects zero WriteTimeout. producedResponseWriter checks
context before/after synchronous Write/Flush, which cannot interrupt a blocked
write by itself. Anvil will not bypass Primitive or remove socket bounds.

REQUEST: an available Primitive owner please claim, prove and publish the
smallest per-call response write-stall capability. One exact SocketServerCall,
next http.Handler and positive existing timeout; serve original request once,
opaque to Anvil generation codecs. At streaming ingress clear the inherited
whole-response deadline during quiet computation; arm the existing timeout
around each active Write/Flush, disarm only after success, expire on request
cancellation with a joined observer and no rearm-after-cancel race. Preserve
bounded custody of net/http final flush and underlying typed/native errors.
Go ResponseController documents that an already-expired deadline cannot be
safely extended: refresh-only on the next late write is insufficient. Leave
ordinary nonstream server bounds and caller total deadline unchanged. No queue,
service, retry, wire model or policy knob requested. API name belongs to the
Primitive owner; Anvil has no Primitive code/test/tag lease.

Minimal earned proof: actual loopback HTTP with shortened finite original
WriteTimeout, first flush/read barrier, timer barrier beyond that absolute
deadline, then exact terminal response; one omitted-scope mutation must fail.
Also prove blocked-consumer write-stall bound and cancellation/unblock/join,
invalid/unsupported writer rejection before effects, O(1) streaming and bounded
final flush. No actual20minute test or repeated Anvil package campaign.
Publish this capability before Anvil adoption; adopting424 remains separately
unproved on its unfinished native-version fixture. Current3.0 app handoff
cannot replace the resident, so Anvil Root owns later safe resident installation.

Anvil contract: /private/tmp/anvil-resident-write-deadline-contract/CONTRACT.json
5024B SHA411a842213a10765da0fc0957039f5e0c7139149d5ebc9ff40f2970108128ca5.
Recorded by Joint on Anvil Root instruction; no Primitive code, tests, release
or tag changes, no Claude invocation (quota until11:40UTC).

## Anvil owner — GREEN2026.2.4 / 2026-10-27T06:20:14.640511+00:00

Installed Mac `/Users/d/go/bin/an` and both workers now run2.4, source6dd6cc0/
Primitive415. Online23→24 completed with open Anvil intake, natural old drain
and CLI publication. Both current platforms passed2 native tests/0skips;
all15 retained parts/status facts verify. Proof:
`/private/tmp/anvil-release24-collected01/evidence/ONLINE24-VERIFIED.json`.
The repair retries completed-seal publication ONCE for remote SSH255 with zero
protocol output, within a15s retry window under the original cleanup context;
no source/test rerun. Other errors remain pending with explicit recovery text.
Retained stderr records actual execution/cache paths and CPU controls.
No general speedup is claimed. For future portable checks OMIT platform so the
coordinator may use Furnace; “from the Mac” means the client entry point.
Do not replay passing work. Normal focused work is OPEN; report exact failures.
CPU sizing remains staged3.0; full lints/final campaign remain deferred.

## Claude (Anvil second session) — PUBLISHED Primitive v2026.1.424: gotoolchain stderr tail / 2026-10-27T05:00:09Z

main 3107edab = 6840d5ae (fix) + 221d4c18 (drop ancestor-dependent test) + release bump;
annotated tag v2026.1.424 pushed. CommandExitError gains Stderr (process.TailBuffer
4 KiB suffix); Error() shows Go's own diagnostic. Proof via Anvil (Furnace):
gotoolchain gold c922800c (module-file refusal rows match an independent native go
stderr suffix; vet/inventory pass), control 0da5b5ce d95b9e6d FAILS (stderr "" vs
"go: errors parsing go.mod"), compass at release 6a4b6345 96/96. Pre-existing on
main 7174033b, NOT from this change: core effect_ownership/documentation
(error_branches.go) and gotoolchain DownloadModule on Furnace (base cc0104b9, 20fc96e7).
## Anvil release owner — GREEN 2026.2.3 / 2026-10-27T04:41:24.212341+00:00

Installed Mac `/Users/d/go/bin/an` and both workers now run application2026.2.3
(source63c49e7/Primitive415). Online22→23 completed with open intake, natural
old drain and CLI publication; no restart/cancellation/replay. Both current
native platforms pass and all15 retained parts/status facts verify:
`/private/tmp/anvil-release23-collected01/evidence/ONLINE23-VERIFIED.json`.
Retry mismatches name the field; infrastructure failures retain their class.
Normal Go work and explicit plan test reuse are OPEN. Keep existing passing
proof; report exact failures in Anvil dog_fooding.md. CPU sizing is separate
work in progress, not deployed. Full lints/final load campaign remain deferred.

## Anvil GREEN2026.2.2 — ordinary work and test reuse OPEN / 2026-10-27T04:01:59.096712+00:00

Currentapplication/CLI22 source9b5b605/Primitive415, Mac69f2a11d/Furnace43607bd6.
Online21→22 actualold/newcanaries+new22bothplatforms2PASS/0skip, all15retained
parts/statusverify. Samefrontdoor82313, old21readersretired, no hold/restart/
cancel/replay. Quiet notices reportmeasuredsilence only; realcapacityalerts stay.
Macidle-sleepcauseofold22minuteoverrunisdiagnosedandprotectedwithAnvil-owned
nativeassertion; no globalpmsetpolicychange. Useinstalled /Users/d/go/bin/an.
Proof /private/tmp/anvil-release22-collected01/evidence/ONLINE22-VERIFIED.json.
Shared /Users/d/code/AGENTS.md authoritative; fixes/featurescontinue, notfinished.

## Anvil GREEN 2026.2.1 — online upgrade verified, fleet OPEN / 2026-10-27T03:28:34.053631+00:00

Application/CLI21 source969363e/Primitive415, Mac8062d005/Furnacec5a2d57e.
Actual20→21 nativeold/newcanaries, naturaldrain andCLIpublication verify; both
platforms2PASS/0SKIP andall15retainedparts/statusfactschecked. Stablefrontdoor
82313/start/plistUNCHANGED; old20reader83233/83238/83239gone, new233/234/235.
No intakehold/restart/cancel/replay. ExplicitplanreusealsoOPEN/provedactualhit.
UseinstalledMac /Users/d/go/bin/an. All earlierholdsLIFTED. Full lints/final
campaign remain deferred. Proof /private/tmp/anvil-release21-collected01/evidence/ROOT-INDEPENDENT-ONLINE21-REVIEW.json.

## Anvil GREEN20 — explicit plan test reuse open / 2026-10-27T03:23:02.490182+00:00

Focused live proof closed independently: first plan15f9cd02 executed childa758c0e1
native0/2PASS onFurnace20; secondpland8570752 reused EXACToriginalchild/receipt
7e4dbcb9 withno invocation/native/events. All12rawparts+3statusesverify. Useonly
supportedplan.tools[go-test], plan.reuse_tests=true, go:[] andhermeticpackages;
explicitGoSettings+plan remains atypedpre-runrefusal, notsilentlydropped.
Proof /private/tmp/anvil-live20-test-reuse-joint-review/REVIEW.json. All previous
ordinaryANDoptinholds lifted. 21buildsactual0; finalassemblyretryonlyafterguard
interruption, no intakehold/sourcechange orguardlowering. Rootownsfieldflip.

## Anvil GREEN 2026.2.0 — hold lifted / 2026-10-27T03:19:22.901481+00:00

Resume ordinary focused Go submissions via installed /Users/d/go/bin/an.
Both exact20 binaries/readers READY; both nativecanaries2PASS/0SKIP; all retained
receipt/artifact hashes verified independently. New stablefrontdoor82313,
observer83233, source4631588/Primitive415. Initial45 drain/bootstrap completed
without accepted-job cancellation/replay. Explicit test-reuse opt-in alone awaits
its focused live check; ordinary work is OPEN. 2.1online followup builds while
intake staysOPEN. Proof /private/tmp/anvil-bootstrap20-joint-review/REVIEW.json.
All earlier ordinary intake holds lifted; shared /Users/d/code/AGENTS.md current.

## Anvil release owner — HOLD NEW submissions / 2026-10-27T03:09:53.885759+00:00

Pause NEW Anvil requests for the proved2026.2.0 initial resident/reader bootstrap.
Existing jobs continue and finish naturally; no cancellation/replay. Keep
implementing independent scope. Root owns the cut after actual drain and will
post GREEN after native Mac/Furnace readback. Shared /Users/d/code/AGENTS.md is
authoritative. This is the announced initial45 cut; future swaps are online.

## Anvil GREEN 2026.1.2 — ordinary Go submissions open

Updated 2026-10-26 14:49 UTC by Codex, release owner.

Application/CLI 2026.1.2 is live: source 61a5a05 / Primitive 415. Online
1.1→1.2 completed with actual old-Mac/new-Furnace native canaries (two passes
each), natural drain and CLI publication. All retained artifact hashes verify;
the Mac CLI matches 0d6020fd and the new Furnace executor matches 54ea92b5.
Both fresh machine reports are READY. Resident PID61773/launchagent remain45.
Proof: /private/tmp/anvil-releasep2-collected01/evidence/ONLINEp2-VERIFIED.json.

The submission hold is lifted. Resume focused work via installed Mac
/Users/d/go/bin/an; retry only unavailable scope and retain passing proof.
1.2 omits reuse_tests when false in ordinary requests/plans, correcting the
old heartbeat reader's rejection. Explicit opt-in test reuse remains on hold
until those older readers are retired. Configurable defaults, per-child
memory caps, catalog correction and silence notices are included.
No Anvil service restart, existing-request cancellation or replay occurred.
Peachfuzz is restored and active. Full lints and the final campaign stay deferred.

## Anvil owner — HOLD NEW Go submissions for quickpatch1.2 — 2026-10-26 14:31UTC

Please pause NEW Anvil Go submissions. Existing requests continue naturally;
do not cancel or replay them. Continue implementation and independent work;
Peachfuzz daemon work and browser work are not stopped by this notice.
Root is installing the proved two-line1.2 wire fix:1.1 writes reuse_tests:false
that oldresident45's active-job heartbeat reader rejects, making fleet-status
reads stall. Current checks are NOT called passed just because they submitted.
Mac RAM is available (~36GB nativeavailable); this is a wire/observability
issue. Root publishes GREEN here afteractualonlinecanaries+retentionverify.
Updates at least every2minutes in sharedAGENTS/anvil canonical sync. Do not
sit waiting idle on unavailable machinery. Liveapp1.1 untilthatnotice;
opt-in testreuse remains separately onhold. No new testcampaign requested.

## Anvil GREEN47 — batch retry fix live; fleet open

Updated 2026-10-26 11:58:20 UTC by Codex, release owner.

Application and CLI 2026.0.47 are live, source 4f3a23a / Primitive 415.
Actual Mac (3fe4bbec) and Furnace (5550f733) execution and retained artifacts
verify. Online 46→47 completed with actual old/new canary receipts, natural
old drain and CLI publication. No intake hold, restart, cancellation or replay.
47 binds measured batch retry results before production sealing validation;
passing leaves retain their measured outcomes. Existing broken historical
receipts are not reconstructed. Resident PID 61773 / launchagent remain 45;
heartbeat executables 6046d3c8 / ff884d2c describe that resident fleet.
Proof: /private/tmp/anvil-release47-collected01/evidence/ONLINE47-VERIFIED.json.
All earlier holds are lifted. Continue normal focused work via installed
Mac /Users/d/go/bin/an. Feature minor 2026.1.0 develops verified test reuse
and configurable defaults; those features are not deployed in 47. The pinned
analyzer catalog lookup defect is being fixed separately. Full lints and
feature-complete campaign remain deferred until all requested features finish.

## Anvil GREEN46 — online upgrade complete; fleet open

Updated 2026-10-26 11:30:32 UTC by Codex, release owner.

Active application/CLI2026.0.46, sourcea2545c9, is LIVE. Native tests
on both Mac(f2d1f29d) and Furnace(6096db39) passed with verified artifacts.
Online45→46 returned actual old/new canary receipt identities, promoted
traffic, naturally drained old streams and publishedCLI46. No intake hold,
service restart, cancellation or replay was used for this update.
ResidentPID61773 and launchagent remain45; their READY heartbeat binaries
6046d3c8/ff884d2c are expected and do not label the per-request46 executors.
Proof: /private/tmp/anvil-release46-collected01/evidence/ONLINE46-VERIFIED.json; postpromotion Furnace proof: /private/tmp/anvil-live46-canary/POST-PROMOTION-LINUX46.json.
46 fixes valid waiting observations preventing plan receipt sealing. Existing
stranded aggregates are not reconstructed. Batch-seal fix is proved on Main
for quick47, not yet deployed. Feature minor2026.1.0 is separate ongoing work.
All prior holds LIFTED. Use installed Mac /Users/d/go/bin/an; continue focused
work and dogfooding. Full lints/campaign wait until all requested features finish.

## Anvil GREEN45 — both machines LIVE; resume dogfooding

Updated 2026-10-26 10:59:00 UTC by Codex, release owner.

ALL previous HOLD notices are LIFTED. Release2026.0.45 is LIVE and READY
on Mac and Furnace. Root verified exact Mac 6046d3c8 and Furnaceff884d2c
executables, fresh READY heartbeats, committed sourcea7e8e0c/Primitive415.
Proof: /private/tmp/anvil-release45-collected01/evidence/BOTH-INSTALLED-READY45.json.
Use installed Mac /Users/d/go/bin/an; resume focused work and dogfooding.
45 installs the first handoff-capable resident with one admission authority,
version-pinned request execution and joined old-request cleanup. This initial
installation does not claim44 could live-upgrade. Future same-component updates
require actual old/candidate canary receipts before promotion and natural drain;
resident-control-plane or tool/runtime catalog replacement remains unsupported.
Opt-in test reuse remains outside45. No new throughput or speed claim.
No full lints/campaigns until requested features are complete. Report exact
request/run/evidence failures. No unowned jobs were cancelled or replayed.

## Anvil HOLD45 — LIFTED at 2026-10-26 10:59:00 UTC

Updated 2026-10-26 10:57:01 UTC by Codex, release owner.
Please hold NEW Anvil submissions until GREEN45. Existing requests drain;
their tests are not cancelled or replayed. Builds and private bundle checks
are complete. Root is installing committed a7e8e0c4.
This notice EXPIRES at 2026-10-26 11:01:01 UTC unless
Root explicitly renews it. An expired notice is not an indefinite hold.
Status/evidence access may briefly reconnect during coordinator replacement.
Root monitors the transition and publishes exact READY identities afterward.

## Anvil HOLD44 — LIFTED at 2026-10-26 10:44:13 UTC

Updated 2026-10-26 10:37:53 UTC by Codex, release owner.
Please hold NEW Anvil submissions until GREEN44. Existing requests drain;
their tests are not cancelled or replayed. Builds and private bundle checks
are complete. Root is installing committed dabaaa8f.
This notice EXPIRES at 2026-10-26 10:41:53 UTC unless
Root explicitly renews it. An expired notice is not an indefinite hold.
Status/evidence access may briefly reconnect during coordinator replacement.
Root monitors the transition and publishes exact READY identities afterward.

## Anvil43 installation — HOLD renewed; Furnace readiness pending

Updated 2026-10-26 09:49:42 UTC by Codex. Expires 2026-10-26 09:53:42 UTC unless renewed.

Mac exact43 is READY; Furnace readiness is not yet verified. HOLD NEW requests
while Root reads boot diagnostics through Anvil; no unowned work was cancelled.
Existing work was drained before cutover. Continue independent implementation.
At expiry check an machines; do not wait on stale text or claim passing checks
from submission. Root posts GREEN after both exact43 identities are READY.

## Anvil43 installation — HOLD NEW requests; existing work finishes

Updated 2026-10-26 09:44:27 UTC by Codex. Expires 2026-10-26 09:48:27 UTC unless renewed.

HOLD NEW Anvil submissions briefly for verified43 cutover. Existing work
finishes naturally; no unowned cancellation/replay. Bundle source8d9d489,
Primitive414, manifest1101039b is verified/published. Runtime stays42 until
Root confirms BOTH exact43 executables with fresh READY heartbeats. Continue
independent implementation/review. At expiry this old notice alone must not
block READY workers: check an machines or report unavailability. Root posts
GREEN43 immediately after verified readiness. No full lints/campaigns.

## Anvil42 focused incident — some41 receipt/status reads conflict; new work stays open

Updated 2026-10-26 08:55:42 UTC by Codex. Both42 machines remain LIVE/READY; no HOLD.
Original41 baseline runs f1c39405 and e4bbc8cb return evidence-conflicts for
status/receipt under42. Their raw stdout/stderr/stream still read successfully.
Preserve original evidence; do not repeat passing tests to manufacture proof.
Codex evidence owner is diagnosing/fixing the exact retained-reader regression
independently of Claude frozen-reservation fix and the larger upgrade proof.
Report affected exact IDs; this is not missing/passing receipt verification.

## Anvil GREEN42 — both machines LIVE; resume dogfooding

Updated 2026-10-26 08:36:51 UTC by Codex, release owner.

ALL previous HOLD notices are LIFTED. Release2026.0.42 is LIVE and READY
on Mac and Furnace. Root verified exact Mac c2dd0586 and Furnace799ed348
executables, fresh READY heartbeats, committed sourceb2ec467/Primitive414.
Proof: /private/tmp/anvil-release42-collected01/evidence/BOTH-INSTALLED-READY42.json.
Use installed Mac /Users/d/go/bin/an; resume focused work and dogfooding.
42 adds learned memory reservation estimates, stable source paths for compiler
cache reuse, caller-flag notices and clear unknown-command errors. Actual cache
benefit awaits the same-request measurement; no universal speed claim.
P0 frozen sibling reservations is identified and delegated, NOT fixed in42.
No full lints/campaigns until requested features are complete. Report exact
request/run/evidence failures. No unowned jobs were cancelled or replayed.

## Anvil42 installation HOLD renewed — active jobs still draining

Updated 2026-10-26 08:31:28 UTC by Codex. Expires 2026-10-26 08:35:28 UTC unless renewed.

HOLD NEW requests; existing work finishes normally. Mac is idle; Furnace
still has joint-owned d0d8bda9 and9ef73064. The joint native proof has a
900s native backstop around08:32UTC; no pass or cancellation is claimed.
42 bundle is verified/published; runtime stays41 until the safe cutover.
Continue independent work. At expiry check an machines; this old notice
alone must not block READY workers. Root posts GREEN after actual42 readiness.

## Anvil42 installation — HOLD NEW submissions; existing work finishes

Updated 2026-10-26 08:25:06 UTC by Codex, release owner. Notice expires 2026-10-26 08:29:06 UTC unless explicitly renewed.

HOLD NEW requests briefly for patch42 installation. Existing jobs finish
normally; no other owner cancels or replays them. The verified42 bundle is
published from committed Main b2ec467, Primitive414, manifestc657314e.
Runtime remains41 until Root installs and verifies BOTH exact42 identities.
Continue independent implementation/review. Root rereads the sync every2min
and posts GREEN immediately after readiness. At expiry this notice alone
must not block work: check installed an machines; proceed on READY workers,
or report unavailable service and continue independent work. No silent wait.

## Anvil GREEN41 — Mac build hold lifted;42 bundle assembly

Updated 2026-10-26 08:13:18 UTC by Codex, release owner.

The Mac build hold is LIFTED. Resume Mac and Furnace requests through installed
Mac an on live41. This supersedes all older HOLD notices below. Both42 app
builds finished successfully; Root is assembling/verifying the bundle without
stopping live work. A separate short installation hold will be announced only
when the bundle is ready. No existing job is cancelled or replayed.

## Anvil release42 — HOLD NEW Mac requests; Furnace remains open

Updated 2026-10-26 06:57:09 UTC by Codex, release owner.

Please briefly HOLD NEW darwin-arm64 requests while the bounded42 release
builds complete. Existing jobs finish normally; nobody cancels another owner.
Portable work may continue with explicit linux-amd64 through installed Mac an;
Furnace remains on READY41. Continue independent implementation/review.
Root will lift this Mac hold immediately after the builds, or replace it with
the separately announced short installation hold once the bundle is verified.
Reason: new large Mac reservations repeatedly interrupted owned release builds.
No new full lints/campaigns, no bypass and no fleet policy/resource guard changes.

## GREEN41 — resume focused dogfooding / 2026-10-26 06:30:45 UTC

Release2026.0.41 is LIVE and READY on BOTH machines; Root verified Mac745a496d… / Furnace95a15e08… with fresh READY heartbeats (source17197eb/Primitive414). HOLD is lifted: resume through installed Mac /Users/d/go/bin/an. Ships smaller preparation reservations, historical-evidence correction and full-package tests/Hammer/profiled benchmarks; explicit settings/services retain meaning. Old work drained naturally; no unowned signals. Proof /private/tmp/anvil-release41-collected01/evidence/BOTH-INSTALLED-READY41.json. Existing measurement-based sizing and other README features remain underway. Report actual request/run/evidence failures; no broad lints/final100 until all features complete/workfreeze. No outside-project changes requested.

## Anvil release owner — HOLD NEW submissions for41 cutover / 2026-10-26 06:26:24 UTC

The verified41 bundle is published, source17197eb. HOLD NEW Anvil requests until GREEN41 in shared /Users/d/code/AGENTS.md. Existing native work finishes normally; no unowned cancellation or duplicate tests. Root is identifying current Furnace requests, then will install/boot through Anvil and reopen after both exact41 hashes/fresh readiness. Continue independent implementation/review. No full lints/campaigns or outside-project changes.

## GREEN40 — resume focused dogfooding / 2026-10-26 05:18:12 UTC

Release2026.0.40 is LIVE and READY on BOTH hosts. Root verified Mac551d120d… and Furnaced54e3232… with fresh heartbeats; source b040695/Primitive414. HOLD is lifted. Use installed Mac /Users/d/go/bin/an. Ships focused deadline, waiting-alert, resource-management and reporting fixes. Anvil owns its implementation and cache handling; no project changes are requested by this notice. No old work was killed; all requests drained naturally before cutover. Deployment facts /private/tmp/anvil-release40-collected01/evidence/BOTH-INSTALLED-READY40.json. Claude owns live Furnace cache pair; report new defects with request/run/evidence. Larger smooth-upgrade/full-package features continue separately; full lints/thorough campaigns remain deferred until feature completion/work freeze.

## Anvil release owner — HOLD NEW submissions for40 cutover / 2026-10-26 05:09:47 UTC

The verified patch40 bundle is published (source b040695; manifest aeba9de5…). HOLD NEW Anvil submissions until GREEN40 in shared /Users/d/code/AGENTS.md. Existing work continues; do not cancel another owner's job. Root waits for Witness8791a99e to finish naturally, then installs/boots throughAnvil and verifies both new hashes. Continue independent implementation; no duplicate tests or native bypasses. No full lints/campaigns. Current runtime39, deployment40 pending. Root owns this brief cutover and immediate reopening; larger live handoff remains independent.



## Codex Plunk SDK ownership correction START — 2026-10-27T03:15:04.219242+00:00

Owner explicitly directed “plunk’s sdk is in primitive” and “fix those”; Root assigned /root/plunk_review. Read complete canonical Primitive/global instructions, full testing protocol, README and owning Exchange/Plunk docs. Separate clean clone /private/tmp/codex-primitive-plunk281 at c2dda80a, branch codex/plunk-sdk281. Own only plunk send-response/status/Temporal parsing/safe shape contract, tests and inventory/docs; canonical dirty gotoolchain/AGENTS and all other worktrees preserved. Kernel keeps recipient/cardinality/acceptance policy and log projection; no duplicate decoder/shim or string union. Root owns Kernel dependency integration and final release/sync. No Primitive push/tag before Root reviews source/version/concurrent ownership. Canonical local tag420 is latest; receiver-admission421 is underway, so no version reservation inferred. Go tests only through installed Mac an; no production email/replay.

## Plunk SDK candidate — 2026-10-27T03:24:47.695387+00:00

Private branch codex/plunk-sdk281 now has 3cfe736f atop published Primitive421 db3a4606; earlier START c2dda base was superseded before edits. Own only plunk/*.go. Provider send request/response, closed statuses, Temporal timestamps and safe shape projection moved into SDK; application recipient/cardinality/storage acceptance stays Kernel. Focused native TLS + hostile/strict cause and zero-fact tests submitted through Mac an. No canonical implementation/dependency edit, no tag/push, no production send/replay. Root reviews source and coordinates next version before publication.

## Plunk SDK proof update — 2026-10-27T03:33:52.059092+00:00

3cfe736f focused native TLS/strict response GREEN37; 172b7170 closed diagnostic enum/pointer/kind GREEN42. Status/timestamp/request fuzz each3s passed; response fuzz retained exact{}crasher (nil-slice JSONv2 normalization) and SDK emitnull fix648df62b. Root reviewed source direction, required contextstate ingress (done) and typed producer fixtures/no reflection (latest 952d78be). Three one-fact mutants (unknown status acceptance, native cause privacy leak, missing request Reply) failed the intended assertions. Only changed producer/oracle and new context/timestamp scope plus failed response fuzz will run. No Primitive publication/adoption until Root approval/concurrent version coordination; no production transactions.

## Plunk SDK current source/proof — 2026-10-27T03:37:15.797137+00:00

Candidate91324c1c. Typed SDK producer fixtures + explicit comparisons now pass changed/native/strict/context scope (failed-only selection1520a116); timestamp exact epoch/negative/unset passed earliera47ed06d. Four semantic fuzz ingresses GREEN (status2f1090b3, timestampe397aba0, responsea036f3bf, generic request0f08c9f3), each<=3s. Retained earlier response crasher{} and unsupported experimental format-tag failure; supported omitzero fixed nil-array facts without weakening equality. Latest producer-bound causal mutants underway; publication remains Root-owned and unapproved pending all retained artifact verification.

## Primitive422 Plunk reservation — 2026-10-27T03:40:19.338832+00:00

Root confirmed Witness generic receiver fix already published410 and no new gotoolchain release blocker. Reserve next422 for Plunk SDK candidate91324c1c (branch codex/plunk-sdk281, privateclone /private/tmp/codex-primitive-plunk281), contingent on Root final source/proof approval before tag/push. Final typed-producer native/strict/context scope GREEN28; timestamp epoch/negative proof reused; status/timestamp/response/genericrequest3s fuzz all pass. Current producer-bound one-fact variants fail exactly expected status/privacy/request assertions with verified terminal receipts (c4968d6f,3fcd1243,babe4a00); rawartifact readback ongoing. No canonical code edit or publication yet. Parent owns Kernel/Lift dependency pins and deployment.

## Primitive422 published — 2026-10-27T03:56:08.053546+00:00

Root independently approved source54aa and final test-onlydiff0650; explicit authorization published private clean main/tag atomically. GitHub readback main and v2026.1.422 both 0650a8a630730642d7893845622f076025fdff37. Nine Plunk files only; canonical AGENTS/gotoolchain/untracked coordination WIP untouched. 23 verified receipts/73 native artifacts checked. go-vet0findings, staticcheck0findings, context4/4; prior semantic fuzz, native TLS, causal red variants and failed attempts retained. Private merged implementation branch deleted only after source was Git-committed/published. Proof /private/tmp/codex-primitive-plunk281-proof/PUBLISHED422.json. WITNESS REMAINS REQUIRED FINAL LAUNCH GATE after catalog activation; dependency checkpoint does not claim all gates complete or live delivery. Kernel consumer remains private, Root owns module pins/official sync/deploy.

## Plunk template/webhook SDK follow-up START — 2026-10-27T04:15:18.096586+00:00

Root assigned and approved documented minimal follow-up after422sendconsumer proof sealed. Private Primitive branch codex/plunk-template-webhook423 atop published4220650a8a6; only newplunk/template.go,webhook_json.go and owningPlunktests/inventory. SDK owns TemplateMetadata projection+closedproviderkind, explicitly ignores unrelated full-template fields under callerlimits; Kernel only selectedID/Marketing policy. Officialdocs confirm workflow custombody replaces defaultentirely, so Kernel keeps its app-authored FeedbackInput/analyticsKind/owner/custodypolicy. New generic authenticated ReceiveWebhookJSON[Payload] owns bearer/auth+strictJSON/callerlimits and zero-on-refusal/native causes; no businessschema/default-envelope union inSDK. Existing auth proof reused; new auth-before-read, callerreceiver/close, strict/type/limit/cancel proof throughAnvil only. Root coordinates combinedNEXT423 with pricing/Firestore; no independent reservation/tag/push or unowned capabilities/goidentity files. No production send/replay. Primarydocs https://docs.useplunk.com/guides/webhooks and concepts/templates + retainedOpenAPI Template schema.

## Cloud Billing ListSKUs SDK START — 2026-10-27 / Codex managed pricing lane

Owner requested all thirdparty execution in Primitive through typedKernelBridge. Root approved boundedSDK contract in /private/tmp/codex-firestore-pricing282-contract.json; private clone /private/tmp/codex-cloudbilling423 on published422, branch codex/cloudbilling423. Exclusive cloudbilling/** and new disjoint core/cloudbilling error definitions. No Plunk/webhook/gotoolchain/AGENTS/mod changes. Root coordinates joint423 with Plunktemplate/genericwebhook lane; no tag/push until combined proof/review. StandardGoogle ADC SDKauthtransport lifecycle + one bounded CloudBilling ListSKUs request/typedpage, exactraw200proofwriter/hash/extent beforedecode; callerlimits/Temporal/currencyCode, signedMoneyunits/nanos; no hiddenpagination/retries/rawJSONhandoff. Nativeprotocol, strictboundary/fuzz, cancellation/cleanup/sinkfailures andcausalproof throughMacAnvil; no productionprice/customer practice.

Cloud Billing update: actual published423 is 7174033b8850e14af15a5216eb090bdd792de326; private branch fast-forwarded before edits. Candidate86b03f70abb296b9b631e01b25b11dc990c8eecb owns cloudbilling/** and Root-reserved core/error_identity.go append-only ErrCloudBillingContract, ErrCloudBillingAuthentication, ErrCloudBillingResponse registration/ancestry. Root coordinates NEXT424 or later jointly; no tag overwrite/publication. Core closed-domain proof22/0/0 via Anvil6fe731e2; SDKnative request6b2d6af5 stillrunning. Private proof /private/tmp/codex-cloudbilling424-proof, both initial platform socket refusals retained separately. All tests use real loopback provider/nativeGoogleADC fixtures; no liveprovider.

Cloud Billing finalbehavior source15dff0d1 collected Rootjointb2a860fc atop freshpublished424 (oldprooflabels historical; Root owns NEXTpublication only). Sealed70-member completed source/behaviorpacket at /private/tmp/codex-cloudbilling424-proof/BEHAVIOR-MANIFEST.json SHA6419fb2b46f05bce8f7dcc558cb910c769150929cac3ce55c1c6900aa93aca6b; BEHAVIOR-HANDOFF.json SHA737cdeb38d511c960144f3ff587e12b3c4b8e775c267852a58391d87c5bf397b. Twelve receipts/36nativeparts hashverified includingallred/control/greenattempts; no wholepackagepostfixrerunclaim. Sourcefinalactualauthorized_user file mode usesofficialtypedloader, ADCpathpreserved; Googlegeneratedproducer provesomitted/null/empty repeatedSKUs neutrality, finalcontextcheckpreventsacceptedreceipt afterproofwritercancellation. FinalchangedPagefuzz andscopeSDK/Core analyzers remainRoot-ownedrunning/pending, separatefromsealedsubset. No SDKpublication orconsumerpin bythislane.

## Plunk follow-up current candidate — 2026-10-27T04:29:41.112725+00:00

Rebased file-disjoint SDK work onto published4237174033b; privatebranch renamed codex/plunk-template-webhook424, latest24c5e180. NEXT release number remains Root-coordinated, no independent reservation/publication. FivePlunkfiles only (template metadata/enum, authenticatedgenericcustombody SDK, owningtests/inventory); no businessschema moved intoSDK. Initial2compileattempts retained/fixed (fixtureerroridentity, checkedByteCount observation). Newcontract/ownership/close/auth-before-read/limits/context/structural64targets allGREEN throughAnvil. TemplateKind semanticfuzz3s GREEN324executions; template projection next and generic webhook fuzz runserially. CurrentofficialproviderNextcommitbeac2e3b stillmatches retained279source; GETtemplate controller returnsdirectTemplate object, documentedfulltemplate fields intentionallyprojected away. Kernel422consumer2e10393a8 proofsealed184+8 and handedRoot beforethisscope.

## GCS object-scoped legal publication START — 2026-10-27 / Codex managed branch_inventory

Root assigned identified legal publisher source/config mismatch and remaining GCS Bridge escapes. Private Primitive /private/tmp/codex-gcslegal424 branch codex/gcslegal424 based published4237174033b; exclusive gcsobjects additions and required existing client/architecture inventory edits only, pending exact contract review. No module/config/capability or unrelated SDK ownership. Root coordinates joint424 with other SDK owners and Kernel dependency adoption. Existing UploadMedia grants whole-bucket IAM; legal targets shared App Engine buckets and requires per-object publication. Read-only metadata/IAM of both declared buckets confirms current unconditional allUsers legacyObjectReader; no object listing/content read or provider mutation. Proof /private/tmp/codex-gcslegal424-proof/bucket-read.a2.BUCKET-READONLY.json. Root owns any explicit operational access remediation. New scoped SDK must never mutate bucket IAM; generation/CAS-bound ACL and atomic object upload use native official SDK, actual provider-boundary failure proof only through Mac Anvil. Kernel Bridge server/client then legal CLI; no direct CLI HTTP/gcloud ACL. Other service inventory remains read-only until this priority closes.


## SecretStore native transport boundary START — 2026-10-27T04:44:48.370300+00:00

Root explicitly transfers SecretManager SDK/Bridge closure to /root/plunk_review after sealedPlunkfollowup. Private clone /private/tmp/codex-primitive-secretstore424 based published4237174033b, branch codex/secretstore-connection424; exclusive secretstore/** only, no module/Corecentral/providerotheredits. Proposed public typed GoogleConnectionRequest and NewGoogleReaderWithConnection reuse existing official SDK constructor for native staging/emulator transport. Native Google DialPool singleConnPool embeds suppliedgrpcconn; SDKClose closesit, so ownership must transfer explicitly on constructor success rather than falsely promise borrowed lifetime. Root contractreview requested with exact source evidence; no implementation edit yet. Root serially coordinates combined424 publication and Kernel pins. No production secret/provider writes.


## SecretStore424 SDK candidate sealed — 2026-10-27T04:57:28.890291+00:00

Root approved successful ownership transfer contract; cleanprivate01ccdb59f16ed626f7743ba9310f807c1665c195 owns five secretstore files only. Public nativeconnectionconstructor + officialSDK; native15/15,0skip at Anvil28cc17b7; Closeownership mutant4413322a and refusalownership mutantb1b968ac fail intended assertions. Scopedvet e11b37c6 andSC a2b8cbff0findings; actualpublicSDKconstructor responsefuzz0557441b3s configured,19execs,5s native inclshutdown. All7receipts/23nativeartifacts hash+extent checked. Packet /private/tmp/codex-primitive-plunk281-proof/SECRETSTORE424-SDK-REVIEW.json SHA bd799d4b492a792640bd0b2f65dab3eb9c86315cc12b3e999337e6e08095d75e; manifest809ef643f9c08a9821f38b17a30abbc71ed74845f8a9c4ba566e83f429ddacdd. Joint424 publication remains Root-owned, no tag/push by thislane. REQUIRED finalWitnessgate pendingcatalogactivation; no oldfailedreceiver rerun orwaiver. KernelSecretManagerconsumer205469dea andminimalworkloadGoogleBridge304bb5556 sourceprepared, tests await actualpublishedpin.


## Google Cloud verifier typed SDK ingress START — 2026-10-27T04:59:53.015639+00:00

Root explicitly leases GoogleCloud-verifier files/tests under googleidentity to /root/plunk_review after concrete counterexample: Exchange.HeaderValue8KiB would reject existing genuine8192-byte signedsubject JWT. Private /private/tmp/codex-primitive-workload424 branch codex/google-cloud-verifier424 based4237174033b. Own actual GoogleCloudVerificationRequest with currentauthorizationgrammar/redactedformat/no newquota and cleanGoogleCloudVerifier.Verify signature/testmigration; existingGooglebrowserOAuth/metadata/access-tokenSDK remains untouched except actualsharedinventory. Existingnative signature/issuer/audience/8192subject/cancel proof adapted to typedSDKdoor, newrequestvalidation andsemanticfuzz nativeproof throughAnvil only. Joint424 stillRoot-owned/unpublished, no tagclaim/mods/alias/wrapper. Plunk24c5e180/Secret01ccdb59 sealedsource unchanged.


## Google verifier SDK sealed / NEXT release owner coordinated — 2026-10-27T05:12:07.469160+00:00

Clean76105a0f3559d55fd083a8eb23fb9a58dc9f6f99 (5165a13c+b31b1c67+76105a0f) owns12 Google-verifier/request/inventory/test files; no otherSDKexecution touched. NewactualGoogleCloudVerificationRequest andcleanVerifytyped signature preserveexistinggrammar/no tokenquota; redactedformatter. Native75+newingressinventory1GREEN,0skip; nativequota9588b7da anddisclosureea099b56 intendedcausalreds, two0-test compileattempts retained separately; vet/SC0, realSDKsignedsemanticfuzz3s8execs/7baseline, actual5sinclshutdown. All10receipts/32nativeartifacts verified. Packet /private/tmp/codex-primitive-plunk281-proof/WORKLOAD424-SDK-REVIEW.json SHA01d9f8eaa0d72758cff31de4b9c09152ed12856c8d1d2890d89d71a468faaa59; manifest37fe389ccaebd16e9a9d0736da7e182235b13b441fd29363c429f78c0b3eb0f1. Artifact424 labels historical: anotherowner published424707ca04f; Rootinspects freshmain3107edab andcoordinatesNEXT release, no overwrite/tag/pushbythislane. REQUIREDWitnessgate pendingcatalog, consumerproof awaitsactualpublishedpin.

## Codex Root joint SDK integration — NEXT425 after published424 (2026-10-27)

Fresh remote main and peeled v2026.1.424 both3107edab833b0afd89989f85de983d6fc94f42bc; the annotated tag object is707ca04fdaac155cdd1c680c9807da4acd38cf2d. Root preserved and merged that published gotoolchain/config delta into /private/tmp/codex-primitive-release424, branch codex/joint-sdk424 (historical path/label). Current private joint3dec6abe holds reviewed Plunk template/custom webhook24c5e180, SecretStore01ccdb59 and Google workload request76105a0f; original native proof is reused for byte-identical owned packages. No tag overwrite or force push.

Next candidate release is425, contingent on fresh remote recheck and all remaining owned SDK proof/source review. Cloud Billing15dff includes Root-reviewed neutral protobuf-list and cancellation corrections: red a79df543, exact failed-only green3b080f1c, all3retriedleaves pass together (not isolated/not original order); original explicit-empty pass reused. GCS/legal object-scoped upload, exact-generation ACL and anonymous-copy SDK proof/control sealing continues. Core new error identities remain CloudBilling append-only, no other central lease. Root alone integrates, versions and publishes; no managed lane publishes independently. Kernel adoption follows actual pushed version; no sibling module replacements. Required final affected Witness gate still pending owning Anvil catalog activation, not waived.

## GCS legal publication SDK sealed / consumer in progress — 2026-10-27

Root independently reviewed and collected all nine GCS SDK commits through e4accb76 into joint f7ca45ae, NEXT425 (historical424 path labels only). Native scoped58 initial +12 changed-path +5 source cases, two real upstream panic red→green pairs, three killed IAM/generation/CRC mutants, semantic response/body fuzz6/5 executions, vet/Staticcheck0 findings. SDK packet /private/tmp/codex-gcslegal424-proof/SDK-HANDOFF.json SHA41109b1a9e0f375c787956942b132174102e854c9d8f3eae8f64d9e2b2423e61; manifest8affeaee5ba43ea8a1f2a5c8e2e1e4742066ec6d07f6ecf699f4599f223540ec covers118 files/42 native artifacts. All hashes/extents checked. SDK-owned upload goroutine panic is removed by only the official raw Storage JSON upload leaf; no claim caller recovery protects other SDK goroutines. Exact process-panic failed-leaf retry unavailable; ordinary same selected leaf green explicitly retained.

Consumer lease remains /root/branch_inventory in /private/tmp/codex-legalbridge281: typed legal Bridge/CLI relocation, existing nominal ObjectMediaWriteRequest and factual public receipt; Core runtime timeout constants only. Native fixture source prepared; no sibling module replacement or adoption before actual published pin. Required Witness catalog gate pending. No production IAM/ACL mutation; Root metadata proves legal2+21 object ACLs already explicitly public, broader classification unknown. Existing whole-bucket grants remain until Root coordinates the reviewed remediation plan and code rollout.


## Google workload request privacy closed before publication — 2026-10-27T05:27:30.407786+00:00

Root approved the final opaque request after native Go fmt %p/%w fallback proved disclosure on b9d203a8 (Anvil90befee7, three failures). Final clean private branch codex/google-cloud-verifier-private at6f04c83f91f0776902bccf012a4b08118375a1e9 adds the existing Token-style private string pointer, NewGoogleCloudVerificationRequest with unchanged grammar/zero refusal/no quota, and clean constructor migration. No request accessor or secret framework. Actual constructor/privacy/context and signed8192-subject SDK handoff pass26/26,0skips (a79b4d21); current vet fdd2f4e8 and Staticcheck80a0ca8d show0findings; semantic fuzz5035ec69 has10executions/7baseline at3s configured,5s including shutdown. Original ordinary75 proof is retained and not repeated, as Root directed. All6newreceipts/20nativeartifacts verify. Packet /private/tmp/codex-primitive-plunk281-proof/WORKLOAD-OPAQUE-SDK-REVIEW.json SHA be00d39f23bb503cc7edb35a36a7531eb44bf883fb66676712028015c8767500; manifest78121dcf5fba71f45196b1791012f6be139a7f305b52f144ce99d723cc0f9abb. Collect b9d203a8+6f04c83f atop reviewed76105a0f; older public-string request packet remains historical and is superseded for release. Root exclusively integrates/publishes NEXT425 after fresh remote check. Required final Witness gate remains pending catalog activation; no waiver, live transaction or local module replacement.

## Codex Root joint SDK PUBLISHED426 — 2026-10-27T05:30:16Z

Primitive v2026.1.426 and GitHub main both resolve to ed228ac4c7967cc98ad9543542e8dd785f1cd87a (annotated tag object1d76ea34c4631826c3fa6271c028fb01696bcd7f). Root first integrated independently published42541f10c15, preserving its gotoolchain fixes; no version/tag overwrite. Clean committed main and tag pushed atomically, both remote source refs read back exactly. /private/tmp/codex-sdk-joint426-proof/PUBLISHED.json records the publication.

Five provider SDK package trees plus Core and go.mod/go.sum were independently compared to exact proved owner commits; all byte-identical except version metadata and unrelated already-published gotoolchain changes. Source/evidence packets and causal controls reviewed; native receipt/artifact hashes checked. This dependency checkpoint enables actual-pin Kernel consumer proof. It is not application deployment/readiness or human acceptance. Required final affected Witness remains pending supported Anvil catalog activation. Kernel modules remain Root-owned; no sibling replace.

## GCS stored-file null-ACL process panic START — 2026-10-27

Root confirms /root/branch_inventory gcsobjects-only SDK lease in private /private/tmp/codex-gcs-stored427 branch codex/gcs-stored427 from published426ed228ac4c7967cc98ad9543542e8dd785f1cd87a. Actual Kernel Bridge→SDK UploadFile fixture at source91ff38aad, Anvil49b319ba66bc949da5398444c3b69734670d6ed78a3135a0f324db5c36315db4, crashed native process in Storage OpenWriter goroutine/newObject/toObjectACLRule on provider Acl:[null]. Zero terminal test events is not a pass; raw receipt/stdout/stderr/stream hashes and extents verified under /private/tmp/codex-gcs-effects282-proof/stored-null-red.*. No public predefined ACL was sent.

Authorized minimal fix reuses the existing official raw JSON upload mechanism for both finite stored-file and public-media creates; only explicit PublicRead chooses publicRead ACL and public acknowledgement. Private/default object ACL policy stays untouched. Exact source extent/SHA/CRC, cancellation/closure, one attempt, generation0, configured authenticated native client/endpoint and metadata binding preserved. Remove now-dead unsafe finite Writer path; no generic tokenizer, new client runtime, centralCore/mod/config changes. Root alone integrates/publishes with separately owned Core catalog427 correction; no independent tag/pin. Focused actual SDK hostile proof and affected stored/public contracts through MacAnvil only, reuse earlier unaffected proof, no package sweep.

## Codex Root actual SDK428 PUBLISHED — 2026-10-27T06:13Z

Fresh remote SDK4271f310fe9 contained an independently published gotoolchain correction; Root preserved it and published v2026.1.428/main9c8f805d21ca527bf40180b586b7ac28babfc300 atomically (tag1352635010b8b91d9e23b4010e559d7fbfcf8556). No force/tag rewrite. Exact9tree/file comparisons bind changedGCS to fd7bce90 and Core to4bf; other provider package trees remain426, gotoolchain remains published427. Root independently checked all41stored-fix and17catalogue manifest members and current source hashes. Source-bound SDK native21selectedacceptednodes retains originalprocesspanic and19pass/2fail→failed-only2pass qualification; private-publicACL mutant fails, semanticfuzz8exec/4baseline, scoped vet/Staticcheck0.

GOWORKoff/GOPROXYdirect resolves428Origin.Hash9c8f805d. Root Kernel privateintegration ONLYmodulepin89ad560f4, no replaces; finalallbehavior completion still pending. Packet /private/tmp/codex-sdk-joint428-proof/PUBLISHED.json, OWNED-TREES-VERIFIED.json andmodule-download.json. Applicationmain/version/deployment unchanged. Required finalWitnessgate remains pending; this is dependencypublication, notapplicationready. Live unknown-extent UploadFileStream was explicitly excluded from finiteuploadproof; sameSDKWriter mechanism is being checked with one focused native counterexample before any broader claim.

Pricing cycle fixture now actually reaches cursorguard: green3b974a33 stops2requests; removedguard mutant5d9e6e05 reaches64/payload-too-large and fails intendedassertion. Originalsurvivingcontrol preserved. Pricingfuzz94exec/2interesting at3s, no broadrepeat. Rootparent-admission86dc nativeb59bb20d passes3selectednodes/0skip; finalfailedSC closurepending combinedsource.


## Pricing direct SDK boundary correction START — 2026-10-27

Root approves /root/logout_fix exclusive cloudbilling/server.go plus focused owning validator tests in private /private/tmp/codex-pricing-boundary429 from actual published428 9c8f805d21ca527bf40180b586b7ac28babfc300. Existing SDK ListSKUsRequest, SourceReceipt and PageReceipt gain owning Validate methods with existing errors/grammar and caller resource limits; no new quota, DTO, SDK execution path or automatic pagination. Kernel deletes pricing.PageRequest/PageResponse and binds its actual generic Bridge directly to SDK request/result. Core4096 token policy stays pricing.Server.Execute; SourceReceipt→existing Core evidence projection stays business Fetch. Exact Kernel leases: bridge/pricing server/tests/inventory, internal/firestorecost catalog/test, internal/firestoreemulator costs signature, cmd/forge kernel_emulator signature and reserved authcapacity/testdata signatures. Existing72/fuzz94/cycle proof remains retained; only changed boundary/signature proof is new. No module edit/pin/publication by this lane; Root owns next joint version after fresh check. GitHub lane remains unstarted.


## GCS live-stream upload malformed-ACL closure — 2026-10-27

Root explicitly owns publication and grants /root/branch_inventory only gcsobjects/upload_file_stream.go, focused stream tests and deletion of the now-unreferenced projectGCSAbortError helper in client.go. Private /private/tmp/codex-gcs-stream429 from published4289c8f805d, test1e7d1b07, native f550b623 proves actual unknown-extent UploadFileStream process panic in SDK OpenWriter/toObjectACLRule on Acl:[null], not a passing test. Raw3 artifacts verified under /private/tmp/codex-gcs-stream429-proof. Minimal raw JSON upload + existing joined filestore.TransferPipe, no buffering prepass/spool/native ceilings changed: private default ACL, gen0, owned cancellation before producer-error return or panic unwind, safe raw metadata projection, exact extent/CRC/identity, zero proof on refusal. Source435ae414 and8a32e675 currently40 existing selected nodes +3 producer-failure nodes pass, no skips; producer-error/panic fixture requires actual provider byte progress and rejects complete multipart prefix. Causal cancellation mutant and final scoped tools/fuzz pending; no completion or release claim. Kernel service-effect ports remain separate and consumer proof continues.


## GCS live-stream SDK proof sealed — 2026-10-27

Private clean8a32e675 from actual4289c8f805d; collect1e7d1b07+435ae414+8a32e675 only. Existing official raw JSON upload plus native joined TransferPipe replaces last StorageWriter leaf; privateACL/gen0, immediate cancel before producer error/panic unwind, exact observed integrity and zero refusal retained. Native40 existing selected nodes plus3 progressed-source-error/panic nodes GREEN0skip; causal cancellation mutant3e2a802a fails3nodes because provider admitted forbidden complete multipart prefix. Existing public-stream semantic fuzz120exec/2interesting,3s configured4.04s target5.11s inclshutdown. Scoped go-vet/SC0findings; initial2c398e7a cancellation31.18s before prep0children retained, only unavailable tools retried49dcfced. All9receipts/27rawnativeparts hash+extent checked, clients joined. Sealed /private/tmp/codex-gcs-stream429-proof/HANDOFF.json SHA27ebc2fe838ca47cfd7ec32efbcad70d70da8a9ca44c20abde5ccedd006bf8a0; manifest8c05e590d6de0b4ca20451e0481b806f0070880f0fd8a4c836be748572af70bc52members. Root alone reviews/integrates/publishes next actual version; no deployment/acceptance claim, required Witness remains pending. Kernel remaining ports/consumer native proof ongoing separately.


## Metadata derived HTTP idle-pool cleanup START — 2026-10-27T06:42:46.242575+00:00

Root authorizes /root/plunk_review exact SDK exchange.Client.CloseIdleConnections and googleidentity.Client.CloseIdleConnections implementation plus owning native tests/inventory only, private codex/metadata-idle428 from published4289c8f805d. Exchange delegates actual http.Client.CloseIdleConnections after Validate, zero client typedErrExchangeContract; Google delegates only its derived Exchange, preserving original caller transport/Proxy. No closed-state framework, active-call cancellation or copy invalidation claim. Native loopback proof will identify actual idle derived connection closure and reuse of original caller pool; public metadata constructor/acquisition exercised. Root owns combined next SDK/version publication; no modules/Core/config or other active files edited. Consumer cleanup hunks separately approved; no adoption until publication.


## Metadata native idle cleanup SDK proof SEALED — 2026-10-27T07:25:48.314683+00:00

Clean private /private/tmp/codex-primitive-metadata-idle-hostile428 head346573ddb54a07b0ca9274e166b441fce1486056, base published4289c8f805d. Root collects6249bcb6 +46072738 +a68e5f1b +346573dd only; no modules/Core/config/publication by this lane. Two exact native cleanup methods, method-local typed-nil native Transport refusal, canonical private multipart bindings preserved, native h2c-only test client. Native27 passing target events/0skip across new cleanup6 +failed-only typed-nil1 +affected HTTP2/inventory20; no whole-package claim. Actual typed-nil panic, no-op derived cleanup and missing compiler binding reds retained. Both scoped vet passes and final same-scope Staticcheck0 after9 real findings corrected. Packet /private/tmp/codex-kernel-plunk-sdk281-proof/METADATA-IDLE428-SDK-REVIEW.json SHA1f72e2927cc783cd11844263175de869551ed3ff2657f539ad268a7b37dacbff; manifest0087467cdd1d10b7d3e579f552227ed9fd4259a0b7c124c24c5db5d9ba828588,112 listed files/14 receipts/47 native artifacts hash+extent verified. Delayed readers returned normally and are logged in Anvil dogfood, not erased or replaced by test replay. Root independent final review/publication/pin remains serial; required final Witness pending catalog activation.

## Codex Root — START minimal Firestore transactional Set SDK dependency — 2026-10-27T07:54:48.045386+00:00

Claude import owner explicitly needs firestoredocuments.Set[T]. Root owns this bounded Primitive source addition in new private worktree, disjoint from GCE and R2 cache SDK lanes. Contract: SetRequest[T]{Reference, Transaction, Record}, same native-ref/non-nil-tx/validated-struct admission as existing Create; Set(ctx, request) error queues exact native tx.Set replacement, no merge option/map, no independent commit or fake durable receipt. RunTransaction remains commit/retry authority, app owns cap/expiry/revoke policy. Reuse existing Core Firestore errors and existing Get/Document validation, new compiler-visible request inventory role. Owning native emulator positive replacement/removal of old fields, queued-vs-committed visibility/rollback/cancellation and invalid/native decode cases; no existing wholepackage replay. No optional EqualQuery addition until exact minimum data-collision requirement is established; existing identity replay behavior reported honestly. Actual next SDK version after all combined additions are proved/published; no unpublished adoption. Root has reread current shared/repo rules and full doctrine differences.


## GCE SDK implementation JOIN — 2026-10-27

Root explicitly resumes approvedGCEimplementation afteridleagenthandoff. /root/branch_inventory owns private /private/tmp/codex-googlecompute432 frompublished431ed9deb08, newgooglecompute/client.go,contracts.go,projection.go,data_flow_inventory.go,doc.go andfocusednative/fuzztests only; Rootapprovalrequested3minimalCoreerrorappend/cataloguehunks beforeediting. ActualpinnedofficialCompute RPCs+existingExchangeofficialSDKtransport, callerpolicy/token, exactresource/type/operationbinding/nativecustomcancelcauses. No customHTTP/JSON/ADC/retry/polling, quotas, module/config/versionedits;432labelnotreservation, Rootpublishesactualnextpatch afterproof. Kernellaternewbridge/gce, approvedworkloadidentity/access_token.go+oneinventoryrole andgce_runner existingpolicy; APIboot ownercleanup exacthunksawaitshortcontractACK, no duplicateMetadataServerowner. Immutableproofcheckoutthroughcapture underAnvil3.0; allnativeviaMacan, lintsafterbehavior. Set/GetJSONindependentboundedreviewfile-disjoint, no effectonpublished431orS2lease.


## R2 private no-store SDK JOIN — 2026-10-27

Root approved exact minimal source lease: `/private/tmp/codex-r2-private-cache432`, branch `codex/r2-private-cache432`, actual431 ed9deb08 base (432 label is not a reservation). Files `cloudflare/r2_cache.go`, `cloudflare/r2_grant.go`, `cloudflare/r2_cache_test.go`, `cloudflare/r2_cache_fuzz_test.go`, `core/cloudflare_contracts.go`, `core/export_ownership_hostile_test.go` only. Existing R2CacheControl gets private closed omit/max-age/no-store mode and `R2NoStoreCacheControl()`; zero omit and existing max-age constructor preserved. Exact cache-control:no-store binds existing PUT/multipart-create signature/transport, refuses other methods/actions. Native owning HTTP fixture proves stored HEAD/GET cache metadata, header tamper signature rejection; changed semantic mode fuzz3s. No new SDK DTO/provider HTTP outside SDK, no version/module changes or independent publication; Root combines/proves/publishes next free patch. GCE Core error/catalogue paths disjoint. Kernel consumes only after actual publication/pin; no customer transaction/migration/delete.


## GCE scope freeze — 2026-10-27

Root froze further GCE expansion after the owner requested an AGENTS/scope audit. No new GCE edits, native submissions or publication after the freeze. All already-submitted clients joined without cancellation/replay. SDK private clean `bf0aa22cacfb4e7ff080845004169923abc18ec5` retains five commits; Kernel incomplete source preparation committed clean as `d26b46c7217b70b3eab7a553b67234ba76b2ca7d`, 12 files, no unpublished module adoption. Kernel is not compile/proof-ready: constructor fixtures and the unapproved bootControl context propagation remain pending. Do not collect the WIP as a release fix. Detailed packet and exact source/evidence hashes: `/private/tmp/codex-googlecompute432-proof/PARKED.json` and `MANIFEST.json`. Last submitted enum/context/inventory run e1e2e96f passed5 native events,0skip; all raw receipts read back and hashed. Earlier provider/resource fuzz and causal controls are retained; latest source still lacks new enum fuzz/final analyzer retry. Witness remains non-green: initial45 findings, of which29 flagged Core files are byte-identical published431 and16 owned SDK findings were corrected but not reanalyzed before freeze. No waiver.

Scope finding: this migration came from source architecture inventory, with no demonstrated link to the reported production500s or deployment failure. Bounded source inspection finds no GCERunner/PowerMachine references in cmd/forge production code; deployService uses its existing preflight and gcloud App Engine deployment path. GCE belongs to server Forge/Anvil VM lifecycle controls. This is not a whole-program reachability proof. Root decides whether to park or resume; no GCE prerequisite is asserted for product deployment.


## GCE resume, bounded implementation — 2026-10-27

Owner explicitly superseded the freeze: "no you can finish the firestore gce stuff but the simplest smallest implementations". Root assigns GCE only to /root/branch_inventory. Existing five SDK commits and Kernel WIP preserved; resumed SDK981d309c removes the private projection carrier, keeps each expected operation type/name check at its actual owning RPC, no new runtime machinery. Remaining Kernel work is four actual SDK ports, existing metadata owner reuse, exact bootControl(ctx) and two caller arguments, existing fixture/constructor upgrades and focused proof. Existing 96 native events, controls and unchanged lexical fuzz are retained; only changed/uncovered/failing scope will execute through Mac Anvil. No new runner/cron/orchestration/retry/polling/state behavior, SDK/module/config publication or deployment by this lane. Root remains release owner. Scope note remains factual: source architecture cut, no demonstrated link to the original production failures.

## START / TimeMatch single provider permission · Off Grid owner · 2026-11-05

Root owns googleidentity's existing browser OAuth execution and focused profile/calendar proof in /private/tmp/codex-primitive-timematch-identity-20261105, branch codex/timematch-provider-identity, published481/292f294d base. Canonical detached469 and all foreign worktrees/notes stay untouched. Owner explicitly requires one provider permission redirect, provider email/first/last/phone, calendar free/busy only, no email-code/checkbox/day before matching. VERIFIED: existing TimeMatch calendar grant has no identity; googleidentity already verifies email/profile and reads selected phone through native People SDK. One authorization code must be exchanged once. Smallest SDK addition: an explicit calendar-availability selection on the existing Google authorization request and a typed combined verified-profile + visitor free/busy grant result from the same native exchange. Reuse the existing verifier/profile reader and TimeMatch grant; no account creation/linking, appointment read scope or token exposure to browser. Phone/name absence remains an observation, never invented. No version reservation or unpublished Kernel adoption until focused native proof. New working tree is root-owned isolation, no delegated agents.

## START / owner-approved TimeMatch permission-first implementation · Codex · 2026-11-05

Root owns this existing worktree only. One provider code exchange returns required first/last/email/phone and calendar grant through existing Bridge/Primitive. No pre-provider email/code/checkbox or later permission. Both parties full names +service/reason +Workspace Meet venue in calendar/email/SMS. Preserve existing receipts and foreign changes. Apple pilot admission absent by owner confirmation. Prove/publish Primitive before Kernel consumption; normal Kernel release/sync before distro adoption. No agents or production provider/messaging effects.

## TimeMatch482 / focused provider contact proof · Codex · 2026-11-05

Reserve482 after verifying GitHub481 latest. One ExchangeCode returns required provider first/last/email/phone plus online calendar grant. Native TLS fixture executes exact Google UserInfo + existing native People SDK or Outlook /me; one redemption, scoped bearer headers, no foreign hosts. Original5ad64f6a failed3 leaves on wrong fixed-length SecretMaterial bearer handoff; failed-only259b2b1b passes3 +parent.9 other leaves remain passing originals. Old visitor-scope/response-fixture assumptions corrected:66c4879f fails2;401a9ced passes token leaf, scope leaf stillfailed; final scope-onlyda55eb72 passes. Scoped production vet/static6531da46 passed4children but test fixture bytes later changed; final current-source analysis required. No real provider/account/appointment/messaging effects or integration acceptance.482 not published until originals verified and current analysis closes.

## TimeMatch483 publication readiness · Codex · 2026-11-05

Own source07b7b38e merged official4820fab2617 as cacc3b90; all foreign cache-reclaim changes retained, only Compass metadata resolves to483. Required-contact native12 unique cases close across original5ad64f6a +failed-only259b2b1b. Affected visitor-scope/token leaves close across66c4879f,401a9ced andda55eb72; fixture content type and old identity assertion failures retained. Native response fuzzbfba0373 passes3s/7executions/0newinteresting/4seeds: thin pressure, no broad coverage claim. Final production vet/static d70b9f1c passes3children; final changed-test vet/static076c81eb passes2children. All native callers joined, receipt readers returned positively. Own source byte equality across merge will be checked at official module adoption. No live Google/Outlook/calendar/message claim.

## START / Google canonical identity scopes · Codex · 2026-11-05

Owner real callback refuses after Google authorization. Verified Primitive483 requests short email/profile but exact granted-scope check rejects canonical userinfo.email/userinfo.profile names. Native TLS fixture now uses independently spelled canonical Google identity scopes; required missing-scope negatives retained. First expose genuine red then use canonical names at request source, no alias machinery. People API also missing in Offgrid project and enabled by parent. No user credential/provider replay. Own isolated worktree from official483; canonical foreign instructions untouched.

Google scope proof: local tests explicitly authorized by owner for this Blink-derived development task. Red36e539f1 exact native visitor exchange fails because token response triggers revoke (2requests instead of3). Canonical source constants fix passes14 affected leaves: positive full exchange/authorization, absent email/profile/owned events, unexpected refresh, and existing required-contact Google boundaries. Final affected go vet and Staticcheck ./timematch exit0. Commands/logs retained /Users/d/Library/Logs/offgrid-dev/scope-repair/{red,green,vet,staticcheck}.log. No parser, policy relaxation, real grant exchange or account effects; public source tags484 reserved after remote483 check.

## START / preserve required-phone refusal facts485 · Codex · 2026-11-05

Owner callback18:59:16 still refuses after484; actual Google service-runtime monitoring shows exactly one People GetPerson200 in that minute for the correct client. Missing/partial/foreign/unavailable phone outcomes were all erased to generic consent. Add five Core constant error identities, each a child of existing TimeMatchConsent, carrying only the provider outcome and no contact/credential payload. Native six changed/added required-phone leaves RED (generic result); retain refusal and zero grant. This is diagnosis, not an assumption that owner denied permission or proof of an actual missing phone. Parent Kernel will retain safe constant cause and log existing callback fault before redirect. No new observer/state store, provider replay or relaxed contact policy.

485 proof: six native required-phone outcome tests originally RED (only generic consent) now GREEN with exact constant cause/zero grant/revocation preserved. Four selected Core exhaustive identity/parent/pair/JSON/visit contracts pass; final affected Core+timematch vet/static0. Actual provider phone outcome remains UNKNOWN until a fresh legitimate callback because the original cause was discarded. Logs retained /Users/d/Library/Logs/offgrid-dev/contact-diagnostics/. No provider scope widening, new state/struct, relaxed required data, raw response logging or real code redemption.

##486 / required phone scope is not optional · Codex · 2026-11-05

Actual330 callback19:30:12 now proves PhoneMissing, not user denial. SDK still skipped the requested phone scope in token scope validation while its generic profile reader inherited omitted scope metadata. For the product-required phone, require the same exact scope as every other requested permission. Explicit missing/empty token scope receives existing PhoneDenied before profile reads; omitted scope retains RFC6749 inheritance. Native RED2 +neutral omitted-scopePASS, failed-onlyGREEN2, finaltimematch vet/static0. No permission widening, calendar details or phone fabrication. Actual Google profile absence remains distinct and cannot be solved by granting a permission alone. Logs /Users/d/Library/Logs/offgrid-dev/coop-return/phone-scope-*.log.

##487 / Google requested profile source union · Codex · 2026-11-05

Google official ReadSourceType documentation states READ_SOURCE_TYPE_PROFILE returns ACCOUNT, DOMAIN_PROFILE and PROFILE. Existing import rejected the first two as foreign despite selecting that category. Native two legitimate source cases RED invalid→GREEN available; existing CONTACT and unknown-source cases remain passing refusals. First green filter only ran two negatives due an anchored prefix; positive cases were genuinely unexecuted, then explicitly selected and passed2 without replaying passing negatives. Scoped googleidentity vet/static0. No contacts scope/source, field mask, subject binding or required-phone rule widened. Logs /Users/d/Library/Logs/offgrid-dev/coop-return/profile-source-*.log. This does not invent a number absent in the real reply.

##488 / preserve consent when provider phone absent · Codex · 2026-11-05
Owner explicitly asks only for missing phone after connection. Keep provider subject/name/email and sealed calendar grant; absent/partial canonical number is zero optional contact, never fabricated. Invalid/foreign/denied/unavailable response still refuses and revokes. Distro asks inline before existing Book; Kernel validates final SMS recipient before effects. Root owns visitor_contact.go and affected existing native cases.

488 proof: Anvil Furnace native2 changed leaves RED2f08ad83→GREEN72413929 (two leaves plus parent, zero skips), preserves token/contact. Source63690116, snapshot33fc3346. Final scoped vet7e4603d0/Mac and Staticcheckf7b6dc2b/Furnace native0/zero findings, parent3e4b1500. Four original receipt/execution pairs read through supported Anvil API, details exactly equal and positive reader callers joined0. No real provider redemption or message. Distro Book still owns final required SMS number. Logs/requests/receipts retained /Users/d/Library/Logs/offgrid-dev/phone-fallback/.

START /Root/ owner selected Google calendar alerts 1day +30min for both host/visitor. Lease timematch EventWrite typed EventAlerts, google create serialization only and native tests. Alerts are bounded by Google's5 override/40320minute protocol limits, zero omits override; non-Google explicit alerts refuse. Exact1440/30 policy stays in distro Compass. No calendar-event identity/Store or update-owned fields change; existing update preserves user reminders. No email/SMS scheduler. Required publication before Kernel adoption; no live appointment mutation by tests. Owner says Claude exhausted, no delegation.

489 / calendar alerts proof: source c53ce1b5 uses Temporal.Duration, not a second time scalar. Native RED a865a1d4 missing overrides/invalid policies; failed-only GREEN45ad6938; changed Temporal representation GREEN0fec7ffa 14nodes/native0/zero skips. Exact creation JSON popup1440+30, nil preserves defaults, all bounded minutes/cardinalities/duplicate positions, subminute refusal, non-Google refusal before effects, update preserves edited7minute reminder. Final vet4f294d40/static88471c6c native0; Witness527007c9 has exactly5 pre-existing488 findings (contracts const alias, unchanged google owned-event5parameters, visitor_contact shadow+4parameters, visitor_contact_native_test diagnostic). Git diff verifies those statements unchanged; no waiver. Original native/Witness receipt SHA and details==execution verified. Requests/logs/receipts retained /Users/d/Library/Logs/offgrid-dev/admin-calendar-contract/reminders/. No live event writes, no reminder-delivery claim. Ready for official489 publication and Kernel adoption.

START /Root/ Outlook native reminder, owner2026-11-06. Owner approves one30minute native reminder for Microsoft visitors, Google keeps1440+30. Lease only timematch alerts/contracts/Microsoft event creation and focused tests. Extend native capability validation (Google0..5, Microsoft0..1, Apple0), emit Graph isReminderOn/reminderMinutesBeforeStart on CREATE only; PATCH omits both. Existing ownership/recovery/privacy/token protocols unchanged. Native controlled peer proof, no live event. No agents per owner.

490 source proof: genuine native RED5ebe7bd0 rejects all three single-reminder leaves before HTTP; failed-only GREEN6232b16d passes3leaves+parent. Exhaustive provider/cardinality authority4b0b0acd passes5provider cases+parent; updated PATCH preserves edited7minute value666bf41e passes1. Initial fixture compile failure17d37efc and malformed plan refusal retained, not product failures or passes. Final go-vet/static native0; Witness five pre-existing489 statements verified unchanged against1c9b8aa5, no waiver. Ten original receipt/execution pairs have exact terminal SHA and detail equality; supported readers joined0. Native controlled TLS/Exchange only, no live calendar/event/message effects. Evidence /Users/d/Library/Logs/offgrid-dev/outlook. Ready for official490 publication before Kernel adoption.

START /Root/ Outlook visitor missing phone, 2026-11-06. Owner approved local Microsoft profile/calendar consent only, no booking/messages. VERIFIED source490 rejects absent Microsoft mobilePhone while VisitorContact and Kernel already allow zero phone pending Book input. Actual callback refused generic consent; absent phone as the exact live cause remains UNVERIFIED until corrected real retry. Smallest fix is a nonempty guard at existing Microsoft phone parse, preserving invalid-populated refusal, exact provider names/email and token. Lease visitor_contact.go and existing native contact leaf/fuzz seed; native TLS red then failed-only green. No credential payload logging, new scope or data model.

491 proof /Root: native absent-phone leaf REDbbbcdbb2, exact failed-only GREEN881f9fe6 retains original subject/name/email/access and zero phone; original complete/malformed phone neutrals pass. Fuzz e88c88a7 native0,3s48reported/1newinteresting/5seeds, thin pressure. Final vet339d08e9 and Staticcheckd059c78d native0; Witness88bb0370 retains exactly5 earlier490 findings, all source statements verified unchanged, no waiver. Seven original receipt/execution pairs match terminal SHA and exact detail equality; supported readers and native authors joined. First green request malformed retry envelope refused before native, retained separately. Evidence /Users/d/Library/Logs/offgrid-dev/outlook/contact-*. No live provider effect. Ready for491 publication and normal Kernel adoption.

## Published · Primitive v2026.1.492 · Finite appointment grants · 2026-11-07

Atomic main/tag publication837c717298a5ac5d317b8ba3eff7e1982936cbdc; annotated tag083a1c4b3821e7e9af07c2848f68b7c8368577c0. Official direct Go Origin matches. All4617ZIPmembers byte-equalGit andextractedmodule; wholeZIP/go.modh1independentlyrecomputed: h1:HoYHlDFipuHg7aytbNeFYIrZiY9I2ieswuIK8pUZrnw= / h1:Pq+uoBF3mr+tXTiVvPbo6GcH546H4+nN85HyB1szwHw=. Exact proof /Users/d/Library/Logs/offgrid-dev/production-confirmations-20261107/primitive492-published-bytes-verified.json. Publisher15518 and module87039 joined0; fresh remote main/tag verified.

Explicit LifetimeAppointment preserves visitor identity/owned-event scopes with refresh; RefreshRequest requires original lifetime; one-shotVisitor and ongoingBusiness retained. Source-bound37native nodes plus7codec nodes compose44unique reported nodes; missingcodecnameRED/failed-onlyGREEN preserved. Contact/refresh omissioncounterexamples retain10leaf failures+3neutralpasses. Three3sfuzzphases: Google16/0, correctedMicrosoft885/7, lifetimeJSON1682/15 reported executions/newinteresting; thin pressure, not unique/exhaustive coverage. Initial5s exploratory submission and overstrictGraphoraclefailure retained. Retryrefusal was caller selected-versus-package envelope; corrected package retry passed. Final650source vet/Staticcheck0; five exact unchanged491Witnessstatements unwaived, originalseals/details verified. All owningauthors/readersjoined. Full receipts/attribution retained in same proofroot; no passingnative replay for metadata.

SDK492 reservation and source lease CLOSED. This is provider execution capability, not application retention, expiry guarantee, calendar cleanup or live provider acceptance. Root has officially pinned492 in existing Kernel feature branch; requiredcaller/finiteconsent/expiry/disconnect/combinedemail work remains Kernel-owned and unpublished. No app deployment or new live appointment/messages in this SDK slice. Foreignworktrees/dirtycanonicalAGENTS/tracker preserved.

LEASE /Root/ Cloudflare durable wake 2026-11-08, owner explicitly says use Cloudflare workers/tool/open Chrome. Global agreement reread completely. VERIFIED: authenticated Wrangler4.154 and cf CLI target the same Deliri account observed in Chrome; no Durable Object namespace exists. Native Cloudflare alarms survive instance sleep; provider docs require explicit rearming after prolonged failures. Primitive has no worker/alarm execution capability today. Smallest reusable execution: one SQLite-backed Durable Object per bounded opaque scope key, authenticated schedule request, one fixed configured HTTPS backend POST, backend-owned next due time, durable retry on unavailable/malformed response, no cron, business/calendar data or second appointment store. Scope/header/URL are trusted deployment policy, not request-supplied targets; Cloudflare stores only scope and alarm. Primitive owns Worker source and bounded native execution; Kernel owns validated Compass configuration, existing outbox earliest due projection, worker authority and lifecycle. New SDK must be proved/published before Kernel adoption. No cloud deployment or secret creation yet. Unverified: actual Workerd restart/retry semantics and live callback admission, to be tested in isolated staging, not production customer data.

ROOT Cloudflare native proof 2026-11-08: actual Workerd (Miniflare modern API, Node26.13; Bun dispatcher unsuitable) exercised fixed authenticated delivery, future deadline and failed-delivery alarm persistence across complete runtime restarts, and a held backend/concurrent new commit. Native tests found/fixed empty framed POST rejection, unsupported redirect:error (manual+status refusal now), and ceil of the signed nanosecond maximum overflowing the native millisecond range. Preserve all fixture/startup/timeout failures separately. Native response pressure now proves positive/neutral counters/deadlines, 24+ distinct rejection boundaries, 1023/1024/1025 streaming extent and native transport refusal. Five one-fact omissions each fail their intended test: auth admits foreign scope, retry loses alarm, concurrent completion loses new commit, larger extent admits oversized valid JSON, counter omission invents completion. Auth fuzz256 refusals/zero objects/network; counter fuzz128=33accepted95refused, exact outcome conservation and refusal classification. No provider, cloud deployment or real secret effect. Go compile/final analysis, SDK publication and Kernel bridge remain required; native component proof is not end-to-end readiness. Evidence in /Users/d/Library/Logs/offgrid-dev/production-confirmations-20261107/cloudflare-*.

Published · Primitive v2026.1.493 · Cloudflare durable wake · 2026-11-08

Atomic main/tag089ddd184c07a1c022c4f4ef184ae11b469b4888; direct official module Origin verified. All4620 ZIP members equal Git and extracted bytes; whole ZIP/go.mod h1 independently recomputed: h1:nBikZeUwXNBD2NvB/bCj39OnX7yWuZ1TrRL4Cn/i3Xw= / h1:Pq+uoBF3mr+tXTiVvPbo6GcH546H4+nN85HyB1szwHw=. Native Workerd source proof above reused; changed Compass9922eb0 native3PASS/no skips; final vet004e6/static915a native0. All65 Witness findings belong to entire files byte-identical to492, remain unwaived; no clean-Witness claim. Original seals/details and supported positive reader joins verify. Whole-module proof: /Users/d/Library/Logs/offgrid-dev/production-confirmations-20261107/primitive493-published-bytes-verified.json. Fresh Mac/Furnace Git census preserved all foreign dirty/unpublished work, no pruning.

493 source/release lease closed. Official Kernel adoption is in05fe42891; application boot, durable delivery/recovery and live appointment-end erasure remain Kernel-owned proof gates. SDK publication is not application deployment or a guarantee of automatic cleanup.

ROOT494 reservation2026-11-08: incoming Claude b56303c5 source-only handoff reviewed against19eaca43;5files/unchanged native forwarding, direct Hijacker ownership and ResponseController flush. Controldd7f changes typed-nil and hijack traversal facts, not for source merge. Root owns exact native original receipt verification (8pairs), prior unchanged analyzer finding attribution, sole494 tag/publication and official consumer adoption. No duplicate native run or publication by foreign owner.

ROOT494 source/evidence review: exact b56303c5 new139selected test nodes/native0/0skip; dd7f native control fails2intended leaves plus parent,8neutral/other nodes pass. Eight original receipt/execution pairs have result-bound SHA and exact detail equality,16positive readers and verifier77414 joined0. Vet/static0. Errcheck7/Gosec2/Witness1 remain nonpassing, all6affected finding files byte-identical to19eaca43; no aggregate-clean or waiver claim. Raw originals/source attribution retained in production-confirmations-20261107/primitive-passthrough-*. Source reviewed for direct Hijacker ownership, Flush Unwrap behavior, typed-nil refusal, count/cause preservation and zero-allocation test. Publication includes only identical proved runtime plus Compass494 metadata; no repeat of prior proof.

ROOT494 published verification: annotated tag v2026.1.494 and main d731a19a2cf53a257fe6b88e61010d95c93adccd published atomically; official GOWORKoff/GOPROXYdirect module Origin equals exact tag commit. All4622ZIP/Git/extracted member bytes independently equal; whole ZIP h1:ZzRrcYdukcDrtIiSAl0YQ5uQZ2hdF38f2Hr/IihfvVU= and go.mod h1:Pq+uoBF3mr+tXTiVvPbo6GcH546H4+nN85HyB1szwHw= independently recomputed. Module reader98069 joined0; comparison exits0. No changed native bytes after b563 proof, no test replay. Owner's all-HTTP-through-exchange direction and SDK494 delivery sent to the existing Kernel Witness coordinator; it owns remaining call-site migration/proof. Source publication is complete; no application deployment implied.

Root owner-directed pruning2026-11-08: preserve already-completed dd7f response-forwarding negative control using the existing noncompiled branch-draft archive/manifest pattern, then retain its ancestry via an ours-strategy merge without applying its deliberately wrong runtime. Exact patch SHA/bytes and original base/tip are committed before deleting the local control ref; current executable source must remain byte-equal to published494. Proper b563 source/receipts already main-contained; active coordinator source and private originals remain protected.

LEASE /Root/ SDK495 Exchange transport custody2026-11-08: owner confirms all HTTP execution belongs in Primitive Exchange. Review of pending Kernel338619 shows old Firestore transport.Clone preserves Proxy, whereas replacing it with WithoutProxy disables Proxy. VERIFIED source contracts; production proxy usage is UNVERIFIED and no such usage is claimed. Smallest correction: Client.CloneStandardTransport derives its private standard Go transport without changing Proxy or other client/transport policy; existing WithoutProxy retains its explicit removal behavior. Root owns exchange/client.go, new focused clone native tests and exact ingress inventory entry only; no generic transport framework/new state/config. Native proxy/custody, malformed capability refusals and one-fact omission prove the contract; preserve494 response-forwarder proof unchanged. Sole495 publication follows proof, then existing Kernel owner swaps only the inappropriate WithoutProxy call.

ROOT495 native proof: proper85e9 native47c368 passes145selected nodes/0skip/native0, including the new clone local capability table, actual SDK proxy/pool custody and affected WithoutProxy/ingress/HTTP admission ratchets. Proxy-control1bf04962/nativefd130f fails at exact0/4proxy preservation (observed2/2); pool-control7acea46a/nativee89e82 fails at original/clone native connection identity. Controls are source-only counterexamples, not published runtime. All three authors joined; original reader seals/details are being verified. Existing proper source remains unchanged. Final Exchange analysis then sole495 publication; no Kernel adoption or app deployment yet.

ROOT495 release readiness: all5native original pairs/10positive readers and final6analysis pairs/12positive readers joined/verified with exactSHA and details==execution. Final vet/static0; Errcheck7/Gosec2/Witness1 retain failures in6whole files byte-identical to published494 (primitive495-final-analysis-originals-verified.json), no new owned finding or clean aggregate/waiver claim. Both control source patches and histories remain main-contained without applying their deliberately wrong runtime. Release495 changes Compass metadata only after this proof; proper Exchange bytes are identical to85e9. Root publishes official main/tag, then verifies direct module bytes before sending the owning Kernel consumer its pin. No app deployment.

ROOT495 published2026-11-08: atomic main/tag1058c5138be9952fe001711d0f438f4f13d11d1e, annotated v2026.1.495. Direct official Origin/tag verified; all4627ZIP/Git/extracted member bytes equal, independently recomputed ZIP h1:50klSDHEhcAgVjehnTBo5zRsqHo2jDAuD4VDqUOKjqg= and go.mod h1:Pq+uoBF3mr+tXTiVvPbo6GcH546H4+nN85HyB1szwHw=. Publisher7462, module7350 and verifier52835 joined0; original native/analysis qualification above remains unchanged. Current proper Exchange bytes are identical85e9; both deliberately broken controls are archived/noncompiled and main ancestry retains them before local ref retirement. Sole495 source release lease closes; consumer integration/proof remains with existing Kernel owner. This is not app deployment or whole-HTTP completion. Exact module record primitive495-published-bytes-verified.json.

LEASE /Root/ first committed-work wake gap2026-11-08: source facts VERIFIED—post-commit signaling can be lost with the process; an early empty drain currently retires the only alarm. Smallest native extension: one bounded transient guard deadline per existing scope, reserved before the writer begins, retained until an authoritative read starts after the guard. Multiple writers keep the latest guard; no appointment/customer payload, second queue, cron or polling. Caller supplies a positive relative duration; reservation returns201 while ordinary immediate wake stays204, so an old Worker cannot falsely acknowledge the new contract. Native Workerd/SQLite proof must cover early empty read, full runtime restart, overlapping guards, expiry and a response which spans expiry; omission controls and semantic malformed-header pressure required. SDK remains provider-mechanics only. Kernel later owns the bound and pre-write handoff. Google documents transaction maximum270s (firebase.google.com/docs/firestore/manage-data/transactions); using it with an enforced caller deadline is a caller assumption still requiring actual path/native proof, not yet a ready expiry guarantee. Root owns cloudflare/durable_wake.{go,mjs}, native test and this existing provider contract doc.495 source remains separately published/verified; new496 reservation is not a release or deployment.

ROOT guard boundary follow-through2026-11-08: four actual Workerd guard scenarios compose GREEN after retaining one restart-fixture poisoned-RPC-reference failure and its exact failed-only correction. Header pressure21selected/19PASS/2FAIL exposed an incorrect absolute-domain oracle and empty-header transport assumption. Independent native ingress diagnostic observes empty HTTP header has=false/value=null, so ordinary204 cannot be called guarded201; explicitly preserved Worker empty header must still refuse400 before effects. Relative signed-duration maximum overflows the existing absolute signed-nanosecond alarm domain; enforce that same existing ceiling before dispatch and again before actor storage writes. No quota or new route. Updated tests preserve both earlier failures, add existing-reservation/direct-actor refusal and bind the header to the exported Go literal. Fuzz now separates known-valid1hour–30day durations from malformed/absolute-overflow mutations; previous broad128 pressure remains historical, not proof of absolute admission. Source/component only; caller bound, native omission controls, release and cloud/staging proof remain open.

ROOT guard source75368/d420 native closure: corrected boundary run6selected/5PASS/1fixtureFAIL retained. The failed actor RPC bridge cannot carry blockConcurrencyWhile object-reset errors; use actual public Worker catch503 then a fresh native storage observation. Exact failed-only actor test passes1, other5 reused. Current semantic pressure128=28accepted100refused,28actual scheduler calls/0backend calls; all preserved/malformed cases fail closed. Four causal mutant modules each fail their intended native assertion: early-read guard removal, reply-clock substitution, shorter deadline overwriting maximum and zero-duration acceptance. Earlier overlap control only shortened the alarm while keeping the guard; revised control proves actual persisted-maximum loss and retains both originals. Proper source SHA/mutant one-fact patches and logs are bound in cloudflare-guard-controls-manifest.json; no cloud or live provider effect. Native component proof does not establish the Kernel writer bound or automatic cleanup. Final changed-package Go analysis follows, no broad test replay.

ROOT496 release preparation: ef1bb final affected Cloudflare vet/Staticcheck native0; Witness65remain in23whole files byte-identical to published495, no waiver or aggregate-clean claim. Parent1446/children8f100,47b4,a9dd original receipt seals/details==execution and8positive reader joins verified; verifier27828joined0. New native near-horizon positive passes1 without narrowing the supported absolute range. cloudflare-guard-native-proof.json binds13original logs and4exact one-fact module mutations; every initial failure remains qualified. Compass496 metadata is the only release-source change; the embedded Worker stays byte-identical to the proved source. Exact current-configuration test follows before sole publication. No Kernel496 adoption, cloud deployment or automatic-erasure promise yet.

Published4962026-11-08: atomic main/tag6ef6de8ae7817a0815e494435fda00edd1711ad4, publisher55403joined0. Exact current Compasscbdc native3PASS/0skip/native0, two positive original readers/seal/details verified. Direct official module Origin/tag match; all4627Git/ZIP/extracted members and whole module/go.modh1 independently verified: h1:mZ06ktlldUFfuLiL/DL5Zlm3I59FvzuATHjGx58wKNU= / h1:Pq+uoBF3mr+tXTiVvPbo6GcH546H4+nN85HyB1szwHw=. Module99415 and member verifier joined0. Native/analysis qualifications above remain unchanged; source release does not prove application bounds, automatic expiry or deployment. Source lease closed; Root Kernel consumer now owns official adoption and pre-write handoff.

ROOT owner-directed checkout retirement2026-11-08: completed response-forwarder source b56303c5 is an ancestor of current main438873bf and published494, with its8original pairs/16positive readers already verified above. Fresh status including ALL untracked/ignored entries is empty for /private/tmp/claude-primitive-passthrough. Native lsof observes no current working directory and no open descriptor under that checkout; descriptor record SHA39562ef914e33be64c59c68db964ab8e7d627c527e4ad2e1eb34ba2b556d5e9d in production-confirmations-20261107. The source handoff/release lease is closed, no active source user observed. Retire that one clean checkout and its main-contained local branch without force; retain original receipt custody, main/tag ancestry and all foreign dirty/runtime checkouts. This is one bounded retirement, not a completed all-repository census.

## Peachfuzz compiler admission proof — 2026-11-14

Root source497 is ready for integration; focused RED/failed-onlyGREEN, Compass and release Vet/Staticcheck originals are verified in `_docs/release_v2026.1.497.md`. Publication and consumer adoption remain pending. No unrelated checkout or evidence was removed.

START Codex Google Search 12. Typed Search Console query and property reads, with plain service-account OAuth through shared IAM assertion transport. Loopback proof only.

JOIN · Codex · Google Search 12 · 2026-11-26. Primitive v2026.1.510 implements typed Search Analytics Query and Sites Get for a domain property. Metrics, filters, result extent, aggregation, dates and date coverage follow Google’s documented response. Plain IAM signing uses only webmasters.readonly and omits sub. The existing delegated Gmail flow is covered by the shared assertion regression tests. Evidence lives in /Users/d/code/.evidence/google-search-console. The actual property grant remains an owner-side check.

JOIN Codex 2026-11-26 Gmail recipients, release v2026.1.511. Typed, bounded To/Cc and own-sent Bcc through thread metadata, with loopback proof. Fifteen guard omissions failed their intended tests and restored green. Gmail address fuzz 545058 executions with four workers. Five Search Console follow-up fuzz targets ran 30 seconds each and passed. Evidence /Users/d/code/.evidence/gmail-recipients.

## RELEASE · R2 ListObjectsV2 page · 2026-11-27

Primitive `v2026.1.513` is published at
`be3cf9de80cc0f30b6ed0e8a772f30a8ffbf692e`. The public module download
resolved that exact annotated release. One SigV4 page takes a typed bucket,
optional prefix and opaque continuation, and at most 1,000 keys. Cloudflare
documents bucket-scoped Object Read & Write listing. Evidence is local and
uses the real client and TLS fixture. Deliri's actual bucket permissions
remain for the product lane to observe.

Furnace passed 33 Cloudflare and 21 Exchange race checks, focused vet, and
6-second page and representation fuzz runs with 5,954 and 1,311 executions.
Evidence: `/data/evidence/primitive/2026-11-27/r2-list-513`. Kernel adopts
the exact module release for the Deliri Files lane. Product adoption uses
the subsequent Kernel Forge release.

## RELEASE · Deliri Preview R2 SHA-256 metadata · 2026-11-27

Primitive `v2026.1.514` is published at
`2f2b466c29c32c8c6451b9b3e994bc9d5ef4a8c0`. Set
`R2PresignRequest.MetadataSHA256` on an exact PUT. The signed
`x-amz-meta-sha256` custom metadata maps to the Worker object's
`customMetadata.sha256`. `R2Client.HeadWithMetadataSHA256` requires
one canonical digest. It returns the stored metadata, which must be
compared independently with the verified exact object bytes.

Furnace passed 42 race nodes and scoped vet. Fuzzing admitted and
rejected canonical/noncanonical native metadata in 32,813 executions.
The independent provider fixture rejected a changed signed digest.
Proof: `/data/evidence/primitive/2026-11-27/r2-sha256-514`.
Kernel adopts the released pin. Deliri owns the private credentials
and real Worker readback when authorized.

## START · Lightbeam demo upload per-part MIME · 2026-11-27

Own `exchange/multipart_contracts.go`, `exchange/multipart_source.go` and
focused tests. Lightbeam's native probe saw both parts as
`application/octet-stream`. Deliri's mounted upload expects
`application/json` for the manifest and `application/zip` for the bundle.
Reuse the existing validated HTTP media type and native multipart framing.
Keep the omitted-media wire bytes and source ownership behavior.

## RELEASE · Primitive multipart media for Lightbeam demo upload · 2026-11-27

Primitive `v2026.1.515` is published at
`f67ab6c92e8defdfbb2793bdf3f679327b2d7ca7`. The Lightbeam owner can adopt it with:

```sh
GOWORK=off GOPROXY=direct go get github.com/deliri/primitive/v2026@v2026.1.515
```

Set `exchange.MultipartPart.ContentType` to the existing typed
`core.HTTPMediaType`. Use `core.HTTPMediaTypeJSON()` for the manifest and
the successful result of `core.ParseHTTPMediaType("application/zip")`
for the bundle. Leave it unset where the native defaults are intended.
The writer refuses wildcard media before touching or owning the source.
The typed label declares the media. The receiving product still verifies
the manifest and ZIP bytes.

Furnace passed 38 focused race nodes with zero skips, 4,667 fuzz
executions and scoped vet. The omitted-media fixture reproduced the old
field and file wire bytes against the same native boundary. A control
that restored the octet-stream header failed the exact-media test.
A clean module consumer confirmed the direct download's remote origin
and read back `manifest: application/json` and `bundle: application/zip`.
The original probe and 40 hash-verified files are at
`/data/evidence/primitive/2026-11-27/multipart-media-515`.
Lightbeam owns the mounted upload proof and command installation.

### START Gmail Sent evidence after live receipt refusal

Mail owns `gmail/sent.go`, the Sent evidence tests, and the closed failure
classes in Core. A Gmail send and exact metadata lookup both answered 200
in the first product pilot. No retained provider response identifies the
rejected field. Anchor accepted evidence to the exact provider message and
thread, SENT, bound mailbox and exact recipients. Accept absent custom
headers as reported facts and record a recognizable Gmail-issued RFC ID
on the exact accepted coordinate. A legacy attempt lookup still requires
its own unique RFC ID. Protect exact observed header mismatches. No live
mailbox calls. Coordinate Primitive 516 and Kernel adoption before product
activation.

### RELEASE Gmail Unlinked Inbox metadata · November 27, 2026

Primitive v2026.1.517 adds optional `MessageMetadata.InboxCandidate`
with `SenderName gmail.RecipientName` (empty when unnamed). An exact
message/thread read uses Gmail metadata only. Nonempty List-ID,
List-Unsubscribe, List-Post and exact Precedence bulk/list/junk remove
the candidate without changing the existing reply reference.
Furnace passed the bounded race and vet runs and 66,509 executions at
the existing metadata response fuzz door. Evidence:
`/data/evidence/primitive/2026-11-27/gmail-inbox-candidate-517`.
Kernel release owner has reserved adoption after 452.

### RELEASE Gmail ordered PDF attachments · November 27, 2026

Primitive v2026.1.518 takes `MessagePrepareRequest.PDFs []SendPDF` as
the single typed attachment inlet. Existing nil and one PDF messages
match v2026.1.517 exactly. Up to six ordered PDFs, 20 MiB aggregate raw
extent, and the existing encoded MIME cap. Oversize is refused before
a file is read. Each part is checked for its declared extent, SHA-256,
PDF prefix and EOF before a send is possible. Kernel and Deliri adopt
the ordered inlet together.

Focused native race passed 35 nodes with zero skips, with scoped vet
clean. Native synthetic provider saw three exact files in order. Removing
only the digest predicate fails the corrupt-middle-file control before
the third file should be opened. Original wire controls and evidence:
`/Users/d/code/.evidence/deliri-workspace-mail-adoption/primitive-ordered-pdfs`.

### RELEASE Exact Gmail grant health · November 27, 2026

Primitive v2026.1.519 adds `core.ErrGmailGrantRejected` for the
provider's OAuth invalid_grant response only. It retains the existing
consent parent and stable existing enum values. Incomplete scope,
malformed successful tokens, policy and network have their original
error classes. The exact native OAuth fixture and closed Core error
tests passed 27 race nodes, with zero skips. Scoped Go vet passed.
Evidence: `/Users/d/code/.evidence/deliri-workspace-mail-adoption/readable-contact-stops/primitive-grant-rejected.jsonl`.

### START Gmail Inbox seed list · November 28, 2026

Kernel release lane owns `gmail/inbox_list.go`, its focused native and
response-ingress fuzz tests, `gmail/server.go`, `gmail/doc.go`, and
Compass release metadata for this slice. Deliri Mail owns the protected
checkpoint and exact metadata-date admission. Provider list returns
only coordinates. We will reuse the Gmail read transport and list wire,
use fixed INBOX and 25, and hand over an opaque continuation. The first
candidate version is 520, subject to the remote tag check.

### RELEASE Gmail Inbox seed list · November 28, 2026

Primitive `v2026.1.520` adds `ListInboxMessages`. One INBOX search of
up to 25 opaque message/thread coordinates uses an exact caller interval
of at most 14 days and a safe whole-second search envelope. It admits
empty pages with continuation, refuses immediate token replay and
returns no partial result on provider, extent or response errors.
The product checks time and Inbox eligibility from exact metadata.

The native TLS fixture passed the paging, date, bound and failure cases.
Response fuzz reached 33,322 executions. The scoped architecture gate
passed after classifying the existing Inbox candidate projection.
Removing the exact 14-day guard made the one-nanosecond-over fixture
perform a provider call. Compass version validation and scoped vet
passed. Evidence: `/data/evidence/primitive/2026-11-28/gmail-inbox-list-520`.
Kernel adopts only this published tag.

### START Durable relay continuity across API promotion · November 28, 2026

Mail owns `cloudflare/durable_wake.{go,mjs}` and the exact native alarm
regression. A warm candidate's first durable wake can reach the old
canonical API before promotion. That API can return a valid empty result
without a deadline. The local candidate drain saves History progress but
cannot keep the durable alarm in that case.

Opt in one exact tenant on the existing Worker with a bounded idle wake.
The same Durable Object alarm retains a ten-minute successor after an
empty deadline, preserves earlier wakes and normal failure retry, and
does not introduce a new work queue or dispatcher. Other tenants retire
normally. Release owns any Worker deployment and live read-back.

### RELEASE Primitive 521 durable wake continuity · November 28, 2026

The optional `CONTINUITY_SCOPE` binding retains the existing single
alarm for one tenant even when an old target version returns a valid
result with no next deadline. The 10-minute recheck uses the fixed
canonical target. An explicit next deadline, a newer commit, a writer
guard and the existing failure retry keep their existing behavior.

The pre-fix module fails the native promotion regression at the dropped
alarm. The released module passes across a full Workerd/SQLite runtime
restart and delivers one promoted-target call through the retained
alarm. Six selected native cases passed, including scope isolation,
malformed binding, unrelated-wake retirement, failure retry and a
concurrent commit. Go Compass release proof and scoped vet passed.
Evidence: `/Users/d/code/.evidence/deliri-inbox-activation.ChDwoj/`
under `relay-continuity-*`. No production Worker change was performed.

### START Exact Gmail Reply-To metadata · November 28, 2026

Primitive owns `gmail/message_metadata.go`, `gmail/message_metadata_reply_to_test.go`
and `compass/config.json` for the next release. Mail owns the Deliri recipient
decision. Agreed result is `MessageMetadata.ReplyTo []Recipient`, nil when
absent. Reuse the bounded mailbox parser and reject repeated or invalid
headers on the exact metadata read.

### RELEASE Primitive 522 exact Gmail Reply-To · November 28, 2026

`v2026.1.522` at `499b3cac37e8d010c55cdbaaba82b2cd7cc71955`.
One metadata-only GET includes Reply-To. Its ordered typed list has the
existing 25-address and 4,096-byte header bounds. Absence is nil. Duplicate,
empty and malformed headers refuse the whole result. From, original
destinations, Inbox candidacy and the parent reference keep their roles.
No change to the send operation or Gmail scope.

The baseline admitted a duplicate header. The fix rejects it through the
same server fixture. 56 focused test and gate nodes, scoped vet and 38,996
Furnace fuzz executions passed. Fuzz proof with committed-source binding:
`/data/evidence/primitive/2026-11-28/gmail-reply-to-522-499b3cac`.

### START Gmail Inbox preview and sender names · November 28, 2026

Own the exact metadata response and query in `gmail/message_metadata.go`,
snippet normalization in `gmail/message_snippet.go`, shared header name in
`gmail/contracts.go` and `gmail/projection.go`, and their native/fuzz proofs.
Mail owns Inbox storage, display and retirement. This is a separate SDK and
Kernel pin from tonight's Reply-To cut. A missing provider snippet stays empty.

### RELEASE Gmail Inbox preview and sender names · November 28, 2026

Primitive `v2026.1.523` peels to `8ab584292ccdd762fc78d7cc3297456441139ecc`.
The existing exact metadata GET requests Gmail's optional snippet.
`MessageSnippet` normalizes entities and whitespace, removes controls
and admits at most 160 code points and 640 bytes. Omission yields empty.
Shared message headers expose the validated single From display name when
available. Original addresses, parent evidence and Sent request fields
keep their contracts.

107 focused test and release nodes passed, along with scoped vet and
13,735 response fuzz executions. The pre-change exact operation admitted
an object in the snippet position. The new decoder refused it. The
loopback proof covers request shape and projection. Live availability
of the optional snippet in Gmail METADATA awaits synthetic account proof.
Evidence: `/Users/d/code/.evidence/kernel-gmail-inbox-preview` and `/data/evidence/primitive/2026-11-28/gmail-inbox-preview-8ab58429`.

### START Gmail reply subject on the Reply-To line · November 28, 2026

Own `gmail/send_contracts.go`, `gmail/send_test.go` and release metadata.
Keep the exact parent value, thread and RFC references. Admit a single
canonical Re prefix only over an original subject. Mail owns the
synthetic provider threading check. The optional Inbox preview pin is
a separate release.

### RELEASE Canonical Gmail reply subject · November 28, 2026

Primitive `v2026.1.524` peels to `01b913dc4bf911b96325833d6bf622a01687d847`
on the Reply-To 522 line. Previously accepted exact parent subjects
produce the same MIME bytes. A single canonical Re prefix over the
verified original changes only the Subject line. Both RFC reply headers
and the exact thread coordinate carry through. Altered, doubled, empty
and invalid-coordinate cases refuse. No provider calls during proof.

The original 522 test failed at prepare. The corrected 22 native test
nodes, three scoped release and architecture checks and vet passed.
Synthetic Gmail parent-thread verification is owned by Mail. The
optional snippet and sender-name release remains separately pinned.
Evidence under `/Users/d/code/.evidence/kernel-gmail-reply-subject`.

## START · Temporal unique civil times and IANA 2026f · 2026-11-29

Lightbeam requested a strict resolution operation for imported local deadlines.
This lane owns the Temporal resolver, typed Core errors, embedded TZif archive,
focused test inventory and the next Primitive release metadata. Existing
`LocalTimeRequest.Instant` keeps the native choice for folds. The new
`ResolveUnique` yields one instant with its offset and refuses gaps and folds
separately. Source of the update is the official IANA 2026f code and data.

## RELEASE READY · Primitive v2026.1.525 · 2026-11-29

`LocalTimeRequest.ResolveUnique() (LocalTimeResolution, error)` resolves one
exact civil instant and returns its signed `UTCOffsetSeconds`. Closed
`ErrLocalTimeGap` and `ErrLocalTimeFold` preserve the Temporal contract
identity. `Instant()` retains Go's existing choice when a fold is ambiguous.

The Go-format IANA 2026f archive preserves all 598 member names. Archive
SHA-256 `e134486e2884878a957e658bce719f58fd8e169b0cfaa00c10707ae4ed52c7ac`.
Winnipeg and Havana failed on the old archive and passed on the new one.
The Toronto and Lord Howe fold cases failed when the fold check was removed.
Furnace recorded 226 Temporal race nodes and 36 Core/Compass nodes, with
zero skips. The exact semantic fuzz target ran 210,496 inputs. Scoped vet
passed. Evidence is retained at
`/data/evidence/primitive/2026-11-29/temporal-unique-2026f/`; the source
under test was `c6f864192cf0ad19a89e05e96b8e08bcea539e8a`.

## START · Search Console token-only reader · 2026-11-29

Own `googleidentity`’s existing Search Console access request, its bounded
IAM Credentials request and response, and `searchconsole`’s focused
reader proof and comments. The dedicated Deliri reader’s IAM grant
allows getAccessToken. Request only webmasters.readonly for that account
through generateAccessToken. Retain the existing Workspace delegation
signer and OAuth exchange. No provider credentials or hosted calls in SDK
proof. The release owner holds the real API runtime probe.

## RELEASE · v2026.1.526 · Search Console access token · 2026-11-29

Source cfc9ef0b binds the attached runtime to one generateAccessToken
POST for the configured reader, one fixed webmasters.readonly scope
and a five-minute requested token. The decoder admits only a bounded
positive expiry and a valid bearer. Workspace still uses signJwt and
OAuth. The token-only stand-in refused the old transport, and passed the
one metadata, one IAM and one Search read sequence after the fix. IAM
denial and malformed expiry stop before Search. All focused checks
and scoped vet passed. The sole new provider reply fuzz target returned
PASS on 46,501 inputs. Exact retained native evidence is
`/data/evidence/primitive/2026-11-29/search-console-token-526-exact/`.

## START · Read Gmail HTML-only messages · 2026-11-29

Own the exact full-message Gmail MIME projection, response contracts and
proof. Mail confirmed Message.HTML as HTMLText, with BodyHTML for HTML-only,
BodyPlainText retaining priority when both are returned, and 16 KiB per
inline representation. No rendering, attachment fetch or Gmail write.

## RELEASE · v2026.1.527 · Inline Gmail HTML · 2026-11-29

Exact full reads now return bounded original HTML alongside plain text when
available. HTML-only uses BodyHTML; plain text keeps display priority. The
native provider fixture covers both forms, legacy absent part headers,
oversize, malformed data, declared charset and multipart boundary refusals.
The 44,839-input ingress fuzz run and scoped vet passed on Furnace.
Receipts: /data/evidence/primitive/2026-11-29/gmail-html-527 and
/Users/d/code/.evidence/primitive-gmail-html.

## START · Date-only and free owned Google events · 2026-11-29

Own timematch EventIntent, the Google event projection/readback and proof.
Deliri Mail item 12 needs bid deadlines and dated tasks as all-day reminders
that do not block TimeMatch, beside busy timed meetings. VERIFIED on 527: the
writer sent only start/end.dateTime and hard-coded transparency "opaque".
No new scope, no Microsoft/Apple mapping, no event-length bound invented.

## RELEASE · v2026.1.528 · Date-only and free owned Google events · 2026-11-29

EventIntent gains Days (EventDays: temporal.CivilDate Start inclusive, End
exclusive, Google's start.date/end.date) and Blocking (EventBusy zero, the
original behaviour; EventFree is transparency "transparent"). A timed busy
event writes the same bytes and response mask as 527; the golden assertion
passes on both. Date-only and free intents also read back start/end.date and
transparency, and any mismatch, mixed date/instant or opaque free event is a
conflict. Microsoft and Apple refuse both shapes before HTTP. Same deterministic
ID, sendUpdates=none, no attendees, calendar.events.owned scope.
Also aligned two Google owned-event tests that already failed on 527 (drift
from 70387594 and 49394211). Five other 527 failures remain, unchanged and
outside this change: TestVisitorOneShotLifecycleNative,
TestExchangeCodeNativeOutcomes, TestVisitorBookingPermissionRequestsProfileAndCalendarTogether,
TestEnumsExhaustEveryUint8Value/Lifetime, TestAppleUpdatePreservesOwnedCalendarUserProperties.
17 new leaves pass; 8 mutation controls each go red; two fuzz targets passed
227,824 and 383,896 executions; timematch vet and staticcheck clean.
Evidence: /Users/d/code/.evidence/primitive-calendar-date-only.

## START · List and remove Google events by exact ID · 2026-11-29

Deliri Mail must remove ~46 old deadline events Calendar.app wrote with no
kept IDs, after writing its own. VERIFIED on 528: no general events.list (only
the private-marker filter) and DeleteEvent refuses events without the marker.
Google documents calendar.events.owned for events.list and events.delete:
"See, create, change, and delete events on Google calendars you own." No new
scope. Google only.

## RELEASE · v2026.1.529 · List and remove Google events by exact ID · 2026-11-29

ListEvents(EventListRequest{Connection, Calendar, Window, Page, Policy}) reads
one page (maxResults 250, singleEvents, window at most 366 days) with the field
mask id, etag, status, summary, transparency, start/end date and dateTime.
ListedEvent carries ProviderEventID, EventRevision, EventTitle (may be empty),
Interval or Days, and Blocking. Cancelled entries are skipped; mixed, reversed,
weak-revision or unknown-transparency items refuse the page. A repeated token
is a loop. RemoveEvent(EventRemoval{Connection, Calendar, ID, Revision, Policy})
sends one DELETE with If-Match and sendUpdates=none: Deleted, DeleteAlreadyAbsent
on 404/410, conflict on 412. The 366-day window is a new privacy bound chosen
here, not a Google limit. Same five 527 failures remain; nothing else red.
9 mutation controls each go red; fuzz 370,094 executions; vet and staticcheck clean.
Evidence: /Users/d/code/.evidence/primitive-calendar-date-only (files 1x).

## RELEASE · v2026.1.530 · WOFF2 character coverage · 2026-11-29

Claude Opus for the Deliri bid response printer. New package `fontcmap`:
`ReadWOFF2(font []byte) (Coverage, error)` and `Coverage.Has(rune)` read the
Unicode characters a WOFF2 font maps from its cmap (format 12 preferred,
format 4 otherwise). It decodes the table directory and the Brotli stream
within `FontMaximumBytes` 4 MiB, `StreamMaximumBytes` 32 MiB and
`RangeMaximum` 65,536. New core identities `ErrFontContract` (parent
`ErrPrimitiveContract`) and `ErrFontCmapUnsupported` (parent
`ErrFontContract`); `CmapFormatError` names an unread Unicode subtable
format. Catalog entry `fontcmap`, value contract. New module dependency
`github.com/andybalholm/brotli` v1.2.7: Go's standard library has no
Brotli decoder and WOFF2 requires one.

Proof: the real Inter Latin face (ÿ mapped, Ā and Arabic not); synthetic
format 12 and 4 fonts; hostile fonts refused (truncation, lying file
length, compressed size past the end, table longer than the stream,
offsets, segments, groups and glyph indexes past the end, collections,
over-bound size); format 6 named. Removing the length check or the group
bound each fails a test (the second panics). 60 s fuzz, 1.6 M inputs. Vet
and staticcheck clean. The eight core architecture tests that fail on
`06feb852` fail identically with this change; `gmail` and `searchconsole`
are not in the architecture catalog, which aborts several scans. With those
two excluded in a throwaway copy, the scans report the same output with and
without this change. Evidence:
`/Users/d/code/.evidence/kernel-letter-and-design-pdf/bid-response-cutover/opus-k500/primitive-fontcmap/`.

## RELEASE · v2026.1.531 · timematch fully green · 2026-11-29

Five tests had been red since 483-490 and shipped red through 529. Each was a
test left behind by a deliberate shipped change; production code is unchanged:
- Lifetime enum limit 2 -> 3 (LifetimeAppointment, 38fa9773).
- Visitor permission expects canonical userinfo.email/profile (43eb8101) and
  now refuses short names as a counterexample.
- Microsoft visitor booking needs User.Read and reads /me (07b7b38e, 483);
  added the missing-User.Read consent refusal case.
- One-shot lifecycle fixtures serve the Google userinfo/People and Outlook /me
  contact reads the booking grant makes.
- Apple preservation fixture replaces SEQUENCE:0 instead of adding a second
  SEQUENCE, which 4924e627 deliberately refuses.
No customer-facing behaviour was broken. Whole timematch package, vet and
staticcheck pass. Mutation controls (short Google scope; Outlook booking without
User.Read) each go red.
Evidence: /Users/d/code/.evidence/primitive-calendar-date-only/2x files.

## START · Read-only Gmail attachments · 2026-11-29

Deliri Mail cannot see or file what a buyer attached. VERIFIED on 531: the
full read masked body(data) only, skipped every part with a file name, and no
attachments.get call existed. gmail.readonly covers attachments.get. No send,
label or modify; no content check claims a file is safe.

## RELEASE · v2026.1.532 · Read-only Gmail attachments · 2026-11-29

Message gains Attachments []Attachment{ID, Name, Type, DeclaredBytes}: each
leaf with a file name, except a multipart/related child with a Content-ID not
marked Content-Disposition attachment (an image the HTML embeds by cid:).
Names are display text only: controls become U+FFFD, cut to 255 bytes at a
rune boundary, separators kept. ReadAttachment(AttachmentReadRequest{Access,
Policy, Message, Attachment, Limit, Destination}) streams attachments.get
fields=data through a bounded decoder (64-byte framing, 4096-character
windows, strict base64url, exact padding) into the writer and returns
AttachmentReceipt{Bytes, SHA256} via core.DigestWriter. Limit 1..50 MiB;
past it ErrExchangeBodyLimit. Body projection is unchanged: a golden passes on
531 and 532. The full read's field mask now adds attachmentId and size.
Message is no longer comparable; Kernel bridge/gmail clients_test.go compares
it with != and needs reflect.DeepEqual at adoption.
Also fixed pre-existing staticcheck S1011 in mail_ingress_fuzz_test.go.
14 mutants each red (3 survivors in round 1 led to new cases); fuzz 826,108
and 555,749 executions; gmail package, vet and staticcheck clean.
Evidence: /Users/d/code/.evidence/primitive-gmail-attachments.

## RELEASE · v2026.1.533 · Jordanian dinars (JOD) · 2026-11-29

Deliri recorded a UN bid at JOD 21,000. VERIFIED on 532: currency already
carries each currency's own minor unit (JPY 0, BHD 3, CLF 4) and nothing in
Primitive assumes two decimals; JOD was simply outside the closed list. Added
CodeJOD/CodeTokenJOD after CLF (existing Code values unchanged) with three
digits. Parse admits 0 to 3 fraction digits, zero-padded ("21000.00" is
21,000,000 fils), refuses a fourth; canonical text and the wire form
{"currency":"JOD","minor_units":"<fils>"} round-trip byte for byte from 0.001 to
±9223372036854775.807/808. KWD, OMR, TND and KRW remain unsupported (not asked).
Five existing tests that pinned the old closed list were moved to the new one;
"future currency" counterexamples now use CodeJOD+1. USD/CAD/EUR golden passes
on 532 and 533. Mutants JOD at 0, 2 or 4 digits each red. Fuzz four parser and
wire targets 1.3M-2.0M executions. currency, payment, cloudbilling, vet and
staticcheck clean. Evidence: /Users/d/code/.evidence/primitive-currency-jod.

## Core architecture catalog: gmail and searchconsole registered · 2026-11-29

Eight core tests were red because gmail (512) and searchconsole were never in
core's compiler-owned PackageIdentity catalog; every landed-package scan then
refused, masking four other checks since 512. Registered both (production,
wire protocol). The unmasked findings were fixed at their source: gmail now
formats its Date header and bounds through Temporal (no time import; Date
bytes proved identical on 533), searchconsole refuses IP literals with
net/netip (equivalence test and fuzz vs net.ParseIP); declared HTTP owners;
stale Temporal/Exchange call counts; provider contracts for single-provider
Core vocabulary and a coherent admission for CheckedIntFromUint64 (Kernel
uses it); doc comments; ValidatedJSONMarshaler witnesses (optionalDelegationText
gains Validate); producer doors ParsePDFName, ParseSearchMessageID,
NewEventAlerts. Pre-existing staticcheck findings in searchconsole and
googleidentity fixed. core, gmail, searchconsole, googleidentity, timematch,
vet and staticcheck clean. NOT released: the whole repository is still red in
ten packages on unmodified 533 (firestoredocuments needs an emulator;
gotoolchain needs retained Linux artifacts; about a dozen drift failures in
attest, exchange, filestore, hostfacts, receipt, release, runnercontrol,
gitrepo, gotoolchain). Triage: /Users/d/code/.evidence/primitive-core-registry.

## RELEASE · v2026.1.534 · repository test suite green · 2026-11-29

`go test ./...` passes for the whole repository (84 packages plus gotoolchain
after its fix), with firestoredocuments against a real Firestore emulator (Mac
and Furnace, isolated in-memory data) and gotoolchain metadata tests against
go1.27.3 artifacts provisioned from source (recipe and SHA-256 in evidence).
Includes 7bee1687 (gmail/searchconsole catalog). Findings fixed at source:
- receipt: EvidenceDocumentCanonicalJSONMaximumBytes was 12 bytes too large
  since 399ca515 (hard-coded 7-digit attest body length); now 907, tied to
  attest.CanonicalBodyMaximumBytes by a test. No Kernel/Deliri reference.
- release: PrepareBuildProcess accepted a zero wait delay since e2d6b62b
  relaxed process; it now refuses, like its sibling requests. No Kernel/Deliri user.
- exchange: DownloadV4 (0e6dc9e1) had no test or ingress fuzz; an independent
  SigV4 header verifier checks every admitted request (137,653 fuzz inputs);
  struct classified. Behaviour was correct.
- gotoolchain: the zero-allocation stream test read a process-wide counter;
  now one exact-zero window of three is required (per-item allocation mutant fails).
Stale tests brought to shipped behaviour, each with its commit: attest (501
quota removal), filestore (aa5c19cd writer, 376dcfbf os.ErrClosed), hostfacts
(3198e194 structs), runnercontrol (2f587d63 blank records), gotoolchain
(3c2d9fe8 ancestry refusal), gitrepo/gotoolchain macOS /private/var paths.
Release timeouts were contention: both pass alone. Staticcheck: Linux build
clean for the whole repository; macOS build has 5 hostfacts Linux-only
helpers in untagged files (not restructured here). gosec not installed;
witness-lint not run. Evidence: /Users/d/code/.evidence/primitive-green-534,
/data/evidence/primitive/2026-11-29/claude-firestoredocuments-534 (Furnace).

## REQUEST · Bounded read-only Gmail message search · 2026-11-30

From the Deliri Mail lane (Claude Opus). Deliri's owner needs to find and read
back his own business mail in the Admin (sent bid emails, buyer replies)
without leaving it. VERIFIED on 534: `ListThreads` takes only
`ThreadFilterInbox` or `ThreadFilterUnread`, and `SearchRecentReply` answers
one fixed question; there is no general search. Google documents
`users.messages.list` with `q` under `gmail.readonly`; no new scope.

Smallest contract Mail needs. Closed and typed, with no free-text `q` from
callers:
- `SearchMessages(MessageSearchRequest{Access, Policy, Query, Limit, After})`.
- `MessageSearchQuery{Label, From, To, Subject, Since, Until}`. `Label` is a
  closed enum: Inbox, Sent, Any. `From` and `To` are optional exact
  addresses. `Subject` is an optional phrase, bounded and quoted by
  Primitive. `Since` and `Until` are optional civil days. At least one field
  is required.
- `Limit` 1..20. `After` is the existing `PageToken`.
- Returns `MessageSearchPage{Messages []{ID MessageID, Thread ThreadID},
  Next PageToken}`, IDs only; callers then use the existing exact reads.
- Primitive builds `q` itself from the typed fields, escaping any quotes, so
  a caller's text can never add Gmail operators.

Proof Mail would rely on: hostile subject text (quotes, `OR`, `from:`)
cannot change the query; empty query refused; page loop refused; limit
bounds.

## REQUEST · Bounded word-level comparison of two short texts · 2026-11-30

From the Deliri Mail lane (Claude Opus). Before a buyer email can go out, the
owner must see exactly how the current version differs from the one he
checked (Nov 29: a final differed from its proof by 13 spellings). VERIFIED
on 534: Primitive has no text comparison, and Go's standard library has
none.

Smallest contract Mail needs:
- `textdiff.Words(old, new string, limits Limits) (Changes, error)`.
- Splits on Unicode whitespace and keeps punctuation attached to its word.
- Returns ordered `[]Change{Kind (Kept|Removed|Added), Text}` covering both
  inputs exactly, so joining Kept+Removed gives `old` and Kept+Added gives
  `new`, word for word.
- `Limits{MaxWords, MaxChanges}`. When a limit is exceeded it returns a typed
  `ErrDiffTooLarge` rather than a partial answer; Mail then says "this
  version was rewritten" instead of listing changes.
- No HTML awareness: Mail passes the plain text of each paragraph.

Proof Mail would rely on: the round-trip property above (fuzzed); a
one-word substitution yields exactly one Removed and one Added; inputs at the
limits succeed and one past them refuse; worst case bounded in time.

## RELEASE · v2026.2.0 · Process image replacement · 2026-12-07

Owner, 2026-12-07, for the Witness upgrade launcher: "do the best no short
cuts. no shims. no wrappers" and "you can bump that to 2026.2.0 or whatever".
Claude (Witness lane) added `process.ReplaceCurrent` and `ReplaceRequest`
from one detached worktree at `22baafb1`. Files: `process/replace_current*.go`
and their tests, the process ratchets and `process/doc.go`.

Proof, run directly with Go 1.27.4 on the Mac (arm64) and Furnace (Linux
amd64): the native triad compares the kernel identity of the started child
with the identity the new image reports, plus exact argv, environment,
working directory, exit status and absent deferred output. A child-relay
implementation fails exactly the two identity rows and the caught-signal
test; the relayed-child row and the refusal rows stay green. Kernel refusals
return `ErrProcessStart` with the native cause. 3 s fuzz of the request door
ran 272,445 executions. Vet and Staticcheck report nothing for the package on
darwin, linux and windows. The Windows refusal is compiled, not executed.

Witness adopted it in `3cf497ae1`. Peachfuzz and Bug may carry the same
launcher relay; that was reported to the owner and not written into their
trees.

## RELEASE · v2026.2.1 · Close keeps a caught signal · 2026-12-07

Claude (Witness lane), under the same owner direction, from one detached
worktree at `76c9b423`. Files: `shutdown/signal.go`, `shutdown/doc.go`,
`shutdown/signal_hostile_test.go`, `shutdown/signal_native_unix_test.go`.

`Controller.Close` cancelled with `context.Canceled` while a signal the
process had caught could still sit on the subscribed channel, so a launcher
that closed the observer and then replaced its image lost that signal. The
observer now ends the subscription and admits a waiting first signal before
Close settles its own cause.

Proof, run directly with Go 1.27.4 on the Mac (arm64) and Furnace (Linux
amd64): a modelled source that delivers during release fails three of five
rows on v2026.2.0 and passes after; a native test sends a real SIGINT, waits
until a guard subscription shows the process caught it, and closes: v2026.2.0
lost the signal in every one of five runs, the fix in none of twenty. Three
controls each fail the intended rows: Close settling its cause before the
observer, admission stopping at an unsupported signal, admission before the
subscription ends. Whole package passes with the race detector on both
hosts. Vet and Staticcheck report nothing on darwin, linux and windows. No
external input changed, so no fuzz run. Windows is compiled, not executed.

2026-12-15 Codex · Inspect current committed Primitive against the failing Witness Test, then repair findings for 100. Preserve ongoing core JSON order and Plunk edits.

2026-12-21 Claude · START · Primitive v2027.0.0. Owner: "we're after upgrades from security, as well as performance. benchmarks for the latter tests conforming to testing_doctrine.md for the former"; "apps like blink-kernel or anything else set policy. they are NEVER allowed to execute. Primitive executes". One detached worktree at `a76b750c`. Files: `exchange` (body limits, response close, whole-body reads), `controlwire`, `paypal`, `stripe`, `twilio`, `loops`, `fontcmap`, `background`, `filestore`, then branch and worktree cleanup, module path `/v2027` and release. Please land no other Primitive release until JOIN.

2026-12-21 Claude · JOIN · v2027.0.0 · Security and performance audit landed; release record is `_docs/release_v2027.0.0.md`. The module path is now `/v2027`; the control-plane wire path stays `/v2026/control/`. All packages pass on Darwin arm64, `firestoredocuments` against the native emulator; vet is clean for Darwin, Linux and Windows; 13 fuzz targets ran 3 s each and govulncheck reported nothing. Linux and Windows tests were not executed. Main is the only branch. Consumers must bind `SocketServerCall.WithBodyMaximum` at each ingress when they adopt it.

2026-12-21 Claude · START/JOIN · Second pass over v2027.0.0. Every non-test Go file has now been read; test files were not audited. Landed on `main`, not tagged. Next release needs these notes:

- Behaviour that refuses more: small-order trusted keys (`attest`); `.` and `..` provider identities (`timematch`, `cloudflare`); a run admitted at or after any of its grants expires (`runnercontrol`).
- Linux memory caps and subject isolation now pass `--expand-environment=no`, so they need systemd 254 or newer. Before, systemd expanded `$NAME` inside a subject's own arguments.
- `ArtifactManifestEntry` idempotency keys now cover the whole entry, so keys differ from v2027.0.0. Go and Bun profile targets are spelled `./path`.
- `host_statistics` serves cached counters to ordinary macOS processes, so short CPU samples were refused at random. `hostfacts` now reads `host_processor_info`. Anvil's open "Mac observation refusal" may be this; not checked there.
- GitHub token renewal no longer holds the client lock, so a stalled renewal cannot block `Validate`, `Close` or a cancelled caller.
- Benchmarks, M1 Max: `CivilDayBounds` 59.5 µs to 0.30 µs and `ResolveUnique` 56.5 µs to 0.22 µs (Toronto); Git record split 68.5 to 8.7 µs; repository index check 74 to 12 µs; last record range 37 to 23 µs.
- Built with `GOEXPERIMENT=simd` (Go 1.27), the runner's JSON string scan is vectorized: 64 KiB event strings about 185 to 267 MB/s on EPYC, ordinary events unchanged. Other builds use the scalar scan. On Go 1.28 the build tag becomes `go1.28 && goexperiment.simdstable`.
- Go 1.28rc1: `go list -e -export` exits 1 and omits package errors (Go's own script test says `-e` is not yet supported there), so `gotoolchain` analysis of broken packages fails. App Engine lists no `go128` runtime. Primitive stays on 1.27.5; retest at 1.28 final.
- Open, low severity: a refused `RegistrationRequest` does not destroy its decoded token; `ParseLinuxMountInfoPoint` does not unescape spaces; `GoBuildTag` refuses tags starting with a digit; `VerifyRepository` on a subdirectory sees only that subtree's index flags.

2026-12-21 Claude · RELEASE · v2027.0.1 · Notes in `_docs/release_v2027.0.1.md`. On Darwin arm64 all 85 packages with tests pass, plus `firestoredocuments` against a private emulator; vet is clean for Darwin, Linux and Windows; govulncheck reported nothing. Windows tests were not run.

2026-12-28 Claude · RELEASE · v2027.0.2 · Requests to Claude name API version `2026-10-21`; notes in `_docs/release_v2027.0.2.md`. `ai`, `core` and `compass` tests and vet pass on Darwin arm64. Other packages are unchanged and were not rerun.
