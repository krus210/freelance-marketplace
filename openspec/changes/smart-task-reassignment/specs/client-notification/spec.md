## Purpose

Notifies clients about task reassignment events and final match failure so they are informed of the status of their posted tasks.

## ADDED Requirements

### Requirement: Client notified on reassignment
The notification-service SHALL send a notification to the client when their task is reassigned to a new freelancer after a rejection. The notification SHALL include the task ID, the new freelancer's name, and the reassignment attempt number.

#### Scenario: Client receives reassignment notification
- **WHEN** notification-service receives a `task.reassigned` NATS event
- **THEN** a notification is sent to the client identified by `client_id` with the new freelancer's name and attempt number

#### Scenario: Reassignment notification content
- **WHEN** a reassignment notification is generated
- **THEN** it includes the task ID, new freelancer name, and attempt number (e.g., "Attempt 2 of 3")

### Requirement: Client notified on match failure
The notification-service SHALL send a notification to the client when their task reaches the maximum reassignment limit and is marked as failed. The notification SHALL include the task ID and the number of failed attempts.

#### Scenario: Client receives match failure notification
- **WHEN** notification-service receives a `task.match_failed` NATS event
- **THEN** a notification is sent to the client identified by `client_id` with the task ID and total failed attempts

#### Scenario: Match failure notification content
- **WHEN** a match failure notification is generated
- **THEN** it includes the task ID and a message indicating no suitable freelancer was found after 3 attempts

### Requirement: Client notification NATS subscriptions
The notification-service SHALL subscribe to `task.reassigned` and `task.match_failed` NATS subjects to trigger client notifications.

#### Scenario: Subscription to task.reassigned
- **WHEN** notification-service starts
- **THEN** it subscribes to the `task.reassigned` NATS subject

#### Scenario: Subscription to task.match_failed
- **WHEN** notification-service starts
- **THEN** it subscribes to the `task.match_failed` NATS subject

### Requirement: SendClientNotification RPC
The notification-service SHALL expose a `SendClientNotification` gRPC RPC that accepts `client_id`, `type`, `title`, and `body`, and returns `(success bool, notification_id string)`.

#### Scenario: Client notification sent via RPC
- **WHEN** `SendClientNotification` is called with valid parameters
- **THEN** the RPC returns `success: true` and a generated `notification_id`

#### Scenario: Client notification with missing client_id
- **WHEN** `SendClientNotification` is called with an empty `client_id`
- **THEN** the RPC returns `success: false` and an error
