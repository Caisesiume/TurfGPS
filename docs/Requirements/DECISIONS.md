# Decision log

Every ambiguity `@requirements-engineer` resolved on its own authority rather than asking the Owner, one entry each. The authority is granted by `docs/adr/ADR-0001-artifact-driven-agent-org.md § D6`: ordinary ambiguity is settled under the seven-rung precedence ladder and recorded here, and only a genuinely escalation-qualifying question goes to the Owner. **This file is how that delegation stays visible** — the Owner reads it through `@state-reporter`'s digest, which reports every new entry, non-blocking, as a standing invitation to overturn any of it. A decision made autonomously and never written down is indistinguishable, from the Owner's side, from a decision nobody made.

Records: `INDEX.md`. Category register and ID allocation ledger: `README.md`. Story links: `TRACEABILITY.md`. Record format: `requirements-authoring`.

## Entry format

One entry per resolved question, under a `## RD-NNN — <the question, in a line>` heading, with a field block laid out as `requirements-authoring § The canonical record` prescribes — values aligned one space past the longest field name below, continuation lines under them, citations kept whole and never split across a line break.

```
Date:           YYYY-MM-DD
Question:       the question as it was actually asked, not as it reads once
                answered
Interpretation: the reading chosen, stated so a later agent can apply it
                without reconstructing the argument
Rung:           N — the ladder rung it rested on, named
Affects:        the records and documents the interpretation binds
```

**One variant, for an entry recording a ruling made elsewhere.** Where the Owner has answered a question escalated under the five conditions, the entry carries `Decided-by:` above `Question:` — naming who ruled and through which pass it was relayed — and `Rung:` then reads `n/a` together with how far the ladder was actually run before the escalation and where it stopped short. The variant exists rather than an omission because an absent `Rung` has to keep meaning exactly one thing: *the entry withheld the thing it exists to prove*. An entry that never rested on a rung says so, says whose decision it was instead, and still shows its ladder work — which is what keeps a reader able to check that the escalation was owed. `RD-027` is the first, and it is the only kind of entry `@requirements-engineer` writes without having decided.

**`Rung` is the load-bearing field.** It is what lets a later reader check whether the ladder was followed or whether something merely landed somewhere reasonable, and an entry without it records that a decision happened while withholding the only thing the record exists to prove. The seven rungs, in precedence: explicit specification · architecture constraints · design intent · existing requirements · existing system behavior · established repository conventions · most conservative reasonable interpretation.

**`RD-NNN` IDs are immutable and never reused**, on the same rule as `FR-*` and `NFR-*`. Entries are not rewritten to read better after the fact: a decision that no longer holds is superseded by a **new** entry saying so, never by editing the old one, because a log that can be quietly revised is not evidence of anything. `@requirements-librarian` owns this file's structure, as it owns the rest of the corpus's shape; `@requirements-engineer` writes the entries, and neither judges whether a decision was right — that is the Owner's.

**That rule's boundary runs between what an entry *asserts* and the provenance of what it records, and it is stated here because an edit has now crossed it.** What an entry asserts — its `Interpretation`, its `Rung`, the question it answers, the records it binds — is **superseded by a new entry and never repaired in place**, which is the paragraph above and admits no exception. **An additive provenance citation that the recorded ruling itself directs is permitted in place**, because it changes nothing the entry asserts and supplies only the reference the ruling asked the entry to carry. A log that could not obey such a direction without superseding the entry would answer a ruling *about* provenance by making that entry's provenance harder to read, and the superseding entry would record no decision — which is the one thing an entry in this file exists to do.

**The permission is narrow by construction: additive only, provenance only, and only where the cited ruling directs the citation.** Each of the three is load-bearing. *Additive* excludes rewording what is already there. *Provenance only* excludes every field a reader weighs the decision by. *Directed by the ruling* is what keeps the entry's author out of it — the entry gains a citation because the ruling it records asked for one, never because its author later thought better of the entry. **An edit that both adds provenance and alters an assertion is an alteration**, and it is superseded like any other. Where the direction is arguable rather than in the ruling's own text, the entry is superseded instead: the narrow reading costs one extra entry and the wide one costs this log its evidential value.

**`RD-027` is the first exercise, and on the day this was written the only one.** Its `Decided-by:` gained `#issuecomment-5457129534` because that comment directs, in its own text, that the entry be recorded citing it — so the entry as first written did not yet obey the ruling it records. Nothing it asserts was touched. `README.md § ID allocation ledger` carries the record of that edit, and this paragraph names it so a reader of this file alone meets it rather than only a reader of `git`. Ruled on PR #135 cycle 4, on `DOC-18`: that lane found this section's literal text permitting what glosses of it elsewhere in this corpus, and the opening of issue #126, forbade flatly, and declined to revert an edit it judged substantively right. **A rule whose two readings disagree is the defect**, whichever reading a given pass happens to take.

## Entries

## RD-001 — Does FR-092 widen by enumerating manufactures, or by obliging establishment?

```
Date:           2026-08-14
Question:       FR-092 refuses only the position on a drivable way nearest the
                zone's coordinate, and was held pending a definition of what
                establishes that a vehicle can be stopped at a position. With
                that definition landed, does the record widen by enumerating
                the manufactures it refuses, or by obliging establishment
                positively?
Interpretation: Positively. The record obliges a stopping position established
                as `SPECIFICATION.md § What establishes a stopping position`
                defines it, and the nearest-drivable-point case becomes one
                instance of non-establishment rather than the rule. An
                enumeration of forbidden manufactures always has one more
                manufacture in it — the form FR-083 was re-keyed away from on
                the safety board's second finding, and the same reasoning
                governs here.
Rung:           1 — explicit specification. The cited section supplies the
                positive predicate: a position is established only where the
                map data carries a feature that is itself a place to stop, and
                no lookup, no default and no road attribute short of the
                feature establishes one.
Affects:        FR-092. By reference FR-068, FR-070, FR-071, FR-072, FR-076,
                FR-085, FR-086, FR-089 and FR-093, each of which names the
                object this record obliges be identified.
```

## RD-002 — Where does a candidate with no established stopping position go?

```
Date:           2026-08-14
Question:       FR-092's third criterion and both of FR-082's read "uncertain
                or excluded".
                `SPECIFICATION.md § Requirements the data cannot verify` left
                that choice open. Does the new section decide it, and does the
                decision reach FR-082, whose antecedent is low access
                confidence generally rather than establishment?
Interpretation: Both narrow to uncertain. Exclusion is left to the records
                carrying the enforceable exclusions — FR-075, FR-076 and
                FR-089 — and neither of these two may reach it. The decision
                does reach FR-082: the new section opens by naming the rule it
                decides, and that rule is the one FR-082's own Rationale
                already cites from the data's side. FR-076 is untouched, its
                exclusion being an enforceable one and the third arm of the
                section's own three-way resolution.
Rung:           1 — explicit specification. The section states that a position
                which is not established is uncertain and that uncertain is
                not excluded, and names the inverted reading as the failure
                that would discard exactly the candidates the reserve pool
                exists to carry.
Affects:        FR-082, FR-092.
```

## RD-003 — What predicate qualifies the stopping position in FR-085 and FR-068?

```
Date:           2026-08-14
Question:       FR-085 obliges a connection from "a legal stopping position";
                FR-068 keys the validation regime to "a valid stopping
                position". Neither qualifier is defined anywhere in the
                corpus, and read as "not marked restricted", legal is unknown
                upgraded to permitted by defaulting.
Interpretation: Both read "established", on the settled predicate. Legal is
                dropped rather than defined: the cited section states outright
                that establishment does not establish that stopping is lawful
                at the moment of arrival, so a record testing lawfulness would
                oblige a finding the data cannot support. Valid is dropped as
                the same predicate under a third spelling. The obligation
                moves in neither record — what changes is that its antecedent
                becomes decidable.
Rung:           1 — explicit specification. The section names "legal stopping
                location" among the five spellings of the one object, governs
                it under every one of them, and separates establishment from
                lawfulness in terms.
Affects:        FR-068, FR-085.
```

## RD-004 — When must a stopping position be identified?

```
Date:           2026-08-14
Question:       FR-092's first criterion obliges a stopping position when
                access classification completes, while FR-070, FR-071 and
                FR-072 test at that position during classification. An
                implementation could therefore evaluate the level check
                against a nearest-way proxy and identify the real position
                afterwards, satisfying every criterion as written and
                reopening the bridge-and-approach hole.
Interpretation: Identification is obliged before any check about the stop is
                evaluated. This is the repair the batch-5 ledger names and
                defers for want of the predicate. The term register's entry
                for `stopping position` already denotes it as the point at
                which every check about the stop is evaluated, so the
                criterion catches up to the register rather than extending it,
                and FR-070's Rationale already names the proxy failure.
Rung:           1 — explicit specification, the settled predicate making the
                obligation writable; rungs 4 and 6 corroborate through the
                term register and FR-070's stated argument, and neither was
                sufficient alone.
Affects:        FR-092. FR-070, FR-071 and FR-072 inherit the ordering through
                Depends-on and are not themselves amended for it.
```

## RD-005 — Is the restricted-feature obligation authored here, or deferred?

```
Date:           2026-08-14
Question:       The new section makes a restriction recorded against a
                stopping feature decisive against establishment and sends the
                position to uncertain, and states that no existing exclusion
                covers it. No record carries this. Author it into batch 5, or
                defer it with a home named?
Interpretation: Deferred, its home being the batch scoped to
                `SPECIFICATION.md § Enforceable exclusions`, alongside the
                four exclusion rules already recorded as owed there. The
                section distinguishes its own restricted-stop paragraph from
                that section's private-and-access-restricted member by
                antecedent, so the two are decided together or not at all.
                Coverage meanwhile is by reference and not by silence: FR-092
                obliges a position established as the cited section defines
                it, and that section refuses a restricted feature, so no path
                to a confident class runs through a restricted stop while the
                debt stands.
Rung:           6 — established repository conventions. This corpus records an
                obligation arising in an unswept section as a debt with its
                home named rather than authoring one paragraph of a section a
                later batch owns; FR-036's companion and the Portability
                country record are the standing instances.
Affects:        The batch-5 debt list in `README.md`. FR-092 carries the
                coverage by citation.
```

## RD-006 — Is the labelling debt still owed in the form batch 5 recorded it?

```
Date:           2026-08-14
Question:       Batch 5 recorded a debt that a stop whose legality could not
                be established must be labelled as such, owed to
                `SPECIFICATION.md § Requirements the data cannot verify`. The
                new section states that this duty is discharged by the
                uncertain classification together with its stated reason, and
                never by annotating a confidently priced recommendation. Does
                the debt survive in that form?
Interpretation: It survives only as the stated reason, and collapses into the
                debt already owed for what an uncertain zone's stated reason
                must name. FR-082 carries the classification and FR-081 the
                recording of it; what remains unowned is the reason's content,
                already owed to the batch scoped to
                `SPECIFICATION.md § Route review and zone confirmation`. No
                separate labelling record is owed, so the debt is re-pointed
                rather than closed. FR-088 is untouched: its duty is material
                uncertainty in an estimate that has already passed the gate,
                which is a different obligation from labelling one that has
                not.
Rung:           1 — explicit specification. The section states which artefact
                discharges the duty and which does not.
Affects:        The batch-5 debt list in `README.md`. FR-088 confirmed
                unchanged.
```

## RD-007 — Does the no-position case get repaired on FR-092's guard, or on FR-076's antecedent?

```
Date:           2026-08-14
Question:       RD-002 routes a candidate with no established stopping
                position to uncertain, guarded "and which no enforceable
                exclusion removes". FR-076 excludes a candidate for which no
                connected walking route between a stopping position and the
                coordinate can be identified — an antecedent an implementer
                reads as satisfied when there is no position at all, which
                hands the case back to exclusion and leaves RD-002 unfailable
                in the only direction that matters. Repair the guard, or the
                antecedent?
Interpretation: The antecedent. FR-076's first criterion now presupposes an
                identified stopping position and cannot fire without one;
                FR-092's guard is kept verbatim. The guard is the source's own
                wording — the section resolves the candidate to uncertain
                where no exclusion applies — so removing it contradicts the
                section, and narrowing it to "except an exclusion keyed on the
                absence of a position" would give FR-076's presupposition a
                second home. After the repair the guard is correct rather than
                vacuous: it still binds where an exclusion fires on a ground
                independent of the position, which the restricted-feature
                record deferred under RD-005 will be.
Rung:           1 — explicit specification; rung 4 corroborates and was not
                sufficient alone. FR-076 already named FR-092 in `Depends-on`
                while its first criterion contradicted that dependency, so the
                record was internally inconsistent and the repair brings the
                criterion up to an edge the record had already declared.
Affects:        FR-076, FR-092. FR-085 and FR-075 carry the same
                vacuous-antecedent shape and neither is hazardous — FR-085's
                consequent is a refusal of the confident class, which is the
                correct outcome for this case, and FR-075's antecedent
                presupposes an identified connection and so fails rather than
                fires.
```

## RD-008 — Must a record oblige the Turf adapter FR-019 inspects, or must FR-019 stop naming it?

```
Date:           2026-08-15
Question:       FR-019 verifies by inspection of "the Turf API adapter" and
                the configuration supplying its base path.
                `Architecture.md § Ports and adapters` declares a `TurfClient`
                port, and no record in this corpus obliges it — or any other
                of that section's six ports — into existence. Raised as DEP-01
                by `@backlog-dependency-planner` against #18. Does a new
                record oblige the port, or does FR-019 re-key onto the first
                story that constructs a Turf request?
Interpretation: Neither. The defect is in FR-019's own Verification and
                Acceptance, and it is repaired there: both re-key from the
                named artefact onto the class of paths that construct a Turf
                API request, identified by what they do rather than by what
                they are called. The Statement does not move, and Depends-on
                stays none — the obligation is over every request the system
                makes, presupposes no other record, and binds whatever the
                code is organized into. Obliging the port is deferred as a
                debt whose home is the batch scoped to
                `Architecture.md § Ports and adapters`, which decides all six
                together; whether `TurfClient` needs a record at all is that
                batch's to weigh, since the section argues from adding a
                country's dataset and Turf has no second provider. Coverage
                meanwhile is by reference and not by silence: the repaired
                record binds every path constructing a Turf request, so none
                escapes the version constraint whether or not the code sits
                behind a port.
Rung:           1 — explicit specification, for the repair.
                `Architecture.md § API version` keys its obligation to the
                requests the system issues and names no artefact at all, so a
                verification keyed to an artefact verifies something the
                source does not oblige. 6 — established repository
                conventions, for the deferral: this corpus records an
                obligation arising in an unswept section as a debt with its
                home named rather than authoring one paragraph of a section a
                later batch owns, which is RD-005's ground. Rung 2 was checked
                and does not decide it — that section ratifies the port, which
                is what makes this a deferral rather than a refusal, but a
                section ratifying a shape is not a record obliging one, per
                the Owner's ruling of 3 August 2026 that scaffolding carries
                no traceability exception. Rung 4 corroborates and was not
                sufficient alone: NFR-001's ruled repair is this exact shape,
                a criterion keyed to an artefact that need not exist reporting
                green while measuring nothing.
Affects:        FR-019. The `FR-019` repair's debt list in `README.md`. By
                reference #18, #20, #21 and #28.
```

## RD-009 — Does #25 author the deployment configuration, or only inspect one?

```
Date:           2026-08-22
Question:       `DEPLOYMENT.md`, in the section stating where the deployment
                configuration lives, assigns #25 four artefacts — a systemd
                unit, a proxy configuration carrying TLS termination, a
                provisioning directory and a README — and calls the first of
                them the file NFR-004's second criterion is satisfied against.
                #25 scopes itself to inspecting a configuration and states
                that no work inside it can produce one. Raised as PLAN-01-A by
                `@backlog-dependency-planner` against #25 and corroborated by
                two documentation reviewers on PR #67, where the attribution
                was additionally traced to #37's note rather than to #25's
                own. Which side is right?
Interpretation: #25 only inspects; `DEPLOYMENT.md` overstates it, and #37's
                note is where the overstatement originates. NFR-004 is the
                whole of that story's traceability, and it obliges an
                exclusion — no deployment target that ends the process between
                requests — rather than an artefact. Three of its fields place
                the artefact's arrival elsewhere: `Verification` reads *once
                one exists*, the second criterion reads *wherever the
                deployment model ... comes to define it*, and `Rationale`
                states outright that the artefact it examines arrives with the
                owed deployment model. An inspection criterion in artefact /
                property / location form names what a reader confirms; it does
                not oblige the artefact into being. The authoring node
                therefore does not exist, and it is deliberately not filed
                here: its Done-when would be defined by that same section of
                `DEPLOYMENT.md`, unmerged on PR #67, and it would be
                constrained by #109's security architecture section,
                unwritten. Recorded instead as a debt with its home named. #25
                and #37 are repaired to state this. Two claims sit in the
                section of `DEPLOYMENT.md` stating where the deployment
                configuration lives, and this ruling condemns one of them. The
                authoring attribution falls: that the `deploy/` directory is
                created by the first deployment work and that work is #25, and
                that the proxy configuration is one #25 writes. The proxy
                attribution shares its sentence with the only clause binding
                anything to satisfy *no host log may record a plan code*, so
                it is edited out of that sentence and the sentence is not
                deleted; the obligation stands, bound to the proxy
                configuration as before. The referent identification stands,
                and is endorsed here rather than merely left alone: naming
                `deploy/turfgps.service` as the file NFR-004's second
                criterion is satisfied against is that criterion operating as
                written, because the criterion defers to wherever the owed
                deployment model comes to define the deployment configuration.
                Revising the authoring attribution is PR #67's, on its own
                PLAN-01-A; the referent identification is not #67's to delete.
                No upstream document is edited here.
Rung:           1 — explicit specification, and it cannot decide alone.
                `Architecture.md § Still owed by this document` owes the
                deployment model handed to `DEPLOYMENT.md`, so nothing
                upstream obliges the four artefacts into existence or assigns
                authoring of them to a story. That forecloses the enlarged
                scope without settling the narrower one: an upstream silence
                about who authors an artefact does not by itself state what a
                story does, and what #25 does is settled by the record #25
                resolves. 4 — existing requirements, decisive on that.
                NFR-004's own `Verification`, second criterion and `Rationale`
                each place the artefact with the owed deployment model, and a
                record signed to-build is the corpus's settled statement of
                its own scope. 6 — established repository conventions, twice:
                `docs/README.md § DEPLOYMENT.md` defines that document as
                operational detail and direction rather than as one of the
                four approved specification documents, so the document map
                corroborates at this rung and never at rung 1; and the
                deferral of the authoring node rests here, on RD-008's ground.
                Rung 7 was checked and agrees rather than deciding, the
                conservative reading being the narrower scope. Corroborated
                structurally, and not sufficient alone: three of the four
                artefacts carry security obligations NFR-004 is silent on.
                `deploy/turfgps.service` falls under the boundary that no
                secret material lives under `deploy/`, stated in the section
                of `DEPLOYMENT.md` naming where the deployment configuration
                lives, and is the file an `Environment=` line would commit a
                database URL or the proxy's TLS private key into.
                `deploy/proxy/` carries TLS termination, the constraint that
                no host log record a plan code, and the caller-address
                preservation without which a per-caller throttle cannot be
                written. `deploy/provisioning/` carries the exposure
                invariant. The fourth, `deploy/README.md`, carries apply order
                and no such obligation. The unit file is the strongest
                instance and not merely the gravest. NFR-004's second
                criterion names no file: it defers to the deployment
                configuration, which `DEPLOYMENT.md`'s standing referent
                identification resolves to this artefact. Through that
                identification the criterion asks only that the configuration
                name a target keeping the process running, so it reports green
                on a unit whose `Environment=` line carries the credential. A
                story authoring the three would close against a requirement
                that cannot fail on any of them — the defect shape RD-008
                ruled, a criterion keyed to an artefact reporting green while
                measuring nothing.
Affects:        NFR-004, which is unrepaired and stands as written, on three
                grounds and none of them namedness. That axis does not
                separate it from the FR-019 defect, whose old criterion was
                keyed to *the Turf API adapter* — the same definite singular,
                naming no file — and RD-008's predicate turns on the
                artefact's possible absence, which rung 1 above establishes
                for this artefact too. What separates them is this. Its second
                criterion fails closed where FR-019's failed open: it asks
                that a configuration be read and a target be named in it, so
                an absent artefact yields no evidence and no green, where
                FR-019's single criterion had nothing to examine and passed
                vacuously. Its first criterion gives the exclusion independent
                coverage, binding an entry point and a session registry in a
                main package that exists and is obliged to, where FR-019
                carried no second criterion at all. And there is no coverage
                escape: absent a deployment configuration there is no
                deployment, so the obligation has no instance to miss, where a
                path constructing a Turf request existed whether or not
                anything was called an adapter. The security obligations
                `Rung` enumerates are a corpus coverage gap, owned by
                PLAN-01-B on #109, whose Done-when covers all three artefacts
                and gates #25. The debt list in `README.md`. By reference #25,
                #37, #109 and PR #67.
```

## RD-010 — What in RD-009 did PR #67 falsify, now that it has merged?

```
Date:           2026-08-28
Question:       RD-009 was written on 22 August 2026 against `NFR-004` and
                `DEPLOYMENT.md` as they then stood. PR #67 merged at `030d9e3`
                and rewrote both. `@pr-judge` ruled DOC-06 on cycle 4 — two of
                RD-009's verbatim quotations go stale on merge, the staleness
                does not gate merge, and a tracked issue is owed before it —
                and folded DOC-14 and `@validation-agent`'s `:327-328` hint
                into the same repair. #126 tracks it.
                `DECISIONS.md § Entry format` forbids repairing an entry in
                place, so the compliant fix is this entry. Which of RD-009's
                statements are now false, and does its ruling survive them?
Interpretation: **RD-009's ruling stands entirely and is untouched.** #25
                inspects the deployment configuration and authors none of it;
                the authoring node is still a debt with its home named;
                `NFR-004` is still unrepaired and still stands as written. The
                new text supports that ruling more directly than the wording
                it was argued from, so nothing decided is disturbed and no
                record moves. **Four statements inside RD-009 are superseded,
                and a reader meeting any of them reads this entry instead.**
                First, RD-009's Interpretation says `NFR-004`'s second
                criterion reads *wherever the deployment model ... comes to
                define it*. As merged it reads *as the deployment model
                defines it in*
                `DEPLOYMENT.md § Where the deployment configuration lives`.
                The deferral RD-009's endorsement rests on survives the
                rewording and is if anything plainer, the criterion now naming
                the section it defers to. Second, RD-009 says that criterion's
                `Rationale` states the artefact it examines *arrives with the
                owed deployment model*. As merged it states that the
                deployment model in that same section *names the artefact it
                examines and does not create it* — which is RD-009's own
                conclusion, now asserted by the record rather than inferred
                from it. Third, RD-009's `Rung` says `deploy/proxy/` carries
                the constraint that no host log record a plan code. After the
                SEC-15 split it carries **the proxy half only**:
                `DEPLOYMENT.md § Where the deployment configuration lives`
                gives that artefact *the caller-address constraint whole, and
                the proxy half of the log constraint*, and assigns the other
                half to whoever writes the log statements in `service/`. That
                half is what NFR-008 now obliges, filed this batch. Fourth,
                RD-009's `Rung` cites
                `Architecture.md § Still owed by this document` as owing the
                deployment model handed to `DEPLOYMENT.md`. That section no
                longer owes it — the model *left this list on 14 August 2026*,
                and the heading survives while the claim does not, which is
                the rot shape `docs/README.md § Conventions` names. RD-009's
                conclusion at that rung is unaffected: nothing upstream
                obliged the four artefacts into existence when it was written,
                and the section that has since arrived does not oblige them
                either. **RD-009's other two quotations still resolve and are
                not superseded** — `NFR-004`'s `Verification` still reads
                *once one exists*, and *no host log may record a plan code*
                resolves verbatim, and for the first time resolvably, to
                `DEPLOYMENT.md § Where the deployment configuration lives`.
                Every quotation above was checked against `main` at `5ccd75d`
                rather than against the branch that wrote it.
Rung:           6 — established repository conventions, decisive on the form.
                `DECISIONS.md § Entry format` makes an entry immutable and
                supersedes by a new entry rather than an edit, so the
                `Architecture.md § D8` precedent of retracting in place is
                unavailable here by rule and not by preference; and
                `docs/README.md § Conventions` puts the repair of a rotted
                citation on whoever reads it once the editing commit has
                passed. 4 — existing requirements, decisive on the substance:
                `NFR-004` as merged is what the entry must now be read
                against, and its second criterion and `Rationale` each carry
                RD-009's conclusion more plainly than the text RD-009 quoted.
                Rung 1 was checked and reaches nothing: no upstream document
                decides what a decision log says about itself.
Affects:        RD-009, superseded in the four statements above and in no
                other. `NFR-004`, unchanged and unrepaired. NFR-008, which
                takes up the service half of the log constraint the third
                statement misdescribed. By reference #126, #25, #37, #109 and
                PR #67.
```

## RD-011 — What is the persisted object called, and what is the key that retrieves it?

```
Date:           2026-08-28
Question:       Batch 6 obliges thirty things about one persisted object and
                its retrieval key. The upstream documents carry several nouns
                for each, sometimes in one paragraph:
                `SPECIFICATION.md § Route persistence` opens *Confirmed routes
                persist*, says *A stored route keeps everything*, and then
                says *The stored plan does not change*.
                `Architecture.md § Persistence and cross-device transfer`
                writes *short code* and *the code*;
                `DESIGN.md § Returning to a stored plan` writes *The retrieval
                code*. Which nouns does the corpus write?
Interpretation: The persisted object is a **stored plan**. Its retrieval key
                is a **plan code**. Both are registered in `README.md` and are
                written verbatim in every field of every record. This is the
                term register operating on its second case, and the case is
                stronger than the first: *route* and *plan* are not merely two
                spellings but two readings, one naming the geography and one
                naming the whole stored object with its candidate set and
                costs — and FR-096 and FR-106 oblige different things about
                those two readings. `plan` is chosen over `route` because
                `Architecture.md § The plan table` is the settled design and
                uses it throughout, down to the column names; `plan code` over
                `short code` because the code's length is an open security
                decision under `Architecture.md § Personal data` and a noun
                asserting shortness would pre-empt it. The upstream documents
                are not bound and keep their own words, and a record quoting
                one of them in reported speech keeps the source's word.
Rung:           6 — established repository conventions, decisive. The term
                register in `README.md` exists for exactly this, and
                `requirements-authoring § The term register` states that a
                second noun for one object is a decision rather than a
                synonym. 2 corroborates on which noun:
                `Architecture.md § The plan table` is the settled artefact and
                it says *plan*. Rung 1 was checked and cannot decide —
                `SPECIFICATION.md § Route persistence` uses both nouns for the
                same object in adjacent sentences, which is what raised the
                question.
Affects:        The term register in `README.md`. Every record in batch 6,
                FR-094 through FR-116 and NFR-008 through NFR-014. No filed
                record is renamed: nothing before this batch obliges anything
                about the stored plan.
```

## RD-012 — May the term register hold a quantity, or only a physical object?

```
Date:           2026-08-28
Question:       The set-level consistency pass found FR-110 sizing a
                dispatched portion against *the target's configured waypoint
                allowance* while FR-111 obliged one stop more than *the
                target's intermediate-waypoint allowance*. Two noun phrases,
                and nothing in either record said whether they name one
                quantity or two — so on every portion FR-111 reached, one
                record obliged N stops and the other N+1. The register is
                scoped to *physical objects several records oblige things
                about*, and a waypoint allowance is not one. Does it reach
                this?
Interpretation: It does, and the register's scope is widened to **an object or
                a quantity**. `intermediate-waypoint allowance` is registered
                and denotes the target's published cap on intermediate stops,
                counting neither the origin nor the destination. FR-110 and
                FR-111 are rewritten to write it verbatim, with FR-110
                carrying the arithmetic and FR-111 stating only what the
                destination slot holds. The widening is minimal and
                deliberate: the register's own argument — that a duplicate
                noun costs an *obligation* where a duplicate category costs
                only coverage checking — is about what two records can be made
                to oblige, and nothing in it turns on the referent being
                physical. This case is the proof: both records read correctly
                alone, cited their sources faithfully, and could not both be
                satisfied. The register stays short and the bar is unchanged —
                a noun earns a row only once several records oblige something
                about the same referent and a second spelling has appeared.
                Here it had appeared, in the same batch, between two adjacent
                records.
Rung:           6 — established repository conventions, decisive. The
                register's stated reason in `README.md` and in
                `requirements-authoring § The term register` is that two nouns
                for one referent produce two obligations from one intent, and
                that reason is indifferent to whether the referent is
                physical. 7 corroborates: widening the scope by one word is
                the narrower repair against the alternative, which is to leave
                the register alone and fix the wording in the two records —
                the same choice that was available for `stopping position` and
                that left three nouns running for a year.
Affects:        The term register in `README.md`, both its scope sentence and
                its new row. FR-110 and FR-111, rewritten. The upstream
                documents are unbound:
                `SPECIFICATION.md § The waypoint limit problem` keeps
                *waypoints* and *intermediate stops* as it writes them.
```

## RD-013 — Does a stored plan keeping everything include the ownership it was planned with?

```
Date:           2026-08-28
Question:       `SPECIFICATION.md § Route persistence` says a stored route
                keeps **everything** and enumerates the candidate set, the
                access classifications, the computed costs and the
                additional-time allowance. `Architecture.md § Round rollover`
                says the plan payload stores **no ownership** and that the
                indicator is recomputed on every open. Read together, does
                *everything* include zone ownership, and if not, is this a
                contradiction between two documents?
Interpretation: It is a refinement and not a contradiction, and no escalation
                is owed. `SPECIFICATION.md § Stored routes go stale` draws the
                line itself, in the same document and about the same object:
                what a stored route keeps is the plan and the state behind it,
                and what *decays* is the volatile overlay — ownership, current
                points, and any activity-derived estimate — which refreshes
                rather than persisting. *Everything* is therefore everything a
                later re-solve needs, and ownership is not state a re-solve
                needs. FR-096 obliges the enumeration and FR-098 obliges the
                one exclusion, each naming the other so that a reader meeting
                either does not read it as the whole rule.
Rung:           1 — explicit specification, decisive. The distinction is drawn
                inside `SPECIFICATION.md § Stored routes go stale` and needs
                no inference: the roads and zones remain the plan, the
                volatile data attached to it decays. 2 corroborates on the
                mechanism: `Architecture.md § Round rollover` gives the reason
                a plan spans on the order of a dozen rounds and anything
                round-scoped inside it is wrong for most of its life.
Affects:        FR-096, FR-098, FR-106, FR-107. NFR-009 and NFR-013, which
                bound what else a stored plan may hold and for how long.
```

## RD-014 — Is omitting the Turf username an obligation, or one of two treatments?

```
Date:           2026-08-28
Question:       `Architecture.md § Persistence and cross-device transfer`
                leaves two treatments of the Turf username live — keep it out
                of the stored object, or state its retention explicitly — and
                records the first as *simpler* and *the recommendation*. A
                recommendation is not a ruling. May the corpus oblige the
                omission?
Interpretation: It may, and it does. `Architecture.md § Personal data` adopts
                the recommendation rather than restating the choice: it says
                there is no column for the username and gives the payload a
                constraint refusing one. A design that has built the
                enforcement has taken the decision. NFR-009 therefore obliges
                the absence outright, and the residual openness is carried in
                its `Volatility` rather than by weakening the statement to
                *should*. **The obligation is on the payload and not on the
                constraint**, which is the load-bearing half:
                `Architecture.md § Personal data` states that constraint's own
                limit — it tests top-level keys only, so a nested username
                passes it, and it is *a tripwire against the obvious mistake,
                not a proof of absence*. A criterion satisfied by the
                constraint's existence would report green on exactly the case
                the constraint cannot see.
Rung:           2 — architecture constraints, decisive. The schema is where
                the recommendation became a decision, and it did so by
                building the refusal rather than by arguing for it. Rung 1
                reaches nothing: `SPECIFICATION.md § No accounts` excludes
                identity without naming the username. Rung 7 agrees rather
                than deciding — not storing a separable identifier is the
                conservative reading.
Affects:        NFR-009. FR-096, whose enumeration is bounded by it.
```

## RD-015 — May an expired plan code and an unrecognised one be told apart from outside?

```
Date:           2026-08-28
Question:       `DESIGN.md § Returning to a stored plan` says *A code that has
                expired or is not recognised must produce a plain, unalarming
                explanation and an obvious way to start a new plan, rather
                than an error*. Does that oblige one response for both cases,
                or two responses each of which is plain?
Interpretation: One response, indistinguishable from outside. The sentence
                gives both causes one treatment and names no difference
                between them, and there is nothing a user could do with the
                distinction: in both cases the plan is not there and the way
                on is the same. The security reading points the same way and
                is why the ruling is worth recording rather than left to an
                implementer's taste — two distinguishable responses make the
                store an oracle for which plan codes exist, and
                `Architecture.md § Personal data` names a short code that is
                the sole access control an enumeration target for an object
                holding a dwelling coordinate. FR-103 obliges the
                indistinguishability; what the explanation says and where it
                appears stays `DESIGN.md`'s.
Rung:           1 — explicit specification, decisive: one sentence, one
                treatment, two causes, no distinction drawn. 7 corroborates
                and does not decide — the conservative reading of an ambiguous
                disclosure rule is the one that discloses less. Rung 2 was
                checked: `Architecture.md § Personal data` supplies the motive
                but obliges no response shape.
Affects:        FR-103. NFR-012, which bounds the rate at which the oracle
                could be questioned even were it answering.
```

## RD-016 — May the corpus oblige anything about the plan code while its length is open?

```
Date:           2026-08-28
Question:       `Architecture.md § Personal data` says the code's *length,
                alphabet and entropy are a security decision rather than a
                schema one*, outstanding and belonging to review, and
                `Architecture.md § What is unproven` records the same at its
                tenth item. Is the whole subject closed to the corpus until
                that review runs?
Interpretation: No. Two things are separable and only one is open. **That the
                code must be unpredictable is not outstanding** — it follows
                from the code being the sole credential for an object holding
                a dwelling coordinate, which the same section states as
                settled fact, and a code derived from a sequence, a counter or
                a clock is not a credential at any length. NFR-010 obliges it
                now, by inspection of the derivation rather than by any test
                over a sample. **What the review owes is the parameters**, and
                NFR-011 obliges only that they have somewhere to land — read
                from configuration with a documented origin per
                `CalculationSpecification.md § Conventions` rather than
                written inline. No figure, bit count or alphabet appears in
                either record. This is deliberately not an escalation: the
                security *intent* is determinable and stated, and only the
                parameter is open, so the §21 condition about undeterminable
                security intent is not met.
Rung:           2 — architecture constraints, decisive. The sole-credential
                premise and the enumeration-target reading are both stated in
                `Architecture.md § Personal data` as facts about the design,
                not as questions. 6 corroborates on the second record:
                `CalculationSpecification.md § Conventions` already requires
                every constant to be configurable and to carry a documented
                origin, so obliging a home for the ruling restates no
                decision. 7 decides the boundary — obliging the property and
                refusing the figure is the narrowest reading that leaves the
                review its decision.
Affects:        NFR-010, NFR-011. FR-100, whose `Rationale` parks the code's
                strength here rather than asserting it.
```

## RD-017 — Whose obligation is *no host log may record a plan code*, and how far does it reach?

```
Date:           2026-08-28
Question:       PR #67 left SEC-07 open:
                `DEPLOYMENT.md § Where the deployment configuration lives`
                states *No host log may record a plan code — not the proxy's,
                not the service's*, and no requirement stood behind it.
                `@backlog-dependency-planner` classified it as the second
                instance of the class where a document asserts a property of
                code that nothing obliges. What does the corpus owe, and what
                does it cite, given `DEPLOYMENT.md` is not one of the four
                approved specification documents?
Interpretation: The corpus owes **the service half only**, as NFR-008. That
                section splits the control itself and says it is *where the
                constraint is derived rather than where it is discharged*: the
                proxy half is a deployment artefact bound to `deploy/proxy/`,
                and the other half binds whoever writes the log statements in
                `service/`, which no file under `deploy/` can constrain.
                **`Source` names `Architecture.md § Personal data` first and
                `DEPLOYMENT.md § Where the deployment configuration lives`
                second.** Architecture creates the obligation — the code is a
                plan's only credential and the plan holds a dwelling
                coordinate — and `DEPLOYMENT.md` states it; RD-009 already
                established that the document map puts `DEPLOYMENT.md` at rung
                6 and never at rung 1, so it may be cited but may not carry a
                requirement alone. **The reach is everything the service
                process emits, not only the statements written in
                `service/`.** That section records that the service installs
                no log handler, so its own output and a dependency's land in
                the same journal, and an inspection of the statements in
                `service/` would pass over the second — which is why NFR-008
                is verified by `test` against the whole of a run's output.
Rung:           2 — architecture constraints, decisive on both the source and
                the reach. 6 corroborates on the citation order, on RD-009's
                own ground: `docs/README.md § DEPLOYMENT.md` defines that
                document as operational detail and direction rather than as
                one of the four approved specification documents. Rung 1 was
                checked and reaches nothing — no approved document states the
                log constraint.
Affects:        NFR-008, which closes SEC-07. RD-009, whose `Rung`
                misdescribed the proxy's share of this constraint and is
                superseded on that statement by RD-010.
```

## RD-018 — What resets a stored plan's rolling clock, and what does its expiry do?

```
Date:           2026-08-28
Question:       `Architecture.md § The plan table` says the rolling period is
                *reset on every open*, and
                `DESIGN.md § Returning to a stored plan` says *Reopening a
                plan restarts its expiry clock*. Neither says what counts as
                an open over an interface whose only verb is retrieval by
                code. And once a plan's expiry has passed, is the plan gone or
                merely unreadable?
Interpretation: **The clock resets on a successful retrieval of the stored
                plan by its plan code**, and on nothing else. A background
                refresh of volatile data is not an open, and opening a stored
                plan from the device's own list is one —
                `Architecture.md § Persistence and cross-device transfer`
                holds the plan code in local storage precisely so the usual
                case never requires the user to see it, which makes opening
                from the list a retrieval by code. The enumeration worry this
                raises — that a caller hitting a valid code extends its life —
                is answered by NFR-012's throttle and by the ceiling, not by
                refusing the reset, which would reintroduce the loss the reset
                exists to prevent. **Expiry means the stored plan is deleted,
                not made unreadable.** `DEPLOYMENT.md § Operational duties`
                says the schema makes the bound unbypassable and *does not
                delete anything by itself*, and
                `Architecture.md § The queries the schema exists to serve`
                already makes an expired plan unreadable through the lookup
                predicate before any sweep runs — so unreadable cannot be what
                the retention obligation buys. NFR-014 therefore counts rows
                present, not rows a lookup would return.
Rung:           2 — architecture constraints, decisive on both halves: the
                reset relation and the two columns are stated in
                `Architecture.md § The plan table`, and the local-storage
                argument that makes a list open a retrieval is stated in
                `Architecture.md § Persistence and cross-device transfer`. 1
                corroborates on deletion — that section says a plan *should be
                deleted* at the ceiling, which unreadability does not satisfy.
Affects:        FR-104, NFR-013, NFR-014. FR-103, which is what a user meets
                once either clock has run out.
```

## RD-019 — Is opening a stored plan gated on the initialization wizard?

```
Date:           2026-08-28
Question:       `DESIGN.md § First-run initialization` says *Only when both
                steps are complete does the planner open*.
                `DESIGN.md § Never gate stored plans on the wizard` says *A
                returning user with stored values must be able to open
                existing plans while the Turf API is unavailable* — which is
                scoped to a user who has already completed it. Is a user
                opening a plan by its plan code on a device that has never run
                the wizard inside the gate or outside it?
Interpretation: Outside it. The same section states the intent in terms that
                decide the case it did not name: *The gate exists to stop
                someone planning without the data that makes a plan good. It
                must not stop someone reading a plan they already made.* A
                plan retrieved by its plan code on a second device is a plan
                they already made, and reading it is not planning. FR-105
                therefore obliges the open without the wizard and without the
                Turf API, presenting the plan with the volatile overlay absent
                rather than withholding it — which is the degradation that
                section already licenses, applied to the case where the
                username is unknown rather than to the case where the API is
                down. The gate on *planning* is untouched.
Rung:           3 — design intent, decisive. The section states its own
                purpose and the statement of purpose reaches the unnamed case
                where the scoped sentence does not. 1 corroborates:
                `SPECIFICATION.md § Route persistence` makes the failure being
                prevented a user arriving on the morning of departure to find
                the work gone, and a wizard lockout on a borrowed device
                produces it exactly.
Affects:        FR-105, FR-107. NFR-009, whose omission of the username is
                what makes a wizard-less open coherent.
```

## RD-020 — Does the corpus oblige the stored-plan list's ordering?

```
Date:           2026-08-28
Question:       `DESIGN.md § Returning to a stored plan` says stored plans are
                *listed, most recent first, each identified by its origin and
                destination and the date it was planned*. Both halves are
                testable. Does the corpus oblige both?
Interpretation: The identifying content binds; the ordering does not. What a
                user must be told to tell one stored plan from another is a
                requirement — FR-102 obliges the origin, the destination and
                the date planned, which the source calls *the two things a
                user actually remembers*. The sort order is presentation, and
                the corpus has already drawn this line once: the Owner's
                ruling of 1 August 2026 on FR-010 put the obligation on the
                offered *set* and never on presentation order, and
                `Recommendation set composition` disclaims presentation in its
                own scope line. Obliging *most recent first* here would
                contradict that line in the act of using it, and would freeze
                into the corpus a choice `DESIGN.md` is free to revise.
Rung:           4 — existing requirements, decisive. FR-010 and the ruling
                behind it already settled that ordering is not the corpus's,
                and applying the settled line is cheaper and safer than
                re-drawing it. 6 corroborates: the category register states
                the same boundary on two rows. Rung 1 was checked and cannot
                decide — `DESIGN.md` states both halves in one sentence and
                marks neither.
Affects:        FR-102.
```

## RD-021 — How much of the round-rollover treatment may harden into a requirement?

```
Date:           2026-08-28
Question:       `DESIGN.md § Communicating a round rollover` specifies a
                non-blocking banner, an optional *Re-check zones* action, and
                the wording of the message.
                `DESIGN.md § Open questions owned by this document` lists
                round-rollover messaging as *Proposed, and open to revision*.
                What may the corpus oblige?
Interpretation: The obligation, not the treatment. FR-108 obliges that a
                rollover the system has determined is told to the user before
                they act on the plan, that the message states the route is
                unchanged, and that any refresh offered is optional rather
                than an automatic edit. The banner, its placement and its
                wording are not obliged and the record carries
                `Volatility: open-question` naming the entry that keeps them
                open. This is override 2's shape applied to an interaction
                rather than to a constant: hardening a proposal makes the
                record read better and falsifies it the day the proposal
                moves. The two clauses that are **not** proposals and do bind
                are the ones the section argues from rather than proposes —
                that a rollover is not presented as a problem, every zone in
                the plan now being unclaimed, and that the route's survival is
                stated plainly.
Rung:           1 — explicit specification, decisive on what binds:
                `SPECIFICATION.md § Stored routes go stale` obliges that
                anything material is surfaced as information and never as an
                automatic edit, independently of how `DESIGN.md` proposes to
                surface it. 6 decides the boundary —
                `docs/README.md § Conventions` makes a proposal a position to
                argue against, and
                `safety-path-checklist § The proposal boundary` forbids
                quoting one as established.
Affects:        FR-108. FR-106 and FR-107, which carry the
                never-an-automatic-edit and refresh-after-presentation halves
                of the same source rule.
```

## RD-022 — Is code-keyed server-side plan storage decided, or still proposed?

```
Date:           2026-08-28
Question:       `Architecture.md § D4` reads **Decided** and says plans need
                *ordinary transactional storage keyed by a short code*.
                `Architecture.md § Persistence and cross-device transfer`
                calls the same mechanism *the proposed resolution*, and
                `Architecture.md § Open questions owned by this document`
                still lists it as *Proposed, and open to revision*. One
                document says both. May the corpus oblige retrieval by code at
                all?
Interpretation: It may, and the records rest on it as `open-question` rather
                than as `settled`. **The obligation stands**: `D4` is a
                ratified decision, and `Architecture.md § The plan table`
                builds concrete DDL on it,
                `DESIGN.md § Returning to a stored plan` specifies its
                interaction as settled, and
                `DEPLOYMENT.md § Operational duties` schedules its sweep. Four
                places build on the mechanism, which is more than a proposal
                carries. **The volatility does not follow the obligation**:
                the open-questions entry says *open to revision*, not
                *undecided*, and a record resting on something a document
                lists as open is by definition `open-question` under
                `requirements-authoring`. FR-100, FR-101 and FR-103 were
                corrected from `settled` on this ruling. This is **not** an
                escalation under §21: that condition names two authoritative
                documents contradicting each other, and this is one document
                inconsistent with itself, on a point that changes no scope
                either way. It is raised upstream as a finding instead.
Rung:           2 — architecture constraints, decisive. Between two statements
                in one document, the one carrying a ratified decision marker
                and three downstream artefacts built on it governs the one
                carrying neither. 6 corroborates on the volatility:
                `requirements-authoring` defines `open-question` as resting on
                something a document lists as open, which this is, whatever
                the obligation's standing.
Affects:        FR-100, FR-101, FR-103, and FR-104 by subject though its
                `Volatility` names the sooner-falsifying proposals instead.
                Raised upstream against `Architecture.md`.
```

## RD-023 — Is the time a plan was computed the same instant as the plan's creation?

```
Date:           2026-08-28
Question:       Found by the set-level consistency pass. FR-099 obliges
                recording *the time at which the plan was computed*, from
                `SPECIFICATION.md § Stored routes go stale`. NFR-013 bounds
                retention by an absolute limit *measured from its creation*,
                from
                `Architecture.md § Persistence and cross-device transfer`.
                Both read correctly alone. Are they one instant?
Interpretation: They are two, and neither record may be satisfied by the
                other's. A plan is computed, then reviewed — possibly at
                length — then confirmed and stored, so the computation instant
                precedes the storage instant by an unbounded interval.
                FR-099's instant answers *how stale is what this plan was
                built from*, which is why
                `SPECIFICATION.md § Stored routes go stale` asks for it;
                NFR-013's answers *how long has this object been held*, which
                is what a retention ceiling bounds. Collapsing them is the
                plausible mistake because one column looks like it would serve
                both, and it fails in the privacy direction: a ceiling run
                from the computation instant expires the object early and
                harmlessly, while one run from a stored computation time that
                is later than creation would hold a dwelling coordinate past
                the ceiling. Recorded rather than repaired, because neither
                record is wrong — what was missing was anything saying they
                are different, and this entry is it.
Rung:           2 — architecture constraints, decisive.
                `Architecture.md § The plan table` keeps `created_at` and
                `last_opened_at` as separate columns and runs the ceiling from
                creation, so the schema already distinguishes the instants
                this corpus was about to merge. 7 corroborates on which to
                prefer if a build ever must choose — the earlier instant,
                which expires sooner.
Affects:        FR-099, NFR-013. FR-108 and NFR-002, both of which measure an
                age from the computation instant rather than from creation.
```

## RD-024 — At what aggregation point is plan retrieval throttled?

```
Date:           2026-08-28
Question:       `Architecture.md § Personal data` names *rate limiting on Q3*
                as part of the answer to a short code being an enumeration
                target, and states no rate and no aggregation point. Per
                caller, or across the system? NFR-001 is the precedent for the
                question mattering.
Interpretation: Per caller.
                `DEPLOYMENT.md § Where the deployment configuration lives`
                obliges the proxy to preserve the caller's address precisely
                because *no throttle can be written against a single
                indistinguishable caller*, which is only coherent if the limit
                is per caller. NFR-012 obliges it there and is deliberately
                silent about **where** it is enforced, that same section
                making the proxy a *candidate* enforcement point and saying
                outright that the question is not settled. The rate itself is
                named nowhere in the repository, so the criterion is written
                against the deployment's configured value and no figure is
                invented — which is raised as a gap rather than closed.
                **Every attempt counts, whether or not the plan code exists**:
                a limiter counting only successful retrievals leaves the
                enumeration it exists to stop entirely unmetered. This is the
                mirror of NFR-001, which names its aggregation point for the
                opposite reason — there the limit is the other party's and
                applies to the system as a whole, here it is ours and applies
                to each caller.
Rung:           2 — architecture constraints, decisive. The caller-address
                obligation exists for this throttle and states its own reason,
                which fixes the aggregation point without fixing the rate. 4
                corroborates by contrast rather than by analogy: NFR-001's
                system-wide point was chosen because the ceiling is external,
                and neither reason applies here.
Affects:        NFR-012. FR-100, whose first criterion is scoped inside this
                limit.
```

## RD-025 — What triggers a hand-off fallback, and where does the reduction stop?

```
Date:           2026-08-28
Question:       `DESIGN.md § Dispatching stop by stop` says the dispatch path
                must degrade gracefully — *if a hand-off is rejected or
                truncated, the system falls back to sending fewer stops rather
                than failing outright*. But
                `SPECIFICATION.md § Waypoints may be dropped without warning`
                says a truncation is undetectable: the parameter is ignored
                rather than rejected, and the system cannot tell. So what
                fires the fallback, and what happens when a single-stop
                hand-off is still refused?
Interpretation: **The trigger is an observable refusal only.** Reading
                *truncated* as a trigger would oblige a detection the sources
                say does not exist, and a requirement that cannot fire is
                worse than none — it reports green while the user drives away
                without their stops. The undetectable case is carried as
                **disclosure** instead: FR-113 obliges that the user is told
                before the hand-off what it may drop, which is the stance
                `SPECIFICATION.md § The waypoint limit problem` itself takes,
                applying the confidence-and-uncertainty rule to a hand-off
                rather than to an estimate. **The reduction terminates by
                abandoning**, with the stored plan unchanged and the user told
                the hand-off did not complete. The source does not reach this
                branch; silently retrying forever, or leaving the plan
                half-dispatched, are both worse than saying so, and FR-114
                obliges the plan's integrity independently.
Rung:           1 — explicit specification, decisive on the trigger:
                `SPECIFICATION.md § Waypoints may be dropped without warning`
                states that the system cannot detect the silent case and
                accepts it as a first-release constraint, which forecloses
                reading *truncated* as detectable. 7 decides the termination
                branch, which no document reaches — abandoning visibly with
                the plan intact is the most conservative of the available
                endings.
Affects:        FR-112, FR-113, FR-114.
```

## RD-026 — Does *never overwrites* reach eviction under storage pressure?

```
Date:           2026-08-28
Question:       `SPECIFICATION.md § Route persistence` says *starting a new
                journey never overwrites an existing one*. That names the
                moment of confirmation. Does it also forbid discarding an
                older stored plan later, to make room?
Interpretation: It does. The failure the sentence names is a user losing
                planning work without warning, and eviction under pressure is
                that same failure arriving later — identical from the user's
                side, and worse for being untied to any action of theirs.
                FR-095 therefore carries two criteria, and the second is the
                record's point rather than a restatement of the first: a store
                that satisfies only the first passes every test written on a
                device holding two plans. Bounding the store is NFR-013's job
                and it does it by **time**, which is the bound
                `Architecture.md § Persistence and cross-device transfer`
                chose and argued for; a count-based eviction would be a
                second, unargued bound on the same object.
Rung:           7 — most conservative reasonable interpretation, decisive. The
                sentence is silent on eviction and either reading is
                available; the one that keeps the user's work is the
                conservative one. 1 corroborates rather than deciding: the
                failure `SPECIFICATION.md § Route persistence` exists to
                prevent is stated as an outcome for the user, not as a moment
                in the code. 4 corroborates — NFR-013 already bounds the
                store, so no unbounded-growth argument forces the other
                reading.
Affects:        FR-095. NFR-013, which is the bound that makes this
                affordable.
```

## RD-027 — Is a zone change under a stored plan material, and is it determinable?

```
Date:           2026-08-28
Decided-by:     the Owner, ratified on PR #135 and relayed by
                `@engineering-lead`. `#issuecomment-5457129534` carries the
                ruling and is cited here because that comment directs this
                entry be recorded citing it; RD-037 cites it alongside the
                follow-on comment for the same reason. This entry records a
                ruling made elsewhere; it is not a ladder resolution, and
                `§ Entry format` states the variant it takes.
Question:       A stored plan is reopened, possibly months later, and the zone
                data underneath may have moved: a stop's access classification
                may have changed, or an exclusion may now apply that did not
                before. Is such a change material under `SPECIFICATION.md`,
                and is it determinable? Escalated under §21 on
                `@safety-sentinel`'s blocker, the safety intent not being
                determinable from the documents.
Interpretation: **It is determinable, and the system must determine it.** On
                reopen, access classification and exclusion outcomes are
                re-evaluated **for the stops the plan actually uses** — not a
                full re-solve, and not the whole candidate set. **A change is
                material if and only if it is adverse**: a stop that became
                inaccessible, or a stop to which an exclusion now applies.
                Materiality is asymmetric by design. **A favourable change is
                not material** — a stop that became more accessible, or one
                whose exclusion has lifted, is a missed opportunity rather
                than a hazard, and does not invalidate a stored plan. **On a
                material change the driver is told and offered a re-solve**,
                and the plan is neither silently served nor silently
                discarded. The asymmetry is the Owner's reasoning rather than
                an inference from it: the hazard is one-directional, since
                serving a stop that has since become inaccessible sends a
                driver somewhere they must not stop, while the inverse costs
                them a zone they could have taken; and paying the full
                re-solve cost in both directions would undercut FR-094's
                reopen guarantee for a reason unrelated to safety.
Rung:           n/a — Owner ruling, and no rung is claimed. The ladder was run
                as far as it reaches before the escalation and stopped short:
                rung 1 obliges the telling —
                `SPECIFICATION.md § Stored routes go stale` requires anything
                material to be surfaced as information and never as an
                automatic edit — and leaves *material* undefined for a changed
                access classification, which is the whole of what was asked.
Affects:        FR-117, which carries the ruling. FR-106 and FR-107, which the
                re-check must not contradict: it tells and never edits.
                `@safety-sentinel`'s override of `safety_path: false` stands
                and is settled — the re-check is a safety path.
```

## RD-028 — Which coordinate does a hand-off dispatch for a Turf stop?

```
Date:           2026-08-28
Question:       `DESIGN.md § Dispatching stop by stop` sizes a portion in
                stops and never says what a stop resolves to on the wire. The
                zone coordinate and the candidate's stopping position are
                different points, and nothing filed binds the dispatched
                waypoint to either. Raised as `SAFE-03` by
                `@safety-sentinel`.
Interpretation: **The dispatched waypoint for each Turf stop is that
                candidate's registered stopping position**, and never the zone
                coordinate. The corpus already decides every question about
                whether a stop can be made against the stopping position and
                not against the zone: FR-086 routes a detour's cost through
                the proposed stopping position, FR-089 refuses a stopping
                position on an excluded road, and FR-092 obliges one be
                identified before any check about the stop is evaluated. A
                hand-off dispatching a different point therefore sends the
                driver to a coordinate nothing established as stoppable, and
                does so after the product has priced the journey as though it
                had not — so the estimate and the destination disagree with
                nothing on screen inconsistent with anything else.
Rung:           4 — existing requirements, decisive. Three filed records fix
                the stopping position as the point every access and exclusion
                decision is taken at, and dispatch is the one place that chain
                reaches the driver. 3 was checked first and reaches nothing:
                `DESIGN.md § Dispatching stop by stop` counts stops and names
                no coordinate. 7 corroborates — of the two candidate points,
                the one the safety checks were run against is the
                conservative choice.
Affects:        FR-118, which carries it. FR-110 and FR-111, which size and
                place a portion in stops and are untouched by what a stop
                resolves to.
```

## RD-029 — Is FR-094's *arbitrary interval* bounded by the retention ceiling?

```
Date:           2026-08-28
Question:       FR-094 obliges a stored plan be reopenable *after an arbitrary
                interval*; NFR-013 bounds retention by an absolute limit and
                NFR-014 obliges deletion once it passes. Under RD-018 expiry
                means deleted rather than unreadable, so on one registered
                object in one store the three records oblige opposite
                outcomes past the ceiling. Found by the set-level consistency
                pass on remand, not at filing.
Interpretation: **The reopen guarantee is bounded by the retention bound
                NFR-013 sets, and FR-094 says so by citing it.** The bound is
                the narrower obligation and the specification does not
                contradict it: `SPECIFICATION.md § Route persistence` requires
                survival across an arbitrary interval to defeat the
                session-lifetime failure, and
                `Architecture.md § Persistence and cross-device transfer`
                answers the same requirement while capping it, and states
                outright that a plan is deleted at the ceiling however often
                it has been opened. `DESIGN.md § Returning to a stored plan`
                carries that deletion through the expired-code path it already
                specifies, which is what makes the cap a specified user
                journey rather than an unhandled loss. **Neither record
                restates the other's figure**, per the Owner's direction on
                this repair: FR-094 cites NFR-013 and names no interval.
                FR-095 needed no equivalent repair and is the reason the pair
                was not obvious — its criterion refuses removal *to make room*
                rather than removal, so expiry never reaches it.
Rung:           2 — architecture constraints, decisive.
                `Architecture.md § Persistence and cross-device transfer`
                creates the ceiling and states that nothing extends it. 1 was
                checked and does not contradict: the specification requires
                survival past a session and never past a stated bound, so the
                two are read together rather than ranked. 3 corroborates,
                `DESIGN.md § Returning to a stored plan` having already
                specified what the user meets at the ceiling.
Affects:        FR-094. NFR-013 and NFR-014, unchanged. FR-096, FR-097,
                FR-106 and FR-116, whose criteria carry the same phrase as an
                antecedent rather than as an obligation and are read against
                this entry.
```

## RD-030 — Does the corpus owe the proxy half of *no host log may record a plan code*?

```
Date:           2026-08-28
Question:       `DECISIONS.md § Entry format` forbids repairing an entry in
                place, so this entry is the compliant form of a repair to
                RD-017 and follows RD-010's shape in carrying the supersession
                here rather than in a field of its own.
                RD-017 ruled that the corpus owes the service half of the
                `DEPLOYMENT.md § Where the deployment configuration lives`
                obligation *no host log may record a plan code — not the
                proxy's, not the service's*, on the ground that the proxy half
                is a deployment artefact no requirement may bind. SEC-07 was
                then retired whole. Is that ground sound?
Interpretation: **It is not, and the corpus owes the proxy half too. RD-017's
                ruling stands in everything else** — the service half, the
                citation order, and the reach of NFR-008 over everything the
                service process emits — and one statement of it is superseded,
                its ground for the exclusion. No filed record moves. The
                exclusion rested on deployment artefacts being outside what a
                requirement may bind, and this corpus falsifies that three
                files away: NFR-004's second acceptance criterion binds the
                deployment configuration directly, citing that same
                `DEPLOYMENT.md` section, and does so while the artefact does
                not yet exist — which is the precedent for naming an artefact
                without creating it. The proxy half also fails **by default**
                rather than by commission, which makes it the more urgent of
                the two: a stock reverse proxy logs the request target, and
                the plan code travels in it, so the obligation is breached by
                installing the component and writing nothing. NFR-015 carries
                it, on RD-017's own citation order.
                **SEC-07 is closed whole by NFR-008 and NFR-015 together**,
                and the ledger says so rather than crediting one record with
                both halves.
Rung:           4 — existing requirements, decisive. NFR-004 is the filed
                counter-example to the premise RD-017 reasoned from, and one
                filed record binding a `deploy/` artefact settles whether the
                corpus may. 6 corroborates: recording an obligation the
                documents already carry is filing, not new scope, and
                `DEPLOYMENT.md` states this one in terms.
Affects:        NFR-015, which carries the proxy half. NFR-008, unchanged.
                RD-017, superseded in the one statement named above. The
                ledger entry crediting SEC-07 as closed by RD-017 alone.
```

## RD-031 — How may a retrieval attempt be recorded, given the code may not be?

```
Date:           2026-08-28
Question:       NFR-012 obliges that **every** retrieval attempt is counted
                whether or not the plan code it names exists, and NFR-008
                forbids the plan code appearing in any log the service
                process emits. Nothing says what identifies an attempt in the
                record that counting requires. Raised by
                `@linus-security-critic`.
Interpretation: **An attempt is identified by a value from which the plan code
                cannot be recovered, and never by the code itself.** The two
                filed records leave an implementer with attempts that must be
                recorded and a code that may not appear, and with nothing
                between them the obvious implementation keys the limiter and
                any audit trail on the code — which reproduces exactly the
                disclosure NFR-008 exists to prevent, in a store nobody
                thinks of as a log. **The obligation is the property and never
                a mechanism**: no hash, algorithm, length or scheme is named,
                both because naming one is an `Appropriate` reject and because
                `Architecture.md § What is unproven` records the code's own
                parameters at its tenth item as a security decision belonging
                to review, which a mechanism chosen here would pre-empt from
                the wrong side.
Rung:           2 — architecture constraints, decisive.
                `Architecture.md § Personal data` states that the code is the
                plan's sole credential and that the plan holds a dwelling
                coordinate, which is the whole of the argument: a credential
                recorded in full is disclosed wherever it is recorded. 4
                corroborates — NFR-008 and NFR-012 are the two filed records
                whose seam this closes.
Affects:        NFR-016, which carries it. NFR-008 and NFR-012, unchanged.
```

## RD-032 — Where does the per-caller retrieval rate land?

```
Date:           2026-08-28
Question:       NFR-012's criterion stands on a configured per-caller limit
                and window that no document in this repository states.
                RD-024 raised that as a gap rather than closing it, on the
                ground that inventing the figure was the only alternative.
                Was raising it the whole of what was owed?
Interpretation: **No — the batch had its own precedent two records earlier and
                did not carry it across.** NFR-010 and NFR-011 are exactly
                this shape: where a parameter is outstanding, one record
                obliges the property that does not depend on it and a second
                obliges that the ruling has somewhere to land — read from
                configuration carrying a documented origin per
                `CalculationSpecification.md § Conventions` rather than
                written inline. The rate is in the same position and takes the
                same treatment: NFR-017 obliges the landing site and **names
                no rate and no window**. RD-024's refusal to invent the figure
                was right and is untouched; what it missed is that refusing to
                state a value and refusing to say where it goes are different
                refusals, and only the first was owed. A limit chosen inline
                while the review is outstanding closes that decision silently,
                at the moment the throttle is first written and by whoever
                writes it.

                **NFR-017 does not classify the constant either.** Whether a
                per-caller retrieval limit is a model constant belonging in
                `CalculationSpecification.md` or an enforcement parameter
                belonging with the deployment is settled by the same
                outstanding review that sets the value, and a record obliging
                only the landing site pre-empts neither. Put by
                `@requirements-nfr` on the revision pass and folded here
                rather than logged as an entry of its own: where a parameter
                lands and what kind of parameter it is are one question about
                one figure, and splitting them across two IDs would leave
                either readable without the other.
Rung:           4 — existing requirements, decisive. NFR-011 is the filed
                precedent and it is two records away in the same batch, so
                the reading is applied rather than derived. 6 corroborates:
                `CalculationSpecification.md § Conventions` already requires
                every constant to be configurable and to carry a documented
                origin, so obliging a home restates no decision.
Affects:        NFR-017, which carries it. NFR-012, unchanged. RD-024,
                extended rather than superseded — its ruling on the
                aggregation point and on counting every attempt stands.
```

## RD-033 — Does the Privacy category own what a hand-off carries out?

```
Date:           2026-08-28
Question:       A hand-off sends a portion of a stored plan to a third-party
                navigation application. Privacy's scope covers what a stored
                plan holds, what the system declines to hold, and the
                retention and access controls over it — so egress falls
                between the category's two halves and nothing in the corpus
                bounds what a hand-off may carry. Bound it, or scope egress
                out and name where it lands?
Interpretation: **Bound it, in Privacy, and widen the scope line to say so.**
                Scoping egress out would name a home that does not exist:
                `Hand-off and dispatch` owns the mechanics of delivering a
                portion, and a control on what may leave is a privacy control
                by the same reasoning that puts a prohibition on logging a
                credential there rather than in `Observability`. The bound is
                **derived and not invented**: NFR-009 keeps the Turf username
                out of the *stored payload* only, and a hand-off is composed
                at dispatch time from live session state — which holds the
                username, as NFR-009's own condition states and as
                `Architecture.md § The user's held zones are already known`
                requires for the player-data call. It can therefore reach the
                target without ever having been stored, and NFR-009 is silent
                by its own scope rather than by oversight.
                `Architecture.md § Persistence and cross-device transfer`
                recommends keeping the username out and
                `SPECIFICATION.md § No accounts` is the posture behind it, so
                the obligation is filed rather than authored. NFR-018 bounds a
                hand-off to the dispatched portion's stops and its terminal
                points, and enumerates nothing the documents do not carry.
Rung:           2 — architecture constraints, decisive on the username, that
                section stating the treatment and its reason. 4 decides the
                category: NFR-008 sits in Privacy on the same distinction the
                scope line already draws against `Observability`, and this is
                that distinction applied to data leaving rather than data
                written. 7 bounds the record — what the hand-off needs is the
                narrowest bound that does not break the feature.
Affects:        NFR-018, which carries it. The `Privacy` scope line in
                `privacy.md` and its entry on the category register in
                `README.md`, widened to name egress. NFR-009, unchanged.
```

## RD-034 — Where does FR-110's sizing stop, and what governs a portion after a refusal?

```
Date:           2026-08-28
Question:       Two defects on one record. FR-110's statement branches on
                *fewer than that remain* while its criteria branch on more or
                fewer than the allowance admits, so the two disagree at
                exactly the allowance and neither covers it. And FR-112
                obliges a refused hand-off be attempted again carrying fewer
                stops, which FR-110 as written forbids on every attempt.
Interpretation: **The partition is by the portion's whole length, and FR-110
                governs the initial dispatch only.** A portion carries at most
                the intermediate-waypoint allowance in intermediates plus the
                one stop its destination slot holds, so the two branches
                divide at *more than that number remaining* against *that
                number or fewer remaining*, with no gap and no case deciding
                twice. And the sizing rule is the offer, not the outcome:
                FR-110 sizes the portion as first dispatched, FR-112 governs
                every attempt after a refusal, and the two stop contradicting
                each other the moment FR-110 says which attempt it binds.
                Read the other way — FR-110 binding every attempt — FR-112
                could never be satisfied at all, which is the test that
                decides it.
Rung:           3 — design intent, decisive on both halves.
                `DESIGN.md § Dispatching stop by stop` sizes a portion at as
                many consecutive stops as the target accepts and states the
                destination-slot arithmetic in the same breath, and it names
                the graceful degradation as what happens **when a hand-off is
                rejected**, which is the qualification FR-110 was missing. 1
                was checked: `SPECIFICATION.md § The waypoint limit problem`
                fixes the allowance's scope and says nothing about retries.
Affects:        FR-110. FR-112, unchanged. FR-111, whose destination-slot
                obligation the partition is written against.
```

## RD-035 — Does FR-103's indistinguishability reach the time a response takes?

```
Date:           2026-08-28
Question:       FR-103 obliges an expired plan code and an unrecognised one
                produce the same explanation, and its own `Risk` names two
                distinguishable responses as an enumeration oracle against
                objects holding a dwelling coordinate. A response
                distinguishable by how long it takes is distinguishable.
                Raised by `@linus-security-critic`.
Interpretation: **The two are one outcome of one query, so there is no second
                branch to time, and FR-103 records that rather than acquiring
                a timing bound.**
                `Architecture.md § The queries the schema exists to serve`
                puts expiry inside the lookup predicate, so an expired plan
                and a code that was never issued are both the zero-row result
                of the same statement — the service cannot tell them apart
                either, which is what makes the indistinguishability
                structural rather than a discipline someone must maintain.
                **No timing threshold is stated**, and the alternative was
                rejected on the rule against fabricated metrics: any figure
                standing in for *not distinguishable by duration* would have
                been picked here, and `CalculationSpecification.md` holds no
                threshold this criterion could have been written against.
                The criteria state the shared outcome; the argument sits in
                `Rationale` so a later agent cannot split the two paths
                without meeting it.
Rung:           2 — architecture constraints, decisive. The shared predicate
                is a stated property of the query the schema exists to serve,
                not a property this record has to oblige into existence. 6
                corroborates on the refusal to invent a figure,
                `docs/README.md § Conventions` putting every threshold in one
                document that holds none for this.
Affects:        FR-103. NFR-012, which bounds the same path from the other
                side and is unchanged.
```

## RD-036 — Does FR-101's on-demand reveal oblige the code be absent by default?

```
Date:           2026-08-28
Question:       FR-101 makes a stored plan's plan code available from its list
                entry, and `@linus-security-critic` raised that the record
                does not match the posture it cites. Two readings discharge
                that finding: a reveal merely has to exist, or no entry
                carries a code until a reveal is asked for. Which does the
                record oblige? Raised as `SEC-135-09` on PR #135 and put by
                `@requirements-fr` on this revision pass, rather than found at
                filing.
Interpretation: **Absent by default, and a second criterion carries it.** The
                weaker reading is no posture at all: a reveal offered beside a
                code already on screen satisfies the words while leaving the
                credential displayed in exactly the case the cited section
                says has no need of it.
                `Architecture.md § Persistence and cross-device transfer`
                states the posture positively — the code is held locally and
                the user meets it only when they want the plan elsewhere — and
                `Architecture.md § Personal data` names that code the sole
                credential for an object holding a dwelling coordinate, and an
                enumeration target. A list printing one code against every
                entry therefore puts every credential the device holds on
                screen at once, which is the aggregation the record was raised
                against and which neither reading of the words would have
                flagged. **No mechanism for the reveal is named**: what is
                obliged is that no entry carries a code until one is
                requested, and how a reader asks for it is interface design
                that `DESIGN.md § Returning to a stored plan` has not settled
                and this entry does not settle for it.
Rung:           2 — architecture constraints, decisive. The cited section
                states the posture as what the usual case requires, so the
                reading is applied rather than inferred from a consequence. 1
                was checked and reaches nothing:
                `SPECIFICATION.md § No accounts` establishes that the code is
                the only credential and says nothing about when it is shown. 7
                corroborates — of the two readings, absent-by-default is the
                conservative one, and it is the one whose failure mode is a
                reader pressing one more control rather than a credential
                disclosed to whoever is standing behind them.
Affects:        FR-101, which carries it in a criterion of its own. FR-100 and
                NFR-012, unchanged — this record makes a code available and
                never obliges that a presentation of it is served.
                `SEC-135-09` on PR #135, which it closes.
```

## RD-037 — What does a reopened plan's re-check do when it cannot complete?

```
Date:           2026-08-28
Decided-by:     the Owner, ratified on PR #135 and relayed by
                `@engineering-lead`. Two comments carry the two halves of the
                `SAFE-02` ruling and both are cited because neither is the
                whole of it: `#issuecomment-5457129534` settled adverse,
                favourable and unchanged, and `#issuecomment-5457353215`
                settled this branch. This entry records a ruling made
                elsewhere; it is not a ladder resolution, and
                `§ Entry format` states the variant it takes. It is the
                second entry in this log to carry this field, after RD-027.
Question:       FR-105 opens a stored plan with a third party down, so the
                re-evaluation RD-027 obliges on each reopening may be unable
                to complete — the zone data unreachable, or the copy the
                system holds too stale to be authoritative. RD-027 settled
                adverse, favourable and unchanged and does not reach that
                fourth case. What does the system do when the re-check cannot
                run? Escalated on 28 August 2026 after `@requirements-fr`
                declined to invent it; the three-case framing was
                `@engineering-lead`'s, and the gap was in the framing rather
                than in the lane's work.
Interpretation: **The stored plan is presented, the user is told the access
                classification could not be re-verified, and the stops it
                could not be re-verified for are named.** The driver then
                decides whether to drive it. The plan is neither withheld nor
                discarded. **The telling is distinct from the adverse-change
                telling** — different cause, different remedy — and the
                ruling directs that the two are not folded into one
                criterion. Withholding was refused as contradicting FR-105
                outright, trading a disclosed risk for a guaranteed outage,
                a driver at a roadside who cannot open their plan being a
                worse failure than one told their plan is unverified.
                Serving it silently was refused as the hazard
                `@safety-sentinel` blocked this batch over: a driver cannot
                tell *verified current* from *never checked*, so **unverified
                is reported as unverified**.
Rung:           n/a — Owner ruling, and no rung is claimed. The ladder was
                run as far as it reaches and stopped short.
                `SPECIFICATION.md § Reconciling this with the absolute ceiling`
                states at rung 1 that a safety check which cannot be evaluated
                fails and never passes by default, naming
                `SPECIFICATION.md § Enforceable exclusions` as the posture's
                home; that refuses silence, but it does not say what is said
                instead, and no document states what a driver is told about a
                classification that could not be re-checked. RD-027's own
                ladder work is not repeated here.
Affects:        FR-117, which gains a fourth acceptance criterion for the
                incompletable re-check and whose second criterion is narrowed
                to a re-evaluation that completed. Unnarrowed, that criterion
                obliged **no telling** where the re-evaluation *found*
                nothing, so a re-check that never ran satisfied both its
                conjuncts vacuously and the record obliged silence in exactly
                this branch — the second vacuous-antecedent defect this
                corpus has recorded, after FR-076's first criterion at batch
                5, and the first found by a reviewer rather than by the
                set-level pass. FR-105, which makes the branch reachable and
                enters FR-117's `Depends-on`. RD-027, whose three branches
                stand unchanged. `SAFE-05`, `SAFE-06` and `SAFE-07` on
                PR #135, which it closes.
```

## RD-038 — Does RD-029's bound mean the absolute limb alone, or both of NFR-013's clocks?

```
Date:           2026-08-28
Question:       RD-029 ruled that FR-094's reopen guarantee is bounded by the
                retention bound NFR-013 sets, and argued it throughout as a
                *ceiling*. NFR-013 is conjunctive as authored: a rolling limit
                measured from the most recent retrieval, and an absolute limit
                measured from creation. Does RD-029's bound therefore mean the
                absolute limb alone, which is the only one its reasoning
                names? Raised as `DOC-10` on PR #135 cycle 2 by
                `@docs-reviewer`.
Interpretation: **Both limbs, whichever falls first.** RD-029's ruling stands
                entirely — the reopen guarantee is bounded by the retention
                bound NFR-013 sets, and FR-094 cites that bound rather than
                restating either interval. What this entry supersedes is the
                single statement inside RD-029's `Rung` field that reads the
                bound as the ceiling its cited section creates: that section
                states two clocks and says outright that they are
                independent, and NFR-013 carries both conjunctively with an
                acceptance criterion measuring each. A stored plan therefore
                leaves the store on whichever clock expires first, and
                FR-094's deferral of what the user meets there widens to
                either. `§ Entry format` forbids repairing an entry in place,
                so this is the compliant form of that repair, on RD-030's
                precedent; it is the third supersession this log has
                recorded, and like RD-030 it supersedes a statement rather
                than a decision.
Rung:           2 — architecture constraints, decisive.
                `Architecture.md § Persistence and cross-device transfer`
                states both clocks and states that they are independent, so
                the reading is applied rather than inferred from a
                consequence. 4 corroborates: NFR-013 is conjunctive as
                authored and each limb carries its own criterion. 1 was
                checked and reaches nothing —
                `SPECIFICATION.md § Route persistence` requires survival past
                a session and states no bound at all.
Affects:        RD-029, one statement of which is superseded and whose ruling
                stands. FR-094, whose `Rationale` now defers what the user
                meets to whichever clock falls first. NFR-013 and NFR-014,
                unchanged. FR-096, FR-097, FR-106 and FR-116, which read
                against RD-029 and are untouched by the widening. `DOC-10` on
                PR #135, whose record half is FR-094's repair.
```

## RD-039 — Does the hand-off's disclosure duty reach a stop the system itself omits?

```
Date:           2026-09-06
Question:       FR-118's third criterion refuses the zone's coordinate for a
                Turf stop carrying no established stopping position, and what
                is dispatched for that stop instead is deferred to the batch
                that decides acceptance from the reserve pool. Nothing then
                obliges that the user learns the stop is not dispatched, so a
                stop they accepted during review can leave the hand-off
                silently. Is the disclosure owed now, or does it wait on the
                deferred treatment? Raised as `SAFE-11` by `@safety-sentinel`
                on PR #135 cycle 3.
Interpretation: **It is owed now, and it does not wait.** A Turf stop the
                hand-off does not dispatch is named to the user before the
                hand-off is made. This entry settles the telling and nothing
                else: what is dispatched for that stop instead stays deferred,
                and the telling presupposes no answer to it — it holds
                unchanged whichever way that ruling falls, and where the
                ruling removes the case the telling simply never fires. FR-118
                carries it as a statement limb and a fourth acceptance
                criterion rather than as a record of its own, because a
                refusal that produces no observable behaviour is not a
                testable obligation: without the telling, the record obliges
                the system to drop an accepted stop quietly.
Rung:           1 — explicit specification, decisive.
                `SPECIFICATION.md § Waypoints may be dropped without warning`
                states the duty on the hand-off in its own words — the user is
                told what the dispatch may drop, before they hand off — and
                grounds it in the stance
                `SPECIFICATION.md § Confidence and uncertainty` sets, that
                material uncertainty is communicated rather than presented as
                a result more complete than the system can vouch for. That
                section's own case is the target dropping what the hand-off
                carries, which FR-113 discharges, so whether the duty reaches
                a stop the system itself omits is the reading settled here —
                and the same document settles it twice on the very path that
                produces such a stop:
                `SPECIFICATION.md § Reconciling this with the absolute ceiling`
                refuses an acceptance *with a plain statement of why*, and
                where the bound is unset offers no reserve candidates *and
                says so*. A silent refusal is nowhere that path's posture. 4
                corroborates: FR-113 already obliges the telling for the drop
                the system cannot control, so leaving undisclosed the drop it
                does control would say least about the failure it can actually
                see. 7 was not reached and is not claimed.
Affects:        FR-118, which carries it in a statement limb, a fourth
                acceptance criterion, a `Verification` case and its
                `Volatility`, and whose deferral of what is dispatched for
                such a stop stands unchanged. FR-113, unchanged — it discloses
                that the target may drop the stops the hand-off carries, and
                this reaches a stop the hand-off does not carry, so the two
                never describe the same stop. RD-002, which routes a candidate
                with no established stopping position to uncertain and so
                makes the case reachable, and RD-028, which decides the point
                dispatched and not what is said about a stop with none — both
                unchanged. `SAFE-11` on PR #135, whose disclosure limb it
                closes; that finding's sequencing limb is
                `@engineering-lead`'s and is untouched here.
```

## RD-040 — Does NFR-013 carry a criterion per limb, as RD-038's corroboration states?

```
Date:           2026-09-06
Question:       RD-038's `Rung` corroborates its reading at rung 4 with the
                statement that NFR-013 is conjunctive as authored *and each
                limb carries its own criterion*. NFR-013's `Acceptance` holds
                two criteria: one measuring a stored plan's scheduled expiry,
                and one measuring attempts to move that plan's creation time
                or absolute expiry. Does either limb carry a criterion of its
                own? Raised as `DOC-12` on PR #135 cycle 3 by
                `@docs-reviewer`.
Interpretation: **No limb carries a criterion of its own, and that half of the
                corroboration is superseded.** RD-038's ruling stands entirely
                and its decisive rung is untouched. What survives at rung 4 is
                that NFR-013 is conjunctive as authored: its statement obliges
                both limits, and its first criterion's threshold names both,
                so a stored plan breaching either limb fails that criterion.
                What does not survive is *each limb carries its own criterion*
                — the first criterion measures the scheduled expiry against
                both limits together, and the second measures attempts to move
                the absolute limit rather than the rolling one, so neither
                limb has a criterion to itself. The correction narrows what
                the corroboration may be cited for and changes nothing it was
                cited to support. `§ Entry format` forbids repairing an entry
                in place, so this is the compliant form of that repair, on
                RD-038's own precedent; it is the fourth supersession this log
                has recorded, and like the three before it, it supersedes a
                statement rather than a decision.
Rung:           4 — existing requirements, decisive, and the question is
                settled by inspection rather than by reading. NFR-013's own
                `Acceptance` block is the artefact: it holds two criteria, the
                first measuring a stored plan's scheduled expiry against the
                absolute limit from creation and the rolling limit from the
                most recent retrieval together, the second measuring attempts
                that succeed in moving that plan's creation time or absolute
                expiry. Neither is a limb's criterion. No other rung is
                reached or claimed: nothing outside the record decides how the
                record's own criteria are laid out.
Affects:        RD-038, one statement of which is superseded and whose ruling,
                decisive rung 2 and `Affects` all stand — rung 2 rests on
                `Architecture.md § Persistence and cross-device transfer`
                stating both clocks and stating that they are independent, and
                verifies without the corroboration. NFR-013 and NFR-014,
                unchanged; the misdescription was of NFR-013's criteria and
                not in them. FR-094, unchanged.
                `README.md § ID allocation ledger`, whose account of the `C.3`
                rejection repeats the same statement as one of three recorded
                grounds and is corrected in this same diff. `DOC-12` on PR
                #135, which it closes.
```

## RD-041 — Does a zone-feed item for an id the copy already holds update that row?

```
Date:           2026-10-20
Question:       The Owner's zone-sync decision on #20
                (`#issuecomment-6279336314`) has the zone feed supply new
                zones. A feed item can name an id the local synced copy
                already holds — a zone re-dated under its own id, or an item
                the feed repeats. Is such an item ignored, or does it update
                the row?
Interpretation: **It updates the row, through the same change-only merge the
                all-zones path uses.** An item whose values match the stored
                row changes nothing; one whose values differ replaces them.
                FR-121's second criterion carries it.
Rung:           4 — existing requirements, decisive. FR-035 binds the value a
                refresh stores for a zone whether or not the copy already
                holds it, and the feed ingest writes the same copy. Rung 5
                agrees: the merge under
                `Architecture.md § The sync write path` is the copy's one
                write path.
Affects:        FR-121; #232.
```

## RD-042 — What makes a zone-feed item one the copy cannot store?

```
Date:           2026-10-20
Question:       #232 obliges that a feed item which cannot be stored is
                recorded and never guessed. Which items are those: only an
                item missing a field, or also one carrying a value the copy
                would refuse?
Interpretation: **An item is unstorable when its zone lacks a field the zone
                table holds as non-nullable, or carries a value the per-row
                assertions under `Architecture.md § The sync write path`
                refuse** — a coordinate out of range, or a `dateCreated` later
                than the run's start. An item lacking only `type`,
                `region.country` or `region.area` is stored:
                `Architecture.md § The zone table` holds the columns they fill
                — `type_id`, `region_country`, `area_id`, `area_name` —
                nullable. The whole-response assertions, the row-count floor
                among them, are the all-zones path's and do not apply to a
                feed batch. A batch naming one id twice stores it once, from
                the item with the later feed time.
Rung:           2 — architecture constraints, decisive.
                `Architecture.md § The zone table` fixes which columns are
                non-nullable and `Architecture.md § The sync write path` fixes
                the per-row assertions. Rung 5 agrees: the all-zones mapping
                in `service/internal/zonesync/ingest.go` requires the same
                set. The later-item rule rests on rung 4: applied oldest
                first, by feed time, through FR-121's merge, the later item's
                values are the ones the row keeps.
Affects:        FR-122; #232.
```

## RD-043 — Does the latest feed time advance past an item recorded as unstorable?

```
Date:           2026-10-20
Question:       FR-120 asks each zone-feed request only for items newer than
                the latest feed time processed. When the newest item in a
                batch is recorded as unstorable under FR-122, does that time
                move past it?
Interpretation: **Yes.** The record is the trace. Holding the time back would
                re-read and re-record the same item on every request, and the
                item cannot change into one the copy can store. The monthly
                all-zones refresh carries every zone, so it recovers the
                zone.
Rung:           7 — the most conservative reasonable reading. No document
                decides it. Advancing loses nothing the monthly refresh does
                not restore, and the Owner's decision on #20 already accepts
                that a zone the feed misses waits for that refresh.
Affects:        FR-120; FR-122; #232.
```

## RD-044 — When is the month's all-zones refresh due, across restarts, failures and an empty copy?

```
Date:           2026-10-20
Question:       The Owner's decision on #20 moves the all-zones refresh to a
                monthly calendar instant, and #233 obliges that a restart
                neither skip nor double the month's run. What makes the run
                due, after a failed attempt and against an empty copy?
Interpretation: **The run is due exactly when the most recent monthly instant
                at or before now has passed and no all-zones refresh has
                completed since it.** Completed means a run recorded as
                successful. A failed or refused attempt is retried as soon as
                NFR-001 permits, and a zone-feed run never counts. So a
                restart after the month's completed run issues nothing, a
                process that was down at the instant runs when it starts, and
                an empty copy fills at once instead of waiting a month. The
                instant is read in the time zone RD-046 records.
Rung:           5 — existing system behaviour, decisive. The scheduler gates
                on the run recorded in the store and never on process lifetime
                (`untilDue` in `service/internal/zonesync/scheduler.go`), the
                rule `DEPLOYMENT.md` states for a sync that must survive a
                restart. Rung 4 corroborates the empty-copy branch: FR-033
                plans no journey where no copy is held.
Affects:        FR-123; FR-124; #233.
```

## RD-045 — Does FR-026 bind the zone-feed ingest?

```
Date:           2026-10-20
Question:       FR-026's acceptance named the ingest mapping for the all-zones
                response, then the copy's only writer. The zone feed now
                writes the copy too, and a live zone-feed sample of
                20 October 2026 carried `dateLastTaken` on every item. Does
                FR-026 reach the feed's mapping?
Interpretation: **Yes.** The statement binds the copy and not a writer, so the
                acceptance is widened to every ingest mapping that writes the
                copy, and #232 resolves FR-026 alongside #29.
Rung:           4 — existing requirements, decisive: FR-026's own statement.
Affects:        FR-026; #232. #29's schema half stands unchanged.
```

## RD-046 — In what time zone is the monthly all-zones instant read?

```
Date:           2026-10-20
Decided-by:     the Owner, answering question 1 of
                https://github.com/Caisesiume/TurfGPS/issues/20#issuecomment-6279590639
                in
                https://github.com/Caisesiume/TurfGPS/issues/20#issuecomment-6279805746,
                relayed by `@engineering-lead`. This entry records a ruling
                made elsewhere; it is not a ladder resolution.
Question:       The Owner's zone-sync decision on #20 sets the monthly
                all-zones instant as a day and a time of day. No document
                names the time zone it is read in. Which is it?
Interpretation: **A named zone, Europe/Stockholm, and never a fixed offset**,
                so the instant keeps its local wall-clock time on either side
                of a daylight-saving change. The ruling, verbatim: 'The
                monthly full sync runs on the first Sunday at 16:00
                **Europe/Stockholm**.' The records cite the instant and its
                zone under `Architecture.md § Retrieving zones` and restate
                neither.
Rung:           n/a — Owner ruling, and no rung is claimed. Rungs 1 to 3 are
                silent on the zone. Rung 5 offered a data point and no more:
                live `/v5/rounds` starts fall on first Sundays at 12:00
                Stockholm time, which the question carried as its
                recommendation. Whose clock the schedule keeps is product
                intent no document defines, so the escalation was owed.
Affects:        FR-123, whose statement now reads the instant in the recorded
                zone and whose first criterion pins the daylight-saving case;
                FR-124 through FR-123's instant; RD-044. `Architecture.md`
                carries it through the approved amendment.
```

## RD-047 — What does the staleness bound measure once the all-zones refresh is monthly?

```
Date:           2026-10-20
Decided-by:     the Owner, answering question 2 of
                https://github.com/Caisesiume/TurfGPS/issues/20#issuecomment-6279590639
                in
                https://github.com/Caisesiume/TurfGPS/issues/20#issuecomment-6279805746,
                relayed by `@engineering-lead`. This entry records a ruling
                made elsewhere, with one edge the ruling leaves open decided
                on the ladder below.
Question:       `Architecture.md § Retrieving zones` tolerates a copy stale
                by up to a bound written when the all-zones refresh ran within
                the hour, and FR-024, FR-033, FR-034 and FR-116 cite it.
                Measured against a monthly refresh, every result would read
                stale. What does the bound measure?
Interpretation: **The time since the last successful zone-feed run.** The
                ruling, verbatim: 'The staleness bound measures the time since
                the **last successful feed run**; a copy is stale after one
                hour without one.' The monthly all-zones refresh is current by
                design, and its age never makes a copy stale. A run is
                successful when its request returned and its batch was
                ingested, an empty batch and one with items recorded under
                FR-122 included; a failed request or a refused write is not.
                **A copy with no successful feed run recorded is stale beyond
                the bound**, a fresh all-zones fill included. The records cite
                the bound and restate it nowhere.
Rung:           n/a for the measure — Owner ruling. Rung 2 named the bound
                and not what it measures once the schedule it was written
                against was gone, so no rung reached it. The two edges rest on
                the ladder. Success: rung 5, the outcome every sync run
                already records in `sync_run.outcome`
                (`service/internal/zonesync/run.go`), which a feed run joins.
                No run recorded: rung 7, the ruling's literal text and the
                conservative reading — a marking present a few
                minutes too long costs a line of disclosure, a marking wrongly
                absent is the silent failure FR-034 exists to prevent, and
                FR-033 plans either way.
Affects:        FR-024, FR-033 and FR-034, whose criteria now measure the
                last successful zone-feed run and which now depend on FR-119;
                FR-116's `Volatility`; #33 and #35. `Architecture.md` carries
                it through the approved amendment.
```

## RD-048 — How wide is a route's corridor, and beyond which A→B time does it grow?

```
Date:           2026-10-20
Decided-by:     the Owner, answering question 4 of
                https://github.com/Caisesiume/TurfGPS/issues/20#issuecomment-6279590639
                in
                https://github.com/Caisesiume/TurfGPS/issues/20#issuecomment-6279805746
                and, on the two clarifications asked there,
                https://github.com/Caisesiume/TurfGPS/issues/20#issuecomment-6279845172,
                relayed by `@engineering-lead`. This entry records a ruling
                made elsewhere; it is not a ladder resolution.
Question:       `CalculationSpecification.md § Bounding the candidate set`
                derives the corridor half-width from the time allowance
                between a proposed floor and cap, while
                `Architecture.md § What is unproven` (item 7) says the
                half-width is chosen nowhere. Which governs, with which
                figures, and against which A→B time?
Interpretation: **A 1 km floor, a half-width growing with the user's available
                time beyond the A→B time, and a 50 km cap; the A→B time is the
                one TurfGPS's own routing engine returns, the one recorded
                under `Architecture.md § D3`, and never a third-party
                service's.** The Owner's words: '1km floor with a distance
                growing based of the users available time extra beyond the
                time it will take according to Google Maps from A to B',
                clarified as Valhalla and not Google Maps, with a 50 km cap.
                The reason for the wide cap, verbatim: 'It wouldn't be a large
                selection, since the routes will be prioritizing attribute
                zones, so there will be significantly less zones than the
                total number'. How fast the half-width grows between floor and
                cap is not ruled and stays the cited section's proposed
                default. The figures are amended into
                `CalculationSpecification.md § Bounding the candidate set` and
                `Architecture.md` under the Owner's approval, in the docs PR
                that carries the sync amendment; the records cite them and
                restate none.
Rung:           n/a — Owner ruling, and no rung is claimed. Rung 1 gave a
                derivation whose figures are proposed defaults, and rung 2
                said none is chosen: two product documents disagreeing is an
                escalation condition, and the cap is a business trade-off
                between call volume and the rare far zone.
Affects:        FR-063: its third criterion, `Volatility` and `Rationale`.
                FR-064 is untouched; its cap still bounds what reaches
                routing, which is what makes a 50 km corridor affordable.
```

## RD-049 — Does a zone-feed item ever change a row the copy already holds?

```
Date:           2026-10-21
Question:       RD-041 read a zone-feed item for an id the local synced copy
                already holds as a refresh of that row, through the
                change-only merge. A live read has since found its premise
                false: a feed item is the zone as it was created, not as it
                now stands. Does such an item change the held row?
Interpretation: **No. The zone feed adds only zones new to the copy and never
                changes a row the copy already holds.** An item whose id the
                copy holds is processed and not written, whatever its values.
                This supersedes RD-041 entire, which stays as provenance.
                Three neighbouring readings stand, restated so nobody reopens
                them. An item the copy cannot store is recorded under FR-122
                whether or not the copy holds its id, because that record
                traces the feed's shape and not the write. The latest feed
                time advances past an item for a held id as past any item
                processed (FR-120). A batch naming one id twice keeps the item
                with the later feed time (RD-042), now by that selection
                before the write: RD-042's closing clause reached the later
                item through FR-121's merge, and under this entry that merge
                no longer reaches a held id, so the clause is superseded and
                the rule rests on rung 7 — of two creation snapshots of one
                zone, the later is the nearer to the zone as it stands.
Rung:           2 — architecture constraints, decisive.
                `Architecture.md § Retrieving zones`, as amended in #236,
                records that an existing zone's coordinates refresh only at
                the monthly full sync "because the feed carries only new
                zones", and the Owner's decision on #20
                (`#issuecomment-6279336314`) takes new zones from the feed.
                The domain fact is verified, not inferred: the safety
                sentinel's live read of 20 October 2026 at 06:54Z on #238
                (`#issuecomment-6285244854`, finding S1) found zone 830403's
                feed item carrying 0 takeovers and a `dateLastTaken` of
                0002-12-02 where `POST /v5/zones` returned 1 takeover, taken
                2026-10-14T17:26. Rung 4, on which RD-041 rested, no longer
                reaches the feed: FR-035 binds the all-zones refresh, and a
                feed item is not one.
Affects:        FR-121: title, statement, `Verification`, second criterion,
                `Volatility`, `Risk` and `Rationale`; RD-041, superseded;
                RD-042, its closing clause superseded; #232's AC3 and notes,
                and its open PR #238, whose merge updates a held id under
                RD-041.
```

## RD-050 — Is a result marked when the all-zones refresh keeps failing?

```
Date:           2026-10-21
Decided-by:     the Owner, choosing option (a) of
                https://github.com/Caisesiume/TurfGPS/pull/236#issuecomment-6285421285
                in
                https://github.com/Caisesiume/TurfGPS/pull/236#issuecomment-6287429328,
                relayed by `@engineering-lead`. This entry records a ruling
                made elsewhere, with one edge the ruling leaves open decided
                on the ladder below.
Question:       The staleness bound counts zone-feed runs only (RD-047), and
                a zone the copy holds has its coordinate refreshed only by the
                monthly all-zones refresh (RD-049). When that refresh keeps
                failing, does anything mark a result built on coordinates
                ageing without limit, and how is a copy with no completed
                all-zones refresh on record read?
Interpretation: **A result is also marked when no all-zones refresh has
                completed within the full-sync bound recorded under
                `Architecture.md § Retrieving zones`, and that marking is
                FR-034's.** The ruling, verbatim: 'Coordinate age is accepted
                up to 35 days (first Sunday to first Sunday). Beyond **40 days
                without a successful full sync**, results are marked; that
                marking joins #35 (FR-034).' Completed means a run recorded as
                successful, as FR-123 reads it. **A copy with no completed
                all-zones refresh on record is beyond the bound**, never
                within it. The records cite the bound and restate it nowhere.
Rung:           n/a for the marking — Owner ruling, escalated because it
                answered a safety sentinel finding (#236, S2) and the margin
                is a business trade-off. The edge rests on rung 4: RD-047
                reads a copy with no feed run recorded as beyond its bound,
                and reading the second bound the same way keeps FR-034 one
                rule. Rung 7 agrees: an unknown age is never read as within
                (#236, safety sentinel finding N4, cycle 3,
                `#issuecomment-6296008171`).
Affects:        FR-034: title, statement, `Verification`, criteria,
                `Depends-on` (FR-123 added), `Risk` and `Rationale`; FR-116:
                statement, `Verification`, first and third criteria,
                `Volatility` and `Risk`, so a marking on the full-sync bound
                alone survives storage; #35's acceptance criteria.
```

## RD-051 — Is the private-and-access-restricted exclusion filed now, for driving legs?

```
Date:           2026-10-22
Decided-by:     the Owner, choosing option (a) of
                https://github.com/Caisesiume/TurfGPS/pull/246#issuecomment-6335566411
                in
                https://github.com/Caisesiume/TurfGPS/pull/246#issuecomment-6335709945,
                relayed by `@engineering-lead`. This entry records a ruling
                made elsewhere, with one edge the ruling leaves open decided
                on the ladder below.
Question:       The safety sentinel's verdict on #246
                (`#issuecomment-6335556064`, S1 and S2) found that the routing
                adapter admits ways and barriers the map data marks private or
                access-restricted, and that no record carries the member of
                `SPECIFICATION.md § Enforceable exclusions` forbidding it:
                `README.md` lists it as owed, and RD-005 deferred it to be
                decided together with the restricted-feature rule. Is it filed
                now, and does RD-005's pairing hold it back?
Interpretation: **Filed now, as FR-125, for driving legs, with its story #248
                at the top priority; every story that lets a client call
                `POST /journeys` is blocked by #248.** RD-005's *together or
                not at all* is superseded for this member: the section that
                sets the two side by side draws their boundary itself, this
                member's antecedent being a route passing through an area and
                never a stop at a position inside one, so FR-125 excludes no
                stop and decides nothing about a restricted stopping feature.
                The restricted-feature rule stays owed where RD-005 put it,
                covered meanwhile by reference through FR-092.
Rung:           n/a for the filing — Owner ruling, escalated because it
                answered a safety sentinel block. The edge rests on rung 1:
                `SPECIFICATION.md § What establishes a stopping position`
                states the boundary in its own words, "Its antecedent is a
                route passing through an area, not a stop at a position inside
                one".
Affects:        FR-125, new; RD-005, its pairing superseded for this member;
                the batch-5 debt list in `README.md`; #248, and #25's
                dependencies.
```

## RD-052 — Does FR-125 reach the stretch of a leg at its own start or end?

```
Date:           2026-10-22
Question:       A leg's start or end may lie on, or nearest to, a way marked
                private or access-restricted: a home on a private road, a
                user-chosen stop in a customers-only car park, an intermediate
                destination the routing engine places on a private road beside
                a public one. Is the stretch of the leg reaching that point
                bound by the exclusion, or is entering the marked area to
                reach the leg's own end not passage through it?
Interpretation: **Bound. No driving leg runs along a marked way or passes a
                marked barrier, its first and last stretch included.** The
                location itself is not excluded — FR-125 excludes no stop and
                no location a journey names — so a journey to it is still
                planned. Whether a leg whose end can be reached only through
                such an area ends short of it or is not produced is left open,
                both honouring the rule, and how far a leg's end may lie from
                its location is a tolerance no document gives, owed to #250
                from #246's critic finding N1 (`#issuecomment-6335653959`).
Rung:           7 — most conservative reasonable interpretation. Rung 1 states
                the member with no exception for a route's ends, and its
                sentence on a stop inside an area keeps the stop from being
                excluded, which FR-125 honours, without licensing a route into
                the area. A reading that lets a leg enter a marked area to
                reach its own end is the sentinel's second scenario on #246 —
                an intermediate destination placed on a private road — and
                would let a journey cross an area over two legs meeting at a
                point inside it.
Affects:        FR-125: second criterion and `Rationale`; #248's AC4 and AC5,
                and its soft edge to #250.
```

## RD-053 — Which markings are private or access-restricted for a driving leg?

```
Date:           2026-10-22
Question:       `SPECIFICATION.md § Enforceable exclusions` names the class —
                areas the map data marks as private or access-restricted — and
                no document spells it in the data. Which markings must
                FR-125's story exclude?
Interpretation: **Every marking that admits a car only for a class of user
                rather than the public, with a floor.** The floor is the set
                the safety sentinel's verdict on #246 (S1) found the routing
                engine admitting: ways tagged `private`, `destination`,
                `customers`, `delivery`, `permit`, `residents` or
                `restricted`, and gates and bollards tagged `private`. The full spelling —
                which keys govern a car, and which further values belong — is
                owed with the OSM-derived feature tables, and a spelling found
                wrong is corrected without narrowing the set. A marking that
                bars a car outright is FR-006's.
Rung:           1 — explicit specification, by the section's own pattern:
                `SPECIFICATION.md § The class limb does not rest on the speed limb`
                decides classes, defers their spellings to the feature tables,
                and rules that a spelling found wrong is corrected and the set
                never narrowed. Rung 7 keeps `destination` inside the floor:
                the verdict's source citations show the engine itself flagging
                the first six values of the floor's way list destination-only,
                a restriction on access by its own name, and `restricted`
                names one outright.
Affects:        FR-125: `Volatility`; #248's AC2.
```

## RD-054 — Does FR-125 reach an area marked only by an enclosing area feature?

```
Date:           2026-10-22
Question:       The map data can mark an area private or access-restricted on
                its ways, on a barrier at its entrance, or only on a feature
                enclosing it — a car park or compound drawn as an area whose
                own ways carry no marking. FR-125 reads the first two. Does it
                owe the third?
Interpretation: **Not FR-125; owed.** FR-125 reads the marking from the ways a
                leg runs along and the barriers across them. An area marked
                only by an enclosing area feature is recorded as owed in the
                batch-5 debt list in `README.md`, for a driving leg and a
                walking access path alike, its home the OSM-derived feature
                tables that `Architecture.md § Still owed by this document`
                records as undesigned: `Architecture.md § D4` places parking
                areas and access restrictions among the attributes routing
                engines do not expose, so those tables are the only surface
                that would hold such a feature.
Rung:           6 — established repository conventions: an obligation whose
                data surface does not yet exist is recorded as a debt with its
                home named rather than authored against nothing, as RD-005
                did.
Affects:        FR-125: `Rationale`; the batch-5 debt list in `README.md`.
```

## RD-055 — May a driving leg enter a private or access-restricted way to reach the journey's own ends?

```
Date:           2026-10-22
Decided-by:     the Owner, answering `@engineering-lead`'s question on RD-052
                in
                https://github.com/Caisesiume/TurfGPS/pull/251#issuecomment-6337037750,
                relayed by `@engineering-lead`. This entry records a ruling
                made elsewhere, with two edges the ruling leaves open decided
                on the ladder below.
Question:       RD-052 bound a leg's first and last stretch like the rest of
                it, so no leg ran along a way the map data marks private or
                access-restricted even to reach a home on a private road. May
                a driving leg enter such a way, or pass such a barrier, to
                reach a location the journey names, and which?
Interpretation: **Only to reach the origin or the destination the user
                entered; never in transit, and never at a stop the system
                chose.** The ruling, verbatim: "a driving leg **may enter a
                private or access-restricted way only to reach the origin or
                destination the user entered**. 'No route *through*' then
                means never in transit, and never at a stop the system chose
                (e.g. a Turf zone stop). A home on a private road is planned
                to the door." Read on the ladder, a leg may run along such
                ways, and pass such barriers, only in a run of them broken by
                no way not so marked with which it leaves the journey's origin
                or ends at the journey's destination; every other such way or
                barrier on a leg is in transit. So a barrier so marked with a
                way not so marked between it and the destination is in
                transit, and a leg to a home behind a gate marked private,
                along a driveway the map data does not mark, does not pass the
                gate. **The run is allowed at no other end: a stopping
                position is reached and left along no such way**, as RD-052
                had it, **and so is an intermediate destination**, which is
                outside the exception. Where either can be reached only
                through such an area, a leg ending short of it and no leg at
                all both honour FR-125, how far short being #250's, as RD-052
                left it. This supersedes RD-052 for the journey's origin and
                destination; RD-052 stands for every other end of a leg and
                stays as provenance.
Rung:           n/a for the exception — Owner ruling, asked by the lead on
                RD-052, which rested on rung 7 alone. The intermediate
                destination rests on rung 1:
                `SPECIFICATION.md § Primary use case` names the destination
                apart from the intermediate destinations, which with the
                origin and destination form the journey's required locations,
                so the ruling's "the origin or destination" does not name
                them. Rung 7 agrees: an intermediate destination is the one
                location a journey both reaches and leaves, so an exception
                there lets a journey cross a marked area over two legs meeting
                inside it — the sentinel's scenario on #246, an intermediate
                destination snapped onto a private road
                (`#issuecomment-6335556064`, S1). The run rests on rung 7:
                broken by no way not so marked, it is the narrowest reading of
                "to reach" that still plans a home on a private road to the
                door, since a marked stretch with such a way on each side of
                it cannot be told from a shortcut through the area by the ways
                and barriers the leg runs along.
Affects:        FR-125: statement, `Verification`, criteria (the second
                rewritten for the journey's own origin and destination, a
                third added for a stopping position and an intermediate
                destination), `Risk` and `Rationale`; RD-052, superseded for
                the journey's origin and destination; #248's narrative, AC1
                and AC3 (in transit), AC4 and AC5 (rewritten), AC6 (AC5
                renumbered), its notes, and the reason on its soft edge to
                #250.
```

## RD-056 — May a driving leg enter a private or access-restricted way to reach an intermediate destination?

```
Date:           2026-10-22
Decided-by:     the Owner, answering `@engineering-lead`'s question on
                RD-055's narrow reading in
                https://github.com/Caisesiume/TurfGPS/pull/251#issuecomment-6337282133,
                relayed by `@engineering-lead`. This entry records a ruling
                made elsewhere.
Question:       RD-055 let a driving leg enter a way marked private or
                access-restricted, or pass a barrier so marked, only to reach
                the journey's origin or its destination, and on the ladder
                held an intermediate destination outside that exception. May a
                leg reaching or leaving an intermediate destination the user
                entered run along such ways and pass such barriers on the same
                terms?
Interpretation: **Yes: every location the user entered — the journey's origin,
                its destination and each intermediate destination, together
                its required locations — may be reached over such ways and
                barriers; a stop the system chose and transit stay strictly
                excluded.** The ruling, verbatim: "**any location the user
                entered** (origin, destination, or an intermediate
                destination, #2) may be reached over a private or
                access-restricted way, because the user has a reason to be
                there. System-chosen stops (e.g. Turf zones) and transit stay
                strictly excluded." RD-055's run is kept and applied at every
                required location: a leg may run along such ways, and pass
                such barriers, only in a run of them broken by no way not so
                marked with which it leaves a required location or ends at
                one, and every other such way or barrier on a leg is in
                transit. An intermediate destination is left as well as
                reached, since the car driven to it drives on from it, so both
                legs meeting there take the run; a journey may therefore cross
                such an area over two legs meeting at an intermediate
                destination inside it, which the ruling accepts because the
                user has a reason to be there. **A stopping position is still
                reached and left along no such way**, as RD-052 had it; where
                one can be reached only through such an area, a leg ending
                short of it and no leg at all both honour FR-125, how far
                short being #250's. This supersedes RD-055's holding that an
                intermediate destination is outside the exception, with the
                rung-1 and rung-7 reasoning behind that holding; RD-055 stands
                for the origin, the destination and the run, and RD-052 for a
                stopping position.
Rung:           n/a — Owner ruling, asked by the lead on RD-055, whose
                exclusion of an intermediate destination rested on rung 1
                (`SPECIFICATION.md § Primary use case` names the destination
                apart from the intermediate destinations) and on rung 7. The
                ruling's own list names the intermediate destination, and the
                same section names the three together as the journey's
                required locations, which is the term FR-125 now uses for
                them. That an intermediate destination is left as well as
                reached rests on rung 1: the same section has the journey
                visit its required locations in order, so it goes on from
                every one of them but the destination.
Affects:        FR-125: statement, `Verification`, second and third criteria,
                `Risk` and `Rationale`; RD-055, superseded for an intermediate
                destination; #248's narrative, its definition of in transit,
                AC4 and AC5, its notes, and the reason on its soft edge to
                #250.
```

## RD-057 — How far along private or access-restricted ways may a leg run to reach a location the user entered?

```
Date:           2026-11-05
Decided-by:     the Owner, taking `@engineering-lead`'s recommendation on S1
                of the safety sentinel's verdict on PR #251
                (`#issuecomment-6337556214`), asked in
                `#issuecomment-6337566377`, in
                https://github.com/Caisesiume/TurfGPS/pull/251#issuecomment-6656403191,
                relayed by `@engineering-lead`. This entry records a ruling
                made elsewhere, with two edges the ruling leaves open decided
                on the ladder below.
Question:       RD-055 and RD-056 let a driving leg run along ways the map
                data marks private or access-restricted, and pass barriers so
                marked, in a run of them broken by no way not so marked with
                which it leaves one of the journey's required locations or
                ends at one. The sentinel found the run unbounded: a home on a
                private road whose marked network continues through an estate
                to a second public road is left by the far side when that is
                quicker, and a leg from that home to a stopping position on
                the same run is a leg along marked ways that nothing tests.
                How far may the run go?
Interpretation: **The run joins the location to the first way not so marked,
                never ends at a stopping position, and carries no more marked
                travel than the least that joins the two.** The ruling,
                verbatim: "the run joins the location to the first way not so
                marked, never ends at a stopping position, and carries no more
                marked travel than the least that joins the two. One criterion
                for each". FR-126 carries the run, each bound one criterion,
                and FR-125 refers its exception to FR-126. Read on the ladder,
                the first way not so marked is the one the least marked travel
                from the location reaches, and that travel is measured as
                length along such ways and past such barriers; where several
                runs tie at the least, any of them is admitted. In the same
                comment the Owner accepted, as N1 of the same verdict, that a
                home behind a gate marked private, on a driveway the map data
                does not mark, is not planned to the door: the location lies
                on a way not so marked, so its run is empty and the gate is in
                transit, as RD-055 had it. This supersedes the run of RD-055
                and RD-056, "broken by no way not so marked", and RD-056's
                holding that a journey may cross such an area over two legs
                meeting at an intermediate destination inside it, each of
                those legs now taking the least run. RD-056 stands for which
                locations take a run, and RD-052 for a stopping position, as
                RD-058 amends it.
Rung:           n/a for the bound — Owner ruling, asked by the lead on the
                sentinel's S1, the run it replaces having rested on rung 7.
                Both edges rest on rung 7, most conservative reasonable
                interpretation. Read as the first way not so marked along
                whichever run the leg happens to take, the third bound
                measures each run against itself and the far exit of the
                sentinel's scenario passes it; read as the one the least
                marked travel reaches, the far exit fails, which is the
                scenario the ruling adopts the remedy against. Length is the
                measure a fast road through the area cannot shorten, so a
                longer run is never the least because it is quicker.
Affects:        FR-125: statement, `Verification`, criteria, `Depends-on`,
                `Risk` and `Rationale`; FR-126, new; RD-055 and RD-056, their
                run superseded; #248's definition of in transit, its criteria
                for a location the user entered, and its notes.
```

## RD-058 — When does a leg ending short of a stopping position honour the exclusion?

```
Date:           2026-11-05
Decided-by:     the Owner, taking `@engineering-lead`'s recommendation on S2
                of the safety sentinel's verdict on PR #251
                (`#issuecomment-6337556214`), asked in
                `#issuecomment-6337566377`, in
                https://github.com/Caisesiume/TurfGPS/pull/251#issuecomment-6656403191,
                relayed by `@engineering-lead`. This entry records a ruling
                made elsewhere, with one edge the ruling leaves open decided
                on the ladder below.
Question:       RD-052, RD-055 and RD-056 held that where a stopping position
                can be reached only through an area the map data marks private
                or access-restricted, a leg ending short of it and no leg at
                all both honour FR-125, how far short being #250's. The
                sentinel found the short end unchecked for a marking: an
                unrestricted parking area 40 m behind a gate marked private is
                established, its leg ends at the gate inside #250's tolerance,
                and the stop is served. When does ending short honour the
                rule?
Interpretation: **Only where no way or barrier so marked lies between the
                leg's end and the stopping position; otherwise there is no leg
                and the stop is not served.** The ruling, verbatim: "ending
                short honours FR-125 only where no marked way or barrier lies
                between the leg's end and the position. Otherwise there is no
                leg and the stop is not served". FR-127 carries it, and it
                holds whoever chose the stop, a stopping position being
                outside the exception whoever chose it (RD-052, which RD-055
                and RD-056 left standing for every stopping position). Read on
                the ladder, a way or barrier lies between the leg's end and
                the position where it lies on a drivable connection joining
                the two. How far short a leg may end stays #250's. This
                supersedes the holding of RD-052, RD-055 and RD-056 that a leg
                ending short and no leg both honour FR-125 wherever the
                position can be reached only through such an area.
Rung:           n/a for the rule — Owner ruling, asked by the lead on the
                sentinel's S2, the holding it replaces having rested on rung
                7. The reading of "between" rests on rung 7, most conservative
                reasonable interpretation: the driver closes the gap by
                driving it, so any drivable connection across it is one they
                may take, and a marking on it is a marking on the stop's
                approach whichever the plan drew.
Affects:        FR-127, new; FR-125's `Rationale`; RD-052, RD-055 and RD-056,
                their ending-short holding superseded; #248's criteria for a
                stopping position, its notes and the reason on its soft edge
                to #250.
```

## RD-059 — Which keys and which barriers does the floor of markings take?

```
Date:           2026-11-05
Question:       RD-053's floor named seven way values — `private`,
                `destination`, `customers`, `delivery`, `permit`, `residents`
                and `restricted` — and for barriers gates and bollards tagged
                `private`, naming no key. The safety sentinel's verdict on PR
                #251 (S3, `#issuecomment-6337556214`) cites the routing engine
                flagging a barrier private for six of those values read on
                `access` or `motor_vehicle`, counting `lift_gate`,
                `swing_gate` and `sliding_beam` as gates, giving a barrier
                tagged `restricted` no flag at all, and reading ways on
                `access`, `motor_vehicle`, `motorcar` and `vehicle`. A build
                refusing only a gate or bollard tagged `access=private` passes
                every criterion while a residents-only lift gate or a road
                tagged `motor_vehicle=private` is driven in transit. Does the
                floor take them?
Interpretation: **Yes. The floor is the seven values on any of the keys
                `access`, `vehicle`, `motor_vehicle` and `motorcar`, for a way
                and for a barrier alike, and a barrier of any kind, the floor
                naming `gate`, `lift_gate`, `swing_gate`, `sliding_beam` and
                `bollard`.** `@engineering-lead` made this correction on the
                ladder in `#issuecomment-6337566377`, and the Owner left it
                there as needing no question in `#issuecomment-6656403191`. In
                the same comment the Owner accepted, as N1 of the verdict,
                that `destination` counts, which RD-053 had kept in the floor
                on rung 7. RD-053 stands for the class, for the spelling being
                owed with the OSM-derived feature tables, for a spelling found
                wrong never narrowing the set, and for a marking that bars a
                car outright being FR-006's; its floor is superseded here.
Rung:           7 — most conservative reasonable interpretation, on the engine
                evidence the verdict cites: a floor narrower than what the
                engine admits lets a build pass every criterion with the
                admitted markings still driven, and a barrier the engine does
                not flag is the one an implementation leaning on the engine
                misses.
Affects:        FR-125's `Volatility`, and by reference FR-126, FR-127 and
                FR-128; RD-053, its floor superseded; #248's definition of a
                marking, its criteria for a marked way and a marked barrier,
                and its notes.
```

## RD-060 — Is an area marked only on an enclosing area feature filed now, with a story gating `POST /journeys`?

```
Date:           2026-11-05
Decided-by:     the Owner, taking `@engineering-lead`'s recommendation on S4
                of the safety sentinel's verdict on PR #251
                (`#issuecomment-6337556214`), asked in
                `#issuecomment-6337566377`, in
                https://github.com/Caisesiume/TurfGPS/pull/251#issuecomment-6656403191,
                relayed by `@engineering-lead`. This entry records a ruling
                made elsewhere, with four edges the ruling leaves open decided
                on the ladder below.
Question:       RD-054 recorded an area the map data marks private or
                access-restricted only on a feature enclosing it as owed and
                outside FR-125. The sentinel found that half of the member
                with no story and no gate: once #248 closes and
                `POST /journeys` opens, a customers-only car park drawn as an
                area with unmarked aisles is used as a cut-through. Is it
                filed now?
Interpretation: **Filed now, as FR-128, with its own story #253, and every
                story that lets a client call `POST /journeys` is blocked by
                #253 as well as #248; the gap is not accepted.** The ruling,
                verbatim: "**S4: give it a story and gate on it; the gap is
                not accepted.** The area-only half of the sixth bullet of
                `SPECIFICATION.md § Enforceable exclusions` gets its own
                story. Every story that lets a client call `POST /journeys` is
                **Blocked by** that story as well as #248." Four edges are
                read on the ladder. First, FR-128 treats a way lying within
                such an area as a way so marked for FR-125, FR-126 and FR-127,
                so the rule, the Owner's exception and its bound are stated
                once for the member and not twice. Second, the area's floor is
                RD-059's seven values on its four keys together with `no`: a
                way barring a car outright is FR-006's, but nothing reads an
                area so marked unless FR-128 does. Third, a way's own markings
                do not lift the marking of the area enclosing it. Fourth,
                FR-128 reaches a driving leg, and the area's half for a
                walking access path stays owed, with FR-075, in the batch-5
                debt list in `README.md`. Which area features, and which tags
                on them, spell the marking stays owed with the OSM-derived
                feature tables, and a spelling found wrong never narrows the
                set; the mechanism by which a leg avoids such an area is the
                implementer's, as #248's is. This supersedes RD-054 for a
                driving leg; RD-054 stands for the walking access path.
Rung:           n/a for the filing and the gate — Owner ruling, asked by the
                lead on the sentinel's S4, RD-054 having rested on rung 6. The
                first edge rests on rung 4, existing requirements: FR-125,
                FR-126 and FR-127 already carry the member, its exception and
                its bound for a marking on the way, and a second statement of
                them for the area would be a second thing to keep in step. The
                second and third rest on rung 7, most conservative reasonable
                interpretation: an area marked `no` is restricted at least as
                far as one marked `private`, and a way marked public inside an
                area marked private is a disagreement in the data that the
                restriction decides, as
                `SPECIFICATION.md § What establishes a stopping position` has
                a recorded restriction decide. The fourth rests on rung 6,
                established repository conventions: an obligation whose
                surface does not yet exist is recorded as a debt with its home
                named, as RD-005 and RD-054 did, and no story builds a walking
                access path.
Affects:        FR-128, new; FR-125's `Rationale`; RD-054, superseded for a
                driving leg; the batch-5 debt list in `README.md`; #253, new;
                #25's dependencies.
```

## RD-061 — Is a stop the user chose a location the user entered, reached only through FR-126's run?

```
Date:           2026-11-05
Decided-by:     the Owner, choosing option (a) of `@engineering-lead`'s
                question in `#issuecomment-6656877120`, in
                https://github.com/Caisesiume/TurfGPS/pull/251#issuecomment-6656904840,
                relayed by `@engineering-lead`. This entry records a ruling
                made elsewhere, with two edges the ruling leaves open decided
                on the ladder below.
Question:       Is a stop the user chose a "location the user entered"
                (RD-056), reached only through FR-126's bounded run? At the
                analyst's cycle-2 head of PR #251, FR-125's second criterion,
                FR-127's first and FR-128's third refused every leg into a
                stopping position a car reaches only along ways, or past
                barriers, the map data marks private or access-restricted,
                whoever chose it, on RD-052 as RD-056 and RD-058 left it
                standing;
                `SPECIFICATION.md § What establishes a stopping position` lets
                the user place a stop where the feature records a restriction,
                and says "A customers-only car park where the driver actually
                is a customer stays reachable".
Interpretation: **Yes. A stopping position the user chose counts as a location
                the user entered, beside the journey's origin, destination and
                intermediate destinations, and a leg reaches or leaves it
                along such ways, and past such barriers, only in FR-126's run;
                a stopping position the system chose stays strictly
                excluded.** The ruling, verbatim: "A stop the user chose
                counts as a location the user entered (RD-056). A leg reaches
                it only through FR-126's bounded run: the least marked travel
                that joins it to the first unmarked way, and never in transit.
                This is how
                `SPECIFICATION.md § What establishes a stopping position`
                already reads ("stays reachable"). Stops the system chose stay
                strictly excluded." Two edges are read on the ladder. First,
                the run's bound that it ends at no stopping position reads as
                no stopping position the system chose, since a run that
                reaches a stop the user chose ends there as that location's
                own. Second, a stop the user chose on a way not so marked has
                an empty run, as RD-057 holds for a home behind a gate marked
                private on an unmarked driveway: a marking between it and the
                ways a car reaches it from is in transit, and a leg ending
                short of it across that marking leaves it served by no leg,
                under RD-058. This supersedes RD-052, and RD-056 and RD-058
                where they hold a stopping position outside the exception
                whoever chose it, for a stopping position the user chose;
                RD-052 stands for one the system chose, and RD-058 for the gap
                short of every stopping position.
Rung:           n/a for the ruling — Owner ruling, escalated because it
                changes a safety rule: rung 1,
                `SPECIFICATION.md § What establishes a stopping position`,
                reads "stays reachable" for a stop the user places where a
                restriction is recorded, against the strict holding of RD-052,
                which rested on rung 7. The first edge rests on rung 4,
                existing requirements: RD-057's bound answered the sentinel's
                scenario on PR #251, a leg from a location the user entered to
                a stop the system chose on its run (S1,
                `#issuecomment-6337556214`), and FR-126's `Risk` names that
                stop. The second rests on rung 4 as well: FR-126's run as
                RD-057 fixes it is empty for a location on a way not so
                marked, and FR-127's statement binds a leg ending short of
                every stopping position; rung 7 agrees, the case being the one
                the Owner accepted for a home.
Affects:        FR-125: statement, `Verification`, second criterion and
                `Rationale`; FR-126: statement, `Verification`, criteria and
                `Rationale`; FR-127: `Verification`, first criterion, a third
                criterion added, `Depends-on` and `Rationale`; FR-128:
                `Verification`, second and third criteria and `Rationale`;
                RD-052, RD-056 and RD-058, superseded for a stop the user
                chose; #248's narrative, definitions, AC4, AC5, AC7, AC8, AC11
                (new) and notes; #253's AC3, AC4 and notes.
```

## RD-062 — Is the floor of markings a closed list, or every value not known to be permissive?

```
Date:           2026-11-14
Decided-by:     the Owner, choosing option (a) of `@engineering-lead`'s
                question in `#issuecomment-6878733051`, in
                https://github.com/Caisesiume/TurfGPS/pull/251#issuecomment-6878751537,
                relayed by `@engineering-lead`. This entry records a ruling
                made elsewhere, with three edges the ruling leaves open decided
                on the ladder below.
Question:       RD-059's floor is a closed list: seven values on the keys
                `access`, `vehicle`, `motor_vehicle` and `motorcar`. The
                safety sentinel's verdict on PR #251 (S7,
                `#issuecomment-6878724583`) cites the routing engine returning
                no match for a value missing from its tables and then leaving
                car access at the highway's default, so `access=military`,
                `motor_vehicle=unknown` or `access=staff` is driven as public,
                and neither RD-059's seven values nor FR-006 reads it. Does
                the floor stay a closed list, or take every value not known to
                be permissive?
Interpretation: **An allow-list. A way or barrier is marked unless every value
                it carries on the four keys is one of `yes`, `permissive` and
                `designated`, or it carries none; every other value, known or
                unknown, marks it exactly as `private` does.** The ruling,
                verbatim: "**(a) allow-list.** A way is drivable only if its
                access values are known permissive ones (yes, permissive,
                designated, or none set); any other or unknown value is
                excluded like private." Three edges are read on the ladder.
                First, the allow-list binds a barrier and an area feature as
                it binds a way: since RD-059 one floor has served a way and a
                barrier of any kind alike, and RD-060's area floor is RD-059's
                with `no` added, so a different rule for either would reopen
                the way round the marking each was widened to close. An area
                feature carrying no value on the four keys is not marked.
                Second, a way or barrier carrying several of the four keys is
                marked if any one of them carries a value outside the set,
                whatever a more specific key says, and a value holding several
                entries (`yes;private`) is outside the set. Third, the
                permissive set is the three values the ruling names and no
                more: `public`, `allowed` or any other value the engine's
                tables read as permissive is marked until the Owner adds it,
                since adding a value narrows a safety exclusion. RD-059's
                seven values, `destination` among them, and RD-060's `no` stay
                marked, now as members of the complement rather than as the
                list. A value that bars a car outright is still FR-006's as
                well, and the overlap excludes nothing twice. This supersedes
                RD-059's floor, and RD-060's area floor, as a closed list;
                RD-059 stands for the four keys and for a barrier of any kind,
                RD-060 for everything else it decides, and RD-053 for a
                spelling found wrong never narrowing the set.
Rung:           n/a for the ruling — Owner ruling, escalated because it
                changes a safety rule: rung 4 offered RD-059's closed list and
                rung 7 an open one, and which a closed list of markings or an
                allow-list of permissions binds the exclusion is the safety
                rule itself. The first edge rests on rung 4, existing
                requirements: RD-059 holds one floor for a way and a barrier
                alike and RD-060 builds the area's floor on it. The second
                rests on rung 7, most conservative reasonable interpretation:
                a more specific key lifting a marking is an engine's reading
                of the tags, and reading it here would let a value outside the
                set be driven because another key says `yes`. The third rests
                on rung 7 as well: the ruling names three values, and a fourth
                read in widens the permission the ruling bounds.
Affects:        FR-125's, FR-126's, FR-127's and FR-128's `Volatility`;
                RD-059 and RD-060, their floors superseded as a closed list;
                #248's definition of a marking, AC2 and notes; #253's
                definition of such an area, AC2 and notes.
```

## RD-063 — Which key governs a marking, and which values are permissive? (supersedes RD-062's second and third edges)

```
Date:           2026-11-14
Decided-by:     the Owner, asked by `@engineering-lead` with the safety
                sentinel's and the critic's assessment of RD-062's three
                ladder edges, in
                https://github.com/Caisesiume/TurfGPS/pull/251#issuecomment-6878946357,
                relayed by `@engineering-lead`. This entry records a ruling
                made elsewhere; it supersedes RD-062's second and third edges
                and leaves RD-062 otherwise standing.
Question:       RD-062 read the Owner's allow-list on the ladder with three
                edges: the first binds a barrier and an area feature as it
                binds a way; the second marks a feature carrying several of
                the four keys if any one carries a value outside the set,
                whatever a more specific key says, so `access=no` with
                `motor_vehicle=yes` is marked; the third holds the permissive
                set to `yes`, `permissive` and `designated`, so `public` and
                `allowed` are marked. Do the three stand?
Interpretation: **The most specific of the four keys that the feature carries
                governs, and a feature is marked exactly when that key's value
                is outside the permissive set, which is `yes`, `permissive`,
                `designated`, `public` and `allowed`.** The precedence, most
                specific first, is `motorcar`, `motor_vehicle`, `vehicle`,
                `access`; the keys less specific than the governing one are
                not read, so `access=no` with `motor_vehicle=yes` is drivable
                and `access=yes` with `motor_vehicle=private` is marked. A
                feature carrying none of the four keys is unmarked, and one
                carrying `access=no` and no more specific key is marked. The
                ruling, verbatim: "edge **1 confirmed**: barriers and areas
                follow the allow-list. Edge **2 loosened**: the most specific
                car-applicable tag wins (motorcar, then motor_vehicle, then
                vehicle, then access), so `access=no` + `motor_vehicle=yes` is
                drivable. Edge **3 loosened**: `public` and `allowed` count as
                permissive values too." RD-062's first edge stands, now
                confirmed by the Owner: the rule binds a way, a barrier of any
                kind and an area feature alike. What RD-062's second edge also
                said of a value holding several entries is unchanged by the
                ruling and stands: on the governing key, `yes;private` is
                outside the set and marks the feature. Every other value on
                the governing key, known or unknown (`private`, `destination`,
                `no`, `military`, `unknown`), still marks it, as RD-062 ruled.
                The precedence binds the four keys of one feature; it does not
                let a way's own keys lift the marking of an area enclosing it,
                which RD-060 decides and this ruling does not touch. A value
                that bars a car outright is still FR-006's as well.
Rung:           n/a — Owner ruling, escalated because each edge is a reading
                of a safety rule. RD-062 rested its second and third edges on
                rung 7, most conservative reasonable interpretation, and its
                first on rung 4; the safety sentinel's verdict at `a261093`
                (`#issuecomment-6878724583`) found none relaxed an exclusion
                and placed all three with the Owner, who confirmed the first
                and loosened the other two. The ladder stops there: loosening
                a safety exclusion is the Owner's alone.
Affects:        RD-062's second and third edges, superseded; FR-125's,
                FR-126's, FR-127's and FR-128's `Volatility`; FR-125's
                acceptance criteria, gaining three; #248's definition of a
                marking, AC2, AC14 to AC16 and notes; #253's definition of
                such an area, AC2 and notes.
```

## RD-064 — How does a marking read a node with no `barrier` key, a directional key, and a conditional key?

```
Date:           2026-11-14
Decided-by:     the Owner, on `@engineering-lead`'s three questions in
                `#issuecomment-6880364498`, in
                https://github.com/Caisesiume/TurfGPS/pull/258#issuecomment-6881987007,
                relayed by `@engineering-lead`; the Owner's ruling on N8, in
                https://github.com/Caisesiume/TurfGPS/pull/258#issuecomment-6882566291,
                directs that the second decision be recorded as an entry here.
                This entry records a ruling made elsewhere, with one edge the
                ruling leaves open decided on the ladder below.
Question:       The design ADR-0008 adds (PR #258) met three kinds of tag that
                RD-059 to RD-063 do not name: a node carrying one of the four
                keys but no `barrier` key; the `:forward` and `:backward`
                forms of the four keys; and their `:conditional` forms. RD-063
                reads a feature carrying none of the four keys as unmarked, so
                read literally it leaves a way tagged only
                `motor_vehicle:backward=no` unmarked (the safety sentinel's N7
                on PR #258, `#issuecomment-6882489717`). How does a marking
                read each?
Interpretation: **A node carrying a value outside the permissive set counts as
                a barrier whether or not it carries a `barrier` key; a
                `:forward` or `:backward` form of one of the four keys governs
                its own direction, and a feature marked in either direction is
                marked in both until the check can tell which direction a leg
                runs a way in; a `:conditional` form of an access key is
                ignored, neither marking a feature nor lifting its marking.**
                The ruling, verbatim: "(1) a node with a non-permissive access
                key but no barrier key **counts as a barrier**; (2)
                `:forward`/`:backward` keys govern their own direction, and
                **both directions count as marked** until the check can tell
                a leg's direction; (3) `:conditional` keys are **ignored** for
                now: only unconditional tags count until conditions can be
                evaluated." The four keys and their eight directional forms
                are the twelve access keys of
                `Architecture.md § What the tables hold`, and a feature
                carrying any of the twelve is read by this entry, never by
                RD-063's sentence on a feature carrying none of the four. The
                third answer is the Owner's against the sentinel's
                recommendation, recorded in the lead's question, that a
                non-permissive conditional value mark the way at all times.
                One edge is read on the ladder: in one direction, a key's
                directional form takes that key's place in RD-063's
                precedence, and the plain key governs that direction only
                where its directional form is absent. So `motorcar=no` with
                `motorcar:forward=yes` and `motorcar:backward=yes` is unmarked
                in both directions, and so unmarked: a directional permission
                in both directions lifts a plain marking of the same key,
                which is the ruling's "govern their own direction" (the
                sentinel's N10 on PR #258, `#issuecomment-6882790979`). And
                `motorcar=no` with `motor_vehicle:forward=yes` stays marked,
                `motorcar` remaining the more specific key in that direction.
                Whether a directional form outside the permissive set marks
                its direction against a plain, more specific key that permits
                is RD-065's.
Rung:           n/a for the ruling — Owner ruling, escalated by the lead
                because how a marking reads each of the three is a reading of
                a safety rule: rung 4 offered RD-059's four keys and its
                barrier of any kind, which name none of the three. The edge
                rests on rung 7, most conservative reasonable interpretation:
                of the readings the ruling's "govern their own direction"
                admits, placing a directional form where its key stands lifts
                the fewest markings. Ranking every directional form above
                every plain key would let `access:forward=yes` lift
                `motorcar=no`, and letting a directional form only add
                markings would deny the ruling's own words.
Affects:        FR-125's, FR-126's, FR-127's and FR-128's `Volatility`;
                RD-059's barrier of any kind, extended to a node carrying no
                `barrier` key; RD-063's reading of a feature carrying none of
                the four keys, superseded for one carrying a directional form;
                `Architecture.md § What the tables hold`, which already
                carries the ruling. #248's, #253's and #255's definitions of a
                marking are bound by it and not edited in this pass.
```

## RD-065 — Does a directional key outside the permissive set mark its direction where a plain, more specific key permits?

```
Date:           2026-11-14
Decided-by:     the Owner, on the safety sentinel's N8 on PR #258
                (`#issuecomment-6882489717`), in
                https://github.com/Caisesiume/TurfGPS/pull/258#issuecomment-6882566291,
                relayed by `@engineering-lead`; the same comment directs that
                this decision be recorded as an entry here. This entry records
                a ruling made elsewhere, with two edges the ruling leaves open
                decided on the ladder below.
Question:       Under RD-064's edge a key's directional form takes that key's
                place in RD-063's precedence, so in `motorcar=yes` with
                `motor_vehicle:backward=no` the plain `motorcar`, the more
                specific key, governs the backward direction and the way is
                unmarked. The sentinel found that ranking a key's vehicle
                before its direction is a reading, not a sourced OSM rule.
                Does a directional key outside the permissive set mark its
                direction where a plain, more specific key permits?
Interpretation: **Yes: direction specificity beats vehicle specificity for a
                marking. A feature is marked in a direction where the most
                specific of the directional forms it carries for that
                direction has a value outside the permissive set, whatever any
                plain key says; this marks in addition to RD-064's reading and
                never lifts what that reading marks.** The ruling, verbatim:
                "a **direction-specific non-permissive key marks its
                direction** even when a plain, more specific car key permits
                (e.g. `motorcar=yes` + `motor_vehicle:backward=no` is marked
                backward). Direction specificity beats vehicle specificity."
                That way is therefore marked backward and, under RD-064,
                marked. Two edges are read on the ladder. First, the ruling is
                one-sided: it lets a directional value outside the set mark,
                and gives a directional value inside the set no power over a
                plain, more specific key outside it, so `motorcar=no` with
                `motor_vehicle:forward=yes` stays marked, as RD-064 holds.
                Second, among the directional forms of one direction RD-063's
                precedence still governs, so `motorcar:backward=yes` with
                `motor_vehicle:backward=no` is unmarked backward: the
                permitting key is as specific in direction as the other and
                more specific in vehicle, so it wins under both rules.
Rung:           n/a for the ruling — Owner ruling, escalated because which of
                a key's vehicle and its direction ranks first is a reading of
                a safety rule: RD-063 orders the four keys and says nothing of
                direction, so rung 4 offered vehicle first, as RD-064's edge
                places a directional form, and rung 7 direction first, which
                marks more; the Owner chose direction. The first edge rests on
                rung 7, most conservative reasonable interpretation: a
                directional permission read in against a more specific marking
                loosens an exclusion the ruling does not loosen. The second
                rests on rung 4, existing requirements: between two
                directional forms of one direction the ruling's contrast
                between direction and vehicle does not arise, and RD-063's
                precedence is what remains.
Affects:        FR-125's, FR-126's, FR-127's and FR-128's `Volatility`;
                RD-064's edge, added to and not superseded;
                `Architecture.md § What the tables hold`, whose second call
                per direction already carries the ruling. #248's, #253's and
                #255's definitions of a marking are bound by it and not edited
                in this pass; the test case for this ruling is #255's.
```

## RD-066 — Does a directional permission in both directions lift a plain marking? (supersedes RD-064's edge)

```
Date:           2026-11-14
Decided-by:     the Owner, on `@engineering-lead`'s question in
                `#issuecomment-6884122480`, raised from the safety sentinel's
                N11 on PR #259 (`#issuecomment-6884115815`), in
                https://github.com/Caisesiume/TurfGPS/pull/259#issuecomment-6884145900,
                relayed by `@engineering-lead`; the same comment directs that
                the decision be recorded as an entry here and RD-064's open
                reading corrected. This entry records a ruling made elsewhere;
                it supersedes RD-064's edge and leaves RD-064 otherwise
                standing.
Question:       RD-064 read one edge of the ruling's "govern their own
                direction" on the ladder: in one direction, a key's
                directional form takes that key's place in RD-063's
                precedence, so `motorcar=no` with `motorcar:forward=yes` and
                `motorcar:backward=yes` is unmarked in both directions, and so
                unmarked. The sentinel found that the edge lifts a marking
                RD-063 alone imposes, which loosens a safety exclusion. As the
                lead put it to the Owner: does a directional car 'yes' in both
                directions lift a plain car 'no' (e.g. `motor_vehicle=no` +
                `motor_vehicle:forward=yes` + `motor_vehicle:backward=yes`)?
Interpretation: **No: a directional form of an access key only adds markings.
                A feature is marked in a direction where the most specific of
                the four plain keys it carries has a value outside the
                permissive set, read as `DECISIONS.md § RD-063` reads it with
                every directional form set aside, or where
                `DECISIONS.md § RD-065` marks that direction on the
                directional forms alone; no directional value lifts a marking
                either reading gives.** The ruling, verbatim: "**stays
                closed**. Directional car keys only add markings; a
                directional 'yes' in both directions never lifts a plain car
                'no'." So `motor_vehicle=no` with `motor_vehicle:forward=yes`
                and `motor_vehicle:backward=yes` is marked; so is
                `motorcar=no` with `motorcar:forward=yes` and
                `motorcar:backward=yes`, which RD-064's edge read as unmarked;
                and so is `motor_vehicle=no` with `motorcar:forward=yes` and
                `motorcar:backward=yes`, the plain reading never consulting a
                directional form. RD-064's edge is superseded whole, not
                narrowed. In each direction the key it lets govern is either a
                plain key with no more specific key carried in either form,
                which is then the most specific plain key and marks under the
                plain reading, or a directional form with no more specific
                directional form of that direction, which marks under RD-065.
                Every marking the edge gives, one of the two readings gives
                too, and what the edge did alone was lift a plain marking,
                which the ruling forbids. RD-064 otherwise stands: its three
                decisions, and its sentence that a feature marked in either
                direction is marked in both. RD-065 stands. Its first edge,
                that `motorcar=no` with `motor_vehicle:forward=yes` stays
                marked, now follows from this ruling as well, and the reading
                its Interpretation marks "in addition to" is the plain reading
                above. Its second edge is not reached: the ruling answers
                whether a directional value lifts a plain one, and among the
                directional forms of one direction RD-063's precedence still
                governs, so `motorcar:backward=yes` with
                `motor_vehicle:backward=no` is unmarked, with or without
                `motorcar=yes`.
Rung:           n/a for the ruling — Owner ruling, escalated by the lead on
                the sentinel's N11 because RD-064's edge lifted a marking
                RD-063 alone imposes, and loosening a safety exclusion is the
                Owner's alone (RD-063's `Rung`). RD-064 had run the ladder to
                rung 7, most conservative reasonable interpretation, and
                stopped short there: it read "govern their own direction" as
                including permission, and rejected a directional form that
                only adds markings as denying the ruling's words; the Owner
                chose that rejected reading. That the edge gives no marking
                the two readings miss is the analysis recorded above. That
                RD-065's second edge survives rests on rung 4, existing
                requirements: it is a filed entry this ruling does not
                address, and it stands until a ruling or an entry supersedes
                it.
Affects:        RD-064's edge, superseded; RD-065's first edge, now resting on
                this ruling too; FR-125's, FR-126's, FR-127's and FR-128's
                `Volatility`; FR-125's acceptance criteria, gaining the
                thirteenth, with the ninth's and the eleventh's premises
                narrowed to the marking RD-064, RD-065 and this entry define;
                #255, gaining AC9. `Architecture.md § What the tables hold`,
                whose first call per direction takes a directional form's
                value in its key's place and so reads all three examples above
                as unmarked, contradicts this ruling; it is raised to
                `@engineering-lead` and not edited here. #248's and #253's
                definitions of a marking are bound by it and not edited in
                this pass.
```

## RD-067 — What does the user get where every connection between locations the user entered crosses a marking?

```
Date:           2026-11-15
Decided-by:     the Owner, answering `@engineering-lead`'s AskUserQuestion on
                the question PR #270 left held, relayed by `@engineering-lead`
                in
                https://github.com/Caisesiume/TurfGPS/issues/248#issuecomment-6887950670.
                This entry records a ruling made elsewhere. It decides none of
                the three edges the ruling leaves open: each is carried in the
                records below as a proposed reading and is put to the Owner
                through `@engineering-lead`, and the records resting on one
                stay `draft` until it is answered.
Question:       FR-125 refuses a driving leg every drivable connection of
                which runs along a way, or passes a barrier, that the map data
                marks as private or access-restricted beyond the run FR-126
                admits, and the service answers such a journey with a generic
                502. As the lead put it to the Owner: what does the user get
                when every route crosses a marking and avoidance finds
                nothing?
Interpretation: **A route between locations the user entered is shown warned
                instead of refused; a stopping position the system chose is
                held to the rule as before.** The ruling, verbatim: "It should
                show the route, but the route becomes clearly marked as
                private, and displayed with warnings that the route should be
                reconsidered and that this route includes private property."
                Its scope is the Owner's follow-up answer, which the relay
                gives in the lead's words and not the Owner's: only
                user-entered locations (origin, destination, user-chosen
                stops); the private stretch is highlighted, warning text is
                shown, and the user must confirm before the route is used;
                system-chosen stops (zones) behind a marking are still never
                offered; the wording is delegated to the team, to `DESIGN.md`.
                So where no drivable connection avoids every marking beyond
                FR-126's run between two locations the user entered — the
                journey's origin, its destination, an intermediate destination
                or a stopping position the user chose (RD-056, RD-061) — the
                leg joining them is produced as a warned leg (FR-129), every
                marked stretch on it is identified (FR-131) and shown
                (FR-132), the user is warned (FR-133), and the journey is not
                confirmed until the user confirms the warning (FR-134). Where
                a connection avoids every marking, the leg takes it and is not
                warned, as FR-125 already obliges: a warned leg replaces a
                refusal and never a permitted leg. What is refused at a
                stopping position the system chose stays refused, FR-126's
                second criterion and FR-127's first unchanged. RD-052 to
                RD-066 stand, and FR-126's run stays the only marked travel a
                leg not warned may carry. **The three open edges, each
                carried as a proposal awaiting the Owner:** (1) a leg is
                warned only where both its ends are locations the user
                entered, so a leg with one end at a stopping position the
                system chose is refused as before (FR-129); (2) a warned leg
                crosses no marking that a connection crossing no other
                marking avoids (FR-130); (3) "used" means the journey becoming
                the confirmed route, which a dispatch and a stored plan both
                presuppose, and one explicit confirmation covers every warned
                leg of the journey alternative (FR-134).
Rung:           n/a for the ruling — Owner ruling, asked by the lead because
                it changes a safety exclusion, which goes to the Owner
                whatever the numbers say
                (`team-protocol § Thresholds — act, look again, or ask`). The
                ladder was run for the three edges and stopped at rung 7, most
                conservative reasonable interpretation, on each: that rung
                supplies the proposals and is not taken as authority for them
                on a safety rule. Rung 1 stands against the ruling as the text
                is written: `SPECIFICATION.md § Enforceable exclusions` reads
                "No route may be constructed through areas the map data marks
                as private or access-restricted" among rules "applied as hard
                rules", and does not yet carry the ruling. That is raised to
                `@engineering-lead` and not edited here.
Affects:        FR-125: statement, `Verification`, third and fourth criteria,
                `Depends-on`, `Volatility` and `Rationale`; FR-126:
                `Rationale`; FR-127: `Verification`, third criterion,
                `Depends-on` and `Rationale`; FR-128: statement, fourth
                criterion, `Depends-on` and `Rationale`; FR-129 to FR-135,
                filed. #248's AC10 and AC12, #253's AC5 and AC6 and #256's
                AC11 refuse a leg between two locations the user entered that
                this ruling warns instead; the stories filed with it say so,
                and those stories' text is not edited in this pass.
```

## RD-068 — How are RD-067's three open edges answered, and does `SPECIFICATION.md § Enforceable exclusions` carry the ruling?

```
Date:           2026-11-15
Decided-by:     the Owner, answering four AskUserQuestion items put by
                `@engineering-lead` with the analyst's proposal as the
                recommendation, relayed by `@engineering-lead` in
                https://github.com/Caisesiume/TurfGPS/pull/274#issuecomment-6892950713.
                The Owner's scoping answer behind RD-067, which RD-067 gives
                in the lead's words, is quoted with its option text verbatim
                in
                https://github.com/Caisesiume/TurfGPS/pull/274#issuecomment-6888122871.
                This entry records rulings made elsewhere; it decides nothing
                itself and leaves RD-067 standing.
Question:       RD-067 carried three edges of the Owner's ruling as proposals
                and raised a fourth matter: (1) which legs are warned;
                (2) which connection a warned leg takes; (3) what "used"
                means for the confirmation; (4) whether
                `SPECIFICATION.md § Enforceable exclusions`, which states the
                private-and-access-restricted member as a hard rule with no
                exception, is amended to carry the ruling.
Interpretation: **All four were answered as recommended.** (1) "Both ends
                yours": only a leg between two locations the user entered may
                be warned; a leg touching a stopping position the system
                chose is refused as before, as FR-129's second criterion
                tests. (2) "Least private": the warned leg crosses no marking
                it could have avoided, which FR-130 states over the set of
                markings crossed. (3) "Before it becomes my route": the
                confirmation is asked when the alternative becomes the
                confirmed route, once per alternative, and the alternative
                may be viewed unconfirmed, as FR-134 states. (4) The section
                is amended: its last bullet gains the exception that between
                two locations the user entered a warned route the user has
                confirmed may cross such an area. The analyst drafted the
                amended line in PR #274, changing nothing else in the line or
                the section, and it holds only when the Owner approves it at
                that PR's merge. The Owner's words in the scoping answer,
                "Stops the app picks itself (zones) behind private roads are
                still never offered", are what keep the exception to
                locations the user entered. The option labels are quoted from
                the lead's relay as written there.
Rung:           n/a — four Owner rulings, asked because each changes or
                bounds a safety exclusion, which goes to the Owner whatever
                the numbers say
                (`team-protocol § Thresholds — act, look again, or ask`).
                RD-067 had run the ladder to rung 7, most conservative
                reasonable interpretation, on each of the three edges and
                proposed the readings the Owner chose; it stopped short
                because rung 7 is not authority on a safety rule. On the
                fourth, rung 1 stood against the ruling as the section was
                written, and an edit to an approved document is the Owner's.
Affects:        FR-129, FR-130 and FR-134: `draft` → `to-build`, with their
                `Volatility` and their `Rationale`'s account of why each was
                `draft`; FR-134's `Rationale` gains that the alternative may
                be viewed unconfirmed.
                `SPECIFICATION.md § Enforceable exclusions`, its last bullet,
                drafted in PR #274 for the Owner's approval at merge. #271's
                AC2, AC4 and AC5 and #273's AC5 to AC7, whose readings are now
                ruled, and both stories' notes open with the Owner, closed.
                `INDEX.md`'s status rows and counts and `README.md`'s corpus
                state and ledger move with them.
```

## RD-069 — Is a stopping position the system offered one the user chose once the user accepts it?

```
Date:           2026-11-15
Decided-by:     `@requirements-engineer`, on `@engineering-lead`'s reading in
                the cycle-2 remand of PR #274 that the Owner's scoping answer
                settles it, so no new question is put. Raised as S1 of the
                safety verdict at PR #274's head `3cf9eeb`
                (`#issuecomment-6893046515`).
Question:       FR-126 to FR-129 turn on whether a stopping position is one
                the user chose, and nothing defines who chose one.
                `SPECIFICATION.md § What establishes a stopping position` has
                the user "place the stop there and have it recorded as
                user-chosen", which an acceptance could be read to satisfy.
                The sentinel's scenario: the user rejects a zone, the reserve
                offers a car park behind a private gate, the user accepts it,
                and the legs to it become warned legs FR-129 admits, so one
                confirmation sends the driver through the gate for a stop the
                system picked. Before PR #274, FR-127's third criterion
                refused every leg to it.
Interpretation: **No. A stopping position the system offered stays one the
                system chose after the user accepts it; a stopping position is
                the user's only where the user placed it.** That holds however
                the position reached the plan: recommended, offered as a
                replacement, drawn from the reserve or reinstated by an undo.
                A required location the user named as a zone
                (`DESIGN.md § Locations`) is a location the user entered, as
                before. FR-136 states the rule once, and FR-126's, FR-127's
                and FR-129's `Rationale` point to it. It removes nothing the
                cited section keeps: a restricted position stays reachable
                where the user places the stop there.
Rung:           4, existing requirements: the Owner's scoping answer, which
                `DECISIONS.md § RD-068` cites verbatim
                (`#issuecomment-6888122871`): "Origin, destination and your
                own stops get a warned route ... Stops the app picks itself
                (zones) behind private roads are still never offered — the
                app can just pick another zone." A stop the reserve offers is
                one the app picked, and the user's acceptance does not change
                who picked it; RD-061's "Stops the system chose stay strictly
                excluded" agrees. Rung 1 does not answer, since the cited
                sentence says what a placed stop is recorded as and not that
                an acceptance places one. Rung 3 agrees:
                `DESIGN.md § Reviewing zones one at a time` gives a zone two
                actions, accept it or ask for a different zone, and neither
                places a stop. How a user places a stopping position other
                than as a location of the journey no document yet describes;
                that is raised to `@engineering-lead` and not decided here.
Affects:        FR-136, filed; FR-126, FR-127 and FR-129: `Rationale`; #275,
                filed.
```

## RD-070 — Is a zone the system chose taken from a location the user entered that only a warned leg reaches?

```
Date:           2026-11-15
Decided-by:     `@requirements-engineer`, on `@engineering-lead`'s reading in
                the cycle-2 remand of PR #274 that the same scoping answer
                settles it. Raised as N3 of the safety verdict at PR #274's
                head `3cf9eeb` (`#issuecomment-6893046515`).
Question:       FR-127 and FR-129 refuse a leg to a stopping position the
                system chose behind a marking, but a zone is also taken on
                foot from a stop
                (`SPECIFICATION.md § Stops serving several zones`).
                Nothing stops the planner attaching zones it chose to a stop
                the user chose behind a marking, reached by a warned leg, and
                those zones are reached through the private road the user
                confirmed for their own stop.
Interpretation: **No. The system offers no zone it chose to be taken from a
                stop at a location the user entered that a car reaches only
                along a way, or past a barrier, so marked, beyond FR-126's run
                there.** The test reads the location, as FR-127's first
                criterion reads a stopping position "that a car reaches only"
                so, and not the leg: an end of a warned leg that a connection
                avoiding every marking also reaches lies behind nothing and
                keeps its zones, so a public car park the user chose keeps
                them when the warned leg reaching it started behind a gate. A
                zone the user named as a location is entered, not chosen by
                the system. A location reached within FR-126's run is outside
                the reading, which binds only what a warned leg alone reaches;
                whether zones are taken from a home on a private driveway is
                not decided here and is raised to `@engineering-lead`.
Rung:           4, existing requirements: the Owner's scoping answer quoted
                under RD-069 — a zone only a warned leg reaches is a zone
                behind a private road, and those "are still never offered".
                The location reading rests on rung 4 as well, FR-127's first
                criterion already stating "behind" so; rung 7 agrees, since a
                reading on the leg fails either way, as FR-137's `Risk`
                states.
Affects:        FR-137, filed; FR-129: `Rationale`; #275, filed.
```

## RD-071 — Does a change after confirmation that adds a crossing need a fresh confirmation?

```
Date:           2026-11-15
Decided-by:     `@requirements-engineer`, on `@engineering-lead`'s direction
                in the cycle-2 remand of PR #274. Raised as N4 of the safety
                verdict at PR #274's head `3cf9eeb`
                (`#issuecomment-6893046515`).
Question:       The Owner ruled one confirmation per alternative, asked when
                the alternative becomes the confirmed route (RD-068). A route
                changed after confirmation — in the review, which re-checks
                after every change, or in a later review of its stored plan
                (FR-096) — can come to hold a warned leg, or a marked stretch,
                that the confirmed warning never presented. Does the
                confirmation given cover it?
Interpretation: **No. A change that makes a confirmed route hold a warned leg
                or a marked stretch its confirmed warning did not present
                leaves the changed route unconfirmed, undispatched and
                unstored until the user confirms its warning afresh.** "Once
                per alternative" counts the alternative the user was shown,
                and a change adding a crossing makes another. A change that
                only removes one asks for nothing. FR-134 gains it as a fourth
                criterion.
Rung:           4, existing requirements: FR-134 has the confirmation follow
                the presentation "so the user confirms what they were shown",
                and RD-068 ties it to the route becoming the confirmed route;
                a crossing not shown was not confirmed. Rung 7 agrees.
Affects:        FR-134: `Verification`, a fourth criterion, `Depends-on`,
                `Volatility` and `Rationale`; #273 gains AC9, appended without
                editing its existing text.
```

## RD-072 — Are zones taken from a location the user entered that a leg reaches along FR-126's run?

```
Date:           2026-11-15
Decided-by:     the Owner, answering an AskUserQuestion item put by
                `@engineering-lead`, relayed with its option text verbatim in
                https://github.com/Caisesiume/TurfGPS/pull/274#issuecomment-6893888013.
                RD-070 raised the question to `@engineering-lead` rather than
                deciding it, and the safety verdict at PR #274's head
                `ba85cff` (`#issuecomment-6893234205`, N5) asked it be framed
                at the scope FR-137's exception reaches. This entry records a
                ruling made elsewhere and leaves RD-070 standing.
Question:       FR-137 offers no zone the system chose from a location the
                user entered that only a warned leg reaches, and its "other
                than in the run FR-126 admits there" exempts every location
                the user entered on a way so marked, or within an area so
                marked, that FR-126's run reaches: a home on a private
                driveway, and equally a stop the user chose inside a marked
                area. Are zones the system chose taken from a stop there?
Interpretation: **Yes.** The Owner chose "Yes, suggest zones (Recommended)",
                whose description read: "The driveway is just your own
                access, not a route through someone's property, so zones are
                planned from the end of it as normal. Only locations
                reachable solely by a warned route lose their zone
                suggestions." The second sentence is the rule and is read at
                the scope N5 named: every location the user entered that a
                leg reaches along FR-126's run, with a connection avoiding
                every marking continuing from that run's end, keeps its
                zones, the home on a driveway and the stop inside a marked
                area alike; one reachable solely by a warned leg loses them.
                A home on a driveway not so marked behind a gate so marked
                has an empty run under FR-126 and is reachable solely by a
                warned leg, so it loses them, as FR-137's first criterion
                states. FR-137 gains the third criterion stating the
                exemption, and its `Volatility`, `Risk` and `Rationale` cite
                this entry.
Rung:           n/a — an Owner ruling, asked because it bounds a safety
                exclusion, which goes to the Owner whatever the numbers say
                (`team-protocol § Thresholds — act, look again, or ask`).
                RD-070 had run the ladder to rung 4, where FR-126's run
                already reads the location as reached by the user's own
                access, and stopped short because the Owner's words, "behind
                private roads", did not say which side of the run a
                driveway lies on. The scope reading, that the rule covers
                every location FR-126's run reaches and not the home alone,
                is the option description's own second sentence, on
                `@engineering-lead`'s reading in the cycle-3 remand that the
                answer settles N5.
Affects:        FR-137: a third criterion, `Verification`, `Volatility`,
                `Risk` and `Rationale`; #275 gains AC8, appended without
                editing its existing text.
```

## RD-073 — How does a user place a stopping position other than as a location of the journey?

```
Date:           2026-11-15
Decided-by:     the Owner, answering an AskUserQuestion item put by
                `@engineering-lead`, relayed with its option text verbatim in
                https://github.com/Caisesiume/TurfGPS/pull/274#issuecomment-6893888013.
                RD-069 raised the question to `@engineering-lead` rather than
                deciding it. This entry records a ruling made elsewhere and
                leaves RD-069 standing.
Question:       `SPECIFICATION.md § What establishes a stopping position` has
                the user "place the stop there and have it recorded as
                user-chosen", FR-126 to FR-129 and FR-136 turn on a stopping
                position the user chose, and no document describes how a user
                places one other than as a location of the journey:
                `DESIGN.md § Reviewing zones one at a time` gives a zone two
                actions, and neither places a stop. The safety verdict at PR
                #274's head `ba85cff` (`#issuecomment-6893234205`, N7) adds
                that a one-tap "stop here" on an offered candidate would be an
                acceptance under another name.
Interpretation: **By placing or moving a stop of their own on the map.** The
                Owner chose "I want map placement", whose description read:
                "The analyst files a story now for placing or moving your own
                stop on the map; DESIGN.md gets the interaction." FR-139
                obliges that a stop the user places or moves on the map is
                recorded as one the user chose at its point, and its third
                criterion carries N7: a stop placed at an offered candidate's
                point or on its marker is the user's, and the candidate stays
                the system's. The planning API carries origin, intermediate
                destinations and destination only
                (`service/internal/httpapi/journeys.go`), so the work is two
                stories, the client's and the service's, under the epic for
                the stopping position. The interaction itself is
                `DESIGN.md`'s to gain and is drafted in the client story for
                the Owner's approval at its merge; it is not written here.
                `SHOULD`: every exclusion holds without it.
Rung:           n/a — an Owner ruling on product intent no document defined,
                which `team-protocol § Escalation and human judgement` sends to
                the Owner. RD-069 had run the ladder to rung 3, where
                `DESIGN.md § Reviewing zones one at a time` places no stop,
                and stopped short because the act was undefined rather than
                ambiguous. That two stories are needed rests on rung 5, the
                request the service accepts today.
Affects:        FR-139, filed; FR-136: `Volatility` and `Rationale`; two
                stories filed under the epic "The stopping position, and the
                roads a stop may be proposed on".
```

## RD-074 — Is a stopping position the system chose behind a marking offered and then refused, or never offered?

```
Date:           2026-11-15
Decided-by:     `@requirements-engineer`, on `@engineering-lead`'s direction
                in the cycle-3 remand of PR #274 that the Owner's "never
                offered" settles it. Raised as N6 of the safety verdict at PR
                #274's head `ba85cff` (`#issuecomment-6893234205`).
Question:       FR-127's first criterion and FR-136's refuse to serve a
                stopping position the system chose that a car reaches only
                across a marking; neither refuses to offer it. A reserve
                candidate behind a private gate can be shown after a
                rejection, accepted and dropped. The Owner said such stops
                are "never offered". And
                `SPECIFICATION.md § What establishes a stopping position`
                sends a restriction recorded on the stopping feature itself
                to uncertain, "offered during review", so the user "may still
                place the stop there". Which positions does "never offered"
                withhold?
Interpretation: **A stopping position the system chose that a car reaches
                only along a way, or past a barrier, so marked that is not the
                feature establishing the position is offered as no
                recommended stop, no replacement and no reserve candidate. A
                position whose own feature carries the marking, and that a
                car reaches past no other, is offered as the cited section
                keeps it.** A gated car park, a car park at the end of a
                private road and one beyond an estate marked on its enclosing
                area are behind a marking and never shown; a customers-only
                car park is on its marking, not behind it, and stays in
                review as uncertain, where accepting it serves nothing
                (FR-136) and placing a stop there does (FR-139). FR-138
                states it, at the stopping position and not the zone, and
                FR-128 carries it into areas; FR-127 and FR-136 point to it
                and keep refusing service as the layer beneath.
Rung:           1, explicit specification:
                `SPECIFICATION.md § What establishes a stopping position`
                gives an excluded candidate "no presentation, no reserve, no
                second look", and sends a restriction on the feature itself to
                uncertain rather than exclusion — "Excluding on a recorded
                restriction would remove both", the customer's car park and
                the gated staff one. Rung 4 agrees: the Owner's scoping answer
                quoted under RD-069, "Stops the app picks itself (zones)
                behind private roads are still never offered — the app can
                just pick another zone", reads "behind". A position a
                connection avoiding every marking reaches, but that a journey
                could join only by a leg FR-129's second criterion refuses, is
                behind nothing; whether the review offers it is owed to
                `Review and replacement` and not decided here.
Affects:        FR-138, filed; FR-127 and FR-136: `Rationale`; FR-128: its
                statement's list and `Depends-on` gain FR-138; one story
                filed under the epic "Drivable legs and journey cost".
```

## RD-075 — Is a way a car runs along to a stopping position ever the feature establishing it?

```
Date:           2026-11-15
Decided-by:     the Owner, answering an AskUserQuestion item put by
                `@engineering-lead` in
                https://github.com/Caisesiume/TurfGPS/pull/274#issuecomment-6894152233,
                relayed in
                https://github.com/Caisesiume/TurfGPS/pull/274#issuecomment-6897254865
                as: (1) S3: "Roads never exempt (Recommended)". A road the
                car drives along never counts as the stop's own feature; only
                a dead-end feature like a parking area can be. One narrow
                fourth cycle is allowed. The relay quotes the option label
                and gives the sentences after it unquoted. Raised as S3, with
                N10, by the safety verdict at PR #274's head `7272346`
                (`#issuecomment-6894145362`). This entry supersedes RD-074's
                reading of "the feature establishing the position" and leaves
                the rest of RD-074 standing.
Question:       `SPECIFICATION.md § What establishes a stopping position`
                names a service road among the features establishing a
                position and "a service road recorded as access-restricted"
                among the restrictions recorded against the feature itself.
                Read so, a position the system found along a private service
                road is on its own marking, FR-138 offers it, and a stop the
                user places on its marker is driven the road's length along
                FR-126's run, warned by nothing. Does a way a car runs along
                ever count as the feature establishing the position, so that
                its marking is the position's own?
Interpretation: **No.** A way a car runs along, a service road included, is
                never the feature establishing a position for FR-138: a
                position on such a way so marked, or reached along one, lies
                behind that marking and is never offered. Only a feature that
                is not itself a way, a parking area drawn as an area or as a
                point, carries a marking that is the position's own, and a
                barrier never does. A way lying within such a feature is
                exempt only where it carries the marking as that feature's
                alone, as FR-128 reads an area's marking onto its ways: the
                aisles of a customers-only car park drawn as an area are its
                own (N10), and an aisle carrying a marking of its own, or one
                lying also within a second area so marked, is not. FR-139's
                "or on its marker" is kept: every marker the review shows is
                then a position FR-138 offers, reached along no marked way but
                the parking area's own, so a stop placed on it starts no run
                along a road, and the Owner's ruling under RD-077 places a
                stop on exactly such a marker.
Rung:           n/a — an Owner ruling, asked because it bounds a safety
                exclusion and because PR #274 stayed blocked after its third
                cycle (`team-protocol § Escalation and human judgement`). Two
                readings are the team's and rest on the ladder: that a way
                within the parking area carrying its marking alone is not "a
                road the car drives along" rests on rung 1, the cited section
                treating a restriction recorded against the feature itself as
                the feature's, and on rung 4, FR-128 reading an area's marking
                onto its ways; that a barrier is never the position's own, and
                that a lay-by drawn as a way is a way, rest on rung 7, the
                most conservative reading of "only a dead-end feature like a
                parking area". **The ruling narrows the cited section's
                example:** a position on a service road recorded as
                access-restricted is still not established and is still
                reachable by the user placing a stop there (FR-139, FR-126's
                run), but it no longer reaches review as uncertain. That is a
                difference between `SPECIFICATION.md` and the ruling, raised
                to `@engineering-lead` and not edited here.
Affects:        FR-138: statement, first and second criteria,
                `Verification`, `Volatility`, `Risk`, `Rationale`; FR-139:
                `Depends-on`, `Risk`, `Rationale`; FR-136: `Rationale`; #276
                gains AC5 and AC6, appended.
```

## RD-076 — Does a location the user entered behind a marked gate on a driveway not so marked keep its zones?

```
Date:           2026-11-15
Decided-by:     the Owner, answering an AskUserQuestion item put by
                `@engineering-lead` in
                https://github.com/Caisesiume/TurfGPS/pull/274#issuecomment-6894152233,
                relayed in
                https://github.com/Caisesiume/TurfGPS/pull/274#issuecomment-6897254865
                as: (2) N11: "Yes, keep zones (Recommended)". A home behind a
                private gate on an untagged driveway keeps its zones; the
                gate and driveway are the user's own access. Raised as N11 by
                the safety verdict at PR #274's head `7272346`
                (`#issuecomment-6894145362`). This entry supersedes RD-072's
                holding that such a home "has an empty run under FR-126 and is
                reachable solely by a warned leg, so it loses them", and
                leaves the rest of RD-072 standing.
Question:       RD-072 keeps the zones of a location the user entered that a
                leg reaches along FR-126's run, a home on a marked driveway,
                and FR-137's first criterion took them from a home on a
                driveway not so marked behind a gate so marked, which has an
                empty run and is reached only by a warned leg. The Owner's
                reason, "just your own access", covers both. Does the second
                keep its zones, and how far does the exemption reach?
Interpretation: **Yes, and to a barrier standing on the way the location lies
                on.** FR-137 offers no zone the system chose to be taken from
                a location the user entered that a car reaches only across a
                marking other than FR-126's run there or a barrier so marked
                standing on the way the location lies on; past that barrier a
                connection avoiding every marking must continue, as it must
                from the run's end. The scope is every location the user
                entered, as RD-072 read the driveway ruling, because the
                system cannot tell a home from another location the user
                entered. The bound is the gate's analogue of the run and no
                more: a location beyond a gate standing on another way, a
                street within an estate entered through a gated road, still
                loses its zones, and so does one beyond a second marking. A
                location on a long unmarked road behind a gate on that road
                keeps them, as one on a long marked road reached along the run
                does under RD-072. The leg to the location stays a warned leg
                FR-129 admits; the ruling is about zones only.
Rung:           n/a — an Owner ruling, asked because it bounds a safety
                exclusion. The scope reading, every location the user entered
                and not the home alone, rests on rung 4, RD-072's scope. The
                bound, a barrier on the way the location lies on, rests on
                rung 4, FR-126's run being the location's own stretch of
                marked way to the first way not so marked, and on rung 7, the
                most conservative reading of "the gate and driveway": a
                driveway mapped as two ways with the gate on the outer one
                loses its zones, which errs toward the exclusion.
Affects:        FR-137: statement, first and third criteria,
                `Verification`, `Volatility`, `Risk`, `Rationale`; #275 gains
                AC10 and withdraws AC4, whose case AC10 decides the other way.
```

## RD-077 — May the user place a stop on an uncertain restricted candidate's marker before its restriction reason is stated?

```
Date:           2026-11-15
Decided-by:     the Owner, answering an AskUserQuestion item put by
                `@engineering-lead` in
                https://github.com/Caisesiume/TurfGPS/pull/274#issuecomment-6894152233,
                relayed in
                https://github.com/Caisesiume/TurfGPS/pull/274#issuecomment-6897254865
                as: (3) N9: "Yes, allow it", against the lead's
                recommendation. The user may place a stop on a customers-only
                car park's marker before its restriction reason is known, and
                the uncertainty label stays visible. Raised as N9 by the
                safety verdict at PR #274's head `7272346`
                (`#issuecomment-6894145362`), which asked that the restriction
                reason be stated before FR-139 places anything on such a
                marker.
Question:       FR-138 offers, as uncertain, a stopping position the system
                chose on a parking area whose own feature is marked
                customers-only, and the review's statement of the restriction
                it found is owed with the uncertain bucket's other reasons.
                May the user place a stop on its marker before that reason is
                stated?
Interpretation: **Yes.** FR-139 is not conditioned on the restriction reason:
                a stop the user places on the marker of a candidate the system
                offered as uncertain is recorded as the user's whether or not
                the reason is yet stated. The condition the Owner attached is
                FR-141: the placed stop is shown with the uncertainty the
                candidate was offered with, so placing it never makes the
                position look established. The stated reason stays owed with
                the uncertain bucket's other reasons, as before.
Rung:           n/a — an Owner ruling on a safety-path presentation, against
                the lead's recommendation. That "stays visible" binds the
                placed stop, and not only the candidate left beside it, rests
                on rung 1, `SPECIFICATION.md § Requirements the data cannot verify`
                requiring a proposed stop whose legality cannot be established
                to be labelled as such, which a stop placed at an uncertain
                position is.
Affects:        FR-139: `Rationale`; FR-141, filed; #278 gains AC5,
                appended, and `Resolves:` gains FR-141.
```

## RD-078 — Does accepting a stopping position the system offered on its own marking serve it?

```
Date:           2026-11-15
Question:       RD-074 has accepting a customers-only car park the system
                offered serve nothing "(FR-136)". The safety verdict at PR
                #274's head `7272346` (`#issuecomment-6894145362`, N9) shows
                that FR-136 refuses only a position a car reaches only across
                a marking: one drawn as a point, with nothing marked between
                it and the road, is served on acceptance, and one drawn as an
                area is dropped through its own aisles (FR-128). Which one
                outcome holds?
Interpretation: **Accepting it serves it in neither geometry.** FR-140 serves
                no stopping position the system chose on a feature
                establishing it that the map data itself marks as private or
                access-restricted, drawn as a point or as an area; the stop is
                had only by the user placing one there (FR-139), which the
                Owner allows on its marker before its reason is stated, its
                uncertainty shown (RD-077). That the review makes placing, and
                not accepting, the act on such a candidate is owed with the
                interaction #278 drafts and the uncertain bucket's stated
                reasons; FR-140 makes the outcome one, so the review can say
                it once. This supersedes RD-074's "serves nothing (FR-136)"
                and leaves the rest of RD-074 standing.
Rung:           1, explicit specification:
                `SPECIFICATION.md § What establishes a stopping position`
                holds that where the data records a restriction against the
                feature itself "the feature does not establish a position",
                that the position falls to uncertain "so the user may still
                place the stop there and have it recorded as user-chosen", and
                that this paragraph "is what refuses the restricted stop". The
                section refuses the system's restricted stop and keeps it
                reachable by the user's placement, and nothing in it turns on
                how the feature is drawn. Rung 4 agrees: #278's notes already
                read acceptance as serving nothing and placement as what
                serves it, and FR-136 holds an accepted position the system's.
                Rung 7 settles the direction: the other single outcome,
                serving both, would lift FR-127's and FR-128's refusal for a
                stop the system chose inside a private area, a loosening of a
                safety exclusion that is the Owner's alone.
Affects:        FR-140, filed; FR-138 and FR-136: `Rationale`; #276 gains AC7,
                appended, and `Resolves:` gains FR-140; #278: notes.
```

## RD-079 — Are zones the system chose taken along a warned leg a location the user entered requires, a stop of its own on that leg included?

```
Date:           2026-11-15
Decided-by:     the Owner, answering an AskUserQuestion item put by
                `@engineering-lead` on S4 of the safety verdict at PR #274's
                head `ce90ea1` (`#issuecomment-6897526469`), against the
                lead's recommendation of typed locations only
                (`#issuecomment-6897549965`), relayed verbatim in
                https://github.com/Caisesiume/TurfGPS/pull/274#issuecomment-6897625223.
                The answer, verbatim: "To put it clearly. The app never
                automatically suggest zones and routes along private roads,
                but if you place a stop or so that requires a private road to
                get to the placed out stop, then the route is okay to have
                zones along it (but we will still show a warning about the
                fact the route requires going on private roads." The follow-up
                clarification, verbatim, chose the option "Any stop on that
                route", whose description read: "Zones along the warned route
                may be added even if the stop for them is on the private
                stretch you already accepted. Still no detours onto other
                private roads." This entry records a ruling made elsewhere. It
                supersedes RD-070's "No", RD-072's "one reachable solely by a
                warned leg loses them", RD-076's bound to a barrier standing
                on the way the location lies on, RD-068's first edge where a
                stop the system chose lies within the warned leg's bound, and
                RD-074's "never offered" and its owed case there, and leaves
                the rest of each standing.
Question:       S4: FR-137 kept the zones of a location the user entered
                behind a gate standing on its own way and took them from one
                behind a gate on another, and RD-076 widened the first to
                every location the user entered on the premise that the system
                cannot tell a home from another such location, which is false
                for a stop the user placed. The scenario: a stop placed past a
                gate marked private on an unsplit service road, one warned leg
                confirmed, and the planner's own ranked zones hung on that
                stop. Are zones the system chose taken along a warned leg that
                a location the user entered or placed requires, and how far
                does that reach?
Interpretation: **Yes, along the warned leg and no further, and the warning
                stays.** Where every connection between two locations the user
                entered, with none between them, crosses a marking beyond
                FR-126's run, the system may take zones it chose along the
                warned leg joining them: from a stop at either location,
                whoever entered it and however, and from a stopping position
                it chose along that leg, the private stretch the user confirms
                included. The legs between the two locations then together
                cross no marking the warned leg directly joining them would
                not, and run along no way a car reaches only across a marking
                other than the ways that leg runs along and the ways within a
                parking area establishing a stop: a stop behind a second gate,
                or further into a gated site than the warned leg goes, is a
                detour onto another private road and is refused. Every leg
                between them that crosses a marking is a warned leg,
                identified, shown, warned of and confirmed as FR-131 to FR-134
                oblige. Off a warned leg nothing changes: in a journey whose
                locations the user entered need no warned leg, no zone and no
                stop the system chose behind a marking is proposed, and the
                run FR-126 admits keeps its zones (RD-072) and admits a stop
                the system chose only on a warned leg. A stop the system
                offered stays the system's when accepted (RD-069), so an
                acceptance never causes a warned leg of its own. A public stop
                just past an origin behind a gate, which RD-074 left owed to
                `Review and replacement`, is now joined by warned legs within
                the bound. FR-129 states the bound once; FR-137 is rewritten
                to it; FR-125, FR-126, FR-127, FR-128, FR-136 and FR-138
                except a stop a warned leg FR-129 admits reaches.
Rung:           n/a — an Owner ruling, asked because it bounds a safety
                exclusion and because PR #274 stayed blocked after its third
                cycle (`team-protocol § Escalation and human judgement`).
                Three readings are the team's. That "the warned route" is the
                warned leg directly joining the two locations, whose markings
                bound the legs a stop divides it into, rests on rung 4, FR-129
                and FR-130 already fixing which connection a warned leg takes.
                That "no detours onto other private roads" also bars a way
                behind a marking that the leg does not run along, though the
                map data marks only the gate before it, rests on rung 7: a
                gate mapped on an unmarked road is the commonest mapping S4
                names, and without the bound every stop past the same gate
                would ride on one confirmation. That a stop on FR-126's run is
                admitted on a warned leg and on no other rests on rung 4,
                FR-131 naming the run as part of the warned leg the user
                confirms, and on rung 7, an unwarned run carrying no warning
                to keep. `SPECIFICATION.md § Enforceable exclusions`, as PR
                #274 drafts its last bullet, reads true unchanged: the route
                between the two locations crosses the area only as a warned
                route, and a stop along it adds no crossing.
Affects:        FR-137: title, statement, criteria, `Verification`,
                `Volatility`, `Risk`, `Rationale`. FR-129: statement, second
                criterion and a new third, `Verification`, `Volatility`,
                `Risk`, `Rationale`. FR-138: statement, first criterion and a
                new fourth, `Verification`, `Depends-on`, `Volatility`,
                `Risk`, `Rationale`. FR-126: statement, second criterion,
                `Verification`, `Depends-on`, `Volatility`, `Rationale`.
                FR-125, FR-127, FR-128 and FR-136: one criterion each,
                `Verification`, and `Rationale` or `Volatility`. The term
                register's `warned leg`. #271, #275, #276, #256 and #253 gain
                cycle-5 criteria or readings, appended; #275 withdraws AC3,
                AC6, AC7 and AC10's second case.
```

## RD-080 — Is the warned leg's bound measured over ways or the parts driven, over which markings or how often, and against which leg?

```
Date:           2026-11-15
Question:       The safety verdict at PR #274's head `63b8b65`
                (`#issuecomment-6898179688`) found, as S5, that RD-079's bound
                and FR-129's statement count way objects, "the ways that
                warned leg runs along": on an unsplit service road with a gate
                node on it, the user's stop partway along it and the same way
                running on into the site, a parking area beside that way past
                the stop fails neither bound, so the planner drives the user
                deeper than their stop for a zone it chose. As N16, the bound
                counts which markings are crossed and not how often, so a
                journey can leave and re-enter through the gate the user
                confirmed once. As N18, where FR-130 leaves two connections
                crossing markings alike, "the warned leg directly joining the
                two" is not one fixed leg, and the planner could pick the
                private road carrying its own zones. How is the bound
                measured?
Interpretation: **Over the parts of ways driven, over how often, and against
                the leg produced with no stop.** The legs between two
                locations the user entered, where a stopping position the
                system chose divides the warned leg, together pass no barrier
                so marked, and drive along no part of a way that is so marked
                or that a car reaches only across such a way or barrier, more
                times than the warned leg the system would produce joining the
                two were no stop between them passes that barrier or drives
                along that part; a part not itself so marked within a parking
                area establishing a stop is excepted. A part that leg never
                drives is driven by it zero times, so this one bound carries
                RD-079's two: no marking the leg would not cross, and no way
                behind a marking that it does not drive. It holds however the
                map data splits its ways; it bars leaving and re-entering
                through the gate the user confirmed; and the leg it compares
                with is fixed by the two locations alone, so a choice among
                connections that cross markings alike is never made for a
                zone. This supersedes RD-079's sentence beginning "The legs
                between the two locations then together cross no marking" and
                its second team reading, and leaves the rest of RD-079
                standing.
Rung:           4, existing requirements and decisions: RD-079 records the
                Owner's "the private stretch you already accepted", a part of
                the route the user drives and not a map object, and FR-131
                already names a warned leg's "marked stretches" as parts of
                it; and FR-130's `Rationale` leaves which connection a warned
                leg takes unobliged, so the bound must read the leg as
                produced rather than any leg FR-130 admits. Rung 7, the most
                conservative reading, settles the rest: the Owner's "never
                automatically suggest zones and routes along private roads"
                and "no detours onto other private roads" refuse every
                private driving the user's locations do not cause, and a
                second pass through the confirmed gate, a part past the
                user's stop, or a tied connection taken for its zones is
                each such driving, chosen by the system. No Turf mechanic is
                read and no constant is introduced.
Affects:        FR-129: statement, second and third criteria,
                `Verification`, `Volatility`, `Risk`, `Rationale`. FR-137:
                title (N19), second and third criteria, `Verification`,
                `Volatility`, `Risk`, `Rationale`. FR-138: first and fourth
                criteria, `Verification`, `Volatility`, `Rationale`. #271,
                #275 and #276 gain cycle-6 criteria, appended.
```

## RD-081 — Which parking area's unmarked parts does the warned leg's bound except, and on which legs?

```
Date:           2026-11-15
Question:       The safety verdict at PR #274's head `0e1fa56`
                (`#issuecomment-6898726557`) found, as S6, that the exception
                RD-080 and FR-129 carry, "a part not itself so marked within a
                parking area establishing a stop between them", covers every
                parking area holding any stop, on every leg, with nothing
                tying it to the stretch the user accepted. The scenario: a
                gate node on an unmarked site road, the user's stop behind it,
                a parking area X beside the stretch and a second, Y, reached
                only through X's aisles, both unmarked. With a stop the system
                chose in each, the route through X into Y and back passes the
                gate once and drives each part of the stretch once, every
                aisle of X and Y is excepted, and FR-129 admits it: the driver
                is sent deeper into the gated site than the stretch they
                accepted, for a zone the planner chose. As N20, FR-129's
                "those legs together" bound only the legs crossing a marking;
                as N21, its statement did not carry RD-080's "fixed by the two
                locations alone". Which parking area is excepted, and on which
                legs?
Interpretation: **Only the parking area that meets the stretch, and only on
                the legs to and from its own stop.** A part not itself so
                marked within the parking area establishing a stop between the
                two locations the user entered is excepted from the bound only
                where a driving leg to or from that stop drives it, and only
                where a part within that parking area meets a part that the
                warned leg produced with no stop between them drives: a car
                turns from the one onto the other with no other part between
                them. A parking area reached only through another's aisles
                meets no part that leg drives, so its parts count, and that
                leg drives them zero times; a parking area that meets the
                stretch, crossed on a leg to some other stop, counts on that
                leg in full. The bound counts every driving leg between the
                two locations, not only those crossing a marking (N20), and
                the leg it compares with is one the two locations alone fix
                (N21). A parking area joined to the stretch only by a
                connector way outside it stays refused, the verdict's N22,
                which refuses more than the ruling needs and is the Owner's to
                narrow; it is recorded and not changed here. This supersedes
                RD-080's sentence beginning "a part not itself so marked
                within a parking area establishing a stop is excepted" and
                leaves the rest of RD-080 standing.
Rung:           7, the most conservative reasonable reading, on rung 4's
                RD-079: the Owner's "even if the stop for them is on the
                private stretch you already accepted" serves a stop beside
                that stretch, and "no detours onto other private roads"
                refuses any private driving the user's locations do not cause.
                A parking area reached through another is further into the
                site than the stretch, and a parking area crossed on the way
                to a different stop is driving for that other stop and not for
                its own, so neither is excepted. No Turf mechanic is read and
                no constant is introduced.
Affects:        FR-129: statement, second and third criteria, `Verification`,
                `Volatility`, `Risk`, `Rationale`. FR-137: `Volatility`,
                `Rationale`. #271 gains cycle-7 criteria, appended.
```

## RD-082 — What may the legs between two locations the user entered use behind a marking, and which parking area establishes a stop?

```
Date:           2026-11-15
Question:       The safety verdict at PR #274's head `c0dc9d4`
                (`#issuecomment-6898905785`) found, as S7, that RD-081's
                test, "a part within that parking area meets a part that the
                warned leg produced with no stop between them drives", is
                wider than RD-081's own claim that a parking area reached only
                through another's aisles meets no part that leg drives: that
                leg also drives the public road up to the gate, so a staff car
                park Y whose entrance, before its own marked gate, meets that
                road "meets" the leg, and with stops in a visitor car park X
                beside the stretch on both sides of a stop in Y the route runs
                through X into Y, its aisles excepted; the same holds where
                Y's own entrance from the stretch is marked. As N23, "the
                parking area establishing that stop" assumes one, where the
                map data may nest or overlap parking areas. As N24, FR-138's
                `Volatility` omitted RD-081. The lead observed that S5, S6 and
                S7 share a root: the bound is written as exceptions to a
                count, and each exception leaks. What may the legs use, and
                which parking area establishes a stop?
Interpretation: **A list of what the legs may use behind a marking, and
                nothing else.** Where a stopping position the system chose
                divides the warned leg between two locations the user entered,
                the driving legs between them together pass a barrier so
                marked, or drive along a part of a way that is so marked or
                that a car reaches only across such a way or barrier, only
                where (i) the warned leg the system would produce joining the
                two were no stop between them passes that barrier or drives
                along that part, and no more times than it does; or (ii) the
                part is not itself so marked, lies within a parking area
                establishing a stop between them, is driven on a leg to or
                from that stop, and that parking area meets the stretch: a car
                turns directly, past no barrier so marked, onto a part within
                it not itself so marked from a part that leg drives that is so
                marked or that a car reaches only across a marking. Meeting a
                public road that leg drives is not meeting the stretch, nor is
                meeting it only along a marked part or past a marked barrier
                of the parking area's own. Where a stop lies within more than
                one parking area, nested or overlapping, each establishes it
                and each is tested on its own, so a part is admitted under
                (ii) only within one of them that meets the stretch (N23).
                FR-137's and FR-138's `Volatility` cite this entry and RD-081
                (N24). This supersedes RD-081's sentence beginning "and only
                where a part within that parking area meets a part" and its
                claim that a parking area reached only through another's
                aisles meets no part that leg drives, and leaves the rest of
                RD-081, the pass count of RD-080 and RD-081's N22 standing.
Rung:           7, the most conservative reasonable reading, on rung 4's
                RD-079: "even if the stop for them is on the private stretch
                you already accepted" names the stretch, the private part of
                the route, and not the public road leading to it, and "no
                detours onto other private roads" refuses a parking area
                entered through a marking of its own or through another's
                aisles. Written as what may be used rather than as what is
                excepted from a count, nothing behind a marking is admitted
                that the list does not name. N23 rests on rung 1:
                `SPECIFICATION.md § What establishes a stopping position`
                makes a position established by "a feature that is itself a
                place to stop", and nothing in it makes that feature unique,
                so every parking area containing the position is one; rung 7
                then admits the parts within any one that meets the stretch
                and none within one that does not, so the driver never leaves
                a parking area beside the stretch. No Turf mechanic is read
                and no constant is introduced.
Affects:        FR-129: statement, second and third criteria,
                `Verification`, `Volatility`, `Risk`, `Rationale`. FR-137:
                `Volatility`, `Rationale`. FR-138: `Volatility`. #271 gains
                cycle-8 criteria, appended.
```

## RD-083 — Which unmarked parts within a parking area that meets the stretch may the legs use?

```
Date:           2026-11-15
Question:       The safety verdict at PR #274's head `6ffb2b8`
                (`#issuecomment-6900595542`) found, as S8, that RD-082's
                entry (ii) admits every unmarked part within a parking area
                that meets the stretch, where meeting asks only that a car
                turn, past no marked barrier, onto some unmarked part within
                it. The scenario: a staff car park Y whose outline reaches the
                stretch, its entrance way carrying a gate node marked private
                a few metres inside the outline, so the metres before the gate
                are an unmarked part within Y that a car turns onto directly;
                Y's aisles beyond the gate join a visitor car park X's aisles
                through an unmarked link. With stops the system chose in X on
                both sides of one in Y, the route runs from the stretch
                through X and the link into Y and back, passes no barrier,
                drives only unmarked parts within X or Y, and FR-129 admits
                it. As N25, a single parking area drawn around both car parks,
                with no marking between them, or drawn over a whole site's
                unmarked roads, is still admitted whole. Which parts within a
                parking area that meets the stretch may the legs use?
Interpretation: **The set a car reaches from where it meets, and nothing
                else.** Under RD-082's (ii), the unmarked parts within a
                parking area establishing a stop that the legs to and from
                that stop may use are exactly the part onto which a car turns
                directly, past no marked barrier, from a part the warned leg
                with no stop between the two locations drives that is marked
                or that a car reaches only across a marking, and every part a
                car reaches from such a part along unmarked parts within that
                parking area, past no marked barrier. A part within the
                parking area that a car reaches from there only past a marked
                barrier, or only along a marked part, or only through parts
                outside the parking area, is not admitted under (ii), so a
                gate the map data places inside the outline rather than on it
                closes the set where it stands, and an open link to another
                parking area does not reopen it under that parking area. Each
                parking area establishing a stop is still tested on its own
                (RD-082's N23). N25 is recorded, not changed: one parking area
                drawn around two car parks with no marked barrier and no
                marked part between them is one parking area, and one drawn
                over a site's unmarked roads admits every part of them a car
                reaches within it from where it meets the stretch, past no
                marked barrier, so where Y's gated aisles, the link and X all
                lie within one larger parking area that meets the stretch, the
                larger one admits the aisles beyond Y's gate, because nothing
                in the map data separates what the driver passes; the safety
                verdict judges it non-blocking. This supersedes RD-082's (ii) in its
                words "and that parking area meets the stretch" as the whole
                condition on the part, and leaves the rest of RD-082, RD-081's
                legs-to-and-from rule and N22, and RD-080's count standing.
Rung:           7, the most conservative reasonable reading, on rung 4's
                RD-079: "even if the stop for them is on the private stretch
                you already accepted" serves the part of a parking area the
                driver enters from that stretch, and "no detours onto other
                private roads" refuses the parts of it that lie past a marked
                barrier of its own, which a set measured from the meeting
                excludes wherever the barrier stands. N25 rests on rung 2:
                `Architecture.md § D5` builds the data plane from an OSM
                extract, which holds nothing that divides one mapped parking
                area into two where no marking stands, so a division nothing
                maps cannot be required. No Turf mechanic is read and no
                constant is introduced.
Affects:        FR-129: statement, second and third criteria,
                `Verification`, `Volatility`, `Risk`, `Rationale`. FR-137:
                `Volatility`, `Rationale`. FR-138: `Volatility`. #271 gains
                cycle-9 criteria, appended, and AC15(b) is read with them.
```

## RD-084 — Is a negative additional time reported as it stands, or clamped at zero?

```
Date:           2026-11-15
Question:       Raised on #7 while PR #289 built FR-008: where a journey
                alternative's estimated duration, the time at its Turf stops
                included, falls below that of the general route it is built
                on, as when the routing provider answers the journey through a
                stop as quicker than the base's own legs, is its additional
                time reported as the negative difference, or clamped at zero?
Interpretation: **Reported as it stands, with no clamp.** The additional time
                is the alternative's estimated duration less its general
                route's, whatever its sign. The total FR-061 tests is the
                general-route deviation and this figure together, so
                unclamped it is the alternative's estimated duration less the
                fastest conventional route's, which is the time the driver
                adds; clamped, it would overstate that time by the amount
                discarded, and the two quantities FR-062 retains would no
                longer sum to it. A leg answered as taking less than no time
                is a different case: it is refused where it is produced, and
                that stands.
Rung:           1, explicit specification, with rung 4.
                `CalculationSpecification.md § Additional journey time` defines
                the figure as "Turf-enhanced journey duration − baseline
                journey duration", with no floor; FR-008's first criterion
                makes the cost equal that difference, and FR-062's first makes
                its two quantities sum to the total FR-061 tests, which a
                clamp on one of them breaks. The tree agrees at `f54ee08`:
                `service/internal/planner/cost.go:154` returns the difference
                unclamped, and a clamp there fails
                `TestAnAlternativeIsChargedItsDurationLessItsBase`. No Turf
                mechanic is read and no constant is introduced.
Affects:        FR-008: `Rationale` gains the reading. FR-061 and FR-062 read
                it, unchanged.
```

## RD-085 — Does a zone captured twice in one journey count once toward its Turf value?

```
Date:           2026-11-15
Decided-by:     the Owner, answering an AskUserQuestion item put by
                `@engineering-lead` on PR #291, relayed in
                https://github.com/Caisesiume/TurfGPS/pull/291#issuecomment-6902611057.
                The relay, verbatim: "Owner decision (AskUserQuestion,
                2026-11-15): **counts once**. Once a zone is taken it is held,
                so a second visit in the same journey gains nothing, and the
                value sums distinct zones. The PR's behaviour stands. The
                analyst records it as a decision entry once #274 frees
                docs/Requirements." This entry records a ruling made
                elsewhere.
Question:       Where a journey alternative holds two Turf stops that capture
                the same zone, does its Turf value under FR-007 count that
                zone once, or once per stop?
Interpretation: **Once.** A journey alternative's Turf value sums over the
                distinct zones it captures, and a second stop at a zone
                already captured in the same journey adds nothing to it. Only
                the value collapses: FR-009 still charges each stop its time,
                so a repeated stop costs what it costs and gains nothing.
Rung:           n/a — Owner ruling, and no rung is claimed. Rung 1 stopped
                short: `SPECIFICATION.md § The journey as an optimization problem`
                derives value from "the zones it captures" and is silent on a
                zone captured twice, and whether a second take of a zone in
                one journey earns anything is a Turf mechanic, never inferred
                (`safety-path-checklist § Domain facts are verified, not inferred`),
                so the question was the Owner's.
Affects:        FR-007: `Rationale` cites it and `Volatility` is added; its
                first criterion's "the same set of zones" reads with it.
                `service/internal/planner/value.go` at `f54ee08` already
                counts each zone once.
```

## RD-086 — Which record obliges the ceiling to be tested at the figures of a leg avoided around a marking?

```
Date:           2026-11-15
Question:       The safety verdict's N4 on PR #270
                (`#issuecomment-6887632946`), routed by the lead to #7
                (`#issuecomment-6887637367`): where the planner requests a
                leg again around a marking and serves the avoided answer, the
                time ceiling has to be checked on that answer. PR #289 built
                the cost half, an avoided leg carrying the time of the answer
                that passed. Which record obliges the ceiling half, and in
                what words?
Interpretation: **FR-045, as a fourth criterion.** Given a produced journey
                alternative one of whose legs FR-125 produced on a connection
                avoiding a marking, and whose additional time exceeds the
                ceiling at the figures of that connection though not at those
                of the connection it avoided, when recommendations are
                offered, then that alternative is not among them. FR-045's
                statement is unchanged; the criterion names the branch on
                which a check reading the earlier, quicker figure passes every
                other criterion. The cost half needs no record of its own:
                FR-008 measures the alternative from the legs it holds, and
                `service/internal/planner/cost_test.go:307` proves an avoided
                leg is costed at the answer that passed.
Rung:           2, architecture constraints, with rung 4.
                `Architecture.md § The route check` states, under "Only a
                built, checked leg's figures count", that the check against
                `CalculationSpecification.md § The absolute additional-time ceiling`
                reads the time of the leg that passed the route check "and
                never the figure of a leg before it was avoided"; FR-045 is
                the record that forbids offering above the ceiling, so the
                criterion is its. No constant is introduced and no Turf
                mechanic is read.
Affects:        FR-045: `Verification`, a fourth criterion, `Depends-on`
                gains FR-125, `Volatility` added, `Rationale`. #50 is to gain
                the matching AC4; that edit is the Owner's.
```

## RD-087 — Does the access-marking load read, refuse or pass an area relation whose marking sits on a member way?

```
Date:           2026-11-16
Question:       The safety sentinel's N1 on PR #296
                (`#issuecomment-6904272862`), filed as #301: the loader takes
                a `type=multipolygon` or `type=boundary` relation as an area
                only where the relation itself carries one of the twelve
                access keys. In the older tagging the feature's tags sit on
                the outer ring's ways instead; where those are open ways, each
                is read as a way and none as an area, so the area is never
                stored and the unmarked ways inside it route as public road.
                What does the load do with such a relation?
Interpretation: **It fails the load, naming the relation and the member way.**
                An old-style area relation is a relation of a type the loader
                reads as an area that carries no tag other than `type`,
                `name` and its `name:*` forms, and the housekeeping keys
                `created_by`, `source`, `source:*`, `note`, `note:*`, `fixme`
                and `FIXME`, and that has at least one member way which
                carries any of the twelve access keys and which the loader
                does not itself take as an area. The list of keys is a floor:
                adding a key can only make more relations old-style, so it
                fails more loads and lets nothing through, and removing one is
                a change to a safety rule. The guard reads no member role,
                because the loader reads none. Taking the member way's tags as
                the area's is not this reading; if the six-country extract
                turns out to hold real instances, that reading is a separate
                proposal to the lead.
Rung:           7, the most conservative reasonable interpretation, for the
                list of keys; the outcome rests on rung 2:
                `Architecture.md § Loading from the extract the tiles are built from`
                fails the load on a feature carrying the keys that the loader
                cannot draw. The sentinel found no instance in the Swedish
                data (Overpass, 2026-11-16), and the other five countries of
                `Architecture.md § D5` are uncounted. No Turf mechanic is read
                and no constant is introduced.
Affects:        FR-128, through the area features its `Volatility` leaves to
                `Architecture.md § What the tables hold`; its text is
                unchanged and it gains #301. #301, new.
                `Architecture.md § Loading from the extract the tiles are built from`
                and `Architecture.md § What the tables hold`, edited by the
                PR closing #301.
```

## RD-088 — Is a closed highway way that also carries an area-only tag an area?

```
Date:           2026-11-16
Question:       The safety sentinel's N3 on PR #296
                (`#issuecomment-6904272862`) and the critic's N3
                (`#issuecomment-6904384442`), filed as #302: a closed way
                carrying a `highway` key is an area only where it is tagged
                `area=yes` or carries one of the four area-only `highway`
                values. A closed `highway=service` ring that also carries
                `amenity=parking` and `access=customers` is read as a marked
                way only, so a leg along the ring is refused while the aisles
                it encloses route as public road. Is such a way also an area?
Interpretation: **Yes, and it stays a way.** A closed way carrying a `highway`
                key is also an area where it also carries a tag, other than
                its `highway` tag, that OpenStreetMap's wiki documents on
                areas and never on ways: a tag whose `Tag:<key>=<value>` page
                states `onWay = no` and `onArea = yes`, or, where the tag has
                no page of its own, whose `Key:<key>` page does. `area=no`
                removes nothing from the set: a closed way without a `highway`
                key is an area whatever its `area` value, and a closed way
                read here is treated the same way. The set is read over a
                recorded population, at least every tag carried besides
                `highway` by a closed way carrying a `highway` key and any of
                the twelve access keys in the extract of
                `Architecture.md § D5`; a tag outside that population is not
                in the set until the reading is redone.
Rung:           5, existing system behaviour: the method that set the four
                area-only `highway` values in
                `Architecture.md § What the tables hold`, applied to the
                way's other tags; with rung 7, the most conservative
                reasonable interpretation, since adding a feature to the area
                set can only refuse more legs and that section records
                narrowing the set as a change to a safety rule. The fact the
                case rests on was read, not inferred: taginfo's `wiki_pages`
                for `amenity=parking`, read on 2026-11-16, gives the English
                page `on_way: false`, `on_area: true`. The sentinel counted 12
                such closed ways in the Swedish data, the only car-relevant
                marked one a `highway=construction` way (818574392), which is
                not routed. No Turf mechanic is read and no constant is
                introduced.
Affects:        FR-128, as `DECISIONS.md § RD-087` does; its text is unchanged
                and it gains #302. #302, new.
                `Architecture.md § What the tables hold` and
                `service/internal/accessload/read.go`, edited by the PR
                closing #302.
```

## RD-089 — Does a site relation carrying a marking mark what it groups?

```
Date:           2026-11-16
Decided-by:     the Owner, answering an AskUserQuestion item put by
                `@engineering-lead` on #303 (`#issuecomment-6904544956`),
                relayed in
                https://github.com/Caisesiume/TurfGPS/issues/303#issuecomment-6904613397.
                The relay, verbatim: "Owner decision (AskUserQuestion,
                2026-11-16): **yes, mark its parts** (the recommendation as
                stated above: perimeter area marked; way members marked, ways
                as ways and areas as areas; node members not; no hull without
                a perimeter; a site not readable whole fails the load). Routed
                to the analyst for the decision entry, FR-128 amendment or new
                FR, and replacing this story's _Pending_ line." This entry
                records a ruling made elsewhere, with five edges the ruling
                leaves open decided on the ladder below.
Question:       Does a `type=site` relation carrying a marking (the most
                specific of the four keys of `DECISIONS.md § RD-059` carrying
                a value outside the permissive set, as `DECISIONS.md § RD-063`
                reads it, with `DECISIONS.md § RD-064` to
                `DECISIONS.md § RD-066`) mark what it groups?
                `SPECIFICATION.md § Enforceable exclusions` forbids a route
                through areas the map data marks and says nothing of a site,
                and `Architecture.md § What the tables hold` says a site is
                not an area and is not read as one.
Interpretation: **Yes: a marked site marks its parts, filed as FR-142.** The
                ruling's parts, as #303 proposed them: (a) where the site has
                a member in the role `perimeter` that is a closed way or an
                area relation, the area that member encloses is an area
                carrying the site's marking; (b) every way member carries the
                site's marking, an open way as a marked way and a closed way
                or an area relation the loader takes as an area as a marked
                area, and node members are not read; (c) no hull is drawn
                round a site without a perimeter, and a marked site the file
                cannot read whole fails the load. Five edges are read on the
                ladder. First, FR-142 treats what a marked site groups as so
                marked on its own feature for the records FR-128 names, for
                FR-128 itself and for FR-140, so the rule, the Owner's
                exception and its bound are stated once; the walking access
                path's half stays owed with FR-075, as FR-128's does. Second,
                a member's own keys, permissive or more specific, do not lift
                the site's marking. Third, a closed way member the loader does
                not take as an area is marked as the way it is. Fourth, a
                marked site naming a relation member that is not an area
                relation fails the load, naming the site and the member, as an
                area relation naming a relation does; a node member is passed
                over, as an area relation's is. Fifth, an area a marked site
                groups that is a parking area is one whose own feature is so
                marked for FR-140; whether a node member that is a parking
                area drawn as a point is so marked for FR-140 alone stays owed
                with the parking areas
                `Architecture.md § Still owed by this document` lists.
Rung:           n/a for the ruling — Owner ruling, asked by the lead on the
                analyst's question in #303. Rung 1 stopped short:
                `SPECIFICATION.md § Enforceable exclusions` is silent on a
                site, and whether a marking on a grouping relation binds what
                it groups is product intent the four documents leave
                undefined. The first edge rests on rung 4, existing
                requirements: FR-128 states the member for an area in these
                terms (`DECISIONS.md § RD-060`'s first edge), and the walking
                access path's half on rung 6, as `DECISIONS.md § RD-060`'s
                fourth edge does. The second rests on rung 2:
                `Architecture.md § What the tables hold` holds that a way's
                keys never lift the marking of an area enclosing it, with
                rung 4, `DECISIONS.md § RD-060`'s third edge. The third rests
                on the ruling's own words, every way member, with rung 7. The
                fourth rests on rung 2:
                `Architecture.md § Loading from the extract the tiles are built from`
                refuses an area relation naming a relation and passes over a
                node member, and the ruling's (c) reads a site the same way;
                with rung 4, `DECISIONS.md § RD-087`, which fails rather than
                reads. Site 11224474, the one site in the Swedish data
                carrying a marking, names 16 ways, one node and no relation
                (OpenStreetMap API, read 2026-11-16), so the edge fails no
                Swedish load. The fifth rests on rung 7 for the area, which
                can only refuse more stops the system chose, a stop the user
                places being untouched (FR-139); its node half is a debt with
                its home named, rung 6. No Turf mechanic is read and no
                constant is introduced.
Affects:        FR-142, new; FR-128 gains #301, #302 and #303 in
                `Resolved-by`, its text unchanged; #303's dependencies,
                `Resolves:` line and criteria AC6 to AC10, appended;
                `Architecture.md § What the tables hold`, edited by the PR
                closing #303 (its AC5).
```

## RD-090 — Do RD-089's second, fourth and fifth edges stand? (supersedes RD-089's second and fourth edges)

```
Date:           2026-11-16
Decided-by:     the Owner, answering three AskUserQuestion items put by
                `@engineering-lead` on PR #305 (`#issuecomment-6904841975`),
                in
                https://github.com/Caisesiume/TurfGPS/pull/305#issuecomment-6910825550,
                relayed by `@engineering-lead`. The relay, verbatim: "Owner
                decisions (AskUserQuestion, 2026-11-16), verbatim options.
                (edge 2) **"Yes, road's tag wins"**, against the lead's
                recommendation: a member road's own permissive tag reopens it
                inside a private site. (edge 4) **"Skip that member"**,
                against the lead's recommendation: a member the load cannot
                draw as an area (a route, another site) is ignored and the
                rest loads. (edge 5) **"Don't offer it (Recommended)"**: a
                parking node member of a private site is private for stop
                offers only and never blocks driving like a gate." This entry
                records a ruling made elsewhere; it supersedes RD-089's second
                and fourth edges, settles the node half RD-089's fifth edge
                left owed, and leaves RD-089 otherwise standing, with four
                edges the ruling leaves open decided on the ladder below.
Question:       RD-089 read five edges of the Owner's ruling on #303 on the
                ladder, and the lead put three to the Owner with the
                analyst's reading as the recommendation
                (`#issuecomment-6904841975`): the second, that a member's own
                permissive keys do not lift the site's marking; the fourth,
                that a marked site naming a relation member that is not an
                area relation fails the load; and the fifth's owed half,
                whether a parking node member of a marked site counts as
                marked for FR-140 only, never as a barrier. Do they stand?
Interpretation: **A member's own access keys lift the marking the site lends
                it; a relation member the load cannot draw as an area is
                skipped and the rest of the site loads; a parking area drawn
                as a point that a marked site names is so marked for FR-140
                alone and is never a barrier, filed as FR-143.** RD-089's
                second edge is superseded: a way member, or an area relation
                member, of a marked site is read as carrying, beside its own
                access keys, each of the twelve access keys of
                `Architecture.md § What the tables hold` that the site carries
                and the member does not, and is marked on the site's account
                exactly where that reading marks it, as `DECISIONS.md § RD-063`
                to `DECISIONS.md § RD-066` read one feature. So under a site
                carrying `access=private`, a member carrying `access=yes`, or
                `motorcar=yes`, is unmarked on the site's account, and a
                member carrying none of the twelve keys is marked, as RD-089
                held. RD-089's fourth edge is superseded: a marked site naming
                a relation of a type the loader does not read as an area (a
                route, a site, a restriction) passes over that member, reads
                nothing it names on the site's account, and loads the rest; a
                site relation so named is still read on its own account, as
                every site is. RD-089's fifth edge stands for the area; its
                node half is settled as FR-143. Four edges are read on the
                ladder. First, a key the site carries that is more specific
                than any the member carries still governs, so under a site
                carrying `motorcar=private` a member carrying `access=yes`
                stays marked, and a member's directional permission never
                lifts a plain marking the site lends, as
                `DECISIONS.md § RD-066` holds of one feature. Second, the
                lift reaches only the marking the site lends a member: the
                area a perimeter member encloses carries the site's marking
                whatever the perimeter member's own keys, and a member way
                within it lies within an area so marked, whose marking a way's
                own keys never lift. A feature marked on any account is
                marked. Third, the skip reaches the member the question named,
                a relation of a type the loader does not read as an area: a
                member the file does not hold still fails the load, as
                RD-089's (c) has it, and an area relation member the loader
                cannot draw
                fails as `Architecture.md § Loading from the extract the tiles are built from`
                fails any feature carrying the keys that it cannot draw.
                Fourth, the node's own access keys are read with the site's as
                a member way's are, so a permission on the node lifts the
                marking the site lends it; and the option "Don't offer it" is
                read as the question put it, FR-140, which serves no stopping
                position the system chose at such a node once accepted, while
                a stop the user places there is not refused (FR-139). Whether
                the review shows such a candidate as uncertain is owed with
                #278, as it is for every parking area on its own marking.
Rung:           n/a for the three answers — Owner ruling, escalated by the
                lead because the second and fourth edges each read a safety
                rule and the fifth's node half had no rung that answered it:
                RD-089 had rested the second on rung 2 and rung 4, the fourth
                on rung 2 and rung 4, and left the node half a debt on rung
                6; the Owner chose against the first two. The first ladder
                edge rests on rung 4, existing requirements: RD-063's
                precedence orders the keys of one feature, and reading the
                member as carrying the site's keys beside its own keeps one
                precedence rather than a second; with rung 7, of the readings
                "road's tag wins" admits, it lifts the fewest markings. The
                second rests on rung 2:
                `Architecture.md § What the tables hold` holds that a way's
                keys never lift the marking of an area enclosing it, with
                rung 4, `DECISIONS.md § RD-060`'s third edge and RD-063's
                sentence that its precedence "does not let a way's own keys
                lift the marking of an area enclosing it", a ruling loosening
                the keys of one feature having been read so once already. The
                third rests on rung 4, RD-089's (c), which the question did
                not reach, with rung 2,
                `Architecture.md § Loading from the extract the tiles are built from`.
                The fourth rests on rung 4, the first edge applied to a node
                member and FR-140's own wording, a parking area "however that
                parking area is drawn"; with rung 7, since reading the node as
                FR-140 alone can only refuse more stops the system chose. No
                Turf mechanic is read and no constant is introduced.
Affects:        RD-089's second and fourth edges, superseded, and its fifth
                edge's node half, settled; FR-142's `Statement`,
                `Verification`, criteria, `Volatility` and `Rationale`;
                FR-143, new; #303, gaining AC11 to AC14 with AC8 and AC10
                superseded, `FR-143` on its `Resolves:` line and a `Basis`
                line; #276, gaining AC11, `FR-143` on its `Resolves:` line and
                a soft dependency on #303;
                `Architecture.md § What the tables hold`, edited by the PR
                closing #303 (its AC5), which reads this entry with RD-089.
```

## RD-091 — Do RD-090's first, second and fourth ladder edges stand? (supersedes RD-090's fourth ladder edge where it reads "Don't offer it" as FR-140)

```
Date:           2026-11-16
Decided-by:     the Owner, answering two AskUserQuestion items put by
                `@engineering-lead` on PR #305 on two of the four edges RD-090
                read on the ladder, and `@engineering-lead`, accepting a third
                without putting it, in
                https://github.com/Caisesiume/TurfGPS/pull/305#issuecomment-6919463842,
                relayed by `@engineering-lead`. The relay, verbatim: "Owner
                decisions (AskUserQuestion, 2026-11-16), verbatim options. (a)
                **"No, area stays closed"**: a member road's own 'yes' reopens
                it only where the site has no outline; inside a private
                outline the road stays refused. This matches the analyst's
                reading (2). (b) **"Leave it out (Recommended)"**: a private
                site's parking-node member is never shown as a suggestion, the
                same as FR-138. This corrects the analyst's reading (3), which
                read it as FR-140, refused once accepted. Lead: reading (1) is
                accepted on the precedence ladder: a more specific key on the
                site, such as motorcar=private, still governs over a member's
                access=yes (RD-063 most-specific-key)." This entry records a
                ruling made elsewhere; it supersedes RD-090's fourth ladder
                edge where that edge reads the option "Don't offer it" as
                FR-140, and with it RD-090's interpretation where it holds the
                node "so marked for FR-140 alone"; it records RD-090's second
                ladder edge as the Owner's and its first as the lead's; and it
                leaves RD-090 otherwise standing, with two edges the ruling
                leaves open decided on the ladder below.
Question:       RD-090 read four edges of the Owner's answers on RD-089's
                edges on the ladder, and the lead took up three, naming them
                the analyst's readings (1) to (3): (1), RD-090's first ladder
                edge, that a key the site carries more specific than any the
                member carries still governs, so under a site carrying
                `motorcar=private` a member carrying `access=yes` stays
                marked; (2), its second, that the lift reaches only the
                marking the site lends a member, so a member way within the
                area the site's perimeter member encloses lies within an area
                so marked whatever its own keys; (3), its fourth, that the
                option "Don't offer it" reads FR-140, which serves no position
                the system chose at a parking node member once accepted. The
                relay quotes the options and not the questions, which are read
                from it. Do the three stand?
Interpretation: **Readings (1) and (2) stand, and reading (3) is superseded: a
                parking area drawn as a point that a marked site names
                establishes no stopping position the system offers, as FR-138
                withholds a position, and it is still never a barrier.**
                Reading (2) now rests on the Owner's "No, area stays closed"
                and no longer on the ladder: within the area a marked site's
                perimeter member encloses, a member way's own permission
                reopens nothing. Reading (1) rests on the ladder, accepted by
                the lead and not put to the Owner. Reading (3) is replaced by
                the Owner's "Leave it out (Recommended)": FR-143 is restated
                to withhold such a position from every offer, as a recommended
                stop, a replacement or a reserve candidate, before a rejection
                or after one, and no longer as FR-140's refusal of a position
                once accepted; a position never offered is never accepted, so
                no FR-140 layer is stated for the node. RD-090's fourth ladder
                edge stands where it reads the node's own access keys with the
                site's, so a permission on the node lifts the marking the site
                lends it, and the Owner's answer in RD-090 that such a node
                "never blocks driving like a gate" stands. Two edges are read
                on the ladder. First, the relay's gloss on (a) has a member's
                own 'yes' reopen it "only where the site has no outline"; read
                alone, a site with a perimeter member would reopen no member,
                even one lying outside the area that perimeter encloses. It is
                read as the option names it, "area stays closed", and as the
                relay says it matches reading (2): what bars the lift is lying
                within the area so marked, so a member way of a site with a
                perimeter member that lies within no area so marked is
                reopened by its own keys, as FR-142's third criterion holds,
                and the gloss is read as describing the case put, a member
                inside the outline. Second, "never shown as a suggestion"
                admits no warned leg: FR-138 offers a position a warned leg
                FR-129 admits reaches because there the marking lies between
                the road and the position, while the Owner puts this marking
                on the position, so the node is withheld whether or not a
                warned leg reaches it. A stop the user places there is not
                refused by FR-143, which reaches only the system's choice
                (FR-139), and with no barrier and no marked way at the node,
                no leg to it is refused or warned on its account.
Rung:           n/a for (a) and (b) — Owner ruling, put by the lead because
                reading (2) reads a safety rule and reading (3) read an option
                naming the offer on a question naming FR-140: RD-090 had
                rested (2) on rung 2 with rung 4, and (3) on rung 4 with rung
                7, and the Owner kept the first and chose against the second.
                Reading (1) rests on rung 4, existing requirements,
                `DECISIONS.md § RD-063`'s most-specific-key precedence and
                `DECISIONS.md § RD-066`, as RD-090 held it; the lead accepted
                it on its own authority, the ladder answering it before the
                Owner's is reached. The first ladder edge rests on rung 4,
                reading (2) as the Owner now holds it and FR-142's third
                criterion, with the option's own words; rung 7 was weighed and
                passed over, since closing every member of a site with a
                perimeter member would lift fewer markings but would read the
                relay's gloss over the option the Owner chose and over the
                reading the relay says it matches. The second rests on rung 4,
                FR-138's `Rationale`, which offers a warned leg's position
                because the marking lies between it and the road, with rung 7:
                the Owner's "never" read whole withholds more stops the system
                chose and lifts no safety exclusion. No Turf mechanic is read
                and no constant is introduced.
Affects:        RD-090's fourth ladder edge, superseded where it reads "Don't
                offer it" as FR-140, and its interpretation's "so marked for
                FR-140 alone"; RD-090's first and second ladder edges,
                recorded as the lead's and the Owner's; FR-143's title,
                `Statement`, `Source`, `Verification`, criteria, `Depends-on`,
                `Volatility`, `Risk` and `Rationale`; FR-142's `Volatility`
                and `Rationale`; #303, gaining AC15, superseding AC14, and
                AC16, testing the edge read on the ladder for (a), both since
                superseded by AC17 and AC18 (RD-092), and a `Basis` line;
                #276, gaining AC12, superseding AC11, and a
                `Basis` line; `INDEX.md`, `TRACEABILITY.md` and `README.md`,
                following the records.
```

## RD-092 — Does a site with an outline reopen a member outside it, does a parking node member's own permission lift FR-143, and is a parking area a marked site names as an area withheld as the point is? (supersedes RD-091's first ladder edge, RD-090's fourth ladder edge where it reads a parking node member's own access keys, and RD-089's fifth edge where it leaves the area to FR-140 alone)

```
Date:           2026-11-16
Decided-by:     `@engineering-lead`, ruling on the remand of PR #305 at
                `11854b2`, its third cycle, on the safety verdict
                https://github.com/Caisesiume/TurfGPS/pull/305#issuecomment-6926886895,
                which blocked on two findings and raised a third as
                non-blocking; the rulings were carried in the lead's dispatch
                to the analyst and posted by the lead on PR #305,
                https://github.com/Caisesiume/TurfGPS/pull/305#issuecomment-6927568570,
                and settle the findings without a new Owner question, the
                first two reading the Owner's answers in
                `DECISIONS.md § RD-091` literally and the third as the lead's
                own reading, for the Owner to see at merge. The rulings,
                verbatim as posted: "B1: follow the Owner's chosen option text
                literally ('The \"yes\" reopens the road only where the site
                has no outline. Inside a private outline the road stays
                refused.'), rung 7, so a site that has an outline reopens no
                member. B2: the node's own permissive key is no exception to
                FR-143; the Owner ruled 'never shown as a suggestion' with no
                exception. N2 (the lead's strict reading, consistent with
                'Leave it out'): a parking area drawn as an area that a marked
                site names is withheld from offers too, the same as the point.
                The Owner sees it at merge." The dispatch also directed the
                records' changes: `FR-142`'s third criterion restated, RD-091's
                first ladder edge superseded by a new entry rather than
                edited, and the exception removed from `FR-143` and from
                RD-090's and RD-091's readings. This entry records rulings
                made elsewhere, with two edges they leave open decided on the
                ladder below.
Question:       The safety verdict at `11854b2` found two readings of the
                Owner's answers looser than the Owner's words, and an
                asymmetry between two drawings of one place. B1: RD-091's
                first ladder edge reopens a member way of a site with a
                perimeter member, by the member's own permission, wherever it
                lies outside the area that member encloses, where the Owner's
                option has a member's own 'yes' reopen it only where the site
                has no outline. B2: RD-090's fourth ladder edge, left standing
                by RD-091, lets a parking node member's own access keys lift
                the marking the site lends it, where the Owner's answer has
                such a node never shown as a suggestion. N2: a parking area
                drawn as an area that a marked site names is offered, shown as
                uncertain and refused once accepted (FR-140), while the same
                place drawn as a point is withheld. Do the two readings stand,
                and is the area withheld as the point is?
Interpretation: **Neither reading stands, and the area is withheld as the
                point is: a marked site relation that names a member in the
                role `perimeter` reopens no member by that member's own access
                keys, inside the area the perimeter member encloses or outside
                it; and a parking area that a marked site relation names
                establishes no stopping position the system offers, drawn as a
                point or as an area, whatever its own access keys.** RD-091's
                first ladder edge is superseded: the Owner's option is read as
                its text says, so a member's own access keys, read with the
                site's as RD-090 reads them, lift the marking the site lends
                the member only where the site names no member in the role
                `perimeter`, and FR-142 is restated so. RD-090's first ladder
                edge, a more specific key the site carries governing, stands
                where a member's keys are still read, a site with no perimeter
                member. RD-090's fourth ladder edge is superseded where it
                reads a parking node member's own access keys with the site's,
                and RD-091's interpretation where it holds that part standing:
                the site's marking alone decides, and a parking node member
                carrying `access=yes` is withheld as one carrying none of the
                keys is; that the node is never a barrier stands, the Owner's
                answer in RD-090. RD-089's fifth edge, which RD-090 left
                standing for the area, is superseded where it leaves a parking
                area a marked site names as an area to FR-140 alone: FR-143 is
                restated to withhold the position such a parking area
                establishes from every offer, as a recommended stop, a
                replacement or a reserve candidate, before a rejection or
                after one, whether or not a warned leg reaches it, drawn as a
                point or as an area, whatever its own access keys. The area
                stays marked for FR-140 where FR-142 marks it, as RD-089 held,
                and FR-140 now has nothing of it the system offered to refuse.
                A stop the user places at either is not refused by FR-143
                (FR-139). Two edges are read on the ladder. First, a site has
                an outline where it names any member in the role `perimeter`,
                whether or not that member is a closed way or an area relation
                the loader draws an area from, so a perimeter member that
                encloses nothing still bars every member's own permission.
                Second, the area's withholding admits no exception the point's
                does not, so a parking area drawn as an area that a marked
                site with no perimeter member names, carrying `access=yes`, is
                withheld from every offer though FR-142 leaves it unmarked for
                the leg; and the site names the parking area where it names as
                a member, in any role, the node, the closed way or the area
                relation that draws it. A parking area lying within a
                perimeter's area that the site does not name is FR-138's, a
                position behind a marking, and not this entry's.
Rung:           n/a for the three rulings — rulings of `@engineering-lead` on
                the safety verdict, none put to the Owner on this pass. RD-091
                had read B1 on rung 4 and passed rung 7 over, which the lead
                ruled against on rung 7, reading the Owner's option text over
                the relay's gloss; RD-090 had read the node's keys on rung 4
                with rung 7, which the lead ruled against on the Owner's
                "never" read with no exception; the third is the lead's own
                reading, on rung 7, since withholding the area as the point is
                withheld lifts no safety exclusion and only withholds more
                stops the system chose. The first ladder edge rests on rung 7:
                the Owner's words name no shape of outline, and reading any
                perimeter member as one lifts the fewest markings. The second
                rests on rung 7 with rung 4: the lead's "the same as the
                point" and FR-143 as B2 restates it, which admit no exception
                for the node's own keys; and RD-089's (a) and (b), which read
                a member's geometry and not its role, for what the site names.
                No Turf mechanic is read and no constant is introduced.
Affects:        RD-091's first ladder edge, superseded; RD-090's fourth ladder
                edge where it reads a parking node member's own access keys,
                and RD-091's interpretation where it holds that part standing,
                superseded; RD-089's fifth edge where it leaves a parking area
                a marked site names as an area to FR-140 alone, superseded;
                FR-142's `Statement`, `Verification`, first and third
                criteria, `Volatility`, `Risk` and `Rationale`; FR-143's
                title, `Statement`, `Verification`, criteria, `Volatility`,
                `Risk` and `Rationale`; #303, gaining AC17 to AC19,
                superseding AC12, AC15 and AC16, and a `Basis` line; #276,
                gaining AC13, superseding AC12, and a `Basis` line;
                `INDEX.md`, `TRACEABILITY.md` and `README.md`, following the
                records.
```

## RD-093 — Which area relation is old-style, what else of one fails the load, and does a marked member way that is itself a road fail it? (supersedes RD-087's interpretation)

```
Date:           2026-11-16
Decided-by:     Four rulings on PR #306, which builds #301, relayed to the
                analyst in `@engineering-lead`'s dispatch on PR #305 at
                `f958460`, its fifth cycle, which directed this entry. Three
                are the lead's. On the developer's question, posted on PR
                #306,
                https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-6919465611,
                verbatim: "Lead ruling on the developer's open question
                (p_true 0.8): an old-style area relation whose member way is
                missing from the file (clipped at the extract edge) fails the
                load. This follows the existing pattern: a missing member of
                an area relation already fails the load (#296), and failing
                closed is the strict direction. It is folded into this PR
                before review." On the safety sentinel's N1 and N2 at
                `e9b757e`,
                https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-6926890689,
                the lead's strict ruling, carried in its cycle-2 dispatch to
                the developer and in this dispatch and not posted as a comment
                of its own, as this dispatch states it: "a relation is
                old-style when it carries no feature-defining key (the OSM
                wiki 'Top-level tag' list, 50 keys), inverting RD-087's
                housekeeping list; an old-style relation's relation members
                fail the load". The fourth is the Owner's, on the developer's
                F1, posted by the lead on PR #306,
                https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-6928965719,
                verbatim: "Owner decision (AskUserQuestion, 2026-11-16),
                verbatim option **"Road tags stay road tags (Recommended)"**,
                whose description read: "If the tagged edge is itself a road,
                its tag stays a road marking (already enforced on that road)
                and doesn't make the zone old-style. Only non-road edges
                carrying a tag trigger the check. Sweden loads; the ice road
                stays closed to cars." This settles the developer's F1
                (relation 14945917, Luleå). The analyst records it, and the
                reversed feature-key test, in PR #305 as a new RD entry
                superseding RD-087's interpretation (F2)." This entry records
                rulings made elsewhere, with two edges they leave open decided
                on the ladder below.
Question:       PR #306 builds `DECISIONS.md § RD-087`, and its review found
                three cases the reading left open. The developer asked what
                the load does with an old-style area relation naming a member
                way the file does not hold, as one clipped at the extract's
                edge may. The sentinel's N1: a relation carrying, besides
                `type`, a key outside RD-087's list that describes no feature,
                `area=yes`, `layer`, `alt_name`, `old_name` or `wikidata`, is
                not old-style, so a ring-tagged area so drawn still loads with
                its area unmarked. The sentinel's N2: an old-style relation
                naming a relation as a member passes that relation's ways
                unchecked. Under the strict test the developer then counted
                268 old-style area relations in the Swedish data (Overpass,
                2026-11-16), none naming a relation, and one failing the load,
                relation 14945917 at Luleå, a `type=multipolygon` relation
                carrying `name=Skoterförbudsområde` and `snowmobile=no`, whose
                outer ways 330543782 and 974971942 are an open
                `highway=pedestrian` ice road carrying `motor_vehicle=no`; the
                developer's F1. Which relation is old-style, what else of one
                fails the load, and does a marked member way that is itself a
                road fail it?
Interpretation: **An area relation is old-style where it carries none of the
                twelve access keys and no key that defines a feature, and its
                load fails, naming the relation and the member, on a member
                way carrying any of the twelve access keys that is neither an
                area of `Architecture.md § What the tables hold` nor a road,
                on a member relation, and on a member way the file does not
                hold; a member way that is a road keeps its marking as a way's
                and fails nothing.** The keys that define a feature are the
                fifty top-level keys of the OpenStreetMap wiki's
                `Top-level tag` page, both its tables, as revision 2875567 of
                17 July 2025 lists them. RD-087's list of the tags a relation
                may carry and stay old-style, its type, names and housekeeping
                keys, is superseded, and every relation old-style under that
                list is old-style under this test, since none of those keys is
                a top-level key. The list is now a ceiling where RD-087's was
                a floor: adding a key makes fewer relations old-style, so it
                is a change to a safety rule, and removing one fails more
                loads and lets nothing through. A member way is a road where
                it carries a `highway` key, whatever its value; it is stored
                with its marking in `access_way`, as every way carrying the
                keys is, and its marking is not read as the area's, so the
                area the relation draws is not stored. Since a closed way
                without a `highway` key is already an area, the load fails on
                a member way only where the way is open, carries one of the
                twelve access keys and carries no `highway` key. A relation is
                old-style by its tags alone, so a member that is a road lifts
                neither of the other two failures: an old-style relation
                naming a relation, or naming a way the file does not hold,
                fails the load whatever its other members are. What RD-087
                held besides its list and its reading of a road member stands:
                the load fails rather than reads, the guard reads no member
                role, and taking a member way's tags as the area's is not this
                reading.
Rung:           n/a for the four rulings; the lead put the fourth to the Owner
                through AskUserQuestion and none of the other three. RD-087
                read its list as a floor on rung 7; the lead ruled the strict
                direction, which fails every load RD-087's floor failed and
                more, and fails closed on the two members the guard cannot
                read. The Owner's ruling narrows what fails: a road member
                that RD-087 and the lead's test both failed now loads, with
                the area its relation draws not stored, which is a change to a
                safety rule and to accessibility classification, the Owner's
                (`team-protocol § Escalation and human judgement`). Two edges
                are read on the ladder. First, a road is a member way carrying
                a `highway` key, on rung 2:
                `Architecture.md § What the tables hold` divides a closed way
                into an area or a way by its `highway` key, and names a
                highway way as what `access_way_exit` pairs a marked way with;
                with rung 5, `isArea` in `service/internal/accessload/read.go`
                at PR #306's head `5fc4cde`, which reads the same key. No
                narrower set of `highway` values reads the Owner's option as
                written, since relation 14945917's ways are
                `highway=pedestrian` and the option has Sweden load. Second, a
                road member lifts neither other failure, on rung 7: the
                Owner's option speaks of a tagged edge and the check it
                triggers, and a member relation or a way the file does not
                hold cannot be read for whether it is a road; with rung 4, the
                lead's ruling on a missing member, "failing closed is the
                strict direction". The fifty keys were read, not inferred:
                revision 2875567 of `Top-level tag`, read through the wiki's
                MediaWiki API on 2026-11-16, holds 33 keys in its table for
                standalone elements and 17 in its table for dependent
                elements, `highway` and `area:highway` among them, the keys PR
                #306's `featureKeys` holds. No Turf mechanic is read and no
                constant is introduced.
Affects:        RD-087's interpretation, superseded where it lists the tags a
                relation may carry and stay old-style, where it holds removing
                a key a change to a safety rule, and where it fails the load
                on a marked member way that is a road, with its rung for the
                list; the rest stands, as does `DECISIONS.md § RD-089`'s
                fourth edge, which cites RD-087 on rung 4 only for failing
                rather than reading. FR-128, as RD-087 does; its text is
                unchanged. #301, gaining AC5 to AC9, AC5 superseding AC2's
                third case, and a `Basis` line.
                `Architecture.md § Loading from the extract the tiles are built from`,
                edited by PR #306, which cites RD-087 and is to cite this
                entry. `README.md`, recording the pass.
```

## RD-094 — Does an area relation the access-marking load cannot read whole fail the load, or is it passed over? (supersedes the fail-the-load parts of RD-087's and RD-093's interpretations, and corrects RD-093's provenance)

```
Date:           2026-12-06
Decided-by:     The Owner, on PR #306, which builds #301, through
                AskUserQuestion and against the lead's recommendation, posted
                by the lead at
                https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7458594087,
                verbatim: "Owner decision (AskUserQuestion, 2026-12-06),
                verbatim option **"Skip them, log a warning"**, whose
                description read: "Every country loads, but a private area we
                couldn't read becomes routable. Not recommended: unsafe." This
                was chosen against the lead's recommendation." The lead's
                reading of its scope, in the same comment, verbatim: "Lead
                reading of its scope (p_true 0.8): an area relation the loader
                cannot read whole (old-style, a relation member, a missing
                member way, a ring that does not close, no way) no longer
                fails the load. Its area is not stored, and one warning naming
                the relation id and the reason is logged. Every member way
                still keeps its own access marking as a way, so only the area
                fill is lost. The production extract is still cut so
                multipolygons stay whole (#304), which keeps the skip count
                low. This supersedes the fail-the-load rule of
                ADR-0008/Architecture.md § Loading (#296) and RD-087/RD-093;
                an ADR and an RD entry follow." The question was put in the
                lead's comment holding the merge,
                https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7457657217,
                verbatim: "Owner question: should an area relation the loader
                cannot read whole fail the load, or fail closed locally? The
                lead recommends **fail closed locally**: mark every member way
                of the unreadable relation and refuse legs crossing its
                extent, so the load continues, and cut the production extract
                with osmium's smart strategy so that multipolygons are
                complete." Relayed to the analyst in `@engineering-lead`'s
                dispatch of 2026-12-06, which directed this entry and the
                scope it records. The same PR carries an earlier Owner answer,
                on the breadth of RD-093's road exception, posted by the lead
                at
                https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7456940402,
                verbatim: "I would appreachiate for it to be as compatible
                with all countries as possile, so we should go with what
                solution supports that goal the most." The lead read it, in
                the same comment, verbatim: "Lead reading (p_true 0.75): keep
                the exception as built, so any highway key counts as a road."
                The lead's six-country count,
                https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7457647168,
                found that reading and the narrower one to differ in no
                country, so RD-093's first ladder edge stands, now on the
                Owner's goal as the lead read it. This entry records rulings
                made elsewhere, with three edges they leave open decided on
                the ladder below.
Question:       PR #306's guard, with the rules #296 put on main, fails the
                access-marking load on an area relation the loader cannot read
                whole. The lead's count over the Geofabrik extracts of
                2026-12-05 for the six countries of `Architecture.md § D5`
                found the load failing for Sweden, Norway, Finland, Germany
                and Great Britain, on main and at PR #306's head, and only
                Denmark loading, against the Owner's goal of compatibility
                with every country. Should such a relation fail the load, fail
                closed locally, or be passed over?
Interpretation: **A `type=multipolygon` or `type=boundary` relation that the
                access-marking load reads, one carrying any of the twelve
                access keys or old-style as `DECISIONS.md § RD-093` reads it,
                and that the load cannot read whole, no longer fails the load:
                no area is stored for it, one warning naming the relation and
                the reason is logged, the relation is counted among the areas
                the load passed over, and each of its member ways keeps the
                marking it carries, as the feature it is.** The reasons are
                every one on which the load failed such a relation, and any
                other that stops it being read whole: old-style and naming a
                member way that carries any of the twelve access keys and is
                neither an area nor a road; naming a relation; naming a way
                the file does not hold, or a way some of whose nodes it does
                not hold; naming no way; and linework whose ends do not pair
                into rings. What makes a relation one the load cannot read
                whole is not reread: an old-style relation is old-style by
                RD-093's fifty feature keys, and a member way that is a road
                still fails nothing and is not reported. A failure becomes a
                report and a skip, and nothing else. Three things still fail
                the load, each until the Owner widens the decision: a closed
                way carrying the keys that the load cannot draw, one of fewer
                than three distinct nodes among them; a way carrying the keys
                whose geometry cannot be built; and a site relation the map
                data marks as private or access-restricted that the file
                cannot read whole, an area relation it names that the load
                cannot read whole included. RD-093's provenance is corrected:
                the lead's cycle-2 ruling on the safety sentinel's N1 and N2,
                which RD-093's `Decided-by` says was "not posted as a comment
                of its own", was posted by the lead on PR #306 at
                https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-6929293792
                at 21:04:40Z on 2026-11-16, five minutes after RD-093 was
                committed in `b015232`, verbatim: "Lead ruling, cycle 2,
                recorded here for provenance (given in the dispatch and now
                cited by RD-093 in PR #305). This is the strict direction and
                the lead's to decide, since RD-087 itself says widening is
                safe. (1) Invert the test: an area relation is old-style when
                it carries no feature-defining key, not when it carries only
                listed housekeeping keys. area=yes, layer, alt_name, old_name
                and wikidata must not hide a marking. (2) An old-style
                relation's relation members fail the load, as the carrying
                path already does. Sentinel source:
                https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-6926890689".
                The posted text names no wiki page and no count of keys; the
                fifty keys of `Top-level tag` at revision 2875567 rest, as
                RD-093 says, on the dispatch's wording and the analyst's
                reading of the page, and RD-093's reading of the ruling
                stands.
Rung:           n/a for the decision and for its scope: the decision is the
                Owner's, put through AskUserQuestion as a change to a safety
                rule and to accessibility classification, which are the
                Owner's (`team-protocol § Escalation and human judgement`),
                and the scope is the lead's reading of the option, at p_true
                0.8. The ladder had reached rung 2 before the question:
                `Architecture.md § Loading from the extract the tiles are built from`
                fails the load on a feature lost, and the cost of that rule to
                the Owner's goal, which the count showed, is a business
                trade-off no rung weighs. Three edges are read on the ladder.
                First, the relation is counted, on rung 2 with the lead's
                dispatch, which says "skipped, logged and counted":
                `Architecture.md § What the tables hold` gives
                `osm_extract_load` the count of features in the extract each
                table takes beside the rows it receives, so a relation passed
                over is counted apart or the two disagree with nothing to say
                why. Second, a closed way and a way still fail the load, on
                rung 7 with rung 2: the question and the lead's scope name an
                area relation and nothing else, and widening a decision that
                makes a private area routable is the Owner's alone. Third, a
                marked site's failures stand, on rung 4:
                `DECISIONS.md § RD-089` records the Owner's ruling that "a
                site not readable whole fails the load", which an answer put
                about area relations does not reach. `DECISIONS.md § RD-090`'s
                third ladder edge, which failed an area relation member of a
                marked site that the load cannot draw because
                `Architecture.md § Loading from the extract the tiles are built from`
                failed every such feature, rests on RD-089's (c) instead, and
                its outcome does not change; no loader reads a site yet, #303
                being open. No Turf mechanic is read and no constant is
                introduced.
Affects:        RD-087's interpretation, superseded where it fails the load on
                an old-style area relation; the rest stands as RD-093 left it.
                RD-093's interpretation, superseded where the load fails on a
                marked member way that is neither an area nor a road, on a
                member relation and on a member way the file does not hold;
                its old-style test, its road exception and its two ladder
                edges stand. The lead's ruling at `#issuecomment-6919465611`,
                superseded where it fails the load. RD-093's `Decided-by`, its
                provenance corrected here. RD-090's third ladder edge,
                re-grounded. FR-144, new, for the skip, its report and the
                member ways. FR-128, whose statement excepts an area relation
                FR-144 loads past, with its `Depends-on`, `Volatility` and
                `Rationale`; FR-142's text is unchanged. #301, gaining AC10 to
                AC13 and FR-144 on its `Resolves:` line; #253 and #303, each
                told in a note. ADR-0009, drafted in PR #306, and
                `Architecture.md § Loading from the extract the tiles are built from`,
                edited by it. `README.md`, `INDEX.md` and `TRACEABILITY.md`,
                recording the pass.
```

## RD-095 — Does the skip RD-094 records reach a closed way the load cannot draw, a way whose geometry cannot be built, and a marked site the file cannot read whole? (supersedes RD-094's second and third ladder edges, RD-089's (c) where a marked site not readable whole fails the load, and RD-090's third ladder edge)

```
Date:           2026-12-06
Decided-by:     The Owner, on PR #308, through AskUserQuestion and on the
                lead's recommendation, posted by the lead at
                https://github.com/Caisesiume/TurfGPS/pull/308#issuecomment-7458913444,
                verbatim: "Owner decision (AskUserQuestion, 2026-12-06),
                verbatim option **"Yes, same rule (Recommended)"**, whose
                description read: "Consistent with your goal that every
                country loads: skip, log and count them. Roads keep their own
                tags where they can be read. Folded into #306 before it
                merges." It covers a closed way the loader cannot draw, a way
                whose geometry cannot be built, and a marked site that cannot
                be read whole: each is skipped, logged and counted, and the
                load continues." The question was the analyst's, put to the
                lead in PR #308's description at `260bc31`, verbatim: "**Owner
                question, recommended.** Should skip-and-warn also reach (a) a
                marked site the file cannot read whole, the Owner's own RD-089
                (c), and (b) a closed way the load cannot draw? RD-094 keeps
                both failing because the question put to the Owner named area
                relations only." Relayed to the analyst in
                `@engineering-lead`'s dispatch of 2026-12-06, which directed
                this entry and read the decision, verbatim: "a closed way the
                load cannot draw, a way whose geometry cannot be built, and a
                marked site not readable whole are skipped, logged and counted
                — not load failures". This entry records a ruling made
                elsewhere, with four edges it leaves open decided on the
                ladder below.
Question:       `DECISIONS.md § RD-094` passed over an area relation the
                access-marking load cannot read whole, on the Owner's decision
                on PR #306, and kept three things failing the load on the
                ladder because the question put named area relations alone: a
                closed way carrying the access keys that the load cannot draw,
                one of fewer than three distinct nodes among them; a way
                carrying the keys whose geometry cannot be built; and a site
                relation the map data marks as private or access-restricted
                that the file cannot read whole, which the Owner's ruling in
                `DECISIONS.md § RD-089`'s (c) fails. Does the same rule reach
                them?
Interpretation: **Yes: each is passed over, warned and counted, and the load
                completes, filed by widening FR-144.** RD-094's second and
                third ladder edges are superseded, and so are RD-089's (c)
                where it fails the load on a marked site the file cannot read
                whole, and RD-090's third ladder edge, which failed such a
                site on a member the file does not hold and on an area
                relation member the load cannot draw. A closed way carrying
                any of the twelve access keys that the load takes as an area,
                and cannot draw because it has fewer than three distinct nodes
                or names a node the file does not hold, has no area held. A
                way carrying any of the twelve keys whose geometry cannot be
                built, because it names fewer than two nodes or a node the
                file does not hold, has no row held as a way. Each is reported
                by a warning naming it and the reason, and counted. Four edges
                are read on the ladder. First, a closed way passed over as an
                area is still held as a way wherever its line can be built,
                with its own values: only its area is lost, as only an area
                relation's area is. Second, what a marked site loses is the
                member the load cannot read, never the site: a member way the
                file does not hold, a member way whose geometry cannot be
                built, a member closed way or area relation the load cannot
                draw, and a perimeter member the load cannot draw, whatever
                keys each carries, are each passed over, warned and counted,
                and the site's marking reaches every other member as FR-142
                reads it. The area of a perimeter member passed over is not
                held, and the site still names a member in the role
                `perimeter`, so it reopens no member by its own keys, as
                `DECISIONS.md § RD-092` reads an outline whatever that member
                encloses. A member way the file does not hold is warned of
                although nothing of it could be held, so the loss is visible.
                The dispatch's "skipped" is read as the member skipped. Third,
                a feature is warned of once for each form it is not held in,
                as a way, as an area or as a marked site's member, each
                warning naming the feature, the reason and any such site
                naming it, and the load's record counts one feature passed
                over for each warning; so a closed way naming a node the file
                does not hold is warned of twice, as a way and as an area.
                Fourth, the exception is stated in the three records through
                which every other reads a marking: FR-125's statement excepts
                a way FR-144 loads past, FR-128's an area feature it loads
                past, widened from an area relation, and FR-142's a member it
                loads past and the area such a member encloses. No other
                record's statement changes. FR-140 and FR-143 read parking
                areas, owed with the OSM-derived feature tables, and are
                unchanged. The Owner's description, "Roads keep their own tags
                where they can be read", is read as the first edge and as
                FR-144's third criterion: whatever the load can read of a road
                it holds.
Rung:           n/a for the decision — Owner ruling, put by the lead through
                AskUserQuestion on the analyst's question, as a change to a
                safety rule and to the Owner's own ruling in RD-089's (c). The
                ladder had stopped at rung 7 with rung 2 for the closed way
                and the way, and at rung 4 for the site
                (`DECISIONS.md § RD-094`), each short of releasing a marking,
                which is the Owner's alone. The first ladder edge rests on
                rung 2: `Architecture.md § What the tables hold` holds a way
                carrying the keys in `access_way` and an area feature in
                `access_area`, two tables, with rung 5, the reader on main
                taking every way carrying the keys as a way before it takes
                any as an area (`service/internal/accessload/read.go`,
                `waysPass.Way`). The second rests on rung 4,
                `DECISIONS.md § RD-090`'s Owner ruling that a site member the
                load cannot draw as an area "is ignored and the rest loads",
                and `DECISIONS.md § RD-092`'s outline, with rung 7: of the
                readings "skipped" admits, passing over the member alone keeps
                every member the load can read marked, where passing over the
                site would release them all. The third rests on rung 4,
                RD-094's first ladder edge and FR-144's count of one for each
                warning, with rung 2,
                `Architecture.md § What the tables hold`, which counts what
                each table takes. The fourth rests on rung 4: FR-126, FR-127,
                FR-129, FR-130, FR-131, FR-137 and FR-138 each say in
                `Volatility` that the markings they read are FR-125's, FR-128
                is the record through which every other reads an area, as
                RD-094 already used it, and FR-142 the one through which every
                other reads a site. No Turf mechanic is read and no constant
                is introduced.
Affects:        RD-094's second and third ladder edges, superseded. RD-089's
                (c), superseded where a marked site the file cannot read whole
                fails the load; that no hull is drawn round a site stands.
                RD-090's third ladder edge, superseded. FR-144: title,
                statement, `Verification`, criteria, `Depends-on`,
                `Volatility`, `Risk` and `Rationale`, and #303 in
                `Resolved-by`. FR-125: statement, `Depends-on`, `Volatility`
                and `Rationale`. FR-128: statement, from an area relation to
                an area feature FR-144 loads past, `Volatility` and
                `Rationale`. FR-142: statement, `Depends-on`, `Volatility` and
                `Rationale`. #301, gaining AC14 to AC16, which supersede AC12
                and AC13. #303, gaining AC20 and AC21, which supersede AC4 and
                AC13's last case, and FR-144 on its `Resolves:` line.
                ADR-0009, drafted in PR #306, and
                `Architecture.md § Loading from the extract the tiles are built from`,
                edited by it. `README.md`, `INDEX.md` and `TRACEABILITY.md`,
                recording the pass.
```

## RD-096 — Which features may the access-marking load pass over, and what stops a load that passes over many going current? (supersedes RD-094's "and any other that stops it being read whole", and RD-095's second ladder edge where it passes over a site's closed way member whole)

```
Date:           2026-12-07
Decided-by:     The Owner and the lead, on PR #308, answering the safety
                sentinel's verdict at `e92146e`
                (https://github.com/Caisesiume/TurfGPS/pull/308#issuecomment-7459185748),
                posted by the lead at
                https://github.com/Caisesiume/TurfGPS/pull/308#issuecomment-7490451115,
                verbatim: "Owner decision (AskUserQuestion, 2026-12-07),
                verbatim option **"Yes, guard against jumps (Recommended)"**,
                whose description read: "A new map whose skip count jumps
                sharply above the current map's (a set margin, recorded with
                its source like the tolerances) doesn't go live; the old map
                keeps serving and the reason is logged. Normal data skips
                still load. The first ever load has nothing to compare with
                and goes live." This answers the sentinel's N5 on PR #308
                (https://github.com/Caisesiume/TurfGPS/pull/308#issuecomment-7459185748).
                Lead rulings on the same verdict: B1, skips are limited to an
                enumerated list of reasons and anything else still fails the
                load; the Owner's 'closed shape the loader can't draw' covers
                the writer's not_drawn, which stays on the list. N1, cite the
                Valhalla 3.9.1 behaviour the skip relies on. N2, FR-125 names
                only the way. N3, a site member's closed way is held as a way.
                N4, holding the rings of an area relation that do close goes
                to a follow-up story. N6 is already confirmed: the Owner's
                question named 'a road whose geometry can't be built'." The
                sentinel's B1, in the same verdict, verbatim: "The lead's
                posted scope named five reasons (old-style, relation member,
                missing member way, ring not closing, no way), and RD-095
                names its own reasons. The record skips any reason at all."
                and its fix: "limit the Statement to the reasons FR-144's
                criteria name, state that any other failure still fails the
                load, and supersede RD-094's "any other" in an entry". Relayed
                to the analyst in `@engineering-lead`'s dispatch of
                2026-12-07, which listed the reasons, verbatim:
                "old_style_marked_member, relation_member, missing_way,
                missing_node, no_way, ring_not_closed, degenerate_ring,
                not_drawn, too_few_nodes, and the site-member reasons", and
                read the guard, verbatim: "a load whose skip count exceeds the
                current load's by more than a configured margin does not go
                current; the margin is an enforcement constant recorded with
                its origin, no default". This entry records rulings made
                elsewhere, with six edges they leave open decided on the
                ladder below.
Question:       `DECISIONS.md § RD-094` passed over an area relation the load
                cannot read whole for the reasons it listed "and any other
                that stops it being read whole", and `FR-144`'s statement
                carried that breadth into a closed way, a way and a marked
                site's member, so a feature lost for a reason nobody named,
                an area PostGIS draws nothing from among them, was warned of
                and dropped and the load went current. Which reasons may the
                load pass over, what does any other do, and what stops a load
                passing over many features going current?
Interpretation: **The load passes over a feature only for a reason `FR-144`
                names, any other loss of a feature carrying the keys fails the
                load as before RD-094, and a load passing over more features
                than the current load by more than the skip margin fails,
                leaving the current load current, filed as `FR-145`.** The
                reasons, in `FR-144`'s statement and in the names PR #306 at
                `c9056a3` gives them (`service/internal/accessload/read.go`,
                the `SkipReason` constants), are: for an area relation, naming
                a relation (`relation_member`), naming no way (`no_way`),
                naming a way the file does not hold (`missing_way`), naming a
                way of fewer than two nodes (`degenerate_ring`), naming a way
                that names a node the file does not hold (`missing_node`),
                member ways whose ends do not pair into rings
                (`ring_not_closed`), being old-style and naming a way carrying
                an access key that is neither an area nor a road
                (`old_style_marked_member`), and being read whole with no area
                drawn from it (`not_drawn`); for a closed way taken as an
                area, fewer than three distinct nodes (`degenerate_ring`), a
                node the file does not hold (`missing_node`) and being read
                whole with no area drawn from it (`not_drawn`); for a way,
                fewer than two nodes (`too_few_nodes`) and a node the file
                does not hold (`missing_node`); and for a member of a marked
                site, a member the file does not hold, or a way, a closed way
                or an area relation the load cannot read whole for one of the
                reasons above, whatever keys it carries. The names are the
                code's and bind no build; the record names the reasons in
                words. RD-094's "and any other that stops it being read
                whole" is superseded, and so is RD-095's second ladder edge
                where it passes over a site's member closed way the load
                cannot draw whole: its area alone is passed over, and it is
                held as a member way wherever its line can be built, so the
                site's marking reaches it as `FR-142` reads a member way, as
                RD-095's first ladder edge holds any closed way. `FR-125`'s
                exception names the way alone, since `FR-144` passes over no
                node. Passing over a way is safe for a car leg only while the
                routing engine builds no edge from it, and the analyst read
                Valhalla at the tag 3.9.1, the version CI pins, on this pass:
                `src/mjolnir/graphbuilder.cc` lines 241–255 build no edge from
                a way any of whose nodes has no coordinate ("Do not add
                edge!"), lines 235–239 none from a way that is part of an
                area, `src/mjolnir/pbfgraphparser.cc` lines 2361–2365 add no
                way of fewer than two nodes, and `lua/graph.lua` lines 926–933
                filter a way tagged `area=yes` other than a pedestrian area;
                `FR-144` and `FR-125` cite them in `Volatility`, to be re-read
                on any upgrade of the engine. Holding the rings that close of
                an area relation `FR-144` passes over is filed as `FR-146`,
                `SHOULD`, and taken by #310. Six edges are read on the ladder.
                First, a member of a marked site that is a relation the file
                does not hold is on the list beside a member way the file does
                not hold: the Owner's answer in RD-095 covers "a marked site
                that cannot be read whole", and RD-095 named only the way.
                Second, a member the load does not read at all, a node or a
                relation that is not an area relation, is neither passed over
                nor a failure, as `FR-142` reads neither. Third, the skip
                margin is a number of features compared with the difference
                between the new load's count and the current load's, not a
                ratio, and it is the whole count compared, not a count by
                reason; a load whose count exceeds the current load's by
                exactly the margin goes current. Fourth, with a load current
                and no margin configured with its origin, the new load fails;
                with no load current, the new load goes current whatever its
                count; and a current load whose record carries no count is
                read as having passed over none. Fifth, the guard's refusal is
                a failed load, so the deployment's act stops at its third step
                and deletes the tiles built beside it
                (`DEPLOYMENT.md § The tile build`), which is how "the old map
                keeps serving". Sixth, the margin's definition, without a
                value, belongs in `Architecture.md § What is not decided`,
                beside the barrier tolerance, and its variables in
                `DEPLOYMENT.md`, both edited by the PR closing #301, and not
                under
                `CalculationSpecification.md § Enforcement constants that do not yet exist`.
Rung:           n/a for the decisions: the guard is the Owner's, put through
                AskUserQuestion as a change to a safety rule, and B1, N1 to N4
                and N6 are the lead's rulings on a safety verdict. The six
                ladder edges: the first rests on rung 4, RD-095's Owner answer
                naming a marked site that cannot be read whole, with rung 7,
                a member the file does not hold being unreadable whatever its
                type, and widening nothing the Owner did not answer. The
                second rests on rung 4, `FR-142`'s statement reading a site's
                way and area relation members alone and RD-089's node member
                read by `FR-143` alone. The third rests on rung 6: "the
                tolerances" the Owner's description names, the barrier and
                leg-end tolerances, are absolute values with their origin, and
                the dispatch's "exceeds the current load's by more than a
                configured margin" is a difference; the Owner's "skip count"
                is one count; and the boundary follows "by more than". The
                fourth rests on rung 1:
                `SPECIFICATION.md § Reconciling this with the absolute ceiling`
                states, as the posture of
                `SPECIFICATION.md § Enforceable exclusions`, that "a check
                that cannot be evaluated fails, and never passes by default";
                the first load on the Owner's words; a current load with no
                count on rung 5, since the loader on main fails every load
                holding a feature it cannot read, so a load it made passed
                over none. The fifth rests on rung 2,
                `Architecture.md § Loading from the extract the tiles are built from`,
                where a failed load leaves the previous load current, and
                `DEPLOYMENT.md § The tile build`'s table for a failure at
                step 3. The sixth rests on rung 4 with rung 6: `FR-091`
                refuses every journey while a constant filed under that
                section of `CalculationSpecification.md` is unset, a refusal
                beyond what the Owner's guard asks, and the barrier tolerance,
                an enforcement constant configured with its origin whose unset
                state refuses only what it guards, is defined in
                `Architecture.md § What is not decided`. The skip margin is an
                enforcement constant with no value and no default, its strict
                direction downward; no value is given. No Turf mechanic is
                read.
Affects:        RD-094's interpretation, superseded where it passes over an
                area relation for "any other" reason. RD-095's second ladder
                edge, superseded where it passes over a site's member closed
                way whole. FR-144: title, statement, `Verification`, criteria,
                `Volatility`, `Risk` and `Rationale`. FR-145, new, for the
                guard. FR-146, new, for the closing rings, taken by #310,
                filed in the same pass. FR-125: statement, `Volatility` and
                `Rationale`. FR-128: statement, `Volatility` and `Rationale`.
                FR-142: statement, `Volatility` and `Rationale`. #301, gaining
                AC17 to AC20, which supersede AC16, and FR-145 on its
                `Resolves:` line. #303, gaining AC22 and AC23. ADR-0009,
                drafted in PR #306, and
                `Architecture.md § Loading from the extract the tiles are built from`
                and `Architecture.md § What is not decided`, edited by it.
                `README.md`, `INDEX.md` and `TRACEABILITY.md`, recording the
                pass.
```

## RD-097 — Which load goes current with nothing to compare it with, and which features lost for a reason FR-144 does not name fail the load? (supersedes RD-096's fourth ladder edge where a load made while none is current goes current whatever its count, and RD-096's interpretation where only a feature carrying the keys fails the load; corrects RD-096's provenance)

```
Date:           2026-12-07
Decided-by:     The lead, on PR #308, answering the safety sentinel's verdict
                at `1754a7b`
                (https://github.com/Caisesiume/TurfGPS/pull/308#issuecomment-7490955295),
                in a ruling posted for provenance at
                https://github.com/Caisesiume/TurfGPS/pull/308#issuecomment-7490966486,
                verbatim: "Lead ruling, posted for provenance (sentinel N4,
                https://github.com/Caisesiume/TurfGPS/pull/308#issuecomment-7490955295).
                The enumerated skip reasons are old_style_marked_member,
                relation_member, missing_way, missing_node, no_way,
                ring_not_closed, degenerate_ring, not_drawn and too_few_nodes,
                plus the site-member reasons under #303. Any other loss fails
                the load. Two strict tightenings follow (lead's call): (N2)
                'the first load' means the first ever, so a load with no
                current predecessor but with any earlier load record is still
                guarded against the most recent load's count; (N3) FR-144's
                fourth criterion covers any feature the statement reaches, not
                only one carrying keys." The sentinel's notes it answers, in
                the same verdict, verbatim: N2, ""No current load" (any reset
                of the load record) is wider than "the first ever load", and
                that load goes current unguarded."; N3, "FR-144's fourth
                criterion and RD-096 say "a feature carrying the keys". A
                keyless site member, or an old-style relation, lost for an
                unnamed reason fails only through the Statement and FR-142's
                Rationale. Widen the criterion to "any feature the statement
                reaches"."; and N4, "the list's provenance: posted ruling
                7490451115 says only "an enumerated list". The reasons come
                from an unposted dispatch, so the Owner should confirm the
                list at merge." Relayed to the analyst in
                `@engineering-lead`'s dispatch of 2026-12-07. This entry
                records rulings made elsewhere, with three edges they leave
                open decided on the ladder below.
Question:       `DECISIONS.md § RD-096` let a load made while no load is
                current go current whatever it passes over, and failed the
                load on a loss for an unnamed reason only for "a feature
                carrying the keys", its list of reasons resting on a dispatch
                nobody posted. Which load goes current unguarded, which
                features lost for an unnamed reason fail the load, and where
                is the list recorded?
Interpretation: **Only the first ever load goes current unguarded: a load made
                while none is current, after any load was made current, is
                compared with the load most recently made current, as `FR-145`
                compares one with the current load; and a feature of any kind
                `FR-144`'s statement names, whatever keys it carries, lost for
                a reason it does not name fails the load, as a feature
                carrying the keys does.** `FR-145` is retitled and restated
                with its predecessor: the current load, or the load most
                recently made current where none is. The guard's other
                readings in `RD-096` stand: the margin, its origin and its
                absence, and a predecessor whose record carries no count read
                as having passed over none. `FR-144`'s `Verification` and
                fourth criterion name a feature that carries the keys or that
                the statement reaches whatever keys it carries, a marked
                site's member carrying none among them; the sentinel's other
                example, an old-style relation, holds nothing of its own,
                being stored as no area whether it is passed over or not, so
                nothing of it can be lost but as a marked site's member, which
                the criterion reaches. RD-096's fourth ladder edge is
                superseded where it reads "with no load current, the new load
                goes current whatever its count", and its interpretation where
                it reads "any other loss of a feature carrying the keys fails
                the load". **RD-096's provenance is corrected:** the list of
                reasons it quotes from the lead's unposted dispatch is the
                list the lead posted at `#issuecomment-7490966486`, name for
                name, so nothing RD-096 asserts moves, and its list now rests
                on a posted ruling. The rest of the sentinel's N2, a defect
                growing by up to the margin on each load and a margin left
                raised after a country is added, and its N1, `not_drawn`
                produced by a defect as easily as by data, are not ruled here
                and stay with the lead, for the Owner. Three edges are read on
                the ladder. First, "any earlier load record" is a load made
                current: the loader inserts its `osm_extract_load` row as
                `current` only when the load completes, so every row is a load
                once made current, and a load the guard or anything else
                refuses records nothing and is no predecessor, so a run of
                refused loads cannot raise the count compared with. Second,
                "the most recent load" is the one whose row was made current
                last, read from the time the row records the load completing,
                `loaded_at`. Third, a load table holding no row reads as no
                load ever made current: the table is the system's only memory
                of earlier loads, so a table emptied of every row is
                indistinguishable, to the loader, from a first ever load, and
                goes current unguarded.
Rung:           n/a for the decisions: both tightenings and the posted list
                are the lead's rulings on a safety verdict, each stricter than
                RD-096 and loosening nothing past the Owner's decision. The
                three ladder edges: the first rests on rung 2,
                `Architecture.md § Loading from the extract the tiles are built from`,
                where the loader inserts the `osm_extract_load` row as
                `current` and a failed load swaps nothing, with rung 7, a
                refused load as a predecessor letting refusals ratchet the
                count compared with upward; the second on rung 2,
                `Architecture.md § What the tables hold`, whose
                `osm_extract_load` carries `loaded_at`; the third on rung 7,
                the most conservative reading the data allows, since no record
                outlives the table. No Turf mechanic is read and no constant
                is introduced.
Affects:        RD-096's fourth ladder edge, superseded where a load made
                while none is current goes current whatever its count, and its
                interpretation, superseded where only a feature carrying the
                keys fails the load on a loss for an unnamed reason; RD-096's
                provenance, corrected, nothing it asserts moving. FR-145:
                title, statement, `Verification`, criteria, `Volatility`,
                `Risk` and `Rationale`. FR-144: `Verification`, fourth
                criterion and `Volatility`. #301, gaining AC21, which
                supersedes AC19's second case, and AC22, which supersedes
                AC20. #303, gaining AC24. ADR-0009, drafted in PR #306, and
                `Architecture.md § Loading from the extract the tiles are built from`,
                edited by it. `README.md`, `INDEX.md` and `TRACEABILITY.md`,
                recording the pass.
```

## RD-098 — Which load is the predecessor, when is an area skipped, and can skips rise gradually?

```
Date:           2026-12-20
Decided-by:     The Owner, relayed by the lead on #301 for PR #306, cycle 9
                (https://github.com/Caisesiume/TurfGPS/issues/301#issuecomment-7877296787).
Question:       How should #306 handle load ordering (N4), a missing area row
                (N3b) and successive increases within the skip margin (N3a)?
Interpretation: N4 supersedes only RD-097's second ladder edge. Prefer the
                current load. If none is current, use the last published
                load by highest identity assigned under the writer lock.
                `loaded_at` records transaction start, so overlapping writers
                can publish in the opposite order. Refused loads do not count.
                N3b keeps `not_drawn` for linework that yields no area. Warn
                and count it once. Determine drawability independently of the
                insert. Losing a drawable area's row fails the load and rolls
                it back even when the skip margin would allow another skip.
                N3a retains the per-load margin for now. Skips can rise
                gradually across loads. Keep the counts and warnings.
Rung:           n/a — Owner decision on a safety rule. At rung 2,
                `Architecture.md § Loading from the extract the tiles are built from`
                requires a lost row to fail the load and compares successive
                loads. It leaves publication order and the evidence for an
                empty drawing unspecified. The Owner accepted the remaining
                risk of gradual increases.
Affects:        RD-097, FR-144 AC4 and FR-145 on #301 (PR #306).
```

## RD-099 — How can a driver choose a stop where access is uncertain?

```
Date:           2026-12-25
Decided-by:     The Owner on #285, relayed at
                https://github.com/Caisesiume/TurfGPS/issues/285#issuecomment-8049881369
Question:       Can the driver see and use a restricted place even when
                the planner may not pick a stop there for a zone?
Interpretation: Show the location as an optional point during review.
                Say only “We’re unsure whether you can stop here.”
                Keep the notice after placement. This covers customer,
                permit and guest parking, private driveways, restricted
                service roads, independently marked parking aisles and
                otherwise public parking behind a restricted gate.
                Ordinary unrestricted parking needs no blanket warning.
                Require explicit access confirmation for the selected
                point before routing to it as the driver's own stop.
                Selection or acceptance of a zone cannot do this. Cancel
                leaves the plan alone. Confirmation never transfers to
                a different point or turns a system pick into a user stop.
                This supersedes RD-075's implication that a restricted
                road cannot appear as a location option. The road retains
                its marking. FR-138 still governs system picks. RD-079
                still bounds stops along a required warned leg. The
                independent exclusions, including FR-143, physical
                passability, the time ceiling and required route warnings
                still apply. No permission for through travel follows.
Rung:           n/a — Owner decision on access classification. The earlier
                specification and RD-075 disagreed on a restricted
                service road. Separate the location a driver may choose
                from the stop the optimizer may offer for a zone.
Affects:        FR-136, FR-138, FR-139, FR-140 and FR-141 on #275 to #278.
                SPECIFICATION.md § What establishes a stopping position
                and DESIGN.md § Choosing a stop with uncertain access.
```

## RD-100 — Can a generic service road support a suggested stop?

```
Date:           2026-12-25
Decided-by:     The Owner on #403, relayed at
                https://github.com/Caisesiume/TurfGPS/issues/403#issuecomment-8075376973
Question:       Does a generic service road need another mapped feature
                before the planner can suggest a stop on it?
Interpretation: The service road itself may qualify if every other check
                passes. Show “We’re unsure whether you can stop here.”
                beside each such stop. The uncertainty concerns stopping
                permission. It does not waive access checks, establish
                an unknown speed or allow a restricted location to be
                picked automatically. RD-099 still governs driver choices.
Rung:           n/a — Owner decision on accessibility classification.
Affects:        SPECIFICATION.md § What establishes a stopping position
                and DESIGN.md § Choosing a stop with uncertain access.
```

## RD-101 — Can direct access be established without level tags?

```
Date:           2026-12-25
Decided-by:     The Owner on #407, relayed at
                https://github.com/Caisesiume/TurfGPS/issues/407#issuecomment-8076542973
Question:       How can a discovered generic service stop and a zone
                be shown to share a level without explicit vertical tags?
Interpretation: Accept a shared mapped ground surface with independent
                compatible terrain evidence when there is no conflicting
                structure or layer evidence. Require the exact way,
                position, zone and map publication. A shared coarse
                elevation cell alone is insufficient. Ambiguity stays
                uncertain. Established separation goes to walking
                validation. Preserve the independent checks and RD-100.
Rung:           n/a — Owner decision on accessibility classification.
Affects:        FR-071, FR-072 and SPECIFICATION.md § Direct road-access
                validation.
```

## RD-102 — Which mapped surfaces can support a direct service stop?

```
Date:           2026-12-25
Decided-by:     The Owner on #411, relayed at
                https://github.com/Caisesiume/TurfGPS/issues/411#issuecomment-8077310088
Question:       Can a mapped surface car park contribute to the
                shared-ground check alongside a service-road surface?
Interpretation: Yes, when explicitly mapped as surface parking and
                finer independent map evidence establishes continuity
                across the entire link. The perimeter alone cannot.
                Withhold on holes along the link, conflicts or incomplete
                evidence. Keep the stop on the resolved service way.
                All RD-100 and RD-101 checks and warnings still apply.
Rung:           n/a — Owner decision on accessibility classification.
Affects:        SPECIFICATION.md § Direct road-access validation.
```

## RD-103 — Can pedestrian permission override a general way restriction?

```
Date:           2026-12-26
Decided-by:     The Owner on #417, relayed at
                https://github.com/Caisesiume/TurfGPS/issues/417#issuecomment-8093251743
Question:       How should an automatic walk handle a way with a general
                restriction and explicit pedestrian permission?
Interpretation: Explicit walking permission can override access=no.
                Access marked private still blocks an automatic suggestion
                even with foot=yes. A pedestrian prohibition always blocks
                that path. Check both directions independently. Gates,
                areas, structures, terrain, driving and stopping checks
                continue to apply.
Rung:           n/a — Owner decision on accessibility classification.
Affects:        FR-075 and SPECIFICATION.md § Access-path validation.
```

## RD-104 — What establishes a walking grade?

```
Date:           2026-12-26
Decided-by:     The Owner on #431, relayed at
                https://github.com/Caisesiume/TurfGPS/issues/431#issuecomment-8098360838
Question:       Can GLO-30 observations alone establish walking grades?
Interpretation: Require independent ground-level evidence for the actual
                stretch before using a grade for pricing or exclusion.
                A shared pixel cannot prove a flat walk. A jump between
                pixels cannot prove a steep one. Keep incomplete coverage
                uncertain. Verified steep sections and independent access
                barriers still exclude even on incomplete paths.
Rung:           n/a — Owner decision on accessibility classification.
Affects:        FR-082, FR-083 and SPECIFICATION.md § Terrain confidence.
```

## RD-105 — Which zones proceed when a road exceeds its cap?

```
Date:           2026-12-27
Decided-by:     The Owner on #468,
                https://github.com/Caisesiume/TurfGPS/issues/468#issuecomment-8105962589
Question:       How should attribute priority and proximity determine which
                zones proceed to full evaluation?
Interpretation: Apply the configured cap separately to each road. Prefer
                higher player attribute priority, then nearer zones within
                each priority. Break remaining ties deterministically by zone
                ID. Keep the cap disclosure and all subsequent eligibility,
                access, routing and timing checks.
Rung:           n/a — Owner decision on candidate selection.
Affects:        FR-064 and CalculationSpecification.md § Bounding the candidate set.
```

## RD-106 — Where does the restricted run end on a road that leaves a marked area?

```
Date:           2026-12-27
Decided-by:     The Owner on #293, option A,
                https://github.com/Caisesiume/TurfGPS/issues/293#issuecomment-8116566798
Question:       Where does the restriction end if the road carrying a location
                the user entered continues outside a marked area without an
                OSM junction?
Interpretation: Use the first proven unrestricted point at the geographic
                boundary. No junction is required. All other restrictions
                still apply, including independently marked ways, overlapping
                areas and gates. Withhold the route if either the exit or the
                least run cannot be proven. This grants no access for through
                traffic or stops the system chose.
Rung:           n/a — FR-128 applies FR-126 to the marked part of a way but
                leaves the junction question to the Owner.
Affects:        FR-128 as it applies FR-126.
```

## RD-107 — Which mapped parking points may TurfGPS suggest automatically?

```
Date:           2026-12-29
Decided-by:     The Owner on #276,
                https://github.com/Caisesiume/TurfGPS/issues/276#issuecomment-8169506543
Question:       Which mapped parking points may TurfGPS suggest automatically?
Interpretation: “Use the shared-node rule and keep the warning”. The OSM
                amenity=parking node must belong to a road on the checked
                route and match the exact car stop. Nearby features and
                polygons fall outside this approval. Keep the stopping
                warning and all existing checks, including FR-143 even when
                the point permits access. Driver placement is unchanged.
Rung:           n/a — the Owner decided the scope of automatic suggestions.
Affects:        SPECIFICATION.md § What establishes a stopping position.
```

## RD-108 — Does moving a stop off the marker clear the parking warning?

```
Date:           2026-12-29
Decided-by:     The Owner, relayed by the coordinator for #284.
Question:       If the driver moves a stop off a customers-only parking
                area's marker but stays inside the same area, does the
                stopping notice still apply?
Interpretation: Yes. Where the parking area's own marking made an offered
                candidate uncertain, the notice applies anywhere in that
                area, including a first placement away from the marker.
                Moving clears the previous confirmation under
                DESIGN.md § Choosing a stop with uncertain access.
                Outside every such area this rule adds no notice.
                Keep all independent warnings, including those for
                shared nodes under RD-107. Private-route warnings stay
                separate. Eligibility for automatic suggestions is unchanged.
Rung:           n/a — RD-077 and RD-099 keep the notice after placement but
                leave its extent off the marker open. The Owner settled it.
Affects:        FR-141 and #278 AC5.
```

## RD-109 — Which suggested stops need a private road notice?

```
Date:           2026-12-31
Decided-by:     The Owner on #288 (R3, PR #274 finding N17),
                https://github.com/Caisesiume/TurfGPS/issues/288#issuecomment-8260099442
Question:       Does the route warning alone identify a suggested stop
                that requires a private stretch of a warned leg?
Interpretation: “Add ‘Requires private road’ beside each affected stop in
                review and the confirmed plan.” Use the exact verified
                visit, including replacements and accepted reserves under
                FR-136. A shared location or a warning elsewhere on the
                route does not establish that a visit needs the crossing.
                Retain the subtle route stripes and one explicit route
                confirmation under FR-134. The notice grants no access,
                changes no eligibility under RD-079 and RD-080 and adds
                no detour. The Owner still judges the built mobile views.
Rung:           n/a — the Owner decided the disclosure.
Affects:        FR-133 and FR-135, carried by #276 AC14 alongside #273.
```
