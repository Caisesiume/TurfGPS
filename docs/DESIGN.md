# Design

What using TurfGPS is like, from the first visit to the last stop of a journey.

This document owns *the interaction*: what the user is shown, what they are asked, what each action does, and what happens when something has no good answer. It does not restate why a behaviour exists — `SPECIFICATION.md` owns that — and it does not carry a formula or a constant, even one that surfaces in the interface. Those live in `CalculationSpecification.md`, because they are numbers the optimizer tests rather than layout.

Where a section of another document is referenced, the document is named. An unqualified italic name refers to a section of this one.

**Status: the interaction flow was moved out of `Concept.md` on 31 July 2026 and is complete. Visual guidance is partial.** Graphic profile, typography, colour, page layouts, and the qualities the design should express are listed under *Still owed by this document*.

---

## The shape of a session

```mermaid
flowchart TD
    A([Open TurfGPS]) --> B{Opening a stored plan?}
    B -- yes --> S[Stored plan opens<br/>never gated on the wizard]
    B -- no --> C{Username and attribute<br/>ranking both present?}
    C -- no --> W[Initialization wizard]
    W --> P[Planner]
    C -- yes --> P
    P --> E[Journey entry]
    E --> F[Solve]
    F --> G[Journey alternatives]
    G --> R[Route review, one zone at a time]
    R -- review complete,<br/>required warnings confirmed --> K[Confirmed plan, stored]
    S -- review a change --> R
    K --> S
    S --> D[Dispatch the next stops to<br/>an external navigation app]
```

Two properties of this shape are requirements rather than conveniences. The wizard sits **in front of the planner and nowhere else**, so an outage can never withhold work the user has already done. And the product stays open on the phone at the right-hand end of the diagram: it holds the plan and dispatches it in portions, per *Dispatching stop by stop*.

---

## First-run initialization

The planner is not reachable until the system knows two things about the user. On a first visit, or whenever either is missing, an **initialization wizard** runs before anything else.

**Step one: Turf username.** This is **mandatory**, not optional. It is what makes takeover time personal — see *Takeover time* in `CalculationSpecification.md` — and it also determines the Region Lord bonus and drives the ownership indicator during review. A route computed without it would be a worse route, silently.

The username is validated against `POST /v7/users` so a typo is caught immediately rather than degrading every later estimate. Validation is debounced and runs when the field is left rather than on every keystroke, to stay within the one-request-per-second limit described under *Data sources and constraints* in `Architecture.md`.

**Two failure modes must be distinguished, because they are not the same event.**

A name the API answers for and does not recognise is a **rejection**: the user has mistyped, and the message should say so plainly.

A validation call that cannot complete — a timeout, a server error, a rate-limit response — is **not** a rejection. The system does not know whether the name is good. After a retry, the user may proceed provisionally: the name is stored unvalidated, the default takeover time under *Default when rank is unknown* in `CalculationSpecification.md` applies, and validation is retried on the first search. Treating an outage as a bad username would lock out a correct user because a third party is down.

**Step two: attribute ranking.** The user orders all eleven attributes from 1 to 11 by dragging them, per *Attribute preference* in `SPECIFICATION.md`.

The list is **pre-ordered by rarity** — `Summit` first through `Holy` last, following the *Attribute rarity* table in `SPECIFICATION.md` — so an untouched list is already a valid ranking. Nobody is required to make eleven decisions before their first search; the ordering is there to be adjusted, not constructed from nothing. This also answers the cold-start problem noted under *Why attributes matter: unique zones and medals* in `SPECIFICATION.md`, without waiting for the medal-derived feature.

**Only when both steps are complete does the planner open.**

Both values are stored locally, in a cookie or local storage, and persist across visits. There are no accounts — see *No accounts* in `SPECIFICATION.md` — so this is per-device, and a user on a new device repeats the wizard. Both must remain editable afterwards; preferences change, and a ranking set once should not be permanent.

### Never gate stored plans on the wizard

A returning user with stored values **must be able to open existing plans while the Turf API is unavailable.**

This follows directly from the persistence requirement under *Route persistence* in `SPECIFICATION.md`. The failure that requirement exists to prevent is a user arriving on the morning of departure and finding their planning gone — and an outage-triggered wizard lockout produces exactly that outcome, on exactly that morning, for a plan that is entirely intact.

Nothing about a stored route depends on the Turf API. The roads and zones are geography and remain valid, as established under *Stored routes go stale* in `SPECIFICATION.md`. Only the volatile overlay — ownership indicators, refreshed points — is unavailable, and its absence is a degraded display, not a reason to withhold the plan.

The gate exists to stop someone *planning* without the data that makes a plan good. It must not stop someone *reading* a plan they already made.

---

## Entering a journey

Once initialization is complete, the user describes the journey.

### Locations

Origin, destination, and any intermediate waypoints may each be given in three ways:

* **By search** — a street name and number, a place name, or an address, in the manner of an ordinary map search.
* **By dropping a pin** on the map, for places without a useful address or where the user knows the spot but not its name.
* **By Turf zone**, naming a zone as the start or finish. Turf players think in zones, they know zone names, and a journey that begins or ends at one is a natural way to express it. Zone names are already in the local synced copy, so this needs no external lookup.

Geocoding for the first two must cover every country the product operates in. Since the routing stack already requires map data at that scope, geocoding should run against the same self-hosted data rather than adding a metered external dependency, per *The call budget* in `Architecture.md`.

Offering the device's **current position** as an origin is a natural addition on a mobile-first product, and is proposed although not yet decided.

### Required and optional inputs

Required before a search can run:

* Origin and destination.
* The additional-time budget, per *User time constraints* in `SPECIFICATION.md`.

Optional:

* Intermediate waypoints.
* Departure time. Where it is omitted, the assumption used must be stated in the recommendation, per *Time of day and traffic* in `SPECIFICATION.md`.
* Objective selection, which defaults to Attributes and Zones together.

The Turf username is not listed here because it is collected during initialization and always present by the time the planner opens.

---

## Reviewing the recommended route

A recommended route is a proposal, not a plan, and no route is final until the user has confirmed the zones in it. The reason that step exists at all — the one piece of data the API withholds — is set out under *Route review and zone confirmation* in `SPECIFICATION.md`. What follows is how the review behaves.

```mermaid
stateDiagram-v2
    [*] --> Reviewing
    Reviewing --> Accepted: accept
    Accepted --> Reviewing: next zone
    Accepted --> Ready: last zone accepted
    Reviewing --> Replacing: ask for a different zone
    Replacing --> Reviewing: replacement offered
    Replacing --> Escalated: three rejections within 2 km
    Escalated --> Reviewing: different area, further along,<br/>or area excluded
    Replacing --> Dropped: nothing admissible remains
    Dropped --> Reviewing: undo reinstates the rejected zone
    Dropped --> Reviewing: continue to next zone
    Dropped --> Ready: continue without last stop
    Reviewing --> Ready: finish review with no pending zone decisions
    Ready --> Confirmed: no warned leg or a previously confirmed warning covers all crossings
    Ready --> Warning: confirmation required
    Warning --> Reviewing: back to review
    Warning --> Confirmed: explicitly confirm taking this route
    Confirmed --> [*]
```

### Mobile route overview (#273)

The Owner’s direction is a modern, spacious interface designed for phones first. Review fills the viewport, with an edge-to-edge map taking up most of the screen. Use spacing and typography to group controls. Use no accent bars or left accent borders.

Fit the entire checked route and all included zones in the visible map area. Show one route at a time. When alternatives are available, tapping the route number opens a comparison sheet. Show zone counts, extra time, time-limit status, the supplied reason for any extra time and relevant warnings before selection. Closing the sheet keeps the selected route and zone. Number every included zone in visit order and distinguish each stopping position from the zone itself. Never show corridors or routing engine internals. Keep actual private crossings visible and preserve the warning and explicit confirmation below.

The blue line follows the checked drive between stops. Arrows show travel direction. Use high-contrast numbered markers for zones, show their names where space permits and give the full name on selection. A car stop and its zone can be in different places. Show the stop on the drive and the zone at its own coordinates. Never draw a straight shortcut to a zone or fill a gap between checked legs.

### Reviewing a route across private property

In [#273](https://github.com/Caisesiume/TurfGPS/issues/273#issuecomment-8159786089) the Owner revised only the map treatment [accepted in #272](https://github.com/Caisesiume/TurfGPS/issues/272#issuecomment-8116567804). The warning text and controls remain unchanged. The Owner assesses the built mobile screen under FR-135 (#273 AC8).

The user can view a warned alternative without confirming it. Show the private parts and the warning when presenting the alternative, before asking for confirmation. An alternative with no warned leg has none of these markings, no private property warning and no warning confirmation step (FR-132 to FR-134).

**Map treatment (FR-131, FR-132).** Wherever the route appears, change the blue drive line to a muted blue-violet with fine diagonal stripes from the exact start to the exact end of each supplied private stretch. Keep the same line width. Include stretches entering or leaving a user-entered location and those in transit. Keep the colour visible even on tiny stretches and during selection. Keep the stripes within the line and use no rings or crossing icons. Show a matching line sample beside **Private property** in the map key.

For a point-only crossing, follow the drive line for up to six screen pixels each way from the exact supplied barrier position. Follow bends, stop at leg ends and keep the same private colour and width. A point alone does not establish that the entire road segment is private. Keep labels clear of private crossings.

**Warning (FR-133).** Keep this text in view with the map and key, above the review actions on a phone.

> This route includes private property. Please reconsider this route.

**Suggested stops (FR-133, FR-135).** In review and the confirmed plan, show **Requires private road** once beside each system-suggested stop whose verified visit requires a private stretch of the warned route. Check each visit separately, even at the same location. Keep stopping notices separate. The Owner checks on mobile that both views make the affected stops clear (#276 AC14).

**Confirmation (FR-134).** At `Ready`, when the review would otherwise make this the confirmed route, ask once per alternative for all its warned legs together (`DECISIONS.md § RD-068`). Accepting the alternative, accepting its zones or confirming access to a stop never confirms the warning. Until the required confirmation, the route remains unconfirmed, no portion can be dispatched and the route cannot be stored.

**Controls.** In `Warning`, keep the marked map and warning visible and offer **Back to review** and **I confirm taking this route across private property**. Only the latter confirms the warning.

Recheck changes during review and when reviewing a stored plan. If a change adds a warned leg or marked stretch the confirmed warning did not present, show the updated markings and warning. The changed route must pass through `Ready` and `Warning` again. Until fresh confirmation, it remains unconfirmed, no portion can be dispatched and it cannot be stored. Removing a crossing alone requires no fresh confirmation (`DECISIONS.md § RD-071`).

**Owner check (FR-135, #273 AC8).** On the built mobile screen, before the confirmation prompt appears, can the user identify the private stretches both at an entered location and in transit and see that they should reconsider the route?

### Reviewing zones one at a time

Once the user selects a route alternative, its zones are presented **sequentially and interactively on the map**, one at a time rather than as a list to be accepted wholesale.

For each zone the user should see enough to judge it:

* The zone name.
* Its points — both `takeoverPoints` and `pointsPerHour`.
* Its location, shown on the map.
* Its attribute, where it has one.
* Whether it is directly road-accessible or requires parking and walking.
* The walking distance, where applicable.
* The additional time this zone contributes.

In the first release the user may need to check their own Turf history outside the tool to establish whether they have taken the zone before. The interface should make that lookup easy by presenting the name and location clearly, rather than obscuring the fact that the information is not available internally.

Each zone offers two actions: **accept it**, or **ask for a different zone**.

This is a map-and-single-card interaction and must be built mobile-first, per *Platform and mobile-first design* in `SPECIFICATION.md`. A wide table is a specification violation, not a styling choice.

### Zones the user already owns

Current ownership *is* available, and where a zone's `currentOwner` matches the user, the review must say so plainly: **"You already own this zone."** The fetch behind it costs one call for the whole route, per *The user's held zones are already known* in `Architecture.md`.

Retaking a zone you hold is a revisit. It has value, but less than taking a new one, and the user needs to know which they are being offered so they can judge it themselves.

This carries a specific risk that must be designed around rather than ignored. **Ownership data goes stale.** A zone shown as owned may have been taken by someone else minutes later, and a plan stored for weeks will be badly out of date — all ownership resets at a round boundary, as described under *Rounds* in `SPECIFICATION.md`. Displaying a stale "you own this" is worse than displaying nothing, because it causes the user to skip a zone they could have taken.

The indicator must therefore be shown with its age, refreshed when a stored plan is reopened, and treated as a hint rather than a fact. Where ownership data is older than a round boundary it must not be shown at all.

#### Scope: a visual indicator only

In the first release ownership is **purely informational**. It marks a zone during review and nothing more. It does not enter the scoring function, does not influence which zones are recommended, and does not change any ranking. The optimizer is unaware of it.

This is what *Deferred by choice* in `SPECIFICATION.md` means when it excludes ownership: ownership as a **value input** is deferred. The indicator itself ships.

### Replacement and escalating scope

Rejecting a zone adds a constraint to the problem; it does not restart it. The optimizer re-solves with that zone excluded and the rest of the route preserved as far as possible.

Rejections in the same area tend to come in runs, because the usual reason for them — the user has already taken the zones around there — applies to the whole neighbourhood rather than to one zone. Replacing zones one at a time in a dense urban cluster could take many iterations to escape it.

The interface should therefore escalate. Once several nearby zones have been rejected, offer coarser controls alongside the per-zone one:

* Suggest a zone in a different area.
* Suggest a zone further along the journey.
* Exclude this area from the route entirely.

The two thresholds governing this — when the coarser controls appear, and how much further along "further along" is — are stated under *Review-interaction thresholds* in `CalculationSpecification.md`.

Uncertain zones are the reserve the replacement draws on once the confident candidates in an area are exhausted, and accepting one visibly widens the route's time estimate. That behaviour is defined under *Handling the uncertain bucket* in `SPECIFICATION.md`.

### Placing and moving your own stop (#278)

During review, choose **Place stop** on either the driving route map or the zones map. Keep the map in view above a compact bottom sheet. To move a stop, select its **Your stop** pin and choose **Move stop**. Both actions enter placement mode. Outside this mode, tapping a zone still opens its review card.

1. **Pick the point.** Tap the map to preview a pin at the tapped point. Tapping a recommendation, replacement or reserve marker in this mode previews its car stop, even when the zone is a walk away. Keep the numbered zone marker and the planner’s stop visible. Where pins coincide, give **Your stop** its own label with a pointer to the same point. A second tap changes the preview. Panning and zooming leave it alone.
2. **Check the order.** Show the leg by its start and end names. If there are several legs, let the driver choose between them. If that leg already has other placed stops, let the driver choose where to insert this one in visit order. When moving, start with the existing position in the sequence.
3. **Confirm the point.** Offer **Confirm access and add stop** and **Cancel** for both actions. For a move, show which stop this replaces. Changing the point requires fresh confirmation. Selection alone starts no routing. Cancel or dismissal restores the previous review unchanged.
4. **Review the updated route.** Confirmation sends the original journey and all placed stops in visit order. Each carries its leg and the exact point confirmed for access (#277), never a candidate ID. A move replaces the old point. On the zones map, tell the driver that zones and extra time will be recalculated. Keep the original ranking, walking limits and time budget. Replace the map, zone list, alternatives, notices and time together only after the service returns checked routes with the correct placements. Start with the first refreshed alternative. If planning fails or a private crossing prevents recommendations, explain that the previous route is unchanged. Cancel returns to that route. On the driving map, replan the drive and check private crossings again. Back to edit leaves the map and clears placements.

**Accepting a zone** and **asking for a different zone** never place a stop. A planner suggestion remains the planner’s even at the same point. For a customers-only car park, accepting the zone adds no stop there. Show the optional point on the map with the confirmation flow above so the driver can choose it independently.

Where stopping is uncertain, show only the stopping notice below at the selected point and wherever the placed stop appears, even when the reason for uncertainty is unavailable. Reassess the new point on a move. Omit the notice at an established unrestricted point. Keep the private stretches, key and warning visible during placement. Access confirmation grants no through access and leaves passability, route restrictions and the time ceiling in force. Recheck the changed route under [Reviewing a route across private property](#reviewing-a-route-across-private-property), including its separate warning confirmation.

### Choosing a stop with uncertain access

For an automatically suggested generic service-road stop (RD-100), show
**“We’re unsure whether you can stop here.”** alongside the stop. A visit
shared by several zones gets the line once. Keep it with that visit when
the driver changes stops or routes. The separate choice below applies to
restricted locations.

In review, show an optional place on the map with one line beside it, **“We’re unsure whether you can stop here.”** Keep that line with the stop after placement. Omit access tags and explanations.

Selecting the place opens **Confirm access and add stop** and **Cancel**. Only the first action places the driver's stop and lets routing to it begin. Cancel or dismissal leaves the plan unchanged. A change of point clears the confirmation. Accepting a zone never confirms access. Keep any required warning about the route itself separate.

### When replacement runs out

Because exclusions accumulate through a session, it is entirely possible to reach a state where no admissible replacement exists — no confident candidate and no reserve candidate that satisfies the accumulated exclusions and stays inside the time ceiling. The review must define what happens then rather than looping.

**The stop is dropped and the route continues without it.** The plan simply gets shorter, which is always valid: it stays inside the budget and inside the ceiling. The user is told plainly that nothing else fits at that point in the journey, and offered a single **undo** that reinstates the zone they rejected, in case a known zone is preferable to none.

### When nothing fits at all

A stronger failure is possible: the user's constraints and the actual distribution of zones may admit no useful route whatsoever. A short time budget on a rural motorway corridor with strict terrain tolerances can genuinely have no answer.

The system must say so honestly, in plain language, without pretending it found something:

> We tried to fit your criteria to the zones that actually exist along this route, and could not find a good match this time.

The message should name the constraints that bound hardest — the time budget, the walking limit, the attribute ranking — so the user can see which one to relax, and offer to adjust them directly. It must not silently return an empty route, and it must not quietly relax a constraint on the user's behalf to manufacture a result.

This is a legitimate outcome rather than an error. The reality of zone placement does not accommodate every combination of preferences, and saying so is more useful than a route the user will reject.

---

## Driving the plan

### Dispatching stop by stop

Handing off a complete multi-stop route is not generally possible; the published waypoint limits are set out under *The waypoint limit problem* in `SPECIFICATION.md`. The workable model follows from those limits: **this product holds the plan, and dispatches a selection of it at a time.**

The confirmed route lives here. When the user is ready to drive, they send the next portion — as many consecutive stops as the target application accepts, a three-waypoint allowance on a mobile browser — to Google Maps. On arrival at the end of that portion they return and dispatch the next.

Dispatching a *selection* rather than a single stop matters. The waypoint allowance counts intermediate stops only, so a dispatch whose destination slot holds a zone rather than the journey's true endpoint carries **four** Turf stops, not three, per *The waypoint limit problem* in `SPECIFICATION.md`. Four is restrictive but it is not one, and sending a usable chunk of the journey is a materially better experience than returning to the app after every zone. The interface should make the next portion obvious and sending it a single action.

The product therefore remains open on the phone during the journey as the holder of the plan. This is a different shape from exporting once and getting out of the way: still not navigation — no guidance, no tracking, no live position — but a companion rather than a one-shot planner, and the interface must be built for that.

The exact capabilities of each target application must be verified during implementation. These limits are set by third parties and change without reference to this product.

They must therefore be held as **configuration rather than as constants in code**, so that a change on Google's side is a configuration update rather than a release. The dispatch path must also degrade gracefully: if a hand-off is rejected or truncated, the system falls back to sending fewer stops rather than failing outright, and the plan itself is never at risk since it lives here.

---

## Returning to a stored plan

Stored plans are listed, most recent first, each identified by its origin and destination and the date it was planned — the two things a user actually remembers about a route. The retrieval code is available from each entry, so a plan can be moved to another device individually.

A code that has expired or is not recognised must produce a plain, unalarming explanation and an obvious way to start a new plan, rather than an error. Reopening a plan restarts its expiry clock, so a plan in ordinary use is not lost to the idle timer between one journey and the next. That reset is bounded rather than unlimited: a second clock runs from the day the plan was created, reopening does not touch it, and when it runs out the plan is deleted however actively it was being used — per *Architecture.md § Persistence and cross-device transfer*. A plan that reaches that point meets the expired-code path above, so what the user finds is the same plain explanation and the same way back to a new plan, rather than a route that has silently disappeared.

The plan itself is shown exactly as the user approved it. Volatile data refreshes in the background after the plan is already on screen, and anything material is surfaced as information rather than as an automatic edit, per *Stored routes go stale* in `SPECIFICATION.md`.

### Communicating a round rollover

A round boundary is the largest change that can occur between planning and departure, and the system can detect it — the round's start date is derivable from the data, per *Volatile and optional fields* in `Architecture.md`.

The proposed treatment is a **non-blocking banner** on opening the plan, offering one optional action, *Re-check zones*, which refreshes volatile data without touching the route:

> A new round has started since you planned this. All zone ownership has reset, so the zones previously marked as yours are now unowned. Your route is unchanged.

Two points of tone matter here. A rollover must not be presented as a problem: **every zone in the plan is now unclaimed**, which is straightforwardly good for the user. And the message must state plainly that the route itself has not changed, because a user returning to weeks-old planning work needs reassurance that it survived before anything else.

Stale ownership markers must be cleared rather than shown, per *Zones the user already owns*.

---

## Still owed by this document

The interaction is specified. Visual guidance covers private crossings and the mobile route overview. Outstanding, per the description of this document in `docs/README.md`:

* **Graphic profile** — typography, colour, spacing, iconography.
* **The qualities the design should express**, and the simplicity bar it is held to.
* **Page layouts**, at both mobile and desktop widths.
* **Progressive-result presentation** — what the interface shows while the solve is still running, and how it communicates what remains outstanding, per *Response time and progressive results* in `Architecture.md`.
* **Use-case detail** beyond the flow above.

---

## Open questions owned by this document

* **Round-rollover messaging** — a non-blocking banner, per *Communicating a round rollover*. Proposed, and open to revision.
* **The device's current position as an origin**, per *Locations*. Proposed, not decided.
* **Third-party hand-off limits** are a standing obligation rather than a question: they are owned by Google, held as configuration rather than code, and change without notice.
