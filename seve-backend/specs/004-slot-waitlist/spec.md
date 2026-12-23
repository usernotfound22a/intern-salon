# Feature Specification: Slot Waitlist

**Feature Branch**: `004-slot-waitlist`

**Created**: 2026-11-22

**Status**: Draft

**Input**: User description: "A waitlist on time_taken. When a confirm loses the race, offer to be notified if that time frees up. Cancel and reschedule already free the slot."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Ask to be told when a taken time frees (Priority: P1)

A signed-in client confirms a visit and the time has already been taken. No visit is created. Together with that refusal, the client can ask to be notified if that same time frees up. Asking does not reserve the time. A client who leaves the refusal without asking is not waiting.

**Why this priority**: The lost confirmation is the moment a client wants the time and cannot have it. The offer is the feature. Notification only helps after the client has asked.

**Independent Test**: With one bookable location and one professional who is already booked for the whole visit the client wants, the client confirms that start, gets no visit, asks to be notified, and is waiting only for that location, those services in that order, that start, and that professional.

**Acceptance Scenarios**:

1. **Given** a signed-in client and a start that was taken before they confirmed, **When** they confirm a location, an ordered list of services, a professional, and that start, **Then** no visit is created, they are asked to choose another time, and they can ask to be notified if that time frees up.
2. **Given** the same refusal, **When** the client asks to be notified, **Then** one wait is saved for that client, location, ordered services, start, and chosen professional. The visit that already occupies the time stays as it is, and the wait reserves nothing.
3. **Given** the client chose any available professional and every qualifying professional was taken, **When** they ask to be notified, **Then** the wait is for any qualifying professional at that location who can perform every selected service for the whole visit at that start.
4. **Given** the client is shown the refusal, **When** they leave without asking, **Then** no wait is saved.
5. **Given** confirmation is refused because the professional cannot perform the services, the start is outside hours or notice, or the business or location is not accepting bookings, **When** the client sees the refusal, **Then** no wait is offered and no wait is saved.
6. **Given** the client is already waiting for that same location, ordered services, start, and professional choice, **When** a later confirmation of that same time is taken and they ask again, **Then** they stay on that one wait and a second wait is not saved.
7. **Given** two clients confirm the same last open time, **When** both confirmations are processed, **Then** exactly one visit is kept, and only the client who lost is offered the chance to be notified.
8. **Given** the only visit occupying the start is one this client already holds, **When** they confirm another visit for that start, **Then** no new visit is created, they are told the time was taken, and no wait is offered.
9. **Given** the client already has 10 active waits, **When** they ask to wait for an eleventh distinct time, **Then** they are told they already have 10 waits, and the eleventh wait is not saved.
10. **Given** the client is waiting, **When** the owner or the assigned professional opens that day, **Then** they see the booked visits and do not see the wait. The business and the professional receive no email because the client asked to wait.

---

### User Story 2 - Hear when a cancellation or a move frees that time (Priority: P1)

A client who asked to be notified receives one email when a cancellation or a successful move makes that time bookable again. The email does not reserve the time. The first person to confirm it keeps it. Cancel and move free the previous time whether or not anyone is waiting.

**Why this priority**: A wait with no notice when the time frees does not help the client. Cancellation and moving are already how a time becomes free, and this story uses that.

**Independent Test**: With one client waiting for a start that is fully covered by another client's visit, cancel that visit and confirm the waiting client receives one email, the time is still open, and a different client can confirm it first.

**Acceptance Scenarios**:

1. **Given** a client is waiting for a start that is not bookable, **When** another client's upcoming visit is cancelled and that cancellation makes the waited start bookable, **Then** the waiting client receives one email. The email names the location, the services in the waited order, the current duration and price of each service, the start and end in that location's time zone, and the professional when they chose one. It says the time is not reserved and that they have to confirm it to keep it. It names no other client. The business and the professional do not receive that email.
2. **Given** the client waited for any available professional, **When** the email is sent, **Then** it says a professional who performs every selected service is free at that start, and it does not promise a named professional.
3. **Given** a client or the owner moves an upcoming visit to another open time, **When** the move is saved and the previous time makes a waited start bookable, **Then** each matching waiting client receives one opening email. The new time does not produce an opening email.
4. **Given** a cancellation or a move is refused, **When** the schedule is reviewed, **Then** the visit is unchanged, nothing is freed, and no opening email is sent.
5. **Given** the waiting client is the person who cancelled the visit or moved off that time, **When** that change is saved, **Then** that client receives no opening email for the time they just freed.
6. **Given** a cancellation or a move is saved and the waited start is still not bookable, **When** the schedule is reviewed, **Then** no opening email is sent and the wait remains.
7. **Given** an opening email was sent, **When** the time stays bookable, **Then** the client receives no second copy for that same opening.
8. **Given** several clients are waiting for a start that a cancellation makes bookable, **When** the cancellation is saved, **Then** each of those clients receives one email, the time is reserved for none of them, and the first client to confirm it keeps the visit. Exactly one visit is saved.
9. **Given** a client who was not waiting confirms the freed time before a waiting client does, **When** the waiting client later confirms, **Then** the waiting client gets no visit and their one wait remains, so a later freeing can notify them again.
10. **Given** nobody is waiting, **When** a client or the owner cancels or moves a visit, **Then** the previous time is freed exactly as it is today.
11. **Given** the opening email could not be delivered and the waited start is still bookable for that opening, **When** delivery is attempted again, **Then** the client receives the email once. After it has been delivered, a further attempt does not send a second copy.
12. **Given** the waiting client confirms that location, those services in that order, and that start before or after the email, **When** the visit is saved, **Then** the wait ends. If they had chosen a professional, the visit is with that professional. If they had not, any qualifying professional at that start ends the wait. They receive the usual booking email and no opening email for a time they now hold.

---

### User Story 3 - Stop waiting when the notice can no longer help (Priority: P2)

A client can see what they are waiting for and can leave. A wait also ends when the start can no longer be booked, or when the client closes their account. Leaving or ending a wait does not change any visit.

**Why this priority**: An opening email after the client has given up, or after the start can no longer be booked, creates a false chance. The notice in Story 2 is trustworthy only with these endings.

**Independent Test**: With one active wait, the client leaves it, the covering visit is then cancelled, and the client receives no opening email.

**Acceptance Scenarios**:

1. **Given** a client with an active wait, **When** they view their waits, **Then** they see the location, the services in order, the start, either the chosen professional or that any available professional was accepted, and that the time is not reserved.
2. **Given** an active wait, **When** the client leaves it, **Then** a later cancellation or move that frees that time sends them no opening email.
3. **Given** an active wait, **When** the start falls inside the minimum booking notice or passes, **Then** the wait ends and no opening email is sent.
4. **Given** an active wait, **When** the client closes their account, **Then** the wait ends, no opening email is sent to the client, the business, or the professional, and visits already on the schedule stay.
5. **Given** an opening email was already delivered, **When** the client later leaves the wait, the start can no longer be booked, or the account is closed, **Then** the delivered email stays delivered and no further opening email is sent.
6. **Given** the client received an opening email and someone else then confirmed that time, **When** a later cancellation or move makes the same request bookable again and the client has not left the wait, **Then** the client receives one new opening email.
7. **Given** a client joins, leaves, or ends a wait, and that action is not itself a confirmation, cancellation, or move, **When** the schedule is reviewed, **Then** every saved visit keeps its status, professional, location, and time.
8. **Given** an opening email is sent because a visit was cancelled or moved, **When** the schedule is reviewed, **Then** the only visit change is that cancellation or move.

---

### User Story 4 - Ask after a move loses the time (Priority: P2)

A client who tries to move a visit onto a time that was just taken can ask to be notified if that destination frees up. The visit they already have stays where it is.

**Why this priority**: Moving onto a taken time is the same lost time as a new confirmation. It follows the core offer because the client already has a visit.

**Independent Test**: With one upcoming visit and a destination that is already taken, the client tries to move, keeps the original visit, asks to be notified about the destination, and is waiting only for that destination.

**Acceptance Scenarios**:

1. **Given** an upcoming visit the client is still allowed to move, **When** they choose a destination that was just taken, **Then** the original visit stays reserved, no visit is created at the destination, and they can ask to be notified if that destination frees up.
2. **Given** that refusal, **When** they ask to be notified, **Then** one wait is saved for the destination they tried to take, and the original visit is unchanged.
3. **Given** the owner tries to move a visit onto a taken time, **When** the move is refused, **Then** the visit stays unchanged and the owner is not offered a wait on the client's behalf.
4. **Given** a move is refused because the notice window has passed, the destination is outside hours, or the destination professional cannot perform the services, **When** the client sees the refusal, **Then** no wait is offered and the original visit stays unchanged.
5. **Given** the client is waiting for a destination from a refused move, **When** a later cancellation or successful move makes that destination bookable, **Then** they receive one opening email, and their original visit stays until they move it themselves.

---

### Edge Cases

- The freed visit is longer than the visit the client is waiting for, and the waited start falls inside the freed range. The client is notified only when the whole waited visit is bookable at that start.
- The freed visit covers only part of the waited visit, or another visit or block still covers the waited start. No opening email is sent, and the wait remains.
- The client waited for one professional, and a different professional's visit is cancelled or moved. No opening email is sent for that wait.
- The client waited at one location, and the professional's time frees because a visit at another location was cancelled or moved. An opening email is sent only when the waited visit is bookable at the waited location.
- Haircut then Color is a different wait from Color then Haircut. The same service selected twice is a different wait from that service selected once.
- A cancellation inside the cancellation notice still frees the time. An opening email is sent when the start is still bookable under the minimum booking notice.
- The owner moves a visit to another professional at the same start. Clients waiting for the previous professional are notified when that start is bookable for them. Clients waiting for the new professional are not told that a time freed.
- A block is removed, hours are extended, a professional is reactivated, or a paused location or business resumes, and no visit is cancelled or moved. No opening email is sent.
- A block or a closure still covers the waited start after a cancellation or move. No opening email is sent, and the wait remains.
- A visit is completed or marked as a no-show. No opening email is sent.
- A service on the wait is renamed, repriced, or given a new duration before the email is sent. The email shows the current name, duration, and price. The wait remains the same selected services. If the new duration means the start is not bookable, no email is sent.
- A selected service is withdrawn, the professional no longer performs it, or the location is paused or retired, so the start cannot be confirmed. No opening email is sent. The wait remains until the client leaves, the start can no longer be booked, or the account is closed.
- The only visit occupying a start is one the confirming client already holds. They are told the time was taken, and no wait is offered.
- Another person's visit and the waiting client's own visit both occupy the start. The client's own cancellation or move sends them no opening email. The wait remains until a later change makes the start bookable.
- Two clients wait for the same start and both confirm after the email. Exactly one visit is kept.
- The client books a different start, a different location, or a different service order. Other waits stay active.
- The client waited for a named professional and later books that start with a different professional. The named wait stays active.
- All times in the email and in the client's list of waits use the waited location's time zone.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: When a signed-in client's confirmation saves no visit because that time was just taken, the product MUST tell them the time was taken and MUST offer a choice to be notified if that time frees up. The choice MUST be offered for a chosen professional and for any available professional. It MUST NOT be offered when confirmation is refused for any other reason, or when the only visit occupying that time is one the same client already holds.
- **FR-002**: Accepting the choice MUST save a wait and MUST NOT create a visit, reserve the time, or change any saved visit.
- **FR-003**: A wait MUST record the client, the location, the ordered services they tried to confirm, the start, and either the professional they chose or that any qualifying professional is acceptable. The same client, location, ordered services, start, and professional choice MUST be one wait. Asking again MUST keep that one wait.
- **FR-004**: A client MUST have at most 10 active waits. An eleventh distinct request MUST save nothing, MUST tell the client they already have 10 waits, and MUST leave the existing waits unchanged.
- **FR-005**: Leaving the refusal without asking MUST save no wait.
- **FR-006**: A successful cancellation of an upcoming visit MUST free that visit's whole range, whether or not anyone is waiting. Cancellation on time, late cancellation, and cancellation by the owner all qualify. A refused cancellation MUST free nothing.
- **FR-007**: A successful move MUST free the previous range and reserve the new range, whether or not anyone is waiting. A refused move MUST leave the current visit unchanged and MUST free nothing.
- **FR-008**: A waited request is bookable only when a new confirmation of that same location, ordered services, start, and professional choice would be accepted. The whole visit MUST fit the location's opening hours and the professional's working hours, MUST NOT overlap another visit or blocked time, MUST meet the minimum booking notice, MUST be at most 90 days ahead, and MUST fall on the 15-minute grid. The business and location MUST be accepting bookings, and every selected service MUST still be active. For a chosen professional, that person MUST be free for the whole visit and MUST still perform every selected service at that location. For any available professional, at least one such professional MUST be free for the whole visit.
- **FR-009**: When a cancellation or a successful move makes a waited request bookable, and that request was not bookable immediately before the change, the product MUST send the waiting client one opening email. The email MUST NOT reserve the time. If the request is still not bookable after the change, the product MUST send no email and MUST keep the wait.
- **FR-010**: The opening email MUST name the location, the services in the waited order, the current duration and price of each service in the business currency, and the start and end in that location's time zone. It MUST name the chosen professional when the client chose one. When the client did not choose one, it MUST say that a professional who performs every selected service is free, and MUST NOT name a professional. It MUST say the time is not reserved and that the client has to confirm it to keep it. It MUST NOT name any other client.
- **FR-011**: A client MUST NOT receive an opening email because of a cancellation or move they just made. A client who, after the change, already holds a matching visit MUST NOT receive an opening email, and that wait MUST end.
- **FR-012**: Removing a block, changing hours, reactivating a professional, resuming a location, resuming a business, completing a visit, or marking a no-show MUST NOT by itself send an opening email.
- **FR-013**: After an opening email has been delivered for an opening, the client MUST NOT receive a second copy for that same opening. If that request later becomes unbookable and a later cancellation or move makes it bookable again while the client is still waiting, the product MUST send one new opening email.
- **FR-014**: If an opening email was not delivered and the request is still bookable on that same opening, a later attempt MUST deliver it once.
- **FR-015**: The first client to confirm a bookable start MUST keep that visit. A waiting client who loses again MUST keep their existing wait. Exactly one visit MUST be saved when several confirmations overlap.
- **FR-016**: When the waiting client confirms that location, those services in that order, and that start, the wait MUST end. A chosen professional matches only a visit with that professional. An any-available wait matches a visit with any qualifying professional. Confirming a different start, location, or service order MUST leave the wait active. The saved visit MUST follow the existing confirmation rules, including the price and duration current at confirmation.
- **FR-017**: A client MUST be able to see each active wait and MUST be able to leave one. A wait they left MUST NOT produce a later opening email.
- **FR-018**: A wait MUST end with no opening email when the start falls inside the minimum booking notice or is in the past. When the client closes their account, every remaining wait MUST end with no opening email to the client, the business, or the professional.
- **FR-019**: When a client tries to move an upcoming visit and the destination was just taken, the product MUST leave the original visit unchanged and MUST offer the same choice to be notified about that destination. Accepting MUST save a wait for the destination and MUST NOT move the visit. A move refused for any other reason MUST NOT offer a wait. The owner MUST NOT be able to add a client to a wait.
- **FR-020**: The business, its professionals, and other clients MUST NOT see who is waiting. A day schedule MUST NOT show a wait as a visit. Only the waiting client receives the opening email.
- **FR-021**: Joining, leaving, ending a wait, or sending an opening email MUST leave every saved visit's status, professional, location, and time unchanged, except where the client or the owner separately confirms, cancels, or moves a visit under the existing rules.

### Key Entities

- **Wait**: A signed-in client's request to be notified about one start at one location for an ordered list of services. It names either one professional or any qualifying professional. It is not a visit, it holds no time, and it is active until the client leaves, the client books that start, the start can no longer be booked, or the account is closed.
- **Visit**: An existing reserved appointment. Cancelling it frees its whole range. Moving it frees the previous range and reserves the new one. Those are the changes that can make a waited start bookable.
- **Opening**: One period during which a waited request is bookable because a cancellation or a successful move made it so. One delivered email covers that opening. A later opening can occur only after the request has been unbookable again.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A client whose confirmation loses a time can ask to be notified in one step, in the same moment they are told the time was taken, and still has no visit afterward.
- **SC-002**: When a cancellation or a successful move makes a waited start bookable, each waiting client receives one email within 1 minute of that change being saved, and a client who was not waiting can still confirm that time first.
- **SC-003**: In every case where several clients confirm the freed time, exactly one visit is kept.
- **SC-004**: In a review of 20 opening emails, all 20 match a start that client asked for, name no other client, and describe a time that could be confirmed when the email was sent.
- **SC-005**: A client who does not ask, who leaves the wait, whose start can no longer be booked, or whose account is closed receives no later opening email. In a review of those four endings, zero opening emails are sent after the ending.
- **SC-006**: In a review of successful cancellations and successful moves, the previous time is free afterward in every case, including when nobody is waiting and when several clients are waiting. A refused cancellation or a refused move leaves the visit where it was.
- **SC-007**: At least 90% of clients who are offered the choice can say whether they are waiting and that the time is not reserved, without help from the business.

## Assumptions

- The choice is explicit. A lost confirmation does not put the client on a wait by itself.
- The email tells the client the time is open. It does not book the visit for them. They confirm it the same way they confirm any visit, and the usual booking rules decide who keeps it. Waiting gives no priority.
- Every client waiting for that opening is notified. The time is reserved for none of them. A held slot, a claim window, and notifying one client at a time are out of scope.
- A wait is for the start the client tried to take, at that location, for those services in that order. A wait for any other start on the same day, for a different location, or for a different order is a different request. Browsing a taken time without a refused confirmation does not offer a wait.
- The services and their order follow the current booking rules, including one service or a sequence of up to 10. The same service may appear more than once. The wait stores the selected services. Names, durations, and prices in the email are the current menu values. The price and duration on a visit are still copied when the client confirms.
- Cancel and successful move are the only changes that send an opening email. Both already free the previous time. This feature does not add a new way to release time, and it does not change who may cancel or move, the cancellation notice, or the minimum booking notice.
- On-time cancellation, late cancellation, and cancellation by the owner all free the time. A move by the client, while they are still allowed to move, and a move by the owner also free the previous time. The client's own change does not email that client about the time they freed.
- A refused move can create a wait for the destination the client failed to take. The owner is not offered that choice, and the owner cannot place a client on a wait.
- A client may have 10 active waits. That cap keeps one person from asking for every taken start. The business does not see or manage the list in this release.
- The opening email goes only to the waiting client's account email. Text messages, push notifications, and email to the business or the professional are out of scope. The business is not told that someone is waiting.
- No separate email is sent when a wait ends, when a service is withdrawn, or when a start can no longer be booked. The only new email is the opening email.
- If the first delivery does not reach the client and the time is still bookable for that opening, the client still receives one email. They do not receive a second copy after it arrives.
- Joining a wait does not change the day schedule. Search, public profiles, reminders, booking notices, pauses, time blocks, and visit statuses stay as they are.
- English remains the language of the product.
- Clients pay the business at the visit. This feature does not take payment or charge for a place on the wait.
