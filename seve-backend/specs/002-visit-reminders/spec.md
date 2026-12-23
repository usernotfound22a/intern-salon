# Feature Specification: Visit Reminders

**Feature Branch**: `002-visit-reminders`

**Created**: 2026-11-21

**Status**: Draft

**Input**: User description: "Reminders. A visit is already saved with a start time, and mail is already queued in outbound_mail and sent by the poller. Add a reminder a day before and an hour before. That is the fastest way to cut no-shows."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Remind the client before the visit (Priority: P1)

A client who already has a booked visit receives an email one day before it starts and another email one hour before it starts. Each email tells them where to go, which service they booked, who will see them, and when the visit starts and ends. The client does not have to ask for the reminder or open the schedule.

**Why this priority**: A reminder before the visit is the change that cuts no-shows. The visit and the booking email already exist. This story adds the two nudges.

**Independent Test**: With one booked visit whose start was agreed more than 24 hours ahead, and that stays booked until it starts, the client receives one day-before email and one hour-before email, each once, with the visit's location, service, professional, start, and end.

**Acceptance Scenarios**:

1. **Given** a booked visit whose start was agreed more than 24 hours ahead, and the visit stays booked, **When** 24 hours remain before the start, **Then** the client receives one email that says the visit is one day away and states the location name, the service name, the professional's name, and the start and end in that location's time zone.
2. **Given** that same visit is still booked, **When** 60 minutes remain before the start, **Then** the client receives one different email that says the visit is one hour away and states the same visit facts in that location's time zone.
3. **Given** the day-before email was already sent, **When** that reminder is attempted again for the same start, **Then** the client receives no second copy. The same holds for the hour-before email.
4. **Given** a visit agreed with exactly 24 hours remaining, **When** the agreement is saved, **Then** the day-before reminder is due immediately and uses the one-day wording, and the hour-before reminder is still sent when 60 minutes remain.
5. **Given** a visit agreed with exactly 60 minutes remaining, **When** the agreement is saved, **Then** the hour-before reminder is due immediately and uses the one-hour wording, and a day-before reminder is not sent.
6. **Given** a visit agreed more than 24 hours ahead, **When** more than 24 hours remain, **Then** the day-before reminder has not been sent. **When** more than 60 minutes remain, **Then** the hour-before reminder has not been sent.
7. **Given** two booked visits for the same client, or for two clients, **When** their reminders are sent, **Then** each visit produces its own emails, and each email includes only that visit's location, service, professional, and time.
8. **Given** visits already booked when reminders begin, **When** a reminder's send window is still open, **Then** the client receives that reminder once. **When** the window has expired, **Then** that reminder is not sent.

---

### User Story 2 - Keep the reminder aligned with the visit (Priority: P1)

A reminder arrives only for the visit the client is actually expected to attend. Cancelling, moving, or agreeing a start after the reminder time has passed leaves out the reminder that no longer fits. A reminder that already arrived is not taken back.

**Why this priority**: A reminder for a cancelled or old time creates the no-show it was meant to prevent. This story is required for the emails in Story 1 to be trustworthy.

**Independent Test**: Starting from a booked visit that still has an unsent reminder, cancel it and confirm that reminder is not sent. Move a second visit to a new start and confirm a reminder is sent only for the new start, and only when that reminder's due time had not already passed when the new start was agreed.

**Acceptance Scenarios**:

1. **Given** a booked visit agreed less than 24 hours and at least 60 minutes ahead, **When** reminders run from agreement through the start, **Then** the client receives only the hour-before reminder, and no day-before reminder is sent at agreement or later.
2. **Given** a booked visit agreed with less than 60 minutes remaining, **When** reminders run through the start, **Then** the client receives no reminder email.
3. **Given** an unsent reminder for a booked visit, **When** the client cancels on time, cancels late, or the owner cancels, **Then** that reminder is not sent.
4. **Given** a reminder was already delivered, **When** the visit is later cancelled, completed, or marked as a no-show, **Then** the delivered email stays delivered and no further reminder is sent.
5. **Given** a booked visit whose reminders have not been sent, **When** the client or the owner moves it to a new start more than 24 hours ahead, **Then** no reminder is sent for the old start, and the new start can produce both reminders.
6. **Given** the day-before reminder was already sent, **When** the visit is moved to a new start 3 hours ahead, **Then** no further email is sent for the old start, the new start does not produce a day-before reminder, and the new start still produces the hour-before reminder.
7. **Given** a reminder was already sent for a start, **When** the visit leaves that start and later returns to it, **Then** that same reminder is not sent again.
8. **Given** the client has closed their account, **When** a reminder for their booked visit becomes due, **Then** no reminder is sent to the client, the business, or the professional, and the visit stays on the schedule unchanged.
9. **Given** a visit is moved to a start with exactly 24 hours remaining, **When** the move is saved, **Then** the day-before reminder is due for the new start, and no reminder is sent for the old start.
10. **Given** a booked visit whose reminder is due, **When** the owner pauses or retires the location, blocks the time, or deactivates the professional, and the visit stays booked, **Then** the reminder is still sent and the visit stays booked.
11. **Given** a booked visit and an unsent reminder for its start, **When** the owner changes the professional or the location and the start stays the same, **Then** no additional reminder is created, and the unsent reminder names the location, service, and professional on the visit when it is sent.
12. **Given** a reminder that otherwise applies, **When** the client is inside the cancellation notice, **Then** the reminder is still sent.
13. **Given** a reminder is sent or skipped, **When** the schedule is reviewed afterward, **Then** the visit's status, start, professional, and location are unchanged.

---

### User Story 3 - Send a late reminder while it can still help (Priority: P2)

If a reminder is not sent at the moment it is due, the client still receives it while it can change whether they show up. Once a nearer reminder has taken over, or the visit has started, the late reminder is dropped.

**Why this priority**: A short sending delay should not erase the no-show benefit. This story is secondary because the on-time emails in Story 1 already deliver that benefit when sending is prompt.

**Independent Test**: With a booked visit whose day-before reminder was missed, advance to two hours before the start and confirm one late day-before email is sent. Advance a second visit to 30 minutes before the start with its day-before still unsent and confirm only the hour-before email is sent.

**Acceptance Scenarios**:

1. **Given** a visit that was agreed before the day-before due time, and that reminder was not sent, **When** more than 60 minutes still remain before the start and more than 15 minutes have passed since the due time, **Then** the client receives one day-before email that states the actual start and does not say the visit is one day away.
2. **Given** the day-before reminder is sent by 15 minutes after its due time, **When** the client reads it, **Then** it says the visit is one day away.
3. **Given** a visit agreed at or before the hour-before due time, and the day-before reminder was never sent, **When** 60 minutes or less remain before the start and the visit is still booked, **Then** the client receives the hour-before reminder only.
4. **Given** the hour-before reminder is sent more than 15 minutes after its due time and before the start, **When** the client reads it, **Then** it states the actual start and does not say the visit is one hour away.
5. **Given** a reminder was never sent, **When** the visit start has been reached, **Then** the client receives no reminder.
6. **Given** a reminder is unsent and still inside its send window, **When** the visit is cancelled before the reminder is sent, **Then** the client receives no reminder.
7. **Given** a due reminder could not be sent, **When** it is still inside its send window and the visit is still booked for that start, **Then** a later attempt sends it once. After that send, a further attempt does not send a second copy.

---

### Edge Cases

- The location's clocks change on the day of the reminder. The day-before reminder is still due 24 elapsed hours before the start, and the hour-before reminder is still due 60 elapsed minutes before the start. The email shows the visit's start and end in the location's time zone.
- At the moment 60 minutes remain, the day-before reminder has expired. Only the hour-before reminder can still be sent.
- At the visit's start, the hour-before reminder has expired.
- A visit agreed at a reminder's due time also keeps the booking email the client already receives for that agreement. The reminder is a separate email.
- The client is inside the cancellation notice and can no longer move the visit themselves. The reminder is still sent when it otherwise applies.
- The owner pauses or retires the location, blocks the time, or deactivates the professional, and the visit stays booked. Reminders for that visit continue. The visit is not cancelled by this feature.
- The owner changes the professional or the location and the start stays the same. No extra reminder is created. A reminder that has not been sent yet names the location, service, and professional on the visit at send time. A reminder already sent is left as it was. The client still receives the change email this product already sends when a visit is moved.
- Sending or skipping a reminder does not change the visit's status, start, professional, or location, and does not free the time.
- The client's account email changes before the reminder is sent. The reminder goes to the email on the account at send time.
- The business contact address and the professional's address are not used as a substitute when the client cannot receive email.
- Visits already booked when reminders begin are included. Each reminder whose send window is still open is sent once. An expired reminder for those visits is not sent.
- A reminder attempt that is repeated after a successful send does not produce a second email.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Once a reminder is due, the client MUST receive it while it has not expired, for a booked visit whose current start was agreed at or before that reminder's due time. This applies to both the day-before reminder and the hour-before reminder.
- **FR-002**: The day-before reminder MUST be due 24 elapsed hours before the visit start. The hour-before reminder MUST be due 60 elapsed minutes before the visit start.
- **FR-003**: A reminder MUST be addressed to the email on the client's account at the time the reminder is sent.
- **FR-004**: The client MUST receive each reminder at most once for the same visit and the same start. An attempt that does not send MUST leave the reminder unsent so it can be tried again until it expires or the visit no longer qualifies.
- **FR-005**: A reminder MUST NOT be sent before its due time.
- **FR-006**: When a start is agreed after a reminder's due time, that reminder MUST NOT be sent for that start.
- **FR-007**: The day-before reminder expires once 60 minutes or less remain before the start. After expiry it MUST NOT be sent.
- **FR-008**: The hour-before reminder expires when the visit start is reached. At or after the start it MUST NOT be sent.
- **FR-009**: A reminder MUST be sent only while the visit is still booked for that same start.
- **FR-010**: After a visit is cancelled on time, cancelled late, cancelled by the business, completed, or marked as a no-show, the product MUST NOT send a further reminder.
- **FR-011**: When the start changes, an unsent reminder for the previous start MUST NOT be sent. The new start follows the same due, expiry, and agreement rules as a start agreed for the first time. A reminder already sent for a start MUST NOT be sent again when the visit returns to that start.
- **FR-012**: Every sent reminder MUST state the location name, the service name, the professional's name, and the visit's start and end in that location's time zone.
- **FR-013**: A day-before reminder sent by 15 minutes after its due time MUST say the visit is one day away. An hour-before reminder sent by 15 minutes after its due time MUST say the visit is one hour away. A reminder sent more than 15 minutes after its due time MUST state the actual start and MUST NOT describe a lead time that has already passed.
- **FR-014**: The day-before message and the hour-before message MUST use different wording so a client who receives both can tell them apart.
- **FR-015**: A reminder MUST include only the visit it belongs to. Other clients' names, email addresses, phone numbers, and appointments MUST stay out of it.
- **FR-016**: Sending or skipping a reminder MUST leave the visit's status, start, professional, and location unchanged.
- **FR-017**: When the client's account is closed, or that account has no email that can receive the reminder, the reminder MUST NOT be sent and the visit MUST stay unchanged.
- **FR-018**: Pausing or retiring a location, blocking time, or deactivating the professional MUST NOT stop a reminder while the visit stays booked.
- **FR-019**: Changing the professional or the location while keeping the same start MUST NOT create another reminder. A reminder not yet sent MUST describe the location, service, and professional on the visit when it is sent.
- **FR-020**: The minimum booking notice and the cancellation notice MUST NOT suppress a reminder that otherwise applies.
- **FR-021**: Visits already booked when reminders begin are treated as agreed before the due time of each reminder whose send window is still open. Each such reminder MUST be sent once. A reminder that has already expired MUST NOT be sent. A visit agreed after reminders have started follows FR-006.

### Key Entities

- **Visit**: An existing booked appointment with a start, an end, a location time zone, a location name, a service name, a professional, a status, and the client who booked it. For a start agreed after reminders begin, the visit remembers when that start was agreed. Booking or moving the visit to a different start sets that moment. A change of professional or location that keeps the same start leaves that moment as it is. A visit already booked when reminders begin has no separate agreed moment. It is treated as agreed in time for every reminder whose send window is still open.
- **Reminder**: One email owed for one visit and one start. It is either the day-before reminder or the hour-before reminder. It is sent at most once. After it is sent, it stays sent for that visit and that start. The client experiences it as an email.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: When email can be sent at the due time, a visit that stays booked and whose start was agreed at least 24 hours ahead produces exactly two reminder emails before the start. The client receives the day-before reminder no later than 15 minutes after it is due and the hour-before reminder no later than 15 minutes after it is due.
- **SC-002**: When email can be sent at the due time, a visit agreed less than 24 hours and at least 60 minutes ahead produces exactly one reminder email, the hour-before reminder, received no later than 15 minutes after it is due. A visit agreed less than 60 minutes ahead produces no reminder email.
- **SC-003**: After a visit is cancelled, completed, marked as a no-show, or given a different start, a review of later emails finds no reminder for a start that is no longer the booked start. Each reminder is received at most once for the same visit and start.
- **SC-004**: Every unsent reminder that is still inside its send window, for a visit that stays booked, is received before that reminder expires. In a review of 100 delayed reminders that remain applicable, all 100 are received before expiry.
- **SC-005**: When email can be sent at the due time, on a day with 200 booked visits whose reminders are due, every client who should receive a reminder receives it within 15 minutes of its due time.
- **SC-006**: In a review of sent reminders, every message lets the reader name the location, the service, the professional, and the start time without opening the schedule.

## Assumptions

- "A day before" means 24 elapsed hours before the visit start. "An hour before" means 60 elapsed minutes before the visit start. The email shows those times in the visit's location time zone.
- A reminder's send window opens at its due time and closes when it expires. The day-before window closes once 60 minutes or less remain. The hour-before window closes at the start.
- On time means the client receives the reminder by 15 minutes after it is due. That allowance is the short wait a client can have and still read the lead time in the message. A reminder that is sent later can still go out until it expires, with wording that does not claim the missed lead time.
- The reminder is an email to the client who booked the visit. It is additional to the email the client already receives when a visit is booked, moved, or cancelled. Those existing emails continue.
- The business and the professional keep using the schedule they already have. This feature does not add a reminder email for them.
- Lead times are fixed. Owners do not choose different lead times in this release, and clients do not turn reminders on or off in this release.
- Text messages, push notifications, phone calls, and a screen that lists sent reminders are out of scope.
- English is the language of the reminder, matching the product.
- A visit already stores its start, status, location, service, and professional. This feature does not change how a visit is booked, how notices work, or how a visit is marked completed or as a no-show.
- When the client closes an account, the visit remains on the business schedule and the reminder is skipped because there is no reachable client email.
- Visits already on the schedule when reminders begin are treated as agreed in time for any reminder whose send window is still open.
