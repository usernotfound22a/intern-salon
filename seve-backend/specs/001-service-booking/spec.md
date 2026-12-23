# Feature Specification: Service Booking

**Feature Branch**: `001-service-booking`

**Created**: 2026-10-17

**Status**: Draft

**Input**: User description: "I want to create a service booking application like fresha."

## Clarifications

### Session 2026-10-17

- Q: Can one business operate at more than one location? → A: Yes. A business can have multiple locations.
- Q: When a business has several locations, should each location have its own services and professionals, or should every location share one menu and one team? → A: One shared menu. A professional may work at one or more locations, with hours set at each location. Clients only see professionals working at the chosen location.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Book a visit (Priority: P1)

A client who wants an appointment opens one location of a business that is already accepting bookings, chooses one service, chooses a professional or the next available professional, picks an open time, and leaves with a confirmed visit at that location. The client and the business can both see that visit afterward.

**Why this priority**: Confirming a visit is the value of the product. A published menu without a booking still leaves the client calling the business.

**Independent Test**: With one business that already has a location, a service, a professional, and open hours, a client can confirm a visit at that location and both parties can see the same appointment.

**Acceptance Scenarios**:

1. **Given** a bookable location and a signed-in client, **When** the client chooses a service, a professional who performs it, and an open time and confirms, **Then** one appointment is saved at that location and shown to the client and the business with the location, service, professional, start, end, duration, and price, and the client receives an email stating the visit.
2. **Given** the client chooses any available professional, **When** they confirm an open time, **Then** the appointment is assigned to the qualifying professional with the lowest id. That person works at that location, performs that service, and is free for the whole visit.
3. **Given** the time was taken before the client confirmed, **When** they confirm, **Then** no appointment is created for them and they are asked to choose another open time.
4. **Given** the client is not signed in, **When** they try to confirm, **Then** they must create an account or sign in first, and the time is not reserved under their name until they do.
5. **Given** two clients confirm the same last open time, **When** both confirmations are processed, **Then** exactly one appointment is kept.
6. **Given** a person who forgot their password, **When** they request a reset for their email address and choose a new password, **Then** they can sign in with the new password and the previous password no longer works.
7. **Given** a business with two locations, **When** the client books a professional at the first location, **Then** the visit is stored at the first location, that professional is not offered at the second location for the same time, and a professional who works only at the second location is still offered there.

---

### User Story 2 - Publish a bookable business (Priority: P1)

An owner creates their business, lists what they offer, names who does the work, and sets when the doors are open, so clients have something real to book.

**Why this priority**: The booking journey needs a live offering. Owners must be able to publish that offering on their own.

**Independent Test**: A new owner can create a business with one location, add one service and one professional with working hours, and see that service offered at that location with at least one open time.

**Acceptance Scenarios**:

1. **Given** a signed-in person who does not yet own a business, **When** they enter the business name, description, contact email, and currency, and a first location with its name, address, city, time zone, contact phone, and weekly hours, **Then** the business and that location are saved and the location is not yet offered for booking.
2. **Given** that business, **When** the owner adds a service with a name, duration, and price, and assigns a professional to that location with working hours that can fit the service on a day the location is open, **Then** a client can see the service, the price, the duration, that professional, and at least one open time at that location.
3. **Given** a service that no professional assigned to a location performs, **When** a client views that location, **Then** that service is withheld from new bookings there.
4. **Given** an existing appointment, **When** the owner later changes that service's price or duration, **Then** the existing appointment keeps the price and duration that were shown when it was booked, and a new booking uses the updated values.
5. **Given** an owner who already has a business, **When** they try to create a second one, **Then** the second business is refused and the first business stays unchanged.
6. **Given** a new business whose owner has not set booking notices, **When** a client books and later cancels, **Then** the minimum notice is 15 minutes and the cancellation notice is 24 hours. **When** the owner sets different notices, **Then** later bookings and cancellations follow the new values.
7. **Given** a professional with no sign-in email, **When** a client books that professional, **Then** the visit is saved and the owner can see it on the schedule.
8. **Given** a bookable business, **When** the owner adds a second location and assigns a professional to it with working hours there, **Then** a client can book that professional at the second location and is not offered a professional who is not assigned there.
9. **Given** a professional who works at two locations, **When** the owner sets different weekly hours at each location, **Then** each location offers that professional only during the hours set for that location.

---

### User Story 3 - Change or cancel a visit (Priority: P2)

A client or the business can update an upcoming visit so the schedule matches what is actually going to happen.

**Why this priority**: Plans change. If people cannot move or cancel a visit, the calendar fills with appointments nobody will attend.

**Independent Test**: Starting from one upcoming appointment outside the notice window, a client can move it and can cancel it, and the business sees the same result.

**Acceptance Scenarios**:

1. **Given** an upcoming appointment still outside the notice window, **When** the client chooses another open time, **Then** the new time is reserved, the previous time is freed, both parties see the new time, and the client receives an email stating the new time.
2. **Given** the notice window has passed and the visit has not started, **When** the client cancels, **Then** the appointment is marked as a late cancellation and the time is freed.
3. **Given** an upcoming appointment still outside the notice window, **When** the client cancels, **Then** the appointment is marked as cancelled on time, the time is freed, and the client receives an email stating the cancellation.
4. **Given** the notice window has passed, **When** the client tries to move the visit themselves, **Then** the original time stays reserved and the client is told the business must make the change.
5. **Given** an upcoming appointment, **When** the owner cancels it, moves it to another open time, moves it to another free professional assigned to that location who performs that service, or moves it to another location where the assigned professional works and is free, **Then** the client sees the update and any freed time can be booked again.
6. **Given** a completed, no-show, or cancelled appointment, **When** anyone tries to cancel or move it, **Then** the appointment stays as it is.
7. **Given** an upcoming appointment still outside the notice window, **When** the client moves it, **Then** the visit stays at the same location.

---

### User Story 4 - Run the day's schedule (Priority: P2)

The business opens a day, sees who is coming, and records whether each visit happened.

**Why this priority**: The public booking only helps if the business can work from the same schedule on the day.

**Independent Test**: With several appointments on one day, the owner can read the full day, and the assigned professional can mark their own past-due visit completed or as a no-show.

**Acceptance Scenarios**:

1. **Given** appointments for several professionals on a day, **When** the owner opens that day for the whole business, **Then** they see each visit's time, location, client name, service, professional, and status.
2. **Given** appointments at two locations on the same day, **When** the owner opens that day for one location, **Then** they see only that location's visits.
3. **Given** a professional who can sign in, **When** they open that day, **Then** they see only their own visits at that business, with the location of each visit.
4. **Given** a visit whose start time has passed and that is still booked, **When** the owner or the assigned professional marks it completed or as a no-show, **Then** the status is saved.
5. **Given** a visit that has not started, **When** someone tries to mark it completed or as a no-show, **Then** it stays booked.

---

### User Story 5 - Find a business (Priority: P2)

A client who does not already have a business in mind searches by name, by the service they want, or by city, then opens a public profile and books from there.

**Why this priority**: Discovery is how a new client arrives. Booking a known business still works without it, so it follows the core booking stories.

**Independent Test**: With two bookable locations in different cities, a search by service and city returns only the matching location, and its public profile shows services without other clients' details.

**Acceptance Scenarios**:

1. **Given** bookable locations, **When** a client searches by a business name, a service name, or a city, **Then** the results are locations that match those words and are accepting bookings. Two locations of one business can both appear when both match.
2. **Given** a location the owner has paused, or a location that is not yet bookable, **When** a client searches, **Then** that location is omitted and a new booking there is refused. Another location of the same business that is still accepting bookings still appears.
3. **Given** a public profile, **When** a client opens it, **Then** they see the business description, that location's address and hours, the shared services with price and duration, and the professionals who work at that location, and they do not see other clients' names or appointments.

---

### User Story 6 - Close time that must not be booked (Priority: P3)

An owner, or a professional closing their own time, blocks a period so clients are not offered hours the business cannot honor.

**Why this priority**: Hours and time off keep the calendar honest, after the basic booking and change flows exist.

**Independent Test**: Blocking a free afternoon removes that afternoon from new bookings, while an appointment already inside a new block stays on the schedule.

**Acceptance Scenarios**:

1. **Given** a professional has open hours at one or more locations, **When** the owner or that professional blocks part of those hours, **Then** no new visit is offered inside the block at any location where that professional works.
2. **Given** the owner closes one location for a day, **When** a client looks at that location on that day, **Then** no times are offered there, and the business's other locations still offer their open times.
3. **Given** an appointment already falls inside a new block, **When** the block is saved, **Then** the appointment stays scheduled and remains visible to the business.

---

### User Story 7 - Look up a client (Priority: P3)

An owner finds a person who has booked with them and reviews that person's visits at this business.

**Why this priority**: Repeat visits are easier when the business can see past appointments. The first booking does not depend on this history.

**Independent Test**: A client with visits at two businesses appears, with only this business's visits, when this owner looks them up.

**Acceptance Scenarios**:

1. **Given** a client with past and upcoming visits at this business, **When** the owner opens that client, **Then** the owner sees the client's name, email, phone if one was given, and those visits.
2. **Given** a person who has never booked this business, **When** the owner looks through clients, **Then** that person is absent, including when they have booked somewhere else.
3. **Given** a client closes their account, **When** the owner opens that client's past visits, **Then** the visits remain without the client's name, email, and phone, and the person can no longer sign in.

---

### Edge Cases

- Two clients confirm the same remaining time. Exactly one appointment is saved. The other client is asked to pick a different time.
- The visit would run past the chosen location's closing time or the professional's working hours. That start time is withheld. A visit that ends exactly at closing is offered.
- The start time is in the past, or sooner than the minimum notice. It is withheld.
- A start that is off the 15-minute grid, or more than 90 days ahead, is withheld. Opening hours that are off that grid are refused.
- The service is longer than the open range that day. No start times are offered that day.
- The selected professional does not perform the service, is not assigned to the chosen location, is deactivated, or is blocked. They cannot be booked there.
- The owner pauses the business, or pauses the chosen location, while a client is choosing a time. Confirmation creates no appointment and explains that new bookings are not being accepted there. Other locations of a business stay bookable when only one location is paused. Pausing the business does not change a location's own state, so a location that was already paused stays paused when the business resumes.
- The owner changes price, duration, or professional assignment after a visit is booked. The booked visit keeps the service name, duration, and price from confirmation.
- A professional with future visits is deactivated, or is removed from a location. Those visits stay until the owner cancels or reassigns them. New visits are not assigned to that professional at a location they no longer work.
- Someone registers with an email that already has an account. They are asked to sign in, and a second account is not created.
- A client or the business tries to move or cancel a visit that is completed, marked as a no-show, or already cancelled. The appointment is left unchanged.
- The owner reassigns a visit to a professional who does not perform the service, is not assigned to that location, or is not free. The reassignment is refused and the original professional stays assigned.
- The owner moves a visit to a location where that professional does not work. The move is refused and the visit stays at the original location.
- All times for a visit are shown in that location's time zone, including on days when local clocks change. The visit keeps the clock time the client confirmed. Two locations of one business may use different time zones.
- The location is open on a day when the chosen professional has no working hours at that location. No times are offered for that professional there that day, even if they work those hours at another location.
- A professional already has a visit at one location. The same time is withheld at every other location of the business.
- The owner retires a location that still has upcoming visits. Those visits stay on the schedule, and that location is withheld from new bookings.
- The owner sets the notice window to zero. The client may cancel or move the visit until it starts.
- Overlapping blocks make the combined period unavailable.
- A client books a business they also own. The visit is allowed, and they appear as the client.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: A person MUST be able to create an account with their name, email address, and a password, then sign in and sign out. A password MUST be from 8 to 72 bytes. A client MAY add a phone number.
- **FR-002**: The product MUST refuse a second account for an email address that is already registered, and MUST let a person who forgot a password choose a new one through a message sent to that email address.
- **FR-003**: A client MUST be able to see and change only their own appointments. A business MUST be able to see only its own schedule, clients, and settings. A signed-in professional MUST be able to see only their own visits at that business.
- **FR-004**: A person MUST be able to create one business and update its name, description, contact email, and currency. A second business for the same owner MUST be refused. Currency MUST stay as chosen when the business was created. Booking notices belong to the business and apply at every location.
- **FR-005**: An owner MUST be able to add, edit, and withdraw services. Each service MUST have a name, a duration in whole minutes, and a price of zero or more in the business currency. A description is optional. Duration MUST be from 5 minutes through 8 hours.
- **FR-006**: An owner MUST be able to add professionals, choose which services each one performs, assign each one to one or more locations, set one continuous working range per day at each assigned location, record an optional email address, and deactivate a professional or remove them from a location. A professional can sign in only after they have their own account with that same email address. Until then, and when no email is recorded, they can still be booked at their assigned locations and the owner manages their schedule.
- **FR-007**: A service MUST be offered for new bookings at a location only when the business and that location are accepting bookings, the service is active, at least one active professional assigned to that location performs it, and that professional's working range at that location is long enough for the service on a day the location is open.
- **FR-008**: An owner MUST be able to pause and resume new bookings for the whole business or for one location. A paused location MUST be omitted from search and MUST refuse new bookings, while other locations of that business remain bookable. Marking the business as not accepting MUST withhold every location from new bookings and MUST NOT change any location's own state. Resuming the business MUST leave a location that was already paused still paused. Existing appointments MUST remain.
- **FR-009**: A signed-in client MUST be able to book one service for one visit at one location of one business, either with a chosen professional assigned to that location or with any available professional assigned to that location who performs that service. When more than one such professional is free for the whole visit, the product MUST assign the one with the lowest id. Professionals who are not assigned to that location MUST NOT be offered there.
- **FR-010**: A start time MUST be offered only when the whole visit fits inside that location's opening hours and that professional's working hours at that location, does not overlap another visit or blocked time for that professional at any location, is not in the past, is at least as far ahead as the minimum notice, and is at most 90 days ahead. Offered starts, opening hours, and working hours MUST fall on a 15-minute grid.
- **FR-011**: Times MUST be shown in the location's time zone. A visit that ends exactly when the location closes, or when that professional's hours at that location end, MUST be allowed. A visit that would end after either close MUST be withheld.
- **FR-012**: Confirming a free time MUST create one appointment that records the business, location, client, service name, duration, price, currency, professional, start, end, and a booked status. Later edits to the service MUST leave the recorded name, duration, and price unchanged.
- **FR-013**: If the time is no longer free, or the business or location is no longer accepting bookings, at the moment of confirmation, the product MUST create no appointment and MUST tell the client to choose another time.
- **FR-014**: When more than one client confirms the same time, exactly one appointment MUST be kept.
- **FR-015**: A client MUST be able to see their upcoming and past appointments. Appointment and client lists show 50 rows at a time and at most 200. The caller can ask for the next rows.
- **FR-016**: Until the notice cutoff, a client MUST be able to move an upcoming appointment to another time at the same location that passes the same availability rules. The previous time MUST be freed. The client MUST NOT be able to move the visit to a different location.
- **FR-017**: A client MUST be able to cancel an upcoming appointment before it starts. Cancellation at or before the cutoff MUST be recorded as on time. Cancellation after the cutoff MUST be recorded as late. In both cases the time MUST be freed.
- **FR-018**: After the cutoff, a client MUST be prevented from moving the appointment themselves.
- **FR-019**: An owner MUST be able to cancel an upcoming appointment or move it to another qualifying open time, to another free professional assigned to that location who performs that service, or to another active location where the assigned professional works and is free. The client MUST see the updated appointment.
- **FR-020**: An owner MUST be able to set the cancellation notice and the minimum booking notice. Until they do, cancellation notice is 24 hours before the start and minimum booking notice is 15 minutes before the start. A notice of zero means the client may still cancel or move until the visit starts. Cancellation notice MUST be at most 30 days. Minimum booking notice MUST be at most 7 days.
- **FR-021**: A completed, no-show, or cancelled appointment MUST stay in that status if someone tries to cancel or move it again.
- **FR-022**: An owner MUST be able to open any day for one location or for the whole business and see each visit's time, location, client name, service, professional, and status. A signed-in professional MUST see only their own visits for that business, including the location of each visit.
- **FR-023**: After a booked visit's start time, the owner or the assigned professional MUST be able to mark it completed or as a no-show. Before the start time, that change MUST be refused.
- **FR-024**: A client MUST be able to search by business name, service name, or city and open a location's public profile showing the business description, that location's address and hours, the shared services with price and duration, and the professionals assigned to that location. Other clients' names and appointments MUST stay off that profile. Two matching locations of one business MUST be able to appear as separate results.
- **FR-025**: Search results MUST include only locations that are currently bookable.
- **FR-026**: An owner MUST be able to find each client who has booked with the business and see that client's name, email, phone if provided, and appointments at that business only.
- **FR-027**: An owner MUST be able to block time for one professional or close one location for a period. A signed-in professional MUST be able to block their own time. New bookings MUST be withheld during that professional's blocked time at every location, and during a location closure at that location only.
- **FR-028**: A block that covers an existing appointment MUST keep that appointment on the schedule.
- **FR-029**: When a booking, change, or block cannot be saved, the product MUST tell the caller the reason in the message they read, and MUST leave every previously saved visit unchanged.
- **FR-030**: After an appointment is confirmed, moved, or cancelled, the client and the business MUST both be able to see the result on their schedules, and the client MUST receive an email that states what changed.
- **FR-031**: A person MUST be able to close their account. After closure they MUST be unable to sign in, and their name, email, and phone MUST be removed from business client views. Visits already on a business schedule MUST remain so the business can still read its past day.
- **FR-032**: An owner MUST be able to add, update, and retire locations of their business. Each location MUST have a name, address, city, time zone, contact phone, and weekly opening hours, with one continuous range on each open day. A business MAY have more than one location, and those locations MAY use different time zones. A business with no active location MUST NOT accept new bookings.
- **FR-033**: A retired location MUST be withheld from search and from new bookings. Visits already booked at that location MUST remain until cancelled or moved.

### Key Entities

- **Account**: A person who can sign in, with a name, email address, password, and an optional phone number. One account may book as a client and may own one business.
- **Business**: The brand a client books with, owned by one account. It has a name, description, contact email, one currency, booking notices, a paused or accepting state, and one or more locations.
- **Location**: One place the business operates. It has a name, address, city, time zone, contact phone, weekly opening hours, and an active, paused, or retired state. A business can have more than one location.
- **Service**: A bookable offering on the business's single menu, with a name, optional description, duration, price, and an active or withdrawn state. The same service is available at a location when a professional assigned there performs it.
- **Professional**: A person who performs services for the business, with the services they perform, the locations they work, weekly working hours at each of those locations, an optional sign-in email, and an active or inactive state. A professional is offered only at assigned locations and cannot attend two locations at the same time.
- **Time block**: A period when a professional is unavailable at every location, or when one location is closed, beyond the weekly hours.
- **Appointment**: A client's reserved visit at one location, with the service details captured at booking, the assigned professional, start and end in that location's time zone, and a status of booked, cancelled on time, late cancellation, cancelled by the business, completed, or no-show.
- **Client record**: The view a business has of an account that has booked there, limited to that business's appointments.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A new owner can create a business with one location, add one service and one professional, and see at least one open time in under 15 minutes.
- **SC-002**: A client who already has a location open can choose a service and confirm a free time in under 3 minutes.
- **SC-003**: A client who confirms a time that is still free receives that appointment on that confirmation. They are never left unsure whether the visit was saved.
- **SC-004**: In any review of saved schedules, no professional has two visits that overlap, including across different locations, and every saved visit falls inside that location's hours and that professional's hours at that location at the time of booking.
- **SC-005**: The client and the business can both see a new or updated appointment within 5 seconds of it being saved.
- **SC-006**: A client can cancel or move an upcoming visit that is still outside the notice window in under 1 minute, without contacting the business.
- **SC-007**: From one day view of a single location, or of the whole business, a business can tell who is expected, at which location, for which service, and with which professional, for a day of up to 200 visits across up to 20 professionals.
- **SC-008**: When several clients confirm the same last remaining time, exactly one of them keeps it.
- **SC-009**: At least 90% of clients complete a first booking, a cancellation, or a reschedule without needing help from the business, when the rules allow that action.

## Assumptions

- The product serves appointment businesses such as hair, beauty, wellness, and similar local services. The first release is aimed at one owner, their professionals, and the clients who book them.
- The product starts fresh. It does not depend on an existing client list, calendar, or payment account.
- Clients pay the business at the visit. The price is shown before confirmation so the client knows what to expect. Taking payment, deposits, refunds, or no-show fees inside the product is out of scope.
- A visit contains one service. Booking several services in one visit, group classes, home visits, and travel time are out of scope.
- A business can operate at more than one location. Each location has its own address, city, time zone, and opening hours. The business has one service menu. A professional may be assigned to one or more locations, with working hours set at each assigned location. Clients see only the professionals assigned to the location they picked. A professional cannot be booked at two places at the same time.
- Weekly hours are one continuous range per day for each location, and one continuous range per day for each professional at each location they are assigned to. Split shifts are out of scope.
- Clients can book up to 90 days ahead. Offered times and weekly hours use a 15-minute grid.
- Search matches the words a client types against business name, service name, and city. Maps, distance ranking, reviews, ratings, and photo galleries are out of scope.
- Confirmation, reschedule, and cancellation are shown in the product and emailed to the client. Text-message reminders, marketing campaigns, loyalty points, and discount codes are out of scope.
- Gift cards, memberships, packages, retail sales, inventory, payroll, and commissions are out of scope.
- Medical records, prescriptions, and insurance billing are out of scope.
- The same tasks are available on a phone and on a computer. Separate store apps are out of scope.
- Appointment history is kept for the life of the account. A person can ask for their account to be closed, after which they can no longer sign in and their personal contact details are removed from client views. Businesses keep the visit history they need to understand past schedules, with the closed client's contact details removed.
- English is the language of the product in this release.
- One owner account manages the business. Professionals with an email on their profile may sign in only to see their visits, mark those visits, and block their own time.
