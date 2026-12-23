# Feature Specification: Appointment Line Items

**Feature Branch**: `003-appointment-line-items`

**Created**: 2026-11-21

**Status**: Draft

**Input**: User description: "Each appointment currently copies one service name, duration, and price. Fresha-style bookings are a sequence: cut, then color. Extend the snapshot to a list of line items, with one professional and one continuous block of time."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Book a sequence of services (Priority: P1)

A client who wants a cut and then color confirms one visit. They put the services in that order, choose one professional who performs all of them or the next available professional, and pick one open start. The visit keeps each service's name, duration, and price from confirmation, in that order. One professional stays with the client from the start until the end, with no gap between the services. The client and the business both see the sequence, the total time, and the total price.

**Why this priority**: A salon visit is often more than one service. Copying a single service name, duration, and price cannot represent cut then color. This story is the booking a client came to make.

**Independent Test**: With one bookable location, two services, and one professional who performs both and has an open range long enough for both, a client can confirm cut then color and both parties see one visit with those two lines, one professional, and one start and end.

**Acceptance Scenarios**:

1. **Given** a bookable location, a signed-in client, and a professional who performs Haircut and Color there, **When** the client puts Haircut first and Color second, chooses that professional, and confirms an open start, **Then** one visit is saved. Haircut occupies the start. Color begins when Haircut ends. The visit ends at the start plus both durations. The client and the business see each line's name, duration, price, and those start and end times, the total price, that professional, and the visit's start and end. The client receives an email that names Haircut and then Color.
2. **Given** the client puts Color first and Haircut second, **When** they confirm, **Then** the visit stores Color and then Haircut, even though the total duration matches the opposite order.
3. **Given** the client chooses any available professional, **When** they confirm an open start, **Then** the visit is assigned to the qualifying professional with the lowest id. That person works at that location, performs every selected service, and is free for the whole visit.
4. **Given** the client selects only Haircut, **When** they confirm, **Then** the visit has one line with that service's name, duration, and price, one professional, and an end equal to the start plus that duration.
5. **Given** the client selects the same service twice, **When** they confirm, **Then** the visit has two lines for that service, in the chosen order, and the duration and price are counted twice.
6. **Given** a professional performs Haircut and does not perform Color, **When** the client orders Haircut then Color, **Then** that professional is not offered and confirming them creates no visit.
7. **Given** one professional performs only Haircut and another performs only Color, **When** the client orders Haircut then Color, **Then** no start is offered and confirmation creates no visit.
8. **Given** a start that can fit Haircut and cannot fit Haircut followed by Color, **When** the client orders Haircut then Color, **Then** that start is withheld.
9. **Given** the whole visit was taken before the client confirmed, or the business or location stopped accepting bookings, **When** they confirm, **Then** no visit is created and they are asked to choose another open time.
10. **Given** two clients confirm overlapping visits for the same professional, **When** both confirmations are processed, **Then** exactly one visit is kept.
11. **Given** a saved visit, **When** the owner later changes a booked service's name, duration, or price, **Then** each line on that visit keeps the name, duration, and price from confirmation, and a new booking uses the updated menu.
12. **Given** the client is not signed in, **When** they try to confirm a sequence, **Then** they must create an account or sign in first, and the time is not reserved until they do.

---

### User Story 2 - Change the whole visit (Priority: P2)

A client or the business moves or cancels the visit as one reservation. The sequence stays in the confirmed order. The time that is freed is the whole visit, from the start through the end. Nobody removes the color and keeps the cut.

**Why this priority**: Plans change. If a sequenced visit could not be moved or cancelled as a whole, the calendar would keep a block the client is no longer attending. Changing the sequence itself is a new booking, so it follows the booking story.

**Independent Test**: Starting from one upcoming visit for Haircut then Color, still outside the notice window, the client moves it to another open start and then cancels it. The lines stay in order until cancellation, and the professional's whole previous range becomes free.

**Acceptance Scenarios**:

1. **Given** an upcoming visit for Haircut then Color, still outside the notice window, **When** the client chooses another open start at the same location, **Then** the visit keeps both lines, their order, and their copied name, duration, and price. The new end is the new start plus the copied total duration. The previous range is freed. The client receives an email that names both services and the new time.
2. **Given** the owner changed Color's duration after booking, **When** the client moves the visit, **Then** the new range uses the duration copied at confirmation.
3. **Given** an upcoming visit still outside the notice window, **When** the client cancels, **Then** the whole visit is marked cancelled on time, the whole range is freed, and the client receives an email that names every service and states the cancellation.
4. **Given** the notice window has passed and the visit has not started, **When** the client cancels, **Then** the whole visit is marked as a late cancellation and the whole range is freed.
5. **Given** the notice window has passed, **When** the client tries to move the visit, **Then** the original range stays reserved.
6. **Given** an upcoming visit, **When** the client tries to move it to another location, **Then** the visit stays at the original location with the same lines.
7. **Given** an upcoming visit, **When** the client or the owner tries to add, remove, or reorder a service, **Then** the visit stays as it is.
8. **Given** an upcoming visit, **When** the owner moves it to another open start, to another free professional at that location who still performs every service the client selected, or to another active location where the assigned professional works and is free for the whole range, **Then** the lines stay unchanged and the client sees the update. A later rename of a selected service still allows that move.
9. **Given** an upcoming visit for Haircut then Color, **When** the owner tries to assign a professional who performs only Haircut, **Then** the move is refused and the original professional stays assigned.
10. **Given** a completed, no-show, or cancelled visit, **When** anyone tries to cancel or move it, **Then** the visit stays as it is.
11. **Given** a booked visit whose start has passed, **When** the owner or the assigned professional marks it completed or as a no-show, **Then** that one status applies to the whole visit.

---

### User Story 3 - Read the sequence (Priority: P2)

The business runs the day from one entry per visit. The client reviews the same sequence on their visits and in the emails they already receive. A visit with one service still reads as that service.

**Why this priority**: A saved sequence only helps if the day, the client's history, and the reminder say the same services. Booking in Story 1 already shows the visit to both parties. This story covers the day, past visits, and the emails that follow.

**Independent Test**: With one booked visit for Haircut then Color, the owner's day shows one entry naming both services in that order, the client's visit list shows both lines and the total price, and a due reminder names both services.

**Acceptance Scenarios**:

1. **Given** visits for several professionals on a day, including one visit for Haircut then Color, **When** the owner opens that day, **Then** that visit appears once, with its time, location, client, professional, status, and Haircut then Color. It does not appear once per service.
2. **Given** visits at two locations on the same day, **When** the owner opens that day for one location, **Then** they see only that location's visits, each with its services in order.
3. **Given** a professional who can sign in, **When** they open that day, **Then** they see only their own visits, each with its services in order.
4. **Given** a client with a past visit for Haircut then Color, **When** the client opens their visits, or the owner opens that client, **Then** they see both lines in order with each line's start and end, the total duration, the total price, the professional, and the visit's start and end.
5. **Given** a booked visit for Haircut then Color whose reminder is due, **When** the reminder is sent, **Then** it names Haircut and then Color, the location, the professional, and the start and end. The reminder is sent at the same time it would have been sent for a one-service visit.
6. **Given** a booked visit with one service, **When** the client reads the confirmation, a later change email, or a reminder, **Then** the message names that service.
7. **Given** a public profile that offers Haircut and Color, **When** a client opens it or searches by one of those names, **Then** the services are still listed individually, and no combined package appears on the menu.

---

### Edge Cases

- The client confirms no service, or confirms an eleventh service. No visit is created.
- The client confirms the same service twice. Both lines are kept, and the duration and price are counted twice.
- The client reverses the order of two services. The visit keeps the order they confirmed. The total duration is the same either way.
- One selected service is withdrawn, belongs to another business, or is not offered at the chosen location. No visit is created.
- The chosen professional is inactive, is not assigned to the location, or performs only some of the selected services. That professional cannot be booked for the sequence.
- No professional performs every selected service. No start is offered, and confirmation creates no visit.
- The whole visit would run past the location's closing time or the professional's working hours. That start is withheld. A visit that ends exactly at closing, or exactly when that professional's hours end, is offered.
- The start is in the past, sooner than the minimum notice, off the 15-minute grid, or more than 90 days ahead. It is withheld.
- The combined duration is longer than the open range that day. No start is offered that day.
- Another booked visit or a blocked period overlaps any part of the combined range, including a visit for that professional at another location. The start is withheld.
- The first service would fit before a block, and the second service would fall inside the block. The start is withheld.
- Two clients confirm sequences that overlap on the same professional. Exactly one visit is kept.
- The owner pauses the business or the chosen location while the client is confirming. Confirmation creates no visit. Existing visits remain.
- The owner changes a service's name, duration, or price after booking. The booked lines keep the copied name, duration, and price. A move uses the copied total duration.
- The owner withdraws a service after booking. The visit stays. New bookings cannot include that service. A move to another professional is allowed when that professional still performs every service that was booked.
- The owner removes one booked service from a professional after booking. The visit stays with the original professional. A move to a professional who no longer performs every booked service is refused.
- A professional with a future sequenced visit is deactivated, or is removed from the location. The visit stays until the owner cancels it or moves it to someone who performs every service on it.
- The client or the owner tries to add, remove, or reorder lines on a saved visit. The visit stays unchanged.
- The client tries to cancel one service and keep the others. The visit stays unchanged until the whole visit is cancelled.
- The owner tries to split the visit across two professionals. The visit stays with the original professional.
- A completed, no-show, or cancelled visit is marked again, or someone tries to move it. The visit stays as it is.
- Someone tries to mark the visit completed or as a no-show before it starts, or tries to complete one line and leave another booked. The visit stays booked.
- All times are shown in the location's time zone, including on days when local clocks change. The visit keeps the clock time the client confirmed. The end is that start plus the total copied duration.
- A visit booked before this feature, with one service, keeps that service's name, duration, price, professional, start, and end. It is shown as one line. Moving, cancelling, and reminding it follow the same rules as a visit booked with one service after this feature.
- The owner sets the notice window to zero. The client may move or cancel the whole visit until it starts.
- The client's account is closed before a reminder is sent. The reminder is not sent, and the visit stays on the schedule unchanged.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: A signed-in client MUST be able to confirm one visit at one location for an ordered list of services, one professional, and one start time.
- **FR-002**: The list MUST contain at least 1 and at most 10 services. The same service MAY be selected more than once. Confirming no service, or more than 10 services, MUST create no visit.
- **FR-003**: Every selected service MUST be an active service of that business and MUST be offered for new bookings at the chosen location. If any selected service is not, confirmation MUST create no visit.
- **FR-004**: The professional MUST be active, assigned to the chosen location, and performing every selected service. A professional who performs only some of the selected services MUST NOT be offered and MUST NOT be confirmed.
- **FR-005**: When the client does not choose a professional, the visit MUST be assigned to the qualifying professional with the lowest id who performs every selected service, works at that location, and is free for the whole visit. When nobody qualifies, no start MUST be offered and confirmation MUST create no visit.
- **FR-006**: The visit MUST be one continuous block of time with one professional. The services MUST run in the confirmed order with no time between them. The first service MUST occupy the start. Each following service MUST begin when the previous one ends. The visit end MUST be the start plus the sum of the copied durations. That professional MUST be occupied for the entire range, at every location.
- **FR-007**: A start MUST be offered only when the whole range fits the location's opening hours and the professional's working hours at that location, does not overlap another booked visit or blocked time for that professional, does not overlap a closure of that location, is not in the past, meets the minimum booking notice, is at most 90 days ahead, and falls on the 15-minute grid. A visit that ends exactly when the location closes, or exactly when that professional's hours end, MUST be offered. When the client has not chosen a professional, a start MUST be offered when at least one professional who performs every selected service can cover that whole range.
- **FR-008**: Confirmation MUST copy each selected service's name, duration, and price, in the client's order. The visit MUST record the business currency. A later change to the menu MUST leave those copied lines unchanged. A new booking MUST use the updated menu.
- **FR-009**: The total duration MUST be the sum of the copied line durations. The total price MUST be the sum of the copied line prices, in the business currency. Before confirmation and on the saved visit, the client MUST be able to see each line's name, duration, price, and start and end, both totals, the professional, and the visit's start and end. Each line's start and end MUST follow from the visit start, the confirmed order, and the copied durations.
- **FR-010**: If the range is no longer free, or the business or location is no longer accepting bookings, at the moment of confirmation, the product MUST create no visit and MUST tell the client to choose another time. When more than one confirmation would overlap the same professional, exactly one visit MUST be kept.
- **FR-011**: A visit confirmed with one service MUST be shown as one line. A visit already booked with one service before this feature MUST keep that service's name, duration, price, professional, start, and end, and MUST be shown as one line.
- **FR-012**: Moving a visit MUST keep the lines, their order, and their copied name, duration, and price. The new range MUST use the copied total duration, and the previous range MUST be freed. Until the notice cutoff, a client MUST be able to move an upcoming visit to another open start at the same location. The client MUST NOT be able to move it to another location. After the cutoff, the client MUST NOT be able to move it.
- **FR-013**: An owner MUST be able to move an upcoming visit to another open start, to another free professional at that location who still performs every service the client selected, or to another active location where the assigned professional works and is free for the whole range. A later rename of a selected service MUST NOT by itself block that move. When the new professional does not still perform every selected service, the move MUST be refused and the original professional MUST stay assigned.
- **FR-014**: Cancelling MUST cancel the whole visit and free the whole range. Cancellation at or before the cutoff MUST be recorded as on time. Cancellation by the client after the cutoff and before the start MUST be recorded as late. Cancellation by the owner before the start MUST be recorded as cancelled by the business. A single line MUST NOT be cancellable on its own. Notice rules MUST use the visit start.
- **FR-015**: After confirmation, the client and the business MUST NOT be able to add, remove, or reorder lines. An attempt MUST leave the visit unchanged.
- **FR-016**: The visit MUST have one status for the whole sequence. After the start, the owner or the assigned professional MUST be able to mark the whole visit completed or as a no-show. Before the start, that change MUST be refused. A completed, no-show, or cancelled visit MUST stay in that status if someone tries to cancel or move it again.
- **FR-017**: A day view MUST show one entry per visit, with the services in confirmed order, the location, the client name, the professional, the start and end, and the status. It MUST NOT show one entry per line. The owner MUST be able to open the day for one location or for the whole business. A signed-in professional MUST see only their own visits.
- **FR-018**: The client's visit list, and the business's view of that client, MUST show the lines in order, each line's start and end, the total duration, the total price, the professional, and the visit's start and end.
- **FR-019**: The email sent when a visit is confirmed, moved, or cancelled, and each reminder email for that visit, MUST name every service in confirmed order, the location, the professional, and the start and end in that location's time zone. A visit with one service MUST name that service. Reminder timing MUST stay unchanged. Sending or skipping one of these emails MUST leave the lines unchanged.
- **FR-020**: Search and a location's public profile MUST continue to list each service on its own. Confirming several services for one visit MUST NOT add a combined package to the menu.
- **FR-021**: When a booking or change cannot be saved, the product MUST tell the caller the reason, and MUST leave every previously saved visit unchanged.

### Key Entities

- **Visit**: One client's reserved time at one location with one professional, one start, one end, one status, and an ordered list of lines. The professional is occupied from the start until the end. The status is booked, cancelled on time, late cancellation, cancelled by the business, completed, or no-show.
- **Line**: One service the client placed on the visit. It keeps its place in the order and the name, duration, and price copied at confirmation. It has no professional and no status of its own. The total duration and total price of the visit are the sums of its lines.
- **Service**: An existing offering on the business menu, with a name, duration, and price. Changing or withdrawing it affects new bookings. It does not change lines already copied onto a visit.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A client who already has a location open can put two services in order and confirm a free visit in under 3 minutes.
- **SC-002**: A client can still confirm one service in under 3 minutes, and the saved visit shows one line with that service's name, duration, and price.
- **SC-003**: In any review of saved schedules, every visit occupies one professional for one continuous range equal to the sum of its line durations, and no other booked visit for that professional overlaps that range, including at another location.
- **SC-004**: After the menu name, duration, or price of a booked service changes, every reviewed visit still shows the lines copied at confirmation. In a review of 20 such visits, all 20 are unchanged.
- **SC-005**: The client and the business can both see every line in the confirmed order, the total price, and the single start and end within 5 seconds of confirmation.
- **SC-006**: When several clients confirm overlapping visits for the same professional, exactly one visit is kept.
- **SC-007**: On a day of up to 200 visits, each visit appears once, and the reader can name every service on it, the professional, and the start from that day.
- **SC-008**: At least 90% of clients who book two or more services complete confirmation without help from the business, when a professional who performs all of those services has an open range long enough for the visit.

## Assumptions

- The client chooses the order before confirming. The product does not reorder the services by name, price, duration, or menu position.
- The lines are fixed at confirmation. Adding, removing, or reordering them afterward is out of scope. A client who wants a different sequence cancels the visit and books again.
- One professional attends the whole visit. Assigning different professionals to different lines, group bookings, home visits, and travel time are out of scope.
- The professional remains with the client from the start until the end. Processing time, buffers, and gaps between services are out of scope. The professional is not free between the cut and the color.
- A visit contains at most 10 lines. That limit keeps one confirmation to a short sequence such as cut, color, and finish. Each service still follows the existing menu limits: a duration from 5 minutes through 8 hours, and a price of zero or more in the business currency.
- The same service may appear on more than one line. The list is the client's sequence, not a set of unique services.
- The signed-in client confirms a new visit. The owner does not create a visit on a client's behalf in this release.
- The client pays the business at the visit. The price they are shown is the total of the copied line prices. Deposits, refunds, packages, memberships, and separate add-on pricing are out of scope.
- Weekly hours remain one continuous range per day. The whole visit must fit inside the location's hours and the professional's hours at that location. Split shifts remain out of scope.
- Search, public profiles, booking notices, pauses, time blocks, account closure, and visit statuses stay as they are. This feature changes the copied service details from one service to an ordered list.
- A visit already booked with one service stays valid. It is shown as one line and keeps the name, duration, price, professional, and time it already has.
- Confirmation, change, cancellation, and reminder emails already go to the client. They name every service in order. Reminder lead times stay 24 elapsed hours and 60 elapsed minutes. This feature does not add a recipient or a new kind of message.
- English remains the language of the product.
