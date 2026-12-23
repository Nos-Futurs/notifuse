# Notifuse · Nos Futurs

This independent fork starts from **[Notifuse v39.1](https://github.com/Notifuse/notifuse/tree/1e73290eb0027dc26dbf27a8f2c45aeba391f4ef)**, released under the [GNU Affero General Public License v3.0](LICENSE). It includes our native Brevo integration and delivery fixes.

Upstream [adopted the Business Source License 1.1 from v40](https://www.notifuse.com/docs/self-hosting/licence/). We develop our own code to keep this fork under the AGPL and avoid taking on the upstream business licence. **Every feature we develop is available to all users without a paid licence key.**

We use public descriptions of problems and user needs to decide what to improve. We design, implement and test those improvements independently on the v39 codebase. We do not merge or translate later Business Source License code into this fork.

Notifuse is a modern, self-hosted emailing platform that allows you to send newsletters and transactional emails at a fraction of the cost. Built with Go and React, it provides enterprise-grade features with the flexibility of open-source software.

<img alt="Email Editor" src="https://github.com/user-attachments/assets/f650ac1b-58fd-44fb-884d-e9811255f1e4" />

## Running with Docker Compose

Use Compose 2.24 or newer. Keep a dedicated `.env` file with a unique random `SECRET_KEY` of at least 32 bytes and a strong `DB_PASSWORD`. Every entry reaches the API container, so remove unrelated secrets and stale settings. From a checkout run `docker compose up -d --build` and open [the console](http://localhost:8081). PostgreSQL listens on the host at 127.0.0.1 port 5433.

With a published fork image you can use just `compose.yaml` and `.env`. Set `NOTIFUSE_IMAGE` (default `ghcr.io/nos-futurs/notifuse`) and pin `NOTIFUSE_VERSION` to an available release tag (default `latest`). Run `docker compose up -d --no-build`.

### Moving a local PostgreSQL 17 volume to 18

Back up all databases, roles, secrets and files independently and verify the backups. Stop writes and run `docker compose down` with the old configuration. Never use `-v` during an upgrade. Retain the same project name, credentials, database prefix and secret key. Set `DB_EXPECT_EXISTING=true` on an existing installation. Check that the volume filesystem has free space for 2.2 times the old cluster plus 256 MiB.

On startup Compose reads the stopped `postgres-data` volume, takes a snapshot in `postgres-upgrade-backup`, and upgrades a copy into `postgres-18`. Keep all three volumes. Review custom PostgreSQL settings separately. External tablespaces, replicas and nonstandard layouts need a manual upgrade. External databases can stay on PostgreSQL 17.

Check the database logs, workspace contents and application health before allowing writes. If the upgrade fails, keep the volumes for diagnosis. Before new writes, you can stop the new stack and start the old configuration against the original volume. After new writes, reconcile or restore those changes first or they will be lost.

## Sending limits

Each email integration has its own sending rate and concurrency limit. Set `EMAIL_QUEUE_CONCURRENCY` for API providers (default 10) and `EMAIL_QUEUE_SMTP_CONCURRENCY` for SMTP (default 1). Both accept integers from 1 to 256. Limits apply per worker process. Leave enough provider capacity for transactional messages and other instances.

## Privacy

This fork sends no installation or usage telemetry to Notifuse. Legacy telemetry settings have no effect. Workspace reporting and delivery statistics remain available locally. The optional newsletter subscription in setup shares only the address you submit with the newsletter service.

### Update notices

Workspace owners and root users see release notices on the workspace selection page. Set `CHECK_FOR_UPDATES=false` to disable them. The server reads `data/releases.json` or the file named by `NOTIFUSE_RELEASE_FILE`. The console checks at page load and hourly. No requests go to an external update service.

The file is a JSON array with one object per fork release. Use `version` (semantic version), `summary` (plain text), `before` (optional upgrade instructions) and `security` (boolean). Only newer versions appear. Security notices cannot be dismissed.

## Account security

Choose **Account security** in the account menu to pair an authenticator app. Store the ten single-use recovery codes somewhere safe. Enabling or disabling the authenticator signs out other sessions.

After setting up their own authenticator, a root user can require two-factor authentication in **System Settings → Security** or set `REQUIRE_TWO_FACTOR=true` on the server. The environment setting takes precedence. The next email sign-in requires enrollment or a second factor. Single sign-on and API keys keep their existing authentication methods.

## File storage

Connect an S3-compatible bucket in **File Manager → Storage settings**. The server lists and deletes objects. Browsers upload directly with a five-minute signed URL. Allow the console origin to use `GET` and `PUT` in the bucket’s CORS policy. Both the server and browser need access to the bucket endpoint. For a trusted private network, set `FILE_STORAGE_ALLOW_PRIVATE_HOSTS=true` on the server. With selfhost_s3 use version 1.4 or newer.

Members with access to Templates or Blog can browse the files. Write permission for either feature allows uploads and deletions. Only owners can change storage settings.

## 🚀 Key Features

### 📧 Email Marketing

- **Visual Email Builder**: Drag-and-drop editor with MJML components and real-time preview
- **Campaign Management**: Create, schedule, and send targeted email campaigns
- **A/B Testing**: Optimize campaigns with built-in testing for subject lines, content, and send times
- **List Management**: Advanced subscriber segmentation and list organization
- **Contact Profiles**: Rich contact management with custom fields and detailed profiles

### 🔀 Automations

- **Visual Flow Builder**: Build multi-step journeys on a canvas — each automation is a graph of nodes with a single trigger as its root
- **Node Types**: `delay`, `email`, `branch`, `filter`, `add_to_list`, `remove_from_list`, `ab_test`, `webhook`, and `list_status_branch`
- **Timed Delays**: Wait minutes, hours or days between steps
- **Branching & Filters**: Split a journey on contact conditions, or on a contact's status in a given list
- **A/B Testing In-Flow**: Weighted variants inside an automation, not just on broadcasts
- **Webhook Steps**: Call an external URL mid-journey, with retry budget
- **Enrollment Control**: Enroll a contact `once` or `every_time` the trigger fires, with optional `exit_on_reply`
- **Per-Contact State**: Every enrollment tracks its own status (`active`, `completed`, `exited`, `failed`) and current node, with a per-node history (`entered`, `processing`, `completed`, `failed`, `skipped`)
- **Draft / Live / Paused**: Edit safely, then publish — paused automations hold their enrollments

### 🔧 Developer-Friendly

- **Easy Setup**: Interactive setup wizard for quick deployment and configuration
- **Transactional API**: Powerful REST API for automated email delivery
- **Webhook Integration**: Real-time event notifications and integrations
- **Liquid Templating**: Dynamic content with variables like `{{ contact.first_name }}`
- **Multi-Provider Support**: Connect with Amazon SES, Brevo, Mailgun, Postmark, Mailjet, SparkPost, SendGrid, and SMTP

### 📊 Analytics & Insights

- **Open & Click Tracking**: Detailed engagement metrics and campaign performance
- **Real-time Analytics**: Monitor delivery rates, opens, clicks, and conversions
- **Campaign Reports**: Comprehensive reporting and analytics dashboard

### 🌐 Web Analytics (Staminads)

Privacy-first, cookieless web analytics built in — the [Staminads](https://github.com/staminads) feature set merged into Notifuse, running entirely on PostgreSQL (no ClickHouse, no extra services):

- **Engaged-time sessions**: sessions measure real visible/focused time (TimeScore), not wall-clock guesses; bounce rate is engagement-based
- **Channel attribution**: 40 default rules classify traffic (paid click-ids like gclid/fbclid, organic search, social, email) — fully editable per workspace, with one-click backfill of historical data when rules change
- **Goals & custom dimensions**: conversion tracking with values and properties, plus 10 custom dimension slots (`custom_1..custom_10`)
- **Cookieless & GDPR-friendly**: no cookies, no visitor fingerprinting, IPs used only for optional geo lookup and never stored
- **Lightweight SDK**: ~21 KB gzipped script served by your own Notifuse instance (`/na.js`); the user agent is parsed in the browser, so the raw string is never sent to the server
- **Setup**: enable Web Analytics on a workspace, paste the snippet from its settings page, done. Country, region and city come from the MaxMind GeoLite2 City database shipped in the image at `/app/geoip/GeoLite2-City.mmdb` — to keep it fresher, drop your own copy into the mounted `data/` directory as `GeoLite2-City.mmdb` (it takes precedence) or set `GEOIP_DB_PATH` (see [geoipupdate](https://github.com/maxmind/geoipupdate)). This product includes GeoLite2 data created by MaxMind, available from [maxmind.com](https://www.maxmind.com)
- **Data retention**: every session is kept for as long as you keep it. Monthly partitions (`web_sessions_y2026m08` and its `web_pages_*` / `web_goals_*` siblings) are created automatically, and expiring old data is a deliberate `DROP TABLE` on the partitions you no longer want — instant, and the disk comes back immediately
- **Scale path**: data lives in monthly-partitioned tables per workspace; heavy-traffic installs can run [AlloyDB Omni](https://cloud.google.com/alloydb/omni) via `compose.alloydb.yaml` and get columnar-engine acceleration for dashboard queries with zero schema changes
- **Requirements**: PostgreSQL 17 or newer with `pgcrypto` available for keyed opt-out records. If migration reports that the extension is unavailable or permission is denied, ask your database administrator to install and enable `pgcrypto` in each workspace database before retrying.

### 🎨 Advanced Features

- **S3 File Manager**: Integrated file management with CDN delivery
- **Notification Center**: Centralized notification system for your applications
- **Responsive Templates**: Mobile-optimized email templates
- **Custom Fields**: Flexible contact data management
- **Workspace Management**: Multi-tenant support for teams and agencies

## 🏗️ Architecture

Notifuse follows clean architecture principles with clear separation of concerns:

### Backend (Go)

- **Domain Layer**: Core business logic and entities (`internal/domain/`)
- **Service Layer**: Business logic implementation (`internal/service/`)
- **Repository Layer**: Data access and storage (`internal/repository/`)
- **HTTP Layer**: API handlers and middleware (`internal/http/`)

### Frontend (React)

- **Console**: Admin interface built with React, Ant Design, and TypeScript (`console/`)
- **Notification Center**: Embeddable widget for customer notifications (`notification_center/`)

### Database

- **PostgreSQL**: Primary data storage with Squirrel query builder

## 📁 Project Structure

```
├── cmd/                    # Application entry points
├── internal/               # Private application code
│   ├── domain/            # Business entities and logic
│   ├── service/           # Business logic implementation
│   ├── repository/        # Data access layer
│   ├── http/              # HTTP handlers and middleware
│   └── database/          # Database configuration
├── console/               # React-based admin interface
├── notification_center/   # Embeddable notification widget
├── pkg/                   # Public packages
└── config/                # Configuration files
```

## Contributing

Start from this fork’s AGPL branch. Describe the user need, include a regression test where applicable and identify the source and licence of any third-party material. Keep the original copyright notices and attribution intact.

## Licence and attribution

This fork is distributed under the [GNU Affero General Public License v3.0](LICENSE). The original Notifuse project and its contributors created the v39.1 codebase. [Upstream documentation](https://docs.notifuse.com) may describe features or installation images from newer releases.
